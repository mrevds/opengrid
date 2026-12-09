package analysis

import (
	"math"
	"testing"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestGoalSeekRemoveDuplicatesTextToColumnsAndDiff(t *testing.T) {
	wb := workbook.New()
	wb.Recalc = dag.NewEngine(nil)
	hist := command.NewHistory(100)
	sh := wb.ActiveSheet()

	// Goal Seek: A1 = price, B1 = qty (10), C1 = A1*B1 - 500 (profit). Target profit = 1000 -> price = 150!
	_, _ = hist.Execute(wb, &command.SetCellInputCommand{SheetID: sh.ID, Ref: coord.CellRef{Row: 0, Col: 0}, Raw: "80"})
	_, _ = hist.Execute(wb, &command.SetCellInputCommand{SheetID: sh.ID, Ref: coord.CellRef{Row: 0, Col: 1}, Raw: "10"})
	_, _ = hist.Execute(wb, &command.SetCellInputCommand{SheetID: sh.ID, Ref: coord.CellRef{Row: 0, Col: 2}, Raw: "=A1*B1-500"})

	res, err := GoalSeek(wb, hist, sh.ID, coord.CellRef{Row: 0, Col: 2}, coord.CellRef{Row: 0, Col: 0}, 1000)
	if err != nil || !res.Converged {
		t.Fatalf("GoalSeek failed: res=%+v err=%v", res, err)
	}
	if math.Abs(res.FoundValue-150) > 1e-4 {
		t.Errorf("GoalSeek FoundValue = %v, want 150", res.FoundValue)
	}

	// Undo GoalSeek restores 80!
	_, _ = hist.Undo(wb)
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 0}); got != value.Number(80) {
		t.Errorf("A1 after Undo GoalSeek = %+v, want 80", got)
	}

	// Remove Duplicates
	_, _ = hist.Execute(wb, &command.SetCellInputCommand{SheetID: sh.ID, Ref: coord.CellRef{Row: 2, Col: 0}, Raw: "City"})
	_, _ = hist.Execute(wb, &command.SetCellInputCommand{SheetID: sh.ID, Ref: coord.CellRef{Row: 3, Col: 0}, Raw: "Kazan"})
	_, _ = hist.Execute(wb, &command.SetCellInputCommand{SheetID: sh.ID, Ref: coord.CellRef{Row: 4, Col: 0}, Raw: "Moscow"})
	_, _ = hist.Execute(wb, &command.SetCellInputCommand{SheetID: sh.ID, Ref: coord.CellRef{Row: 5, Col: 0}, Raw: "Kazan"})
	removed, err := RemoveDuplicates(wb, hist, sh.ID, coord.RangeRef{
		Start: coord.CellRef{Row: 2, Col: 0}, End: coord.CellRef{Row: 5, Col: 0},
	}, nil, true)
	if err != nil || removed != 1 {
		t.Fatalf("RemoveDuplicates removed=%d err=%v, want 1", removed, err)
	}

	// Text to Columns
	_, _ = hist.Execute(wb, &command.SetCellInputCommand{SheetID: sh.ID, Ref: coord.CellRef{Row: 7, Col: 0}, Raw: "Ivan;Petrov;42"})
	cols, err := TextToColumns(wb, hist, sh.ID, coord.RangeRef{
		Start: coord.CellRef{Row: 7, Col: 0}, End: coord.CellRef{Row: 7, Col: 0},
	}, ";")
	if err != nil || cols != 3 {
		t.Fatalf("TextToColumns cols=%d err=%v, want 3", cols, err)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 7, Col: 2}); got != value.Number(42) {
		t.Errorf("C8 = %+v, want 42", got)
	}
}
