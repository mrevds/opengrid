package app

import (
	"math"
	"path/filepath"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func evalFormula(t *testing.T, a *App, sid string, formula string) value.Value {
	t.Helper()
	if _, err := a.SetCellInput(sid, 0, 0, formula); err != nil {
		t.Fatalf("SetCellInput(%s): %v", formula, err)
	}
	sh, err := a.wb.SheetByID(sid)
	if err != nil {
		t.Fatalf("SheetByID: %v", err)
	}
	return sh.ValueAt(coord.CellRef{Row: 0, Col: 0})
}

func assertNumNear(t *testing.T, a *App, sid, formula string, want, tol float64) {
	t.Helper()
	got := evalFormula(t, a, sid, formula)
	if got.Kind != value.KindNumber {
		t.Fatalf("%s: got %+v, want number %.8f", formula, got, want)
	}
	if math.Abs(got.Num-want) > tol {
		t.Fatalf("%s: got %.10f, want %.10f (tol %.2e)", formula, got.Num, want, tol)
	}
}

func assertErrCode(t *testing.T, a *App, sid, formula string, want value.ErrorCode) {
	t.Helper()
	got := evalFormula(t, a, sid, formula)
	if got.Kind != value.KindError || got.Err != want {
		t.Fatalf("%s: got %+v, want error %v", formula, got, want)
	}
}

// TestWave2_1_FinanceReferenceValues checks all 27 Wave 2.1 financial functions against
// official Microsoft Excel documentation examples and exact mathematical identities.
func TestWave2_1_FinanceReferenceValues(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// --- ISPMT (Microsoft docs: PV=4000, rate=10%, nper=4 -> periods 0..3 = -400,-300,-200,-100) ---
	assertNumNear(t, a, sid, "=ISPMT(0.1, 0, 4, 4000)", -400, 1e-9)
	assertNumNear(t, a, sid, "=ISPMT(0.1, 1, 4, 4000)", -300, 1e-9)
	assertNumNear(t, a, sid, "=ISPMT(0.1, 3, 4, 4000)", -100, 1e-9)
	assertErrCode(t, a, sid, "=ISPMT(0.1, 1, 0, 4000)", value.ErrDiv0)

	// --- PDURATION / ПДЛИТ (Microsoft docs: PDURATION(2.5%, 2000, 2200) = 3.85986..., monthly = 87.603...) ---
	assertNumNear(t, a, sid, "=PDURATION(0.025, 2000, 2200)", math.Log(2200.0/2000.0)/math.Log(1.025), 1e-9)
	assertNumNear(t, a, sid, "=ПДЛИТ(0,025/12; 1000; 1200)", math.Log(1.2)/math.Log(1+0.025/12), 1e-9)
	assertErrCode(t, a, sid, "=PDURATION(0, 2000, 2200)", value.ErrNum)
	assertErrCode(t, a, sid, "=PDURATION(0.05, -100, 200)", value.ErrNum)

	// --- RRI / ЭКВ.СТАВКА (Microsoft docs: RRI(9, 10000, 14000) = 0.038092...) ---
	assertNumNear(t, a, sid, "=RRI(9, 10000, 14000)", math.Pow(1.4, 1.0/9.0)-1, 1e-9)
	assertNumNear(t, a, sid, "=ЭКВ.СТАВКА(9; 10000; 14000)", math.Pow(1.4, 1.0/9.0)-1, 1e-9)
	assertNumNear(t, a, sid, "=RRI(5, 100, 0)", -1, 1e-9)
	assertErrCode(t, a, sid, "=RRI(0, 100, 200)", value.ErrNum)

	// --- COUP* (Microsoft docs: settlement=DATE(2007,1,25), maturity=DATE(2008,11,15), freq=2, basis=1) ---
	// Previous coupon: 2006-11-15 (serial 39036); Next coupon: 2007-05-15 (serial 39217); Coupons left: 4.
	// Days from 2006-11-15 to 2007-01-25 = 71; coupon period 2006-11-15..2007-05-15 = 181 days; days to next = 110.
	assertNumNear(t, a, sid, "=COUPPCD(DATE(2007,1,25), DATE(2008,11,15), 2, 1)", 39036, 1e-9)
	assertNumNear(t, a, sid, "=ДАТАКУПОНДО(ДАТА(2007;1;25); ДАТА(2008;11;15); 2; 1)", 39036, 1e-9)
	assertNumNear(t, a, sid, "=COUPNCD(DATE(2007,1,25), DATE(2008,11,15), 2, 1)", 39217, 1e-9)
	assertNumNear(t, a, sid, "=ДАТАКУПОНПОСЛЕ(ДАТА(2007;1;25); ДАТА(2008;11;15); 2; 1)", 39217, 1e-9)
	assertNumNear(t, a, sid, "=COUPNUM(DATE(2007,1,25), DATE(2008,11,15), 2, 1)", 4, 1e-9)
	assertNumNear(t, a, sid, "=ЧИСЛКУПОН(ДАТА(2007;1;25); ДАТА(2008;11;15); 2; 1)", 4, 1e-9)
	assertNumNear(t, a, sid, "=COUPDAYBS(DATE(2007,1,25), DATE(2008,11,15), 2, 1)", 71, 1e-9)
	assertNumNear(t, a, sid, "=ДНЕЙКУПОНДО(ДАТА(2007;1;25); ДАТА(2008;11;15); 2; 1)", 71, 1e-9)
	assertNumNear(t, a, sid, "=COUPDAYS(DATE(2007,1,25), DATE(2008,11,15), 2, 1)", 181, 1e-9)
	assertNumNear(t, a, sid, "=ДНЕЙКУПОН(ДАТА(2007;1;25); ДАТА(2008;11;15); 2; 1)", 181, 1e-9)
	assertNumNear(t, a, sid, "=COUPDAYSNC(DATE(2007,1,25), DATE(2008,11,15), 2, 1)", 110, 1e-9)
	assertNumNear(t, a, sid, "=ДНЕЙКУПОНПОСЛЕ(ДАТА(2007;1;25); ДАТА(2008;11;15); 2; 1)", 110, 1e-9)
	// Basis 0 (30/360): COUPDAYS = 180, COUPDAYBS = 70 (15 Nov -> 25 Jan = 2*30+10), COUPDAYSNC = 110.
	assertNumNear(t, a, sid, "=COUPDAYS(DATE(2007,1,25), DATE(2008,11,15), 2, 0)", 180, 1e-9)
	assertNumNear(t, a, sid, "=COUPDAYBS(DATE(2007,1,25), DATE(2008,11,15), 2, 0)", 70, 1e-9)
	assertNumNear(t, a, sid, "=COUPDAYSNC(DATE(2007,1,25), DATE(2008,11,15), 2, 0)", 110, 1e-9)
	assertErrCode(t, a, sid, "=COUPNUM(DATE(2008,11,15), DATE(2007,1,25), 2)", value.ErrNum)
	assertErrCode(t, a, sid, "=COUPNUM(DATE(2007,1,25), DATE(2008,11,15), 3)", value.ErrNum)

	// --- ACCRINT & ACCRINTM (Microsoft docs / exact day-count math) ---
	// Regular period basis 0: 2008-03-01 to 2008-05-01 = 60 days on 30/360 -> 1000 * 0.1 * 60/360 = 16.6666667.
	assertNumNear(t, a, sid, "=ACCRINT(DATE(2008,3,1), DATE(2008,8,31), DATE(2008,5,1), 0.1, 1000, 2, 0)", 1000*0.1*60.0/360.0, 1e-9)
	assertNumNear(t, a, sid, "=НАКОПДОХОД(ДАТА(2008;3;1); ДАТА(2008;8;31); ДАТА(2008;5;1); 0,1; 1000; 2; 0)", 1000*0.1*60.0/360.0, 1e-9)
	// Basis 1 (Actual/Actual) quasi-coupon: 2008-03-01 to 2008-05-01 = 61 days in 2008-02-29..2008-08-31 (184 days).
	assertNumNear(t, a, sid, "=ACCRINT(DATE(2008,3,1), DATE(2008,8,31), DATE(2008,5,1), 0.1, 1000, 2, 1)", 1000*0.05*(61.0/184.0), 1e-9)
	// ACCRINTM: Microsoft docs example 2008-04-01 to 2008-06-15 (75 actual days), rate 10%, par 1000, basis 3 (Act/365) = 20.547945.
	assertNumNear(t, a, sid, "=ACCRINTM(DATE(2008,4,1), DATE(2008,6,15), 0.1, 1000, 3)", 1000*0.1*75.0/365.0, 1e-9)
	assertNumNear(t, a, sid, "=НАКОПДОХОДПОГАШ(ДАТА(2008;4;1); ДАТА(2008;6;15); 0,1; 1000; 3)", 1000*0.1*75.0/365.0, 1e-9)
	// Optional par defaults to 1000.
	assertNumNear(t, a, sid, "=ACCRINTM(DATE(2008,4,1), DATE(2008,6,15), 0.1)", 1000*0.1*74.0/360.0, 1e-9)

	// --- PRICE & YIELD (Microsoft docs: 2008-02-15 to 2017-11-15, rate=5.75%, yld=6.5%, red=100, freq=2, basis=0) ---
	// Exact formula result: 94.63436162132213; YIELD is exact inverse -> 0.065.
	assertNumNear(t, a, sid, "=PRICE(DATE(2008,2,15), DATE(2017,11,15), 0.0575, 0.065, 100, 2, 0)", 94.6343616213, 1e-7)
	assertNumNear(t, a, sid, "=ЦЕНА(ДАТА(2008;2;15); ДАТА(2017;11;15); 0,0575; 0,065; 100; 2; 0)", 94.6343616213, 1e-7)
	assertNumNear(t, a, sid, "=YIELD(DATE(2008,2,15), DATE(2017,11,15), 0.0575, 94.63436162132213, 100, 2, 0)", 0.065, 1e-8)
	assertNumNear(t, a, sid, "=ДОХОД(ДАТА(2008;2;15); ДАТА(2017;11;15); 0,0575; 94,63436162132213; 100; 2; 0)", 0.065, 1e-8)
	// Single-coupon closed form (N == 1): PRICE -> YIELD round-trip.
	singlePrice := evalFormula(t, a, sid, "=PRICE(DATE(2025,3,1), DATE(2025,6,1), 0.06, 0.08, 100, 2, 0)")
	if singlePrice.Kind != value.KindNumber {
		t.Fatalf("single coupon PRICE failed: %+v", singlePrice)
	}
	assertNumNear(t, a, sid, "=YIELD(DATE(2025,3,1), DATE(2025,6,1), 0.06, PRICE(DATE(2025,3,1), DATE(2025,6,1), 0.06, 0.08, 100, 2, 0), 100, 2, 0)", 0.08, 1e-9)

	// --- DURATION & MDURATION (Microsoft docs: 2008-01-01 to 2016-01-01, coupon=8%, yld=9%, freq=2, basis=1 -> 5.9937749 & 5.73567) ---
	assertNumNear(t, a, sid, "=DURATION(DATE(2008,1,1), DATE(2016,1,1), 0.08, 0.09, 2, 1)", 5.9937749555, 1e-7)
	assertNumNear(t, a, sid, "=ДЛИТ(ДАТА(2008;1;1); ДАТА(2016;1;1); 0,08; 0,09; 2; 1)", 5.9937749555, 1e-7)
	assertNumNear(t, a, sid, "=MDURATION(DATE(2008,1,1), DATE(2016,1,1), 0.08, 0.09, 2, 1)", 5.7356698139, 1e-7)
	assertNumNear(t, a, sid, "=МДЛИТ(ДАТА(2008;1;1); ДАТА(2016;1;1); 0,08; 0,09; 2; 1)", 5.7356698139, 1e-7)

	// --- PRICEDISC, YIELDDISC, RECEIVED (Microsoft docs: 2008-02-16 to 2008-03-01, basis 2 -> 14 actual days / 360) ---
	assertNumNear(t, a, sid, "=PRICEDISC(DATE(2008,2,16), DATE(2008,3,1), 0.0525, 100, 2)", 99.7958333333, 1e-7)
	assertNumNear(t, a, sid, "=ЦЕНАСКИДКА(ДАТА(2008;2;16); ДАТА(2008;3;1); 0,0525; 100; 2)", 99.7958333333, 1e-7)
	assertNumNear(t, a, sid, "=YIELDDISC(DATE(2008,2,16), DATE(2008,3,1), 99.795, 100, 2)", ((100.0-99.795)/99.795)*(360.0/14.0), 1e-9)
	assertNumNear(t, a, sid, "=ДОХОДСКИДКА(ДАТА(2008;2;16); ДАТА(2008;3;1); 99,795; 100; 2)", ((100.0-99.795)/99.795)*(360.0/14.0), 1e-9)
	assertNumNear(t, a, sid, "=RECEIVED(DATE(2008,2,15), DATE(2008,4,15), 1000000, 0.0565, 0)", 1000000.0/(1.0-0.0565*60.0/360.0), 1e-6)
	assertNumNear(t, a, sid, "=ПОЛУЧЕНО(ДАТА(2008;2;15); ДАТА(2008;4;15); 1000000; 0,0565; 0)", 1000000.0/(1.0-0.0565*60.0/360.0), 1e-6)

	// --- PRICEMAT & YIELDMAT (exact inverse identity + Microsoft docs inputs) ---
	// 2008-02-15 to 2008-04-13, issue 2007-11-15, rate 6.1%, yld 6.1%, basis 0: DIM=148, DSM=58, A=90, B=360.
	wantPM := (100.0+(148.0/360.0)*6.1)/(1.0+(58.0/360.0)*0.061) - (90.0/360.0)*6.1
	assertNumNear(t, a, sid, "=PRICEMAT(DATE(2008,2,15), DATE(2008,4,13), DATE(2007,11,15), 0.061, 0.061, 0)", wantPM, 1e-9)
	assertNumNear(t, a, sid, "=ЦЕНАПОГАШ(ДАТА(2008;2;15); ДАТА(2008;4;13); ДАТА(2007;11;15); 0,061; 0,061; 0)", wantPM, 1e-9)
	assertNumNear(t, a, sid, "=YIELDMAT(DATE(2008,2,15), DATE(2008,4,13), DATE(2007,11,15), 0.061, PRICEMAT(DATE(2008,2,15), DATE(2008,4,13), DATE(2007,11,15), 0.061, 0.061, 0), 0)", 0.061, 1e-9)
	assertNumNear(t, a, sid, "=ДОХОДПОГАШ(ДАТА(2008;2;15); ДАТА(2008;4;13); ДАТА(2007;11;15); 0,061; ЦЕНАПОГАШ(ДАТА(2008;2;15); ДАТА(2008;4;13); ДАТА(2007;11;15); 0,061; 0,061; 0); 0)", 0.061, 1e-9)

	// --- TBILLPRICE, TBILLYIELD, TBILLEQ (Microsoft docs: 2008-03-31 to 2008-06-01, DSM=62) ---
	assertNumNear(t, a, sid, "=TBILLPRICE(DATE(2008,3,31), DATE(2008,6,1), 0.09)", 98.45, 1e-9)
	assertNumNear(t, a, sid, "=ЦЕНАКЧЕК(ДАТА(2008;3;31); ДАТА(2008;6;1); 0,09)", 98.45, 1e-9)
	assertNumNear(t, a, sid, "=TBILLYIELD(DATE(2008,3,31), DATE(2008,6,1), 98.45)", 0.0914169629, 1e-8)
	assertNumNear(t, a, sid, "=ДОХОДКЧЕК(ДАТА(2008;3;31); ДАТА(2008;6;1); 98,45)", 0.0914169629, 1e-8)
	assertNumNear(t, a, sid, "=TBILLEQ(DATE(2008,3,31), DATE(2008,6,1), 0.0914)", 0.0941514935, 1e-8)
	assertNumNear(t, a, sid, "=РАВНОКЧЕК(ДАТА(2008;3;31); ДАТА(2008;6;1); 0,0914)", 0.0941514935, 1e-8)
	// >182-day T-bill branch (200 days: 1/((1+y/2)*(1+(200/365-0.5)*y)) == 1 - 0.05*200/360 = 35/36)
	assertNumNear(t, a, sid, "=TBILLEQ(DATE(2025,1,1), DATE(2025,7,20), 0.05)", 0.0520244459, 1e-8)
	// Maturity > 1 year -> #NUM!
	assertErrCode(t, a, sid, "=TBILLPRICE(DATE(2025,1,1), DATE(2026,1,2), 0.05)", value.ErrNum)

	// --- DOLLARDE & DOLLARFR (Microsoft docs: 1.02/16 = 1.125; 1.1/32 = 1.3125; 1.125->16 = 1.02; 1.125->32 = 1.04) ---
	assertNumNear(t, a, sid, "=DOLLARDE(1.02, 16)", 1.125, 1e-9)
	assertNumNear(t, a, sid, "=DOLLARDE(1.1, 32)", 1.3125, 1e-9)
	assertNumNear(t, a, sid, "=РУБЛЬ.ДЕС(1,02; 16)", 1.125, 1e-9)
	assertNumNear(t, a, sid, "=DOLLARFR(1.125, 16)", 1.02, 1e-9)
	assertNumNear(t, a, sid, "=DOLLARFR(1.125, 32)", 1.04, 1e-9)
	assertNumNear(t, a, sid, "=РУБЛЬ.ДРОБЬ(1,125; 32)", 1.04, 1e-9)
	assertNumNear(t, a, sid, "=DOLLARDE(-1.02, 16)", -1.125, 1e-9)
	assertErrCode(t, a, sid, "=DOLLARDE(1.02, 0)", value.ErrDiv0)
	assertErrCode(t, a, sid, "=DOLLARFR(1.125, -4)", value.ErrNum)

	// --- AMORLINC & AMORDEGRC (Microsoft docs: cost=2400, 2008-08-19..2008-12-31, salvage=300, rate=15%, basis=1) ---
	assertNumNear(t, a, sid, "=AMORLINC(2400, DATE(2008,8,19), DATE(2008,12,31), 300, 1, 0.15, 1)", 360, 1e-9)
	assertNumNear(t, a, sid, "=АМОРУВ(2400; ДАТА(2008;8;19); ДАТА(2008;12;31); 300; 1; 0,15; 1)", 360, 1e-9)
	assertNumNear(t, a, sid, "=AMORDEGRC(2400, DATE(2008,8,19), DATE(2008,12,31), 300, 0, 0.15, 1)", 330, 1e-9)
	assertNumNear(t, a, sid, "=AMORDEGRC(2400, DATE(2008,8,19), DATE(2008,12,31), 300, 1, 0.15, 1)", 776, 1e-9)
	assertNumNear(t, a, sid, "=AMORDEGRC(2400, DATE(2008,8,19), DATE(2008,12,31), 300, 2, 0.15, 1)", 485, 1e-9)
	assertNumNear(t, a, sid, "=AMORDEGRC(2400, DATE(2008,8,19), DATE(2008,12,31), 300, 3, 0.15, 1)", 303, 1e-9)
	assertNumNear(t, a, sid, "=АМОРУМ(2400; ДАТА(2008;8;19); ДАТА(2008;12;31); 300; 1; 0,15; 1)", 776, 1e-9)
	// Basis 2 is disallowed in AMORLINC / AMORDEGRC.
	assertErrCode(t, a, sid, "=AMORLINC(2400, DATE(2008,8,19), DATE(2008,12,31), 300, 1, 0.15, 2)", value.ErrNum)
}

// TestWave2_1_XLSXRoundTripXLFN verifies Excel 2013+ finance functions (PDURATION, RRI)
// round-trip cleanly through .xlsx with _xlfn. prefixes and cached values.
func TestWave2_1_XLSXRoundTripXLFN(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	if _, err := a.SetCellInput(sid, 0, 0, "=ПДЛИТ(0,025; 2000; 2200)"); err != nil {
		t.Fatalf("SetCellInput A1: %v", err)
	}
	if _, err := a.SetCellInput(sid, 1, 0, "=ЭКВ.СТАВКА(9; 10000; 14000)"); err != nil {
		t.Fatalf("SetCellInput A2: %v", err)
	}

	path := filepath.Join(t.TempDir(), "finance_xlfn.xlsx")
	if _, err := a.SaveFile(path); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}

	b := New(testEnv{dir: t.TempDir()}, nil, "")
	if _, err := b.OpenFile(path); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	sh := b.wb.ActiveSheet()
	v1 := sh.ValueAt(coord.CellRef{Row: 0, Col: 0})
	v2 := sh.ValueAt(coord.CellRef{Row: 1, Col: 0})
	if v1.Kind != value.KindNumber || math.Abs(v1.Num-3.8598629) > 1e-5 {
		t.Fatalf("A1 PDURATION after .xlsx round-trip: got %+v", v1)
	}
	if v2.Kind != value.KindNumber || math.Abs(v2.Num-0.0380923) > 1e-5 {
		t.Fatalf("A2 RRI after .xlsx round-trip: got %+v", v2)
	}
}
