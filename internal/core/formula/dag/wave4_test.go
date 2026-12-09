package dag_test

import (
	"math"
	"testing"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestStructuredTableReferencesAndRecalc(t *testing.T) {
	wb := workbook.New()
	eng := dag.NewEngine(nil)
	wb.Recalc = eng
	hist := command.NewHistory(100)
	sh := wb.ActiveSheet()

	// Create Sales table on A1:D4 (Row 0 = Headers, Rows 1-2 = Data, Row 3 = Totals).
	sh.Tables = append(sh.Tables, workbook.TableSpec{
		Name:           "Sales",
		Range:          coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 3, Col: 3}},
		HasHeaderRow:   true,
		HasTotalRow:    true,
		ShowRowStripes: true,
	})

	set := func(r, c int32, raw string) {
		t.Helper()
		if _, err := hist.Execute(wb, &command.SetCellInputCommand{
			SheetID: sh.ID,
			Ref:     coord.CellRef{Row: r, Col: c},
			Raw:     raw,
		}); err != nil {
			t.Fatalf("SetCellInput(%d,%d,%q): %v", r, c, raw, err)
		}
	}
	set(0, 0, "Item")
	set(0, 1, "Price")
	set(0, 2, "Qty")
	set(0, 3, "Amount")

	set(1, 0, "Laptop")
	set(1, 1, "1000")
	set(1, 2, "2")
	set(1, 3, "=Sales[@Price]*Sales[@Qty]")

	set(2, 0, "Mouse")
	set(2, 1, "50")
	set(2, 2, "4")
	set(2, 3, "=[@Price]*[@Qty]")

	set(3, 0, "Total")
	set(3, 3, "=SUM(Sales[Amount])")

	// External reference to Table Totals and Headers.
	set(5, 0, "=Sales[[#Totals],[Amount]]")
	set(5, 1, "=COUNTA(Sales[#Headers])")

	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 3}); got.Kind != value.KindNumber || got.Num != 2000 {
		t.Fatalf("D2 (Sales[@Price]*Sales[@Qty]) = %v, want 2000", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 2, Col: 3}); got.Kind != value.KindNumber || got.Num != 200 {
		t.Fatalf("D3 ([@Price]*[@Qty]) = %v, want 200", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 3, Col: 3}); got.Kind != value.KindNumber || got.Num != 2200 {
		t.Fatalf("D4 (SUM(Sales[Amount])) = %v, want 2200", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 5, Col: 0}); got.Kind != value.KindNumber || got.Num != 2200 {
		t.Fatalf("A6 (Sales[[#Totals],[Amount]]) = %v, want 2200", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 5, Col: 1}); got.Kind != value.KindNumber || got.Num != 4 {
		t.Fatalf("B6 (COUNTA(Sales[#Headers])) = %v, want 4", got)
	}

	// Reactive update: changing Price of Laptop from 1000 to 1500 must cascade D2 -> D4 -> A6.
	set(1, 1, "1500")
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 3}); got.Num != 3000 {
		t.Fatalf("D2 after update = %v, want 3000", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 3, Col: 3}); got.Num != 3200 {
		t.Fatalf("D4 after update = %v, want 3200", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 5, Col: 0}); got.Num != 3200 {
		t.Fatalf("A6 after update = %v, want 3200", got)
	}
}

func TestIterativeCalculationCircularModel(t *testing.T) {
	wb := workbook.New()
	eng := dag.NewEngine(nil)
	wb.Recalc = eng
	hist := command.NewHistory(100)
	sh := wb.ActiveSheet()

	set := func(r, c int32, raw string) {
		t.Helper()
		if _, err := hist.Execute(wb, &command.SetCellInputCommand{
			SheetID: sh.ID,
			Ref:     coord.CellRef{Row: r, Col: c},
			Raw:     raw,
		}); err != nil {
			t.Fatalf("SetCellInput(%d,%d,%q): %v", r, c, raw, err)
		}
	}

	// Financial circular model:
	// A1 = 1000 (Base)
	// A2 = 0.1 * A3 (Bonus/Interest = 10% of Total)
	// A3 = A1 + A2 (Total = Base + Bonus) -> converges to 1000 / 0.9 = 1111.111111...
	set(0, 0, "1000")
	set(1, 0, "=0.1*A3")
	set(2, 0, "=A1+A2")

	// Default mode: circular reference must yield #CYCLE!
	if got := sh.ValueAt(coord.CellRef{Row: 2, Col: 0}); got.Kind != value.KindError || got.Err != value.ErrCycle {
		t.Fatalf("without iterative mode: A3 = %v, want #CYCLE!", got)
	}

	// Enable iterative calculation and recalculate.
	eng.Iterative = true
	eng.MaxIter = 100
	eng.MaxChange = 1e-6
	eng.RecalcAll(wb)

	gotTotal := sh.ValueAt(coord.CellRef{Row: 2, Col: 0})
	wantTotal := 1000.0 / 0.9
	if gotTotal.Kind != value.KindNumber || math.Abs(gotTotal.Num-wantTotal) > 1e-4 {
		t.Fatalf("with iterative mode: A3 = %v, want ~%.6f", gotTotal, wantTotal)
	}
	gotBonus := sh.ValueAt(coord.CellRef{Row: 1, Col: 0})
	if gotBonus.Kind != value.KindNumber || math.Abs(gotBonus.Num-wantTotal*0.1) > 1e-4 {
		t.Fatalf("with iterative mode: A2 = %v, want ~%.6f", gotBonus, wantTotal*0.1)
	}
}
