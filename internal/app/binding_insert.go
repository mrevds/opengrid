package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// Bindings behind the Insert ("Вставка") ribbon tab: recommended charts and pivots, pivot charts,
// shapes and text boxes, slicers, timelines and print header/footer.

// RecommendCharts ranks chart types that fit the selected header+data range.
func (a *App) RecommendCharts(sheetID string, r1, c1, r2, c2 int32) ([]analysis.ChartSuggestion, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	return analysis.RecommendCharts(a.wb, sh, rangeOf(r1, c1, r2, c2))
}

// RecommendPivots proposes ready-made pivot layouts for the selected header+data range.
func (a *App) RecommendPivots(sheetID string, r1, c1, r2, c2 int32) ([]analysis.PivotSuggestion, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	return analysis.RecommendPivots(a.wb, sh, rangeOf(r1, c1, r2, c2))
}

// PreviewChart evaluates a chart spec without inserting it (live thumbnails in the Insert tab dialogs).
func (a *App) PreviewChart(spec analysis.ChartSpec) (analysis.ChartData, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if spec.Type == "" {
		spec.Type = analysis.ChartColumn
	}
	if !workbook.ValidChartType(spec.Type) {
		return analysis.ChartData{}, fmt.Errorf("неизвестный тип диаграммы %q", spec.Type)
	}
	return analysis.BuildChartData(a.wb, spec)
}

// PreviewPivot computes a pivot table without creating a sheet and returns its first rows as display text.
func (a *App) PreviewPivot(req dto.PivotRequest, maxRows int) (dto.PivotPreview, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	res, err := analysis.BuildPivot(a.wb, pivotSpecOf(req))
	if err != nil {
		return dto.PivotPreview{}, err
	}
	if maxRows <= 0 {
		maxRows = 12
	}
	out := dto.PivotPreview{Headers: res.Headers, TotalRows: len(res.Rows), Rows: [][]string{}}
	for i, row := range res.Rows {
		// Keep the Grand Total row visible even when the body is cut.
		if i >= maxRows-1 && i != len(res.Rows)-1 {
			continue
		}
		cells := make([]string, len(row))
		for c, v := range row {
			switch {
			case v.Kind == value.KindNumber && res.IsPct:
				cells[c] = numfmt.Format(v, "0.0%")
			case v.Kind == value.KindNumber:
				cells[c] = numfmt.Format(v, "#,##0.##")
			default:
				cells[c] = v.DisplayString()
			}
		}
		out.Rows = append(out.Rows, cells)
	}
	// Chart preview: same cut as CreatePivotChart (no Grand Total row/column, sub-row label skipped).
	firstSeries := 1
	if req.SubRowFieldCol >= 0 {
		firstSeries = 2
	}
	lastCol := len(res.Headers) - 1
	if req.ColFieldCol >= 0 {
		lastCol--
	}
	body := res.Rows
	if len(body) > 0 {
		body = body[:len(body)-1]
	}
	out.Categories = []string{}
	out.Series = []dto.PreviewSeries{}
	for c := firstSeries; c <= lastCol; c++ {
		out.Series = append(out.Series, dto.PreviewSeries{Name: res.Headers[c], Values: make([]float64, 0, len(body))})
	}
	for _, row := range body {
		if len(row) == 0 {
			continue
		}
		out.Categories = append(out.Categories, row[0].DisplayString())
		for i := range out.Series {
			v := 0.0
			if c := firstSeries + i; c < len(row) && row[c].Kind == value.KindNumber {
				v = row[c].Num
			}
			out.Series[i].Values = append(out.Series[i].Values, v)
		}
	}
	return out, nil
}

