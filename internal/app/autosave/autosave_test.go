package autosave

import (
	"os"
	"path/filepath"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
	"opengrid/internal/platform"
)

type stubEnv struct {
	dir string
}

func (e stubEnv) ConfigDir() (string, error)   { return e.dir, nil }
func (e stubEnv) CacheDir() (string, error)    { return e.dir, nil }
func (e stubEnv) DataDir() (string, error)     { return e.dir, nil }
func (e stubEnv) AutoSaveDir() (string, error) { return e.dir, nil }
func (e stubEnv) PrimaryModifier() platform.ModifierKey {
	return platform.ModifierCtrl
}
func (e stubEnv) DisplayServer() string        { return "test" }
func (e stubEnv) OpenURL(string) error         { return nil }
func (e stubEnv) Info() (platform.Info, error) { return platform.Info{AutoSaveDir: e.dir}, nil }

func TestAutosaveCyrillicPathsDoNotCollide(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(stubEnv{dir: dir})

	wb1 := workbook.New()
	wb1.ActiveSheet().Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Report"))
	wb2 := workbook.New()
	wb2.ActiveSheet().Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Budget"))

	// Identical length Cyrillic names in the same folder previously collapsed to "_____.xlsx".
	path1, err := mgr.SaveSnapshot("/docs/Report1.xlsx", wb1)
	if err != nil {
		t.Fatalf("SaveSnapshot 1: %v", err)
	}
	path2, err := mgr.SaveSnapshot("/docs/Budget.xlsx", wb2)
	if err != nil {
		t.Fatalf("SaveSnapshot 2: %v", err)
	}
	if path1 == path2 {
		t.Fatalf("Cyrillic snapshot collision: both mapped to %q", path1)
	}

	pending, err := mgr.PendingSnapshots()
	if err != nil {
		t.Fatalf("PendingSnapshots: %v", err)
	}
	if len(pending) != 2 {
		t.Fatalf("expected 2 distinct snapshots, got %d (%v)", len(pending), pending)
	}

	// Verify SaveSnapshotBytes + ClearSnapshot.
	pBytes, err := mgr.SaveSnapshotBytes("", []byte("dummy"))
	if err != nil {
		t.Fatalf("SaveSnapshotBytes: %v", err)
	}
	if filepath.Base(pBytes) != "untitled"+recoveryExt {
		t.Fatalf("unexpected untitled snapshot path %q", pBytes)
	}
	if err := mgr.ClearSnapshot(""); err != nil {
		t.Fatalf("ClearSnapshot untitled: %v", err)
	}
	if _, err := os.Stat(pBytes); !os.IsNotExist(err) {
		t.Fatalf("expected untitled snapshot to be deleted, stat err=%v", err)
	}
}
