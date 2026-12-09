package dag_test

import (
	"testing"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestSpillDownstreamPropagationAndAutoRecovery(t *testing.T) {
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

	// Bug 3 regression: A1 = SEQUENCE(3, 1, Z1), C1 = A3 * 10
	set(0, 25, "1") // Z1 = 1
	set(0, 0, "=SEQUENCE(3, 1, Z1)")
	set(0, 2, "=A3*10")

	if got := sh.ValueAt(coord.CellRef{Row: 2, Col: 0}); got != value.Number(3) {
		t.Fatalf("initial A3 = %v, want 3", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 2}); got != value.Number(30) {
		t.Fatalf("initial C1 = %v, want 30", got)
	}

	// Mutate Z1 -> 100: A3 must become 102 AND C1 must cascade to 1020!
	set(0, 25, "100")
	if got := sh.ValueAt(coord.CellRef{Row: 2, Col: 0}); got != value.Number(102) {
		t.Fatalf("after Z1=100: A3 = %v, want 102", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 2}); got != value.Number(1020) {
		t.Fatalf("after Z1=100: C1 = %v, want 1020 (downstream spill propagation)", got)
	}

	// Bug 4 regression: #SPILL! must auto-recover when obstructing cell is cleared.
	set(1, 5, "BLOCKER")             // F2 blocks spill
	set(0, 5, "=SEQUENCE(3, 1, 10)") // F1 -> #SPILL!
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 5}); got != value.Error(value.ErrSpill) {
		t.Fatalf("F1 while blocked = %v, want #SPILL!", got)
	}

	// Clear obstructing F2 -> F1 must automatically spill 10, 11, 12 without manual F9!
	set(1, 5, "")
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 5}); got != value.Number(10) {
		t.Fatalf("F1 after clearing blocker = %v, want 10", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 2, Col: 5}); got != value.Number(12) {
		t.Fatalf("F3 after clearing blocker = %v, want 12", got)
	}
}
