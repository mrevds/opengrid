package app

import (
	"path/filepath"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
)

func TestWholeColumnStyleIsSparseUndoableAndRoundTrips(t *testing.T) {
	dir := t.TempDir()
	a := New(testEnv{dir: dir}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	if _, err := a.SetCellInput(sid, 4, 1, "Альфа"); err != nil {
		t.Fatal(err)
	}
	fill := "#FFEE00"
	bold := true
	// Column B, every row.
	if _, err := a.ApplyStylePatch(sid, 0, 1, coord.MaxRows-1, 1, dto.StylePatch{FillColor: &fill}); err != nil {
		t.Fatal(err)
	}
	sh, _ := a.wb.SheetByID(sid)
	if n := sh.Grid.Count(); n != 1 {
		t.Fatalf("whole-column format created %d records, want 1", n)
	}
	if sh.ColMeta[1].StyleID == 0 {
		t.Fatal("column B has no line style")
	}
	// Second relative patch on top keeps the fill (applied once, not twice).
	if _, err := a.ApplyStylePatch(sid, 0, 1, coord.MaxRows-1, 1, dto.StylePatch{Bold: &bold}); err != nil {
		t.Fatal(err)
	}
	st := a.wb.Styles.Get(sh.ColMeta[1].StyleID)
	if !st.Font.Bold || st.FillColor != fill {
		t.Fatalf("column style %+v", st)
	}

	// An empty cell far down shows the column style; the filled cell keeps its value with it.
	vp, err := a.GetViewport(dto.ViewportRequest{SheetID: sid, StartRow: 999_990, EndRow: 999_999, StartCol: 0, EndCol: 3})
	if err != nil {
		t.Fatal(err)
	}
	styled := 0
	for _, c := range vp.Cells {
		if c.Col == 1 && c.StyleID == sh.ColMeta[1].StyleID {
			styled++
		}
		if c.Col != 1 {
			t.Fatalf("unexpected styled cell in column %d", c.Col)
		}
	}
	if styled != 10 {
		t.Fatalf("styled empty cells in viewport = %d, want 10", styled)
	}

	path := filepath.Join(dir, "zz_colstyle.xlsx")
	if _, err := a.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	b := New(testEnv{dir: t.TempDir()}, nil, "")
	if _, err := b.OpenFile(path); err != nil {
		t.Fatal(err)
	}
	sh2 := b.wb.ActiveSheet()
	got := b.wb.Styles.Get(sh2.ColMeta[1].StyleID)
	if !got.Font.Bold || got.FillColor != fill {
		t.Fatalf("column style after reopen %+v", got)
	}
	if sh2.Grid.Count() > 10 {
		t.Fatalf("reopened sheet has %d records", sh2.Grid.Count())
	}
	cell := b.wb.Styles.Get(sh2.EffectiveStyleID(coord.CellRef{Row: 4, Col: 1}, sh2.Grid.GetRecord(coord.CellRef{Row: 4, Col: 1}).StyleID))
	if !cell.Font.Bold {
		t.Fatal("value cell in the styled column lost the column format")
	}

	// Undo both patches: the column style goes away.
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if sh.ColMeta[1].StyleID != 0 {
		t.Fatal("undo left the column style")
	}
	if a.wb.Styles.Get(sh.Grid.GetRecord(coord.CellRef{Row: 4, Col: 1}).StyleID).FillColor != "" {
		t.Fatal("undo left the cell fill")
	}
}

func TestWholeRowStyleAndClearAll(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	italic := true
	if _, err := a.ApplyStylePatch(sid, 2, 0, 2, coord.MaxCols-1, dto.StylePatch{Italic: &italic}); err != nil {
		t.Fatal(err)
	}
	sh, _ := a.wb.SheetByID(sid)
	if sh.RowMeta[2].StyleID == 0 || sh.Grid.Count() != 0 {
		t.Fatalf("row style %d, records %d", sh.RowMeta[2].StyleID, sh.Grid.Count())
	}
	if _, err := a.ClearRangeMode(sid, 2, 0, 2, coord.MaxCols-1, "all"); err != nil {
		t.Fatal(err)
	}
	if sh.RowMeta[2].StyleID != 0 {
		t.Fatal("clear all kept the row style")
	}
}
