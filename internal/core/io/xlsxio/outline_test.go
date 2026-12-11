package xlsxio

import (
	"bytes"
	"path/filepath"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestOutlineGroupsRoundTripNestedAndCollapsed(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	// Synthetic table with 2-level nested row groups (like Subtotals) + 1 collapsed column group.
	rows := [][]string{
		{"Группа", "Янв", "Фев", "Итог"},
		{"Альфа", "100", "200", "300"},
		{"Альфа", "50", "50", "100"},
		{"Альфа Итог", "150", "250", "400"},
		{"Бета", "80", "20", "100"},
		{"Бета Итог", "80", "20", "100"},
		{"Общий итог", "230", "270", "500"},
	}
	for r, row := range rows {
		for c, v := range row {
			sh.Grid.SetValue(coord.CellRef{Row: int32(r), Col: int32(c)}, value.String(v))
		}
	}
	// Outer row group [1..5] expanded; inner [1..2] collapsed; inner [4..4] expanded.
	sh.RowGroups = []workbook.OutlineGroup{
		{ID: "rg-1", Start: 1, End: 5, Collapsed: false},
		{ID: "rg-2", Start: 1, End: 2, Collapsed: true},
		{ID: "rg-3", Start: 4, End: 4, Collapsed: false},
	}
	sh.RowMeta[1] = workbook.RowProps{Hidden: true}
	sh.RowMeta[2] = workbook.RowProps{Hidden: true}

	// Column group [1..2] collapsed.
	sh.ColGroups = []workbook.OutlineGroup{
		{ID: "cg-1", Start: 1, End: 2, Collapsed: true},
	}
	sh.ColMeta[1] = workbook.ColProps{Hidden: true}
	sh.ColMeta[2] = workbook.ColProps{Hidden: true}

	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatal(err)
	}
	got, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	gsh := got.Sheets[0]

	if len(gsh.RowGroups) != 3 {
		t.Fatalf("expected 3 row groups, got %+v", gsh.RowGroups)
	}
	wantRows := []struct {
		start, end int32
		collapsed  bool
	}{
		{1, 5, false},
		{1, 2, true},
		{4, 4, false},
	}
	for i, w := range wantRows {
		g := gsh.RowGroups[i]
		if g.Start != w.start || g.End != w.end || g.Collapsed != w.collapsed {
			t.Fatalf("row group[%d] = %+v, want [%d..%d] collapsed=%v", i, g, w.start, w.end, w.collapsed)
		}
	}
	if !gsh.RowMeta[1].Hidden || !gsh.RowMeta[2].Hidden || gsh.RowMeta[4].Hidden {
		t.Fatalf("row hidden flags wrong after round-trip: r1=%v r2=%v r4=%v",
			gsh.RowMeta[1].Hidden, gsh.RowMeta[2].Hidden, gsh.RowMeta[4].Hidden)
	}

	if len(gsh.ColGroups) != 1 || gsh.ColGroups[0].Start != 1 || gsh.ColGroups[0].End != 2 || !gsh.ColGroups[0].Collapsed {
		t.Fatalf("expected collapsed col group [1..2], got %+v", gsh.ColGroups)
	}
	if !gsh.ColMeta[1].Hidden || !gsh.ColMeta[2].Hidden {
		t.Fatalf("col hidden flags wrong after round-trip: c1=%v c2=%v", gsh.ColMeta[1].Hidden, gsh.ColMeta[2].Hidden)
	}
}

func TestEncryptedXLSXPreservesPrintOptionsAndOutlines(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Заголовок"))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.Number(10))
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.Number(20))
	sh.PageSetup = workbook.PageSetup{
		Custom:         true,
		Paper:          "A4",
		PrintGridlines: true,
		PrintHeadings:  true,
		CenterV:        true,
	}
	sh.RowGroups = []workbook.OutlineGroup{
		{ID: "rg-1", Start: 1, End: 2, Collapsed: true},
	}
	sh.RowMeta[1] = workbook.RowProps{Hidden: true}
	sh.RowMeta[2] = workbook.RowProps{Hidden: true}

	path := filepath.Join(t.TempDir(), "secret.xlsx")
	if err := WriteFileAtomicWithPassword(path, wb, "pass123"); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFileWithPassword(path, "pass123")
	if err != nil {
		t.Fatal(err)
	}
	gsh := got.Sheets[0]
	if !gsh.PageSetup.PrintGridlines || !gsh.PageSetup.PrintHeadings || !gsh.PageSetup.CenterV {
		t.Fatalf("encrypted .xlsx lost printOptions/CenterV: %+v", gsh.PageSetup)
	}
	if len(gsh.RowGroups) != 1 || !gsh.RowGroups[0].Collapsed {
		t.Fatalf("encrypted .xlsx lost outline groups: %+v", gsh.RowGroups)
	}
}
