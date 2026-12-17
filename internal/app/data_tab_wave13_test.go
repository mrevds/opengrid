package app

import (
	"math"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func TestDataTabWave13_AdvFilterComputedCriteria(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	data := [][]string{
		{"Product", "Amount"},
		{"Alpha", "100"},
		{"Apple", "300"},
		{"Beta", "200"},
		{"Apricot", "400"},
	}
	for r, row := range data {
		for c, v := range row {
			if _, err := a.SetCellInput(sid, int32(r), int32(c), v); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Criteria range D1:D2 with blank header D1 and computed formula in D2.
	if _, err := a.SetCellInput(sid, 1, 3, "=B2>AVERAGE($B$2:$B$5)"); err != nil {
		t.Fatal(err)
	}

	resp, err := a.AdvancedFilter(sid, dto.AdvancedFilterRequest{
		ListRange:     "A1:B5",
		CriteriaRange: "D1:D2",
	})
	if err != nil {
		t.Fatalf("AdvancedFilter computed in-place: %v", err)
	}
	if resp.Matched != 2 {
		t.Fatalf("Matched = %d, want 2", resp.Matched)
	}
	sh, _ := a.wb.SheetByID(sid)
	if sh.RowMeta[2].FilterHidden || sh.RowMeta[4].FilterHidden {
		t.Fatal("rows 3 and 5 (300, 400) should be visible")
	}
	if !sh.RowMeta[1].FilterHidden || !sh.RowMeta[3].FilterHidden {
		t.Fatal("rows 2 and 4 (100, 200) should be hidden")
	}

	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	for r := int32(1); r <= 4; r++ {
		if sh.RowMeta[r].FilterHidden {
			t.Fatalf("row %d should be visible after Undo", r)
		}
	}

	// CopyTo with non-matching criteria header "AboveAvg" and a second criteria sheet.
	if _, err := a.AddSheet("Criteria"); err != nil {
		t.Fatal(err)
	}
	var critID string
	for _, s := range a.GetWorkbookMeta().Sheets {
		if s.Name == "Criteria" {
			critID = s.ID
		}
	}
	if _, err := a.SetCellInput(critID, 0, 0, "AboveAvg"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(critID, 1, 0, "=B2>AVERAGE($B$2:$B$5)"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SwitchSheet(sid); err != nil {
		t.Fatal(err)
	}
	resp, err = a.AdvancedFilter(sid, dto.AdvancedFilterRequest{
		ListRange:     "A1:B5",
		CriteriaRange: "Criteria!A1:A2",
		CopyTo:        "F1",
	})
	if err != nil {
		t.Fatalf("AdvancedFilter computed CopyTo: %v", err)
	}
	if resp.Matched != 2 {
		t.Fatalf("CopyTo Matched = %d, want 2", resp.Matched)
	}
	at := func(r, c int32) string { return sh.ValueAt(coord.CellRef{Row: r, Col: c}).DisplayString() }
	if at(0, 5) != "Product" || at(1, 5) != "Apple" || at(2, 5) != "Apricot" {
		t.Fatalf("unexpected CopyTo output: %q %q %q", at(0, 5), at(1, 5), at(2, 5))
	}
}

func TestDataTabWave13_ConsolidateLinksOutline(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	main := a.GetWorkbookMeta().ActiveSheetID
	if _, err := a.AddSheet("North"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AddSheet("South"); err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, s := range a.GetWorkbookMeta().Sheets {
		ids[s.Name] = s.ID
	}
	fill := func(sid string, rows [][]string) {
		for r, row := range rows {
			for c, v := range row {
				if v != "" {
					if _, err := a.SetCellInput(sid, int32(r), int32(c), v); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	fill(ids["North"], [][]string{{"", "Jan", "Feb"}, {"Alpha", "10", "20"}, {"Beta", "5", ""}})
	fill(ids["South"], [][]string{{"", "Feb", "Mar"}, {"Beta", "7", "1"}, {"Gamma", "3", ""}})

	if _, err := a.Consolidate(main, dto.ConsolidateRequest{
		Sources: []string{"North!A1:C3", "South!A1:C3"},
		Dest:    "A1",
		Func:    "SUM",
		TopRow:  true,
		LeftCol: true,
		Links:   true,
	}); err != nil {
		t.Fatalf("Consolidate with links: %v", err)
	}

	sh, _ := a.wb.SheetByID(main)
	at := func(r, c int32) string { return sh.ValueAt(coord.CellRef{Row: r, Col: c}).DisplayString() }
	raw := func(r, c int32) string { return sh.RawInputAt(coord.CellRef{Row: r, Col: c}) }

	// Row 0: headers (B1="Jan", C1="Feb", D1="Mar")
	// Alpha: detail row 1 (North), summary row 2
	// Beta: detail rows 3 (North), 4 (South), summary row 5
	// Gamma: detail row 6 (South), summary row 7
	if raw(1, 1) != "=North!$B$2" || raw(2, 1) != "=SUM(B2:B2)" {
		t.Fatalf("Alpha formulas: detail=%q summary=%q", raw(1, 1), raw(2, 1))
	}
	if at(2, 0) != "Alpha" || at(2, 1) != "10" || at(2, 2) != "20" {
		t.Fatalf("Alpha summary row: %q %q %q", at(2, 0), at(2, 1), at(2, 2))
	}
	if raw(3, 1) != "=North!$B$3" || raw(4, 2) != "=South!$B$2" || raw(5, 2) != "=SUM(C4:C5)" {
		t.Fatalf("Beta formulas: d1=%q d2=%q summary=%q", raw(3, 1), raw(4, 2), raw(5, 2))
	}
	if at(5, 0) != "Beta" || at(5, 1) != "5" || at(5, 2) != "7" || at(5, 3) != "1" {
		t.Fatalf("Beta summary row: %q %q %q %q", at(5, 0), at(5, 1), at(5, 2), at(5, 3))
	}
	if len(sh.RowGroups) != 3 {
		t.Fatalf("RowGroups len = %d, want 3 (%+v)", len(sh.RowGroups), sh.RowGroups)
	}
	if sh.RowGroups[0].Start != 1 || sh.RowGroups[0].End != 1 ||
		sh.RowGroups[1].Start != 3 || sh.RowGroups[1].End != 4 ||
		sh.RowGroups[2].Start != 6 || sh.RowGroups[2].End != 6 {
		t.Fatalf("unexpected RowGroups: %+v", sh.RowGroups)
	}

	// Collapsing Beta group hides detail rows 3..4, keeping summary row 5 visible.
	if _, err := a.ToggleRowGroup(main, sh.RowGroups[1].ID); err != nil {
		t.Fatal(err)
	}
	if !sh.RowMeta[3].Hidden || !sh.RowMeta[4].Hidden || sh.RowMeta[5].Hidden {
		t.Fatal("ToggleRowGroup should hide detail rows 3..4 and keep summary row 5 visible")
	}

	// Editing source updates both detail and summary rows.
	if _, err := a.SetCellInput(ids["North"], 1, 1, "40"); err != nil {
		t.Fatal(err)
	}
	if at(1, 1) != "40" || at(2, 1) != "40" {
		t.Fatalf("linked update failed: detail=%q summary=%q", at(1, 1), at(2, 1))
	}

	// Undo SetCellInput, then Undo Consolidate -> removes cells and outline groups.
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if at(2, 0) != "" || len(sh.RowGroups) != 0 {
		t.Fatalf("Undo Consolidate must clear cells and RowGroups: %q groups=%+v", at(2, 0), sh.RowGroups)
	}
}

func TestDataTabWave13_ScenarioPivotReport(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	if _, err := a.SetCellInput(sid, 0, 0, "10"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 0, 1, "20"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 0, 2, "=A1*B1"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveScenario(sid, "", dto.ScenarioInput{
		Name: "Best", ChangingCells: "A1:B1", Values: []string{"20", "40"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveScenario(sid, "", dto.ScenarioInput{
		Name: "Worst", ChangingCells: "A1:B1", Values: []string{"5", "10"},
	}); err != nil {
		t.Fatal(err)
	}

	resp, err := a.ScenarioPivotReport(sid, "C1")
	if err != nil {
		t.Fatalf("ScenarioPivotReport: %v", err)
	}
	pivID := resp.Meta.ActiveSheetID
	pivSh, err := a.wb.SheetByID(pivID)
	if err != nil {
		t.Fatal(err)
	}
	if pivSh.Name != "Scenario PivotTable" {
		t.Fatalf("sheet name = %q, want Scenario PivotTable", pivSh.Name)
	}
	if pivSh.Pivot == nil {
		t.Fatal("expected PivotMeta to be populated on Scenario PivotTable sheet")
	}

	// Verify ListPivotFields & GETPIVOTDATA against the generated PivotTable.
	fields, err := a.ListPivotFields(pivID)
	if err != nil {
		t.Fatalf("ListPivotFields: %v", err)
	}
	if len(fields) != 3 || fields[0] != "Scenario" || fields[1] != "Cell" || fields[2] != "Value" {
		t.Fatalf("unexpected pivot fields: %v", fields)
	}

	if _, err := a.SetCellInput(sid, 0, 4, `=GETPIVOTDATA("Value", 'Scenario PivotTable'!A1, "Scenario", "Best", "Cell", "$C$1")`); err != nil {
		t.Fatal(err)
	}
	sh, _ := a.wb.SheetByID(sid)
	gotBest := sh.ValueAt(coord.CellRef{Row: 0, Col: 4})
	if gotBest.Kind != value.KindNumber || math.Abs(gotBest.Num-800) > 1e-9 {
		t.Fatalf("GETPIVOTDATA Best $C$1 = %+v, want 800", gotBest)
	}
	if _, err := a.SetCellInput(sid, 0, 5, `=GETPIVOTDATA("Value", 'Scenario PivotTable'!A1, "Scenario", "Worst", "Cell", "$C$1")`); err != nil {
		t.Fatal(err)
	}
	gotWorst := sh.ValueAt(coord.CellRef{Row: 0, Col: 5})
	if gotWorst.Kind != value.KindNumber || math.Abs(gotWorst.Num-50) > 1e-9 {
		t.Fatalf("GETPIVOTDATA Worst $C$1 = %+v, want 50", gotWorst)
	}

	// RefreshPivot must succeed cleanly.
	if _, err := a.RefreshPivot(pivID); err != nil {
		t.Fatalf("RefreshPivot: %v", err)
	}

	// Undo removes the Scenario PivotTable sheet (and earlier SetCellInput calls on sid first).
	// Undo the two GETPIVOTDATA cell inputs, then Undo ScenarioPivotReport.
	for i := 0; i < 3; i++ {
		if _, err := a.Undo(); err != nil {
			t.Fatalf("Undo %d: %v", i, err)
		}
	}
	if _, err := a.wb.SheetByID(pivID); err == nil {
		t.Fatal("expected Undo to delete Scenario PivotTable sheet")
	}
	if _, err := a.Redo(); err != nil {
		t.Fatalf("Redo: %v", err)
	}
	restored, err := a.wb.SheetByID(pivID)
	if err != nil || restored.Pivot == nil {
		t.Fatalf("Redo should restore Scenario PivotTable with PivotMeta, err=%v", err)
	}
}
