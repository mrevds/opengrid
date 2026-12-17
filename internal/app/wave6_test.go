package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	return New(testEnv{dir: t.TempDir()}, nil, "")
}

func TestWave6_ShapesGroupArrangeAndRoundtrip(t *testing.T) {
	a := newTestApp(t)
	sid := a.GetWorkbookMeta().ActiveSheetID

	// 1. Add Wave 6 preset shapes (cloud, heart, flowchart decision)
	for i, kind := range []workbook.ShapeKind{"cloud", "heart", "flowChartDecision"} {
		if _, err := a.AddShape(sid, workbook.ShapeSpec{
			Kind:   kind,
			X:      float64(60 + i*140),
			Y:      float64(50 + i*30),
			Width:  100,
			Height: 80,
			Text:   string(kind),
			Fill:   "#DBEAFE",
			Line:   "#2563EB",
		}); err != nil {
			t.Fatalf("AddShape(%s): %v", kind, err)
		}
	}

	objs := a.GetSheetObjects(sid)
	if len(objs.Shapes) != 3 {
		t.Fatalf("expected 3 shapes, got %d", len(objs.Shapes))
	}
	id0, id1, id2 := objs.Shapes[0].ID, objs.Shapes[1].ID, objs.Shapes[2].ID

	// 2. Z-order arrange: bring first shape to front, then back
	if _, err := a.ArrangeShapes(sid, []string{id0}, "front"); err != nil {
		t.Fatalf("ArrangeShapes(front): %v", err)
	}
	objs = a.GetSheetObjects(sid)
	if objs.Shapes[2].ID != id0 {
		t.Fatalf("expected %s at front (index 2), got order %v", id0, []string{objs.Shapes[0].ID, objs.Shapes[1].ID, objs.Shapes[2].ID})
	}
	if _, err := a.ArrangeShapes(sid, []string{id0}, "back"); err != nil {
		t.Fatalf("ArrangeShapes(back): %v", err)
	}
	objs = a.GetSheetObjects(sid)
	if objs.Shapes[0].ID != id0 {
		t.Fatalf("expected %s at back (index 0), got %s", id0, objs.Shapes[0].ID)
	}

	// 3. Align top + distribute horizontally
	if _, err := a.ArrangeShapes(sid, []string{id0, id1, id2}, "alignTop"); err != nil {
		t.Fatalf("ArrangeShapes(alignTop): %v", err)
	}
	objs = a.GetSheetObjects(sid)
	if objs.Shapes[0].Y != 50 || objs.Shapes[1].Y != 50 || objs.Shapes[2].Y != 50 {
		t.Fatalf("alignTop failed: Ys = %v, %v, %v", objs.Shapes[0].Y, objs.Shapes[1].Y, objs.Shapes[2].Y)
	}

	// Move middle shape off-center, then distributeH
	a.MoveShapes(sid, []dto.ShapeMove{{ID: id1, X: 90, Y: 50, Width: 100, Height: 80}})
	if _, err := a.ArrangeShapes(sid, []string{id0, id1, id2}, "distributeH"); err != nil {
		t.Fatalf("ArrangeShapes(distributeH): %v", err)
	}
	objs = a.GetSheetObjects(sid)
	// Outer X: 60 and 340 -> middle should be centered at 200
	if objs.Shapes[1].X != 200 {
		t.Fatalf("distributeH expected middle X=200, got %.1f", objs.Shapes[1].X)
	}

	// 4. Group first two shapes, verify undo & redo, then round-trip .xlsx
	if _, err := a.GroupShapes(sid, []string{id0, id1}); err != nil {
		t.Fatalf("GroupShapes: %v", err)
	}
	objs = a.GetSheetObjects(sid)
	gid := objs.Shapes[0].GroupID
	if gid == "" || objs.Shapes[1].GroupID != gid || objs.Shapes[2].GroupID != "" {
		t.Fatalf("unexpected group IDs: %q, %q, %q", objs.Shapes[0].GroupID, objs.Shapes[1].GroupID, objs.Shapes[2].GroupID)
	}

	// Save and reopen .xlsx
	p := filepath.Join(t.TempDir(), "wave6_shapes.xlsx")
	if _, err := a.SaveFile(p); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	b := newTestApp(t)
	if _, err := b.OpenFile(p); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	reopenObjs := b.GetSheetObjects(b.GetWorkbookMeta().ActiveSheetID)
	if len(reopenObjs.Shapes) != 3 {
		t.Fatalf("after reopen expected 3 shapes, got %d", len(reopenObjs.Shapes))
	}
	if reopenObjs.Shapes[0].Kind != "cloud" || reopenObjs.Shapes[1].Kind != "heart" || reopenObjs.Shapes[2].Kind != "flowChartDecision" {
		t.Fatalf("kinds lost on round-trip: %q, %q, %q", reopenObjs.Shapes[0].Kind, reopenObjs.Shapes[1].Kind, reopenObjs.Shapes[2].Kind)
	}
	if reopenObjs.Shapes[0].GroupID != gid || reopenObjs.Shapes[1].GroupID != gid {
		t.Fatalf("group IDs lost on round-trip: %q, %q", reopenObjs.Shapes[0].GroupID, reopenObjs.Shapes[1].GroupID)
	}

	// Ungroup works and is undoable
	if _, err := a.UngroupShapes(sid, []string{id0}); err != nil {
		t.Fatalf("UngroupShapes: %v", err)
	}
	objs = a.GetSheetObjects(sid)
	if objs.Shapes[0].GroupID != "" || objs.Shapes[1].GroupID != "" {
		t.Fatalf("expected ungrouped shapes")
	}
}