// CreatePivotChart builds a pivot table on a new sheet and places a live chart of it next to the table
// (the chart covers the pivot body, without the Grand Total row and column). Reversible as one Undo step.
func (a *App) CreatePivotChart(req dto.PivotRequest, chartType string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	res, err := analysis.BuildPivot(a.wb, pivotSpecOf(req))
	if err != nil {
		return dto.MutationResponse{}, err
	}
	pivotName := fmt.Sprintf("Pivot_%d", len(a.wb.Sheets)+1)
	cs, err := a.history.Execute(a.wb, &command.CreateSheetCommand{
		LabelText: "Create Pivot Chart",
		SheetName: pivotName,
		Populate: func(sh *workbook.Sheet) error {
			a.populatePivotSheetLocked(sh, req, res)
			lastCol := int32(len(res.Headers) - 1)
			if req.ColFieldCol >= 0 {
				lastCol-- // trailing Grand Total column
			}
			lastRow := int32(len(res.Rows) - 1) // the last pivot row is Grand Total
			firstSeries := int32(1)
			if req.SubRowFieldCol >= 0 {
				firstSeries = 2
			}
			if lastRow < 1 || lastCol < firstSeries {
				return nil
			}
			ct := workbook.ChartType(chartType)
			if !workbook.ValidChartType(ct) {
				ct = workbook.ChartColumn
			}
			title := res.Headers[0]
			if len(res.Headers) > 1 && req.ColFieldCol < 0 {
				title = res.Headers[1]
			}
			a.nextID++
			chSpec := workbook.ChartSpec{
				ID:        fmt.Sprintf("ch-%d", a.nextID),
				SheetID:   sh.ID,
				Title:     title,
				Type:      ct,
				DataRange: coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: lastRow, Col: lastCol}},
				X:         float64(lastCol+2)*workbook.DefaultColWidth + 70,
				Y:         60,
				Width:     460,
				Height:    290,
			}
			sh.SetChartAnchor(&chSpec)
			sh.Charts = append(sh.Charts, chSpec)
			return nil
		},
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// --- Shapes and text boxes ---

func normalizeShape(sp *workbook.ShapeSpec) error {
	if !workbook.ValidShapeKind(sp.Kind) {
		return fmt.Errorf("неизвестная фигура %q", sp.Kind)
	}
	sp.Width = max(sp.Width, 16)
	sp.Height = max(sp.Height, 2)
	if sp.FontSize <= 0 {
		sp.FontSize = 11
	}
	if len(sp.Text) > 32_000 {
		sp.Text = sp.Text[:32_000]
	}
	return nil
}

// AddShape inserts a text box, rectangle, ellipse, arrow or line on the sheet's floating layer.
func (a *App) AddShape(sheetID string, spec workbook.ShapeSpec) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if err := normalizeShape(&spec); err != nil {
		return dto.MutationResponse{}, err
	}
	a.nextID++
	spec.ID = fmt.Sprintf("shape-%d", a.nextID)
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Insert Shape",
		Apply: func(sh *workbook.Sheet) error {
			sh.SetShapeAnchor(&spec)
			sh.Shapes = append(sh.Shapes, spec)
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// UpdateShape replaces a shape's text and formatting (undoable). Geometry is kept from spec too.
func (a *App) UpdateShape(sheetID string, spec workbook.ShapeSpec) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if err := normalizeShape(&spec); err != nil {
		return dto.MutationResponse{}, err
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Edit Shape",
		Apply: func(sh *workbook.Sheet) error {
			i := slices.IndexFunc(sh.Shapes, func(s workbook.ShapeSpec) bool { return s.ID == spec.ID })
			if i < 0 {
				return fmt.Errorf("фигура не найдена")
			}
			sh.SetShapeAnchor(&spec)
			sh.Shapes[i] = spec
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// UpdateShapeGeometry stores a shape's position and size after a drag or resize.
func (a *App) UpdateShapeGeometry(sheetID, shapeID string, x, y, w, h float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil || sh.Protected {
		return
	}
	for i := range sh.Shapes {
		if sh.Shapes[i].ID == shapeID {
			sh.Shapes[i].X, sh.Shapes[i].Y = max(0, x), max(0, y)
			sh.Shapes[i].Width, sh.Shapes[i].Height = max(16, w), max(2, h)
			sh.SetShapeAnchor(&sh.Shapes[i])
			sh.Touch()
			return
		}
	}
}

// DeleteShape removes a shape (undoable).
func (a *App) DeleteShape(sheetID, shapeID string) (dto.MutationResponse, error) {
	return a.editObjects(sheetID, "Delete Shape", func(sh *workbook.Sheet) {
		sh.Shapes = slices.DeleteFunc(sh.Shapes, func(s workbook.ShapeSpec) bool { return s.ID == shapeID })
	})
}

func (a *App) editObjects(sheetID, label string, del func(sh *workbook.Sheet)) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    label,
		Apply: func(sh *workbook.Sheet) error {
			del(sh)
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// --- Slicers and timelines ---

// slicerTarget resolves a slicer's table and the absolute column of its field.
func slicerTarget(sh *workbook.Sheet, sp workbook.SlicerSpec) (workbook.TableSpec, int32, error) {
	for _, t := range sh.Tables {
		if !strings.EqualFold(t.Name, sp.TableName) {
			continue
		}
		n := t.Range.Normalize()
		for c := n.Start.Col; c <= n.End.Col; c++ {
			if strings.EqualFold(strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: c}).DisplayString()), sp.Field) {
				return t, c, nil
			}
		}
		return t, -1, fmt.Errorf("в таблице %s нет столбца «%s»", t.Name, sp.Field)
	}
	return workbook.TableSpec{}, -1, fmt.Errorf("таблица %s удалена", sp.TableName)
}

// tableDataRows is the table body: everything below the header, minus the total row.
func tableDataRows(t workbook.TableSpec) (int32, int32) {
	n := t.Range.Normalize()
	last := n.End.Row
	if t.HasTotalRow && last > n.Start.Row+1 {
		last--
	}
	return n.Start.Row + 1, last
}

// pivotSlicerTarget resolves a pivot-table slicer's source sheet, source range, and relative/absolute field column.
func (a *App) pivotSlicerTargetLocked(sp workbook.SlicerSpec) (*workbook.Sheet, *workbook.Sheet, coord.RangeRef, int32, int32, error) {
	pSh, err := a.wb.SheetByID(sp.PivotSheetID)
	if err != nil || pSh.Pivot == nil {
		return nil, nil, coord.RangeRef{}, -1, -1, fmt.Errorf("сводная таблица удалена")
	}
	srcSh, err := a.wb.SheetByID(pSh.Pivot.SourceSheetID)
	if err != nil {
		return pSh, nil, coord.RangeRef{}, -1, -1, fmt.Errorf("исходный лист сводной таблицы удалён")
	}
	n := pSh.Pivot.SourceRange.Normalize()
	for c := n.Start.Col; c <= n.End.Col; c++ {
		hdr := strings.TrimSpace(srcSh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: c}).DisplayString())
		if strings.EqualFold(hdr, sp.Field) {
			return pSh, srcSh, n, c - n.Start.Col, c, nil
		}
	}
	return pSh, srcSh, n, -1, -1, fmt.Errorf("в источнике сводной таблицы нет поля «%s»", sp.Field)
}

