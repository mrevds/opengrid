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

	// Populate left sheet with near-duplicate counterparties ("ООО «Ромашка»", "Ромашка ООО", "ООО Рамашка").
	_, _ = a.SetCellInput(leftID, 0, 0, "Контрагент")
	_, _ = a.SetCellInput(leftID, 0, 1, "Город")
	_, _ = a.SetCellInput(leftID, 1, 0, "ООО «Ромашка»")
	_, _ = a.SetCellInput(leftID, 1, 1, "Москва")
	_, _ = a.SetCellInput(leftID, 2, 0, "Ромашка ООО")
	_, _ = a.SetCellInput(leftID, 2, 1, "Москва")
	_, _ = a.SetCellInput(leftID, 3, 0, "ООО \"Рамашка\"") // 1 typo: 6/7 ≈ 85.7%
	_, _ = a.SetCellInput(leftID, 3, 1, "Москва")
	_, _ = a.SetCellInput(leftID, 4, 0, "ПАО «Альфа»")
	_, _ = a.SetCellInput(leftID, 4, 1, "Казань")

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
	if got := leftSh.ValueAt(coord.CellRef{Row: 2, Col: 0}); got != value.String("ПАО «Альфа»") {
		t.Fatalf("row 2 after dedup = %+v, want ПАО «Альфа»", got)
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := leftSh.ValueAt(coord.CellRef{Row: 4, Col: 0}); got != value.String("ПАО «Альфа»") {
		t.Fatalf("row 4 after undo = %+v, want ПАО «Альфа»", got)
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

	// 2. Fuzzy JOIN against a second sheet ("Справочник") + Undo + .xlsx roundtrip.
	addResp, err := a.AddSheet("Справочник")
	if err != nil {
		t.Fatal(err)
	}
	rightID := addResp.Meta.ActiveSheetID
	_, _ = a.SetCellInput(rightID, 0, 0, "Организация")
	_, _ = a.SetCellInput(rightID, 0, 1, "ИНН")
	_, _ = a.SetCellInput(rightID, 1, 0, "Ромашка ООО")
	_, _ = a.SetCellInput(rightID, 1, 1, "'0077012345")
	_, _ = a.SetCellInput(rightID, 2, 0, "Альфа ПАО")
	_, _ = a.SetCellInput(rightID, 2, 1, "'0077054321")

	joinResp, err := a.JoinSheetsFuzzyToNew(leftID, dto.FuzzyJoinRequest{
		RightSheetID: rightID,
		LeftKey:      "Контрагент",
		RightKey:     "Организация",
		JoinType:     "left",
		Threshold:    0.85,
		NormalizeOrg: true,
	})
	if err != nil {
		t.Fatalf("JoinSheetsFuzzyToNew: %v", err)
	}
	joinSh, err := a.wb.SheetByID(joinResp.Meta.ActiveSheetID)
	if err != nil || joinSh.Name != "Нечёткий JOIN" {
		t.Fatalf("join sheet = %v (%v), want Нечёткий JOIN", joinSh, err)
	}
	// Columns: Контрагент (0), Город (1), Совпадение (2), Организация (3), ИНН (4).
	if got := joinSh.ValueAt(coord.CellRef{Row: 1, Col: 2}); got.Kind != value.KindNumber || math.Abs(got.Num-1.0) > 1e-9 {
		t.Fatalf("row 1 score = %+v, want 1.0", got)
	}
	if got := joinSh.ValueAt(coord.CellRef{Row: 3, Col: 2}); got.Kind != value.KindNumber || math.Abs(got.Num-6.0/7.0) > 1e-6 {
		t.Fatalf("row 3 (typo Рамашка) score = %+v, want 6/7", got)
	}
	if got := joinSh.ValueAt(coord.CellRef{Row: 4, Col: 4}); got != value.String("0077054321") {
		t.Fatalf("row 4 (Альфа) ИНН = %+v, want 0077054321", got)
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
	if _, err := reloaded.wb.SheetByName("Нечёткий JOIN"); err != nil {
		t.Fatalf("reloaded Нечёткий JOIN sheet missing: %v", err)
	}

	// Single Undo removes the Fuzzy JOIN sheet.
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if len(a.wb.Sheets) != 2 {
		t.Fatalf("after undo fuzzy join: %d sheets, want 2", len(a.wb.Sheets))
	}
}
