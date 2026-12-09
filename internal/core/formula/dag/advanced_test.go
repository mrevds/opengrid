package dag

import (
	"math"
	"testing"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func TestStructuralFormulaRewritingAndUndo(t *testing.T) {
	wb, h, sid := newTestSheetWithEngine()

	mustSet(t, wb, h, sid, "A1", "10")
	mustSet(t, wb, h, sid, "A2", "20")
	mustSet(t, wb, h, sid, "B1", "=A1+A2")

	// Insert 1 row at row 0 (above A1): A1->A2, A2->A3, B1->B2 and formula becomes =A2+A3!
	_, err := h.Execute(wb, &command.InsertRowsCommand{SheetID: sid, AtRow: 0, Count: 1})
	if err != nil {
		t.Fatalf("InsertRowsCommand: %v", err)
	}
	sh := wb.ActiveSheet()
	if got := sh.RawInputAt(coord.CellRef{Row: 1, Col: 1}); got != "=A2+A3" {
		t.Fatalf("B2 formula after row insert = %q, want =A2+A3", got)
	}
	if got := getVal(t, wb, sid, "B2"); got != value.Number(30) {
		t.Fatalf("B2 value = %+v, want 30", got)
	}

	// Delete row 1 (which holds A2=10): B1 formula referencing deleted row must become #REF!
	_, err = h.Execute(wb, &command.DeleteRowsCommand{SheetID: sid, AtRow: 1, Count: 1})
	if err != nil {
		t.Fatalf("DeleteRowsCommand: %v", err)
	}
	// Undo DeleteRows -> recovers =A2+A3 and value 30!
	_, _ = h.Undo(wb)
	if got := getVal(t, wb, sid, "B2"); got != value.Number(30) {
		t.Fatalf("B2 after undo delete = %+v, want 30", got)
	}

	// Undo InsertRows -> back to =A1+A2 at B1!
	_, _ = h.Undo(wb)
	if got := sh.RawInputAt(coord.CellRef{Row: 0, Col: 1}); got != "=A1+A2" {
		t.Fatalf("B1 after undo insert = %q, want =A1+A2", got)
	}
}

func TestDynamicArraysSpillAndSpillRefOperator(t *testing.T) {
	wb, h, sid := newTestSheetWithEngine()

	mustSet(t, wb, h, sid, "A1", "East")
	mustSet(t, wb, h, sid, "B1", "100")
	mustSet(t, wb, h, sid, "A2", "West")
	mustSet(t, wb, h, sid, "B2", "250")
	mustSet(t, wb, h, sid, "A3", "East")
	mustSet(t, wb, h, sid, "B3", "300")

	// SEQUENCE(3, 1, 10, 5) spills 10, 15, 20 into D1:D3; E1 = SUM(D1#) = 45!
	mustSet(t, wb, h, sid, "D1", "=SEQUENCE(3, 1, 10, 5)")
	mustSet(t, wb, h, sid, "E1", "=SUM(D1#)")

	if got := getVal(t, wb, sid, "D1"); got != value.Number(10) {
		t.Fatalf("D1 = %+v, want 10", got)
	}
	if got := getVal(t, wb, sid, "D3"); got != value.Number(20) {
		t.Fatalf("D3 = %+v, want 20", got)
	}
	if got := getVal(t, wb, sid, "E1"); got != value.Number(45) {
		t.Fatalf("E1 = SUM(D1#) = %+v, want 45", got)
	}

	// FILTER with array broadcast comparison B1:B3>150 -> West(250), East(300) into F1:G2!
	mustSet(t, wb, h, sid, "F1", "=FILTER(A1:B3, B1:B3>150)")
	if got := getVal(t, wb, sid, "F1"); got != value.String("West") {
		t.Fatalf("F1 = %+v, want West", got)
	}
	if got := getVal(t, wb, sid, "G2"); got != value.Number(300) {
		t.Fatalf("G2 = %+v, want 300", got)
	}

	// Block spill target H2, then put SEQUENCE in H1 -> must return #SPILL!
	mustSet(t, wb, h, sid, "H2", "blocker")
	mustSet(t, wb, h, sid, "H1", "=SEQUENCE(3)")
	if got := getVal(t, wb, sid, "H1"); got != value.Error(value.ErrSpill) {
		t.Fatalf("H1 = %+v, want #SPILL!", got)
	}
}

func TestNamedRangesLetAndAdvancedFunctions(t *testing.T) {
	wb, h, sid := newTestSheetWithEngine()
	_ = wb.DefineName("TaxRate", "0.2")

	mustSet(t, wb, h, sid, "A1", "East")
	mustSet(t, wb, h, sid, "B1", "100")
	mustSet(t, wb, h, sid, "A2", "West")
	mustSet(t, wb, h, sid, "B2", "200")
	mustSet(t, wb, h, sid, "A3", "East")
	mustSet(t, wb, h, sid, "B3", "300")

	mustSet(t, wb, h, sid, "C1", "=LET(base, SUMIFS(B1:B3, A1:A3, \"East\"), base * (1 + TaxRate))")
	mustSet(t, wb, h, sid, "C2", "=ROUND(PMT(0.05/12, 12, 12000), 2)")
	mustSet(t, wb, h, sid, "C3", "=DATEDIF(DATE(2020,1,1), DATE(2026,1,1), \"Y\")")
	mustSet(t, wb, h, sid, "C4", "=OFFSET(A1, 1, 1)")
	mustSet(t, wb, h, sid, "C5", `=INDIRECT("B3")`)

	if got := getVal(t, wb, sid, "C1"); math.Abs(got.Num-480) > 1e-6 {
		t.Errorf("LET+SUMIFS+NamedRange C1 = %+v, want 480", got)
	}
	if got := getVal(t, wb, sid, "C2"); math.Abs(got.Num-(-1027.29)) > 0.01 {
		t.Errorf("PMT C2 = %+v, want -1027.29", got)
	}
	if got := getVal(t, wb, sid, "C3"); got != value.Number(6) {
		t.Errorf("DATEDIF C3 = %+v, want 6", got)
	}
	if got := getVal(t, wb, sid, "C4"); got != value.Number(200) {
		t.Errorf("OFFSET C4 = %+v, want 200", got)
	}
	if got := getVal(t, wb, sid, "C5"); got != value.Number(300) {
		t.Errorf("INDIRECT C5 = %+v, want 300", got)
	}
}
