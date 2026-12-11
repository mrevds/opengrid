package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/eval"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// Bindings for Wave 3 ("Формулы" ribbon tab): Function Wizard preview, Evaluate Formula stepper,
// Error Checking, Watch Window, and Create Names from Selection.

// PreviewFormula evaluates formula in the context of (sheetID, row, col) without mutating the workbook.
func (a *App) PreviewFormula(sheetID string, row, col int32, formula string) dto.FormulaPreview {
	a.mu.RLock()
	defer a.mu.RUnlock()

	raw := strings.TrimSpace(formula)
	if raw == "" {
		return dto.FormulaPreview{}
	}
	if !strings.HasPrefix(raw, "=") {
		raw = "=" + raw
	}
	expr, err := parser.Parse(raw)
	if err != nil {
		return dto.FormulaPreview{IsError: true, ErrorMsg: "Синтаксическая ошибка формулы"}
	}
	ev := eval.New(nil)
	res := ev.EvalResult(a.wb, sheetID, coord.CellRef{Row: row, Col: col}, expr)
	if res.IsArray {
		top := res.Array.At(0, 0).DisplayString()
		return dto.FormulaPreview{
			Value: fmt.Sprintf("%s (массив %d×%d)", top, res.Array.Rows, res.Array.Cols),
		}
	}
	if res.Scalar.Kind == value.KindError {
		return dto.FormulaPreview{Value: res.Scalar.DisplayString(), IsError: true}
	}
	return dto.FormulaPreview{Value: res.Scalar.DisplayString()}
}

// EvaluateFormulaSteps returns the bottom-up AST evaluation trace for the formula at (row, col).
func (a *App) EvaluateFormulaSteps(sheetID string, row, col int32) ([]eval.Step, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	ref := coord.CellRef{Row: row, Col: col}
	raw := sh.RawInputAt(ref)
	if !strings.HasPrefix(strings.TrimSpace(raw), "=") {
		return nil, fmt.Errorf("в ячейке %s нет формулы", ref.String())
	}
	ev := eval.New(nil)
	return ev.EvaluateSteps(a.wb, sheetID, ref, raw)
}

// CheckSheetErrors scans sheetID for formula errors, text-stored numbers, inconsistent formulas, and empty refs.
func (a *App) CheckSheetErrors(sheetID string) ([]analysis.FormulaIssue, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	return analysis.CheckSheetErrors(a.wb, sh), nil
}

