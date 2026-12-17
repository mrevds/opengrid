package app

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func allocSetCell(t *testing.T, a *App, sid string, row, col int32, input string) {
	t.Helper()
	if _, err := a.SetCellInput(sid, row, col, input); err != nil {
		t.Fatalf("SetCellInput(%d,%d,%q): %v", row, col, input, err)
	}
}

func allocCellVal(t *testing.T, a *App, sid string, row, col int32) value.Value {
	t.Helper()
	sh, err := a.wb.SheetByID(sid)
	if err != nil {
		t.Fatalf("SheetByID: %v", err)
	}
	return sh.ValueAt(coord.CellRef{Row: row, Col: col})
}

// TestAllocateHamilton verifies ALLOCATE dynamic array spills, exact sum preservation
// without rounding loss, Hamilton largest-remainder ordering, 2D shape preservation,
// negative amounts, and error handling.
func TestAllocateHamilton(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// 1. Equal weights {1, 1, 1} for 100 with default precision (2): 33.34, 33.33, 33.33 -> sum = 100.00.
	allocSetCell(t, a, sid, 0, 0, "1")
	allocSetCell(t, a, sid, 1, 0, "1")
	allocSetCell(t, a, sid, 2, 0, "1")
	allocSetCell(t, a, sid, 0, 1, `=ALLOCATE(100, A1:A3)`)
	allocSetCell(t, a, sid, 3, 1, `=SUM(B1:B3)`)

	wantEq := []float64{33.34, 33.33, 33.33}
	for r, w := range wantEq {
		got := allocCellVal(t, a, sid, int32(r), 1)
		if got.Kind != value.KindNumber || math.Abs(got.Num-w) > 1e-9 {
			t.Fatalf("B%d: got %+v, want %.2f", r+1, got, w)
		}
	}
	if sumVal := allocCellVal(t, a, sid, 3, 1); sumVal.Kind != value.KindNumber || math.Abs(sumVal.Num-100.0) > 1e-9 {
		t.Fatalf("SUM(B1:B3): got %+v, want 100.00", sumVal)
	}

	// 2. Integer precision (precision = 0) with unequal remainders: 10 across {1, 4, 4}.
	// Exact: 1.111..., 4.444..., 4.444... -> largest remainder is index 1 -> [1, 5, 4].
	allocSetCell(t, a, sid, 0, 2, "1")
	allocSetCell(t, a, sid, 1, 2, "4")
	allocSetCell(t, a, sid, 2, 2, "4")
	allocSetCell(t, a, sid, 0, 3, `=ALLOCATE(10, C1:C3, 0)`)
	wantHam := []float64{1, 5, 4}
	for r, w := range wantHam {
		got := allocCellVal(t, a, sid, int32(r), 3)
		if got.Kind != value.KindNumber || math.Abs(got.Num-w) > 1e-9 {
			t.Fatalf("D%d: got %+v, want %.0f", r+1, got, w)
		}
	}

	// 3. Negative amount symmetric allocation: -100 across {1, 1, 1} -> -33.34, -33.33, -33.33.
	allocSetCell(t, a, sid, 0, 4, `=ALLOCATE(-100, A1:A3, 2)`)
	wantNeg := []float64{-33.34, -33.33, -33.33}
	for r, w := range wantNeg {
		got := allocCellVal(t, a, sid, int32(r), 4)
		if got.Kind != value.KindNumber || math.Abs(got.Num-w) > 1e-9 {
			t.Fatalf("E%d: got %+v, want %.2f", r+1, got, w)
		}
	}

	// 4. 2D matrix shape preservation (2x2) with a zero-weight cell.
	// Weights: [[0, 1], [1, 1]] -> 100 splits into [[0, 33.34], [33.33, 33.33]].
	allocSetCell(t, a, sid, 5, 0, "0")
	allocSetCell(t, a, sid, 5, 1, "1")
	allocSetCell(t, a, sid, 6, 0, "1")
	allocSetCell(t, a, sid, 6, 1, "1")
	allocSetCell(t, a, sid, 5, 3, `=ALLOCATE(100, A6:B7, 2)`)

	want2D := [2][2]float64{{0, 33.34}, {33.33, 33.33}}
	for dr := int32(0); dr < 2; dr++ {
		for dc := int32(0); dc < 2; dc++ {
			got := allocCellVal(t, a, sid, 5+dr, 3+dc)
			if got.Kind != value.KindNumber || math.Abs(got.Num-want2D[dr][dc]) > 1e-9 {
				t.Fatalf("2D cell (%d,%d): got %+v, want %.2f", 5+dr, 3+dc, got, want2D[dr][dc])
			}
		}
	}

	// 5. Negative precision (-1 rounds to tens): 100 across {1, 1, 1} -> 40, 30, 30.
	allocSetCell(t, a, sid, 10, 0, `=ALLOCATE(100, A1:A3, -1)`)
	wantTens := []float64{40, 30, 30}
	for r, w := range wantTens {
		got := allocCellVal(t, a, sid, int32(10+r), 0)
		if got.Kind != value.KindNumber || math.Abs(got.Num-w) > 1e-9 {
			t.Fatalf("A%d: got %+v, want %.0f", 11+r, got, w)
		}
	}

	// 6. Error cases: zero total weight and negative weight -> #NUM!.
	allocSetCell(t, a, sid, 15, 0, "0")
	allocSetCell(t, a, sid, 16, 0, "0")
	allocSetCell(t, a, sid, 15, 1, `=ALLOCATE(100, A16:A17)`)
	if got := allocCellVal(t, a, sid, 15, 1); got.Kind != value.KindError || got.Err != value.ErrNum {
		t.Fatalf("zero total weight: got %+v, want #NUM!", got)
	}

	allocSetCell(t, a, sid, 15, 2, "-1")
	allocSetCell(t, a, sid, 16, 2, "5")
	allocSetCell(t, a, sid, 15, 3, `=ALLOCATE(100, C16:C17)`)
	if got := allocCellVal(t, a, sid, 15, 3); got.Kind != value.KindError || got.Err != value.ErrNum {
		t.Fatalf("negative weight: got %+v, want #NUM!", got)
	}
}