// ListPivotFields returns the header names of a pivot sheet's source range (for Insert → Slicer on a pivot sheet).
func (a *App) ListPivotFields(sheetID string) ([]string, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	if sh.Pivot == nil {
		return nil, fmt.Errorf("лист «%s» не является сводной таблицей", sh.Name)
	}
	srcSh, err := a.wb.SheetByID(sh.Pivot.SourceSheetID)
	if err != nil {
		return nil, fmt.Errorf("исходный лист сводной таблицы не найден")
	}
	n := sh.Pivot.SourceRange.Normalize()
	var fields []string
	for c := n.Start.Col; c <= n.End.Col; c++ {
		if h := strings.TrimSpace(srcSh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: c}).DisplayString()); h != "" {
			fields = append(fields, h)
		}
	}
	return fields, nil
}

// AddPivotSlicer inserts a slicer or timeline bound to a Pivot Table sheet's source field (undoable).
func (a *App) AddPivotSlicer(sheetID, fieldName, kind string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if sh.Pivot == nil {
		return dto.MutationResponse{}, fmt.Errorf("лист «%s» не является сводной таблицей", sh.Name)
	}
	k := workbook.SlicerKind(kind)
	if k != workbook.SlicerTimeline {
		k = workbook.SlicerValues
	}
	probe := workbook.SlicerSpec{PivotSheetID: sheetID, Field: strings.TrimSpace(fieldName)}
	_, srcSh, n, _, absCol, err := a.pivotSlicerTargetLocked(probe)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if k == workbook.SlicerTimeline {
		dates := 0
		for r := n.Start.Row + 1; r <= n.End.Row && dates == 0; r++ {
			if _, ok := a.cellDateLocked(srcSh, coord.CellRef{Row: r, Col: absCol}); ok {
				dates++
			}
		}
		if dates == 0 {
			return dto.MutationResponse{}, fmt.Errorf("в поле «%s» нет дат — временной шкале нужно поле с датами", probe.Field)
		}
	}
	a.nextID++
	xPos := 420.0 + float64(len(sh.Slicers)%4)*28
	if b, ok := sh.Grid.UsedBounds(); ok {
		xPos = float64(b.End.Col+2)*workbook.DefaultColWidth + 40 + float64(len(sh.Slicers)%4)*28
	}
	spec := workbook.SlicerSpec{
		ID:           fmt.Sprintf("slicer-%d", a.nextID),
		Kind:         k,
		TableName:    sh.Name,
		PivotSheetID: sheetID,
		Field:        probe.Field,
		Caption:      probe.Field,
		X:            xPos,
		Y:            60 + float64(len(sh.Slicers)%4)*24,
		Width:        190,
		Height:       250,
		Level:        "month",
	}
	if k == workbook.SlicerTimeline {
		spec.Width, spec.Height = 420, 130
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Insert Pivot Slicer",
		Apply: func(s *workbook.Sheet) error {
			s.SetSlicerAnchor(&spec)
			s.Slicers = append(s.Slicers, spec)
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// AddSlicer inserts a slicer (kind "slicer") or timeline (kind "timeline") for the column at (row, col).
// On a Pivot Table sheet, creates a pivot slicer; otherwise turns r1..c2 into a structured table if needed.
func (a *App) AddSlicer(sheetID string, row, col, r1, c1, r2, c2 int32, kind string) (dto.MutationResponse, error) {
	a.mu.Lock()
	sh, err := a.wb.SheetByID(sheetID)
	if err == nil && sh.Pivot != nil {
		// Resolve a default field from the pivot's source headers.
		var field string
		if srcSh, sErr := a.wb.SheetByID(sh.Pivot.SourceSheetID); sErr == nil {
			n := sh.Pivot.SourceRange.Normalize()
			if kind == string(workbook.SlicerTimeline) {
				for c := n.Start.Col; c <= n.End.Col && field == ""; c++ {
					for r := n.Start.Row + 1; r <= n.End.Row; r++ {
						if _, ok := a.cellDateLocked(srcSh, coord.CellRef{Row: r, Col: c}); ok {
							field = strings.TrimSpace(srcSh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: c}).DisplayString())
							break
						}
					}
				}
			}
			if field == "" {
				c := n.Start.Col + sh.Pivot.RowFieldCol
				if c >= n.Start.Col && c <= n.End.Col {
					field = strings.TrimSpace(srcSh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: c}).DisplayString())
				}
			}
		}
		a.mu.Unlock()
		if field == "" {
			return dto.MutationResponse{}, fmt.Errorf("не удалось определить поле сводной таблицы для среза")
		}
		return a.AddPivotSlicer(sheetID, field, kind)
	}
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if err != nil {
		return dto.MutationResponse{}, err
	}
	k := workbook.SlicerKind(kind)
	if k != workbook.SlicerTimeline {
		k = workbook.SlicerValues
	}
	ref := coord.CellRef{Row: row, Col: col}
	var table *workbook.TableSpec
	for i := range sh.Tables {
		if sh.Tables[i].Range.Normalize().Contains(ref) {
			table = &sh.Tables[i]
			break
		}
	}
	if table == nil {
		rg := rangeOf(r1, c1, r2, c2)
		if !rg.Contains(ref) {
			return dto.MutationResponse{}, fmt.Errorf("поставьте курсор в таблицу с заголовками")
		}
		name, err := a.createTableLocked(sh, "", rg, false)
		if err != nil {
			return dto.MutationResponse{}, err
		}
		for i := range sh.Tables {
			if sh.Tables[i].Name == name {
				table = &sh.Tables[i]
			}
		}
	}
	tn := table.Range.Normalize()
	field := strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: tn.Start.Row, Col: col}).DisplayString())
	if field == "" {
		return dto.MutationResponse{}, fmt.Errorf("у столбца %s нет заголовка — срезу нужно имя поля", coord.ColToName(col))
	}
	if k == workbook.SlicerTimeline {
		from, to := tableDataRows(*table)
		dates := 0
		for r := from; r <= to && dates == 0; r++ {
			if _, ok := a.cellDateLocked(sh, coord.CellRef{Row: r, Col: col}); ok {
				dates++
			}
		}
		if dates == 0 {
			return dto.MutationResponse{}, fmt.Errorf("в столбце «%s» нет дат — временной шкале нужен столбец с датами", field)
		}
	}
	a.nextID++
	spec := workbook.SlicerSpec{
		ID:        fmt.Sprintf("slicer-%d", a.nextID),
		Kind:      k,
		TableName: table.Name,
		Field:     field,
		Caption:   field,
		X:         float64(tn.End.Col-tn.Start.Col+2)*workbook.DefaultColWidth + 60 + float64(len(sh.Slicers)%4)*24,
		Y:         60 + float64(len(sh.Slicers)%4)*24,
		Width:     190,
		Height:    250,
		Level:     "month",
	}
	if k == workbook.SlicerTimeline {
		spec.Width, spec.Height = 420, 130
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Insert Slicer",
		Apply: func(sh *workbook.Sheet) error {
			sh.SetSlicerAnchor(&spec)
			sh.Slicers = append(sh.Slicers, spec)
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

func (a *App) cellDateLocked(sh *workbook.Sheet, ref coord.CellRef) (time.Time, bool) {
	v := sh.ValueAt(ref)
	if v.IsEmpty() {
		return time.Time{}, false
	}
	if analysis.IsDateCell(a.wb, sh, ref) {
		return analysis.DateOf(v)
	}
	if v.Kind == value.KindString { // text dates like 2026-11-01 or 01.11.2026
		return analysis.DateOf(v)
	}
	return time.Time{}, false
}

// focusFilterOnTable makes the table the sheet's AutoFilter range, dropping filters of another range.
func (a *App) focusFilterOnTable(sh *workbook.Sheet, t workbook.TableSpec) {
	n := t.Range.Normalize()
	if sh.AutoFilterRange != nil && sh.AutoFilterRange.Normalize() == n {
		return
	}
	a.clearRowFiltersLocked(sh)
	sh.AutoFilterRange = &n
}

func (a *App) clearRowFiltersLocked(sh *workbook.Sheet) {
	clear(sh.ColumnFilters)
	for r, p := range sh.RowMeta {
		if p.FilterHidden {
			p.FilterHidden = false
			if p == (workbook.RowProps{}) {
				delete(sh.RowMeta, r)
			} else {
				sh.RowMeta[r] = p
			}
		}
	}
}

func findSlicer(sh *workbook.Sheet, id string) int {
	return slices.IndexFunc(sh.Slicers, func(s workbook.SlicerSpec) bool { return s.ID == id })
}

// SetSlicerSelection filters the slicer's table to rows whose field is one of values; empty values clears it.
func (a *App) SetSlicerSelection(sheetID, slicerID string, values []string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	i := findSlicer(sh, slicerID)
	if i < 0 {
		return dto.MutationResponse{}, fmt.Errorf("срез не найден")
	}
	if sh.Slicers[i].PivotSheetID != "" {
		pSh, _, _, relCol, _, err := a.pivotSlicerTargetLocked(sh.Slicers[i])
		if err != nil {
			return dto.MutationResponse{}, err
		}
		if pSh.Pivot.SlicerFilters == nil {
			pSh.Pivot.SlicerFilters = make(map[int32][]string)
		}
		if len(values) == 0 {
			delete(pSh.Pivot.SlicerFilters, relCol)
		} else {
			pSh.Pivot.SlicerFilters[relCol] = append([]string(nil), values...)
		}
		if err := a.refreshPivotLocked(pSh); err != nil {
			return dto.MutationResponse{}, err
		}
		return a.mutationRespLocked(sheetID, true), nil
	}
	t, col, err := slicerTarget(sh, sh.Slicers[i])
	if err != nil {
		return dto.MutationResponse{}, err
	}
	a.focusFilterOnTable(sh, t)
	if len(values) == 0 {
		delete(sh.ColumnFilters, col)
	} else {
		set := make(map[string]struct{}, len(values))
		for _, v := range values {
			set[v] = struct{}{}
		}
		sh.ColumnFilters[col] = set
	}
	a.reapplyColumnFiltersLocked(sh)
	return a.mutationRespLocked(sheetID, true), nil
}

// SetTimelinePeriod filters a timeline's table to dates within [from, to] ("YYYY-MM", inclusive months);
// empty from clears the filter. level only changes the timeline's zoom (month, quarter, year).
func (a *App) SetTimelinePeriod(sheetID, slicerID, from, to, level string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	i := findSlicer(sh, slicerID)
	if i < 0 {
		return dto.MutationResponse{}, fmt.Errorf("временная шкала не найдена")
	}
	sp := &sh.Slicers[i]
	switch level {
	case "month", "quarter", "year":
		sp.Level = level
	}
	if from != "" && to == "" {
		to = from
	}
	if from > to {
		from, to = to, from
	}
	sp.From, sp.To = from, to
	if sp.PivotSheetID != "" {
		pSh, srcSh, n, relCol, absCol, err := a.pivotSlicerTargetLocked(*sp)
		if err != nil {
			sh.Touch()
			return a.mutationRespLocked(sheetID, true), err
		}
		if pSh.Pivot.SlicerFilters == nil {
			pSh.Pivot.SlicerFilters = make(map[int32][]string)
		}
		if from == "" {
			delete(pSh.Pivot.SlicerFilters, relCol)
		} else {
			seen := map[string]struct{}{}
			var vals []string
			for r := n.Start.Row + 1; r <= n.End.Row; r++ {
				ref := coord.CellRef{Row: r, Col: absCol}
				if d, ok := a.cellDateLocked(srcSh, ref); ok {
					if m := d.Format("2006-01"); m >= from && m <= to {
						ds := srcSh.ValueAt(ref).DisplayString()
						if _, dup := seen[ds]; !dup {
							seen[ds] = struct{}{}
							vals = append(vals, ds)
						}
					}
				}
			}
			pSh.Pivot.SlicerFilters[relCol] = vals
		}
		if err := a.refreshPivotLocked(pSh); err != nil {
			return dto.MutationResponse{}, err
		}
		return a.mutationRespLocked(sheetID, true), nil
	}
	t, col, err := slicerTarget(sh, *sp)
	if err != nil {
		sh.Touch()
		return a.mutationRespLocked(sheetID, true), err
	}
	a.focusFilterOnTable(sh, t)
	if from == "" {
		delete(sh.ColumnFilters, col)
	} else {
		set := map[string]struct{}{}
		r0, r1 := tableDataRows(t)
		for r := r0; r <= r1; r++ {
			ref := coord.CellRef{Row: r, Col: col}
			if d, ok := a.cellDateLocked(sh, ref); ok {
				if m := d.Format("2006-01"); m >= from && m <= to {
					set[sh.ValueAt(ref).DisplayString()] = struct{}{}
				}
			}
		}
		sh.ColumnFilters[col] = set
	}
	a.reapplyColumnFiltersLocked(sh)
	return a.mutationRespLocked(sheetID, true), nil
}

// UpdateSlicerGeometry stores a slicer's position and size after a drag or resize.
func (a *App) UpdateSlicerGeometry(sheetID, slicerID string, x, y, w, h float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return
	}
	if i := findSlicer(sh, slicerID); i >= 0 {
		sh.Slicers[i].X, sh.Slicers[i].Y = max(0, x), max(0, y)
		sh.Slicers[i].Width, sh.Slicers[i].Height = max(140, w), max(90, h)
		sh.SetSlicerAnchor(&sh.Slicers[i])
		sh.Touch()
	}
}

// DeleteSlicer removes a slicer or timeline and clears the filter it applied, as Excel does.
func (a *App) DeleteSlicer(sheetID, slicerID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	sh, err := a.wb.SheetByID(sheetID)
	if err == nil {
		if i := findSlicer(sh, slicerID); i >= 0 {
			if sh.Slicers[i].PivotSheetID != "" {
				if pSh, _, _, relCol, _, pErr := a.pivotSlicerTargetLocked(sh.Slicers[i]); pErr == nil {
					if _, active := pSh.Pivot.SlicerFilters[relCol]; active {
						delete(pSh.Pivot.SlicerFilters, relCol)
						_ = a.refreshPivotLocked(pSh)
					}
				}
			} else if _, col, err := slicerTarget(sh, sh.Slicers[i]); err == nil {
				if _, active := sh.ColumnFilters[col]; active {
					delete(sh.ColumnFilters, col)
					a.reapplyColumnFiltersLocked(sh)
				}
			}
		}
	}
	a.mu.Unlock()
	return a.editObjects(sheetID, "Delete Slicer", func(sh *workbook.Sheet) {
		sh.Slicers = slices.DeleteFunc(sh.Slicers, func(s workbook.SlicerSpec) bool { return s.ID == slicerID })
	})
}

const slicerItemCap = 500

func (a *App) slicerViewLocked(sh *workbook.Sheet, sp workbook.SlicerSpec) dto.SlicerView {
	if sp.PivotSheetID != "" {
		return a.pivotSlicerViewLocked(sp)
	}
	view := dto.SlicerView{Spec: sp, Items: []dto.SlicerItem{}, Periods: []string{}}
	t, col, err := slicerTarget(sh, sp)
	if err != nil {
		view.Error = err.Error()
		return view
	}
	r0, r1 := tableDataRows(t)
	filter, filtered := sh.ColumnFilters[col]
	if sp.Kind == workbook.SlicerTimeline {
		months := map[string]struct{}{}
		for r := r0; r <= r1; r++ {
			if d, ok := a.cellDateLocked(sh, coord.CellRef{Row: r, Col: col}); ok {
				months[d.Format("2006-01")] = struct{}{}
			}
		}
		for m := range months {
			view.Periods = append(view.Periods, m)
		}
		slices.Sort(view.Periods)
		return view
	}
	// A value counts as available when its row survives the filters of the *other* columns.
	visibleByOthers := func(r int32) bool {
		for fc, allowed := range sh.ColumnFilters {
			if fc == col {
				continue
			}
			if _, ok := allowed[sh.ValueAt(coord.CellRef{Row: r, Col: fc}).DisplayString()]; !ok {
				return false
			}
		}
		return true
	}
	avail := map[string]bool{}
	var order []string
	for r := r0; r <= r1 && len(order) < slicerItemCap; r++ {
		s := sh.ValueAt(coord.CellRef{Row: r, Col: col}).DisplayString()
		ok := visibleByOthers(r)
		if seen, exists := avail[s]; !exists {
			order = append(order, s)
			avail[s] = ok
		} else if !seen && ok {
			avail[s] = true
		}
	}
	slices.SortFunc(order, func(x, y string) int {
		if x == "" || y == "" { // "(пусто)" goes last
			return strings.Compare(y, x)
		}
		return strings.Compare(strings.ToLower(x), strings.ToLower(y))
	})
	for _, s := range order {
		_, sel := filter[s]
		view.Items = append(view.Items, dto.SlicerItem{Value: s, Selected: filtered && sel, HasData: avail[s]})
	}
	view.Filtered = filtered
	return view
}

func (a *App) pivotSlicerViewLocked(sp workbook.SlicerSpec) dto.SlicerView {
	view := dto.SlicerView{Spec: sp, Items: []dto.SlicerItem{}, Periods: []string{}}
	pSh, srcSh, n, relCol, absCol, err := a.pivotSlicerTargetLocked(sp)
	if err != nil {
		view.Error = err.Error()
		return view
	}
	r0, r1 := n.Start.Row+1, n.End.Row
	if sp.Kind == workbook.SlicerTimeline {
		months := map[string]struct{}{}
		for r := r0; r <= r1; r++ {
			if d, ok := a.cellDateLocked(srcSh, coord.CellRef{Row: r, Col: absCol}); ok {
				months[d.Format("2006-01")] = struct{}{}
			}
		}
		for m := range months {
			view.Periods = append(view.Periods, m)
		}
		slices.Sort(view.Periods)
		view.Filtered = sp.From != ""
		return view
	}
	filterVals, filtered := pSh.Pivot.SlicerFilters[relCol]
	filterSet := make(map[string]struct{}, len(filterVals))
	for _, v := range filterVals {
		filterSet[v] = struct{}{}
	}
	if len(filterSet) == 0 {
		filtered = false
	}
	visibleByOthers := func(r int32) bool {
		for fc, allowedVals := range pSh.Pivot.SlicerFilters {
			if fc == relCol || len(allowedVals) == 0 {
				continue
			}
			v := srcSh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + fc}).DisplayString()
			if !slices.Contains(allowedVals, v) {
				return false
			}
		}
		return true
	}
	avail := map[string]bool{}
	var order []string
	for r := r0; r <= r1 && len(order) < slicerItemCap; r++ {
		s := srcSh.ValueAt(coord.CellRef{Row: r, Col: absCol}).DisplayString()
		ok := visibleByOthers(r)
		if seen, exists := avail[s]; !exists {
			order = append(order, s)
			avail[s] = ok
		} else if !seen && ok {
			avail[s] = true
		}
	}
	slices.SortFunc(order, func(x, y string) int {
		if x == "" || y == "" {
			return strings.Compare(y, x)
		}
		return strings.Compare(strings.ToLower(x), strings.ToLower(y))
	})
	for _, s := range order {
		_, sel := filterSet[s]
		view.Items = append(view.Items, dto.SlicerItem{Value: s, Selected: filtered && sel, HasData: avail[s]})
	}
	view.Filtered = filtered
	return view
}

