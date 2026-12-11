package app

import (
	"testing"

	"opengrid/internal/app/dto"
)

func TestGetViewportIncludesFrozenRowsAndColsWhenScrolled(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	if _, err := a.SetCellInput(sid, 0, 0, "Товар"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 0, 1, "Сумма"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 15, 0, "Строка 16"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 15, 2, "Данные"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetComment(sid, 0, 0, "Заголовок"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetFreezePanes(sid, 1, 1); err != nil {
		t.Fatal(err)
	}

	// Scroll down and right past row 0 and col 0.
	vp, err := a.GetViewport(dto.ViewportRequest{
		SheetID:  sid,
		StartRow: 12,
		EndRow:   30,
		StartCol: 1,
		EndCol:   5,
	})
	if err != nil {
		t.Fatal(err)
	}

	got := make(map[[2]int32]dto.CellDTO, len(vp.Cells))
	for _, c := range vp.Cells {
		got[[2]int32{c.Row, c.Col}] = c
	}

	if c, ok := got[[2]int32{0, 0}]; !ok || c.Display != "Товар" || c.Comment != "Заголовок" {
		t.Fatalf("frozen corner (0,0) missing or wrong: %+v (ok=%v)", c, ok)
	}
	if c, ok := got[[2]int32{0, 1}]; !ok || c.Display != "Сумма" {
		t.Fatalf("frozen top row (0,1) missing or wrong: %+v (ok=%v)", c, ok)
	}
	if c, ok := got[[2]int32{15, 0}]; !ok || c.Display != "Строка 16" {
		t.Fatalf("frozen left col (15,0) missing or wrong: %+v (ok=%v)", c, ok)
	}
	if c, ok := got[[2]int32{15, 2}]; !ok || c.Display != "Данные" {
		t.Fatalf("main viewport cell (15,2) missing or wrong: %+v (ok=%v)", c, ok)
	}
}

func TestAdjustDecimalsPreservesCurrencyAndSections(t *testing.T) {
	cases := []struct {
		cur   string
		delta int
		want  string
	}{
		{"#,##0.00 ₽", 1, "#,##0.000 ₽"},
		{"#,##0.00 ₽", -1, "#,##0.0 ₽"},
		{"#,##0.0 ₽", -1, "#,##0 ₽"},
		{"#,##0 ₽", 1, "#,##0.0 ₽"},
		{"$#,##0.00", 1, "$#,##0.000"},
		{"0.0%", 1, "0.00%"},
		{"0.0%", -1, "0%"},
		{"#,##0.00;[Red](#,##0.00);\"-\"", -1, "#,##0.0;[Red](#,##0.0);\"-\""},
		{"General", 1, "#,##0.000"},
		{"", -1, "#,##0.0"},
	}
	for _, tc := range cases {
		if got := shiftFormatDecimals(tc.cur, tc.delta); got != tc.want {
			t.Errorf("shiftFormatDecimals(%q, %d) = %q, want %q", tc.cur, tc.delta, got, tc.want)
		}
	}
}

func TestSortRangeMovesCommentsAndHyperlinksWithUndo(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Header + 3 rows: Ноутбук (row 1), Кресло (row 2), Стол (row 3).
	rows := [][2]string{
		{"Товар", "Цена"},
		{"Ноутбук", "85000"},
		{"Кресло", "18000"},
		{"Стол", "45000"},
	}
	for r, pair := range rows {
		if _, err := a.SetCellInput(sid, int32(r), 0, pair[0]); err != nil {
			t.Fatal(err)
		}
		if _, err := a.SetCellInput(sid, int32(r), 1, pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.SetHyperlink(sid, 1, 0, "https://example.com/laptop"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetComment(sid, 1, 1, "Проверить накладную"); err != nil {
		t.Fatal(err)
	}

	// Sort A1:B4 ascending by column A -> Кресло (row 1), Ноутбук (row 2), Стол (row 3).
	if _, err := a.SortRange(sid, 0, 0, 3, 1, 0, false, true); err != nil {
		t.Fatal(err)
	}

	vp, err := a.GetViewport(dto.ViewportRequest{SheetID: sid, StartRow: 0, EndRow: 4, StartCol: 0, EndCol: 2})
	if err != nil {
		t.Fatal(err)
	}
	byPos := make(map[[2]int32]dto.CellDTO, len(vp.Cells))
	for _, c := range vp.Cells {
		byPos[[2]int32{c.Row, c.Col}] = c
	}

	if byPos[[2]int32{1, 0}].Hyperlink != "" {
		t.Fatalf("row 1 (Кресло) should not keep old hyperlink, got %q", byPos[[2]int32{1, 0}].Hyperlink)
	}
	if byPos[[2]int32{2, 0}].Display != "Ноутбук" || byPos[[2]int32{2, 0}].Hyperlink != "https://example.com/laptop" {
		t.Fatalf("hyperlink did not follow Ноутбук to row 2: %+v", byPos[[2]int32{2, 0}])
	}
	if byPos[[2]int32{1, 1}].Comment != "" {
		t.Fatalf("row 1 should not keep old comment, got %q", byPos[[2]int32{1, 1}].Comment)
	}
	if byPos[[2]int32{2, 1}].Comment != "Проверить накладную" {
		t.Fatalf("comment did not follow Ноутбук to row 2: %+v", byPos[[2]int32{2, 1}])
	}

	// Undo must restore comment & hyperlink back to row 1.
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	vp2, err := a.GetViewport(dto.ViewportRequest{SheetID: sid, StartRow: 0, EndRow: 4, StartCol: 0, EndCol: 2})
	if err != nil {
		t.Fatal(err)
	}
	byPos2 := make(map[[2]int32]dto.CellDTO, len(vp2.Cells))
	for _, c := range vp2.Cells {
		byPos2[[2]int32{c.Row, c.Col}] = c
	}
	if byPos2[[2]int32{1, 0}].Hyperlink != "https://example.com/laptop" || byPos2[[2]int32{2, 0}].Hyperlink != "" {
		t.Fatalf("undo did not restore hyperlink to row 1: r1=%+v r2=%+v", byPos2[[2]int32{1, 0}], byPos2[[2]int32{2, 0}])
	}
	if byPos2[[2]int32{1, 1}].Comment != "Проверить накладную" || byPos2[[2]int32{2, 1}].Comment != "" {
		t.Fatalf("undo did not restore comment to row 1: r1=%+v r2=%+v", byPos2[[2]int32{1, 1}], byPos2[[2]int32{2, 1}])
	}
}

func TestCreateAndDeleteTableAreUndoable(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	if _, err := a.SetCellInput(sid, 0, 0, "Товар"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 1, 0, "Ноутбук"); err != nil {
		t.Fatal(err)
	}

	resp, err := a.CreateTable(sid, "Table1", 0, 0, 1, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Meta.UndoLabel != "Create Table" {
		t.Fatalf("expected UndoLabel 'Create Table', got %q", resp.Meta.UndoLabel)
	}

	vp, err := a.GetViewport(dto.ViewportRequest{SheetID: sid, StartRow: 0, EndRow: 3, StartCol: 0, EndCol: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(vp.Tables) != 1 || vp.AutoFilter == nil {
		t.Fatalf("expected 1 table + autofilter, got tables=%d af=%v", len(vp.Tables), vp.AutoFilter)
	}

	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	vpUndo, err := a.GetViewport(dto.ViewportRequest{SheetID: sid, StartRow: 0, EndRow: 3, StartCol: 0, EndCol: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(vpUndo.Tables) != 0 || vpUndo.AutoFilter != nil {
		t.Fatalf("expected undo to remove table & autofilter, got tables=%d af=%v", len(vpUndo.Tables), vpUndo.AutoFilter)
	}
}
