package app

import (
	"os"
	"path/filepath"
	"testing"

	"opengrid/internal/core/coord"
)

func TestVersionHistorySaveRestoreCompare(t *testing.T) {
	dir := t.TempDir()
	a := New(testEnv{dir: dir}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	path := filepath.Join(dir, "zz_versions.xlsx")
	if _, err := a.SetCellInput(sid, 0, 0, "Альфа"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	// Saving again without changes keeps one version.
	if _, err := a.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	if v, _ := a.ListVersions(); len(v) != 1 {
		t.Fatalf("versions after identical saves: %d", len(v))
	}
	if _, err := a.SetCellInput(sid, 0, 0, "Бета"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 1, 0, "42"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	list, err := a.ListVersions()
	if err != nil || len(list) != 2 {
		t.Fatalf("versions %+v err %v", list, err)
	}
	oldest := list[1].ID

	diffs, err := a.CompareWithVersion(oldest)
	if err != nil {
		t.Fatal(err)
	}
	if len(diffs) != 2 || diffs[0].Addr != "A1" || diffs[0].Old != "Альфа" || diffs[0].New != "Бета" || diffs[1].Addr != "A2" || diffs[1].New != "42" {
		t.Fatalf("diffs %+v", diffs)
	}

	if _, err := a.RestoreVersion(oldest); err != nil {
		t.Fatal(err)
	}
	if !a.history.Dirty() || a.wb.FilePath != path {
		t.Fatalf("restored: dirty=%v path=%q", a.history.Dirty(), a.wb.FilePath)
	}
	if got := a.wb.ActiveSheet().RawInputAt(coord.CellRef{}); got != "Альфа" {
		t.Fatalf("restored A1 %q", got)
	}
	// The file on disk is untouched until the user saves.
	b := New(testEnv{dir: t.TempDir()}, nil, "")
	if _, err := b.OpenFile(path); err != nil {
		t.Fatal(err)
	}
	if got := b.wb.ActiveSheet().RawInputAt(coord.CellRef{}); got != "Бета" {
		t.Fatalf("file on disk A1 %q", got)
	}

	if _, err := a.RestoreVersion("../settings.json"); err == nil {
		t.Fatal("path traversal must be rejected")
	}
	// History can be switched off.
	s := a.GetSettings()
	s.KeepVersions = 0
	if _, err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "versions"))
	if len(entries) != 1 {
		t.Fatalf("version dirs %d", len(entries))
	}
}
