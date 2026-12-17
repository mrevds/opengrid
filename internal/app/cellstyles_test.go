package app

import (
	"testing"

	"opengrid/internal/core/style"
)

func TestCustomCellStylesUndoRedoAndDirty(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	if a.GetWorkbookMeta().Dirty {
		t.Fatal("fresh workbook should not be dirty")
	}

	custom := style.Style{
		Font:      style.Font{Bold: true, Color: "#1D4ED8"},
		FillColor: "#EFF6FF",
	}
	if _, err := a.SaveCustomCellStyle("BrandHighlight", "Custom", custom); err != nil {
		t.Fatalf("SaveCustomCellStyle: %v", err)
	}
	if !a.history.Dirty() || !a.GetWorkbookMeta().Dirty {
		t.Fatal("expected Dirty() == true after SaveCustomCellStyle")
	}

	hasStyle := func(name string) bool {
		for _, s := range a.ListCellStyles() {
			if !s.BuiltIn && s.Name == name {
				return true
			}
		}
		return false
	}
	if !hasStyle("BrandHighlight") {
		t.Fatal("expected BrandHighlight in ListCellStyles")
	}

	// Undo removes saved custom style.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo SaveCustomCellStyle: %v", err)
	}
	if hasStyle("BrandHighlight") {
		t.Fatal("expected BrandHighlight removed after Undo")
	}

	// Redo restores it.
	if _, err := a.Redo(); err != nil {
		t.Fatalf("Redo SaveCustomCellStyle: %v", err)
	}
	if !hasStyle("BrandHighlight") {
		t.Fatal("expected BrandHighlight restored after Redo")
	}

	// DeleteCustomCellStyle is also undoable/redoable.
	if _, err := a.DeleteCustomCellStyle("BrandHighlight"); err != nil {
		t.Fatalf("DeleteCustomCellStyle: %v", err)
	}
	if hasStyle("BrandHighlight") {
		t.Fatal("expected BrandHighlight deleted")
	}
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo DeleteCustomCellStyle: %v", err)
	}
	if !hasStyle("BrandHighlight") {
		t.Fatal("expected BrandHighlight restored after Undo of delete")
	}
	if _, err := a.Redo(); err != nil {
		t.Fatalf("Redo DeleteCustomCellStyle: %v", err)
	}
	if hasStyle("BrandHighlight") {
		t.Fatal("expected BrandHighlight removed after Redo of delete")
	}
}
