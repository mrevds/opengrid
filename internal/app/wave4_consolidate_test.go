package app

import (
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
)

func TestWave4_ConsolidateAcrossSheets(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	main := a.GetWorkbookMeta().ActiveSheetID
	if _, err := a.AddSheet("Север"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AddSheet("Юг"); err != nil {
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
					_, _ = a.SetCellInput(sid, int32(r), int32(c), v)
				}
			}
		}
	}
	fill(ids["Север"], [][]string{{"", "Янв", "Фев"}, {"Альфа", "10", "20"}, {"Бета", "5", ""}})
	fill(ids["Юг"], [][]string{{"", "Фев", "Мар"}, {"Бета", "7", "1"}, {"Гамма", "3", ""}})

	req := dto.ConsolidateRequest{
		Sources: []string{"Север!A1:C3", "'Юг'!$A$1:$C$3"}, Dest: "B2", Func: "SUM", TopRow: true, LeftCol: true,
	}
	if _, err := a.Consolidate(main, req); err != nil {
		t.Fatal(err)
	}
	sh, _ := a.wb.SheetByID(main)
	at := func(r, c int32) string { return sh.ValueAt(coord.CellRef{Row: r, Col: c}).DisplayString() }
	// Result at B2: header row Янв Фев Мар, rows Альфа Бета Гамма. Sums computed by hand.
	checks := []struct {
		r, c int32
		want string
	}{
		{1, 2, "Янв"}, {1, 3, "Фев"}, {1, 4, "Мар"},
		{2, 1, "Альфа"}, {3, 1, "Бета"}, {4, 1, "Гамма"},
		{2, 2, "10"}, {2, 3, "20"}, {3, 3, "7"}, {3, 4, "1"}, {4, 3, "3"}, {4, 2, ""},
	}
	for _, ch := range checks {
		if got := at(ch.r, ch.c); got != ch.want {
			t.Errorf("%s = %q, want %q", coord.CellRef{Row: ch.r, Col: ch.c}, got, ch.want)
		}
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if at(2, 1) != "" || at(2, 2) != "" {
		t.Fatal("undo must remove the whole result")
	}

	// Links: formulas follow later edits of the sources.
	req.Links = true
	if _, err := a.Consolidate(main, req); err != nil {
		t.Fatal(err)
	}
	if raw := sh.RawInputAt(coord.CellRef{Row: 2, Col: 3}); raw == "" || raw[0] != '=' {
		t.Fatalf("expected a formula in D3, got %q", raw)
	}
	_, _ = a.SetCellInput(ids["Север"], 1, 2, "25")
	if got := at(2, 3); got != "25" {
		t.Fatalf("linked D3 = %q, want 25", got)
	}
}

func TestWave4_ConsolidateErrors(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	_, _ = a.SetCellInput(sid, 0, 0, "1")
	_, _ = a.SetCellInput(sid, 1, 0, "2")
	if _, err := a.Consolidate(sid, dto.ConsolidateRequest{Sources: []string{"A1:A2"}, Dest: "A2", Func: "SUM"}); err == nil {
		t.Fatal("expected overlap error")
	}
	if _, err := a.Consolidate(sid, dto.ConsolidateRequest{Sources: []string{"Нет!A1:A2"}, Dest: "C1", Func: "SUM"}); err == nil {
		t.Fatal("expected unknown sheet error")
	}
	if _, err := a.Consolidate(sid, dto.ConsolidateRequest{Sources: []string{"A1:A2"}, Dest: "C1", Func: "AVERAGE"}); err != nil {
		t.Fatal(err)
	}
	sh, _ := a.wb.SheetByID(sid)
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 2}).DisplayString(); got != "2" {
		t.Fatalf("C2 = %q", got)
	}
}
