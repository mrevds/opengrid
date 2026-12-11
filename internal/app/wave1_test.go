package app

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/io/xlsxio"
	"opengrid/internal/core/workbook"
)

func TestWave1_SubtotalsOutlineRoundTrip(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.wb.ActiveSheetID

	rows := [][]string{
		{"Регион", "Сумма"},
		{"Альфа", "100"},
		{"Альфа", "150"},
		{"Бета", "200"},
		{"Бета", "50"},
	}
	for r, row := range rows {
		for c, val := range row {
			if _, err := a.SetCellInput(sid, int32(r), int32(c), val); err != nil {
				t.Fatalf("SetCellInput(%d,%d): %v", r, c, err)
			}
		}
	}

	if _, err := a.ApplySubtotals(sid, 0, 0, 4, 1, 0, "SUM", []int32{1}); err != nil {
		t.Fatalf("ApplySubtotals: %v", err)
	}

	sh, err := a.wb.SheetByID(sid)
	if err != nil {
		t.Fatalf("SheetByID: %v", err)
	}
	if len(sh.RowGroups) < 3 {
		t.Fatalf("expected at least 3 outline groups from ApplySubtotals, got %d", len(sh.RowGroups))
	}

	// Collapse the first detail group (Альфа detail rows 1..2).
	var detailGroupID string
	for _, g := range sh.RowGroups {
		if g.Start == 1 && g.End == 2 {
			detailGroupID = g.ID
			break
		}
	}
	if detailGroupID == "" {
		t.Fatalf("expected detail group 1..2, got %+v", sh.RowGroups)
	}
	if _, err := a.ToggleRowGroup(sid, detailGroupID); err != nil {
		t.Fatalf("ToggleRowGroup: %v", err)
	}

	path := filepath.Join(t.TempDir(), "subtotals_outline.xlsx")
	if _, err := a.SaveFile(path); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}

	b := New(testEnv{dir: t.TempDir()}, nil, "")
	if _, err := b.OpenFile(path); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	loaded := b.wb.ActiveSheet()
	if len(loaded.RowGroups) != len(sh.RowGroups) {
		t.Fatalf("RowGroups len after round-trip: got %d (%+v), want %d (%+v)",
			len(loaded.RowGroups), loaded.RowGroups, len(sh.RowGroups), sh.RowGroups)
	}
	foundCollapsed := false
	for _, g := range loaded.RowGroups {
		if g.Start == 1 && g.End == 2 {
			if !g.Collapsed {
				t.Fatalf("expected group 1..2 to remain collapsed after round-trip, got %+v", g)
			}
			foundCollapsed = true
		}
	}
	if !foundCollapsed {
		t.Fatalf("detail group 1..2 missing after round-trip: %+v", loaded.RowGroups)
	}
	if !loaded.RowMeta[1].Hidden || !loaded.RowMeta[2].Hidden {
		t.Fatalf("expected rows 1 and 2 to remain hidden after round-trip")
	}
	if loaded.RowMeta[3].Hidden {
		t.Fatalf("expected subtotal row 3 to remain visible")
	}
}

func TestWave1_PrintOptionsHTMLAndEncryptedXLSX(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.wb.ActiveSheetID
	for r := int32(0); r < 3; r++ {
		for c := int32(0); c < 4; c++ {
			if _, err := a.SetCellInput(sid, r, c, coord.ColToName(c)); err != nil {
				t.Fatalf("SetCellInput: %v", err)
			}
		}
	}

	ps := workbook.PageSetup{
		Paper:          "A4",
		PrintGridlines: true,
		PrintHeadings:  true,
		CenterV:        true,
		ColBreaks:      []int32{2},
	}
	if _, err := a.SetPageSetup(sid, ps); err != nil {
		t.Fatalf("SetPageSetup: %v", err)
	}
	if _, err := a.SetPageHeaderFooter(sid, "&CСтр. &P из &N", ""); err != nil {
		t.Fatalf("SetPageHeaderFooter: %v", err)
	}

	html, err := a.ExportPrintHTML(sid)
	if err != nil {
		t.Fatalf("ExportPrintHTML: %v", err)
	}
	if !strings.Contains(html, "Стр. 1 из 2") || !strings.Contains(html, "Стр. 2 из 2") {
		t.Fatalf("expected expanded page numbers in print HTML")
	}
	if strings.Count(html, "<table>") != 2 {
		t.Fatalf("expected 2 tables for 1 horizontal col break, got %d", strings.Count(html, "<table>"))
	}
	if !strings.Contains(html, "og-center-v") {
		t.Fatalf("expected og-center-v class for vertical centering")
	}

	path := filepath.Join(t.TempDir(), "protected_print.xlsx")
	if err := xlsxio.WriteFileAtomicWithPassword(path, a.wb, "secret-123"); err != nil {
		t.Fatalf("WriteFileAtomicWithPassword: %v", err)
	}
	loadedWB, err := xlsxio.ReadFileWithPassword(path, "secret-123")
	if err != nil {
		t.Fatalf("ReadFileWithPassword: %v", err)
	}
	gotPS := loadedWB.ActiveSheet().PageSetup
	if !gotPS.PrintGridlines || !gotPS.PrintHeadings {
		t.Fatalf("expected PrintGridlines=true and PrintHeadings=true after encrypted round-trip, got %+v", gotPS)
	}
	if !gotPS.CenterV || loadedWB.ActiveSheet().PageHF.Header != "&CСтр. &P из &N" {
		t.Fatalf("expected CenterV and PageHF preserved in encrypted .xlsx, got %+v / %+v",
			gotPS, loadedWB.ActiveSheet().PageHF)
	}
}

