package app

import (
	"testing"

	"opengrid/internal/core/coord"
)

// Expected values are computed by hand from the formulas in each test.

func TestWave4_DataTableOneVariableColumn(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	sh, _ := a.wb.SheetByID(sid)
	at := func(a1 string) string {
		ref, _ := coord.ParseA1(a1)
		return sh.ValueAt(ref).DisplayString()
	}
	_, _ = a.SetCellInput(sid, 0, 0, "7")        // A1 input
	_, _ = a.SetCellInput(sid, 0, 1, "100")      // B1 second parameter
	_, _ = a.SetCellInput(sid, 3, 1, "=A1*A1+1") // B4 formula 1
	_, _ = a.SetCellInput(sid, 3, 2, "=A1*B1")   // C4 formula 2
	_, _ = a.SetCellInput(sid, 4, 0, "1")        // A5..A7 substituted values
	_, _ = a.SetCellInput(sid, 5, 0, "2")
	_, _ = a.SetCellInput(sid, 6, 0, "3")

	// Table A4:C7, column input A1.
	if _, err := a.CreateDataTable(sid, 3, 0, 6, 2, "", "A1"); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"B5": "2", "B6": "5", "B7": "10", "C5": "100", "C6": "200", "C7": "300", "A1": "7", "B4": "50"}
	for cell, w := range want {
		if got := at(cell); got != w {
			t.Errorf("%s = %q, want %q", cell, got, w)
		}
	}

	// Live: changing another precedent updates the results.
	_, _ = a.SetCellInput(sid, 0, 1, "10")
	if at("C7") != "30" {
		t.Fatalf("after B1=10: C7 = %q, want 30", at("C7"))
	}
	// Changing a substituted value updates its row.
	_, _ = a.SetCellInput(sid, 6, 0, "4")
	if at("B7") != "17" {
		t.Fatalf("after A7=4: B7 = %q, want 17", at("B7"))
	}

	// A single result cell cannot be edited.
	if _, err := a.SetCellInput(sid, 4, 1, "0"); err == nil {
		t.Fatal("expected error when editing part of a data table")
	}
	if _, err := a.ClearRange(sid, 4, 1, 5, 1, false); err == nil {
		t.Fatal("expected error when clearing part of a data table")
	}

	// Undo the edits and the creation: results disappear.
	for i := 0; i < 3; i++ {
		if _, err := a.Undo(); err != nil {
			t.Fatal(err)
		}
	}
	if len(sh.DataTables) != 0 || at("B5") != "" {
		t.Fatalf("undo: tables=%d B5=%q", len(sh.DataTables), at("B5"))
	}
	if _, err := a.Redo(); err != nil {
		t.Fatal(err)
	}
	if len(sh.DataTables) != 1 || at("B6") != "5" {
		t.Fatalf("redo: tables=%d B6=%q", len(sh.DataTables), at("B6"))
	}

	// Clearing all results deletes the table.
	if _, err := a.ClearRange(sid, 4, 1, 6, 2, false); err != nil {
		t.Fatal(err)
	}
	if len(sh.DataTables) != 0 || at("B5") != "" {
		t.Fatalf("clear: tables=%d B5=%q", len(sh.DataTables), at("B5"))
	}
}

func TestWave4_DataTableTwoVariablesAndRowInput(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	sh, _ := a.wb.SheetByID(sid)
	at := func(a1 string) string {
		ref, _ := coord.ParseA1(a1)
		return sh.ValueAt(ref).DisplayString()
	}
	_, _ = a.SetCellInput(sid, 0, 0, "1") // A1 rate-like input
	_, _ = a.SetCellInput(sid, 0, 1, "1") // B1 second input
	// Two-variable table D1:F3: corner D1 = A1*10+B1, row values E1:F1 -> A1, column values D2:D3 -> B1.
	_, _ = a.SetCellInput(sid, 0, 3, "=A1*10+B1")
	_, _ = a.SetCellInput(sid, 0, 4, "2")
	_, _ = a.SetCellInput(sid, 0, 5, "3")
	_, _ = a.SetCellInput(sid, 1, 3, "5")
	_, _ = a.SetCellInput(sid, 2, 3, "6")
	if _, err := a.CreateDataTable(sid, 0, 3, 2, 5, "A1", "B1"); err != nil {
		t.Fatal(err)
	}
	for cell, w := range map[string]string{"E2": "25", "F2": "35", "E3": "26", "F3": "36", "D1": "11"} {
		if got := at(cell); got != w {
			t.Errorf("%s = %q, want %q", cell, got, w)
		}
	}

	// One-variable row table A6:C7: values in B6:C6 -> A1, formula in A7 = A1+B1.
	_, _ = a.SetCellInput(sid, 6, 0, "=A1+B1")
	_, _ = a.SetCellInput(sid, 5, 1, "40")
	_, _ = a.SetCellInput(sid, 5, 2, "50")
	if _, err := a.CreateDataTable(sid, 5, 0, 6, 2, "A1", ""); err != nil {
		t.Fatal(err)
	}
	if at("B7") != "41" || at("C7") != "51" {
		t.Fatalf("row table: B7=%q C7=%q", at("B7"), at("C7"))
	}

	// Inserting a row above moves the table and its input references.
	if _, err := a.InsertRows(sid, 0, 1); err != nil {
		t.Fatal(err)
	}
	if got := sh.DataTables[0].RowInput; got == nil || *got != (coord.CellRef{Row: 1, Col: 0}) {
		t.Fatalf("row input after insert: %v", got)
	}
	_, _ = a.SetCellInput(sid, 2, 3, "7") // D3 (was D2): column value 7 -> E3 = 2*10+7
	if at("E3") != "27" {
		t.Fatalf("after insert + edit: E3 = %q, want 27", at("E3"))
	}

	if _, err := a.CreateDataTable(sid, 10, 0, 12, 2, "", ""); err == nil {
		t.Fatal("expected error without input cells")
	}
	if _, err := a.CreateDataTable(sid, 10, 0, 12, 2, "B12", ""); err == nil {
		t.Fatal("expected error for input inside the table")
	}
}
