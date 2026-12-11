package app

import (
	"fmt"
	"math"
	"strconv"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func statsEval(t *testing.T, a *App, sid string, row, col int32, formula string) value.Value {
	t.Helper()
	if _, err := a.SetCellInput(sid, row, col, formula); err != nil {
		t.Fatalf("%s: SetCellInput failed: %v", formula, err)
	}
	sh, err := a.wb.SheetByID(sid)
	if err != nil {
		t.Fatalf("sheet %q not found: %v", sid, err)
	}
	return sh.ValueAt(coord.CellRef{Row: row, Col: col})
}

func statsAssertNear(t *testing.T, label string, got value.Value, want, tol float64) {
	t.Helper()
	if got.Kind != value.KindNumber {
		t.Errorf("%s = %s (kind %v), want number %v", label, got.DisplayString(), got.Kind, want)
		return
	}
	if math.IsNaN(got.Num) || math.Abs(got.Num-want) > tol {
		t.Errorf("%s = %.12g, want %.12g (tol %g, diff %g)", label, got.Num, want, tol, math.Abs(got.Num-want))
	}
}

func statsAssertErr(t *testing.T, label string, got value.Value, want value.ErrorCode) {
	t.Helper()
	if got.Kind != value.KindError || got.Err != want {
		t.Errorf("%s = %s (kind=%v err=%v), want error %v", label, got.DisplayString(), got.Kind, got.Err, want)
	}
}

func TestWave2_2TextAwareAggregates(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Column A: Excel docs AVERAGEA example {10, 7, 9, 2, "Not available"}
	inputsA := []string{"10", "7", "9", "2", "Not available"}
	for r, s := range inputsA {
		_, _ = a.SetCellInput(sid, int32(r), 0, s)
	}
	// Column B: {0, 0.2, 0.5, 0.4, TRUE}
	inputsB := []string{"0", "0.2", "0.5", "0.4", "TRUE"}
	for r, s := range inputsB {
		_, _ = a.SetCellInput(sid, int32(r), 1, s)
	}
	// Column C: {-5, -2, "text"}
	inputsC := []string{"-5", "-2", "text"}
	for r, s := range inputsC {
		_, _ = a.SetCellInput(sid, int32(r), 2, s)
	}
	// Column D: {5, 2, FALSE}
	inputsD := []string{"5", "2", "FALSE"}
	for r, s := range inputsD {
		_, _ = a.SetCellInput(sid, int32(r), 3, s)
	}
	// Column E: empty cells + error at E5
	_, _ = a.SetCellInput(sid, 4, 4, "=1/0")

	cases := []struct {
		f    string
		want float64
		tol  float64
	}{
		{"=AVERAGEA(A1:A5)", 5.6, 1e-12},
		{"=MAXA(A1:A5)", 10, 1e-12},
		{"=MINA(A1:A5)", 0, 1e-12},
		{"=AVERAGEA(B1:B5)", 0.42, 1e-12},
		{"=MAXA(B1:B5)", 1, 1e-12},
		{"=MINA(B1:B5)", 0, 1e-12},
		{"=MAXA(C1:C3)", 0, 1e-12},
		{"=MINA(C1:C3)", -5, 1e-12},
		{"=MINA(D1:D3)", 0, 1e-12},
		{"=MAXA(D1:D3)", 5, 1e-12},
		// Empty range: MAXA/MINA -> 0
		{"=MAXA(E1:E3)", 0, 1e-12},
		{"=MINA(E1:E3)", 0, 1e-12},
		// Single cell text reference counts as 0; direct numeric text coerces to number
		{"=AVERAGEA(A1, A5)", 5, 1e-12},
		{"=AVERAGEA(10, \"6\", TRUE, FALSE)", 4.25, 1e-12},
	}
	for i, tc := range cases {
		got := statsEval(t, a, sid, int32(i), 10, tc.f)
		statsAssertNear(t, tc.f, got, tc.want, tc.tol)
	}

	statsAssertErr(t, "AVERAGEA empty", statsEval(t, a, sid, 20, 10, "=AVERAGEA(E1:E3)"), value.ErrDiv0)
	statsAssertErr(t, "AVERAGEA direct non-numeric text", statsEval(t, a, sid, 21, 10, `=AVERAGEA(1, "abc")`), value.ErrValue)
	statsAssertErr(t, "MAXA error propagation", statsEval(t, a, sid, 22, 10, "=MAXA(E1:E5)"), value.ErrDiv0)
	statsAssertErr(t, "MINA error propagation", statsEval(t, a, sid, 23, 10, "=MINA(E1:E5)"), value.ErrDiv0)
}

func TestWave2_2PercentRankAndSTEYX(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Official Excel PERCENTRANK dataset
	prData := []float64{13, 12, 11, 8, 4, 3, 2, 1, 1, 1}
	for r, v := range prData {
		_, _ = a.SetCellInput(sid, int32(r), 0, strconv.FormatFloat(v, 'f', -1, 64))
	}
	// Single-element dataset at B1
	_, _ = a.SetCellInput(sid, 0, 1, "5")

	// Official Excel STEYX dataset: y in C1:C7, x in D1:D7
	steyxY := []float64{2, 3, 9, 1, 8, 7, 5}
	steyxX := []float64{6, 5, 11, 7, 5, 4, 4}
	for r := range steyxY {
		_, _ = a.SetCellInput(sid, int32(r), 2, strconv.FormatFloat(steyxY[r], 'f', -1, 64))
		_, _ = a.SetCellInput(sid, int32(r), 3, strconv.FormatFloat(steyxX[r], 'f', -1, 64))
	}
	// Exact linear data: E1:E4 (y = 2x + 1), F1:F4 (x)
	for r := range 4 {
		x := float64(r + 1)
		_, _ = a.SetCellInput(sid, int32(r), 4, strconv.FormatFloat(2*x+1, 'f', -1, 64))
		_, _ = a.SetCellInput(sid, int32(r), 5, strconv.FormatFloat(x, 'f', -1, 64))
	}
	// Constant x in G1:G4
	for r := range 4 {
		_, _ = a.SetCellInput(sid, int32(r), 6, "3")
	}

	cases := []struct {
		f    string
		want float64
		tol  float64
	}{
		{"=PERCENTRANK(A1:A10, 2)", 0.333, 1e-12},
		{"=PERCENTRANK.INC(A1:A10, 2)", 0.333, 1e-12},
		{"=PERCENTRANK.INC(A1:A10, 4)", 0.555, 1e-12}, // truncated, not rounded to 0.556
		{"=PERCENTRANK.INC(A1:A10, 8)", 0.666, 1e-12},
		{"=PERCENTRANK.INC(A1:A10, 5)", 0.583, 1e-12},
		{"=PERCENTRANK.INC(A1:A10, 2, 4)", 0.3333, 1e-12},
		{"=PERCENTRANK.INC(A1:A10, 1)", 0, 1e-12},
		{"=PERCENTRANK.INC(A1:A10, 13)", 1, 1e-12},
		{"=PERCENTRANK.EXC(A1:A10, 2)", 0.363, 1e-12},
		{"=PERCENTRANK.EXC(A1:A10, 4)", 0.545, 1e-12},
		{"=PERCENTRANK.EXC(A1:A10, 5)", 0.568, 1e-12},
		{"=PERCENTRANK.EXC(A1:A10, 1)", 0.09, 1e-12},
		{"=PERCENTRANK.EXC(A1:A10, 13)", 0.909, 1e-12},
		{"=PERCENTRANK.INC(B1:B1, 5)", 1, 1e-12},
		{"=PERCENTRANK.EXC(B1:B1, 5)", 0.5, 1e-12},
		{"=STEYX(C1:C7, D1:D7)", 3.30571895, 1e-7},
		{"=STEYX(E1:E4, F1:F4)", 0, 1e-12},
	}
	for i, tc := range cases {
		got := statsEval(t, a, sid, int32(i), 10, tc.f)
		statsAssertNear(t, tc.f, got, tc.want, tc.tol)
	}

	statsAssertErr(t, "PERCENTRANK out of range low", statsEval(t, a, sid, 20, 10, "=PERCENTRANK.INC(A1:A10, 0)"), value.ErrNA)
	statsAssertErr(t, "PERCENTRANK out of range high", statsEval(t, a, sid, 21, 10, "=PERCENTRANK.EXC(A1:A10, 14)"), value.ErrNA)
	statsAssertErr(t, "PERCENTRANK sig < 1", statsEval(t, a, sid, 22, 10, "=PERCENTRANK.INC(A1:A10, 4, 0)"), value.ErrNum)
	statsAssertErr(t, "PERCENTRANK empty", statsEval(t, a, sid, 23, 10, "=PERCENTRANK.INC(H1:H3, 1)"), value.ErrNum)
	statsAssertErr(t, "STEYX < 3 points", statsEval(t, a, sid, 24, 10, "=STEYX(E1:E2, F1:F2)"), value.ErrDiv0)
	statsAssertErr(t, "STEYX constant x", statsEval(t, a, sid, 25, 10, "=STEYX(E1:E4, G1:G4)"), value.ErrDiv0)
	statsAssertErr(t, "STEYX mismatched len", statsEval(t, a, sid, 26, 10, "=STEYX(C1:C7, D1:D5)"), value.ErrNA)
}

func TestWave2_2ZTest(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Official Excel Z.TEST dataset
	data := []float64{3, 6, 7, 8, 6, 5, 4, 2, 1, 9}
	for r, v := range data {
		_, _ = a.SetCellInput(sid, int32(r), 0, strconv.FormatFloat(v, 'f', -1, 64))
	}
	// Constant values in B1:B3
	for r := range 3 {
		_, _ = a.SetCellInput(sid, int32(r), 1, "5")
	}

	// Explicit sigma=2: z = (5.1 - 4) / (2 / sqrt(10)) = 1.739252713...
	wantSigma2 := 0.5 * math.Erfc(((5.1-4.0)/(2.0/math.Sqrt(10)))/math.Sqrt2)

	cases := []struct {
		f    string
		want float64
		tol  float64
	}{
		{"=Z.TEST(A1:A10, 4)", 0.09057419685, 1e-8},
		{"=ZTEST(A1:A10, 4)", 0.09057419685, 1e-8},
		{"=Z.TEST(A1:A10, 6)", 0.863043389, 1e-7},
		{"=Z.TEST(A1:A10, 4, 2)", wantSigma2, 1e-10},
		{"=Z.TEST(A1:A1, 3, 1)", 0.5, 1e-12},
	}
	for i, tc := range cases {
		got := statsEval(t, a, sid, int32(i), 10, tc.f)
		statsAssertNear(t, tc.f, got, tc.want, tc.tol)
	}

	statsAssertErr(t, "Z.TEST empty", statsEval(t, a, sid, 10, 10, "=Z.TEST(C1:C3, 4)"), value.ErrNA)
	statsAssertErr(t, "Z.TEST single without sigma", statsEval(t, a, sid, 11, 10, "=Z.TEST(A1:A1, 3)"), value.ErrDiv0)
	statsAssertErr(t, "Z.TEST zero sample sd", statsEval(t, a, sid, 12, 10, "=Z.TEST(B1:B3, 5)"), value.ErrDiv0)
	statsAssertErr(t, "Z.TEST sigma=0", statsEval(t, a, sid, 13, 10, "=Z.TEST(A1:A10, 4, 0)"), value.ErrDiv0)
	statsAssertErr(t, "Z.TEST sigma<0", statsEval(t, a, sid, 14, 10, "=Z.TEST(A1:A10, 4, -1)"), value.ErrNum)
}

func TestWave2_2FDistribution(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	cases := []struct {
		f    string
		want float64
		tol  float64
	}{
		// Official Excel F.DIST / F.DIST.RT / F.INV / F.INV.RT reference values
		{"=F.DIST(15.20686486, 6, 4, TRUE)", 0.99, 1e-7},
		{"=F.DIST(15.20686486, 6, 4, FALSE)", 0.0012237996, 1e-8},
		{"=F.DIST.RT(15.20686486, 6, 4)", 0.01, 1e-7},
		{"=FDIST(15.20686486, 6, 4)", 0.01, 1e-7},
		{"=F.INV(0.01, 6, 4)", 0.109309914, 1e-7},
		{"=F.INV.RT(0.01, 6, 4)", 15.20686486, 1e-6},
		{"=FINV(0.01, 6, 4)", 15.20686486, 1e-6},
		// Boundary values at x=0 and p=0/1
		{"=F.DIST(0, 2, 5, FALSE)", 1, 1e-12},
		{"=F.DIST(0, 3, 5, FALSE)", 0, 1e-12},
		{"=F.DIST(0, 3, 5, TRUE)", 0, 1e-12},
		{"=F.DIST.RT(0, 3, 5)", 1, 1e-12},
		{"=F.INV(0, 6, 4)", 0, 1e-12},
		{"=F.INV.RT(1, 6, 4)", 0, 1e-12},
		// Identities & round-trips (including df truncation)
		{"=F.DIST(2.5, 5.9, 10.7, TRUE) + F.DIST.RT(2.5, 5, 10)", 1, 1e-12},
		{"=F.DIST(F.INV(0.001, 3, 15), 3, 15, TRUE)", 0.001, 1e-11},
		{"=F.DIST(F.INV(0.975, 12, 20), 12, 20, TRUE)", 0.975, 1e-11},
		{"=F.DIST.RT(F.INV.RT(0.05, 8, 12), 8, 12)", 0.05, 1e-11},
		{"=F.DIST.RT(F.INV.RT(0.95, 1, 1), 1, 1)", 0.95, 1e-11},
	}
	for i, tc := range cases {
		got := statsEval(t, a, sid, int32(i), 0, tc.f)
		statsAssertNear(t, tc.f, got, tc.want, tc.tol)
	}

	statsAssertErr(t, "F.DIST(0,1,5,FALSE)", statsEval(t, a, sid, 30, 0, "=F.DIST(0, 1, 5, FALSE)"), value.ErrDiv0)
	statsAssertErr(t, "F.DIST x<0", statsEval(t, a, sid, 31, 0, "=F.DIST(-1, 6, 4, TRUE)"), value.ErrNum)
	statsAssertErr(t, "F.DIST.RT df<1", statsEval(t, a, sid, 32, 0, "=F.DIST.RT(2, 0, 4)"), value.ErrNum)
	statsAssertErr(t, "F.INV p=1", statsEval(t, a, sid, 33, 0, "=F.INV(1, 6, 4)"), value.ErrNum)
	statsAssertErr(t, "F.INV.RT p=0", statsEval(t, a, sid, 34, 0, "=F.INV.RT(0, 6, 4)"), value.ErrNum)
}

func TestWave2_2ChisqDistribution(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	cases := []struct {
		f    string
		want float64
		tol  float64
	}{
		// Official Excel docs values
		{"=CHISQ.DIST(0.5, 1, TRUE)", 0.5204998778, 1e-8},
		{"=CHISQ.DIST(2, 3, FALSE)", 0.2075537487, 1e-8},
		{"=CHISQ.INV(0.93, 1)", 3.283020286, 1e-7},
		{"=CHISQ.INV(0.6, 2)", -2 * math.Log(0.4), 1e-11},
		{"=CHISQ.INV.RT(0.05, 10)", 18.30703805, 1e-7},
		{"=CHIINV(0.05, 10)", 18.30703805, 1e-7},
		// Boundary values
		{"=CHISQ.DIST(0, 2, FALSE)", 0.5, 1e-12},
		{"=CHISQ.DIST(0, 3, FALSE)", 0, 1e-12},
		{"=CHISQ.DIST(0, 5, TRUE)", 0, 1e-12},
		{"=CHISQ.INV(0, 5)", 0, 1e-12},
		{"=CHISQ.INV.RT(1, 5)", 0, 1e-12},
		// Identities & round-trips across low/high df
		{"=CHISQ.DIST(7.5, 6, TRUE) + CHISQ.DIST.RT(7.5, 6)", 1, 1e-12},
		{"=CHISQ.DIST(CHISQ.INV(0.001, 1), 1, TRUE)", 0.001, 1e-11},
		{"=CHISQ.DIST(CHISQ.INV(0.999, 50), 50, TRUE)", 0.999, 1e-11},
		{"=CHISQ.DIST.RT(CHISQ.INV.RT(0.01, 25), 25)", 0.01, 1e-11},
		{"=CHISQ.DIST.RT(CHISQ.INV.RT(0.99, 1), 1)", 0.99, 1e-11},
	}
	for i, tc := range cases {
		got := statsEval(t, a, sid, int32(i), 0, tc.f)
		statsAssertNear(t, tc.f, got, tc.want, tc.tol)
	}

	statsAssertErr(t, "CHISQ.DIST(0,1,FALSE)", statsEval(t, a, sid, 25, 0, "=CHISQ.DIST(0, 1, FALSE)"), value.ErrNum)
	statsAssertErr(t, "CHISQ.DIST x<0", statsEval(t, a, sid, 26, 0, "=CHISQ.DIST(-0.1, 2, TRUE)"), value.ErrNum)
	statsAssertErr(t, "CHISQ.INV p=1", statsEval(t, a, sid, 27, 0, "=CHISQ.INV(1, 5)"), value.ErrNum)
	statsAssertErr(t, "CHISQ.INV.RT p=0", statsEval(t, a, sid, 28, 0, "=CHISQ.INV.RT(0, 5)"), value.ErrNum)
}

func TestWave2_2PoissonAndExpon(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	cases := []struct {
		f    string
		want float64
		tol  float64
	}{
		{"=POISSON.DIST(2, 5, TRUE)", 0.1246520195, 1e-9},
		{"=POISSON.DIST(2, 5, FALSE)", 0.0842243375, 1e-9},
		{"=POISSON(2, 5, TRUE)", 0.1246520195, 1e-9},
		{"=POISSON(2.9, 5, FALSE)", 0.0842243375, 1e-9}, // x truncated
		{"=POISSON.DIST(0, 0, FALSE)", 1, 1e-12},
		{"=POISSON.DIST(1, 0, FALSE)", 0, 1e-12},
		{"=POISSON.DIST(1, 0, TRUE)", 1, 1e-12},
		{"=EXPON.DIST(0.2, 10, TRUE)", 0.8646647168, 1e-9},
		{"=EXPON.DIST(0.2, 10, FALSE)", 1.3533528324, 1e-9},
		{"=EXPONDIST(0.2, 10, TRUE)", 0.8646647168, 1e-9},
		{"=EXPON.DIST(0, 5, TRUE)", 0, 1e-12},
		{"=EXPON.DIST(0, 5, FALSE)", 5, 1e-12},
	}
	for i, tc := range cases {
		got := statsEval(t, a, sid, int32(i), 0, tc.f)
		statsAssertNear(t, tc.f, got, tc.want, tc.tol)
	}

	statsAssertErr(t, "POISSON x<0", statsEval(t, a, sid, 20, 0, "=POISSON.DIST(-1, 5, TRUE)"), value.ErrNum)
	statsAssertErr(t, "POISSON mean<0", statsEval(t, a, sid, 21, 0, "=POISSON.DIST(1, -1, TRUE)"), value.ErrNum)
	statsAssertErr(t, "EXPON x<0", statsEval(t, a, sid, 22, 0, "=EXPON.DIST(-1, 1, TRUE)"), value.ErrNum)
	statsAssertErr(t, "EXPON lambda<=0", statsEval(t, a, sid, 23, 0, "=EXPON.DIST(1, 0, TRUE)"), value.ErrNum)
}

func TestWave2_2GammaFamily(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	cases := []struct {
		f    string
		want float64
		tol  float64
	}{
		// Official Excel GAMMA / GAMMALN / GAMMA.DIST / GAMMA.INV reference values
		{"=GAMMA(2.5)", 1.329340388179, 1e-9},
		{"=GAMMA(5)", 24, 1e-12},
		{"=GAMMA(-3.75)", 0.267866128861, 1e-11},
		{"=GAMMALN(4)", math.Log(6), 1e-12},
		{"=GAMMALN.PRECISE(4)", math.Log(6), 1e-12},
		{"=GAMMA.DIST(10.00001131, 9, 2, FALSE)", 0.03263913, 1e-7},
		{"=GAMMA.DIST(10.00001131, 9, 2, TRUE)", 0.068094, 1e-6},
		{"=GAMMADIST(10.00001131, 9, 2, TRUE)", 0.068094, 1e-6},
		{"=GAMMA.INV(0.068094, 9, 2)", 10.0000112, 1e-4},
		{"=GAMMAINV(0.068094, 9, 2)", 10.0000112, 1e-4},
		// Boundary & round-trip identities (including alpha < 1, alpha = 1, alpha > 1)
		{"=GAMMA.DIST(0, 1, 2.5, FALSE)", 0.4, 1e-12},
		{"=GAMMA.DIST(0, 2, 2.5, FALSE)", 0, 1e-12},
		{"=GAMMA.INV(0, 2, 3)", 0, 1e-12},
		{"=GAMMA.DIST(GAMMA.INV(0.001, 0.3, 4), 0.3, 4, TRUE)", 0.001, 1e-11},
		{"=GAMMA.DIST(GAMMA.INV(0.5, 0.3, 4), 0.3, 4, TRUE)", 0.5, 1e-11},
		{"=GAMMA.DIST(GAMMA.INV(0.9999, 25, 0.5), 25, 0.5, TRUE)", 0.9999, 1e-11},
	}
	for i, tc := range cases {
		got := statsEval(t, a, sid, int32(i), 0, tc.f)
		statsAssertNear(t, tc.f, got, tc.want, tc.tol)
	}

	statsAssertErr(t, "GAMMA(0)", statsEval(t, a, sid, 25, 0, "=GAMMA(0)"), value.ErrNum)
	statsAssertErr(t, "GAMMA(-2)", statsEval(t, a, sid, 26, 0, "=GAMMA(-2)"), value.ErrNum)
	statsAssertErr(t, "GAMMALN(0)", statsEval(t, a, sid, 27, 0, "=GAMMALN(0)"), value.ErrNum)
	statsAssertErr(t, "GAMMALN.PRECISE(-1)", statsEval(t, a, sid, 28, 0, "=GAMMALN.PRECISE(-1)"), value.ErrNum)
	statsAssertErr(t, "GAMMA.DIST(0,0.5,1,FALSE)", statsEval(t, a, sid, 29, 0, "=GAMMA.DIST(0, 0.5, 1, FALSE)"), value.ErrNum)
	statsAssertErr(t, "GAMMA.INV p=1", statsEval(t, a, sid, 30, 0, "=GAMMA.INV(1, 2, 3)"), value.ErrNum)
}

func TestWave2_2BetaFamily(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	cases := []struct {
		f    string
		want float64
		tol  float64
	}{
		// Official Excel BETA.DIST / BETADIST / BETA.INV / BETAINV reference values
		{"=BETA.DIST(2, 8, 10, TRUE, 1, 3)", 0.685470581, 1e-8},
		{"=BETA.DIST(2, 8, 10, FALSE, 1, 3)", 1.4837646, 1e-7},
		{"=BETADIST(2, 8, 10, 1, 3)", 0.685470581, 1e-8},
		{"=BETA.INV(0.685470581, 8, 10, 1, 3)", 2, 1e-7},
		{"=BETAINV(0.685470581, 8, 10, 1, 3)", 2, 1e-7},
		// Default [0, 1] bounds and exact boundary PDFs
		{"=BETA.DIST(0.5, 1, 1, TRUE)", 0.5, 1e-12},
		{"=BETA.DIST(0, 1, 3, FALSE)", 3, 1e-12},
		{"=BETA.DIST(1, 4, 1, FALSE)", 4, 1e-12},
		{"=BETA.DIST(0, 2, 3, FALSE)", 0, 1e-12},
		{"=BETA.DIST(1, 2, 3, FALSE)", 0, 1e-12},
		{"=BETA.INV(1, 2, 3, 10, 20)", 20, 1e-12},
		// Round-trips across U-shaped (a<1, b<1), skewed, and symmetric shapes
		{"=BETA.DIST(BETA.INV(0.05, 0.5, 0.5), 0.5, 0.5, TRUE)", 0.05, 1e-11},
		{"=BETA.DIST(BETA.INV(0.95, 0.5, 5), 0.5, 5, TRUE)", 0.95, 1e-11},
		{"=BETA.DIST(BETA.INV(0.01, 5, 0.5), 5, 0.5, TRUE)", 0.01, 1e-11},
		{"=BETA.DIST(BETA.INV(0.75, 10, 10, -5, 5), 10, 10, TRUE, -5, 5)", 0.75, 1e-11},
	}
	for i, tc := range cases {
		got := statsEval(t, a, sid, int32(i), 0, tc.f)
		statsAssertNear(t, tc.f, got, tc.want, tc.tol)
	}

	statsAssertErr(t, "BETA.DIST x<A", statsEval(t, a, sid, 25, 0, "=BETA.DIST(0.5, 2, 3, TRUE, 1, 3)"), value.ErrNum)
	statsAssertErr(t, "BETA.DIST A>=B", statsEval(t, a, sid, 26, 0, "=BETA.DIST(2, 2, 3, TRUE, 3, 1)"), value.ErrNum)
	statsAssertErr(t, "BETA.DIST(0,0.5,2,FALSE)", statsEval(t, a, sid, 27, 0, "=BETA.DIST(0, 0.5, 2, FALSE)"), value.ErrNum)
	statsAssertErr(t, "BETA.DIST(1,2,0.5,FALSE)", statsEval(t, a, sid, 28, 0, "=BETA.DIST(1, 2, 0.5, FALSE)"), value.ErrNum)
	statsAssertErr(t, "BETA.INV p=0", statsEval(t, a, sid, 29, 0, "=BETA.INV(0, 2, 3)"), value.ErrNum)
}

func TestWave2_2WeibullAndLognormal(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	cases := []struct {
		f    string
		want float64
		tol  float64
	}{
		{"=WEIBULL.DIST(105, 20, 100, TRUE)", 0.92958139, 1e-7},
		{"=WEIBULL.DIST(105, 20, 100, FALSE)", 0.035588864, 1e-8},
		{"=WEIBULL(105, 20, 100, TRUE)", 0.92958139, 1e-7},
		{"=WEIBULL.DIST(0, 1, 4, FALSE)", 0.25, 1e-12},
		{"=WEIBULL.DIST(0, 2, 4, FALSE)", 0, 1e-12},
		{"=LOGNORM.DIST(4, 3.5, 1.2, TRUE)", 0.0390835557, 1e-8},
		{"=LOGNORM.DIST(4, 3.5, 1.2, FALSE)", 0.0176175967, 1e-8},
		{"=LOGNORMDIST(4, 3.5, 1.2)", 0.0390835557, 1e-8},
		{"=LOGNORM.INV(0.0390835557, 3.5, 1.2)", 4, 1e-6},
		{"=LOGINV(0.0390835557, 3.5, 1.2)", 4, 1e-6},
		{"=LOGNORM.DIST(LOGNORM.INV(0.85, 1.5, 0.7), 1.5, 0.7, TRUE)", 0.85, 1e-11},
	}
	for i, tc := range cases {
		got := statsEval(t, a, sid, int32(i), 0, tc.f)
		statsAssertNear(t, tc.f, got, tc.want, tc.tol)
	}

	statsAssertErr(t, "WEIBULL(0,0.5,1,FALSE)", statsEval(t, a, sid, 20, 0, "=WEIBULL.DIST(0, 0.5, 1, FALSE)"), value.ErrNum)
	statsAssertErr(t, "LOGNORM x<=0", statsEval(t, a, sid, 21, 0, "=LOGNORM.DIST(0, 0, 1, TRUE)"), value.ErrNum)
	statsAssertErr(t, "LOGNORM.INV p=0", statsEval(t, a, sid, 22, 0, "=LOGNORM.INV(0, 0, 1)"), value.ErrNum)
	statsAssertErr(t, "LOGNORM.INV p=1", statsEval(t, a, sid, 23, 0, "=LOGNORM.INV(1, 0, 1)"), value.ErrNum)
}

func TestWave2_2DiscreteAndBinomInv(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	cases := []struct {
		f    string
		want float64
		tol  float64
	}{
		// Official Excel HYPGEOM / NEGBINOM / BINOM.INV reference values
		{"=HYPGEOM.DIST(1, 4, 8, 20, FALSE)", 0.3632610939, 1e-9},
		{"=HYPGEOM.DIST(1, 4, 8, 20, TRUE)", 0.4654282766, 1e-9},
		{"=HYPGEOMDIST(1, 4, 8, 20)", 0.3632610939, 1e-9},
		{"=HYPGEOM.DIST(4, 4, 8, 20, TRUE)", 1, 1e-12},
		{"=NEGBINOM.DIST(10, 5, 0.25, FALSE)", 0.0550486604, 1e-9},
		{"=NEGBINOM.DIST(10, 5, 0.25, TRUE)", 0.3135140585, 1e-9},
		{"=NEGBINOMDIST(10, 5, 0.25)", 0.0550486604, 1e-9},
		{"=NEGBINOM.DIST(0, 3, 1, FALSE)", 1, 1e-12},
		{"=NEGBINOM.DIST(2, 3, 1, FALSE)", 0, 1e-12},
		{"=NEGBINOM.DIST(2, 3, 1, TRUE)", 1, 1e-12},
		{"=BINOM.INV(6, 0.5, 0.75)", 4, 1e-12},
		{"=CRITBINOM(6, 0.5, 0.75)", 4, 1e-12},
		{"=BINOM.INV(0, 0.5, 0.5)", 0, 1e-12},
		{"=BINOM.INV(10, 0, 0.5)", 0, 1e-12},
		{"=BINOM.INV(10, 1, 0.5)", 10, 1e-12},
	}
	for i, tc := range cases {
		got := statsEval(t, a, sid, int32(i), 0, tc.f)
		statsAssertNear(t, tc.f, got, tc.want, tc.tol)
	}

	// Verify BINOM.INV defining property for n=100, p=0.3, alpha=0.95
	kVal := statsEval(t, a, sid, 20, 0, "=BINOM.INV(100, 0.3, 0.95)")
	if kVal.Kind != value.KindNumber {
		t.Fatalf("BINOM.INV(100,0.3,0.95) = %v", kVal)
	}
	k := int(kVal.Num)
	cdfK := statsEval(t, a, sid, 21, 0, fmt.Sprintf("=BINOM.DIST(%d, 100, 0.3, TRUE)", k))
	cdfPrev := statsEval(t, a, sid, 22, 0, fmt.Sprintf("=BINOM.DIST(%d, 100, 0.3, TRUE)", k-1))
	if cdfK.Num < 0.95 || cdfPrev.Num >= 0.95 {
		t.Errorf("BINOM.INV(100,0.3,0.95)=%d failed defining inequality: CDF(%d)=%v, CDF(%d)=%v", k, k, cdfK.Num, k-1, cdfPrev.Num)
	}

	statsAssertErr(t, "HYPGEOM out of support", statsEval(t, a, sid, 25, 0, "=HYPGEOM.DIST(5, 4, 8, 20, FALSE)"), value.ErrNum)
	statsAssertErr(t, "NEGBINOM s<1", statsEval(t, a, sid, 26, 0, "=NEGBINOM.DIST(2, 0, 0.5, FALSE)"), value.ErrNum)
	statsAssertErr(t, "BINOM.INV alpha=0", statsEval(t, a, sid, 27, 0, "=BINOM.INV(6, 0.5, 0)"), value.ErrNum)
	statsAssertErr(t, "BINOM.INV alpha=1", statsEval(t, a, sid, 28, 0, "=BINOM.INV(6, 0.5, 1)"), value.ErrNum)
}

func TestWave2_2ForecastETS(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Series 1 (Cols A=time 1..12, B=values): exact linear trend y = 10 + 5*t
	for i := range 12 {
		tm := float64(i + 1)
		_, _ = a.SetCellInput(sid, int32(i), 0, strconv.FormatFloat(tm, 'f', -1, 64))
		_, _ = a.SetCellInput(sid, int32(i), 1, strconv.FormatFloat(10+5*tm, 'f', -1, 64))
	}

	// Series 2 (Cols C=time 1..16, D=values): exact seasonal (m=4) + linear trend
	seasonPattern := []float64{-20, 30, -10, 0}
	for i := range 16 {
		tm := float64(i + 1)
		y := 100 + 2*tm + seasonPattern[i%4]
		_, _ = a.SetCellInput(sid, int32(i), 2, strconv.FormatFloat(tm, 'f', -1, 64))
		_, _ = a.SetCellInput(sid, int32(i), 3, strconv.FormatFloat(y, 'f', -1, 64))
	}

	// Series 3 (Cols E=time 1..12, F=noisy seasonal series)
	noisy := []float64{102, 134, 96, 108, 109, 141, 103, 117, 118, 150, 111, 126}
	for i, y := range noisy {
		_, _ = a.SetCellInput(sid, int32(i), 4, strconv.Itoa(i+1))
		_, _ = a.SetCellInput(sid, int32(i), 5, strconv.FormatFloat(y, 'f', -1, 64))
	}

	// Series 4 (Cols G=monthly Excel dates 2024-01-01..2024-12-01, H=linear 100,110..210)
	for m := 1; m <= 12; m++ {
		_, _ = a.SetCellInput(sid, int32(m-1), 6, fmt.Sprintf("=DATE(2024,%d,1)", m))
		_, _ = a.SetCellInput(sid, int32(m-1), 7, strconv.Itoa(90+10*m))
	}

	// Series 5 (Cols I=time 1..6 with missing t=3 & duplicate t=5, J=values)
	// t = {1, 2, 4, 5, 5, 6}, y = {10, 20, 40, 40, 60, 60} -> avg at t=5 is 50; interp at t=3 is 30 -> exact y = 10*t!
	s5t := []float64{1, 2, 4, 5, 5, 6}
	s5y := []float64{10, 20, 40, 40, 60, 60}
	for i := range s5t {
		_, _ = a.SetCellInput(sid, int32(i), 8, strconv.FormatFloat(s5t[i], 'f', -1, 64))
		_, _ = a.SetCellInput(sid, int32(i), 9, strconv.FormatFloat(s5y[i], 'f', -1, 64))
	}

	// Linear trend checks
	statsAssertNear(t, "ETS.SEASONALITY linear", statsEval(t, a, sid, 0, 12, "=FORECAST.ETS.SEASONALITY(B1:B12, A1:A12)"), 0, 1e-12)
	statsAssertNear(t, "ETS linear t=13", statsEval(t, a, sid, 1, 12, "=FORECAST.ETS(13, B1:B12, A1:A12)"), 75, 1e-6)
	statsAssertNear(t, "ETS linear t=15", statsEval(t, a, sid, 2, 12, "=FORECAST.ETS(15, B1:B12, A1:A12)"), 85, 1e-6)
	statsAssertNear(t, "ETS.CONFINT linear", statsEval(t, a, sid, 3, 12, "=FORECAST.ETS.CONFINT(13, B1:B12, A1:A12)"), 0, 1e-6)
	statsAssertNear(t, "ETS.STAT step", statsEval(t, a, sid, 4, 12, "=FORECAST.ETS.STAT(B1:B12, A1:A12, 8)"), 1, 1e-12)
	statsAssertNear(t, "ETS.STAT RMSE linear", statsEval(t, a, sid, 5, 12, "=FORECAST.ETS.STAT(B1:B12, A1:A12, 7)"), 0, 1e-6)

	// Seasonal checks
	statsAssertNear(t, "ETS.SEASONALITY m=4", statsEval(t, a, sid, 6, 12, "=FORECAST.ETS.SEASONALITY(D1:D16, C1:C16)"), 4, 1e-12)
	statsAssertNear(t, "ETS seasonal t=17", statsEval(t, a, sid, 7, 12, "=FORECAST.ETS(17, D1:D16, C1:C16)"), 114, 1e-4)
	statsAssertNear(t, "ETS seasonal t=18", statsEval(t, a, sid, 8, 12, "=FORECAST.ETS(18, D1:D16, C1:C16)"), 166, 1e-4)
	statsAssertNear(t, "ETS seasonal t=19", statsEval(t, a, sid, 9, 12, "=FORECAST.ETS(19, D1:D16, C1:C16)"), 128, 1e-4)
	statsAssertNear(t, "ETS seasonal t=20", statsEval(t, a, sid, 10, 12, "=FORECAST.ETS(20, D1:D16, C1:C16)"), 140, 1e-4)

	// Noisy series CONFINT monotonicity & STAT 1..8
	ci1_95 := statsEval(t, a, sid, 11, 12, "=FORECAST.ETS.CONFINT(13, F1:F12, E1:E12, 0.95)")
	ci1_80 := statsEval(t, a, sid, 12, 12, "=FORECAST.ETS.CONFINT(13, F1:F12, E1:E12, 0.80)")
	ci4_95 := statsEval(t, a, sid, 13, 12, "=FORECAST.ETS.CONFINT(16, F1:F12, E1:E12, 0.95)")
	if ci1_80.Kind != value.KindNumber || ci1_95.Kind != value.KindNumber || ci4_95.Kind != value.KindNumber {
		t.Fatalf("CONFINT non-numeric: %v %v %v", ci1_80, ci1_95, ci4_95)
	}
	if !(ci1_80.Num > 0 && ci1_95.Num > ci1_80.Num && ci4_95.Num >= ci1_95.Num) {
		t.Errorf("CONFINT ordering failed: ci(1,0.8)=%v ci(1,0.95)=%v ci(4,0.95)=%v", ci1_80.Num, ci1_95.Num, ci4_95.Num)
	}
	for statCode := 1; statCode <= 8; statCode++ {
		v := statsEval(t, a, sid, int32(13+statCode), 12, fmt.Sprintf("=FORECAST.ETS.STAT(F1:F12, E1:E12, %d)", statCode))
		if v.Kind != value.KindNumber || math.IsNaN(v.Num) {
			t.Errorf("FORECAST.ETS.STAT(%d) = %v, want valid number", statCode, v)
		}
		if statCode <= 3 && (v.Num <= 0 || v.Num >= 1) {
			t.Errorf("FORECAST.ETS.STAT(%d) = %v, want in (0,1)", statCode, v.Num)
		}
		if statCode >= 4 && statCode <= 7 && v.Num <= 0 {
			t.Errorf("FORECAST.ETS.STAT(%d) = %v, want > 0", statCode, v.Num)
		}
	}

	// Monthly dates progression
	statsAssertNear(t, "ETS monthly DATE(2025,1,1)", statsEval(t, a, sid, 22, 12, "=FORECAST.ETS(DATE(2025,1,1), H1:H12, G1:G12, 0)"), 220, 1e-4)

	// Missing point interpolation + duplicate aggregation (AVERAGE -> exact 70 at t=7; SUM gives larger value)
	statsAssertNear(t, "ETS missing+dup AVERAGE", statsEval(t, a, sid, 23, 12, "=FORECAST.ETS(7, J1:J6, I1:I6, 0, 1, 1)"), 70, 1e-5)
	sumAgg := statsEval(t, a, sid, 24, 12, "=FORECAST.ETS(7, J1:J6, I1:I6, 0, 1, 7)")
	if sumAgg.Kind != value.KindNumber || sumAgg.Num <= 70 {
		t.Errorf("ETS dup SUM expected > 70, got %v", sumAgg)
	}

	// Error cases
	statsAssertErr(t, "ETS target before end", statsEval(t, a, sid, 25, 12, "=FORECAST.ETS(5, B1:B12, A1:A12)"), value.ErrNum)
	statsAssertErr(t, "ETS mismatched len", statsEval(t, a, sid, 26, 12, "=FORECAST.ETS(13, B1:B10, A1:A12)"), value.ErrNA)
	statsAssertErr(t, "ETS.CONFINT bad level", statsEval(t, a, sid, 27, 12, "=FORECAST.ETS.CONFINT(13, B1:B12, A1:A12, 1)"), value.ErrNum)
	statsAssertErr(t, "ETS.STAT bad code", statsEval(t, a, sid, 28, 12, "=FORECAST.ETS.STAT(B1:B12, A1:A12, 9)"), value.ErrNum)
}

func TestWave2_2LinestLogestMultiXSEs(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Official Microsoft Excel LINEST Example 3 (Multiple Linear Regression: 4 X variables, n=11)
	// Columns A..D = X1..X4 (floor space, offices, entrances, age), Column E = Y (assessed value)
	rows := [][5]float64{
		{2310, 2, 2, 20, 142000},
		{2333, 2, 2, 12, 144000},
		{2356, 3, 1.5, 33, 151000},
		{2379, 3, 2, 43, 150000},
		{2402, 2, 3, 53, 139000},
		{2425, 4, 2, 23, 169000},
		{2448, 2, 1.5, 99, 126000},
		{2471, 2, 2, 34, 142900},
		{2494, 3, 3, 23, 163000},
		{2517, 4, 4, 55, 169000},
		{2540, 2, 3, 22, 149000},
	}
	for r, row := range rows {
		for c, v := range row {
			_, _ = a.SetCellInput(sid, int32(r), int32(c), strconv.FormatFloat(v, 'f', -1, 64))
		}
	}

	// Exact Microsoft Excel LINEST(E1:E11, A1:D11, TRUE, TRUE) values (verified via exact rational OLS):
	// Row 1 (coefficients m4, m3, m2, m1, b): -234.237164471, 2553.21066039, 12529.7681671, 27.641387366, 52317.8305073
	// Row 2 (standard errors se4, se3, se2, se1, seb): 13.2680114755, 530.669151930, 400.066838194, 5.42937404155, 12237.3616029
	// Row 3 (R^2, se_y): 0.996747993385, 970.578462929
	// Row 4 (F, df): 459.753674225, 6
	// Row 5 (ssreg, ssresid): 1732393319.22925, 5652135.316204
	wantRow1 := []float64{-234.23716447120242, 2553.210660391538, 12529.768167086751, 27.641387366020286, 52317.83050729132}
	wantRow2 := []float64{13.268011475500472, 530.6691519303826, 400.06683819395636, 5.42937404154536, 12237.361602862453}
	for c := range 5 {
		f1 := fmt.Sprintf("=INDEX(LINEST(E1:E11, A1:D11, TRUE, TRUE), 1, %d)", c+1)
		f2 := fmt.Sprintf("=INDEX(LINEST(E1:E11, A1:D11, TRUE, TRUE), 2, %d)", c+1)
		statsAssertNear(t, f1, statsEval(t, a, sid, int32(c), 10, f1), wantRow1[c], math.Abs(wantRow1[c])*1e-7+1e-6)
		statsAssertNear(t, f2, statsEval(t, a, sid, int32(c), 11, f2), wantRow2[c], math.Abs(wantRow2[c])*1e-7+1e-6)
	}
	statsAssertNear(t, "LINEST R^2", statsEval(t, a, sid, 6, 10, "=INDEX(LINEST(E1:E11, A1:D11, TRUE, TRUE), 3, 1)"), 0.99674799338451, 1e-10)
	statsAssertNear(t, "LINEST se_y", statsEval(t, a, sid, 6, 11, "=INDEX(LINEST(E1:E11, A1:D11, TRUE, TRUE), 3, 2)"), 970.5784629285141, 1e-6)
	statsAssertNear(t, "LINEST F", statsEval(t, a, sid, 7, 10, "=INDEX(LINEST(E1:E11, A1:D11, TRUE, TRUE), 4, 1)"), 459.75367422538494, 1e-6)
	statsAssertNear(t, "LINEST df", statsEval(t, a, sid, 7, 11, "=INDEX(LINEST(E1:E11, A1:D11, TRUE, TRUE), 4, 2)"), 6, 1e-12)
	statsAssertNear(t, "LINEST ssreg", statsEval(t, a, sid, 9, 10, "=INDEX(LINEST(E1:E11, A1:D11, TRUE, TRUE), 5, 1)"), 1732393319.2292504, 1e-2)
	statsAssertNear(t, "LINEST ssresid", statsEval(t, a, sid, 9, 11, "=INDEX(LINEST(E1:E11, A1:D11, TRUE, TRUE), 5, 2)"), 5652135.316204063, 1e-3)
	statsAssertErr(t, "LINEST pad #N/A", statsEval(t, a, sid, 8, 10, "=INDEX(LINEST(E1:E11, A1:D11, TRUE, TRUE), 3, 3)"), value.ErrNA)

	// Multi-X LINEST with const=FALSE: df = 11 - 4 = 7, b = 0, se_b = #N/A, se_1..se_4 > 0
	statsAssertNear(t, "LINEST const=FALSE b", statsEval(t, a, sid, 10, 10, "=INDEX(LINEST(E1:E11, A1:D11, FALSE, TRUE), 1, 5)"), 0, 1e-12)
	statsAssertErr(t, "LINEST const=FALSE se_b", statsEval(t, a, sid, 10, 11, "=INDEX(LINEST(E1:E11, A1:D11, FALSE, TRUE), 2, 5)"), value.ErrNA)
	statsAssertNear(t, "LINEST const=FALSE df", statsEval(t, a, sid, 11, 10, "=INDEX(LINEST(E1:E11, A1:D11, FALSE, TRUE), 4, 2)"), 7, 1e-12)
	for c := 1; c <= 4; c++ {
		v := statsEval(t, a, sid, int32(11+c), 10, fmt.Sprintf("=INDEX(LINEST(E1:E11, A1:D11, FALSE, TRUE), 2, %d)", c))
		if v.Kind != value.KindNumber || v.Num <= 0 {
			t.Errorf("LINEST const=FALSE se col %d = %v, want > 0", c, v)
		}
	}

	// Multi-X LOGEST(y, X, TRUE, TRUE) using 2 regressors (Cols G, H = x1, x2; Col I = y; Col J = LN(y))
	logRows := [][3]float64{
		{1, 2, 12.5},
		{2, 1, 18.2},
		{3, 3, 62.0},
		{4, 2, 74.5},
		{5, 4, 215.0},
		{6, 1, 148.0},
		{7, 3, 460.0},
	}
	for r, row := range logRows {
		_, _ = a.SetCellInput(sid, int32(r), 6, strconv.FormatFloat(row[0], 'f', -1, 64))
		_, _ = a.SetCellInput(sid, int32(r), 7, strconv.FormatFloat(row[1], 'f', -1, 64))
		_, _ = a.SetCellInput(sid, int32(r), 8, strconv.FormatFloat(row[2], 'f', -1, 64))
		_, _ = a.SetCellInput(sid, int32(r), 9, fmt.Sprintf("=LN(I%d)", r+1))
	}

	// LOGEST row 1 = exp(LINEST(LN(y), X) row 1); rows 2..5 match LINEST(LN(y), X) identically!
	for c := 1; c <= 3; c++ {
		logC := statsEval(t, a, sid, int32(20+c), 10, fmt.Sprintf("=INDEX(LOGEST(I1:I7, G1:H7, TRUE, TRUE), 1, %d)", c))
		linC := statsEval(t, a, sid, int32(20+c), 11, fmt.Sprintf("=INDEX(LINEST(J1:J7, G1:H7, TRUE, TRUE), 1, %d)", c))
		statsAssertNear(t, fmt.Sprintf("LOGEST coef col %d", c), logC, math.Exp(linC.Num), 1e-9)

		logSE := statsEval(t, a, sid, int32(24+c), 10, fmt.Sprintf("=INDEX(LOGEST(I1:I7, G1:H7, TRUE, TRUE), 2, %d)", c))
		linSE := statsEval(t, a, sid, int32(24+c), 11, fmt.Sprintf("=INDEX(LINEST(J1:J7, G1:H7, TRUE, TRUE), 2, %d)", c))
		if linSE.Kind != value.KindNumber || linSE.Num <= 0 {
			t.Fatalf("LINEST(LN(y)) SE col %d = %v, want > 0", c, linSE)
		}
		statsAssertNear(t, fmt.Sprintf("LOGEST SE col %d", c), logSE, linSE.Num, 1e-11)
	}
	// LOGEST const=FALSE -> b = 1, se_b = #N/A, se_2 and se_1 match LINEST(LN(y), X, FALSE, TRUE)
	statsAssertNear(t, "LOGEST const=FALSE b", statsEval(t, a, sid, 30, 10, "=INDEX(LOGEST(I1:I7, G1:H7, FALSE, TRUE), 1, 3)"), 1, 1e-12)
	statsAssertErr(t, "LOGEST const=FALSE se_b", statsEval(t, a, sid, 30, 11, "=INDEX(LOGEST(I1:I7, G1:H7, FALSE, TRUE), 2, 3)"), value.ErrNA)
	for c := 1; c <= 2; c++ {
		logSE := statsEval(t, a, sid, int32(31+c), 10, fmt.Sprintf("=INDEX(LOGEST(I1:I7, G1:H7, FALSE, TRUE), 2, %d)", c))
		linSE := statsEval(t, a, sid, int32(31+c), 11, fmt.Sprintf("=INDEX(LINEST(J1:J7, G1:H7, FALSE, TRUE), 2, %d)", c))
		statsAssertNear(t, fmt.Sprintf("LOGEST const=FALSE SE col %d", c), logSE, linSE.Num, 1e-11)
	}
}