func TestWave1_CreatePivotAndPivotChartUndoRedo(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.wb.ActiveSheetID
	data := [][]string{
		{"Отдел", "Выручка"},
		{"Альфа", "120"},
		{"Бета", "80"},
		{"Альфа", "30"},
	}
	for r, row := range data {
		for c, val := range row {
			if _, err := a.SetCellInput(sid, int32(r), int32(c), val); err != nil {
				t.Fatalf("SetCellInput: %v", err)
			}
		}
	}

	req := dto.PivotRequest{
		SourceSheetID:  sid,
		R1:             0,
		C1:             0,
		R2:             3,
		C2:             1,
		RowFieldCol:    0,
		SubRowFieldCol: -1,
		ColFieldCol:    -1,
		ValueFieldCol:  1,
		FilterFieldCol: -1,
		Agg:            "SUM",
	}

	// 1. CreatePivot -> Undo -> Redo
	resp, err := a.CreatePivot(req)
	if err != nil {
		t.Fatalf("CreatePivot: %v", err)
	}
	if len(a.wb.Sheets) != 2 {
		t.Fatalf("expected 2 sheets after CreatePivot, got %d", len(a.wb.Sheets))
	}
	pivotID := resp.Meta.ActiveSheetID
	if pivotID == sid {
		t.Fatalf("expected pivot sheet to become active")
	}

	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo CreatePivot: %v", err)
	}
	if len(a.wb.Sheets) != 1 || a.wb.ActiveSheetID != sid {
		t.Fatalf("expected Undo to remove pivot sheet and restore active sheet %q, got sheets=%d active=%q",
			sid, len(a.wb.Sheets), a.wb.ActiveSheetID)
	}

	if _, err := a.Redo(); err != nil {
		t.Fatalf("Redo CreatePivot: %v", err)
	}
	if len(a.wb.Sheets) != 2 || a.wb.ActiveSheetID != pivotID {
		t.Fatalf("expected Redo to restore pivot sheet %q, got sheets=%d active=%q",
			pivotID, len(a.wb.Sheets), a.wb.ActiveSheetID)
	}
	pivSh, err := a.wb.SheetByID(pivotID)
	if err != nil {
		t.Fatalf("SheetByID(%s): %v", pivotID, err)
	}
	if pivSh.Pivot == nil {
		t.Fatalf("expected PivotMeta to be preserved after Redo")
	}

	// 2. CreatePivotChart -> Undo -> Redo
	respChart, err := a.CreatePivotChart(req, "column")
	if err != nil {
		t.Fatalf("CreatePivotChart: %v", err)
	}
	if len(a.wb.Sheets) != 3 {
		t.Fatalf("expected 3 sheets after CreatePivotChart, got %d", len(a.wb.Sheets))
	}
	chartSheetID := respChart.Meta.ActiveSheetID
	chSh, err := a.wb.SheetByID(chartSheetID)
	if err != nil || len(chSh.Charts) != 1 {
		t.Fatalf("expected 1 chart on pivot chart sheet, err=%v charts=%d", err, len(chSh.Charts))
	}

	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo CreatePivotChart: %v", err)
	}
	if len(a.wb.Sheets) != 2 || a.wb.ActiveSheetID != pivotID {
		t.Fatalf("expected Undo CreatePivotChart to leave 2 sheets and restore active %q", pivotID)
	}

	if _, err := a.Redo(); err != nil {
		t.Fatalf("Redo CreatePivotChart: %v", err)
	}
	chSh2, err := a.wb.SheetByID(chartSheetID)
	if err != nil || len(chSh2.Charts) != 1 {
		t.Fatalf("expected Redo CreatePivotChart to restore chart sheet with 1 chart, err=%v", err)
	}
}

