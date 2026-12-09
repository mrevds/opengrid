package workbook

import (
	"errors"
	"testing"

	"opengrid/internal/core/coord"
)

func TestWorkbookSheetLifecycle(t *testing.T) {
	wb := New()
	if len(wb.Sheets) != 1 || wb.ActiveSheet().Name != "Sheet1" {
		t.Fatalf("unexpected initial workbook state: %+v", wb.Sheets)
	}

	// Cannot delete the last sheet.
	if _, _, err := wb.DeleteSheet(wb.Sheets[0].ID); !errors.Is(err, ErrCannotDeleteLastSheet) {
		t.Fatalf("expected ErrCannotDeleteLastSheet, got %v", err)
	}

	// Add default named sheet.
	sh2, err := wb.AddSheet("")
	if err != nil {
		t.Fatalf("AddSheet error: %v", err)
	}
	if sh2.Name != "Sheet2" {
		t.Errorf("sh2.Name = %q, want Sheet2", sh2.Name)
	}

	// Duplicate name (case-insensitive) rejected.
	if _, err := wb.AddSheet("sheet2"); !errors.Is(err, ErrDuplicateSheetName) {
		t.Errorf("expected ErrDuplicateSheetName, got %v", err)
	}

	// Rename & lookup by name.
	old, err := wb.RenameSheet(sh2.ID, "Бюджет 2026")
	if err != nil || old != "Sheet2" {
		t.Fatalf("RenameSheet err=%v old=%q", err, old)
	}
	found, err := wb.SheetByName("бюджет 2026")
	if err != nil || found.ID != sh2.ID {
		t.Errorf("SheetByName failed: found=%v err=%v", found, err)
	}

	// Invalid sheet names rejected.
	for _, bad := range []string{"", "   ", "bad/name", "a:b", "'quoted'", "12345678901234567890123456789012"} {
		if err := ValidateSheetName(bad); !errors.Is(err, ErrInvalidSheetName) {
			t.Errorf("ValidateSheetName(%q) = %v, want ErrInvalidSheetName", bad, err)
		}
	}
}

func TestSheetMergesAndSizes(t *testing.T) {
	sh := NewSheet("s1", "Sheet1")
	r1, _ := coord.ParseRangeA1("A1:B2")
	r2, _ := coord.ParseRangeA1("B2:C3")

	if err := sh.AddMerge(r1); err != nil {
		t.Fatalf("AddMerge r1 error: %v", err)
	}
	if err := sh.AddMerge(r2); !errors.Is(err, ErrMergeOverlap) {
		t.Fatalf("expected ErrMergeOverlap, got %v", err)
	}
	if m, ok := sh.FindMerge(coord.CellRef{Row: 1, Col: 1}); !ok || m != r1 {
		t.Errorf("FindMerge(B2) = %+v, %v; want %+v", m, ok, r1)
	}

	sh.SetColWidth(0, 180)
	if sh.ColWidth(0) != 180 {
		t.Errorf("ColWidth(0) = %v, want 180", sh.ColWidth(0))
	}
	sh.SetColWidth(0, DefaultColWidth)
	if len(sh.ColMeta) != 0 {
		t.Errorf("expected ColMeta cleanup when reset to default, got %+v", sh.ColMeta)
	}
}
