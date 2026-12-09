package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"opengrid/internal/platform"
)

type testEnv struct {
	dir string
}

func (e testEnv) ConfigDir() (string, error)            { return e.dir, nil }
func (e testEnv) CacheDir() (string, error)             { return e.dir, nil }
func (e testEnv) DataDir() (string, error)              { return e.dir, nil }
func (e testEnv) AutoSaveDir() (string, error)          { return e.dir, nil }
func (e testEnv) PrimaryModifier() platform.ModifierKey { return platform.ModifierCtrl }
func (e testEnv) DisplayServer() string                 { return "test" }
func (e testEnv) OpenURL(string) error                  { return nil }
func (e testEnv) Info() (platform.Info, error)          { return platform.Info{AutoSaveDir: e.dir}, nil }

func TestSaveMultiSheetCSVPreservesDirtyAndFilePath(t *testing.T) {
	dir := t.TempDir()
	a := New(testEnv{dir: dir}, nil, "")
	sid1 := a.GetWorkbookMeta().ActiveSheetID
	_, _ = a.SetCellInput(sid1, 0, 0, "Лист1Данные")
	if _, err := a.AddSheet("Лист2"); err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	if !a.GetWorkbookMeta().Dirty {
		t.Fatal("expected dirty workbook before CSV export")
	}

	csvPath := filepath.Join(dir, "export.csv")
	if _, err := a.SaveFile(csvPath); err != nil {
		t.Fatalf("SaveFile csv: %v", err)
	}

	meta := a.GetWorkbookMeta()
	if !meta.Dirty {
		t.Fatal("exporting 1 sheet of a multi-sheet workbook to CSV must keep Dirty=true")
	}
	if meta.FilePath == csvPath {
		t.Fatalf("exporting 1 sheet of a multi-sheet workbook to CSV must not overwrite FilePath with %q", csvPath)
	}

	raw, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatalf("ReadFile csv: %v", err)
	}
	if !bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("expected UTF-8 BOM in exported CSV")
	}
}

func TestSaveAsClearsUntitledRecoverySnapshot(t *testing.T) {
	dir := t.TempDir()
	a := New(testEnv{dir: dir}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	_, _ = a.SetCellInput(sid, 0, 0, "Draft")

	// Simulate autosave creating an untitled recovery snapshot.
	snapPath, err := a.autosave.SaveSnapshot("", a.wb)
	if err != nil {
		t.Fatalf("SaveSnapshot untitled: %v", err)
	}
	if _, err := os.Stat(snapPath); err != nil {
		t.Fatalf("expected untitled snapshot to exist: %v", err)
	}

	// Save As .xlsx should clean up the untitled snapshot.
	outPath := filepath.Join(dir, "saved.xlsx")
	if _, err := a.SaveFile(outPath); err != nil {
		t.Fatalf("SaveFile xlsx: %v", err)
	}
	if _, err := os.Stat(snapPath); !os.IsNotExist(err) {
		t.Fatalf("expected untitled snapshot %q to be cleared after Save As, stat err=%v", snapPath, err)
	}
}
