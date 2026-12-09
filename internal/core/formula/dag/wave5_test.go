package dag_test

import (
	"testing"

	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestExcel365Wave5ArrayAndRegexFunctions(t *testing.T) {
	wb := workbook.New()
	eng := dag.NewEngine(nil)
	wb.Recalc = eng
	hist := command.NewHistory(100)
	sh := wb.ActiveSheet()

	set := func(r, c int32, raw string) {
		t.Helper()
		if _, err := hist.Execute(wb, &command.SetCellInputCommand{
			SheetID: sh.ID, Ref: coord.CellRef{Row: r, Col: c}, Raw: raw,
		}); err != nil {
			t.Fatalf("SetCell(%d,%d,%q): %v", r, c, raw, err)
		}
	}

	set(0, 0, "10")
	set(1, 0, "20")
	set(0, 1, "30")
	set(1, 1, "40")

	// VSTACK(A1:A2, B1:B2) -> 4x1 in D1:D4
	set(0, 3, "=VSTACK(A1:A2, B1:B2)")
	if got := sh.ValueAt(coord.CellRef{Row: 3, Col: 3}); got != value.Number(40) {
		t.Fatalf("VSTACK D4 = %v, want 40", got)
	}

	// TAKE(D1#, -2) -> 30, 40 in E1:E2
	set(0, 4, "=TAKE(D1#, -2)")
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 4}); got != value.Number(30) {
		t.Fatalf("TAKE E1 = %v, want 30", got)
	}

	// DROP(D1#, 1) -> 20, 30, 40 in F1:F3
	set(0, 5, "=DROP(D1#, 1)")
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 5}); got != value.Number(20) {
		t.Fatalf("DROP F1 = %v, want 20", got)
	}

	// CHOOSECOLS(A1:B2, 2, 1) -> G1=30, H1=10
	set(0, 6, "=CHOOSECOLS(A1:B2, 2, 1)")
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 6}); got != value.Number(30) {
		t.Fatalf("CHOOSECOLS G1 = %v, want 30", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 7}); got != value.Number(10) {
		t.Fatalf("CHOOSECOLS H1 = %v, want 10", got)
	}

	// REGEX functions
	set(5, 0, "Order #2026-884")
	set(5, 1, `=REGEXTEST(A6, "\d{4}-\d{3}")`)
	set(5, 2, `=REGEXEXTRACT(A6, "\d{4}-\d{3}")`)
	set(5, 3, `=REGEXREPLACE(A6, "\d+", "X")`)

	if got := sh.ValueAt(coord.CellRef{Row: 5, Col: 1}); got != value.Bool(true) {
		t.Fatalf("REGEXTEST = %v, want TRUE", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 5, Col: 2}); got != value.String("2026-884") {
		t.Fatalf("REGEXEXTRACT = %v, want 2026-884", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 5, Col: 3}); got != value.String("Order #X-X") {
		t.Fatalf("REGEXREPLACE = %v, want Order #X-X", got)
	}
}

func TestRenameSheetRewritesFormulasAndUndo(t *testing.T) {
	wb := workbook.New()
	eng := dag.NewEngine(nil)
	wb.Recalc = eng
	hist := command.NewHistory(100)

	s1 := wb.ActiveSheet()
	s2, _ := wb.AddSheet("Summary")

	_, _ = hist.Execute(wb, &command.SetCellInputCommand{SheetID: s1.ID, Ref: coord.CellRef{Row: 0, Col: 0}, Raw: "42"})
	_, _ = hist.Execute(wb, &command.SetCellInputCommand{SheetID: s2.ID, Ref: coord.CellRef{Row: 0, Col: 0}, Raw: "=Sheet1!A1*2"})

	if got := s2.ValueAt(coord.CellRef{Row: 0, Col: 0}); got != value.Number(84) {
		t.Fatalf("Summary!A1 before rename = %v, want 84", got)
	}

	if _, err := hist.Execute(wb, &command.RenameSheetCommand{SheetID: s1.ID, NewName: "Sales 2026"}); err != nil {
		t.Fatalf("RenameSheet: %v", err)
	}
	if raw := s2.RawInputAt(coord.CellRef{Row: 0, Col: 0}); raw != "='Sales 2026'!A1*2" {
		t.Fatalf("formula after rename = %q, want ='Sales 2026'!A1*2", raw)
	}
	if got := s2.ValueAt(coord.CellRef{Row: 0, Col: 0}); got != value.Number(84) {
		t.Fatalf("Summary!A1 after rename = %v, want 84", got)
	}

	// Undo restores both tab name and formula verbatim.
	if _, err := hist.Undo(wb); err != nil {
		t.Fatalf("Undo rename: %v", err)
	}
	if raw := s2.RawInputAt(coord.CellRef{Row: 0, Col: 0}); raw != "=Sheet1!A1*2" {
		t.Fatalf("formula after undo = %q, want =Sheet1!A1*2", raw)
	}
}

func TestNumFmt4SectionsAndCFFormulaIconSet(t *testing.T) {
	txt, col := numfmt.FormatWithColor(value.Number(-1250.5), `#,##0.00;[Red](#,##0.00);"-"`)
	if txt != "(1 250.50)" || col != "#c50f1f" {
		t.Fatalf("FormatWithColor neg = (%q, %q), want ('(1 250.50)', '#c50f1f')", txt, col)
	}
	dur := numfmt.Format(value.Number(1.5), "[h]:mm:ss")
	if dur != "36:00:00" {
		t.Fatalf("elapsed duration = %q, want 36:00:00", dur)
	}
	sci := numfmt.Format(value.Number(12345), "0.00E+00")
	if sci != "1.23E+04" {
		t.Fatalf("scientific = %q, want 1.23E+04", sci)
	}

	// CF Formula + IconSet check
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.Number(10))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.Number(50))
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.Number(120))

	rg := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 2, Col: 0}}
	rules := []analysis.CFRule{
		{ID: "f1", Range: rg, Kind: analysis.CFFormula, Text: "=A1>100", BgColor: "#DCFCE7"},
		{ID: "i1", Range: rg, Kind: analysis.CFIconSet},
	}
	ov := analysis.EvaluateCFForViewportWithWorkbook(wb, sh, rules, rg)
	if ov[coord.CellRef{Row: 2, Col: 0}].BgColor != "#DCFCE7" {
		t.Fatalf("CFFormula did not trigger on A3=120: %+v", ov)
	}
	if ov[coord.CellRef{Row: 0, Col: 0}].Icon != "down" || ov[coord.CellRef{Row: 2, Col: 0}].Icon != "up" {
		t.Fatalf("CFIconSet unexpected: %+v", ov)
	}
}
