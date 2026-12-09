package analysis

import (
	"testing"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestConditionalFormattingColorScaleDataBarAndDuplicates(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.Number(10))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.Number(50))
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.Number(100))
	sh.Grid.SetValue(coord.CellRef{Row: 3, Col: 0}, value.Number(50))

	rg := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 3, Col: 0}}
	rules := []CFRule{
		{ID: "cf1", Range: rg, Kind: CFDataBar, BarColor: "#3B82F6"},
		{ID: "cf2", Range: rg, Kind: CFDuplicates},
	}

	overlays := EvaluateCFForViewport(sh, rules, rg)
	if overlays[coord.CellRef{Row: 2, Col: 0}].DataBarPct != 1.0 {
		t.Errorf("max cell DataBarPct = %v, want 1.0", overlays[coord.CellRef{Row: 2, Col: 0}].DataBarPct)
	}
	if overlays[coord.CellRef{Row: 1, Col: 0}].BgColor == "" {
		t.Error("expected duplicate cell A2 to get highlight BgColor")
	}
	if overlays[coord.CellRef{Row: 0, Col: 0}].BgColor != "" {
		t.Error("expected non-duplicate cell A1 to have no duplicate BgColor")
	}
}

func TestDataValidationListAndNumberBounds(t *testing.T) {
	wb := workbook.New()
	sid := wb.ActiveSheetID
	rg := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 5, Col: 0}}
	rules := []ValidationRule{
		{ID: "v1", Range: rg, Kind: ValList, Options: []string{"Open", "Closed"}, Strict: true, AllowBlank: true},
	}

	if err := ValidateInput(wb, sid, rules, coord.CellRef{Row: 1, Col: 0}, "Open"); err != nil {
		t.Errorf("expected valid list item to pass, got %v", err)
	}
	if err := ValidateInput(wb, sid, rules, coord.CellRef{Row: 1, Col: 0}, "Invalid"); err == nil {
		t.Error("expected strict validation to reject 'Invalid'")
	}
	opts := DropdownOptionsForCell(wb, sid, rules, coord.CellRef{Row: 1, Col: 0})
	if len(opts) != 2 || opts[0] != "Open" {
		t.Errorf("unexpected dropdown options: %+v", opts)
	}
}

func TestChartSQLAndSandboxedMacro(t *testing.T) {
	wb := workbook.New()
	wb.Recalc = dag.NewEngine(nil)
	hist := command.NewHistory(50)
	sh := wb.ActiveSheet()
	sh.Name = "Sales"

	// Populate via sandboxed macro (with Undo!).
	macro := `
SET A1 = Region
SET B1 = Revenue
SET A2 = East
SET B2 = 100
SET A3 = West
SET B3 = 250
SET A4 = East
SET B4 = 300
FOR i = 2 TO 4
  SET C{i} = =B{i}*2
END
LOG populated 3 rows
`
	out, err := RunMacro(wb, hist, sh.ID, macro)
	if err != nil {
		t.Fatalf("RunMacro error: %v", err)
	}
	if out.CommandsApplied != 11 || len(out.Logs) != 1 {
		t.Fatalf("unexpected macro output: %+v", out)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 3, Col: 2}); got != value.Number(600) {
		t.Fatalf("C4 = %+v, want 600", got)
	}

	// Run SQL query against Sales sheet.
	res, err := RunSheetSQL(wb, "SELECT Region, SUM(Revenue) AS Total FROM Sales WHERE Revenue >= 100 GROUP BY Region ORDER BY Total DESC")
	if err != nil {
		t.Fatalf("RunSheetSQL error: %v", err)
	}
	if len(res.Rows) != 2 || res.Rows[0][0] != value.String("East") || res.Rows[0][1] != value.Number(400) {
		t.Fatalf("unexpected SQL result: %+v", res)
	}

	// Build ChartData.
	cd, err := BuildChartData(wb, ChartSpec{
		ID: "ch1", SheetID: sh.ID, Title: "Revenue", Type: ChartColumn,
		DataRange: coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 3, Col: 1}},
	})
	if err != nil {
		t.Fatalf("BuildChartData error: %v", err)
	}
	if len(cd.Categories) != 3 || len(cd.Series) != 1 || cd.Series[0].Values[2] != 300 {
		t.Fatalf("unexpected chart data: %+v", cd)
	}

	// Single Undo reverts entire macro!
	_, _ = hist.Undo(wb)
	if !sh.ValueAt(coord.CellRef{Row: 0, Col: 0}).IsEmpty() {
		t.Error("expected single Undo to revert entire macro batch")
	}
}
