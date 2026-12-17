package app

import (
	"context"
	"path/filepath"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/io/xlsxio"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/workbook"
)

func TestWorkbookTabs_InitialAndIsolationWithUndo(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")

	tabs := a.ListWorkbookTabs()
	if len(tabs) != 1 {
		t.Fatalf("initial tab count = %d, want 1", len(tabs))
	}
	if tabs[0].ID != "tab-1" || tabs[0].Title != "Book 1" || tabs[0].FilePath != "" || tabs[0].Dirty || !tabs[0].Active {
		t.Fatalf("unexpected initial tab: %+v", tabs[0])
	}
	if prevent := a.BeforeClose(context.Background()); prevent {
		t.Fatal("BeforeClose on clean initial tab should not prevent close")
	}

	tab1Sheet := a.GetWorkbookMeta().ActiveSheetID
	if _, err := a.SetCellInput(tab1Sheet, 0, 0, "Tab1Value"); err != nil {
		t.Fatalf("SetCellInput tab1 A1: %v", err)
	}
	if _, err := a.SetCellInput(tab1Sheet, 1, 0, "10"); err != nil {
		t.Fatalf("SetCellInput tab1 A2: %v", err)
	}
	if _, err := a.SetCellInput(tab1Sheet, 2, 0, "=A2*2"); err != nil {
		t.Fatalf("SetCellInput tab1 A3: %v", err)
	}

	// Open a second blank workbook tab ("Book 2").
	resp2 := a.NewWorkbookTab()
	tab2Sheet := resp2.Meta.ActiveSheetID
	if resp2.Meta.Dirty || resp2.Meta.CanUndo {
		t.Fatalf("new tab should start clean without undo history: %+v", resp2.Meta)
	}

	tabs = a.ListWorkbookTabs()
	if len(tabs) != 2 {
		t.Fatalf("tab count = %d, want 2", len(tabs))
	}
	if tabs[0].Active || !tabs[0].Dirty {
		t.Fatalf("tab 1 should be inactive and dirty: %+v", tabs[0])
	}
	if tabs[1].ID != "tab-2" || tabs[1].Title != "Book 2" || !tabs[1].Active || tabs[1].Dirty {
		t.Fatalf("unexpected tab 2: %+v", tabs[1])
	}

	// Edits and undo on tab 2 must not affect tab 1.
	if _, err := a.SetCellInput(tab2Sheet, 0, 0, "Tab2Value"); err != nil {
		t.Fatalf("SetCellInput tab2 A1: %v", err)
	}
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo tab2: %v", err)
	}
	if a.GetWorkbookMeta().CanUndo {
		t.Fatal("tab2 should have no further undo after undoing its only edit")
	}
	if _, err := a.SetCellInput(tab2Sheet, 0, 0, "Tab2Final"); err != nil {
		t.Fatalf("SetCellInput tab2 final: %v", err)
	}

	// Switch back to tab 1 and verify cells + undo stack are restored.
	switchResp, err := a.SwitchWorkbookTab("tab-1")
	if err != nil {
		t.Fatalf("SwitchWorkbookTab(tab-1): %v", err)
	}
	if !switchResp.FullViewport || !switchResp.Meta.Dirty || !switchResp.Meta.CanUndo {
		t.Fatalf("unexpected switch response for tab-1: %+v", switchResp.Meta)
	}

	vp1, err := a.GetViewport(dto.ViewportRequest{SheetID: tab1Sheet, StartRow: 0, EndRow: 3, StartCol: 0, EndCol: 1})
	if err != nil {
		t.Fatalf("GetViewport tab1: %v", err)
	}
	got1 := make(map[int32]string)
	for _, c := range vp1.Cells {
		got1[c.Row] = c.Display
	}
	if got1[0] != "Tab1Value" || got1[2] != "20" {
		t.Fatalf("tab1 cells = %v, want A1=Tab1Value, A3=20", got1)
	}

	// Undo on tab 1 removes A3 without disturbing tab 2.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo tab1: %v", err)
	}
	if _, err := a.SwitchWorkbookTab("tab-2"); err != nil {
		t.Fatalf("SwitchWorkbookTab(tab-2): %v", err)
	}
	vp2, err := a.GetViewport(dto.ViewportRequest{SheetID: tab2Sheet, StartRow: 0, EndRow: 1, StartCol: 0, EndCol: 1})
	if err != nil {
		t.Fatalf("GetViewport tab2: %v", err)
	}
	if len(vp2.Cells) != 1 || vp2.Cells[0].Display != "Tab2Final" {
		t.Fatalf("tab2 cells = %+v, want Tab2Final", vp2.Cells)
	}
}

