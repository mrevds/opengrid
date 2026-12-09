package dag

import (
	"fmt"
	"math"
	"testing"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func newTestSheetWithEngine() (*workbook.Workbook, *command.History, string) {
	wb := workbook.New()
	wb.Recalc = NewEngine(nil)
	hist := command.NewHistory(100)
	return wb, hist, wb.ActiveSheetID
}

func mustSet(t *testing.T, wb *workbook.Workbook, h *command.History, sid, a1, raw string) {
	t.Helper()
	ref, err := coord.ParseA1(a1)
	if err != nil {
		t.Fatalf("ParseA1(%q): %v", a1, err)
	}
	if _, err := h.Execute(wb, &command.SetCellInputCommand{SheetID: sid, Ref: ref, Raw: raw}); err != nil {
		t.Fatalf("SetCell(%s=%q): %v", a1, raw, err)
	}
}

func getVal(t *testing.T, wb *workbook.Workbook, sid, a1 string) value.Value {
	t.Helper()
	sh, err := wb.SheetByID(sid)
	if err != nil {
		t.Fatalf("SheetByID: %v", err)
	}
	ref, _ := coord.ParseA1(a1)
	return sh.ValueAt(ref)
}

func TestFormulaDAGPropagationAndUndo(t *testing.T) {
	wb, h, sid := newTestSheetWithEngine()

	mustSet(t, wb, h, sid, "A1", "10")
	mustSet(t, wb, h, sid, "A2", "20")
	mustSet(t, wb, h, sid, "A3", "30")
	mustSet(t, wb, h, sid, "B1", "=SUM(A1:A3)")
	mustSet(t, wb, h, sid, "C1", "=B1*2 + AVERAGE(A1:A3)")

	if got := getVal(t, wb, sid, "B1"); got != value.Number(60) {
		t.Fatalf("B1 = %+v, want 60", got)
	}
	if got := getVal(t, wb, sid, "C1"); got != value.Number(140) {
		t.Fatalf("C1 = %+v, want 140", got)
	}

	// Mutate A2 -> B1 and C1 must update automatically via range bucket + direct edge.
	mustSet(t, wb, h, sid, "A2", "50")
	if got := getVal(t, wb, sid, "B1"); got != value.Number(90) {
		t.Fatalf("B1 after update = %+v, want 90", got)
	}
	if got := getVal(t, wb, sid, "C1"); got != value.Number(210) {
		t.Fatalf("C1 after update = %+v, want 210", got)
	}

	// Undo A2 edit -> B1 and C1 revert automatically.
	_, _ = h.Undo(wb)
	if got := getVal(t, wb, sid, "C1"); got != value.Number(140) {
		t.Fatalf("C1 after undo = %+v, want 140", got)
	}
}

func TestCycleDetectionAndRecovery(t *testing.T) {
	wb, h, sid := newTestSheetWithEngine()

	mustSet(t, wb, h, sid, "A1", "=B1+1")
	mustSet(t, wb, h, sid, "B1", "=A1+1")

	if got := getVal(t, wb, sid, "A1"); got != value.Error(value.ErrCycle) {
		t.Errorf("A1 = %+v, want #CYCLE!", got)
	}
	if got := getVal(t, wb, sid, "B1"); got != value.Error(value.ErrCycle) {
		t.Errorf("B1 = %+v, want #CYCLE!", got)
	}

	// Break the cycle -> both cells recover immediately.
	mustSet(t, wb, h, sid, "B1", "10")
	if got := getVal(t, wb, sid, "A1"); got != value.Number(11) {
		t.Errorf("A1 after cycle broken = %+v, want 11", got)
	}
}

func TestExcelSemanticsLazyIfLookupAndCrossSheet(t *testing.T) {
	wb, h, sid1 := newTestSheetWithEngine()
	sh2, _ := wb.AddSheet("Rates")
	sid2 := sh2.ID

	// Lookup table on Rates sheet.
	mustSet(t, wb, h, sid2, "A1", "USD")
	mustSet(t, wb, h, sid2, "B1", "90")
	mustSet(t, wb, h, sid2, "A2", "EUR")
	mustSet(t, wb, h, sid2, "B2", "100")

	// Test Excel precedence (-2^2 = 4), lazy IF (no #DIV/0!), VLOOKUP, XLOOKUP, SUMIF, TEXTJOIN.
	mustSet(t, wb, h, sid1, "A1", "0")
	mustSet(t, wb, h, sid1, "A2", "=-2^2")
	mustSet(t, wb, h, sid1, "A3", "=IF(A1=0, 99, 10/A1)")
	mustSet(t, wb, h, sid1, "A4", `=VLOOKUP("EUR", Rates!A1:B2, 2, FALSE)`)
	mustSet(t, wb, h, sid1, "A5", `=XLOOKUP("USD", Rates!A1:A2, Rates!B1:B2, 0)`)
	mustSet(t, wb, h, sid1, "A6", `=SUMIF(Rates!B1:B2, ">95")`)
	mustSet(t, wb, h, sid1, "A7", `=IFERROR(1/0, "safe")`)
	mustSet(t, wb, h, sid1, "A8", `=TEXTJOIN("-", TRUE, "Open", "", "Grid")`)
	mustSet(t, wb, h, sid1, "A9", `=YEAR(DATE(2026, 12, 8))`)

	checks := []struct {
		cell string
		want value.Value
	}{
		{"A2", value.Number(4)},
		{"A3", value.Number(99)},
		{"A4", value.Number(100)},
		{"A5", value.Number(90)},
		{"A6", value.Number(100)},
		{"A7", value.String("safe")},
		{"A8", value.String("Open-Grid")},
		{"A9", value.Number(2026)},
	}
	for _, tc := range checks {
		got := getVal(t, wb, sid1, tc.cell)
		if got.Kind == value.KindNumber && tc.want.Kind == value.KindNumber {
			if math.Abs(got.Num-tc.want.Num) > 1e-9 {
				t.Errorf("%s = %v, want %v", tc.cell, got.Num, tc.want.Num)
			}
		} else if got != tc.want {
			t.Errorf("%s = %+v, want %+v", tc.cell, got, tc.want)
		}
	}
}

func BenchmarkDAGChain10k(b *testing.B) {
	wb := workbook.New()
	eng := NewEngine(nil)
	wb.Recalc = eng
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.Number(1))
	for r := int32(1); r < 10_000; r++ {
		rec := sh.Grid.GetRecord(coord.CellRef{Row: r, Col: 0})
		rec.FormulaID = sh.InternFormula(fmt.Sprintf("=A%d+1", r))
		sh.Grid.SetRecord(coord.CellRef{Row: r, Col: 0}, rec)
	}
	eng.RecalcAll(wb)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.Number(float64(i)))
		eng.OnCellChanged(wb, sh.ID, coord.CellRef{Row: 0, Col: 0})
	}
}
