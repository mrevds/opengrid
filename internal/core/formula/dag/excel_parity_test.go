package dag_test

import (
	"math"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func evalFormulaOnTestSheet(t *testing.T, setup func(sh *workbook.Sheet), formula string) value.Value {
	t.Helper()
	wb := workbook.New()
	eng := dag.NewEngine(nil)
	wb.Recalc = eng
	sh := wb.ActiveSheet()
	if setup != nil {
		setup(sh)
	}
	target := coord.CellRef{Row: 20, Col: 0}
	rec := sh.Grid.GetRecord(target)
	rec.FormulaID = sh.InternFormula(formula)
	sh.Grid.SetRecord(target, rec)
	eng.RecalcAll(wb)
	return sh.ValueAt(target)
}

func TestExcelFormulaParitySuite(t *testing.T) {
	setupGrid := func(sh *workbook.Sheet) {
		sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.Number(10))      // A1=10
		sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.Number(20))      // A2=20
		sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.Number(30))      // A3=30
		sh.Grid.SetValue(coord.CellRef{Row: 3, Col: 0}, value.String("label")) // A4="label"
		sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("apple")) // B1
		sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 1}, value.String("banana"))
		sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 1}, value.String("cherry"))
		sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 2}, value.Number(100))     // C1=100
		sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 2}, value.Number(200))     // C2=200
		sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 2}, value.Number(300))     // C3=300
	}

	numTests := []struct {
		name    string
		formula string
		want    float64
		eps     float64
	}{
		{"ROUND(1.005,2)", "=ROUND(1.005,2)", 1.01, 1e-12},
		{"ROUND(2.5,0)", "=ROUND(2.5,0)", 3, 1e-12},
		{"SUM(A4) text ref ignored", "=SUM(A4)", 0, 1e-12},
		{"SUM(A1,A4) with text ref", "=SUM(A1,A4)", 10, 1e-12},
		{"EDATE(2024-01-31,1) -> 2024-02-29", "=EDATE(DATE(2024,1,31),1)", 45351, 1e-12},
		{"YEARFRAC default basis 0", "=YEARFRAC(DATE(2024,1,1),DATE(2024,7,1))", 0.5, 1e-12},
		{"MATCH wildcard b*", `=MATCH("b*",B1:B3,0)`, 2, 1e-12},
		{"SEARCH wildcard ?c", `=SEARCH("?c","abc")`, 2, 1e-12},
		{"XLOOKUP match_mode -1 next smaller", "=XLOOKUP(25,A1:A3,C1:C3,0,-1)", 200, 1e-12},
		{"XLOOKUP match_mode 1 next larger", "=XLOOKUP(25,A1:A3,C1:C3,0,1)", 300, 1e-12},
		{"VALUE decimal comma", `=VALUE("1,5")`, 1.5, 1e-12},
		{"LAMBDA immediate invocation", "=LAMBDA(a,a+1)(2)", 3, 1e-12},
		{"decimal comma in formula", "=A1*1,5", 15, 1e-12},
		{"range intersection A1:A2 A1:B1", "=A1:A2 A1:B1", 10, 1e-12},
		{"range union SUM((A1,C1))", "=SUM((A1,C1))", 110, 1e-12},
		{"VAR sample", "=VAR(A1:A3)", 100, 1e-9},
		{"VARP pop", "=VARP(A1:A3)", 200.0 / 3.0, 1e-9},
		{"STDEVP pop", "=STDEVP(A1:A3)", math.Sqrt(200.0 / 3.0), 1e-9},
		{"PERCENTILE.INC", "=PERCENTILE.INC(A1:A3,0.5)", 20, 1e-9},
		{"QUOTIENT", "=QUOTIENT(7,2)", 3, 1e-12},
		{"CEILING.MATH", "=CEILING.MATH(-5.5,2,1)", -6, 1e-12},
		{"FLOOR.MATH", "=FLOOR.MATH(-5.5,2,1)", -4, 1e-12},
		{"MMULT", "=INDEX(MMULT({1,2;3,4},{5;6}),1,1)", 17, 1e-9},
		{"MDETERM", "=MDETERM({1,2;3,4})", -2, 1e-9},
		{"FREQUENCY", "=INDEX(FREQUENCY(A1:A3,{15;25}),2,1)", 1, 1e-12},
		{"TREND", "=INDEX(TREND(C1:C3,A1:A3,40),1,1)", 400, 1e-9},
		{"NETWORKDAYS.INTL", "=NETWORKDAYS.INTL(DATE(2024,1,1),DATE(2024,1,7),1)", 5, 1e-12},
		{"WORKDAY.INTL", "=WORKDAY.INTL(DATE(2024,1,1),5,1)", 45299, 1e-12},
	}

	for _, tc := range numTests {
		t.Run(tc.name, func(t *testing.T) {
			got := evalFormulaOnTestSheet(t, setupGrid, tc.formula)
			if got.Kind != value.KindNumber || math.Abs(got.Num-tc.want) > tc.eps {
				t.Fatalf("%s = %+v, want %v", tc.formula, got, tc.want)
			}
		})
	}

	// Exact bool / string / error checks.
	if got := evalFormulaOnTestSheet(t, setupGrid, "=0.1+0.2=0.3"); got != value.Bool(true) {
		t.Fatalf("0.1+0.2=0.3 = %+v, want TRUE", got)
	}
	if got := evalFormulaOnTestSheet(t, setupGrid, `=TEXT(5,"00")`); got != value.String("05") {
		t.Fatalf(`TEXT(5,"00") = %+v, want "05"`, got)
	}
	if got := evalFormulaOnTestSheet(t, setupGrid, `=TEXTBEFORE("a-b-c","-",2)`); got != value.String("a-b") {
		t.Fatalf(`TEXTBEFORE("a-b-c","-",2) = %+v, want "a-b"`, got)
	}
	if got := evalFormulaOnTestSheet(t, setupGrid, "=FILTER(A1:A3,A1:A3>999)"); got != value.Error(value.ErrCalc) {
		t.Fatalf("empty FILTER = %+v, want #CALC!", got)
	}

	// Database functions DSUM / DCOUNT / DGET.
	dbSetup := func(sh *workbook.Sheet) {
		sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Region"))
		sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("Sales"))
		sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.String("East"))
		sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 1}, value.Number(100))
		sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.String("West"))
		sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 1}, value.Number(250))
		sh.Grid.SetValue(coord.CellRef{Row: 3, Col: 0}, value.String("East"))
		sh.Grid.SetValue(coord.CellRef{Row: 3, Col: 1}, value.Number(150))
		// Criteria in D1:D2
		sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 3}, value.String("Region"))
		sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 3}, value.String("East"))
	}
	if got := evalFormulaOnTestSheet(t, dbSetup, `=DSUM(A1:B4,"Sales",D1:D2)`); got != value.Number(250) {
		t.Fatalf("DSUM = %+v, want 250", got)
	}
	if got := evalFormulaOnTestSheet(t, dbSetup, `=DCOUNT(A1:B4,"Sales",D1:D2)`); got != value.Number(2) {
		t.Fatalf("DCOUNT = %+v, want 2", got)
	}
}

