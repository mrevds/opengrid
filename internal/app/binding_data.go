package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// FlashFill implements Data → Flash Fill (Ctrl+E). The column of (row, col) is the target:
// its non-empty cells inside the surrounding data block are examples, the other columns of the
// block are sources, and every empty target cell of a row that has source data gets filled.
func (a *App) FlashFill(sheetID string, row, col int32) (dto.FlashFillResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.FlashFillResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.FlashFillResponse{}, err
	}
	hasData := func(r, c int32) bool {
		if r < 0 || r >= coord.MaxRows || c < 0 || c >= coord.MaxCols {
			return false
		}
		rec := sh.Grid.GetRecord(coord.CellRef{Row: r, Col: c})
		return rec.Kind != value.KindEmpty || rec.FormulaID != 0
	}

	// Seed the block from the target cell or its left/right neighbour, then grow it.
	seedC := col
	switch {
	case hasData(row, col):
	case hasData(row, col-1):
		seedC = col - 1
	case hasData(row, col+1):
		seedC = col + 1
	default:
		return dto.FlashFillResponse{}, fmt.Errorf("no adjacent data found: place cursor in a column next to a table")
	}
	rg := flashFillRegion(hasData, row, seedC)
	if col < rg.Start.Col {
		rg.Start.Col = col
	}
	if col > rg.End.Col {
		rg.End.Col = col
	}

	text := func(r, c int32) string {
		ref := coord.CellRef{Row: r, Col: c}
		rec := sh.Grid.GetRecord(ref)
		val := sh.Grid.RecordToValue(rec)
		if val.Kind == value.KindEmpty {
			return ""
		}
		return numfmt.Format(val, a.wb.Styles.Get(rec.StyleID).NumFmt)
	}
	sources := func(r int32) []string {
		out := make([]string, 0, rg.End.Col-rg.Start.Col)
		for c := rg.Start.Col; c <= rg.End.Col; c++ {
			if c != col {
				out = append(out, text(r, c))
			}
		}
		return out
	}
	rowHasSource := func(r int32) bool {
		for c := rg.Start.Col; c <= rg.End.Col; c++ {
			if c != col && hasData(r, c) {
				return true
			}
		}
		return false
	}

	learn := func(fromRow int32) (analysis.FlashFillProgram, bool, int) {
		var examples []analysis.FlashFillExample
		for r := fromRow; r <= rg.End.Row; r++ {
			if out := text(r, col); out != "" {
				examples = append(examples, analysis.FlashFillExample{Sources: sources(r), Output: out})
			}
		}
		if len(examples) == 0 {
			return analysis.FlashFillProgram{}, false, 0
		}
		prog, ok := analysis.LearnFlashFill(examples)
		return prog, ok, len(examples)
	}
	startRow := rg.Start.Row
	prog, ok, nEx := learn(startRow)
	if !ok && hasData(rg.Start.Row, col) {
		// The first row is probably a header ("Full Name" → "Initials"): retry without it.
		startRow = rg.Start.Row + 1
		prog, ok, nEx = learn(startRow)
	}
	if nEx == 0 {
		return dto.FlashFillResponse{}, fmt.Errorf("enter an example in the column, e.g., in the first row")
	}
	if !ok {
		return dto.FlashFillResponse{}, fmt.Errorf("could not detect a pattern: enter one more example")
	}

	var cmds []command.Command
	for r := startRow; r <= rg.End.Row; r++ {
		if hasData(r, col) || !rowHasSource(r) {
			continue
		}
		out, good := prog.Apply(sources(r))
		if !good || out == "" {
			continue
		}
		cmds = append(cmds, &command.SetCellInputCommand{
			SheetID: sheetID,
			Ref:     coord.CellRef{Row: r, Col: col},
			Raw:     literalRaw(out),
		})
	}
	if len(cmds) == 0 {
		return dto.FlashFillResponse{}, fmt.Errorf("nothing to fill: all cells in the column are already populated")
	}
	if _, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Flash Fill", Commands: cmds}); err != nil {
		return dto.FlashFillResponse{}, err
	}
	return dto.FlashFillResponse{Mutation: a.mutationRespLocked(sheetID, true), Filled: len(cmds)}, nil
}

