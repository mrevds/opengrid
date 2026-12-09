package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func TestSortAndRemoveDuplicatesShiftFormulasAndStyles(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Table: A = 3, 1, 2; B = =A1*10, =A2*10, =A3*10
	_, _ = a.SetCellInput(sid, 0, 0, "3")
	_, _ = a.SetCellInput(sid, 0, 1, "=A1*10")
	_, _ = a.SetCellInput(sid, 1, 0, "1")
	_, _ = a.SetCellInput(sid, 1, 1, "=A2*10")
	_, _ = a.SetCellInput(sid, 2, 0, "2")
	_, _ = a.SetCellInput(sid, 2, 1, "=A3*10")

	if _, err := a.SortRange(sid, 0, 0, 2, 1, 0, false, false); err != nil {
		t.Fatalf("SortRange: %v", err)
	}
	sh, _ := a.wb.SheetByID(sid)
	for r, want := range []float64{10, 20, 30} {
		if got := sh.ValueAt(coord.CellRef{Row: int32(r), Col: 1}); got != value.Number(want) {
			t.Fatalf("after SortRange B%d = %+v (raw=%s), want %v", r+1, got, sh.RawInputAt(coord.CellRef{Row: int32(r), Col: 1}), want)
		}
	}

	// RemoveDuplicates: duplicate row 1 ("1"), keep row 2 ("2") with bold style and formula =A3*10.
	_, _ = a.SetCellInput(sid, 1, 0, "1")
	_, _ = a.SetCellInput(sid, 1, 1, "=A2*10")
	_, _ = a.SetCellInput(sid, 2, 0, "2")
	_, _ = a.SetCellInput(sid, 2, 1, "=A3*10")
	bold := true
	_, _ = a.ApplyStylePatch(sid, 2, 0, 2, 1, dto.StylePatch{Bold: &bold})
	// Make row 0 and row 1 duplicates on col 0 & 1 ("1", 10).
	_, _ = a.SetCellInput(sid, 0, 0, "1")
	_, _ = a.SetCellInput(sid, 0, 1, "=A1*10")

	removed, err := a.RemoveDuplicates(sid, 0, 0, 2, 1, false)
	if err != nil || removed != 1 {
		t.Fatalf("RemoveDuplicates = (%d, %v), want (1, nil)", removed, err)
	}
	// Row 1 (index 1) should now hold "2", formula "=A2*10" = 20, AND bold style!
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 1}); got != value.Number(20) {
		t.Fatalf("after RemoveDuplicates B2 = %+v (raw=%s), want 20", got, sh.RawInputAt(coord.CellRef{Row: 1, Col: 1}))
	}
	recB2 := sh.Grid.GetRecord(coord.CellRef{Row: 1, Col: 1})
	if !a.wb.Styles.Get(recB2.StyleID).Font.Bold {
		t.Fatal("expected bold style to move with kept row on RemoveDuplicates")
	}
}

func TestInsertRowsShiftsAllMetadataNamedRangesAndSpills(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	sh, _ := a.wb.SheetByID(sid)

	// Data at A5 (row 4), Named Range Total=Sheet1!$A$5, formula =Total*2 at C1.
	_, _ = a.SetCellInput(sid, 4, 0, "50")
	if _, err := a.DefineName("Total", "Sheet1!$A$5"); err != nil {
		t.Fatalf("DefineName: %v", err)
	}
	_, _ = a.SetCellInput(sid, 0, 2, "=Total*2")

	// Metadata anchored at row 4 (A5).
	_, _ = a.ToggleMerge(sid, 4, 0, 4, 1)
	_, _ = a.SetComment(sid, 4, 0, "Note at A5")
	_, _ = a.SetHyperlink(sid, 4, 0, "https://example.com")
	_, _ = a.AddValidationRule(sid, analysis.ValidationRule{
		Range: coord.RangeRef{Start: coord.CellRef{Row: 4, Col: 0}, End: coord.CellRef{Row: 4, Col: 0}},
		Kind:  analysis.ValList, Options: []string{"50", "100"},
	})
	_, _ = a.AddCFRule(sid, analysis.CFRule{
		Range: coord.RangeRef{Start: coord.CellRef{Row: 4, Col: 0}, End: coord.CellRef{Row: 4, Col: 0}},
		Kind:  analysis.CFDataBar,
	})
	// Spill starting at D2 (row 1, col 3) -> spills D2:D4.
	_, _ = a.SetCellInput(sid, 1, 3, "=SEQUENCE(3)")

	// Insert 2 rows at row 0.
	if _, err := a.InsertRows(sid, 0, 2); err != nil {
		t.Fatalf("InsertRows: %v", err)
	}

	// Verify Named Range shifted and =Total*2 still evaluates to 100!
	if got := sh.ValueAt(coord.CellRef{Row: 2, Col: 2}); got != value.Number(100) {
		t.Fatalf("=Total*2 after InsertRows = %+v, want 100 (Names=%v)", got, a.wb.Names)
	}
	// Verify Merge, Comment, Hyperlink, Validation, CF all shifted from row 4 -> row 6!
	if len(sh.Merges) != 1 || sh.Merges[0].Start.Row != 6 {
		t.Fatalf("Merges = %+v, want Start.Row=6", sh.Merges)
	}
	if sh.Comments[coord.CellRef{Row: 6, Col: 0}] != "Note at A5" {
		t.Fatalf("Comments = %+v, want comment at row 6", sh.Comments)
	}
	if sh.Hyperlinks[coord.CellRef{Row: 6, Col: 0}] != "https://example.com" {
		t.Fatalf("Hyperlinks = %+v, want hyperlink at row 6", sh.Hyperlinks)
	}
	if len(sh.Validations) != 1 || sh.Validations[0].Range.Start.Row != 6 {
		t.Fatalf("Validations = %+v, want row 6", sh.Validations)
	}
	if len(sh.CFRules) != 1 || sh.CFRules[0].Range.Start.Row != 6 {
		t.Fatalf("CFRules = %+v, want row 6", sh.CFRules)
	}
	// Verify spill shifted from D2:D4 -> D4:D6 cleanly with ZERO #SPILL!
	for r, want := range []float64{1, 2, 3} {
		got := sh.ValueAt(coord.CellRef{Row: int32(3 + r), Col: 3})
		if got != value.Number(want) {
			t.Fatalf("shifted spill D%d = %+v, want %v", 4+r, got, want)
		}
	}

	// Undo restores everything back to row 4 and D2:D4!
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo InsertRows: %v", err)
	}
	if sh.Comments[coord.CellRef{Row: 4, Col: 0}] != "Note at A5" {
		t.Fatalf("after Undo Comments = %+v, want row 4", sh.Comments)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 2}); got != value.Number(100) {
		t.Fatalf("after Undo =Total*2 = %+v, want 100", got)
	}
}

