package app

import (
	"path/filepath"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/coord"
)

func TestAppEndToEndWorkflow(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	meta := a.GetWorkbookMeta()
	sid := meta.ActiveSheetID

	// Enter data + formula.
	_, err := a.SetCellInput(sid, 0, 0, "10")
	if err != nil {
		t.Fatalf("SetCellInput A1: %v", err)
	}
	_, _ = a.SetCellInput(sid, 1, 0, "20")
	_, _ = a.SetCellInput(sid, 2, 0, "=SUM(A1:A2)")

	// AutoFill formula across to B3 and verify relative shift.
	_, _ = a.SetCellInput(sid, 0, 1, "100")
	_, _ = a.SetCellInput(sid, 1, 1, "200")
	if _, err := a.AutoFill(sid, 2, 0, 2, 0, 2, 0, 2, 1); err != nil {
		t.Fatalf("AutoFill: %v", err)
	}

	vp, err := a.GetViewport(dto.ViewportRequest{SheetID: sid, StartRow: 0, EndRow: 5, StartCol: 0, EndCol: 5})
	if err != nil {
		t.Fatalf("GetViewport: %v", err)
	}

	got := make(map[[2]int32]string)
	for _, c := range vp.Cells {
		got[[2]int32{c.Row, c.Col}] = c.Display
	}
	if got[[2]int32{2, 0}] != "30" {
		t.Errorf("A3 = %q, want 30", got[[2]int32{2, 0}])
	}
	if got[[2]int32{2, 1}] != "300" {
		t.Errorf("B3 = %q, want 300 (relative shifted formula)", got[[2]int32{2, 1}])
	}

	// Copy & Paste: TSV exports evaluated value for external apps, RawTSV preserves formula for internal paste.
	clip, err := a.CopyRange(sid, 2, 0, 2, 0)
	if err != nil {
		t.Fatalf("CopyRange: %v", err)
	}
	if clip.TSV != "30" {
		t.Errorf("CopyRange TSV = %q, want 30", clip.TSV)
	}
	if clip.RawTSV != "=SUM(A1:A2)" {
		t.Errorf("CopyRange RawTSV = %q, want =SUM(A1:A2)", clip.RawTSV)
	}

	// Save & reopen .xlsx end-to-end.
	outPath := filepath.Join(t.TempDir(), "test.xlsx")
	if _, err := a.SaveFile(outPath); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	if a.GetWorkbookMeta().Dirty {
		t.Error("expected Dirty=false immediately after SaveFile")
	}

	if _, err := a.OpenFile(outPath); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	rawB3, _ := a.GetCellRaw(a.GetWorkbookMeta().ActiveSheetID, 2, 1)
	if rawB3 != "=SUM(B1:B2)" {
		t.Errorf("reopened B3 formula = %q, want =SUM(B1:B2)", rawB3)
	}
}

func TestAppAdvancedFeaturesIntegration(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Populate via macro, add CF + Validation + Chart + Named Range + SQL + ReplaceAll.
	_, err := a.RunMacro(sid, "SET A1 = City\nSET B1 = Sales\nSET A2 = Kazan\nSET B2 = 100\nSET A3 = Moscow\nSET B3 = 400\n")
	if err != nil {
		t.Fatalf("RunMacro: %v", err)
	}

	// Ctrl+Down from A1 lands on A3 (row 2).
	edge, err := a.FindEdgeCell(sid, 0, 0, 1, 0)
	if err != nil || edge != (coord.CellRef{Row: 2, Col: 0}) {
		t.Fatalf("FindEdgeCell = %+v, %v; want A3", edge, err)
	}

	// Strict validation on C1:C5 rejects invalid value.
	_, _ = a.AddValidationRule(sid, analysis.ValidationRule{
		Range:   coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 2}, End: coord.CellRef{Row: 4, Col: 2}},
		Kind:    analysis.ValList,
		Options: []string{"OK", "HOLD"},
		Strict:  true,
	})
	if _, err := a.SetCellInput(sid, 0, 2, "BAD"); err == nil {
		t.Fatal("expected strict validation error for BAD")
	}
	if _, err := a.SetCellInput(sid, 0, 2, "OK"); err != nil {
		t.Fatalf("expected OK to pass validation: %v", err)
	}

	// Conditional formatting DataBar appears in ViewportResponse.
	_, _ = a.AddCFRule(sid, analysis.CFRule{
		Range: coord.RangeRef{Start: coord.CellRef{Row: 1, Col: 1}, End: coord.CellRef{Row: 2, Col: 1}},
		Kind:  analysis.CFDataBar,
	})
	vp, _ := a.GetViewport(dto.ViewportRequest{SheetID: sid, StartRow: 0, EndRow: 5, StartCol: 0, EndCol: 3})
	foundBar := false
	for _, c := range vp.Cells {
		if c.Row == 2 && c.Col == 1 && c.CF != nil && c.CF.DataBarPct == 1.0 {
			foundBar = true
		}
	}
	if !foundBar {
		t.Error("expected DataBar overlay with pct=1.0 on B3 in ViewportResponse")
	}

	// SQL query + Chart creation + Replace All.
	sqlRes, err := a.RunSQL("SELECT City, Sales FROM Sheet1 WHERE Sales > 150", false)
	if err != nil || len(sqlRes.Rows) != 1 || sqlRes.Rows[0][0] != "Moscow" {
		t.Fatalf("unexpected RunSQL result: %+v err=%v", sqlRes, err)
	}

	ch, err := a.AddChart(analysis.ChartSpec{
		SheetID: sid, Title: "Sales", Type: analysis.ChartColumn,
		DataRange: coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 2, Col: 1}},
	})
	if err != nil || len(ch.Series) != 1 || ch.Series[0].Values[1] != 400 {
		t.Fatalf("unexpected AddChart: %+v err=%v", ch, err)
	}

	_, _ = a.ReplaceInSheet(sid, "Kazan", "Innopolis", false, true)
	rawA2, _ := a.GetCellRaw(sid, 1, 0)
	if rawA2 != "Innopolis" {
		t.Fatalf("A2 after ReplaceInSheet = %q, want Innopolis", rawA2)
	}
}
