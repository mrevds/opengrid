package app

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/app/settings"
	"opengrid/internal/core/coord"
)

func TestSettingsApplyToNewWorkbookAndSavedFile(t *testing.T) {
	dir := t.TempDir()
	a := New(testEnv{dir: dir}, nil, "")
	if n := len(a.GetWorkbookMeta().Sheets); n != 1 {
		t.Fatalf("default new workbook has %d sheets, want 1", n)
	}
	s := a.GetSettings()
	s.UserName = " Альфа Бета "
	s.NewSheetCount = 3
	saved, err := a.SaveSettings(s)
	if err != nil {
		t.Fatal(err)
	}
	if saved.UserName != "Альфа Бета" {
		t.Fatalf("saved name %q", saved.UserName)
	}
	if _, err := a.SaveSettings(settings.Settings{NewSheetCount: 0}); err == nil {
		t.Fatal("invalid settings must be rejected")
	}
	if a.GetSettings() != saved {
		t.Fatal("rejected settings must not replace the current ones")
	}

	// Settings survive a restart.
	if got := New(testEnv{dir: dir}, nil, "").GetSettings(); got != saved {
		t.Fatalf("reloaded settings %+v, want %+v", got, saved)
	}

	a.NewWorkbook()
	meta := a.GetWorkbookMeta()
	if len(meta.Sheets) != 3 {
		t.Fatalf("new workbook has %d sheets, want 3", len(meta.Sheets))
	}
	if _, err := a.SetComment(meta.ActiveSheetID, 0, 0, "Проверить"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "zz_author.xlsx")
	if _, err := a.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	props, err := f.GetDocProps()
	if err != nil {
		t.Fatal(err)
	}
	if props.Creator != "Альфа Бета" || props.LastModifiedBy != "Альфа Бета" {
		t.Fatalf("doc props creator=%q lastModifiedBy=%q", props.Creator, props.LastModifiedBy)
	}
	comments, err := f.GetComments(f.GetSheetName(0))
	if err != nil || len(comments) != 1 || comments[0].Author != "Альфа Бета" {
		t.Fatalf("comments = %+v, %v", comments, err)
	}

	// Another user re-saves: the original creator stays, the last editor changes.
	b := New(testEnv{dir: t.TempDir()}, nil, "")
	if _, err := b.OpenFile(path); err != nil {
		t.Fatal(err)
	}
	s2 := b.GetSettings()
	s2.UserName = "Гамма"
	if _, err := b.SaveSettings(s2); err != nil {
		t.Fatal(err)
	}
	if _, err := b.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	f2, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f2.Close() }()
	p2, _ := f2.GetDocProps()
	if p2.Creator != "Альфа Бета" || p2.LastModifiedBy != "Гамма" {
		t.Fatalf("after re-save creator=%q lastModifiedBy=%q", p2.Creator, p2.LastModifiedBy)
	}
}

func TestAboutNamesTheDeveloper(t *testing.T) {
	ab := New(testEnv{dir: t.TempDir()}, nil, "").GetAbout()
	if ab.Developer != "mrevds" || ab.RepoURL != "https://github.com/mrevds/opengrid" || ab.Version == "" {
		t.Fatalf("about = %+v", ab)
	}
}

func TestSettingsCalcRecentAndInfo(t *testing.T) {
	dir := t.TempDir()
	a := New(testEnv{dir: dir}, nil, "")
	s := a.GetSettings()
	s.ManualCalc = true
	s.FontFamily, s.FontSize = "Arial", 10
	s.RecentLimit = 2
	if _, err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if a.GetWorkbookMeta().AutoRecalc {
		t.Fatal("manual calculation must apply to the open workbook")
	}
	sid := a.GetWorkbookMeta().ActiveSheetID
	if _, err := a.SetCellInput(sid, 0, 0, "2"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 0, 1, "=A1*10"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 0, 0, "3"); err != nil {
		t.Fatal(err)
	}
	if raw := a.wb.ActiveSheet().ValueAt(cellRef(0, 1)); raw.Num != 20 {
		t.Fatalf("manual mode: B1 = %v, want stale 20", raw.Num)
	}
	s.ManualCalc = false
	if _, err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if raw := a.wb.ActiveSheet().ValueAt(cellRef(0, 1)); raw.Num != 30 {
		t.Fatalf("back to automatic must recalculate: B1 = %v, want 30", raw.Num)
	}

	// New workbook takes the default font; meta exposes it to the grid.
	a.NewWorkbook()
	if m := a.GetWorkbookMeta(); m.DefaultFontFamily != "Arial" || m.DefaultFontSize != 10 {
		t.Fatalf("new workbook font = %q %v", m.DefaultFontFamily, m.DefaultFontSize)
	}

	// Saving and opening record recent files, newest first, at most RecentLimit.
	for _, name := range []string{"zz_Альфа.xlsx", "zz_Бета.xlsx", "zz_Гамма.xlsx"} {
		if _, err := a.SaveFile(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	rec := a.ListRecentFiles()
	if len(rec) != 2 || rec[0].Name != "zz_Гамма.xlsx" || rec[1].Name != "zz_Бета.xlsx" || rec[0].Missing {
		t.Fatalf("recent = %+v", rec)
	}
	if _, err := a.OpenFile(filepath.Join(dir, "zz_Альфа.xlsx")); err != nil {
		t.Fatal(err)
	}
	if rec := a.ListRecentFiles(); rec[0].Name != "zz_Альфа.xlsx" {
		t.Fatalf("opened file must go first: %+v", rec)
	}
	if m := a.GetWorkbookMeta(); m.DefaultFontFamily != "Arial" || m.DefaultFontSize != 10 {
		t.Fatalf("font after reopen = %q %v", m.DefaultFontFamily, m.DefaultFontSize)
	}

	info := a.GetWorkbookInfo()
	if info.Name != "zz_Альфа.xlsx" || info.Sheets != 1 || info.SizeBytes <= 0 || info.ModifiedAt == "" || info.Dirty {
		t.Fatalf("info = %+v", info)
	}
	if err := a.ClearRecentFiles(); err != nil || len(a.ListRecentFiles()) != 0 {
		t.Fatalf("clear: %v %+v", err, a.ListRecentFiles())
	}
}

func cellRef(row, col int32) coord.CellRef { return coord.CellRef{Row: row, Col: col} }