// GetSheetObjects returns the floating shapes and slicers (with their buttons' state) of sheetID.
func (a *App) GetSheetObjects(sheetID string) dto.SheetObjects {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := dto.SheetObjects{Shapes: []workbook.ShapeSpec{}, Slicers: []dto.SlicerView{}}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return out
	}
	out.Shapes = append(out.Shapes, sh.Shapes...)
	out.Background = sh.Background
	for _, sp := range sh.Slicers {
		out.Slicers = append(out.Slicers, a.slicerViewLocked(sh, sp))
	}
	return out
}

// --- Header & Footer ---

// SetPageHeaderFooter stores the print header and footer (Excel codes: &L &C &R sections,
// &P page, &N pages, &D date, &T time, &A sheet, &F file). Undoable.
func (a *App) SetPageHeaderFooter(sheetID, header, footer string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if len(header) > 255 || len(footer) > 255 {
		return dto.MutationResponse{}, fmt.Errorf("колонтитул длиннее 255 символов — в .xlsx такой не сохранится")
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Header & Footer",
		Apply: func(sh *workbook.Sheet) error {
			sh.PageHF = workbook.PageHeaderFooter{Header: header, Footer: footer}
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, false), nil
}

// GetPageHeaderFooter returns the sheet's print header and footer codes.
func (a *App) GetPageHeaderFooter(sheetID string) workbook.PageHeaderFooter {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if sh, err := a.wb.SheetByID(sheetID); err == nil {
		return sh.PageHF
	}
	return workbook.PageHeaderFooter{}
}