// flashFillRegion grows a rectangle from (row, col) to the enclosing contiguous data block.
func flashFillRegion(hasData func(r, c int32) bool, row, col int32) coord.RangeRef {
	r1, r2, c1, c2 := row, row, col, col
	for expanded := true; expanded; {
		expanded = false
		for c := c1; c <= c2; c++ {
			if hasData(r1-1, c) {
				r1--
				expanded = true
				break
			}
		}
		for c := c1; c <= c2; c++ {
			if hasData(r2+1, c) {
				r2++
				expanded = true
				break
			}
		}
		for r := r1; r <= r2; r++ {
			if hasData(r, c1-1) {
				c1--
				expanded = true
				break
			}
		}
		for r := r1; r <= r2; r++ {
			if hasData(r, c2+1) {
				c2++
				expanded = true
				break
			}
		}
	}
	return coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}
}

// literalRaw keeps text exactly as shown: text that the input parser would turn into
// something else ("007", "15.01.2024") is stored as literal text.
func literalRaw(out string) string {
	p := value.ParseUserInput(out)
	if p.IsFormula || (p.Value.Kind != value.KindString && p.Value.DisplayString() != out) ||
		(p.Value.Kind == value.KindString && p.Value.Str != out) {
		return "'" + out
	}
	return out
}

