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
	return a.mutationRespLocked(a.wb.ActiveSheetID, true)
}

// DuplicateSheet clones sheetID as a new tab (undoable).
func (a *App) DuplicateSheet(sheetID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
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
	if sh.Pivot == nil {
		return dto.MutationResponse{}, fmt.Errorf("app: sheet %q is not a pivot table", sh.Name)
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
	})
	if err != nil {
		return dto.MutationResponse{}, err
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
	return a.mutationRespLocked(sheetID, true), nil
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
			sh.Charts[i].X = x
			sh.Charts[i].Y = y
			sh.Charts[i].Width = max(240, w)
			sh.Charts[i].Height = max(160, h)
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
	isPct := strings.Contains(cur, "%")
	decimals := 0
	if dot := strings.IndexByte(cur, '.'); dot >= 0 {
		for i := dot + 1; i < len(cur); i++ {
			if cur[i] == '0' || cur[i] == '#' {
				decimals++
			}
		}
	} else if cur == "" || strings.EqualFold(cur, "General") {
		decimals = 2
	}
	next := decimals + delta
	if next < 0 {
		next = 0
	}
	if next > 8 {
		next = 8
	}
	frac := ""
	if next > 0 {
		frac = "." + strings.Repeat("0", next)
	}
	if isPct {
		return "0" + frac + "%"
	}
	return "#,##0" + frac
}