func TestDeleteSheetInvalidatesFormulasAndProtectionEnforcedEverywhere(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid1 := a.GetWorkbookMeta().ActiveSheetID
	if _, err := a.AddSheet("My Data"); err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	sid2 := a.GetWorkbookMeta().ActiveSheetID
	_, _ = a.SetCellInput(sid2, 0, 0, "5")
	_, _ = a.SetCellInput(sid1, 0, 0, "='My Data'!A1*2")

	sh1, _ := a.wb.SheetByID(sid1)
	if got := sh1.ValueAt(coord.CellRef{Row: 0, Col: 0}); got != value.Number(10) {
		t.Fatalf("initial ='My Data'!A1*2 = %+v, want 10", got)
	}

	if _, err := a.DeleteSheet(sid2); err != nil {
		t.Fatalf("DeleteSheet: %v", err)
	}
	if got := sh1.ValueAt(coord.CellRef{Row: 0, Col: 0}); got != value.Error(value.ErrRef) {
		t.Fatalf("after DeleteSheet A1 = %+v, want #REF!", got)
	}

	// Sheet protection must block ClearRange, PasteTSV, InsertRows, SortRange, RunMacro!
	_, _ = a.SetSheetProtected(sid1, true)
	if _, err := a.ClearRange(sid1, 0, 0, 0, 0, false); err == nil {
		t.Fatal("expected ClearRange to fail on protected sheet")
	}
	if _, err := a.PasteTSV(sid1, 0, 0, "99", 0, 0, false); err == nil {
		t.Fatal("expected PasteTSV to fail on protected sheet")
	}
	if _, err := a.InsertRows(sid1, 0, 1); err == nil {
		t.Fatal("expected InsertRows to fail on protected sheet")
	}
	if _, err := a.SortRange(sid1, 0, 0, 2, 0, 0, false, false); err == nil {
		t.Fatal("expected SortRange to fail on protected sheet")
	}
	if _, err := a.RunMacro(sid1, "SET A1 = 1"); err == nil {
		t.Fatal("expected RunMacro to fail on protected sheet")
	}

	// Named range validation rejects A1 and supports Undo.
	if _, err := a.DefineName("A1", "10"); err == nil {
		t.Fatal("expected DefineName('A1') to be rejected")
	}
	if _, err := a.DefineName("TaxRate", "0.2"); err != nil {
		t.Fatalf("DefineName TaxRate: %v", err)
	}
	if _, ok := a.wb.ResolveName("TaxRate"); !ok {
		t.Fatal("expected TaxRate to be defined")
	}
	_, _ = a.Undo()
	if _, ok := a.wb.ResolveName("TaxRate"); ok {
		t.Fatal("expected Undo to revert DefineName")
	}
}

func TestSemicolonCSVDecimalAndFormattedExport(t *testing.T) {
	dir := t.TempDir()
	csvIn := filepath.Join(dir, "rates.csv")
	if err := os.WriteFile(csvIn, []byte("вес;курс\n1,250;92,500\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	a := New(testEnv{dir: dir}, nil, "")
	if _, err := a.OpenFile(csvIn); err != nil {
		t.Fatalf("OpenFile csv: %v", err)
	}
	sh := a.wb.ActiveSheet()
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 0}); got != value.Number(1.25) {
		t.Fatalf("1,250 in semicolon CSV = %+v, want 1.25", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 1}); got != value.Number(92.5) {
		t.Fatalf("92,500 in semicolon CSV = %+v, want 92.5", got)
	}

	// Enter date & percent and verify CopyRange + SaveFile(.csv) emit formatted values!
	_, _ = a.SetCellInput(sh.ID, 2, 0, "15.03.2025")
	_, _ = a.SetCellInput(sh.ID, 2, 1, "15%")
	clip, err := a.CopyRange(sh.ID, 2, 0, 2, 1)
	if err != nil {
		t.Fatalf("CopyRange: %v", err)
	}
	if clip.TSV != "15.03.2025\t15%" {
		t.Fatalf("CopyRange formatted TSV = %q, want %q", clip.TSV, "15.03.2025\t15%")
	}

	csvOut := filepath.Join(dir, "formatted.csv")
	if _, err := a.SaveFile(csvOut); err != nil {
		t.Fatalf("SaveFile csv: %v", err)
	}
	rawOut, _ := os.ReadFile(csvOut)
	if !strings.Contains(string(rawOut), "15.03.2025,15%") {
		t.Fatalf("exported CSV missing formatted date/percent: %q", string(rawOut))
	}
}
