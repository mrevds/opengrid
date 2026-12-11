package app

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/io/clipio"
	"opengrid/internal/core/query"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// FindEdgeCell implements Ctrl+Arrow navigation to the edge of contiguous data blocks.
func (a *App) FindEdgeCell(sheetID string, row, col, dRow, dCol int32) (coord.CellRef, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return coord.CellRef{}, err
	}
	return sh.FindEdgeCell(coord.CellRef{Row: row, Col: col}, dRow, dCol), nil
}

// AutoFitCol computes a comfortable pixel width for col based on its widest populated cell.
func (a *App) AutoFitCol(sheetID string, col int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	bounds, ok := sh.Grid.UsedBounds()
	maxChars := 6
	if ok {
		rg := coord.RangeRef{
			Start: coord.CellRef{Row: bounds.Start.Row, Col: col},
			End:   coord.CellRef{Row: bounds.End.Row, Col: col},
		}
		sh.Grid.RangeRect(rg, func(_ coord.CellRef, rec storage.CellRecord) bool {
			s := sh.Grid.RecordToValue(rec).DisplayString()
			if n := utf8.RuneCountInString(s); n > maxChars {
				maxChars = n
			}
			return true
		})
	}
	width := math.Min(420, math.Max(64, float64(maxChars)*8.2+22))
	cs, err := a.history.Execute(a.wb, &command.ResizeColCommand{SheetID: sheetID, Col: col, NewWidth: math.Round(width)})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// InsertCols inserts count blank columns at atCol and rewrites formulas across all sheets.
func (a *App) InsertCols(sheetID string, atCol, count int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	cs, err := a.history.Execute(a.wb, &command.InsertColsCommand{SheetID: sheetID, AtCol: atCol, Count: count})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// DeleteCols deletes count columns at atCol and rewrites formulas across all sheets.
func (a *App) DeleteCols(sheetID string, atCol, count int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	cs, err := a.history.Execute(a.wb, &command.DeleteColsCommand{SheetID: sheetID, AtCol: atCol, Count: count})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// SetRowHidden hides or unhides a row manually.
func (a *App) SetRowHidden(sheetID string, row int32, hidden bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cs, err := a.history.Execute(a.wb, &command.SetRowHiddenCommand{SheetID: sheetID, Row: row, Hidden: hidden})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// SetColHidden hides or unhides a column manually.
func (a *App) SetColHidden(sheetID string, col int32, hidden bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cs, err := a.history.Execute(a.wb, &command.SetColHiddenCommand{SheetID: sheetID, Col: col, Hidden: hidden})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// SetComment sets or clears a note on cell (row, col).
func (a *App) SetComment(sheetID string, row, col int32, text string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	ref := coord.CellRef{Row: row, Col: col}
	if err := a.checkRangeEditableLocked(sheetID, coord.RangeRef{Start: ref, End: ref}); err != nil {
		return dto.MutationResponse{}, err
	}
	cs, err := a.history.Execute(a.wb, &command.SetCommentCommand{
		SheetID: sheetID,
		Ref:     coord.CellRef{Row: row, Col: col},
		Text:    strings.TrimSpace(text),
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// CopyFormatRange implements Format Painter: copies the style of (srcR, srcC) onto (r1,c1)-(r2,c2).
func (a *App) CopyFormatRange(sheetID string, srcR, srcC, r1, c1, r2, c2 int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}
	if err := a.checkRangeEditableLocked(sheetID, rg); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	srcRec := sh.Grid.GetRecord(coord.CellRef{Row: srcR, Col: srcC})
	srcStyle := a.wb.Styles.Get(srcRec.StyleID)
	cs, err := a.history.Execute(a.wb, &command.PatchRangeStyleCommand{
		SheetID: sheetID,
		Range:   coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}},
		Desc:    "Format Painter",
		Patch:   func(_ style.Style) style.Style { return srcStyle },
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// PasteSpecial pastes TSV data. mode is a "+"-joined list of: "values" (formulas pasted as text),
// "transpose" (swap rows/cols), "skipblanks" (empty source cells keep the target), and one of
// "add" / "subtract" / "multiply" / "divide" (combine numbers with the existing target values).
func (a *App) PasteSpecial(sheetID string, startRow, startCol int32, tsv, mode string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	matrix := clipio.DecodeTSV(tsv)
	if len(matrix) == 0 {
		return a.mutationRespLocked(sheetID, false), nil
	}
	// mode is a "+"-joined list: values, transpose, skipblanks, add, subtract, multiply, divide.
	var transpose, valuesOnly, skipBlanks bool
	op := ""
	for _, part := range strings.Split(mode, "+") {
		switch part {
		case "transpose":
			transpose = true
		case "values":
			valuesOnly = true
		case "skipblanks":
			skipBlanks = true
		case "add", "subtract", "multiply", "divide":
			op = part
		case "", "all":
		default:
			return dto.MutationResponse{}, fmt.Errorf("неизвестный режим специальной вставки %q", part)
		}
	}
	if transpose {
		rows := len(matrix)
		cols := 0
		for _, r := range matrix {
			if len(r) > cols {
				cols = len(r)
			}
		}
		trans := make([][]string, cols)
		for c := 0; c < cols; c++ {
			trans[c] = make([]string, rows)
			for r := 0; r < rows; r++ {
				if c < len(matrix[r]) {
					trans[c][r] = matrix[r][c]
				}
			}
		}
		matrix = trans
	}

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	var cmds []command.Command
	for rOff, row := range matrix {
		for cOff, raw := range row {
			ref := coord.CellRef{Row: startRow + int32(rOff), Col: startCol + int32(cOff)}
			if !ref.Valid() {
				continue
			}
			if sh.Protected && !sh.UnlockedCells[ref] {
				return dto.MutationResponse{}, fmt.Errorf("лист «%s» защищён: ячейка %s заблокирована", sh.Name, ref)
			}
			if skipBlanks && strings.TrimSpace(raw) == "" {
				continue
			}
			val := raw
			if valuesOnly && strings.HasPrefix(val, "=") {
				val = "'" + val
			}
			if op != "" {
				val = pasteOperation(sh, ref, raw, op)
			}
			if vErr := analysis.ValidateInput(a.wb, sheetID, sh.Validations, ref, val); vErr != nil {
				return dto.MutationResponse{}, vErr
			}
			cmds = append(cmds, &command.SetCellInputCommand{SheetID: sheetID, Ref: ref, Raw: val})
		}
	}
	cs, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Paste Special", Commands: cmds})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// ReplaceInSheet replaces matching cell text in one atomic undoable BatchCommand.
func (a *App) ReplaceInSheet(sheetID, findText, replaceText string, matchCase, wholeCell bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	hits := query.FindInSheet(sh, query.FindOptions{
		Query:     findText,
		MatchCase: matchCase,
		WholeCell: wholeCell,
	})
	if len(hits) == 0 {
		return a.mutationRespLocked(sheetID, false), nil
	}

	cmds := make([]command.Command, 0, len(hits))
	for _, h := range hits {
		if sh.Protected && !sh.UnlockedCells[h.Ref] {
			return dto.MutationResponse{}, fmt.Errorf("лист «%s» защищён: ячейка %s заблокирована", sh.Name, h.Ref)
		}
		orig := sh.RawInputAt(h.Ref)
		var next string
		switch {
		case wholeCell:
			next = replaceText
		case matchCase:
			next = strings.ReplaceAll(orig, findText, replaceText)
		default:
			next = replaceCaseInsensitive(orig, findText, replaceText)
		}
		if vErr := analysis.ValidateInput(a.wb, sheetID, sh.Validations, h.Ref, next); vErr != nil {
			return dto.MutationResponse{}, vErr
		}
		cmds = append(cmds, &command.SetCellInputCommand{SheetID: sheetID, Ref: h.Ref, Raw: next})
	}
	cs, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Replace All", Commands: cmds})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// ToggleAutoFilter enables or disables AutoFilter header dropdowns on (r1,c1)-(r2,c2).
func (a *App) ToggleAutoFilter(sheetID string, r1, c1, r2, c2 int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if sh.AutoFilterRange != nil {
		sh.AutoFilterRange = nil
		query.ClearAutoFilter(sh)
		sh.SyncObjectPositions()
		return a.mutationRespLocked(sheetID, true), nil
	}
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}.Normalize()
	if rg.Start == rg.End {
		if b, ok := sh.Grid.UsedBounds(); ok {
			rg = b
		}
	}
	sh.AutoFilterRange = &rg
	sh.Touch()
	return a.mutationRespLocked(sheetID, true), nil
}

// GetColumnUniqueValues returns distinct display values in col within the active AutoFilter range.
func (a *App) GetColumnUniqueValues(sheetID string, col int32) ([]string, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	var rg coord.RangeRef
	if sh.AutoFilterRange != nil {
		rg = sh.AutoFilterRange.Normalize()
	} else if b, ok := sh.Grid.UsedBounds(); ok {
		rg = b
	} else {
		return []string{}, nil
	}

	seen := make(map[string]struct{})
	for r := rg.Start.Row + 1; r <= rg.End.Row; r++ {
		s := sh.ValueAt(coord.CellRef{Row: r, Col: col}).DisplayString()
		seen[s] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	slices.Sort(out)
	return out, nil
}

// ApplyColumnValuesFilter applies a column filter intersecting with all other active column filters (AND).
func (a *App) ApplyColumnValuesFilter(sheetID string, col int32, allowedValues []string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if sh.AutoFilterRange == nil {
		return a.mutationRespLocked(sheetID, false), nil
	}
	if sh.ColumnFilters == nil {
		sh.ColumnFilters = make(map[int32]map[string]struct{})
	}
	allowed := make(map[string]struct{}, len(allowedValues))
	for _, v := range allowedValues {
		allowed[v] = struct{}{}
	}
	sh.ColumnFilters[col] = allowed
	a.reapplyColumnFiltersLocked(sh)
	return a.mutationRespLocked(sheetID, true), nil
}

// reapplyColumnFiltersLocked recomputes FilterHidden for every data row of the AutoFilter range
// from sh.ColumnFilters (AND across columns).
func (a *App) reapplyColumnFiltersLocked(sh *workbook.Sheet) {
	if sh.AutoFilterRange == nil {
		return
	}
	rg := sh.AutoFilterRange.Normalize()
	for r := rg.Start.Row + 1; r <= rg.End.Row; r++ {
		keep := true
		for fCol, fAllowed := range sh.ColumnFilters {
			val := sh.ValueAt(coord.CellRef{Row: r, Col: fCol}).DisplayString()
			if _, ok := fAllowed[val]; !ok {
				keep = false
				break
			}
		}
		props := sh.RowMeta[r]
		props.FilterHidden = !keep
		if props == (workbook.RowProps{}) {
			delete(sh.RowMeta, r)
		} else {
			sh.RowMeta[r] = props
		}
	}
	sh.SyncObjectPositions()
	sh.Touch()
	a.engine.RecalcAll(a.wb)
}

// --- Conditional Formatting ---

// AddCFRule registers a conditional formatting rule on sheetID (persisted on workbook.Sheet).
func (a *App) AddCFRule(sheetID string, rule analysis.CFRule) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if rule.ID == "" {
		a.nextID++
		rule.ID = fmt.Sprintf("cf-%d", a.nextID)
	}
	sh.CFRules = append(sh.CFRules, rule)
	sh.Touch()
	return a.mutationRespLocked(sheetID, true), nil
}

// ClearCFRules removes all conditional formatting rules on sheetID.
func (a *App) ClearCFRules(sheetID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	sh.CFRules = nil
	sh.Touch()
	return a.mutationRespLocked(sheetID, true), nil
}

// --- Data Validation ---

// AddValidationRule registers a Data Validation rule on sheetID (persisted on workbook.Sheet).
func (a *App) AddValidationRule(sheetID string, rule analysis.ValidationRule) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if rule.ID == "" {
		a.nextID++
		rule.ID = fmt.Sprintf("val-%d", a.nextID)
	}
	sh.Validations = append(sh.Validations, rule)
	sh.Touch()
	return a.mutationRespLocked(sheetID, true), nil
}

// GetDropdownOptions returns allowed dropdown list values for (row, col), if validated.
func (a *App) GetDropdownOptions(sheetID string, row, col int32) []string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return []string{}
	}
	opts := analysis.DropdownOptionsForCell(a.wb, sheetID, sh.Validations, coord.CellRef{Row: row, Col: col})
	if opts == nil {
		return []string{}
	}
	return opts
}

// --- Charts ---

// AddChart creates an embedded live chart bound to spec.DataRange (persisted on workbook.Sheet, undoable).
func (a *App) AddChart(spec analysis.ChartSpec) (analysis.ChartData, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.addChartLocked(spec)
}

func (a *App) addChartLocked(spec analysis.ChartSpec) (analysis.ChartData, error) {
	if err := a.checkSheetEditableLocked(spec.SheetID); err != nil {
		return analysis.ChartData{}, err
	}
	if spec.Type == "" {
		spec.Type = analysis.ChartColumn
	}
	if !workbook.ValidChartType(spec.Type) {
		return analysis.ChartData{}, fmt.Errorf("неизвестный тип диаграммы %q", spec.Type)
	}
	if spec.ID == "" {
		a.nextID++
		spec.ID = fmt.Sprintf("chart-%d", a.nextID)
	}
	if spec.Width <= 0 {
		spec.Width = 420
	}
	if spec.Height <= 0 {
		spec.Height = 270
	}
	data, err := analysis.BuildChartData(a.wb, spec)
	if err != nil {
		return analysis.ChartData{}, err
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: spec.SheetID,
		Name:    "Insert Chart",
		Apply: func(sh *workbook.Sheet) error {
			sh.SetChartAnchor(&spec)
			sh.Charts = append(sh.Charts, spec)
			return nil
		},
	}); err != nil {
		return analysis.ChartData{}, err
	}
	return data, nil
}

// GetCharts returns live-evaluated chart series for all charts on sheetID.
func (a *App) GetCharts(sheetID string) []analysis.ChartData {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return []analysis.ChartData{}
	}
	out := make([]analysis.ChartData, 0, len(sh.Charts))
	for _, sp := range sh.Charts {
		if data, err := analysis.BuildChartData(a.wb, sp); err == nil {
			out = append(out, data)
		}
	}
	return out
}

// DeleteChart removes a chart by ID from sheetID (undoable).
func (a *App) DeleteChart(sheetID, chartID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.checkSheetEditableLocked(sheetID) != nil {
		return
	}
	_, _ = a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Delete Chart",
		Apply: func(sh *workbook.Sheet) error {
			sh.Charts = slices.DeleteFunc(sh.Charts, func(c workbook.ChartSpec) bool { return c.ID == chartID })
			return nil
		},
	})
}

// --- Name Manager ---

// DefineName adds or updates a workbook-level named range or constant (undoable).
func (a *App) DefineName(name, refersTo string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cs, err := a.history.Execute(a.wb, &command.DefineNameCommand{Name: name, RefersTo: refersTo})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// DeleteName deletes a defined name (undoable).
func (a *App) DeleteName(name string) dto.MutationResponse {
	a.mu.Lock()
	defer a.mu.Unlock()
	if cs, err := a.history.Execute(a.wb, &command.DeleteNameCommand{Name: name}); err == nil {
		return a.mutationRespLocked(cs.SheetID, true)
	}
	return a.mutationRespLocked(a.wb.ActiveSheetID, true)
}

// ListNames returns all workbook-defined names sorted alphabetically.
func (a *App) ListNames() []dto.DefinedNameDTO {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]dto.DefinedNameDTO, 0, len(a.wb.Names))
	for k, v := range a.wb.Names {
		out = append(out, dto.DefinedNameDTO{Name: k, RefersTo: v})
	}
	slices.SortFunc(out, func(x, y dto.DefinedNameDTO) int { return strings.Compare(x.Name, y.Name) })
	return out
}

// --- SQL Console & Macro Sandbox ---

// RunSQL executes an in-memory SQL query against workbook sheets and optionally writes the result to a new sheet.
func (a *App) RunSQL(sqlText string, materialize bool) (dto.SQLQueryResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	res, err := analysis.RunSheetSQL(a.wb, sqlText)
	if err != nil {
		return dto.SQLQueryResponse{}, err
	}
	strRows := make([][]string, len(res.Rows))
	for i, r := range res.Rows {
		strRows[i] = make([]string, len(r))
		for j, v := range r {
			strRows[i][j] = v.DisplayString()
		}
	}

	var newSheetID string
	if materialize {
		sh, err := a.wb.AddSheet(fmt.Sprintf("SQL_%d", len(a.wb.Sheets)+1))
		if err != nil {
			sh, err = a.wb.AddSheet("")
			if err != nil {
				return dto.SQLQueryResponse{}, err
			}
		}
		analysis.WriteSQLResultToSheet(sh, res)
		a.wb.ActiveSheetID = sh.ID
		newSheetID = sh.ID
	}

	cols := res.Columns
	if cols == nil {
		cols = []string{}
	}
	return dto.SQLQueryResponse{
		Columns:    cols,
		Rows:       strRows,
		NewSheetID: newSheetID,
		Meta:       a.workbookMetaLocked(),
	}, nil
}

// RunMacro executes a safe, sandboxed automation script as one undoable BatchCommand.
func (a *App) RunMacro(sheetID, source string) (dto.MacroResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MacroResponse{}, err
	}
	out, err := analysis.RunMacro(a.wb, a.history, sheetID, source)
	if err != nil {
		return dto.MacroResponse{}, err
	}
	logs := out.Logs
	if logs == nil {
		logs = []string{}
	}
	return dto.MacroResponse{
		CommandsApplied: out.CommandsApplied,
		Logs:            logs,
		Meta:            a.workbookMetaLocked(),
	}, nil
}