func TestWave1_FloatingObjectsAnchoredToCells(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.wb.ActiveSheetID

	// Small table for chart & slicer at A1:B3.
	tbl := [][]string{
		{"Категория", "Сумма"},
		{"Альфа", "10"},
		{"Бета", "20"},
	}
	for r, row := range tbl {
		for c, val := range row {
			if _, err := a.SetCellInput(sid, int32(r), int32(c), val); err != nil {
				t.Fatalf("SetCellInput: %v", err)
			}
		}
	}

	// Place all 4 floating object types around cell C5 (col=2, row=4) with offset (+12, +6).
	baseX := workbook.RowHeaderPx + 2*workbook.DefaultColWidth + 12
	baseY := workbook.ColHeaderPx + 4*workbook.DefaultRowHeight + 6

	if _, err := a.AddChart(analysis.ChartSpec{
		SheetID:   sid,
		Title:     "Продажи",
		Type:      workbook.ChartColumn,
		DataRange: coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 2, Col: 1}},
		X:         baseX,
		Y:         baseY,
		Width:     320,
		Height:    200,
	}); err != nil {
		t.Fatalf("AddChart: %v", err)
	}
	if _, err := a.AddShape(sid, workbook.ShapeSpec{
		Kind:   workbook.ShapeRect,
		Text:   "Заметка",
		X:      baseX,
		Y:      baseY,
		Width:  140,
		Height: 60,
	}); err != nil {
		t.Fatalf("AddShape: %v", err)
	}
	if _, err := a.AddImage(sid, 4, 2, "data:image/png;base64,iVBORw0KGgo=", ".png", baseX, baseY, 120, 80); err != nil {
		t.Fatalf("AddImage: %v", err)
	}
	if _, err := a.AddSlicer(sid, 0, 0, 0, 0, 2, 1, "slicer"); err != nil {
		t.Fatalf("AddSlicer: %v", err)
	}
	sh, _ := a.wb.SheetByID(sid)
	a.UpdateSlicerGeometry(sid, sh.Slicers[0].ID, baseX, baseY, 180, 200)

	assertPos := func(label string, wantRow, wantCol int32, wantX, wantY float64) {
		t.Helper()
		sh, _ := a.wb.SheetByID(sid)
		check := func(name string, anc *coord.CellRef, x, y float64) {
			t.Helper()
			if anc == nil || anc.Row != wantRow || anc.Col != wantCol {
				t.Fatalf("%s %s anchor: got %+v, want (%d,%d)", label, name, anc, wantRow, wantCol)
			}
			if math.Abs(x-wantX) > 0.01 || math.Abs(y-wantY) > 0.01 {
				t.Fatalf("%s %s pos: got (%.2f, %.2f), want (%.2f, %.2f)", label, name, x, y, wantX, wantY)
			}
		}
		check("chart", sh.Charts[0].Anchor, sh.Charts[0].X, sh.Charts[0].Y)
		check("shape", sh.Shapes[0].Anchor, sh.Shapes[0].X, sh.Shapes[0].Y)
		check("slicer", sh.Slicers[0].Anchor, sh.Slicers[0].X, sh.Slicers[0].Y)
		imgAnc := sh.Images[0].Anchor
		check("image", &imgAnc, sh.Images[0].X, sh.Images[0].Y)
	}

	assertPos("initial", 4, 2, baseX, baseY)

	// Insert 2 rows above row 4 -> anchor moves to row 6, Y increases by 2 * DefaultRowHeight.
	if _, err := a.InsertRows(sid, 1, 2); err != nil {
		t.Fatalf("InsertRows: %v", err)
	}
	assertPos("after InsertRows", 6, 2, baseX, baseY+2*workbook.DefaultRowHeight)

	// Undo InsertRows -> restored to row 4.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo InsertRows: %v", err)
	}
	assertPos("after Undo InsertRows", 4, 2, baseX, baseY)

	// Insert 1 col to the left -> anchor moves to col 3, X increases by DefaultColWidth.
	if _, err := a.InsertCols(sid, 0, 1); err != nil {
		t.Fatalf("InsertCols: %v", err)
	}
	assertPos("after InsertCols", 4, 3, baseX+workbook.DefaultColWidth, baseY)

	// Resize col 0 from DefaultColWidth to DefaultColWidth+50 -> X increases by 50.
	if _, err := a.ResizeCol(sid, 0, workbook.DefaultColWidth+50); err != nil {
		t.Fatalf("ResizeCol: %v", err)
	}
	assertPos("after ResizeCol", 4, 3, baseX+workbook.DefaultColWidth+50, baseY)

	// Resize row 0 from DefaultRowHeight to DefaultRowHeight+20 -> Y increases by 20.
	if _, err := a.ResizeRow(sid, 0, workbook.DefaultRowHeight+20); err != nil {
		t.Fatalf("ResizeRow: %v", err)
	}
	assertPos("after ResizeRow", 4, 3, baseX+workbook.DefaultColWidth+50, baseY+20)

	// Undo ResizeRow -> Y restored.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo ResizeRow: %v", err)
	}
	assertPos("after Undo ResizeRow", 4, 3, baseX+workbook.DefaultColWidth+50, baseY)

	// Delete 1 row above row 4 -> anchor moves to row 3, Y decreases by DefaultRowHeight.
	if _, err := a.DeleteRows(sid, 1, 1); err != nil {
		t.Fatalf("DeleteRows: %v", err)
	}
	assertPos("after DeleteRows", 3, 3, baseX+workbook.DefaultColWidth+50, baseY-workbook.DefaultRowHeight)
}
