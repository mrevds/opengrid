package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// Bindings behind the Home ribbon tab: insert/delete cells with shift, merge variants,
// clear variants, Go To Special, cell style gallery, fill up/left, AutoSum variants, paste formats.

func rangeOf(r1, c1, r2, c2 int32) coord.RangeRef {
	return coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}.Normalize()
}

// ShiftCells inserts blank cells (direction "down"/"right") or deletes cells ("up"/"left")
// over the range, moving only the neighbouring cells in the same rows/columns.
func (a *App) ShiftCells(sheetID string, r1, c1, r2, c2 int32, direction string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	rg := rangeOf(r1, c1, r2, c2)
	if !rg.Valid() {
		return dto.MutationResponse{}, fmt.Errorf("invalid range %s", rg)
	}
	cs, err := a.history.Execute(a.wb, &command.ShiftCellsCommand{
		SheetID:   sheetID,
		Range:     rg,
		Direction: command.ShiftDirection(direction),
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// MergeCells applies a variant of "Merge & Center": "center" (merge and center), "merge"
// (merge, keep alignment), "across" (merge each row separately) or "unmerge".
func (a *App) MergeCells(sheetID string, r1, c1, r2, c2 int32, mode string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rg := rangeOf(r1, c1, r2, c2)
	if err := a.checkRangeEditableLocked(sheetID, rg); err != nil {
		return dto.MutationResponse{}, err
	}
	var cmd command.Command
	switch mode {
	case "center":
		cmd = &command.BatchCommand{Name: "Merge & Center", Commands: []command.Command{
			&command.MergeCellsCommand{SheetID: sheetID, Range: rg, Mode: command.MergeAll},
			&command.PatchRangeStyleCommand{
				SheetID: sheetID,
				Range:   coord.RangeRef{Start: rg.Start, End: rg.Start},
				Desc:    "Center",
				Patch: func(s style.Style) style.Style {
					s.Align.Horizontal = style.HAlignCenter
					return s
				},
			},
		}}
	case "merge":
		cmd = &command.MergeCellsCommand{SheetID: sheetID, Range: rg, Mode: command.MergeAll}
	case "across":
		cmd = &command.MergeCellsCommand{SheetID: sheetID, Range: rg, Mode: command.MergeAcross}
	case "unmerge":
		cmd = &command.MergeCellsCommand{SheetID: sheetID, Range: rg, Mode: command.MergeNone}
	default:
		return dto.MutationResponse{}, fmt.Errorf("unknown merge mode %q", mode)
	}
	cs, err := a.history.Execute(a.wb, cmd)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// ClearRangeMode implements the "Clear" menu: "all", "formats", "contents", "comments", "links".
func (a *App) ClearRangeMode(sheetID string, r1, c1, r2, c2 int32, mode string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rg := rangeOf(r1, c1, r2, c2)
	if err := a.checkRangeEditableLocked(sheetID, rg); err != nil {
		return dto.MutationResponse{}, err
	}
	var cmd command.Command
	switch mode {
	case "all":
		cmds := []command.Command{
			&command.ClearRangeCommand{SheetID: sheetID, Range: rg, ClearStyles: true},
			&command.ClearNotesCommand{SheetID: sheetID, Range: rg, Comments: true, Hyperlinks: true},
		}
		if n := rg.Normalize(); (n.Start.Row == 0 && n.End.Row == coord.MaxRows-1) || (n.Start.Col == 0 && n.End.Col == coord.MaxCols-1) {
			// Whole columns/rows: also drop their line styles.
			cmds = append(cmds, &command.PatchRangeStyleCommand{SheetID: sheetID, Range: rg, Desc: "Clear Formats",
				Patch: func(style.Style) style.Style { return style.Style{} }})
		}
		cmd = &command.BatchCommand{Name: "Clear All", Commands: cmds}
	case "formats":
		cmd = &command.PatchRangeStyleCommand{
			SheetID: sheetID,
			Range:   rg,
			Desc:    "Clear Formats",
			Patch:   func(style.Style) style.Style { return style.Style{} },
		}
	case "contents":
		cmd = &command.ClearRangeCommand{SheetID: sheetID, Range: rg}
	case "comments":
		cmd = &command.ClearNotesCommand{SheetID: sheetID, Range: rg, Comments: true}
	case "links":
		cmd = &command.ClearNotesCommand{SheetID: sheetID, Range: rg, Hyperlinks: true}
	default:
		return dto.MutationResponse{}, fmt.Errorf("unknown clear mode %q", mode)
	}
	cs, err := a.history.Execute(a.wb, cmd)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if mode == "all" || mode == "contents" {
		a.recordClearRangeLocked(r1, c1, r2, c2)
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// maxSelectSpecialHits caps Go To Special results so the UI never receives millions of rectangles.
const maxSelectSpecialHits = 50_000

// SelectSpecial implements "Find & Select → Go To Special". kind is one of "blanks", "constants",
// "formulas", "numbers", "text", "errors", "comments", "conditional", "validation".
// The search covers the range, or the used range when the range is a single cell (as in Excel).
// Matching cells are returned merged into horizontal runs.
func (a *App) SelectSpecial(sheetID string, r1, c1, r2, c2 int32, kind string) ([]dto.MergeDTO, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	rg := rangeOf(r1, c1, r2, c2)
	if rg.Start == rg.End {
		used, ok := sh.Grid.UsedBounds()
		if !ok {
			return nil, nil
		}
		rg = used
	}
	match, err := selectSpecialMatcher(sh, kind)
	if err != nil {
		return nil, err
	}

	var out []dto.MergeDTO
	denseScan := kind == "blanks" || kind == "visible" || kind == "rowDiffs" || kind == "colDiffs"
	if !denseScan {
		// Walk only stored cells; blanks/visible/diffs need a dense scan of the (bounded) range below.
		hits := make(map[coord.CellRef]struct{})
		sh.Grid.ForEach(func(ref coord.CellRef, _ storage.CellRecord) bool {
			if rg.Contains(ref) && match(ref) {
				hits[ref] = struct{}{}
			}
			return len(hits) < maxSelectSpecialHits
		})
		for ref := range sh.Comments {
			if kind == "comments" && rg.Contains(ref) {
				hits[ref] = struct{}{}
			}
		}
		if kind == "conditional" || kind == "validation" {
			for _, r := range ruleRanges(sh, kind) {
				if n, ok := intersect(r, rg); ok {
					out = append(out, dto.MergeDTO{R1: n.Start.Row, C1: n.Start.Col, R2: n.End.Row, C2: n.End.Col})
				}
			}
			return out, nil
		}
		return runsFromSet(hits), nil
	}

	if rg.Area() > 5_000_000 {
		return nil, fmt.Errorf("range too large for Go To Special")
	}
	for r := rg.Start.Row; r <= rg.End.Row; r++ {
		if kind == "visible" && sh.RowMeta[r].EffectiveHidden() {
			continue
		}
		runStart := int32(-1)
		for c := rg.Start.Col; c <= rg.End.Col+1; c++ {
			var hit bool
			if c <= rg.End.Col {
				ref := coord.CellRef{Row: r, Col: c}
				switch kind {
				case "visible":
					hit = !sh.ColMeta[c].Hidden
				case "rowDiffs":
					hit = c != rg.Start.Col && !cellsEqualForDiff(sh, ref, coord.CellRef{Row: r, Col: rg.Start.Col})
				case "colDiffs":
					hit = r != rg.Start.Row && !cellsEqualForDiff(sh, ref, coord.CellRef{Row: rg.Start.Row, Col: c})
				default:
					hit = match(ref)
				}
			}
			if hit && runStart < 0 {
				runStart = c
			}
			if !hit && runStart >= 0 {
				out = append(out, dto.MergeDTO{R1: r, C1: runStart, R2: r, C2: c - 1})
				runStart = -1
				if len(out) >= maxSelectSpecialHits {
					return out, nil
				}
			}
		}
	}
	return out, nil
}

func selectSpecialMatcher(sh *workbook.Sheet, kind string) (func(coord.CellRef) bool, error) {
	switch kind {
	case "blanks":
		return func(ref coord.CellRef) bool {
			rec := sh.Grid.GetRecord(ref)
			return rec.FormulaID == 0 && (rec.Kind == value.KindEmpty || rec.Spilled)
		}, nil
	case "constants":
		return func(ref coord.CellRef) bool {
			rec := sh.Grid.GetRecord(ref)
			return rec.FormulaID == 0 && !rec.Spilled && rec.Kind != value.KindEmpty
		}, nil
	case "formulas":
		return func(ref coord.CellRef) bool { return sh.Grid.GetRecord(ref).FormulaID != 0 }, nil
	case "numbers":
		return func(ref coord.CellRef) bool { return sh.ValueAt(ref).Kind == value.KindNumber }, nil
	case "text":
		return func(ref coord.CellRef) bool { return sh.ValueAt(ref).Kind == value.KindString }, nil
	case "errors":
		return func(ref coord.CellRef) bool { return sh.ValueAt(ref).Kind == value.KindError }, nil
	case "comments", "conditional", "validation", "visible", "rowDiffs", "colDiffs":
		return func(coord.CellRef) bool { return false }, nil
	default:
		return nil, fmt.Errorf("unknown special selection kind %q", kind)
	}
}

func ruleRanges(sh *workbook.Sheet, kind string) []coord.RangeRef {
	var out []coord.RangeRef
	if kind == "conditional" {
		for _, r := range sh.CFRules {
			out = append(out, r.Range)
		}
	} else {
		for _, r := range sh.Validations {
			out = append(out, r.Range)
		}
	}
	return out
}

func intersect(a, b coord.RangeRef) (coord.RangeRef, bool) {
	a, b = a.Normalize(), b.Normalize()
	out := coord.RangeRef{
		Start: coord.CellRef{Row: max(a.Start.Row, b.Start.Row), Col: max(a.Start.Col, b.Start.Col)},
		End:   coord.CellRef{Row: min(a.End.Row, b.End.Row), Col: min(a.End.Col, b.End.Col)},
	}
	return out, out.Start.Row <= out.End.Row && out.Start.Col <= out.End.Col
}

// runsFromSet merges single cells into horizontal runs, sorted top-to-bottom, left-to-right.
func runsFromSet(hits map[coord.CellRef]struct{}) []dto.MergeDTO {
	refs := make([]coord.CellRef, 0, len(hits))
	for ref := range hits {
		refs = append(refs, ref)
	}
	slices.SortFunc(refs, func(x, y coord.CellRef) int {
		return cmp.Or(cmp.Compare(x.Row, y.Row), cmp.Compare(x.Col, y.Col))
	})
	var out []dto.MergeDTO
	for _, ref := range refs {
		if n := len(out); n > 0 && out[n-1].R1 == ref.Row && out[n-1].C2+1 == ref.Col {
			out[n-1].C2 = ref.Col
			continue
		}
		out = append(out, dto.MergeDTO{R1: ref.Row, C1: ref.Col, R2: ref.Row, C2: ref.Col})
	}
	return out
}

// CellStyleNames lists the presets of the cell style gallery in display order.
var CellStyleNames = []string{
	"normal", "good", "bad", "neutral",
	"title", "heading1", "heading2", "heading3", "heading4", "total",
	"input", "output", "calculation", "check", "note", "warning",
	"comma", "currency", "percent",
}

// cellStylePreset returns the OpenGrid look for a named style of the cell style gallery.
// "normal" resets the cell to the default style; other presets overwrite only what they define.
func cellStylePreset(name string) (func(style.Style) style.Style, error) {
	border := func(line style.BorderLine, color string) style.BorderSide {
		return style.BorderSide{Line: line, Color: color}
	}
	box := func(s *style.Style, line style.BorderLine, color string) {
		b := border(line, color)
		s.Borders = style.Borders{Top: b, Right: b, Bottom: b, Left: b}
	}
	switch name {
	case "normal":
		return func(style.Style) style.Style { return style.Style{} }, nil
	case "good":
		return func(s style.Style) style.Style { s.FillColor, s.Font.Color = "#DCF5E3", "#1B6B3A"; return s }, nil
	case "bad":
		return func(s style.Style) style.Style { s.FillColor, s.Font.Color = "#FBE1E1", "#9B1C1C"; return s }, nil
	case "neutral":
		return func(s style.Style) style.Style { s.FillColor, s.Font.Color = "#FDF1D0", "#8A5A00"; return s }, nil
	case "title":
		return func(s style.Style) style.Style {
			s.Font.Bold, s.Font.Size, s.Font.Color = true, 18, "#1E293B"
			return s
		}, nil
	case "heading1", "heading2", "heading3", "heading4":
		sizes := map[string]float32{"heading1": 15, "heading2": 13, "heading3": 11, "heading4": 11}
		lines := map[string]style.BorderLine{"heading1": style.BorderThick, "heading2": style.BorderMedium, "heading3": style.BorderThin}
		return func(s style.Style) style.Style {
			s.Font.Bold, s.Font.Size, s.Font.Color = true, sizes[name], "#1E3A8A"
			if line, ok := lines[name]; ok {
				s.Borders.Bottom = border(line, "#3B6FD8")
			}
			return s
		}, nil
	case "total":
		return func(s style.Style) style.Style {
			s.Font.Bold = true
			s.Borders.Top = border(style.BorderThin, "#3B6FD8")
			s.Borders.Bottom = border(style.BorderDouble, "#3B6FD8")
			return s
		}, nil
	case "input":
		return func(s style.Style) style.Style {
			s.FillColor, s.Font.Color = "#FFF4E5", "#3F3F76"
			box(&s, style.BorderThin, "#A3A3A3")
			return s
		}, nil
	case "output":
		return func(s style.Style) style.Style {
			s.FillColor, s.Font.Color, s.Font.Bold = "#F2F2F2", "#3F3F3F", true
			box(&s, style.BorderThin, "#3F3F3F")
			return s
		}, nil
	case "calculation":
		return func(s style.Style) style.Style {
			s.FillColor, s.Font.Color, s.Font.Bold = "#F2F2F2", "#C2410C", true
			box(&s, style.BorderThin, "#A3A3A3")
			return s
		}, nil
	case "check":
		return func(s style.Style) style.Style {
			s.FillColor, s.Font.Color, s.Font.Bold = "#94A3B8", "#FFFFFF", true
			box(&s, style.BorderDouble, "#3F3F3F")
			return s
		}, nil
	case "note":
		return func(s style.Style) style.Style {
			s.FillColor = "#FFFBD6"
			box(&s, style.BorderThin, "#B2B2B2")
			return s
		}, nil
	case "warning":
		return func(s style.Style) style.Style { s.Font.Color = "#DC2626"; return s }, nil
	case "comma":
		return func(s style.Style) style.Style { s.NumFmt = "#,##0.00"; return s }, nil
	case "currency":
		return func(s style.Style) style.Style { s.NumFmt = "$#,##0.00"; return s }, nil
	case "percent":
		return func(s style.Style) style.Style { s.NumFmt = "0%"; return s }, nil
	default:
		return nil, fmt.Errorf("unknown cell style %q", name)
	}
}

// ApplyCellStyle applies a preset from the cell style gallery (see CellStyleNames) to the range.
func (a *App) ApplyCellStyle(sheetID string, r1, c1, r2, c2 int32, name string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rg := rangeOf(r1, c1, r2, c2)
	if err := a.checkRangeEditableLocked(sheetID, rg); err != nil {
		return dto.MutationResponse{}, err
	}
	patch, err := a.resolveCellStylePatchLocked(name)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	cs, err := a.history.Execute(a.wb, &command.PatchRangeStyleCommand{
		SheetID: sheetID,
		Range:   rg,
		Desc:    "Cell Style",
		Patch:   patch,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// FillUp copies the bottom row of the selection upward (or the row below into a single row).
func (a *App) FillUp(sheetID string, r1, c1, r2, c2 int32) (dto.MutationResponse, error) {
	rg := rangeOf(r1, c1, r2, c2)
	if rg.Start.Row == rg.End.Row && rg.End.Row < coord.MaxRows-1 {
		b := rg.End.Row + 1
		return a.AutoFill(sheetID, b, rg.Start.Col, b, rg.End.Col, rg.Start.Row, rg.Start.Col, b, rg.End.Col)
	}
	b := rg.End.Row
	return a.AutoFill(sheetID, b, rg.Start.Col, b, rg.End.Col, rg.Start.Row, rg.Start.Col, b, rg.End.Col)
}

// FillLeft copies the rightmost column of the selection leftward (or the column to the right into a single column).
func (a *App) FillLeft(sheetID string, r1, c1, r2, c2 int32) (dto.MutationResponse, error) {
	rg := rangeOf(r1, c1, r2, c2)
	if rg.Start.Col == rg.End.Col && rg.End.Col < coord.MaxCols-1 {
		rc := rg.End.Col + 1
		return a.AutoFill(sheetID, rg.Start.Row, rc, rg.End.Row, rc, rg.Start.Row, rg.Start.Col, rg.End.Row, rc)
	}
	rc := rg.End.Col
	return a.AutoFill(sheetID, rg.Start.Row, rc, rg.End.Row, rc, rg.Start.Row, rg.Start.Col, rg.End.Row, rc)
}

// AutoSumFunc is AutoSum with a choice of function: "SUM", "AVERAGE", "COUNT", "MAX" or "MIN".
func (a *App) AutoSumFunc(sheetID string, row, col int32, fn string) (dto.MutationResponse, error) {
	fn = strings.ToUpper(strings.TrimSpace(fn))
	switch fn {
	case "SUM", "AVERAGE", "COUNT", "MAX", "MIN":
	default:
		return dto.MutationResponse{}, fmt.Errorf("unknown AutoSum function %q", fn)
	}
	a.mu.RLock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		a.mu.RUnlock()
		return dto.MutationResponse{}, err
	}
	formula := "=" + fn + "(" + autoSumRange(sh, row, col) + ")"
	a.mu.RUnlock()
	return a.SetCellInput(sheetID, row, col, formula)
}

// autoSumRange finds the contiguous numeric block above (row, col), else to its left; "" if none.
func autoSumRange(sh *workbook.Sheet, row, col int32) string {
	isNum := func(r, c int32) bool { return sh.ValueAt(coord.CellRef{Row: r, Col: c}).Kind == value.KindNumber }
	top := row - 1
	for top >= 0 && isNum(top, col) {
		top--
	}
	if top < row-1 {
		return coord.RangeRef{Start: coord.CellRef{Row: top + 1, Col: col}, End: coord.CellRef{Row: row - 1, Col: col}}.String()
	}
	left := col - 1
	for left >= 0 && isNum(row, left) {
		left--
	}
	if left < col-1 {
		return coord.RangeRef{Start: coord.CellRef{Row: row, Col: left + 1}, End: coord.CellRef{Row: row, Col: col - 1}}.String()
	}
	return ""
}

// PasteFromRange pastes a non-text part of a copied range: "formats" (cell formats only) or
// "colwidths" (column widths only). The source is read from the workbook, so it must still exist.
func (a *App) PasteFromRange(srcSheetID string, r1, c1, r2, c2 int32, dstSheetID string, dstRow, dstCol int32, mode string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	src := rangeOf(r1, c1, r2, c2)
	srcSh, err := a.wb.SheetByID(srcSheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	dst := coord.RangeRef{
		Start: coord.CellRef{Row: dstRow, Col: dstCol},
		End:   coord.CellRef{Row: min(dstRow+src.End.Row-src.Start.Row, coord.MaxRows-1), Col: min(dstCol+src.End.Col-src.Start.Col, coord.MaxCols-1)},
	}
	var cmd command.Command
	switch mode {
	case "formats":
		if err := a.checkRangeEditableLocked(dstSheetID, dst); err != nil {
			return dto.MutationResponse{}, err
		}
		cmd = &command.CopyStylesCommand{SheetID: dstSheetID, SrcSheetID: srcSheetID, Src: src, Dst: dst.Start}
	case "colwidths":
		if err := a.checkSheetEditableLocked(dstSheetID); err != nil {
			return dto.MutationResponse{}, err
		}
		var cmds []command.Command
		for c := src.Start.Col; c <= src.End.Col; c++ {
			target := dstCol + c - src.Start.Col
			if target >= coord.MaxCols {
				break
			}
			cmds = append(cmds, &command.ResizeColCommand{SheetID: dstSheetID, Col: target, NewWidth: srcSh.ColMeta[c].Width})
		}
		cmd = &command.BatchCommand{Name: "Paste Column Widths", Commands: cmds}
	default:
		return dto.MutationResponse{}, fmt.Errorf("unknown insert mode %q", mode)
	}
	cs, err := a.history.Execute(a.wb, cmd)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// maxHideSpan caps hide/unhide over a selection; whole-sheet selections stop here instead of
// creating a million undo sub-steps.
const maxHideSpan = 100_000

// SetRowsHidden hides or shows rows r1..r2 as one undo step ("Format -> Hide & Unhide").
func (a *App) SetRowsHidden(sheetID string, r1, r2 int32, hidden bool) (dto.MutationResponse, error) {
	return a.setSpanHidden(sheetID, r1, r2, hidden, false)
}

// SetColsHidden hides or shows columns c1..c2 as one undo step.
func (a *App) SetColsHidden(sheetID string, c1, c2 int32, hidden bool) (dto.MutationResponse, error) {
	return a.setSpanHidden(sheetID, c1, c2, hidden, true)
}

func (a *App) setSpanHidden(sheetID string, lo, hi int32, hidden, isCol bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if lo > hi {
		lo, hi = hi, lo
	}
	limit := coord.MaxRows - 1
	if isCol {
		limit = coord.MaxCols - 1
	}
	lo, hi = max(lo, 0), min(hi, limit, lo+maxHideSpan-1)
	cmds := make([]command.Command, 0, hi-lo+1)
	for i := lo; i <= hi; i++ {
		if isCol {
			cmds = append(cmds, &command.SetColHiddenCommand{SheetID: sheetID, Col: i, Hidden: hidden})
		} else {
			cmds = append(cmds, &command.SetRowHiddenCommand{SheetID: sheetID, Row: i, Hidden: hidden})
		}
	}
	cs, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Hide / Unhide", Commands: cmds})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}
