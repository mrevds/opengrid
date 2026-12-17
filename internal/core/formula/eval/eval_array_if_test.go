package eval_test

import (
	"testing"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/formula/eval"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func evalFormula(t *testing.T, e *eval.Evaluator, wb *workbook.Workbook, sheetID, formula string) eval.Result {
	t.Helper()
	expr, err := parser.Parse(formula)
	if err != nil {
		t.Fatalf("Parse(%q): %v", formula, err)
	}
	return e.EvalResult(wb, sheetID, coord.CellRef{Row: 0, Col: 0}, expr)
}

func TestEvalIfScalarShortCircuit(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	e := eval.New(nil)

	res := evalFormula(t, e, wb, sh.ID, "=IF(1=1, 42, 1/0)")
	if res.IsArray || res.Scalar != value.Number(42) {
		t.Fatalf("IF(1=1, 42, 1/0) = %#v, want 42", res)
	}

	res = evalFormula(t, e, wb, sh.ID, "=IF(1=2, 1/0, 99)")
	if res.IsArray || res.Scalar != value.Number(99) {
		t.Fatalf("IF(1=2, 1/0, 99) = %#v, want 99", res)
	}

	res = evalFormula(t, e, wb, sh.ID, "=IF(1=2, 10)")
	if res.IsArray || res.Scalar != value.Bool(false) {
		t.Fatalf("IF(1=2, 10) = %#v, want FALSE", res)
	}
}

func TestEvalIfArrayAggregations(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	e := eval.New(nil)

	// H1:H10 = 1..10 (5 values > 3? Wait: 4..10 is 7; let's put exactly 5 values > 3)
	hVals := []float64{1, 2, 3, 4, 5, 2, 1, 6, 7, 8}
	iVals := []string{"banana", "pear", "orange", "apple", "kiwi", "apple", "grape", "apple", "melon", "plum"}
	for r := 0; r < 10; r++ {
		sh.Grid.SetValue(coord.CellRef{Row: int32(r), Col: 7}, value.Number(hVals[r])) // H1:H10
		sh.Grid.SetValue(coord.CellRef{Row: int32(r), Col: 8}, value.String(iVals[r])) // I1:I10
	}

	sumRes := evalFormula(t, e, wb, sh.ID, "=SUM(IF(H1:H10>3,1,0))")
	if sumRes.IsArray || sumRes.Scalar != value.Number(5) {
		t.Fatalf("SUM(IF(H1:H10>3,1,0)) = %#v, want 5", sumRes)
	}

	// Row 1 is "banana" (NOT "apple"), H1=1; H4=4 ("apple"), H6=2 ("apple"), H8=6 ("apple") -> MAX = 6.
	maxRes := evalFormula(t, e, wb, sh.ID, `=MAX(IF(I1:I10="apple",H1:H10))`)
	if maxRes.IsArray || maxRes.Scalar != value.Number(6) {
		t.Fatalf(`MAX(IF(I1:I10="apple",H1:H10)) = %#v, want 6`, maxRes)
	}
}