// --- Crash Recovery ---

// ListRecoverySnapshots returns paths of uncleaned autosave files left after a crash.
func (a *App) ListRecoverySnapshots() ([]string, error) {
	return a.autosave.PendingSnapshots()
}

// RecoverSnapshot opens an autosave recovery snapshot as an untitled dirty workbook.
func (a *App) RecoverSnapshot(path string) (dto.MutationResponse, error) {
	resp, err := a.OpenFile(path)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	a.mu.Lock()
	a.wb.FilePath = ""
	a.mu.Unlock()
	return resp, nil
}

// DiscardRecoverySnapshot removes an unwanted recovery snapshot from disk.
func (a *App) DiscardRecoverySnapshot(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func replaceCaseInsensitive(s, old, replacement string) string {
	if old == "" {
		return s
	}
	lowerS := strings.ToLower(s)
	lowerOld := strings.ToLower(old)
	var b strings.Builder
	pos := 0
	for {
		idx := strings.Index(lowerS[pos:], lowerOld)
		if idx < 0 {
			b.WriteString(s[pos:])
			break
		}
		b.WriteString(s[pos : pos+idx])
		b.WriteString(replacement)
		pos += idx + len(old)
	}
	return b.String()
}

// pasteOperation combines a pasted number with the target cell, like Excel's
// "Paste Special → Operation". Formulas in the target are wrapped, e.g. =(A1*2)+5;
// an empty target counts as 0; a non-numeric source is pasted unchanged.
func pasteOperation(sh *workbook.Sheet, ref coord.CellRef, raw, op string) string {
	parsed := value.ParseUserInput(strings.TrimSpace(raw))
	if parsed.IsFormula || parsed.Value.Kind != value.KindNumber {
		return raw
	}
	src := parsed.Value.Num
	sym := map[string]string{"add": "+", "subtract": "-", "multiply": "*", "divide": "/"}[op]
	if old := sh.RawInputAt(ref); strings.HasPrefix(old, "=") {
		return "=(" + old[1:] + ")" + sym + strconv.FormatFloat(src, 'g', -1, 64)
	}
	cur := sh.ValueAt(ref)
	var base float64
	switch cur.Kind {
	case value.KindNumber:
		base = cur.Num
	case value.KindEmpty:
	default:
		return sh.RawInputAt(ref) // text target: Excel leaves it alone
	}
	var res float64
	switch op {
	case "add":
		res = base + src
	case "subtract":
		res = base - src
	case "multiply":
		res = base * src
	case "divide":
		if src == 0 {
			return "=#DIV/0!"
		}
		res = base / src
	}
	return value.Number(res).DisplayString()
}