// AdvancedFilter implements Data → Advanced filter. ListRange and CriteriaRange are A1 references
// ("A1:D20", "Criteria!F1:G3"); the list's first row holds headers. With CopyTo empty the list is
// filtered in place (rows hidden, one undo step); otherwise the header and matching rows are copied
// as values with their formats to CopyTo on the same sheet. Unique drops repeated records.
func (a *App) AdvancedFilter(sheetID string, req dto.AdvancedFilterRequest) (dto.AdvancedFilterResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.AdvancedFilterResponse{}, err
	}
	listSh, listRg, err := a.parseSheetRangeLocked(sheetID, req.ListRange)
	if err != nil {
		return dto.AdvancedFilterResponse{}, fmt.Errorf("list range: %w", err)
	}
	if listSh.ID != sheetID {
		return dto.AdvancedFilterResponse{}, fmt.Errorf("list range must be on the active sheet")
	}
	if listRg.End.Row <= listRg.Start.Row {
		return dto.AdvancedFilterResponse{}, fmt.Errorf("list range must include a header row and at least one data row")
	}

	cellAt := func(sh *workbook.Sheet, r, c int32) analysis.AdvFilterCell {
		rec := sh.Grid.GetRecord(coord.CellRef{Row: r, Col: c})
		val := sh.Grid.RecordToValue(rec)
		if val.Kind == value.KindEmpty {
			return analysis.AdvFilterCell{Value: val}
		}
		return analysis.AdvFilterCell{Value: val, Text: numfmt.Format(val, a.wb.Styles.Get(rec.StyleID).NumFmt)}
	}
	var headers []string
	for c := listRg.Start.Col; c <= listRg.End.Col; c++ {
		headers = append(headers, cellAt(listSh, listRg.Start.Row, c).Text)
	}

	var filter *analysis.AdvancedFilter
	if strings.TrimSpace(req.CriteriaRange) != "" {
		critSh, critRg, err := a.parseSheetRangeLocked(sheetID, req.CriteriaRange)
		if err != nil {
			return dto.AdvancedFilterResponse{}, fmt.Errorf("criteria range: %w", err)
		}
		if critSh.ID == sheetID && critRg.Intersects(listRg) {
			return dto.AdvancedFilterResponse{}, fmt.Errorf("criteria range must not overlap the list range")
		}
		headerSet := make(map[string]bool, len(headers))
		for _, h := range headers {
			if k := strings.ToLower(strings.TrimSpace(h)); k != "" {
				headerSet[k] = true
			}
		}
		var critHeaders []string
		for c := critRg.Start.Col; c <= critRg.End.Col; c++ {
			critHeaders = append(critHeaders, cellAt(critSh, critRg.Start.Row, c).Text)
		}
		var critRows [][]string
		for r := critRg.Start.Row + 1; r <= critRg.End.Row; r++ {
			var row []string
			for c := critRg.Start.Col; c <= critRg.End.Col; c++ {
				colIdx := int(c - critRg.Start.Col)
				ref := coord.CellRef{Row: r, Col: c}
				rec := critSh.Grid.GetRecord(ref)
				text := cellAt(critSh, r, c).Text
				if rec.FormulaID != 0 && !headerSet[strings.ToLower(strings.TrimSpace(critHeaders[colIdx]))] {
					text = critSh.RawInputAt(ref)
				}
				row = append(row, text)
			}
			critRows = append(critRows, row)
		}
		if filter, err = analysis.CompileAdvancedFilterWithFormulas(headers, critHeaders, critRows); err != nil {
			return dto.AdvancedFilterResponse{}, err
		}
	}

	var matched []int32
	seen := map[string]bool{}
	dataStartRow := listRg.Start.Row + 1
	for r := dataStartRow; r <= listRg.End.Row; r++ {
		row := make([]analysis.AdvFilterCell, 0, len(headers))
		for c := listRg.Start.Col; c <= listRg.End.Col; c++ {
			row = append(row, cellAt(listSh, r, c))
		}
		if !filter.MatchWithRow(a.wb, listSh.ID, dataStartRow, int(r-dataStartRow), row) {
			continue
		}
		if req.Unique {
			var key strings.Builder
			for _, cell := range row {
				key.WriteString(strings.ToLower(cell.Text))
				key.WriteByte(0)
			}
			if seen[key.String()] {
				continue
			}
			seen[key.String()] = true
		}
		matched = append(matched, r)
	}

	if strings.TrimSpace(req.CopyTo) == "" {
		keep := make(map[int32]bool, len(matched))
		for _, r := range matched {
			keep[r] = true
		}
		hidden := map[int32]bool{}
		for r := listRg.Start.Row + 1; r <= listRg.End.Row; r++ {
			hidden[r] = !keep[r]
		}
		if _, err := a.history.Execute(a.wb, &command.SetRowsFilterHiddenCommand{
			SheetID: sheetID, Name: "Advanced Filter", Hidden: hidden,
		}); err != nil {
			return dto.AdvancedFilterResponse{}, err
		}
		a.engine.RecalcAll(a.wb) // SUBTOTAL/AGGREGATE skip filtered rows
		return dto.AdvancedFilterResponse{Mutation: a.mutationRespLocked(sheetID, true), Matched: len(matched)}, nil
	}

	destSh, destRg, err := a.parseSheetRangeLocked(sheetID, req.CopyTo)
	if err != nil {
		return dto.AdvancedFilterResponse{}, fmt.Errorf("copy to: %w", err)
	}
	if destSh.ID != sheetID {
		return dto.AdvancedFilterResponse{}, fmt.Errorf("results can only be copied to the active sheet")
	}
	width := listRg.End.Col - listRg.Start.Col
	outRg := coord.RangeRef{
		Start: destRg.Start,
		End:   coord.CellRef{Row: destRg.Start.Row + int32(len(matched)), Col: destRg.Start.Col + width},
	}
	if outRg.End.Row >= coord.MaxRows || outRg.End.Col >= coord.MaxCols {
		return dto.AdvancedFilterResponse{}, fmt.Errorf("output does not fit on the sheet")
	}
	if outRg.Intersects(listRg) {
		return dto.AdvancedFilterResponse{}, fmt.Errorf("copy-to area overlaps the list range")
	}
	srcRows := append([]int32{listRg.Start.Row}, matched...)
	var cmds []command.Command
	for i, sr := range srcRows {
		for dc := int32(0); dc <= width; dc++ {
			src := coord.CellRef{Row: sr, Col: listRg.Start.Col + dc}
			dst := coord.CellRef{Row: destRg.Start.Row + int32(i), Col: destRg.Start.Col + dc}
			rec := listSh.Grid.GetRecord(src)
			cmds = append(cmds,
				&command.SetCellInputCommand{SheetID: sheetID, Ref: dst, Raw: valueRaw(listSh.Grid.RecordToValue(rec))},
				&command.SetCellStyleIDCommand{SheetID: sheetID, Ref: dst, StyleID: rec.StyleID},
			)
		}
	}
	if _, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Advanced Filter", Commands: cmds}); err != nil {
		return dto.AdvancedFilterResponse{}, err
	}
	return dto.AdvancedFilterResponse{Mutation: a.mutationRespLocked(sheetID, true), Matched: len(matched)}, nil
}

