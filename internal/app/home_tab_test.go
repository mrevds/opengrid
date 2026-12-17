package app

import (
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func cellAt(r, c int32) coord.CellRef { return coord.CellRef{Row: r, Col: c} }

func TestShiftCellsDownMovesOnlyBandAndRewritesFormulas(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	// A1:A3 = 1,2,3; B1:B3 = 10,20,30; D1 = SUM(A1:A3); D2 = B2; D3 = A2
	for r, v := range []string{"1", "2", "3"} {
		_, _ = a.SetCellInput(sid, int32(r), 0, v)
	}
	for r, v := range []string{"10", "20", "30"} {
		_, _ = a.SetCellInput(sid, int32(r), 1, v)
	}
	_, _ = a.SetCellInput(sid, 0, 3, "=SUM(A1:A3)")
	_, _ = a.SetCellInput(sid, 1, 3, "=B2")
	_, _ = a.SetCellInput(sid, 2, 3, "=A2")
	_, _ = a.SetComment(sid, 1, 0, "note A2")

	// Insert one cell at A2, shift down: only column A moves.
	if _, err := a.ShiftCells(sid, 1, 0, 1, 0, "down"); err != nil {
		t.Fatalf("ShiftCells down: %v", err)
	}
	sh, _ := a.wb.SheetByID(sid)
	wantA := []value.Value{value.Number(1), value.Empty(), value.Number(2), value.Number(3)}
	for r, want := range wantA {
		if got := sh.ValueAt(cellAt(int32(r), 0)); got != want {
			t.Fatalf("A%d = %+v, want %+v", r+1, got, want)
		}
	}
	if got := sh.ValueAt(cellAt(1, 1)); got != value.Number(20) {
		t.Fatalf("B2 moved: %+v", got)
	}
	if raw := sh.RawInputAt(cellAt(0, 3)); raw != "=SUM(A1:A4)" {
		t.Fatalf("D1 = %s, want =SUM(A1:A4)", raw)
	}
	if raw := sh.RawInputAt(cellAt(1, 3)); raw != "=B2" {
		t.Fatalf("D2 = %s, want =B2 (outside band)", raw)
	}
	if raw := sh.RawInputAt(cellAt(2, 3)); raw != "=A3" {
		t.Fatalf("D3 = %s, want =A3", raw)
	}
	if sh.Comments[cellAt(2, 0)] != "note A2" {
		t.Fatalf("comment did not move with its cell: %+v", sh.Comments)
	}

	// Undo restores everything.
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := sh.ValueAt(cellAt(1, 0)); got != value.Number(2) {
		t.Fatalf("after undo A2 = %+v", got)
	}
	if raw := sh.RawInputAt(cellAt(0, 3)); raw != "=SUM(A1:A3)" {
		t.Fatalf("after undo D1 = %s", raw)
	}
	if sh.Comments[cellAt(1, 0)] != "note A2" {
		t.Fatalf("after undo comment = %+v", sh.Comments)
	}
}

func TestShiftCellsLeftDeletesAndRefs(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	_, _ = a.SetCellInput(sid, 0, 0, "a")
	_, _ = a.SetCellInput(sid, 0, 1, "b")
	_, _ = a.SetCellInput(sid, 0, 2, "c")
	_, _ = a.SetCellInput(sid, 1, 1, "keep")
	_, _ = a.SetCellInput(sid, 4, 0, "=B1")
	_, _ = a.SetCellInput(sid, 5, 0, "=C1")

	if _, err := a.ShiftCells(sid, 0, 1, 0, 1, "left"); err != nil {
		t.Fatalf("ShiftCells left: %v", err)
	}
	sh, _ := a.wb.SheetByID(sid)
	if got := sh.ValueAt(cellAt(0, 1)); got != value.String("c") {
		t.Fatalf("B1 = %+v, want c", got)
	}
	if got := sh.ValueAt(cellAt(1, 1)); got != value.String("keep") {
		t.Fatalf("B2 must stay: %+v", got)
	}
	if raw := sh.RawInputAt(cellAt(4, 0)); raw != "=#REF!" {
		t.Fatalf("A5 = %s, want =#REF!", raw)
	}
	if raw := sh.RawInputAt(cellAt(5, 0)); raw != "=B1" {
		t.Fatalf("A6 = %s, want =B1", raw)
	}
}

func TestShiftCellsRefusesToSplitMergeAndRespectsProtection(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	if _, err := a.MergeCells(sid, 3, 0, 3, 2, "merge"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ShiftCells(sid, 0, 1, 0, 1, "down"); err == nil {
		t.Fatal("shifting B1 down through merged A4:C4 must fail")
	}
	if _, err := a.ShiftCells(sid, 0, 0, 0, 2, "down"); err != nil {
		t.Fatalf("shifting the full merge width must work: %v", err)
	}
	sh, _ := a.wb.SheetByID(sid)
	if len(sh.Merges) != 1 || sh.Merges[0].Start.Row != 4 {
		t.Fatalf("merge = %+v, want moved to row 5", sh.Merges)
	}
	_, _ = a.SetSheetProtected(sid, true)
	if _, err := a.ShiftCells(sid, 0, 0, 0, 0, "down"); err == nil {
		t.Fatal("protected sheet must refuse ShiftCells")
	}
}

func TestMergeCellsModes(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	sh, _ := a.wb.SheetByID(sid)

	if _, err := a.MergeCells(sid, 0, 0, 2, 2, "across"); err != nil {
		t.Fatal(err)
	}
	if len(sh.Merges) != 3 {
		t.Fatalf("across: %d merges, want 3", len(sh.Merges))
	}
	if _, err := a.MergeCells(sid, 0, 0, 2, 2, "center"); err != nil {
		t.Fatal(err)
	}
	if len(sh.Merges) != 1 {
		t.Fatalf("center: %d merges, want 1", len(sh.Merges))
	}
	if st := a.wb.Styles.Get(sh.Grid.GetRecord(cellAt(0, 0)).StyleID); st.Align.Horizontal != 2 {
		t.Fatalf("center: halign = %d", st.Align.Horizontal)
	}
	if _, err := a.MergeCells(sid, 1, 1, 1, 1, "unmerge"); err != nil {
		t.Fatal(err)
	}
	if len(sh.Merges) != 0 {
		t.Fatalf("unmerge left %+v", sh.Merges)
	}
	_, _ = a.Undo()
	if len(sh.Merges) != 1 {
		t.Fatalf("undo unmerge: %+v", sh.Merges)
	}
}

func TestClearRangeModes(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	sh, _ := a.wb.SheetByID(sid)
	_, _ = a.SetCellInput(sid, 0, 0, "x")
	_, _ = a.ApplyCellStyle(sid, 0, 0, 0, 0, "bad")
	_, _ = a.SetComment(sid, 0, 0, "c")

	if _, err := a.ClearRangeMode(sid, 0, 0, 0, 0, "formats"); err != nil {
		t.Fatal(err)
	}
	if sh.Grid.GetRecord(cellAt(0, 0)).StyleID != 0 || sh.ValueAt(cellAt(0, 0)) != value.String("x") {
		t.Fatal("clear formats must drop style and keep value")
	}
	if _, err := a.ClearRangeMode(sid, 0, 0, 0, 0, "comments"); err != nil {
		t.Fatal(err)
	}
	if _, ok := sh.Comments[cellAt(0, 0)]; ok {
		t.Fatal("comment not cleared")
	}
	_, _ = a.Undo()
	if sh.Comments[cellAt(0, 0)] != "c" {
		t.Fatal("undo did not restore comment")
	}
	if _, err := a.ClearRangeMode(sid, 0, 0, 0, 0, "all"); err != nil {
		t.Fatal(err)
	}
	if !sh.ValueAt(cellAt(0, 0)).IsEmpty() || len(sh.Comments) != 0 {
		t.Fatal("clear all left data behind")
	}
}

func TestSelectSpecial(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	_, _ = a.SetCellInput(sid, 0, 0, "1")
	_, _ = a.SetCellInput(sid, 0, 2, "2")
	_, _ = a.SetCellInput(sid, 1, 0, "=A1/0")
	_, _ = a.SetCellInput(sid, 1, 1, "=A1+1")
	_, _ = a.SetCellInput(sid, 1, 2, "txt")

	got, err := a.SelectSpecial(sid, 0, 0, 0, 0, "blanks")
	if err != nil || len(got) != 1 || got[0].R1 != 0 || got[0].C1 != 1 || got[0].C2 != 1 {
		t.Fatalf("blanks = %+v, %v; want B1", got, err)
	}
	got, _ = a.SelectSpecial(sid, 0, 0, 0, 0, "formulas")
	if len(got) != 1 || got[0].R1 != 1 || got[0].C1 != 0 || got[0].C2 != 1 {
		t.Fatalf("formulas = %+v; want A2:B2 as one run", got)
	}
	got, _ = a.SelectSpecial(sid, 0, 0, 0, 0, "errors")
	if len(got) != 1 || got[0].C1 != 0 || got[0].R1 != 1 {
		t.Fatalf("errors = %+v; want A2", got)
	}
	got, _ = a.SelectSpecial(sid, 0, 0, 0, 0, "constants")
	if len(got) != 3 {
		t.Fatalf("constants = %+v; want A1, C1, C2", got)
	}
	if _, err := a.SelectSpecial(sid, 0, 0, 0, 0, "bogus"); err == nil {
		t.Fatal("unknown kind must error")
	}
}

func TestPasteSpecialOperationsAndSkipBlanks(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	sh, _ := a.wb.SheetByID(sid)
	_, _ = a.SetCellInput(sid, 0, 0, "10")
	_, _ = a.SetCellInput(sid, 0, 1, "=A1*2")
	_, _ = a.SetCellInput(sid, 0, 2, "keep")

	if _, err := a.PasteSpecial(sid, 0, 0, "5\t1\t\t7", "add+skipblanks"); err != nil {
		t.Fatal(err)
	}
	if got := sh.ValueAt(cellAt(0, 0)); got != value.Number(15) {
		t.Fatalf("A1 = %+v, want 15", got)
	}
	if raw := sh.RawInputAt(cellAt(0, 1)); raw != "=(A1*2)+1" {
		t.Fatalf("B1 = %s, want =(A1*2)+1", raw)
	}
	if got := sh.ValueAt(cellAt(0, 2)); got != value.String("keep") {
		t.Fatalf("C1 = %+v, skip blanks must keep it", got)
	}
	if got := sh.ValueAt(cellAt(0, 3)); got != value.Number(7) {
		t.Fatalf("D1 = %+v, want 7 (empty target counts as 0)", got)
	}
	if _, err := a.PasteSpecial(sid, 0, 0, "3", "multiply"); err != nil {
		t.Fatal(err)
	}
	if got := sh.ValueAt(cellAt(0, 0)); got != value.Number(45) {
		t.Fatalf("A1 = %+v, want 45", got)
	}
}

func TestApplyCellStyleFillUpLeftAndAutoSumFunc(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	sh, _ := a.wb.SheetByID(sid)
	for _, name := range CellStyleNames {
		if _, err := a.ApplyCellStyle(sid, 5, 5, 5, 5, name); err != nil {
			t.Fatalf("style %s: %v", name, err)
		}
	}
	_, _ = a.ApplyCellStyle(sid, 5, 5, 5, 5, "currency")
	if st := a.wb.Styles.Get(sh.Grid.GetRecord(cellAt(5, 5)).StyleID); st.NumFmt == "" {
		t.Fatal("currency style must set a number format")
	}

	_, _ = a.SetCellInput(sid, 3, 0, "x")
	if _, err := a.FillUp(sid, 0, 0, 3, 0); err != nil {
		t.Fatal(err)
	}
	if got := sh.ValueAt(cellAt(0, 0)); got != value.String("x") {
		t.Fatalf("FillUp A1 = %+v", got)
	}
	_, _ = a.SetCellInput(sid, 10, 3, "y")
	if _, err := a.FillLeft(sid, 10, 1, 10, 3); err != nil {
		t.Fatal(err)
	}
	if got := sh.ValueAt(cellAt(10, 2)); got != value.String("y") {
		t.Fatalf("FillLeft C11 = %+v", got)
	}

	for r, v := range []string{"2", "4", "9"} {
		_, _ = a.SetCellInput(sid, int32(r), 7, v)
	}
	if _, err := a.AutoSumFunc(sid, 3, 7, "average"); err != nil {
		t.Fatal(err)
	}
	if raw := sh.RawInputAt(cellAt(3, 7)); raw != "=AVERAGE(H1:H3)" {
		t.Fatalf("AutoSumFunc = %s", raw)
	}
	if got := sh.ValueAt(cellAt(3, 7)); got != value.Number(5) {
		t.Fatalf("AVERAGE = %+v", got)
	}
}

func TestPasteFromRangeFormatsAndWidths(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	sh, _ := a.wb.SheetByID(sid)
	_, _ = a.ApplyCellStyle(sid, 0, 0, 0, 0, "good")
	_, _ = a.ResizeCol(sid, 0, 222)
	_, _ = a.SetCellInput(sid, 4, 4, "v")

	if _, err := a.PasteFromRange(sid, 0, 0, 0, 0, sid, 4, 4, "formats"); err != nil {
		t.Fatal(err)
	}
	if sh.Grid.GetRecord(cellAt(4, 4)).StyleID != sh.Grid.GetRecord(cellAt(0, 0)).StyleID {
		t.Fatal("formats not pasted")
	}
	if sh.ValueAt(cellAt(4, 4)) != value.String("v") {
		t.Fatal("paste formats must keep the value")
	}
	if _, err := a.PasteFromRange(sid, 0, 0, 0, 0, sid, 4, 4, "colwidths"); err != nil {
		t.Fatal(err)
	}
	if w := sh.ColWidth(4); w != 222 {
		t.Fatalf("col E width = %v, want 222", w)
	}
}

func TestSetRowsAndColsHiddenIsOneUndoStep(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	sh, _ := a.wb.SheetByID(sid)
	if _, err := a.SetRowsHidden(sid, 2, 4, true); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetColsHidden(sid, 1, 1, true); err != nil {
		t.Fatal(err)
	}
	if !sh.RowMeta[3].Hidden || !sh.ColMeta[1].Hidden {
		t.Fatal("rows/cols not hidden")
	}
	_, _ = a.Undo()
	_, _ = a.Undo()
	if sh.RowMeta[2].Hidden || sh.RowMeta[4].Hidden {
		t.Fatal("one undo must unhide all rows of the batch")
	}
}

func TestHomeTabFeaturesSurviveXLSXRoundTrip(t *testing.T) {
	dir := t.TempDir()
	a := New(testEnv{dir: dir}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	_, _ = a.SetCellInput(sid, 0, 0, "Totals")
	_, _ = a.ApplyCellStyle(sid, 0, 0, 0, 0, "heading1")
	_, _ = a.ApplyCellStyle(sid, 1, 0, 1, 0, "total")
	_, _ = a.MergeCells(sid, 3, 0, 4, 2, "across")
	_, _ = a.SetRowsHidden(sid, 6, 7, true)

	path := dir + "/home.xlsx"
	if _, err := a.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	b := New(testEnv{dir: dir}, nil, "")
	if _, err := b.OpenFile(path); err != nil {
		t.Fatal(err)
	}
	sh := b.wb.ActiveSheet()
	h1 := b.wb.Styles.Get(sh.Grid.GetRecord(cellAt(0, 0)).StyleID)
	if !h1.Font.Bold || h1.Font.Size != 15 || h1.Borders.Bottom.Line == 0 {
		t.Fatalf("heading1 lost: %+v", h1)
	}
	tot := b.wb.Styles.Get(sh.Grid.GetRecord(cellAt(1, 0)).StyleID)
	if tot.Borders.Bottom.Line != 6 { // BorderDouble
		t.Fatalf("total double border lost: %+v", tot.Borders)
	}
	if len(sh.Merges) != 2 {
		t.Fatalf("merges = %+v, want 2 row merges", sh.Merges)
	}
	if !sh.RowMeta[6].Hidden || !sh.RowMeta[7].Hidden {
		t.Fatal("hidden rows lost")
	}
}

func TestTextNumberFormatKeepsInputAsTyped(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	sh, _ := a.wb.SheetByID(sid)
	at := "@"
	_, _ = a.ApplyStylePatch(sid, 0, 0, 0, 0, dto.StylePatch{NumFmt: &at})
	_, _ = a.SetCellInput(sid, 0, 0, "007")
	if got := sh.ValueAt(cellAt(0, 0)); got != value.String("007") {
		t.Fatalf("A1 = %+v, want text 007", got)
	}
	_, _ = a.SetCellInput(sid, 0, 0, "=1+1")
	if got := sh.ValueAt(cellAt(0, 0)); got != value.String("=1+1") {
		t.Fatalf("A1 = %+v, want literal text =1+1", got)
	}
}
