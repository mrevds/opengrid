package app

import (
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
)

// Expected values are computed by hand: profit C1 = A1 * B1 - 100.
func TestWave4_ScenarioManager(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	sh, _ := a.wb.SheetByID(sid)
	at := func(a1 string) string {
		ref, _ := coord.ParseA1(a1)
		return sh.ValueAt(ref).DisplayString()
	}
	_, _ = a.SetCellInput(sid, 0, 0, "10")         // A1 price
	_, _ = a.SetCellInput(sid, 0, 1, "20")         // B1 volume
	_, _ = a.SetCellInput(sid, 0, 2, "=A1*B1-100") // C1 profit

	cells, err := a.ResolveScenarioCells(sid, "A1:B1")
	if err != nil || len(cells) != 2 || cells[0].Value != "10" || cells[1].Ref != "B1" {
		t.Fatalf("resolve: %+v %v", cells, err)
	}
	if _, err := a.SaveScenario(sid, "", dto.ScenarioInput{Name: "Base", ChangingCells: "A1:B1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveScenario(sid, "", dto.ScenarioInput{Name: "Growth", ChangingCells: "A1;B1", Values: []string{"12", "30"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveScenario(sid, "", dto.ScenarioInput{Name: "growth", ChangingCells: "A1"}); err == nil {
		t.Fatal("expected duplicate name error")
	}
	if _, err := a.SaveScenario(sid, "", dto.ScenarioInput{Name: "X", ChangingCells: "A1:B1", Values: []string{"1"}}); err == nil {
		t.Fatal("expected value count error")
	}

	// Show: values go into the cells, profit recalculates; one undo step restores them.
	if _, err := a.ShowScenario(sid, "Growth"); err != nil {
		t.Fatal(err)
	}
	if at("A1") != "12" || at("B1") != "30" || at("C1") != "260" {
		t.Fatalf("show: A1=%s B1=%s C1=%s", at("A1"), at("B1"), at("C1"))
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if at("A1") != "10" || at("C1") != "100" {
		t.Fatalf("undo show: A1=%s C1=%s", at("A1"), at("C1"))
	}

	// Edit and delete are undoable.
	if _, err := a.SaveScenario(sid, "Growth", dto.ScenarioInput{Name: "Growth+", ChangingCells: "A1:B1", Values: []string{"15", "30"}}); err != nil {
		t.Fatal(err)
	}
	list, _ := a.ListScenarios(sid)
	if len(list) != 2 || list[1].Name != "Growth+" || list[1].Cells[0].Value != "15" {
		t.Fatalf("after edit: %+v", list)
	}
	if _, err := a.DeleteScenario(sid, "Base"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if list, _ = a.ListScenarios(sid); len(list) != 2 {
		t.Fatalf("undo delete: %+v", list)
	}

	// Summary on a new sheet; the source sheet is left untouched.
	resp, err := a.ScenarioSummary(sid, "C1")
	if err != nil {
		t.Fatal(err)
	}
	rep, _ := a.wb.SheetByID(resp.Meta.ActiveSheetID)
	if rep.ID == sid {
		t.Fatal("summary must be on a new sheet")
	}
	cell := func(r, c int32) string { return rep.ValueAt(coord.CellRef{Row: r, Col: c}).DisplayString() }
	// Layout: row 1 headers, rows 3-4 changing cells, row 5 "Result Cells:", row 6 C1.
	if cell(1, 3) != "Base" || cell(1, 4) != "Growth+" || cell(3, 1) != "$A$1" || cell(3, 4) != "15" {
		t.Fatalf("summary header/changing: %q %q %q %q", cell(1, 3), cell(1, 4), cell(3, 1), cell(3, 4))
	}
	if cell(6, 1) != "$C$1" || cell(6, 2) != "100" || cell(6, 3) != "100" || cell(6, 4) != "350" {
		t.Fatalf("summary results: %q %q %q %q", cell(6, 1), cell(6, 2), cell(6, 3), cell(6, 4))
	}
	if at("A1") != "10" || at("C1") != "100" {
		t.Fatalf("summary changed the source: A1=%s C1=%s", at("A1"), at("C1"))
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if len(a.wb.Sheets) != 1 {
		t.Fatalf("undo summary: %d sheets", len(a.wb.Sheets))
	}

	// Inserting a row above moves the changing cells.
	if _, err := a.InsertRows(sid, 0, 1); err != nil {
		t.Fatal(err)
	}
	if list, _ = a.ListScenarios(sid); list[0].Cells[0].Ref != "A2" {
		t.Fatalf("after insert: %+v", list[0].Cells)
	}
}