func TestEvalIfArray2DBroadcastAndErrors(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	e := eval.New(nil)

	// 2D matrix condition: {1, 4; 2, 5} > 3 -> {FALSE, TRUE; FALSE, TRUE}
	res := evalFormula(t, e, wb, sh.ID, "=IF({1,4;2,5}>3, {10,20;30,40}, 0)")
	if !res.IsArray || res.Array.Rows != 2 || res.Array.Cols != 2 {
		t.Fatalf("2D array IF shape = %#v, want 2x2 array", res)
	}
	want := []value.Value{
		value.Number(0), value.Number(20),
		value.Number(0), value.Number(40),
	}
	for i, w := range want {
		if res.Array.Data[i] != w {
			t.Fatalf("2D array IF[%d] = %v, want %v", i, res.Array.Data[i], w)
		}
	}

	// Cross-axis broadcasting: 2x1 cond ({TRUE; FALSE}) with 1x2 true ({100, 200}) and scalar false (-1)
	bcast := evalFormula(t, e, wb, sh.ID, "=IF({TRUE;FALSE}, {100,200}, -1)")
	if !bcast.IsArray || bcast.Array.Rows != 2 || bcast.Array.Cols != 2 {
		t.Fatalf("broadcast 2x1 x 1x2 shape = %#v, want 2x2", bcast)
	}
	wantBcast := []value.Value{
		value.Number(100), value.Number(200),
		value.Number(-1), value.Number(-1),
	}
	for i, w := range wantBcast {
		if bcast.Array.Data[i] != w {
			t.Fatalf("broadcast IF[%d] = %v, want %v", i, bcast.Array.Data[i], w)
		}
	}

	// Mismatched dimensions produce #N/A for out-of-bounds cells
	mismatch := evalFormula(t, e, wb, sh.ID, "=IF({TRUE;FALSE;TRUE}, {10;20}, 0)")
	if !mismatch.IsArray || mismatch.Array.Rows != 3 || mismatch.Array.Cols != 1 {
		t.Fatalf("mismatch IF shape = %#v, want 3x1", mismatch)
	}
	wantMismatch := []value.Value{
		value.Number(10),
		value.Number(0),
		value.Error(value.ErrNA),
	}
	for i, w := range wantMismatch {
		if mismatch.Array.Data[i] != w {
			t.Fatalf("mismatch IF[%d] = %v, want %v", i, mismatch.Array.Data[i], w)
		}
	}

	// Error propagation in condition and selective branch evaluation
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.Number(1))            // A1
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.String("bad"))        // A2 -> #VALUE! in ToBool
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.Error(value.ErrDiv0)) // A3 -> #DIV/0!
	sh.Grid.SetValue(coord.CellRef{Row: 3, Col: 0}, value.Number(0))            // A4
	errCond := evalFormula(t, e, wb, sh.ID, "=IF(A1:A4, 10, 20)")
	if !errCond.IsArray || errCond.Array.Rows != 4 || errCond.Array.Cols != 1 {
		t.Fatalf("errCond shape = %#v, want 4x1", errCond)
	}
	wantErrCond := []value.Value{
		value.Number(10),
		value.Error(value.ErrValue),
		value.Error(value.ErrDiv0),
		value.Number(20),
	}
	for i, w := range wantErrCond {
		if errCond.Array.Data[i] != w {
			t.Fatalf("errCond[%d] = %v, want %v", i, errCond.Array.Data[i], w)
		}
	}

	// Error in false branch only affects elements where condition is FALSE
	branchErr := evalFormula(t, e, wb, sh.ID, "=IF({TRUE;FALSE}, 42, 1/0)")
	if !branchErr.IsArray || branchErr.Array.Rows != 2 || branchErr.Array.Cols != 1 {
		t.Fatalf("branchErr shape = %#v, want 2x1", branchErr)
	}
	if branchErr.Array.Data[0] != value.Number(42) || branchErr.Array.Data[1] != value.Error(value.ErrDiv0) {
		t.Fatalf("branchErr = %v, want [42, #DIV/0!]", branchErr.Array.Data)
	}
}

func TestEvalIfArraySpill(t *testing.T) {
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

	// A1:A3 = {1, 2, 3}, B1:B3 = {10, 20, 30}
	set(0, 0, "1")
	set(1, 0, "2")
	set(2, 0, "3")
	set(0, 1, "10")
	set(1, 1, "20")
	set(2, 1, "30")

	// C1 =IF(A1:A3>1, B1:B3, 0) -> spills C1:C3 = {0, 20, 30}
	set(0, 2, "=IF(A1:A3>1, B1:B3, 0)")

	want := []float64{0, 20, 30}
	for r, w := range want {
		got := sh.ValueAt(coord.CellRef{Row: int32(r), Col: 2})
		if got != value.Number(w) {
			t.Fatalf("C%d = %v, want %v", r+1, got, w)
		}
	}
	rg, ok := sh.Spills[coord.CellRef{Row: 0, Col: 2}]
	if !ok {
		t.Fatalf("expected C1 to record a spill range")
	}
	if rg.Start.Row != 0 || rg.End.Row != 2 || rg.Start.Col != 2 || rg.End.Col != 2 {
		t.Fatalf("spill range = %#v, want C1:C3", rg)
	}
}
