package app

import (
	"math"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func w23SetCells(t *testing.T, a *App, sid string, startRow, startCol int32, rows [][]string) {
	t.Helper()
	for r, row := range rows {
		for c, raw := range row {
			if raw == "" {
				continue
			}
			if _, err := a.SetCellInput(sid, startRow+int32(r), startCol+int32(c), raw); err != nil {
				t.Fatalf("SetCellInput(%d,%d,%q): %v", startRow+int32(r), startCol+int32(c), raw, err)
			}
		}
	}
}

func w23CellVal(t *testing.T, a *App, sid string, r, c int32) value.Value {
	t.Helper()
	sh, err := a.wb.SheetByID(sid)
	if err != nil {
		t.Fatalf("SheetByID: %v", err)
	}
	return sh.ValueAt(coord.CellRef{Row: r, Col: c})
}

func w23AssertNum(t *testing.T, a *App, sid string, r, c int32, want, tol float64) {
	t.Helper()
	got := w23CellVal(t, a, sid, r, c)
	if got.Kind != value.KindNumber {
		t.Fatalf("cell(%d,%d): got %+v, want number %g", r, c, got, want)
	}
	if math.Abs(got.Num-want) > tol {
		t.Fatalf("cell(%d,%d): got %.10f, want %.10f (tol %.2e)", r, c, got.Num, want, tol)
	}
}

func w23AssertStr(t *testing.T, a *App, sid string, r, c int32, want string) {
	t.Helper()
	got := w23CellVal(t, a, sid, r, c)
	if got.Kind != value.KindString || got.Str != want {
		t.Fatalf("cell(%d,%d): got %+v, want string %q", r, c, got, want)
	}
}

func w23AssertBool(t *testing.T, a *App, sid string, r, c int32, want bool) {
	t.Helper()
	got := w23CellVal(t, a, sid, r, c)
	if got.Kind != value.KindBool || got.Bool != want {
		t.Fatalf("cell(%d,%d): got %+v, want bool %v", r, c, got, want)
	}
}

func w23AssertEmpty(t *testing.T, a *App, sid string, r, c int32) {
	t.Helper()
	got := w23CellVal(t, a, sid, r, c)
	if !got.IsEmpty() {
		t.Fatalf("cell(%d,%d): got %+v, want empty", r, c, got)
	}
}

func w23AssertErr(t *testing.T, a *App, sid string, r, c int32, want value.ErrorCode) {
	t.Helper()
	got := w23CellVal(t, a, sid, r, c)
	if got.Kind != value.KindError || got.Err != want {
		t.Fatalf("cell(%d,%d): got %+v, want error %v", r, c, got, want)
	}
}

func TestWave2_3_ByRowByColMakeArrayIsOmitted(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Populate A1:C3 matrix:
	// 1, 2, 3
	// 4, 5, 6
	// 7, 8, 9
	w23SetCells(t, a, sid, 0, 0, [][]string{
		{"1", "2", "3"},
		{"4", "5", "6"},
		{"7", "8", "9"},
	})

	// BYROW with LAMBDA -> spills 3x1 at E1:E3 (6, 15, 24).
	if _, err := a.SetCellInput(sid, 0, 4, "=BYROW(A1:C3, LAMBDA(r, SUM(r)))"); err != nil {
		t.Fatalf("BYROW set: %v", err)
	}
	w23AssertNum(t, a, sid, 0, 4, 6, 1e-9)
	w23AssertNum(t, a, sid, 1, 4, 15, 1e-9)
	w23AssertNum(t, a, sid, 2, 4, 24, 1e-9)
	w23AssertEmpty(t, a, sid, 3, 4)

	// BYROW with eta-reduced function (MAX) and Russian alias (СУММ).
	if _, err := a.SetCellInput(sid, 0, 5, "=BYROW(A1:C3, MAX)"); err != nil {
		t.Fatalf("BYROW eta set: %v", err)
	}
	w23AssertNum(t, a, sid, 0, 5, 3, 1e-9)
	w23AssertNum(t, a, sid, 1, 5, 6, 1e-9)
	w23AssertNum(t, a, sid, 2, 5, 9, 1e-9)

	if _, err := a.SetCellInput(sid, 0, 6, "=BYROW(A1:C3, СУММ)"); err != nil {
		t.Fatalf("BYROW RU eta set: %v", err)
	}
	w23AssertNum(t, a, sid, 0, 6, 6, 1e-9)
	w23AssertNum(t, a, sid, 2, 6, 24, 1e-9)

	// BYROW returning multi-cell array from lambda -> #CALC!.
	if _, err := a.SetCellInput(sid, 4, 4, "=BYROW(A1:C3, LAMBDA(r, r*2))"); err != nil {
		t.Fatalf("BYROW #CALC! set: %v", err)
	}
	w23AssertErr(t, a, sid, 4, 4, value.ErrCalc)

	// BYCOL with LAMBDA -> spills 1x3 at A5:C5 (12, 15, 18).
	if _, err := a.SetCellInput(sid, 4, 0, "=BYCOL(A1:C3, LAMBDA(c, SUM(c)))"); err != nil {
		t.Fatalf("BYCOL set: %v", err)
	}
	w23AssertNum(t, a, sid, 4, 0, 12, 1e-9)
	w23AssertNum(t, a, sid, 4, 1, 15, 1e-9)
	w23AssertNum(t, a, sid, 4, 2, 18, 1e-9)
	w23AssertEmpty(t, a, sid, 4, 3)

	// BYCOL with eta-reduced AVERAGE.
	if _, err := a.SetCellInput(sid, 5, 0, "=BYCOL(A1:C3, AVERAGE)"); err != nil {
		t.Fatalf("BYCOL eta set: %v", err)
	}
	w23AssertNum(t, a, sid, 5, 0, 4, 1e-9)
	w23AssertNum(t, a, sid, 5, 1, 5, 1e-9)
	w23AssertNum(t, a, sid, 5, 2, 6, 1e-9)

	// BYCOL returning multi-cell array -> #CALC!.
	if _, err := a.SetCellInput(sid, 6, 0, "=BYCOL(A1:C3, LAMBDA(c, c+1))"); err != nil {
		t.Fatalf("BYCOL #CALC! set: %v", err)
	}
	w23AssertErr(t, a, sid, 6, 0, value.ErrCalc)

	// MAKEARRAY -> 3x4 multiplication table at A10:D12.
	if _, err := a.SetCellInput(sid, 9, 0, "=MAKEARRAY(3, 4, LAMBDA(r, c, r*c))"); err != nil {
		t.Fatalf("MAKEARRAY set: %v", err)
	}
	for r := 0; r < 3; r++ {
		for c := 0; c < 4; c++ {
			w23AssertNum(t, a, sid, int32(9+r), int32(c), float64((r+1)*(c+1)), 1e-9)
		}
	}
	w23AssertEmpty(t, a, sid, 12, 0)
	w23AssertEmpty(t, a, sid, 9, 4)

	// MAKEARRAY validation errors.
	if _, err := a.SetCellInput(sid, 13, 0, "=MAKEARRAY(0, 3, LAMBDA(r, c, r+c))"); err != nil {
		t.Fatalf("MAKEARRAY 0 set: %v", err)
	}
	w23AssertErr(t, a, sid, 13, 0, value.ErrValue)

	if _, err := a.SetCellInput(sid, 13, 1, "=MAKEARRAY(2000, 2000, LAMBDA(r, c, 1))"); err != nil {
		t.Fatalf("MAKEARRAY OOM set: %v", err)
	}
	w23AssertErr(t, a, sid, 13, 1, value.ErrNum)

	if _, err := a.SetCellInput(sid, 13, 2, "=MAKEARRAY(2, 2, LAMBDA(r, r))"); err != nil {
		t.Fatalf("MAKEARRAY wrong arity set: %v", err)
	}
	w23AssertErr(t, a, sid, 13, 2, value.ErrValue)

	// ISOMITTED inside LAMBDA (omitted trailing, omitted middle, provided, empty cell ref, LET-bound).
	if _, err := a.SetCellInput(sid, 15, 0, "=LAMBDA(x, y, IF(ISOMITTED(y), x*10, x+y))(5)"); err != nil {
		t.Fatalf("ISOMITTED omitted trailing: %v", err)
	}
	w23AssertNum(t, a, sid, 15, 0, 50, 1e-9)

	if _, err := a.SetCellInput(sid, 15, 1, "=LAMBDA(x, y, IF(ISOMITTED(y), x*10, x+y))(5, 3)"); err != nil {
		t.Fatalf("ISOMITTED provided: %v", err)
	}
	w23AssertNum(t, a, sid, 15, 1, 8, 1e-9)

	if _, err := a.SetCellInput(sid, 15, 2, "=LAMBDA(x, y, z, IF(ISOMITTED(y), x+z, x+y+z))(5, , 3)"); err != nil {
		t.Fatalf("ISOMITTED middle: %v", err)
	}
	w23AssertNum(t, a, sid, 15, 2, 8, 1e-9)

	if _, err := a.SetCellInput(sid, 15, 3, "=LET(fn, LAMBDA(a, b, IF(ISOMITTED(b), a+1, a+b)), fn(10))"); err != nil {
		t.Fatalf("ISOMITTED LET: %v", err)
	}
	w23AssertNum(t, a, sid, 15, 3, 11, 1e-9)

	// Passing an empty cell reference is NOT omitted (returns FALSE).
	if _, err := a.SetCellInput(sid, 15, 4, "=LAMBDA(a, ISOMITTED(a))(Z99)"); err != nil {
		t.Fatalf("ISOMITTED empty cell: %v", err)
	}
	w23AssertBool(t, a, sid, 15, 4, false)

	// Direct ISOMITTED on cell ref / literal -> FALSE.
	if _, err := a.SetCellInput(sid, 15, 5, "=ISOMITTED(Z99)"); err != nil {
		t.Fatalf("ISOMITTED direct cell: %v", err)
	}
	w23AssertBool(t, a, sid, 15, 5, false)

	// Calling 1-param LAMBDA with 0 args -> ISOMITTED is TRUE.
	if _, err := a.SetCellInput(sid, 15, 6, "=LAMBDA(a, ISOMITTED(a))()"); err != nil {
		t.Fatalf("ISOMITTED zero args: %v", err)
	}
	w23AssertBool(t, a, sid, 15, 6, true)
}

func TestWave2_3_TrimRangeAndDotRefs(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Place data inside B2:C4 within A1:D6 (row 1, rows 5-6, col A, col D are blank).
	w23SetCells(t, a, sid, 1, 1, [][]string{
		{"10", "20"},
		{"30", "40"},
		{"50", "60"},
	})

	// TRIMRANGE default (3, 3) -> 3x2 spilling at F1:G3.
	if _, err := a.SetCellInput(sid, 0, 5, "=TRIMRANGE(A1:D6)"); err != nil {
		t.Fatalf("TRIMRANGE default: %v", err)
	}
	w23AssertNum(t, a, sid, 0, 5, 10, 1e-9)
	w23AssertNum(t, a, sid, 0, 6, 20, 1e-9)
	w23AssertNum(t, a, sid, 2, 5, 50, 1e-9)
	w23AssertNum(t, a, sid, 2, 6, 60, 1e-9)
	w23AssertEmpty(t, a, sid, 3, 5)
	w23AssertEmpty(t, a, sid, 0, 7)

	// TRIMRANGE(A1:D6, 2, 2) -> trailing only -> keeps row 1 and col A -> 4x3.
	if _, err := a.SetCellInput(sid, 0, 9, "=ROWS(TRIMRANGE(A1:D6, 2, 2))"); err != nil {
		t.Fatalf("TRIMRANGE trailing rows: %v", err)
	}
	w23AssertNum(t, a, sid, 0, 9, 4, 1e-9)
	if _, err := a.SetCellInput(sid, 1, 9, "=COLUMNS(TRIMRANGE(A1:D6, 2, 2))"); err != nil {
		t.Fatalf("TRIMRANGE trailing cols: %v", err)
	}
	w23AssertNum(t, a, sid, 1, 9, 3, 1e-9)

	// TRIMRANGE(A1:D6, 1, 0) -> leading rows only, no col trim -> 5x4.
	if _, err := a.SetCellInput(sid, 2, 9, "=ROWS(TRIMRANGE(A1:D6, 1, 0))"); err != nil {
		t.Fatalf("TRIMRANGE leading rows: %v", err)
	}
	w23AssertNum(t, a, sid, 2, 9, 5, 1e-9)
	if _, err := a.SetCellInput(sid, 3, 9, "=COLUMNS(TRIMRANGE(A1:D6, 1, 0))"); err != nil {
		t.Fatalf("TRIMRANGE no col trim: %v", err)
	}
	w23AssertNum(t, a, sid, 3, 9, 4, 1e-9)

	// Dot-ref trim range operators: A1.:.D6 (3x2), A1:.D6 (4x3), A1.:D6 (5x3).
	if _, err := a.SetCellInput(sid, 5, 5, "=ROWS(A1.:.D6)"); err != nil {
		t.Fatalf("dot both rows: %v", err)
	}
	w23AssertNum(t, a, sid, 5, 5, 3, 1e-9)
	if _, err := a.SetCellInput(sid, 5, 6, "=COLUMNS(A1.:.D6)"); err != nil {
		t.Fatalf("dot both cols: %v", err)
	}
	w23AssertNum(t, a, sid, 5, 6, 2, 1e-9)
	if _, err := a.SetCellInput(sid, 5, 7, "=SUM(A1.:.D6)"); err != nil {
		t.Fatalf("dot both sum: %v", err)
	}
	w23AssertNum(t, a, sid, 5, 7, 210, 1e-9)

	if _, err := a.SetCellInput(sid, 6, 5, "=ROWS(A1:.D6)"); err != nil {
		t.Fatalf("dot trailing rows: %v", err)
	}
	w23AssertNum(t, a, sid, 6, 5, 4, 1e-9)
	if _, err := a.SetCellInput(sid, 6, 6, "=COLUMNS(A1:.D6)"); err != nil {
		t.Fatalf("dot trailing cols: %v", err)
	}
	w23AssertNum(t, a, sid, 6, 6, 3, 1e-9)

	if _, err := a.SetCellInput(sid, 7, 5, "=ROWS(A1.:D6)"); err != nil {
		t.Fatalf("dot leading rows: %v", err)
	}
	w23AssertNum(t, a, sid, 7, 5, 5, 1e-9)
	if _, err := a.SetCellInput(sid, 7, 6, "=COLUMNS(A1.:D6)"); err != nil {
		t.Fatalf("dot leading cols: %v", err)
	}
	w23AssertNum(t, a, sid, 7, 6, 3, 1e-9)

	// Whole-column dot-ref trim: B:.B has B1 empty, B2:B4 = 10,30,50 -> 4 rows (B1:B4); B.:.B -> 3 rows (B2:B4).
	if _, err := a.SetCellInput(sid, 8, 5, "=ROWS(B:.B)"); err != nil {
		t.Fatalf("whole-col trailing: %v", err)
	}
	w23AssertNum(t, a, sid, 8, 5, 4, 1e-9)
	if _, err := a.SetCellInput(sid, 8, 6, "=ROWS(B.:.B)"); err != nil {
		t.Fatalf("whole-col both: %v", err)
	}
	w23AssertNum(t, a, sid, 8, 6, 3, 1e-9)
	if _, err := a.SetCellInput(sid, 8, 7, "=SUM(B.:.B)"); err != nil {
		t.Fatalf("whole-col sum: %v", err)
	}
	w23AssertNum(t, a, sid, 8, 7, 90, 1e-9)

	// Reactive DAG update on dot-ref trim range: adding B5=100 automatically updates ROWS(B.:.B) and SUM(B.:.B)!
	if _, err := a.SetCellInput(sid, 4, 1, "100"); err != nil {
		t.Fatalf("update B5: %v", err)
	}
	w23AssertNum(t, a, sid, 8, 6, 4, 1e-9)
	w23AssertNum(t, a, sid, 8, 7, 190, 1e-9)

	// All-empty range trims to 1x1 empty (SUM=0, COUNTA=0, ROWS=1).
	if _, err := a.SetCellInput(sid, 10, 5, "=SUM(K1:.K10)"); err != nil {
		t.Fatalf("all-empty SUM: %v", err)
	}
	w23AssertNum(t, a, sid, 10, 5, 0, 1e-9)
	if _, err := a.SetCellInput(sid, 10, 6, "=COUNTA(K1.:.K10)"); err != nil {
		t.Fatalf("all-empty COUNTA: %v", err)
	}
	w23AssertNum(t, a, sid, 10, 6, 0, 1e-9)
	if _, err := a.SetCellInput(sid, 10, 7, "=ROWS(TRIMRANGE(K1:M5))"); err != nil {
		t.Fatalf("all-empty ROWS: %v", err)
	}
	w23AssertNum(t, a, sid, 10, 7, 1, 1e-9)

	// Formula returning empty string "" is NOT trimmed (matches Excel 365).
	if _, err := a.SetCellInput(sid, 12, 0, `=""`); err != nil {
		t.Fatalf("empty string cell: %v", err)
	}
	if _, err := a.SetCellInput(sid, 12, 2, "42"); err != nil {
		t.Fatalf("value cell: %v", err)
	}
	if _, err := a.SetCellInput(sid, 13, 5, "=COLUMNS(TRIMRANGE(A13:D13))"); err != nil {
		t.Fatalf("empty string non-trim: %v", err)
	}
	w23AssertNum(t, a, sid, 13, 5, 3, 1e-9)

	// Invalid trim_rows parameter -> #VALUE!.
	if _, err := a.SetCellInput(sid, 14, 5, "=TRIMRANGE(A1:D6, 5)"); err != nil {
		t.Fatalf("invalid trim_rows: %v", err)
	}
	w23AssertErr(t, a, sid, 14, 5, value.ErrValue)
}

func TestWave2_3_GroupBy(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Table in A1:D7:
	// Region | Product | Sales | Active
	// East   | Alpha   | 100   | TRUE
	// West   | Alpha   | 200   | TRUE
	// East   | Beta    | 150   | TRUE
	// West   | Beta    | 50    | FALSE
	// East   | Alpha   | 50    | TRUE
	// North  | Alpha   | 300   | TRUE
	w23SetCells(t, a, sid, 0, 0, [][]string{
		{"Region", "Product", "Sales", "Active"},
		{"East", "Alpha", "100", "TRUE"},
		{"West", "Alpha", "200", "TRUE"},
		{"East", "Beta", "150", "TRUE"},
		{"West", "Beta", "50", "FALSE"},
		{"East", "Alpha", "50", "TRUE"},
		{"North", "Alpha", "300", "TRUE"},
	})

	// 1) Basic GROUPBY with field_headers=3 (show headers), default total_depth=1 (grand total bottom).
	// Expected rows at F1:G5:
	// Region | Sales
	// East   | 300
	// North  | 300
	// West   | 250
	// Total  | 850
	if _, err := a.SetCellInput(sid, 0, 5, "=GROUPBY(A1:A7, C1:C7, SUM, 3)"); err != nil {
		t.Fatalf("GROUPBY basic: %v", err)
	}
	w23AssertStr(t, a, sid, 0, 5, "Region")
	w23AssertStr(t, a, sid, 0, 6, "Sales")
	w23AssertStr(t, a, sid, 1, 5, "East")
	w23AssertNum(t, a, sid, 1, 6, 300, 1e-9)
	w23AssertStr(t, a, sid, 2, 5, "North")
	w23AssertNum(t, a, sid, 2, 6, 300, 1e-9)
	w23AssertStr(t, a, sid, 3, 5, "West")
	w23AssertNum(t, a, sid, 3, 6, 250, 1e-9)
	w23AssertStr(t, a, sid, 4, 5, "Total")
	w23AssertNum(t, a, sid, 4, 6, 850, 1e-9)

	// 2) Auto-detect headers (omitted field_headers -> skips header row, does not show) + sort descending by Sales (-2) + filter_array (D1:D7).
	// Active rows: East(100,150,50 -> 300), North(300), West(200). Total=800.
	// Sorted by -2 (Sales desc), ties broken by Region asc -> East(300), North(300), West(200), Total(800).
	if _, err := a.SetCellInput(sid, 0, 8, "=GROUPBY(A1:A7, C1:C7, SUM, , 1, -2, D1:D7)"); err != nil {
		t.Fatalf("GROUPBY auto+sort+filter: %v", err)
	}
	w23AssertStr(t, a, sid, 0, 8, "East")
	w23AssertNum(t, a, sid, 0, 9, 300, 1e-9)
	w23AssertStr(t, a, sid, 1, 8, "North")
	w23AssertNum(t, a, sid, 1, 9, 300, 1e-9)
	w23AssertStr(t, a, sid, 2, 8, "West")
	w23AssertNum(t, a, sid, 2, 9, 200, 1e-9)
	w23AssertStr(t, a, sid, 3, 8, "Total")
	w23AssertNum(t, a, sid, 3, 9, 800, 1e-9)

	// 3) Grand total at top (-1) + PERCENTOF (and Russian alias ДОЛЯ) + field_headers=2 (generated headers).
	if _, err := a.SetCellInput(sid, 6, 5, "=GROUPBY(A2:A7, C2:C7, ДОЛЯ, 2, -1)"); err != nil {
		t.Fatalf("GROUPBY PERCENTOF: %v", err)
	}
	w23AssertStr(t, a, sid, 6, 5, "Row Field 1")
	w23AssertStr(t, a, sid, 6, 6, "Value 1")
	w23AssertStr(t, a, sid, 7, 5, "Total")
	w23AssertNum(t, a, sid, 7, 6, 1.0, 1e-9)
	w23AssertStr(t, a, sid, 8, 5, "East")
	w23AssertNum(t, a, sid, 8, 6, 300.0/850.0, 1e-9)
	w23AssertStr(t, a, sid, 9, 5, "North")
	w23AssertNum(t, a, sid, 9, 6, 300.0/850.0, 1e-9)
	w23AssertStr(t, a, sid, 10, 5, "West")
	w23AssertNum(t, a, sid, 10, 6, 250.0/850.0, 1e-9)

	// 4) Multi-column row_fields (A1:B7) with subtotals (total_depth=2) and custom LAMBDA.
	// Groups:
	// East / Alpha: 150*2 = 300
	// East / Beta:  150*2 = 300
	// East subtotal: 300*2 = 600
	// North / Alpha: 300*2 = 600
	// North subtotal: 600
	// West / Alpha: 200*2 = 400
	// West / Beta:   50*2 = 100
	// West subtotal: 250*2 = 500
	// Total: 850*2 = 1700
	if _, err := a.SetCellInput(sid, 12, 0, "=GROUPBY(A1:B7, C1:C7, LAMBDA(x, SUM(x)*2), 1, 2)"); err != nil {
		t.Fatalf("GROUPBY subtotals+LAMBDA: %v", err)
	}
	w23AssertStr(t, a, sid, 12, 0, "East")
	w23AssertStr(t, a, sid, 12, 1, "Alpha")
	w23AssertNum(t, a, sid, 12, 2, 300, 1e-9)
	w23AssertStr(t, a, sid, 13, 0, "East")
	w23AssertStr(t, a, sid, 13, 1, "Beta")
	w23AssertNum(t, a, sid, 13, 2, 300, 1e-9)
	// East subtotal row
	w23AssertStr(t, a, sid, 14, 0, "East")
	w23AssertEmpty(t, a, sid, 14, 1)
	w23AssertNum(t, a, sid, 14, 2, 600, 1e-9)
	// Grand total row at bottom (row 12 + 8 = 20)
	w23AssertStr(t, a, sid, 20, 0, "Total")
	w23AssertEmpty(t, a, sid, 20, 1)
	w23AssertNum(t, a, sid, 20, 2, 1700, 1e-9)

	// 5) Text aggregation with ARRAYTOTEXT and CONCAT.
	if _, err := a.SetCellInput(sid, 12, 5, "=GROUPBY(A1:A7, B1:B7, ARRAYTOTEXT, 1, 0)"); err != nil {
		t.Fatalf("GROUPBY ARRAYTOTEXT: %v", err)
	}
	w23AssertStr(t, a, sid, 12, 5, "East")
	w23AssertStr(t, a, sid, 12, 6, "Alpha, Beta, Alpha")
	w23AssertStr(t, a, sid, 13, 5, "North")
	w23AssertStr(t, a, sid, 13, 6, "Alpha")

	// 6) Error cases: total_depth=2 with single row field -> #VALUE!; all rows filtered out -> #CALC!.
	if _, err := a.SetCellInput(sid, 16, 5, "=GROUPBY(A1:A7, C1:C7, SUM, 1, 2)"); err != nil {
		t.Fatalf("GROUPBY invalid subtotal: %v", err)
	}
	w23AssertErr(t, a, sid, 16, 5, value.ErrValue)

	if _, err := a.SetCellInput(sid, 17, 5, "=GROUPBY(A1:A7, C1:C7, SUM, 1, 0, , C1:C7>9999)"); err != nil {
		t.Fatalf("GROUPBY empty filter: %v", err)
	}
	w23AssertErr(t, a, sid, 17, 5, value.ErrCalc)
}

func TestWave2_3_PivotBy(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Table in A1:D7:
	// Region | Product | Sales | Active
	// East   | Alpha   | 100   | TRUE
	// West   | Alpha   | 200   | TRUE
	// East   | Beta    | 150   | TRUE
	// West   | Beta    | 50    | FALSE
	// East   | Alpha   | 50    | TRUE
	// North  | Alpha   | 300   | TRUE
	w23SetCells(t, a, sid, 0, 0, [][]string{
		{"Region", "Product", "Sales", "Active"},
		{"East", "Alpha", "100", "TRUE"},
		{"West", "Alpha", "200", "TRUE"},
		{"East", "Beta", "150", "TRUE"},
		{"West", "Beta", "50", "FALSE"},
		{"East", "Alpha", "50", "TRUE"},
		{"North", "Alpha", "300", "TRUE"},
	})

	// 1) Basic PIVOTBY with field_headers=1 (skip headers, don't show field names), SUM, row & col grand totals.
	// Layout at F1:I5:
	//        | Alpha | Beta | Total
	// East   | 150   | 150  | 300
	// North  | 300   | ""   | 300
	// West   | 200   | 50   | 250
	// Total  | 650   | 200  | 850
	if _, err := a.SetCellInput(sid, 0, 5, "=PIVOTBY(A1:A7, B1:B7, C1:C7, SUM, 1)"); err != nil {
		t.Fatalf("PIVOTBY basic: %v", err)
	}
	w23AssertEmpty(t, a, sid, 0, 5)
	w23AssertStr(t, a, sid, 0, 6, "Alpha")
	w23AssertStr(t, a, sid, 0, 7, "Beta")
	w23AssertStr(t, a, sid, 0, 8, "Total")

	w23AssertStr(t, a, sid, 1, 5, "East")
	w23AssertNum(t, a, sid, 1, 6, 150, 1e-9)
	w23AssertNum(t, a, sid, 1, 7, 150, 1e-9)
	w23AssertNum(t, a, sid, 1, 8, 300, 1e-9)

	w23AssertStr(t, a, sid, 2, 5, "North")
	w23AssertNum(t, a, sid, 2, 6, 300, 1e-9)
	w23AssertEmpty(t, a, sid, 2, 7) // sparse intersection is empty
	w23AssertNum(t, a, sid, 2, 8, 300, 1e-9)

	w23AssertStr(t, a, sid, 3, 5, "West")
	w23AssertNum(t, a, sid, 3, 6, 200, 1e-9)
	w23AssertNum(t, a, sid, 3, 7, 50, 1e-9)
	w23AssertNum(t, a, sid, 3, 8, 250, 1e-9)

	w23AssertStr(t, a, sid, 4, 5, "Total")
	w23AssertNum(t, a, sid, 4, 6, 650, 1e-9)
	w23AssertNum(t, a, sid, 4, 7, 200, 1e-9)
	w23AssertNum(t, a, sid, 4, 8, 850, 1e-9)

	// 2) PIVOTBY with field_headers=3 (show headers), AVERAGE (sparse North/Beta stays empty, no #DIV/0!),
	// row_sort_order=-2 (descending by row average: North 300, West 125, East 100), col_total_depth=0.
	if _, err := a.SetCellInput(sid, 6, 5, "=PIVOTBY(A1:A7, B1:B7, C1:C7, AVERAGE, 3, 0, -2, 0)"); err != nil {
		t.Fatalf("PIVOTBY headers+AVERAGE+sort: %v", err)
	}
	w23AssertStr(t, a, sid, 6, 5, "Product")
	w23AssertStr(t, a, sid, 6, 6, "Alpha")
	w23AssertStr(t, a, sid, 6, 7, "Beta")
	w23AssertStr(t, a, sid, 7, 5, "Region")
	w23AssertStr(t, a, sid, 7, 6, "Sales")
	w23AssertStr(t, a, sid, 7, 7, "Sales")
	// Row 8: North (avg 300)
	w23AssertStr(t, a, sid, 8, 5, "North")
	w23AssertNum(t, a, sid, 8, 6, 300, 1e-9)
	w23AssertEmpty(t, a, sid, 8, 7)
	// Row 9: West (avg (200+50)/2 = 125)
	w23AssertStr(t, a, sid, 9, 5, "West")
	w23AssertNum(t, a, sid, 9, 6, 200, 1e-9)
	w23AssertNum(t, a, sid, 9, 7, 50, 1e-9)
	// Row 10: East (avg (100+150+50)/3 = 100)
	w23AssertStr(t, a, sid, 10, 5, "East")
	w23AssertNum(t, a, sid, 10, 6, 75, 1e-9)
	w23AssertNum(t, a, sid, 10, 7, 150, 1e-9)

	// 3) PIVOTBY with PERCENTOF and relative_to=1 (Row Totals) + filter_array (D1:D7).
	// Filtered active rows: East(Alpha=150, Beta=150 -> 50%/50%), North(Alpha=300 -> 100%), West(Alpha=200 -> 100%).
	if _, err := a.SetCellInput(sid, 12, 5, "=PIVOTBY(A1:A7, B1:B7, C1:C7, PERCENTOF, 1, 1, , 1, , D1:D7, 1)"); err != nil {
		t.Fatalf("PIVOTBY PERCENTOF+filter: %v", err)
	}
	w23AssertStr(t, a, sid, 13, 5, "East")
	w23AssertNum(t, a, sid, 13, 6, 0.5, 1e-9)
	w23AssertNum(t, a, sid, 13, 7, 0.5, 1e-9)
	w23AssertNum(t, a, sid, 13, 8, 1.0, 1e-9)
	w23AssertStr(t, a, sid, 15, 5, "West")
	w23AssertNum(t, a, sid, 15, 6, 1.0, 1e-9)
	w23AssertEmpty(t, a, sid, 15, 7) // Beta row for West was filtered out
	w23AssertNum(t, a, sid, 15, 8, 1.0, 1e-9)

	// 4) PIVOTBY with relative_to=2 (Grand Total) and custom 2-arg LAMBDA.
	if _, err := a.SetCellInput(sid, 18, 5, "=PIVOTBY(A1:A7, B1:B7, C1:C7, LAMBDA(s, t, SUM(s)/SUM(t)), 1, 1, , 1, , , 2)"); err != nil {
		t.Fatalf("PIVOTBY LAMBDA relative_to=2: %v", err)
	}
	w23AssertNum(t, a, sid, 19, 6, 150.0/850.0, 1e-9) // East / Alpha
	w23AssertNum(t, a, sid, 22, 8, 1.0, 1e-9)         // Grand Total / Grand Total

	// 5) PIVOTBY with relative_to=0 (Column Totals) and col_sort_order=-2 (descending by col total: Alpha=650, Beta=200).
	if _, err := a.SetCellInput(sid, 24, 5, "=PIVOTBY(A1:A7, B1:B7, C1:C7, PERCENTOF, 1, 1, , 1, -2, , 0)"); err != nil {
		t.Fatalf("PIVOTBY relative_to=0 col_sort: %v", err)
	}
	w23AssertStr(t, a, sid, 24, 6, "Alpha")
	w23AssertStr(t, a, sid, 24, 7, "Beta")
	w23AssertNum(t, a, sid, 25, 6, 150.0/650.0, 1e-9) // East / Alpha relative to Alpha col total
	w23AssertNum(t, a, sid, 25, 7, 150.0/200.0, 1e-9) // East / Beta relative to Beta col total
	w23AssertNum(t, a, sid, 28, 6, 1.0, 1e-9)         // Total / Alpha

	// 6) PIVOTBY with omitted row_fields -> single summary row across col groups.
	if _, err := a.SetCellInput(sid, 30, 5, "=PIVOTBY(, B1:B7, C1:C7, SUM, 1)"); err != nil {
		t.Fatalf("PIVOTBY omitted row_fields: %v", err)
	}
	w23AssertStr(t, a, sid, 30, 5, "Alpha")
	w23AssertStr(t, a, sid, 30, 6, "Beta")
	w23AssertStr(t, a, sid, 30, 7, "Total")
	w23AssertNum(t, a, sid, 31, 5, 650, 1e-9)
	w23AssertNum(t, a, sid, 31, 6, 200, 1e-9)
	w23AssertNum(t, a, sid, 31, 7, 850, 1e-9)
}

func TestWave2_3_GroupByAdvancedModesAndWholeRowTrim(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	w23SetCells(t, a, sid, 0, 0, [][]string{
		{"Region", "Product", "Sales"},
		{"East", "Alpha", "100"},
		{"West", "Alpha", "200"},
		{"East", "Beta", "150"},
		{"West", "Beta", "50"},
		{"East", "Alpha", "50"},
		{"North", "Alpha", "300"},
	})

	// GROUPBY flat table sort (field_relationship=1) descending by Sales (-3), no totals.
	// Expected leaf rows: North/Alpha (300), West/Alpha (200), East/Alpha (150), East/Beta (150), West/Beta (50).
	if _, err := a.SetCellInput(sid, 0, 5, "=GROUPBY(A1:B7, C1:C7, SUM, 1, 0, -3, , 1)"); err != nil {
		t.Fatalf("GROUPBY flat sort: %v", err)
	}
	w23AssertStr(t, a, sid, 0, 5, "North")
	w23AssertNum(t, a, sid, 0, 7, 300, 1e-9)
	w23AssertStr(t, a, sid, 1, 5, "West")
	w23AssertNum(t, a, sid, 1, 7, 200, 1e-9)
	w23AssertStr(t, a, sid, 4, 5, "West")
	w23AssertStr(t, a, sid, 4, 6, "Beta")
	w23AssertNum(t, a, sid, 4, 7, 50, 1e-9)

	// GROUPBY total_depth=-2 (grand total & subtotals at top).
	if _, err := a.SetCellInput(sid, 8, 5, "=GROUPBY(A1:B7, C1:C7, SUM, 1, -2)"); err != nil {
		t.Fatalf("GROUPBY top subtotals: %v", err)
	}
	// Row 8: Total = 850; Row 9: East subtotal = 300; Row 10: East/Alpha = 150; Row 11: East/Beta = 150
	w23AssertStr(t, a, sid, 8, 5, "Total")
	w23AssertNum(t, a, sid, 8, 7, 850, 1e-9)
	w23AssertStr(t, a, sid, 9, 5, "East")
	w23AssertEmpty(t, a, sid, 9, 6)
	w23AssertNum(t, a, sid, 9, 7, 300, 1e-9)
	w23AssertStr(t, a, sid, 10, 5, "East")
	w23AssertStr(t, a, sid, 10, 6, "Alpha")
	w23AssertNum(t, a, sid, 10, 7, 150, 1e-9)

	// GROUPBY with COUNT, MEDIAN, PRODUCT, STDEV.S, CONCAT.
	if _, err := a.SetCellInput(sid, 0, 10, "=GROUPBY(A1:A7, C1:C7, COUNT, 1, 0)"); err != nil {
		t.Fatalf("GROUPBY COUNT: %v", err)
	}
	w23AssertNum(t, a, sid, 0, 11, 3, 1e-9) // East has 3 rows

	if _, err := a.SetCellInput(sid, 4, 10, "=GROUPBY(A1:A7, C1:C7, MEDIAN, 1, 0)"); err != nil {
		t.Fatalf("GROUPBY MEDIAN: %v", err)
	}
	w23AssertNum(t, a, sid, 4, 11, 100, 1e-9) // East: median(50,100,150) = 100

	if _, err := a.SetCellInput(sid, 8, 10, "=GROUPBY(A1:A7, C1:C7, PRODUCT, 1, 0)"); err != nil {
		t.Fatalf("GROUPBY PRODUCT: %v", err)
	}
	w23AssertNum(t, a, sid, 8, 11, 750000, 1e-9) // East: 100*150*50

	if _, err := a.SetCellInput(sid, 12, 10, "=GROUPBY(A1:A7, C1:C7, STDEV.S, 1, 0)"); err != nil {
		t.Fatalf("GROUPBY STDEV.S: %v", err)
	}
	w23AssertNum(t, a, sid, 12, 11, 50, 1e-9) // East: stdev.s(50,100,150) = 50

	if _, err := a.SetCellInput(sid, 16, 10, "=GROUPBY(A1:A7, B1:B7, CONCAT, 1, 0)"); err != nil {
		t.Fatalf("GROUPBY CONCAT: %v", err)
	}
	w23AssertStr(t, a, sid, 16, 11, "AlphaBetaAlpha")

	// Whole-row dot-ref trim range on a second sheet (rows 2..4 have data in cols C..D only).
	if _, err := a.AddSheet("TrimData"); err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	sid2 := a.GetWorkbookMeta().ActiveSheetID
	w23SetCells(t, a, sid2, 1, 2, [][]string{
		{"1", "2"},
		{"3", "4"},
	})
	if _, err := a.SetCellInput(sid, 20, 0, "=SUM(TrimData!1.:.5)"); err != nil {
		t.Fatalf("cross-sheet whole-row trim SUM: %v", err)
	}
	w23AssertNum(t, a, sid, 20, 0, 10, 1e-9)
	if _, err := a.SetCellInput(sid, 20, 1, "=ROWS(TrimData!1.:.5)"); err != nil {
		t.Fatalf("cross-sheet whole-row trim ROWS: %v", err)
	}
	w23AssertNum(t, a, sid, 20, 1, 2, 1e-9)
	if _, err := a.SetCellInput(sid, 20, 2, "=COLUMNS(TrimData!1.:.5)"); err != nil {
		t.Fatalf("cross-sheet whole-row trim COLS: %v", err)
	}
	w23AssertNum(t, a, sid, 20, 2, 2, 1e-9)
}