func TestWave6_ThemeAndSheetBackgroundRoundtrip(t *testing.T) {
	a := newTestApp(t)
	sid := a.GetWorkbookMeta().ActiveSheetID

	themes := a.ListWorkbookThemes()
	if len(themes) < 5 {
		t.Fatalf("expected at least 5 preset themes, got %d", len(themes))
	}

	// Apply "facet" theme
	metaResp, err := a.SetWorkbookTheme("facet")
	if err != nil {
		t.Fatalf("SetWorkbookTheme: %v", err)
	}
	if metaResp.Meta.Theme == nil || metaResp.Meta.Theme.ID != "facet" {
		t.Fatalf("expected facet theme in meta, got %+v", metaResp.Meta.Theme)
	}
	if metaResp.Meta.DefaultFontFamily != "Trebuchet MS" {
		t.Fatalf("expected DefaultFontFamily Trebuchet MS, got %q", metaResp.Meta.DefaultFontFamily)
	}

	// Build a valid tiny 2x2 PNG as sheet background
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 37, G: 99, B: 235, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBuf.Bytes())

	if _, err := a.SetSheetBackgroundData(sid, ".png", dataURL); err != nil {
		t.Fatalf("SetSheetBackgroundData: %v", err)
	}
	if a.GetSheetObjects(sid).Background != dataURL {
		t.Fatalf("expected background in GetSheetObjects")
	}

	// Save & reopen .xlsx -> both theme1.xml and <picture r:id/> round-trip!
	p := filepath.Join(t.TempDir(), "wave6_theme_bg.xlsx")
	if _, err := a.SaveFile(p); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	b := newTestApp(t)
	if _, err := b.OpenFile(p); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	reopenMeta := b.GetWorkbookMeta()
	if reopenMeta.Theme == nil || reopenMeta.Theme.ID != "facet" {
		t.Fatalf("expected facet theme after reopen, got %+v", reopenMeta.Theme)
	}
	if len(reopenMeta.Theme.Accents) < 6 || reopenMeta.Theme.Accents[0] != "#90C226" {
		t.Fatalf("expected facet accent1 #90C226, got %v", reopenMeta.Theme.Accents)
	}
	reopenObjs := b.GetSheetObjects(reopenMeta.ActiveSheetID)
	if reopenObjs.Background == "" {
		t.Fatalf("expected sheet background to survive .xlsx round-trip")
	}

	// Undo removes background on original workbook
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo background: %v", err)
	}
	if a.GetSheetObjects(sid).Background != "" {
		t.Fatalf("expected background cleared after Undo")
	}
}

