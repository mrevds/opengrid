package command

import (
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestHistoryUndoRedoAndDirtyState(t *testing.T) {
	wb := workbook.New()
	hist := NewHistory(50)
	sheetID := wb.ActiveSheetID
	a1 := coord.CellRef{Row: 0, Col: 0}

	if hist.Dirty() {
		t.Fatal("fresh workbook should not be dirty")
	}

	_, err := hist.Execute(wb, &SetCellInputCommand{SheetID: sheetID, Ref: a1, Raw: "123"})
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if !hist.Dirty() {
		t.Fatal("workbook should be dirty after edit")
	}
	if got := wb.ActiveSheet().ValueAt(a1); got != value.Number(123) {
		t.Fatalf("A1 = %+v, want 123", got)
	}

	// Undo returns to clean state!
	if _, err := hist.Undo(wb); err != nil {
		t.Fatalf("Undo error: %v", err)
	}
	if hist.Dirty() {
		t.Fatal("workbook should be clean again after undoing back to saved point")
	}
	if !wb.ActiveSheet().ValueAt(a1).IsEmpty() {
		t.Fatal("A1 should be empty after Undo")
	}

	// Redo restores 123.
	if _, err := hist.Redo(wb); err != nil {
		t.Fatalf("Redo error: %v", err)
	}
	if got := wb.ActiveSheet().ValueAt(a1); got != value.Number(123) {
		t.Fatalf("A1 after Redo = %+v, want 123", got)
	}
}

func TestStyleAndDeleteRowUndoInvariant(t *testing.T) {
	wb := workbook.New()
	hist := NewHistory(50)
	sid := wb.ActiveSheetID

	// Populate A1 and A2, bold A2, then delete row 2 and undo.
	_, _ = hist.Execute(wb, &SetCellInputCommand{SheetID: sid, Ref: coord.CellRef{Row: 0, Col: 0}, Raw: "Header"})
	_, _ = hist.Execute(wb, &SetCellInputCommand{SheetID: sid, Ref: coord.CellRef{Row: 1, Col: 0}, Raw: "99%"})
	_, _ = hist.Execute(wb, &PatchRangeStyleCommand{
		SheetID: sid,
		Range:   coord.RangeRef{Start: coord.CellRef{Row: 1, Col: 0}, End: coord.CellRef{Row: 1, Col: 0}},
		Patch: func(s style.Style) style.Style {
			s.Font.Bold = true
			return s
		},
	})

	recBefore := wb.ActiveSheet().Grid.GetRecord(coord.CellRef{Row: 1, Col: 0})
	if st := wb.Styles.Get(recBefore.StyleID); !st.Font.Bold || st.NumFmt != "0%" {
		t.Fatalf("unexpected style before delete: %+v", st)
	}

	_, err := hist.Execute(wb, &DeleteRowsCommand{SheetID: sid, AtRow: 1, Count: 1})
	if err != nil {
		t.Fatalf("DeleteRows error: %v", err)
	}
	if !wb.ActiveSheet().ValueAt(coord.CellRef{Row: 1, Col: 0}).IsEmpty() {
		t.Fatal("row 2 should be empty after delete")
	}

	_, err = hist.Undo(wb)
	if err != nil {
		t.Fatalf("Undo DeleteRows error: %v", err)
	}
	recAfter := wb.ActiveSheet().Grid.GetRecord(coord.CellRef{Row: 1, Col: 0})
	if recAfter != recBefore {
		t.Fatalf("record mismatch after Undo: got %+v, want %+v", recAfter, recBefore)
	}
}

func TestAddDeleteRenameSheetUndo(t *testing.T) {
	wb := workbook.New()
	hist := NewHistory(50)

	_, err := hist.Execute(wb, &AddSheetCommand{Name: "Sales"})
	if err != nil {
		t.Fatalf("AddSheetCommand error: %v", err)
	}
	if len(wb.Sheets) != 2 || wb.ActiveSheet().Name != "Sales" {
		t.Fatalf("unexpected sheets after add: len=%d active=%s", len(wb.Sheets), wb.ActiveSheet().Name)
	}

	salesID := wb.ActiveSheetID
	_, err = hist.Execute(wb, &RenameSheetCommand{SheetID: salesID, NewName: "Q4 Sales"})
	if err != nil {
		t.Fatalf("RenameSheetCommand error: %v", err)
	}
	if wb.ActiveSheet().Name != "Q4 Sales" {
		t.Fatalf("rename failed: %s", wb.ActiveSheet().Name)
	}

	_, _ = hist.Undo(wb)
	if wb.ActiveSheet().Name != "Sales" {
		t.Fatalf("undo rename failed: %s", wb.ActiveSheet().Name)
	}
	_, _ = hist.Undo(wb)
	if len(wb.Sheets) != 1 || wb.ActiveSheet().Name != "Sheet1" {
		t.Fatalf("undo add sheet failed: len=%d active=%s", len(wb.Sheets), wb.ActiveSheet().Name)
	}
}