// ConvertTextToNumber converts a text-stored numeric cell into a real number (undoable, respects protection).
func (a *App) ConvertTextToNumber(sheetID string, row, col int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	ref := coord.CellRef{Row: row, Col: col}
	if err := a.checkRangeEditableLocked(sheetID, coord.RangeRef{Start: ref, End: ref}); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	val := sh.ValueAt(ref)
	if val.Kind != value.KindString {
		return a.mutationRespLocked(sheetID, false), nil
	}
	num, ok := analysis.ParseTextNumberCandidate(val.Str)
	if !ok {
		return dto.MutationResponse{}, fmt.Errorf("ячейка %s не содержит числового текста", ref.String())
	}
	raw := strconv.FormatFloat(num, 'g', 15, 64)
	cs, err := a.history.Execute(a.wb, &command.SetCellInputCommand{
		SheetID: sheetID,
		Ref:     ref,
		Raw:     raw,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// --- Watch Window ---

// AddWatch adds (sheetID, row, col) to the workbook's Watch Window and returns the updated live watch list.
func (a *App) AddWatch(sheetID string, row, col int32) ([]dto.WatchItemDTO, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if _, err := a.wb.SheetByID(sheetID); err != nil {
		return nil, err
	}
	for _, w := range a.wb.Watches {
		if w.SheetID == sheetID && w.Row == row && w.Col == col {
			return a.listWatchesLocked(), nil
		}
	}
	a.nextID++
	a.wb.Watches = append(a.wb.Watches, workbook.WatchEntry{
		ID:      fmt.Sprintf("watch-%d", a.nextID),
		SheetID: sheetID,
		Row:     row,
		Col:     col,
	})
	return a.listWatchesLocked(), nil
}

// RemoveWatch removes a watch entry by ID and returns the updated live watch list.
func (a *App) RemoveWatch(watchID string) []dto.WatchItemDTO {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.wb.Watches = slices.DeleteFunc(a.wb.Watches, func(w workbook.WatchEntry) bool { return w.ID == watchID })
	return a.listWatchesLocked()
}

// ListWatches returns all Watch Window entries with their current live-evaluated values and formulas.
func (a *App) ListWatches() []dto.WatchItemDTO {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.listWatchesLocked()
}

func (a *App) listWatchesLocked() []dto.WatchItemDTO {
	out := make([]dto.WatchItemDTO, 0, len(a.wb.Watches))
	for _, w := range a.wb.Watches {
		sh, err := a.wb.SheetByID(w.SheetID)
		if err != nil {
			continue
		}
		ref := coord.CellRef{Row: w.Row, Col: w.Col}
		rec := sh.Grid.GetRecord(ref)
		val := sh.Grid.RecordToValue(rec)
		st := a.wb.Styles.Get(rec.StyleID)
		disp := numfmt.Format(val, st.NumFmt)
		formula := ""
		if rec.FormulaID != 0 {
			formula = sh.RawInputAt(ref)
		}
		out = append(out, dto.WatchItemDTO{
			ID:        w.ID,
			SheetID:   sh.ID,
			SheetName: sh.Name,
			Row:       w.Row,
			Col:       w.Col,
			Addr:      ref.String(),
			Name:      a.findDefinedNameForCellLocked(sh.Name, ref),
			Value:     disp,
			Formula:   formula,
		})
	}
	return out
}

func (a *App) findDefinedNameForCellLocked(sheetName string, ref coord.CellRef) string {
	target1 := coord.QuoteSheetName(sheetName) + "!" + fmt.Sprintf("$%s$%d", coord.ColToName(ref.Col), ref.Row+1)
	target2 := sheetName + "!" + ref.String()
	for name, refersTo := range a.wb.Names {
		clean := strings.TrimPrefix(strings.TrimSpace(refersTo), "=")
		if strings.EqualFold(clean, target1) || strings.EqualFold(clean, target2) {
			return name
		}
	}
	return ""
}

// --- Create Names from Selection ---

// CreateNamesFromSelection creates workbook defined names from header labels along the chosen edges
// of (r1,c1)-(r2,c2), matching Excel's Formulas -> "Create from Selection" (atomic undoable batch).
func (a *App) CreateNamesFromSelection(sheetID string, r1, c1, r2, c2 int32, topRow, leftCol, bottomRow, rightCol bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	rg := rangeOf(r1, c1, r2, c2).Normalize()
	if !topRow && !leftCol && !bottomRow && !rightCol {
		return dto.MutationResponse{}, fmt.Errorf("выберите хотя бы одну границу для имён")
	}

	dataR1, dataR2 := rg.Start.Row, rg.End.Row
	dataC1, dataC2 := rg.Start.Col, rg.End.Col
	if topRow {
		dataR1++
	}
	if bottomRow {
		dataR2--
	}
	if leftCol {
		dataC1++
	}
	if rightCol {
		dataC2--
	}
	if dataR1 > dataR2 || dataC1 > dataC2 {
		return dto.MutationResponse{}, fmt.Errorf("выделенный диапазон слишком мал для создания имён")
	}

	sheetPrefix := coord.QuoteSheetName(sh.Name) + "!"
	absRange := func(sr, sc, er, ec int32) string {
		if sr == er && sc == ec {
			return fmt.Sprintf("%s$%s$%d", sheetPrefix, coord.ColToName(sc), sr+1)
		}
		return fmt.Sprintf("%s$%s$%d:$%s$%d", sheetPrefix, coord.ColToName(sc), sr+1, coord.ColToName(ec), er+1)
	}

	var cmds []command.Command
	addName := func(label string, refersTo string) {
		clean := sanitizeExcelName(label)
		if clean == "" {
			return
		}
		if workbook.ValidateDefinedName(clean) != nil {
			return
		}
		cmds = append(cmds, &command.DefineNameCommand{Name: clean, RefersTo: refersTo})
	}

	if topRow {
		for c := dataC1; c <= dataC2; c++ {
			addName(sh.ValueAt(coord.CellRef{Row: rg.Start.Row, Col: c}).DisplayString(), absRange(dataR1, c, dataR2, c))
		}
	}
	if bottomRow {
		for c := dataC1; c <= dataC2; c++ {
			addName(sh.ValueAt(coord.CellRef{Row: rg.End.Row, Col: c}).DisplayString(), absRange(dataR1, c, dataR2, c))
		}
	}
	if leftCol {
		for r := dataR1; r <= dataR2; r++ {
			addName(sh.ValueAt(coord.CellRef{Row: r, Col: rg.Start.Col}).DisplayString(), absRange(r, dataC1, r, dataC2))
		}
	}
	if rightCol {
		for r := dataR1; r <= dataR2; r++ {
			addName(sh.ValueAt(coord.CellRef{Row: r, Col: rg.End.Col}).DisplayString(), absRange(r, dataC1, r, dataC2))
		}
	}

	if len(cmds) == 0 {
		return dto.MutationResponse{}, fmt.Errorf("не найдено подходящих текстовых заголовков для создания имён")
	}
	cs, err := a.history.Execute(a.wb, &command.BatchCommand{
		Name:     "Create Names from Selection",
		Commands: cmds,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// sanitizeExcelName turns a cell header string (e.g. "Выручка 2026" or "Q1-Sales") into a valid Excel name.
func sanitizeExcelName(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range trimmed {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '.':
			b.WriteRune(r)
		case unicode.IsSpace(r) || r == '-' || r == '/' || r == '\\':
			b.WriteByte('_')
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	runes := []rune(out)
	if len(runes) == 0 {
		return ""
	}
	if !unicode.IsLetter(runes[0]) && runes[0] != '_' {
		out = "_" + out
	}
	if workbook.ValidateDefinedName(out) != nil {
		out = "_" + out
	}
	return out
}