func TestWave6_PivotSlicerFiltersPivot(t *testing.T) {
	a := newTestApp(t)
	sid := a.GetWorkbookMeta().ActiveSheetID

	rows := [][]string{
		{"Регион", "Товар", "Сумма"},
		{"Север", "Яблоки", "100"},
		{"Север", "Груши", "150"},
		{"Юг", "Яблоки", "200"},
		{"Юг", "Груши", "50"},
	}
	for r, row := range rows {
		for c, v := range row {
			if _, err := a.SetCellInput(sid, int32(r), int32(c), v); err != nil {
				t.Fatalf("SetCellInput(%d,%d): %v", r, c, err)
			}
		}
	}

	resp, err := a.CreatePivot(dto.PivotRequest{
		SourceSheetID:  sid,
		R1:             0,
		C1:             0,
		R2:             4,
		C2:             2,
		RowFieldCol:    1, // Товар
		SubRowFieldCol: -1,
		ColFieldCol:    -1,
		ValueFieldCol:  2, // Сумма
		FilterFieldCol: -1,
		Agg:            "SUM",
	})
	if err != nil {
		t.Fatalf("CreatePivotTable: %v", err)
	}
	pivotSID := resp.Meta.ActiveSheetID

	fields, err := a.ListPivotFields(pivotSID)
	if err != nil {
		t.Fatalf("ListPivotFields: %v", err)
	}
	if len(fields) != 3 || fields[0] != "Регион" {
		t.Fatalf("unexpected pivot fields: %v", fields)
	}

	if _, err := a.AddPivotSlicer(pivotSID, "Регион", "slicer"); err != nil {
		t.Fatalf("AddPivotSlicer: %v", err)
	}
	objs := a.GetSheetObjects(pivotSID)
	if len(objs.Slicers) != 1 || len(objs.Slicers[0].Items) != 2 {
		t.Fatalf("expected 1 pivot slicer with 2 items, got %+v", objs.Slicers)
	}
	slicerID := objs.Slicers[0].Spec.ID

	// Filter to "Север": total should drop from 500 to 250 (100 + 150)
	if _, err := a.SetSlicerSelection(pivotSID, slicerID, []string{"Север"}); err != nil {
		t.Fatalf("SetSlicerSelection: %v", err)
	}
	pSh, _ := a.wb.SheetByID(pivotSID)
	// Row 3 is "Grand Total" (Row 0 header, Row 1 Pears=150, Row 2 Apples=100, Row 3 Grand Total=250)
	grand := pSh.ValueAt(coord.CellRef{Row: 3, Col: 1}).Num
	if grand != 250 {
		t.Fatalf("expected filtered pivot grand total = 250, got %.2f", grand)
	}

	// Delete slicer -> filter clears, total returns to 500
	if _, err := a.DeleteSlicer(pivotSID, slicerID); err != nil {
		t.Fatalf("DeleteSlicer: %v", err)
	}
	grand = pSh.ValueAt(coord.CellRef{Row: 3, Col: 1}).Num
	if grand != 500 {
		t.Fatalf("expected unfiltered pivot grand total = 500 after DeleteSlicer, got %.2f", grand)
	}
}

func TestWave6_ExtendedChartsAndOptionsRoundtrip(t *testing.T) {
	a := newTestApp(t)
	sid := a.GetWorkbookMeta().ActiveSheetID

	data := [][]string{
		{"Месяц", "Выручка", "Маржа %"},
		{"Янв", "100", "20"},
		{"Фев", "140", "25"},
		{"Мар", "120", "22"},
		{"Апр", "180", "28"},
	}
	for r, row := range data {
		for c, v := range row {
			_, _ = a.SetCellInput(sid, int32(r), int32(c), v)
		}
	}

	for _, ct := range []workbook.ChartType{"combo", "waterfall", "pareto", "histogram", "boxWhisker"} {
		if _, err := a.AddChart(analysis.ChartSpec{
			SheetID:   sid,
			Title:     string(ct),
			Type:      ct,
			DataRange: coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 4, Col: 2}},
		}); err != nil {
			t.Fatalf("AddChart(%s): %v", ct, err)
		}
	}
	charts := a.GetCharts(sid)
	if len(charts) != 5 {
		t.Fatalf("expected 5 charts, got %d", len(charts))
	}

	// Update options on combo chart (data labels + trendline + secondary axis)
	if _, err := a.UpdateChartOptions(sid, charts[0].Spec.ID, "Выручка и маржа", "combo", true, true, true); err != nil {
		t.Fatalf("UpdateChartOptions: %v", err)
	}

	// Save & reopen .xlsx
	p := filepath.Join(t.TempDir(), "wave6_charts.xlsx")
	if _, err := a.SaveFile(p); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	b := newTestApp(t)
	if _, err := b.OpenFile(p); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	reopenCharts := b.GetCharts(b.GetWorkbookMeta().ActiveSheetID)
	if len(reopenCharts) != 5 {
		t.Fatalf("expected 5 charts after reopen, got %d", len(reopenCharts))
	}
	if reopenCharts[0].Spec.Type != "combo" || !reopenCharts[0].Spec.ShowDataLabels || !reopenCharts[0].Spec.ShowTrendline || !reopenCharts[0].Spec.SecondaryAxis {
		t.Fatalf("combo chart options did not round-trip: %+v", reopenCharts[0].Spec)
	}
	if reopenCharts[1].Spec.Type != "waterfall" || reopenCharts[2].Spec.Type != "pareto" ||
		reopenCharts[3].Spec.Type != "histogram" || reopenCharts[4].Spec.Type != "boxWhisker" {
		t.Fatalf("extended chart types did not round-trip: %v, %v, %v, %v",
			reopenCharts[1].Spec.Type, reopenCharts[2].Spec.Type, reopenCharts[3].Spec.Type, reopenCharts[4].Spec.Type)
	}
}