// parseSheetRangeLocked resolves "A1:B5", "$A$1:$B$5" or "Sheet2!A1:B5" ('quoted' names too).
func (a *App) parseSheetRangeLocked(defaultSheetID, text string) (*workbook.Sheet, coord.RangeRef, error) {
	text = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), "="))
	if text == "" {
		return nil, coord.RangeRef{}, fmt.Errorf("specify a range")
	}
	sh, err := a.wb.SheetByID(defaultSheetID)
	if err != nil {
		return nil, coord.RangeRef{}, err
	}
	if i := strings.LastIndex(text, "!"); i >= 0 {
		name := strings.TrimSpace(text[:i])
		if len(name) >= 2 && strings.HasPrefix(name, "'") && strings.HasSuffix(name, "'") {
			name = strings.ReplaceAll(name[1:len(name)-1], "''", "'")
		}
		if sh, err = a.wb.SheetByName(name); err != nil {
			return nil, coord.RangeRef{}, fmt.Errorf("sheet %q not found", name)
		}
		text = text[i+1:]
	}
	rg, err := coord.ParseRangeA1(strings.ReplaceAll(text, "$", ""))
	if err != nil {
		return nil, coord.RangeRef{}, fmt.Errorf("invalid reference %q", text)
	}
	return sh, rg, nil
}

// valueRaw turns a cell value into input text that parses back to the same value.
func valueRaw(v value.Value) string {
	switch v.Kind {
	case value.KindNumber:
		return strconv.FormatFloat(v.Num, 'f', -1, 64)
	case value.KindString:
		return literalRaw(v.Str)
	case value.KindBool:
		if v.Bool {
			return "TRUE"
		}
		return "FALSE"
	case value.KindError:
		return v.Err.String()
	}
	return ""
}