// TestRemovedRussianFunctions_NameErrorAndXLSXRoundtrip verifies that workbooks referencing
// removed Russia-only functions open without failing, evaluate those cells to #NAME?, and
// preserve the original formula text verbatim across an .xlsx save -> reopen roundtrip.
func TestRemovedRussianFunctions_NameErrorAndXLSXRoundtrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "removed_funcs_in.xlsx")
	outPath := filepath.Join(dir, "removed_funcs_out.xlsx")

	ef := excelize.NewFile()
	formulas := []struct {
		cell    string
		row     int32
		formula string
	}{
		{"A1", 0, `AMOUNTINWORDS(1200.5)`},
		{"A2", 1, `VAT(1000,0.2)`},
		{"A3", 2, `CHECKINN("1234567894")`},
		{"A4", 3, `СУММАПРОПИСЬЮ(100)`},
	}
	for _, tc := range formulas {
		if err := ef.SetCellFormula("Sheet1", tc.cell, tc.formula); err != nil {
			t.Fatalf("SetCellFormula(%s): %v", tc.cell, err)
		}
	}
	if err := ef.SaveAs(inPath); err != nil {
		t.Fatalf("SaveAs: %v", err)
	}
	_ = ef.Close()

	a := New(testEnv{dir: dir}, nil, "")
	if _, err := a.OpenFile(inPath); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	sid := a.GetWorkbookMeta().ActiveSheetID
	sh, err := a.wb.SheetByID(sid)
	if err != nil {
		t.Fatalf("SheetByID: %v", err)
	}

	for _, tc := range formulas {
		ref := coord.CellRef{Row: tc.row, Col: 0}
		val := sh.ValueAt(ref)
		if val.Kind != value.KindError || val.Err != value.ErrName {
			t.Fatalf("%s evaluated to %+v, want #NAME?", tc.cell, val)
		}
		if raw := sh.RawInputAt(ref); raw != "="+tc.formula {
			t.Fatalf("%s formula text = %q, want %q", tc.cell, raw, "="+tc.formula)
		}
	}

	if _, err := a.SaveFile(outPath); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}

	saved, err := excelize.OpenFile(outPath)
	if err != nil {
		t.Fatalf("excelize.OpenFile(outPath): %v", err)
	}
	defer func() { _ = saved.Close() }()
	for _, tc := range formulas {
		gotFormula, err := saved.GetCellFormula("Sheet1", tc.cell)
		if err != nil {
			t.Fatalf("GetCellFormula(%s): %v", tc.cell, err)
		}
		if gotFormula != tc.formula {
			t.Fatalf("%s saved formula = %q, want %q", tc.cell, gotFormula, tc.formula)
		}
	}

	b := New(testEnv{dir: dir}, nil, "")
	if _, err := b.OpenFile(outPath); err != nil {
		t.Fatalf("reopen OpenFile: %v", err)
	}
	shB, _ := b.wb.SheetByID(b.GetWorkbookMeta().ActiveSheetID)
	for _, tc := range formulas {
		ref := coord.CellRef{Row: tc.row, Col: 0}
		val := shB.ValueAt(ref)
		if val.Kind != value.KindError || val.Err != value.ErrName {
			t.Fatalf("reopened %s evaluated to %+v, want #NAME?", tc.cell, val)
		}
	}
}
