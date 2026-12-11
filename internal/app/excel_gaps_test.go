package app

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"opengrid/internal/core/coord"
)

// TestExcelGapFunctions checks the functions added after the Excel comparison against the
// values Excel's own documentation gives for the same inputs.
func TestExcelGapFunctions(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	cols := [][]float64{
		{3, 4, 5, 8, 9, 1, 2, 4, 5},    // A
		{6, 19, 3, 2, 14, 4, 5, 17, 1}, // B
		{3, 4, 5, 2, 3, 4, 5, 6, 4, 7}, // C
		{6, 7, 9, 15, 21},              // D
		{20, 28, 31, 38, 40},           // E
		{1, 9, 5, 7},                   // F (y)
		{0, 4, 2, 3},                   // G (x)
		{9, 7, 5, 3, 1},                // H
		{10, 6, 1, 5, 3},               // I
		{0.09, 0.11, 0.1},              // J
	}
	for c, col := range cols {
		for r, v := range col {
			_, _ = a.SetCellInput(sid, int32(r), int32(c), strconv.FormatFloat(v, 'f', -1, 64))
		}
	}
	cases := []struct {
		f    string
		want float64
		tol  float64
	}{
		{"=DB(1000000,100000,6,1,7)", 186083.33, 0.01},
		{"=DB(1000000,100000,6,2,7)", 259639.42, 0.01},
		{"=ФУО(1000000,100000,6,7,7)", 15845.10, 0.01},
		{"=VDB(2400,300,120,6,18)", 396.306, 0.001},
		{"=VDB(2400,300,120,6,18,1.5)", 311.809, 0.001},
		{"=VDB(2400,300,10,0,0.875,1.5)", 315, 0.001},
		{"=VDB(2400,300,3650,0,1)", 1.315, 0.001},
		{"=FVSCHEDULE(1,J1:J3)", 1.33089, 0.00001},
		{"=DISC(DATE(2018,1,25),DATE(2018,6,15),97.975,100,1)", 0.052420213, 1e-8},
		{"=INTRATE(DATE(2008,2,15),DATE(2008,5,15),1000000,1014420,2)", 0.05768, 1e-5},
		{"=SKEW(C1:C10)", 0.359543, 1e-6},
		{"=ЭКСЦЕСС(C1:C10)", -0.151799637, 1e-8},
		{"=PEARSON(H1:H5,I1:I5)", 0.699379, 1e-6},
		{"=T.DIST(60,1,TRUE)", 0.99469533, 1e-8},
		{"=T.DIST(8,3,FALSE)", 0.00073691, 1e-8},
		{"=T.DIST.2T(1.959999998,60)", 0.054644930, 1e-8},
		{"=T.INV(0.75,2)", 0.8164966, 1e-7},
		{"=T.INV.2T(0.546449,60)", 0.606533, 1e-6},
		{"=T.TEST(A1:A9,B1:B9,2,1)", 0.196016, 1e-6},
		{"=F.TEST(D1:D5,E1:E5)", 0.64831785, 1e-7},
		{"=CHISQ.DIST.RT(18.307,10)", 0.0500006, 1e-7},
		{"=CONFIDENCE.NORM(0.05,2.5,50)", 0.692952, 1e-6},
		{"=CONFIDENCE.T(0.05,1,50)", 0.284196855, 1e-8},
		{"=BINOM.DIST(6,10,0.5,FALSE)", 0.2050781, 1e-7},
		{"=BINOM.DIST(6,10,0.5,TRUE)", 0.828125, 1e-7},
		{"=INDEX(LINEST(F1:F4,G1:G4),1,1)", 2, 1e-9},
		{"=INDEX(LINEST(F1:F4,G1:G4),1,2)", 1, 1e-9},
		{"=INDEX(LINEST(F1:F4,G1:G4,TRUE,TRUE),3,1)", 1, 1e-9},
		{"=PERCENTOF(D1:D2,D1:D5)", 13.0 / 58.0, 1e-12},
	}
	for i, tc := range cases {
		ref := coord.CellRef{Row: int32(i), Col: 20}
		if _, err := a.SetCellInput(sid, ref.Row, ref.Col, tc.f); err != nil {
			t.Fatalf("%s: %v", tc.f, err)
		}
		sh, _ := a.wb.SheetByID(sid)
		v := sh.ValueAt(ref)
		if math.Abs(v.Num-tc.want) > tc.tol {
			t.Errorf("%s = %v (%s), want %v", tc.f, v.Num, v.DisplayString(), tc.want)
		}
	}
	_, _ = a.SetCellInput(sid, 40, 0, "=РУБЛЬ(1234.567)")
	sh, _ := a.wb.SheetByID(sid)
	if s := sh.ValueAt(coord.CellRef{Row: 40, Col: 0}).DisplayString(); !strings.Contains(s, "₽") || !strings.Contains(s, "57") {
		t.Errorf("DOLLAR = %q", s)
	}
}
