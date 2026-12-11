package app

import (
	"testing"

	"opengrid/internal/core/coord"
)

func TestWave4_FlashFillInitialsWithHeaderAndUndo(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	rows := [][2]string{
		{"ФИО", "Кратко"},
		{"Иванов Иван Иванович", "Иванов И. И."},
		{"Петров Сергей Андреевич", ""},
		{"Сидорова Анна Борисовна", ""},
	}
	for r, row := range rows {
		_, _ = a.SetCellInput(sid, int32(r), 0, row[0])
		if row[1] != "" {
			_, _ = a.SetCellInput(sid, int32(r), 1, row[1])
		}
	}
	sh, _ := a.wb.SheetByID(sid)
	at := func(r int32) string { return sh.ValueAt(coord.CellRef{Row: r, Col: 1}).DisplayString() }

	resp, err := a.FlashFill(sid, 2, 1)
	if err != nil {
		t.Fatalf("FlashFill: %v", err)
	}
	if resp.Filled != 2 || at(2) != "Петров С. А." || at(3) != "Сидорова А. Б." {
		t.Fatalf("filled=%d B3=%q B4=%q", resp.Filled, at(2), at(3))
	}
	if at(0) != "Кратко" {
		t.Fatalf("header changed: %q", at(0))
	}

	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if at(2) != "" || at(3) != "" {
		t.Fatalf("undo must clear both cells in one step, got %q %q", at(2), at(3))
	}
	if _, err := a.Redo(); err != nil {
		t.Fatal(err)
	}
	if at(3) != "Сидорова А. Б." {
		t.Fatalf("redo: %q", at(3))
	}
}

func TestWave4_FlashFillKeepsTextAndRespectsProtection(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	_, _ = a.SetCellInput(sid, 0, 0, "'2024-01-15")
	_, _ = a.SetCellInput(sid, 1, 0, "'2025-03-08")
	_, _ = a.SetCellInput(sid, 0, 1, "'15.01.2024")

	if _, err := a.FlashFill(sid, 1, 1); err != nil {
		t.Fatalf("FlashFill: %v", err)
	}
	sh, _ := a.wb.SheetByID(sid)
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 1}); got.DisplayString() != "08.03.2025" {
		t.Fatalf("B2 = %+v, want text 08.03.2025", got)
	}

	// Nothing left to fill → a clear error, not a silent no-op.
	if _, err := a.FlashFill(sid, 1, 1); err == nil {
		t.Fatal("expected error when the column is already full")
	}

	_, _ = a.SetCellInput(sid, 2, 0, "'2026-11-30")
	if _, err := a.SetSheetProtected(sid, true); err != nil {
		t.Fatal(err)
	}
	if _, err := a.FlashFill(sid, 2, 1); err == nil {
		t.Fatal("expected protection error")
	}
}

func TestWave4_FlashFillNoExample(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	_, _ = a.SetCellInput(sid, 0, 0, "Альфа")
	if _, err := a.FlashFill(sid, 0, 1); err == nil {
		t.Fatal("expected error without an example")
	}
}