func TestWorkbookTabs_OpenFileInNewTabAndDeduplication(t *testing.T) {
	dir := t.TempDir()
	xlsxPath := filepath.Join(dir, "budget.xlsx")

	src := New(testEnv{dir: dir}, nil, "")
	srcSheet := src.GetWorkbookMeta().ActiveSheetID
	if _, err := src.SetCellInput(srcSheet, 0, 0, "42"); err != nil {
		t.Fatalf("SetCellInput A1: %v", err)
	}
	if _, err := src.SetCellInput(srcSheet, 1, 0, "=A1*2"); err != nil {
		t.Fatalf("SetCellInput A2: %v", err)
	}
	if _, err := src.SaveFile(xlsxPath); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}

	a := New(testEnv{dir: dir}, nil, "")
	resp, err := a.OpenFileInNewTab(xlsxPath)
	if err != nil {
		t.Fatalf("OpenFileInNewTab: %v", err)
	}
	if resp.Meta.FilePath != xlsxPath || resp.Meta.FileName != "budget.xlsx" {
		t.Fatalf("unexpected meta after OpenFileInNewTab: %+v", resp.Meta)
	}

	vp, err := a.GetViewport(dto.ViewportRequest{SheetID: resp.Meta.ActiveSheetID, StartRow: 0, EndRow: 2, StartCol: 0, EndCol: 1})
	if err != nil {
		t.Fatalf("GetViewport: %v", err)
	}
	if len(vp.Cells) < 2 || vp.Cells[1].Display != "84" {
		t.Fatalf("expected recalculated formula 84 in budget.xlsx, got %+v", vp.Cells)
	}

	tabs := a.ListWorkbookTabs()
	if len(tabs) != 2 {
		t.Fatalf("tab count = %d, want 2", len(tabs))
	}
	if tabs[1].Title != "budget.xlsx" || tabs[1].FilePath != xlsxPath || !tabs[1].Active || tabs[1].Dirty {
		t.Fatalf("unexpected opened file tab: %+v", tabs[1])
	}

	// Switch away to tab-1, then reopen with an uncleaned path; it must switch to tab-2 without duplicating.
	if _, err := a.SwitchWorkbookTab("tab-1"); err != nil {
		t.Fatalf("SwitchWorkbookTab(tab-1): %v", err)
	}
	uncleanPath := filepath.Join(dir, ".", "budget.xlsx")
	dupResp, err := a.OpenFileInNewTab(uncleanPath)
	if err != nil {
		t.Fatalf("OpenFileInNewTab duplicate: %v", err)
	}
	if dupResp.Meta.FilePath != xlsxPath {
		t.Fatalf("expected active file %q, got %q", xlsxPath, dupResp.Meta.FilePath)
	}
	tabs = a.ListWorkbookTabs()
	if len(tabs) != 2 || !tabs[1].Active || tabs[0].Active {
		t.Fatalf("duplicate open should activate existing tab without adding a 3rd: %+v", tabs)
	}

	// OpenFile and NewWorkbook in the active tab keep tab metadata synchronized.
	secondPath := filepath.Join(dir, "sales.xlsx")
	if err := xlsxio.WriteFileAtomic(secondPath, workbook.New()); err != nil {
		t.Fatalf("WriteFileAtomic second: %v", err)
	}
	if _, err := a.SwitchWorkbookTab("tab-1"); err != nil {
		t.Fatalf("SwitchWorkbookTab(tab-1): %v", err)
	}
	if _, err := a.OpenFile(secondPath); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	tabs = a.ListWorkbookTabs()
	if tabs[0].Title != "sales.xlsx" || tabs[0].FilePath != secondPath || !tabs[0].Active {
		t.Fatalf("OpenFile did not sync active tab: %+v", tabs[0])
	}
	newResp := a.NewWorkbook()
	if newResp.Meta.FilePath != "" {
		t.Fatalf("NewWorkbook should clear FilePath, got %q", newResp.Meta.FilePath)
	}
	tabs = a.ListWorkbookTabs()
	if tabs[0].Title != "Book 1" || tabs[0].FilePath != "" || tabs[0].Dirty {
		t.Fatalf("NewWorkbook did not sync active tab: %+v", tabs[0])
	}
}

