package dag

import (
	"math"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func TestWave2SumProductTextLambdaAndTrace(t *testing.T) {
	wb, h, sid := newTestSheetWithEngine()
	eng := wb.Recalc.(*Engine)

	mustSet(t, wb, h, sid, "A1", "2")
	mustSet(t, wb, h, sid, "A2", "3")
	mustSet(t, wb, h, sid, "A3", "4")
	mustSet(t, wb, h, sid, "B1", "10")
	mustSet(t, wb, h, sid, "B2", "20")
	mustSet(t, wb, h, sid, "B3", "30")

	// SUMPRODUCT(A1:A3, B1:B3) = 2*10 + 3*20 + 4*30 = 200
	mustSet(t, wb, h, sid, "C1", "=SUMPRODUCT(A1:A3, B1:B3)")
	// TEXT formatting
	mustSet(t, wb, h, sid, "C2", `=TEXT(DATE(2026, 12, 8), "dd.mm.yyyy")`)
	// LET + LAMBDA
	mustSet(t, wb, h, sid, "C3", "=LET(sq, LAMBDA(x, x*x), sq(7))")
	// Named LAMBDA via NameManager
	_ = wb.DefineName("ADDTAX", "=LAMBDA(v, v*1.2)")
	mustSet(t, wb, h, sid, "C4", "=ADDTAX(100)")
	// MAP + LAMBDA spilling into D1:D3
	mustSet(t, wb, h, sid, "D1", "=MAP(A1:A3, LAMBDA(x, x*10))")
	// REDUCE + LAMBDA: sum of squares of A1:A3 = 4 + 9 + 16 = 29
	mustSet(t, wb, h, sid, "C5", "=REDUCE(0, A1:A3, LAMBDA(acc, x, acc + x*x))")
	// SCAN + LAMBDA: running sum into E1:E3 = 2, 5, 9
	mustSet(t, wb, h, sid, "E1", "=SCAN(0, A1:A3, LAMBDA(acc, x, acc + x))")
	// TEXTBEFORE / TEXTAFTER / REGEXREPLACE / XMATCH
	mustSet(t, wb, h, sid, "C6", `=TEXTBEFORE("user@opengrid.dev", "@")`)
	mustSet(t, wb, h, sid, "C7", `=REGEXREPLACE("Order #421", "\d+", "999")`)
	mustSet(t, wb, h, sid, "C8", `=XMATCH(20, B1:B3)`)

	if got := getVal(t, wb, sid, "C1"); got != value.Number(200) {
		t.Errorf("SUMPRODUCT C1 = %+v, want 200", got)
	}
	if got := getVal(t, wb, sid, "C2"); got != value.String("08.12.2026") {
		t.Errorf("TEXT C2 = %+v, want 08.12.2026", got)
	}
	if got := getVal(t, wb, sid, "C3"); got != value.Number(49) {
		t.Errorf("LET+LAMBDA C3 = %+v, want 49", got)
	}
	if got := getVal(t, wb, sid, "C4"); math.Abs(got.Num-120) > 1e-9 {
		t.Errorf("Named LAMBDA C4 = %+v, want 120", got)
	}
	if got := getVal(t, wb, sid, "D3"); got != value.Number(40) {
		t.Errorf("MAP D3 = %+v, want 40", got)
	}
	if got := getVal(t, wb, sid, "C5"); got != value.Number(29) {
		t.Errorf("REDUCE C5 = %+v, want 29", got)
	}
	if got := getVal(t, wb, sid, "E3"); got != value.Number(9) {
		t.Errorf("SCAN E3 = %+v, want 9", got)
	}
	if got := getVal(t, wb, sid, "C6"); got != value.String("user") {
		t.Errorf("TEXTBEFORE C6 = %+v, want user", got)
	}
	if got := getVal(t, wb, sid, "C7"); got != value.String("Order #999") {
		t.Errorf("REGEXREPLACE C7 = %+v, want Order #999", got)
	}
	if got := getVal(t, wb, sid, "C8"); got != value.Number(2) {
		t.Errorf("XMATCH C8 = %+v, want 2", got)
	}

	// TraceCell on C1 should report precedents A1 and B1.
	prec, _ := eng.TraceCell(sid, coord.CellRef{Row: 0, Col: 2})
	if len(prec) < 2 {
		t.Errorf("TraceCell(C1) precedents = %+v, want >= 2", prec)
	}
}