func TestWritingInsideSpillRangeTriggersSpillErrorAndPreservesUserData(t *testing.T) {
	wb := workbook.New()
	eng := dag.NewEngine(nil)
	wb.Recalc = eng
	sh := wb.ActiveSheet()

	a1 := coord.CellRef{Row: 0, Col: 0}
	a2 := coord.CellRef{Row: 1, Col: 0}
	a3 := coord.CellRef{Row: 2, Col: 0}
	rec := sh.Grid.GetRecord(a1)
	rec.FormulaID = sh.InternFormula("=SEQUENCE(3)")
	sh.Grid.SetRecord(a1, rec)
	eng.OnCellChanged(wb, sh.ID, a1)

	if sh.ValueAt(a2) != value.Number(2) || sh.ValueAt(a3) != value.Number(3) {
		t.Fatalf("expected initial spill 1,2,3; got A2=%+v A3=%+v", sh.ValueAt(a2), sh.ValueAt(a3))
	}

	// User writes "MY DATA" directly into A2 (inside active spill range).
	sh.Grid.SetValue(a2, value.String("MY DATA"))
	eng.OnCellChanged(wb, sh.ID, a2)

	if sh.ValueAt(a1) != value.Error(value.ErrSpill) {
		t.Fatalf("A1 = %+v, want #SPILL!", sh.ValueAt(a1))
	}
	if sh.ValueAt(a2) != value.String("MY DATA") {
		t.Fatalf("A2 = %+v, want MY DATA (user input must not be overwritten!)", sh.ValueAt(a2))
	}
	// Even after full RecalcAll, user's MY DATA must remain intact and A1 stays #SPILL!.
	eng.RecalcAll(wb)
	if sh.ValueAt(a2) != value.String("MY DATA") || sh.ValueAt(a1) != value.Error(value.ErrSpill) {
		t.Fatalf("after RecalcAll: A1=%+v A2=%+v", sh.ValueAt(a1), sh.ValueAt(a2))
	}

	// Clearing A2 auto-recovers the spill.
	sh.Grid.SetValue(a2, value.Empty())
	eng.OnCellChanged(wb, sh.ID, a2)
	if sh.ValueAt(a1) != value.Number(1) || sh.ValueAt(a2) != value.Number(2) || sh.ValueAt(a3) != value.Number(3) {
		t.Fatalf("expected auto-recovery 1,2,3; got A1=%+v A2=%+v A3=%+v", sh.ValueAt(a1), sh.ValueAt(a2), sh.ValueAt(a3))
	}
}