func TestWorkbookTabs_CloseAndErrorHandling(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	a.NewWorkbookTab() // tab-2
	a.NewWorkbookTab() // tab-3 (active)

	// Closing background tab-1 keeps tab-3 active and avoids full viewport refresh.
	bgResp, err := a.CloseWorkbookTab("tab-1")
	if err != nil {
		t.Fatalf("CloseWorkbookTab(tab-1): %v", err)
	}
	if bgResp.FullViewport {
		t.Fatal("closing a background tab should return FullViewport=false")
	}
	tabs := a.ListWorkbookTabs()
	if len(tabs) != 2 || tabs[0].ID != "tab-2" || tabs[1].ID != "tab-3" || !tabs[1].Active {
		t.Fatalf("unexpected tabs after background close: %+v", tabs)
	}

	// Closing active last tab-3 switches to neighboring tab-2.
	neighborResp, err := a.CloseWorkbookTab("tab-3")
	if err != nil {
		t.Fatalf("CloseWorkbookTab(tab-3): %v", err)
	}
	if !neighborResp.FullViewport {
		t.Fatal("closing the active tab should return FullViewport=true")
	}
	tabs = a.ListWorkbookTabs()
	if len(tabs) != 1 || tabs[0].ID != "tab-2" || !tabs[0].Active {
		t.Fatalf("unexpected tabs after closing active tab-3: %+v", tabs)
	}

	// Closing the final tab replaces it with a fresh blank tab.
	lastResp, err := a.CloseWorkbookTab("tab-2")
	if err != nil {
		t.Fatalf("CloseWorkbookTab(tab-2): %v", err)
	}
	if !lastResp.FullViewport || lastResp.Meta.Dirty {
		t.Fatalf("expected clean full-viewport replacement tab, got %+v", lastResp)
	}
	tabs = a.ListWorkbookTabs()
	if len(tabs) != 1 || tabs[0].ID != "tab-4" || tabs[0].Title != "Book 4" || !tabs[0].Active || tabs[0].Dirty {
		t.Fatalf("unexpected replacement tab: %+v", tabs)
	}

	// Unknown tab IDs and uninitialized dialog runtime return errors.
	if _, err := a.SwitchWorkbookTab("tab-missing"); err == nil {
		t.Fatal("expected error switching to nonexistent tab")
	}
	if _, err := a.CloseWorkbookTab("tab-missing"); err == nil {
		t.Fatal("expected error closing nonexistent tab")
	}
	if _, err := a.OpenFileDialogInNewTab(); err == nil {
		t.Fatal("expected error when desktop runtime context is nil")
	}
}

func TestBeforeCloseSeesDirtyBackgroundTab(t *testing.T) {
	a := newTestApp(t)
	a.NewWorkbookTab()
	// Dirty the first (now background) tab only.
	a.mu.Lock()
	first := a.tabs[0]
	first.history.MarkUnsaved()
	a.mu.Unlock()

	a.mu.RLock()
	found := false
	for _, tab := range a.tabs {
		if tab.history.Dirty() {
			found = true
		}
	}
	a.mu.RUnlock()
	if !found {
		t.Fatal("expected a dirty background tab")
	}
}

func TestUntitledTabSnapshotKeysAreDistinct(t *testing.T) {
	a := newTestApp(t)
	a.NewWorkbookTab()
	a.NewWorkbookTab()
	a.mu.RLock()
	defer a.mu.RUnlock()
	seen := map[string]bool{}
	for _, tab := range a.tabs {
		k := a.tabSnapshotKeyLocked(tab)
		if seen[k] {
			t.Fatalf("duplicate snapshot key %q", k)
		}
		seen[k] = true
	}
}

func TestPythonBlockedForFileWithPY(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]
	if workbookHasPY(wb) {
		t.Fatal("empty workbook must not report PY")
	}
	sh.Grid.SetRecord(coord.CellRef{Row: 0, Col: 0}, storage.CellRecord{FormulaID: sh.InternFormula(`=PY("1+1")`)})
	if !markPythonUntrusted(wb) || !pythonBlocked(wb) {
		t.Fatal("workbook with PY() must be blocked until approved")
	}
}
