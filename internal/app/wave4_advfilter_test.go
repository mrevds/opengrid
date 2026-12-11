package app

import (
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
)

func advFilterFixture(t *testing.T) (*App, string) {
	t.Helper()
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	data := [][]string{
		{"Тип", "Продавец", "Сумма"},
		{"Напитки", "Альфа", "5122"},
		{"Мясо", "Бета", "450"},
		{"Овощи", "Альфавит", "6328"},
		{"Напитки", "Гамма", "6544"},
		{"Мясо", "Бета", "450"},
	}
	for r, row := range data {
		for c, v := range row {
			_, _ = a.SetCellInput(sid, int32(r), int32(c), v)
		}
	}
	// Criteria range F1:G3: Тип = Напитки AND Сумма > 6000, OR Тип = Мясо.
	_, _ = a.SetCellInput(sid, 0, 5, "Тип")
	_, _ = a.SetCellInput(sid, 0, 6, "Сумма")
	_, _ = a.SetCellInput(sid, 1, 5, "Напитки")
	_, _ = a.SetCellInput(sid, 1, 6, "'>6000")
	_, _ = a.SetCellInput(sid, 2, 5, "Мясо")
	return a, sid
}

func TestWave4_AdvancedFilterInPlaceUndo(t *testing.T) {
	a, sid := advFilterFixture(t)
	sh, _ := a.wb.SheetByID(sid)
	hidden := func() []int32 {
		var out []int32
		for r := int32(1); r <= 5; r++ {
			if sh.RowMeta[r].FilterHidden {
				out = append(out, r)
			}
		}
		return out
	}

	resp, err := a.AdvancedFilter(sid, dto.AdvancedFilterRequest{ListRange: "A1:C6", CriteriaRange: "$F$1:$G$3"})
	if err != nil {
		t.Fatal(err)
	}
	// Matches: row 2 (Мясо), row 4 (Напитки 6544), row 5 (Мясо).
	if resp.Matched != 3 || len(hidden()) != 2 || hidden()[0] != 1 || hidden()[1] != 3 {
		t.Fatalf("matched=%d hidden=%v", resp.Matched, hidden())
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if len(hidden()) != 0 {
		t.Fatalf("undo left hidden rows %v", hidden())
	}
	if _, err := a.Redo(); err != nil {
		t.Fatal(err)
	}
	if len(hidden()) != 2 {
		t.Fatalf("redo: hidden=%v", hidden())
	}
}

func TestWave4_AdvancedFilterCopyUnique(t *testing.T) {
	a, sid := advFilterFixture(t)
	sh, _ := a.wb.SheetByID(sid)
	resp, err := a.AdvancedFilter(sid, dto.AdvancedFilterRequest{
		ListRange: "A1:C6", CriteriaRange: "F1:G3", CopyTo: "A10", Unique: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Matched != 2 { // the second "Мясо Бета 450" is a duplicate
		t.Fatalf("matched=%d", resp.Matched)
	}
	at := func(r, c int32) string { return sh.ValueAt(coord.CellRef{Row: r, Col: c}).DisplayString() }
	if at(9, 0) != "Тип" || at(10, 0) != "Мясо" || at(11, 1) != "Гамма" || at(11, 2) != "6544" || at(12, 0) != "" {
		t.Fatalf("copy: %q %q %q %q %q", at(9, 0), at(10, 0), at(11, 1), at(11, 2), at(12, 0))
	}
	if v := sh.ValueAt(coord.CellRef{Row: 11, Col: 2}); v.Num != 6544 {
		t.Fatalf("amount must stay a number, got %+v", v)
	}
	for r := int32(1); r <= 5; r++ {
		if sh.RowMeta[r].FilterHidden {
			t.Fatalf("copy mode must not hide rows (row %d)", r)
		}
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if at(9, 0) != "" || at(11, 1) != "" {
		t.Fatal("undo must remove the copied block")
	}
}

func TestWave4_AdvancedFilterErrors(t *testing.T) {
	a, sid := advFilterFixture(t)
	if _, err := a.AdvancedFilter(sid, dto.AdvancedFilterRequest{ListRange: "A1:C6", CriteriaRange: "B1:C2"}); err == nil {
		t.Fatal("expected error for criteria overlapping the list")
	}
	if _, err := a.AdvancedFilter(sid, dto.AdvancedFilterRequest{ListRange: "A1:C6", CopyTo: "B3"}); err == nil {
		t.Fatal("expected error for destination overlapping the list")
	}
	_, _ = a.SetCellInput(sid, 0, 7, "Регион")
	if _, err := a.AdvancedFilter(sid, dto.AdvancedFilterRequest{ListRange: "A1:C6", CriteriaRange: "F1:H3"}); err == nil {
		t.Fatal("expected error for unknown criteria header")
	}
	if _, err := a.SetSheetProtected(sid, true); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AdvancedFilter(sid, dto.AdvancedFilterRequest{ListRange: "A1:C6", Unique: true}); err == nil {
		t.Fatal("expected protection error")
	}
}
