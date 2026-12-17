package app

import (
	"math"
	"path/filepath"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func TestWave4_FuzzyDedupAndFuzzyJoin(t *testing.T) {
	dir := t.TempDir()
	a := New(testEnv{dir: dir}, nil, "")
	leftID := a.GetWorkbookMeta().ActiveSheetID

	// Populate left sheet with near-duplicate company names ("Marigold LLC", "LLC Marigold", "Marigeld LLC").
	_, _ = a.SetCellInput(leftID, 0, 0, "Company")
	_, _ = a.SetCellInput(leftID, 0, 1, "City")
	_, _ = a.SetCellInput(leftID, 1, 0, "Marigold LLC")
	_, _ = a.SetCellInput(leftID, 1, 1, "Boston")
	_, _ = a.SetCellInput(leftID, 2, 0, "LLC Marigold")
	_, _ = a.SetCellInput(leftID, 2, 1, "Boston")
	_, _ = a.SetCellInput(leftID, 3, 0, `"Marigeld" LLC`) // 1 typo: 7/8 = 87.5%
	_, _ = a.SetCellInput(leftID, 3, 1, "Boston")
	_, _ = a.SetCellInput(leftID, 4, 0, "Alpha Corp")
	_, _ = a.SetCellInput(leftID, 4, 1, "Austin")

	// 1. Fuzzy Remove Duplicates: collapses rows 2 & 3 into row 1; 1 Undo restores them.
	dedupRes, err := a.RemoveDuplicatesFuzzy(leftID, dto.FuzzyDedupRequest{
		R1: 0, C1: 0, R2: 4, C2: 1,
		HasHeader:    true,
		Threshold:    0.85,
		NormalizeOrg: true,
	})
	if err != nil {
		t.Fatalf("RemoveDuplicatesFuzzy: %v", err)
	}
	if dedupRes.Removed != 2 {
		t.Fatalf("Removed = %d, want 2", dedupRes.Removed)
	}
	leftSh, _ := a.wb.SheetByID(leftID)
	if got := leftSh.ValueAt(coord.CellRef{Row: 2, Col: 0}); got != value.String("Alpha Corp") {
		t.Fatalf("row 2 after dedup = %+v, want Alpha Corp", got)
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := leftSh.ValueAt(coord.CellRef{Row: 4, Col: 0}); got != value.String("Alpha Corp") {
		t.Fatalf("row 4 after undo = %+v, want Alpha Corp", got)
	}

	// Protected sheet blocks RemoveDuplicatesFuzzy.
	if _, err := a.SetSheetProtected(leftID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RemoveDuplicatesFuzzy(leftID, dto.FuzzyDedupRequest{R1: 0, C1: 0, R2: 4, C2: 1, HasHeader: true, Threshold: 0.85, NormalizeOrg: true}); err == nil {
		t.Fatal("expected sheet protection error")
	}
	if _, err := a.SetSheetProtected(leftID, false); err != nil {
		t.Fatal(err)
	}

	// 2. Fuzzy JOIN against a second sheet ("Directory") + Undo + .xlsx roundtrip.
	addResp, err := a.AddSheet("Directory")
	if err != nil {
		t.Fatal(err)
	}
	rightID := addResp.Meta.ActiveSheetID
	_, _ = a.SetCellInput(rightID, 0, 0, "Organization")
	_, _ = a.SetCellInput(rightID, 0, 1, "Code")
	_, _ = a.SetCellInput(rightID, 1, 0, "LLC Marigold")
	_, _ = a.SetCellInput(rightID, 1, 1, "'0077012345")
	_, _ = a.SetCellInput(rightID, 2, 0, "Corp Alpha")
	_, _ = a.SetCellInput(rightID, 2, 1, "'0077054321")

	joinResp, err := a.JoinSheetsFuzzyToNew(leftID, dto.FuzzyJoinRequest{
		RightSheetID: rightID,
		LeftKey:      "Company",
		RightKey:     "Organization",
		JoinType:     "left",
		Threshold:    0.85,
		NormalizeOrg: true,
	})
	if err != nil {
		t.Fatalf("JoinSheetsFuzzyToNew: %v", err)
	}
	joinSh, err := a.wb.SheetByID(joinResp.Meta.ActiveSheetID)
	if err != nil || joinSh.Name != "Fuzzy JOIN" {
		t.Fatalf("join sheet = %v (%v), want Fuzzy JOIN", joinSh, err)
	}
	// Columns: Company (0), City (1), Match (2), Organization (3), Code (4).
	if got := joinSh.ValueAt(coord.CellRef{Row: 1, Col: 2}); got.Kind != value.KindNumber || math.Abs(got.Num-1.0) > 1e-9 {
		t.Fatalf("row 1 score = %+v, want 1.0", got)
	}
	if got := joinSh.ValueAt(coord.CellRef{Row: 3, Col: 2}); got.Kind != value.KindNumber || math.Abs(got.Num-7.0/8.0) > 1e-6 {
		t.Fatalf("row 3 (typo Marigeld) score = %+v, want 7/8", got)
	}
	if got := joinSh.ValueAt(coord.CellRef{Row: 4, Col: 4}); got != value.String("0077054321") {
		t.Fatalf("row 4 (Alpha) Code = %+v, want 0077054321", got)
	}
	if fmtCode := a.wb.Styles.Get(joinSh.Grid.GetRecord(coord.CellRef{Row: 1, Col: 2}).StyleID).NumFmt; fmtCode != "0%" {
		t.Fatalf("score NumFmt = %q, want '0%%'", fmtCode)
	}

	// Save & reopen .xlsx preserves Fuzzy JOIN result sheet.
	outPath := filepath.Join(dir, "fuzzy_join.xlsx")
	if _, err := a.SaveFile(outPath); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	reloaded := New(testEnv{dir: dir}, nil, "")
	if _, err := reloaded.OpenFile(outPath); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := reloaded.wb.SheetByName("Fuzzy JOIN"); err != nil {
		t.Fatalf("reloaded Fuzzy JOIN sheet missing: %v", err)
	}

	// Single Undo removes the Fuzzy JOIN sheet.
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if len(a.wb.Sheets) != 2 {
		t.Fatalf("after undo fuzzy join: %d sheets, want 2", len(a.wb.Sheets))
	}
}
