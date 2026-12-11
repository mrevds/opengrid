package app

import (
	"fmt"
	"strings"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/io/printio"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// GetCellStyle returns the resolved Style of (row, col) so the toolbar reflects active toggle states.
func (a *App) GetCellStyle(sheetID string, row, col int32) (style.Style, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return style.Style{}, err
	}
	rec := sh.Grid.GetRecord(coord.CellRef{Row: row, Col: col})
	return a.wb.Styles.Get(rec.StyleID), nil
}

// AdjustDecimals increases (delta > 0) or decreases (delta < 0) decimal places in the cell range's number format.
func (a *App) AdjustDecimals(sheetID string, r1, c1, r2, c2 int32, delta int) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cs, err := a.history.Execute(a.wb, &command.PatchRangeStyleCommand{
		SheetID: sheetID,
		Range:   coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}},
		Desc:    "Adjust Decimals",
		Patch: func(s style.Style) style.Style {
			s.NumFmt = shiftFormatDecimals(s.NumFmt, delta)
			return s
		},
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// ClearFormatting resets all cell styles in (r1,c1)-(r2,c2) back to DefaultStyle while keeping values/formulas.
func (a *App) ClearFormatting(sheetID string, r1, c1, r2, c2 int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cs, err := a.history.Execute(a.wb, &command.PatchRangeStyleCommand{
		SheetID: sheetID,
		Range:   coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}},
		Desc:    "Clear Formatting",
		Patch:   func(_ style.Style) style.Style { return style.Style{} },
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// AutoFillDownAdjacent implements Excel's double-click Fill Handle: finds the last contiguous row
// in the adjacent left (or right) column and fills down automatically.
func (a *App) AutoFillDownAdjacent(sheetID string, r1, c1, r2, c2 int32) (dto.MutationResponse, error) {
	a.mu.RLock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		a.mu.RUnlock()
		return dto.MutationResponse{}, err
	}
	adjCol := c1 - 1
	if adjCol < 0 {
		adjCol = c2 + 1
	}
	lastRow := r2
	for r := r2 + 1; r < coord.MaxRows; r++ {
		rec := sh.Grid.GetRecord(coord.CellRef{Row: r, Col: adjCol})
		if rec.Kind == value.KindEmpty && rec.FormulaID == 0 {
			break
		}
		lastRow = r
	}
	a.mu.RUnlock()

	if lastRow <= r2 {
		return a.GetWorkbookMetaAsMutation(), nil
	}
	return a.AutoFill(sheetID, r1, c1, r2, c2, r1, c1, lastRow, c2)
}

// TraceCell returns same-sheet precedents and dependents for Formula Auditing arrows.
func (a *App) TraceCell(sheetID string, row, col int32) dto.TraceResult {
	a.mu.RLock()
	defer a.mu.RUnlock()
	origin := coord.CellRef{Row: row, Col: col}
	prec, deps := a.engine.TraceCell(sheetID, origin)
	if prec == nil {
		prec = []coord.CellRef{}
	}
	if deps == nil {
		deps = []coord.CellRef{}
	}
	return dto.TraceResult{
		Origin:     origin,
		Precedents: prec,
		Dependents: deps,
	}
}

// SetAutoRecalc switches between Automatic and Manual (F9) formula recalculation.
func (a *App) SetAutoRecalc(enabled bool) dto.WorkbookMeta {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.engine.AutoRecalc = enabled
	if enabled {
		a.engine.RecalcAll(a.wb)
	}
	return a.workbookMetaLocked()
}

// RecalcNow forces a full workbook recalculation (F9).
func (a *App) RecalcNow() dto.MutationResponse {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.engine.RecalcAll(a.wb)
	if !a.engine.AutoRecalc {
		// Data tables are part of F9 in manual mode: refresh them with recalculation briefly on.
		a.engine.AutoRecalc = true
		a.recomputeDataTablesLocked()
		a.engine.AutoRecalc = false
	}
	return a.mutationRespLocked(a.wb.ActiveSheetID, true)
}

// DuplicateSheet clones sheetID as a new tab (undoable).
func (a *App) DuplicateSheet(sheetID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.MutationResponse{}, err
	}
	cs, err := a.history.Execute(a.wb, &command.DuplicateSheetCommand{SourceSheetID: sheetID})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// MoveSheet shifts a sheet tab left (-1) or right (+1) (undoable).
func (a *App) MoveSheet(sheetID string, delta int) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.MutationResponse{}, err
	}
	cs, err := a.history.Execute(a.wb, &command.MoveSheetCommand{SheetID: sheetID, Delta: delta})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, false), nil
}

// SetSheetTabColor sets an accent color stripe on a sheet tab.
func (a *App) SetSheetTabColor(sheetID, color string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	sh.TabColor = strings.TrimSpace(color)
	sh.Touch()
	return a.mutationRespLocked(sheetID, false), nil
}

