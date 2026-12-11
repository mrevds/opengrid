package app

import (
	"slices"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

// ledger fills A1:D7 with a small journal: Дата | Контрагент | Сумма | Статья.
func ledger(t *testing.T, a *App) string {
	t.Helper()
	sid := a.GetWorkbookMeta().ActiveSheetID
	rows := [][]string{
		{"Дата", "Контрагент", "Сумма", "Статья"},
		{"2026-10-03", "Альфа", "100", "Аренда"},
		{"2026-10-15", "Бета", "250", "Связь"},
		{"2026-11-02", "Альфа", "-40", "Аренда"},
		{"2026-11-20", "Гамма", "300", "Связь"},
		{"2026-12-01", "Бета", "75", "Аренда"},
		{"2026-12-09", "Альфа", "60", "Связь"},
	}
	for r, row := range rows {
		for c, v := range row {
			if _, err := a.SetCellInput(sid, int32(r), int32(c), v); err != nil {
				t.Fatal(err)
			}
		}
	}
	return sid
}

func visibleRows(a *App, sid string, from, to int32) []int32 {
	sh, _ := a.wb.SheetByID(sid)
	var out []int32
	for r := from; r <= to; r++ {
		if !sh.RowMeta[r].EffectiveHidden() {
			out = append(out, r)
		}
	}
	return out
}

func TestRecommendChartsAndPivots(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := ledger(t, a)

	// Dates in the first column → a line chart comes first.
	charts, err := a.RecommendCharts(sid, 0, 0, 6, 2)
	if err != nil || len(charts) == 0 || charts[0].Type != workbook.ChartLine || charts[0].Title != "Динамика: Сумма" {
		t.Fatalf("dates → line first; got %+v, %v", charts, err)
	}
	if _, err := a.RecommendCharts(sid, 0, 0, 6, 1); err == nil {
		t.Error("labels without numbers must be refused")
	}
	_, _ = a.SetCellInput(sid, 0, 5, "Месяц")
	for r, v := range []string{"Окт", "Ноя", "Дек"} {
		_, _ = a.SetCellInput(sid, int32(r+1), 5, v)
		_, _ = a.SetCellInput(sid, int32(r+1), 6, []string{"10", "20", "30"}[r])
	}
	_, _ = a.SetCellInput(sid, 0, 6, "Выручка")
	charts, err = a.RecommendCharts(sid, 0, 5, 3, 6)
	if err != nil || len(charts) == 0 || charts[0].Type != workbook.ChartPie {
		t.Fatalf("3 positive categories, one series → pie first; got %+v, %v", charts, err)
	}

	pivots, err := a.RecommendPivots(sid, 0, 0, 6, 3)
	if err != nil || len(pivots) == 0 {
		t.Fatalf("RecommendPivots: %+v, %v", pivots, err)
	}
	first := pivots[0]
	if first.Agg != "SUM" || first.Value != 2 {
		t.Fatalf("first suggestion should total «Сумма»: %+v", first)
	}
	hasMonthly := slices.ContainsFunc(pivots, func(p analysis.PivotSuggestion) bool { return p.DateGrp == "month" && p.RowField == 0 })
	if !hasMonthly {
		t.Errorf("expected a by-month suggestion on the date column: %+v", pivots)
	}
}

func TestCreatePivotChartSkipsGrandTotal(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := ledger(t, a)
	resp, err := a.CreatePivotChart(dto.PivotRequest{
		SourceSheetID: sid, R1: 0, C1: 0, R2: 6, C2: 3,
		RowFieldCol: 1, SubRowFieldCol: -1, ColFieldCol: -1, ValueFieldCol: 2, FilterFieldCol: -1, Agg: "SUM",
	}, "bar")
	if err != nil {
		t.Fatal(err)
	}
	charts := a.GetCharts(resp.Meta.ActiveSheetID)
	if len(charts) != 1 {
		t.Fatalf("charts on pivot sheet = %d", len(charts))
	}
	ch := charts[0]
	if ch.Spec.Type != workbook.ChartBar || len(ch.Categories) != 3 {
		t.Fatalf("pivot chart = %+v (categories %v)", ch.Spec, ch.Categories)
	}
	if slices.Contains(ch.Categories, "Общий итог") {
		t.Errorf("Grand Total must not be a bar: %v", ch.Categories)
	}
}

func TestChartsAndPicturesAreUndoableAndProtected(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := ledger(t, a)
	spec := workbook.ChartSpec{SheetID: sid, Type: workbook.ChartArea, DataRange: rangeOf(0, 1, 3, 2)}
	if _, err := a.AddChart(spec); err != nil {
		t.Fatal(err)
	}
	if len(a.GetCharts(sid)) != 1 {
		t.Fatal("chart not added")
	}
	_, _ = a.Undo()
	if len(a.GetCharts(sid)) != 0 {
		t.Fatal("undo must remove the chart")
	}
	_, _ = a.Redo()
	ch := a.GetCharts(sid)
	if len(ch) != 1 {
		t.Fatal("redo must restore the chart")
	}
	a.DeleteChart(sid, ch[0].Spec.ID)
	_, _ = a.Undo()
	if len(a.GetCharts(sid)) != 1 {
		t.Fatal("undo must bring a deleted chart back")
	}
	if _, err := a.AddChart(workbook.ChartSpec{SheetID: sid, Type: "radar", DataRange: rangeOf(0, 1, 3, 2)}); err == nil {
		t.Error("unknown chart type must be refused")
	}

	// Picture IDs stay unique after a delete (they used to be len+1 and collided).
	_, _ = a.AddImage(sid, 0, 0, "data:image/png;base64,AA==", ".png", 0, 0, 100, 100)
	_, _ = a.AddImage(sid, 0, 0, "data:image/png;base64,AA==", ".png", 0, 0, 100, 100)
	sh, _ := a.wb.SheetByID(sid)
	_, _ = a.DeleteImage(sid, sh.Images[0].ID)
	_, _ = a.AddImage(sid, 0, 0, "data:image/png;base64,AA==", ".png", 0, 0, 100, 100)
	if sh.Images[0].ID == sh.Images[1].ID {
		t.Fatalf("duplicate picture IDs: %+v", sh.Images)
	}

	_, _ = a.SetSheetProtected(sid, true)
	if _, err := a.AddChart(spec); err == nil {
		t.Error("protected sheet must refuse new charts")
	}
	if _, err := a.AddShape(sid, workbook.ShapeSpec{Kind: workbook.ShapeRect}); err == nil {
		t.Error("protected sheet must refuse new shapes")
	}
}

func TestShapesAddEditDeleteUndo(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	if _, err := a.AddShape(sid, workbook.ShapeSpec{Kind: "star"}); err == nil {
		t.Error("unknown shape kind must be refused")
	}
	if _, err := a.AddShape(sid, workbook.ShapeSpec{Kind: workbook.ShapeTextBox, X: 100, Y: 100, Width: 200, Height: 60, Text: "Черновик"}); err != nil {
		t.Fatal(err)
	}
	sp := a.GetSheetObjects(sid).Shapes[0]
	sp.Text, sp.Bold = "Утверждено", true
	if _, err := a.UpdateShape(sid, sp); err != nil {
		t.Fatal(err)
	}
	if got := a.GetSheetObjects(sid).Shapes[0]; got.Text != "Утверждено" || !got.Bold {
		t.Fatalf("shape after edit = %+v", got)
	}
	_, _ = a.Undo()
	if got := a.GetSheetObjects(sid).Shapes[0]; got.Text != "Черновик" {
		t.Fatalf("undo edit → %q", got.Text)
	}
	_, _ = a.DeleteShape(sid, sp.ID)
	if len(a.GetSheetObjects(sid).Shapes) != 0 {
		t.Fatal("shape not deleted")
	}
	_, _ = a.Undo()
	if len(a.GetSheetObjects(sid).Shapes) != 1 {
		t.Fatal("undo delete must restore the shape")
	}
}

func TestSlicerCreatesTableAndFilters(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := ledger(t, a)
	if _, err := a.AddSlicer(sid, 2, 1, 0, 0, 6, 3, "slicer"); err != nil {
		t.Fatal(err)
	}
	sh, _ := a.wb.SheetByID(sid)
	if len(sh.Tables) != 1 {
		t.Fatalf("a table must be created for the slicer: %+v", sh.Tables)
	}
	objs := a.GetSheetObjects(sid)
	if len(objs.Slicers) != 1 {
		t.Fatal("slicer missing")
	}
	sv := objs.Slicers[0]
	var vals []string
	for _, it := range sv.Items {
		vals = append(vals, it.Value)
	}
	if !slices.Equal(vals, []string{"Альфа", "Бета", "Гамма"}) || sv.Filtered {
		t.Fatalf("slicer items = %v filtered=%v", vals, sv.Filtered)
	}

	if _, err := a.SetSlicerSelection(sid, sv.Spec.ID, []string{"Бета", "Гамма"}); err != nil {
		t.Fatal(err)
	}
	if got := visibleRows(a, sid, 1, 6); !slices.Equal(got, []int32{2, 4, 5}) {
		t.Fatalf("visible rows after slicer = %v", got)
	}
	sv = a.GetSheetObjects(sid).Slicers[0]
	if !sv.Filtered || sv.Items[0].Selected || !sv.Items[1].Selected {
		t.Fatalf("slicer state = %+v", sv.Items)
	}

	// A second slicer on «Статья» greys out values that the first one already filtered away.
	if _, err := a.AddSlicer(sid, 1, 3, 0, 0, 6, 3, "slicer"); err != nil {
		t.Fatal(err)
	}
	_, _ = a.SetSlicerSelection(sid, sv.Spec.ID, []string{"Гамма"})
	second := a.GetSheetObjects(sid).Slicers[1]
	for _, it := range second.Items {
		if it.Value == "Аренда" && it.HasData {
			t.Error("«Аренда» has no rows for «Гамма» and should be dimmed")
		}
	}

	// Deleting the slicer clears its filter, as in Excel.
	if _, err := a.DeleteSlicer(sid, sv.Spec.ID); err != nil {
		t.Fatal(err)
	}
	if got := visibleRows(a, sid, 1, 6); len(got) != 6 {
		t.Fatalf("rows after deleting slicer = %v", got)
	}
}

func TestTimelineFiltersByMonth(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := ledger(t, a)
	if _, err := a.AddSlicer(sid, 1, 1, 0, 0, 6, 3, "timeline"); err == nil {
		t.Error("a timeline on a text column must be refused")
	}
	if _, err := a.AddSlicer(sid, 1, 0, 0, 0, 6, 3, "timeline"); err != nil {
		t.Fatal(err)
	}
	tl := a.GetSheetObjects(sid).Slicers[0]
	if !slices.Equal(tl.Periods, []string{"2026-10", "2026-11", "2026-12"}) {
		t.Fatalf("periods = %v", tl.Periods)
	}
	if _, err := a.SetTimelinePeriod(sid, tl.Spec.ID, "2026-11", "2026-12", "month"); err != nil {
		t.Fatal(err)
	}
	if got := visibleRows(a, sid, 1, 6); !slices.Equal(got, []int32{3, 4, 5, 6}) {
		t.Fatalf("visible rows for Nov–Dec = %v", got)
	}
	_, _ = a.SetTimelinePeriod(sid, tl.Spec.ID, "", "", "")
	if got := visibleRows(a, sid, 1, 6); len(got) != 6 {
		t.Fatalf("cleared timeline still hides rows: %v", got)
	}
}

func TestPageHeaderFooterUndo(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	if _, err := a.SetPageHeaderFooter(sid, "&LООО Ромашка", "&CСтраница &P"); err != nil {
		t.Fatal(err)
	}
	if hf := a.GetPageHeaderFooter(sid); hf.Header != "&LООО Ромашка" {
		t.Fatalf("header = %+v", hf)
	}
	_, _ = a.Undo()
	if hf := a.GetPageHeaderFooter(sid); hf.Header != "" || hf.Footer != "" {
		t.Fatalf("undo left %+v", hf)
	}
}

func TestTableNamesUniqueAcrossWorkbook(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := ledger(t, a)
	if _, err := a.CreateTable(sid, "", 0, 0, 6, 3, false); err != nil {
		t.Fatal(err)
	}
	r, _ := a.AddSheet("Второй")
	sid2 := r.Meta.ActiveSheetID
	_, _ = a.SetCellInput(sid2, 0, 0, "Имя")
	_, _ = a.SetCellInput(sid2, 1, 0, "x")
	if _, err := a.CreateTable(sid2, "Table1", 0, 0, 1, 0, false); err == nil {
		t.Fatal("a second Table1 in the workbook must be refused")
	}
	if _, err := a.CreateTable(sid2, "", 0, 0, 1, 0, false); err != nil {
		t.Fatal(err)
	}
	sh2, _ := a.wb.SheetByID(sid2)
	if sh2.Tables[0].Name != "Table2" {
		t.Fatalf("auto name = %s, want Table2", sh2.Tables[0].Name)
	}
}

func TestInsertPreviewsAndPresetShapes(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := ledger(t, a)
	sugg, err := a.RecommendPivots(sid, 0, 0, 6, 3)
	if err != nil || len(sugg) == 0 {
		t.Fatalf("suggestions: %v %v", sugg, err)
	}
	p := sugg[0]
	req := dto.PivotRequest{SourceSheetID: sid, R1: 0, C1: 0, R2: 6, C2: 3, RowFieldCol: p.RowField, SubRowFieldCol: -1,
		ColFieldCol: p.ColField, ValueFieldCol: p.Value, FilterFieldCol: -1, Agg: p.Agg, DateGroup: p.DateGrp}
	before := len(a.wb.Sheets)
	pv, err := a.PreviewPivot(req, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.wb.Sheets) != before {
		t.Fatal("preview must not add a sheet")
	}
	if len(pv.Rows) == 0 || len(pv.Rows) > 3 || pv.TotalRows < len(pv.Rows) {
		t.Fatalf("preview rows = %d of %d", len(pv.Rows), pv.TotalRows)
	}
	if last := pv.Rows[len(pv.Rows)-1]; last[0] != "Общий итог" {
		t.Fatalf("grand total row must stay last: %v", last)
	}
	if len(pv.Series) == 0 || len(pv.Categories) == 0 || len(pv.Series[0].Values) != len(pv.Categories) {
		t.Fatalf("pivot chart preview: %+v", pv)
	}
	cd, err := a.PreviewChart(analysis.ChartSpec{SheetID: sid, Type: "doughnut", DataRange: coord.RangeRef{End: coord.CellRef{Row: 6, Col: 3}}})
	if err != nil || len(cd.Series) == 0 {
		t.Fatalf("chart preview: %+v %v", cd, err)
	}
	if sh, _ := a.wb.SheetByID(sid); len(sh.Charts) != 0 {
		t.Fatal("preview must not insert a chart")
	}
	if _, err := a.AddShape(sid, workbook.ShapeSpec{Kind: "star5", Width: 80, Height: 80}); err != nil {
		t.Fatalf("star5: %v", err)
	}
	if _, err := a.AddShape(sid, workbook.ShapeSpec{Kind: "blob", Width: 80, Height: 80}); err == nil {
		t.Fatal("unknown kind must be refused")
	}
}