// Consolidate implements Data → Consolidate: combines the Sources ranges (A1 references, other sheets
// allowed) into one table at Dest with Func, matching by labels in the top row / left column or by
// position. With Links the result cells are formulas over the source cells instead of values.
func (a *App) Consolidate(sheetID string, req dto.ConsolidateRequest) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	destSh, destRg, err := a.parseSheetRangeLocked(sheetID, req.Dest)
	if err != nil {
		return dto.MutationResponse{}, fmt.Errorf("destination: %w", err)
	}
	if err := a.checkSheetEditableLocked(destSh.ID); err != nil {
		return dto.MutationResponse{}, err
	}
	type srcInfo struct {
		sh *workbook.Sheet
		rg coord.RangeRef
	}
	var infos []srcInfo
	var grids [][][]analysis.AdvFilterCell
	for _, text := range req.Sources {
		if strings.TrimSpace(text) == "" {
			continue
		}
		sh, rg, err := a.parseSheetRangeLocked(sheetID, text)
		if err != nil {
			return dto.MutationResponse{}, fmt.Errorf("range %q: %w", text, err)
		}
		grid := make([][]analysis.AdvFilterCell, 0, rg.End.Row-rg.Start.Row+1)
		for r := rg.Start.Row; r <= rg.End.Row; r++ {
			row := make([]analysis.AdvFilterCell, 0, rg.End.Col-rg.Start.Col+1)
			for c := rg.Start.Col; c <= rg.End.Col; c++ {
				rec := sh.Grid.GetRecord(coord.CellRef{Row: r, Col: c})
				val := sh.Grid.RecordToValue(rec)
				cell := analysis.AdvFilterCell{Value: val}
				if val.Kind != value.KindEmpty {
					cell.Text = numfmt.Format(val, a.wb.Styles.Get(rec.StyleID).NumFmt)
				}
				row = append(row, cell)
			}
			grid = append(grid, row)
		}
		infos = append(infos, srcInfo{sh, rg})
		grids = append(grids, grid)
	}
	res, err := analysis.Consolidate(grids, analysis.ConsolidateOptions{Func: req.Func, TopRow: req.TopRow, LeftCol: req.LeftCol})
	if err != nil {
		return dto.MutationResponse{}, err
	}

	origin := destRg.Start
	bodyR, bodyC := origin.Row, origin.Col
	if req.TopRow {
		bodyR++
	}
	if req.LeftCol {
		bodyC++
	}
	nCols := 0
	if len(res.Values) > 0 {
		nCols = len(res.Values[0])
	}
	var rowSources [][]int
	totalRows := len(res.Values)
	if req.Links {
		rowSources = make([][]int, len(res.Values))
		totalRows = 0
		for r := range res.Values {
			seenSrc := map[int]bool{}
			for _, colContrib := range res.Contrib[r] {
				for _, cr := range colContrib {
					if !seenSrc[cr.Source] {
						seenSrc[cr.Source] = true
						rowSources[r] = append(rowSources[r], cr.Source)
					}
				}
			}
			slices.Sort(rowSources[r])
			if len(rowSources[r]) > 0 {
				totalRows += len(rowSources[r]) + 1
			} else {
				totalRows++
			}
		}
	}
	outRg := coord.RangeRef{Start: origin, End: coord.CellRef{
		Row: bodyR + int32(totalRows) - 1, Col: bodyC + int32(nCols) - 1,
	}}
	if outRg.End.Row >= coord.MaxRows || outRg.End.Col >= coord.MaxCols {
		return dto.MutationResponse{}, fmt.Errorf("output does not fit on the sheet")
	}
	for _, in := range infos {
		if in.sh.ID == destSh.ID && in.rg.Intersects(outRg) {
			return dto.MutationResponse{}, fmt.Errorf("destination overlaps source range")
		}
	}

	var cmds []command.Command
	put := func(ref coord.CellRef, raw string, styleID uint32) {
		cmds = append(cmds,
			&command.SetCellInputCommand{SheetID: destSh.ID, Ref: ref, Raw: raw},
			&command.SetCellStyleIDCommand{SheetID: destSh.ID, Ref: ref, StyleID: styleID},
		)
	}
	styleOf := func(in srcInfo, r, c int) uint32 {
		return in.sh.Grid.GetRecord(coord.CellRef{Row: in.rg.Start.Row + int32(r), Col: in.rg.Start.Col + int32(c)}).StyleID
	}
	for c, label := range res.ColLabels {
		put(coord.CellRef{Row: origin.Row, Col: bodyC + int32(c)}, literalRaw(label), 0)
	}
	fn := strings.ToUpper(req.Func)
	if !req.Links {
		for r, label := range res.RowLabels {
			put(coord.CellRef{Row: bodyR + int32(r), Col: origin.Col}, literalRaw(label), 0)
		}
		for r, row := range res.Values {
			for c, v := range row {
				ref := coord.CellRef{Row: bodyR + int32(r), Col: bodyC + int32(c)}
				contrib := res.Contrib[r][c]
				if len(contrib) == 0 {
					put(ref, "", 0)
					continue
				}
				first := infos[contrib[0].Source]
				style := styleOf(first, contrib[0].Row, contrib[0].Col)
				if fn == "COUNT" {
					style = 0 // a count is a plain number, not a date or a currency
				}
				put(ref, valueRaw(v), style)
			}
		}
	} else {
		var outlineGroups [][2]int32
		curRow := bodyR
		for r, row := range res.Values {
			srcs := rowSources[r]
			if len(srcs) == 0 {
				if req.LeftCol && r < len(res.RowLabels) {
					put(coord.CellRef{Row: curRow, Col: origin.Col}, literalRaw(res.RowLabels[r]), 0)
				}
				for c := range row {
					put(coord.CellRef{Row: curRow, Col: bodyC + int32(c)}, "", 0)
				}
				curRow++
				continue
			}
			detailStart := curRow
			for _, si := range srcs {
				in := infos[si]
				if req.LeftCol {
					put(coord.CellRef{Row: curRow, Col: origin.Col}, literalRaw(in.sh.Name), 0)
				}
				for c := range row {
					var refs []analysis.ConsolidateRef
					for _, cr := range res.Contrib[r][c] {
						if cr.Source == si {
							refs = append(refs, cr)
						}
					}
					if len(refs) == 0 {
						continue
					}
					parts := make([]string, 0, len(refs))
					for _, cr := range refs {
						cell := coord.CellRef{Row: in.rg.Start.Row + int32(cr.Row), Col: in.rg.Start.Col + int32(cr.Col)}
						parts = append(parts, fmt.Sprintf("%s!$%s$%d", coord.QuoteSheetName(in.sh.Name), coord.ColToName(cell.Col), cell.Row+1))
					}
					formula := "=" + parts[0]
					if len(parts) > 1 {
						formula = "=" + fn + "(" + strings.Join(parts, ",") + ")"
					}
					put(coord.CellRef{Row: curRow, Col: bodyC + int32(c)}, formula, styleOf(in, refs[0].Row, refs[0].Col))
				}
				curRow++
			}
			detailEnd := curRow - 1
			outlineGroups = append(outlineGroups, [2]int32{detailStart, detailEnd})

			if req.LeftCol && r < len(res.RowLabels) {
				put(coord.CellRef{Row: curRow, Col: origin.Col}, literalRaw(res.RowLabels[r]), 0)
			}
			for c := range row {
				ref := coord.CellRef{Row: curRow, Col: bodyC + int32(c)}
				contrib := res.Contrib[r][c]
				if len(contrib) == 0 {
					put(ref, "", 0)
					continue
				}
				first := infos[contrib[0].Source]
				style := styleOf(first, contrib[0].Row, contrib[0].Col)
				if fn == "COUNT" {
					style = 0
				}
				colName := coord.ColToName(bodyC + int32(c))
				put(ref, fmt.Sprintf("=%s(%s%d:%s%d)", fn, colName, detailStart+1, colName, detailEnd+1), style)
			}
			curRow++
		}
		if len(outlineGroups) > 0 {
			cmds = append(cmds, &command.ObjectsCommand{
				SheetID: destSh.ID,
				Name:    "Consolidate outline",
				Apply: func(s *workbook.Sheet) error {
					for _, g := range outlineGroups {
						a.nextID++
						s.RowGroups = append(s.RowGroups, workbook.OutlineGroup{
							ID:    fmt.Sprintf("rg-%d", a.nextID),
							Start: g[0],
							End:   g[1],
						})
					}
					return nil
				},
			})
		}
	}
	if len(cmds) == 0 {
		return dto.MutationResponse{}, fmt.Errorf("no numeric values found in source ranges to consolidate")
	}
	if _, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Consolidate", Commands: cmds}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(destSh.ID, true), nil
}