// RefreshPivot rebuilds a Pivot Table sheet from its persisted PivotMeta specification.
func (a *App) RefreshPivot(sheetID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if err := a.refreshPivotLocked(sh); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

func (a *App) refreshPivotLocked(sh *workbook.Sheet) error {
	if sh.Pivot == nil {
		return fmt.Errorf("app: sheet %q is not a pivot table", sh.Name)
	}
	var sf map[int32]map[string]struct{}
	if len(sh.Pivot.SlicerFilters) > 0 {
		sf = make(map[int32]map[string]struct{}, len(sh.Pivot.SlicerFilters))
		for colOff, vals := range sh.Pivot.SlicerFilters {
			if len(vals) == 0 {
				continue
			}
			m := make(map[string]struct{}, len(vals))
			for _, v := range vals {
				m[v] = struct{}{}
			}
			sf[colOff] = m
		}
	}
	res, err := analysis.BuildPivot(a.wb, analysis.PivotSpec{
		SourceSheetID:  sh.Pivot.SourceSheetID,
		SourceRange:    sh.Pivot.SourceRange,
		RowFieldCol:    sh.Pivot.RowFieldCol,
		HasSubRow:      sh.Pivot.SubRowFieldCol >= 0,
		SubRowFieldCol: sh.Pivot.SubRowFieldCol,
		ColFieldCol:    sh.Pivot.ColFieldCol,
		ValueFieldCol:  sh.Pivot.ValueFieldCol,
		FilterFieldCol: sh.Pivot.FilterFieldCol,
		FilterValue:    sh.Pivot.FilterValue,
		Agg:            analysis.AggFunc(sh.Pivot.Agg),
		ShowAs:         sh.Pivot.ShowAs,
		DateGroup:      sh.Pivot.DateGroup,
		SlicerFilters:  sf,
	})
	if err != nil {
		return err
	}
	// Clear previous pivot output and write fresh aggregation.
	if b, ok := sh.Grid.UsedBounds(); ok {
		for r := b.Start.Row; r <= b.End.Row; r++ {
			for c := b.Start.Col; c <= b.End.Col; c++ {
				sh.Grid.SetValue(coord.CellRef{Row: r, Col: c}, value.Empty())
			}
		}
	}
	analysis.WritePivotToSheet(sh, coord.CellRef{Row: 0, Col: 0}, res)
	if res.IsPct {
		a.applyPivotPctFormatLocked(sh, res)
	}
	// Keep any pivot chart anchored at A1 synchronized with the refreshed pivot row count (excluding Grand Total row).
	if len(res.Headers) >= 2 && len(res.Rows) >= 1 {
		lastDataRow := int32(len(res.Rows))
		if len(res.Rows) >= 2 {
			lastDataRow = int32(len(res.Rows) - 1)
		}
		lastCol := int32(len(res.Headers) - 1)
		for i := range sh.Charts {
			if sh.Charts[i].DataRange.Start.Row == 0 && sh.Charts[i].DataRange.Start.Col == 0 {
				sh.Charts[i].DataRange.End = coord.CellRef{Row: lastDataRow, Col: lastCol}
			}
		}
	}
	sh.Touch()
	return nil
}

// UpdateChartGeometry persists a chart's position and size after user drag/resize.
func (a *App) UpdateChartGeometry(sheetID, chartID string, x, y, w, h float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return
	}
	for i := range sh.Charts {
		if sh.Charts[i].ID == chartID {
			sh.Charts[i].X = max(0, x)
			sh.Charts[i].Y = max(0, y)
			sh.Charts[i].Width = max(240, w)
			sh.Charts[i].Height = max(160, h)
			sh.SetChartAnchor(&sh.Charts[i])
			sh.Touch()
			return
		}
	}
}

// ExportPrintHTML renders sheetID as a standalone print-ready HTML document for Ctrl+P / PDF export.
func (a *App) ExportPrintHTML(sheetID string) (string, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return "", err
	}
	return printio.RenderSheetHTML(a.wb, sh), nil
}

func shiftFormatDecimals(cur string, delta int) string {
	trimmed := strings.TrimSpace(cur)
	if trimmed == "" || strings.EqualFold(trimmed, "General") {
		next := max(0, min(8, 2+delta))
		if next == 0 {
			return "#,##0"
		}
		return "#,##0." + strings.Repeat("0", next)
	}
	sections := strings.Split(trimmed, ";")
	changed := false
	for idx, sec := range sections {
		if updated, ok := shiftSectionDecimals(sec, delta); ok {
			sections[idx] = updated
			changed = true
		}
	}
	if !changed {
		next := max(0, min(8, 2+delta))
		if next == 0 {
			return "#,##0"
		}
		return "#,##0." + strings.Repeat("0", next)
	}
	return strings.Join(sections, ";")
}

// shiftSectionDecimals adjusts the decimal digit count inside one Excel number format section
// while preserving currency symbols (₽, $, €), colors ([Red]), parentheses, and suffixes (%).
func shiftSectionDecimals(sec string, delta int) (string, bool) {
	inQuote := false
	inBracket := false
	tokStart := -1
	tokEnd := -1
	for i := 0; i < len(sec); i++ {
		ch := sec[i]
		if ch == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			continue
		}
		if ch == '[' {
			inBracket = true
			continue
		}
		if ch == ']' {
			inBracket = false
			continue
		}
		if inBracket {
			continue
		}
		if ch == '\\' && i+1 < len(sec) {
			i++
			continue
		}
		isNumChar := ch == '0' || ch == '#' || ch == ',' || ch == '.'
		if isNumChar {
			if tokStart < 0 {
				tokStart = i
			}
			tokEnd = i + 1
		} else if tokStart >= 0 {
			break
		}
	}
	if tokStart < 0 {
		return sec, false
	}
	token := sec[tokStart:tokEnd]
	intPart := token
	decimals := 0
	if dot := strings.IndexByte(token, '.'); dot >= 0 {
		intPart = token[:dot]
		for i := dot + 1; i < len(token); i++ {
			if token[i] == '0' || token[i] == '#' {
				decimals++
			}
		}
	}
	next := max(0, min(8, decimals+delta))
	frac := ""
	if next > 0 {
		frac = "." + strings.Repeat("0", next)
	}
	return sec[:tokStart] + intPart + frac + sec[tokEnd:], true
}
