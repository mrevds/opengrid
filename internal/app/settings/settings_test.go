package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"opengrid/internal/platform"
)

type env struct {
	platform.Environment
	dir string
}

func (e env) ConfigDir() (string, error) { return e.dir, nil }

func TestLoadMissingFileGivesDefaults(t *testing.T) {
	got, err := NewStore(env{dir: t.TempDir()}).Load()
	if err != nil || !reflect.DeepEqual(got, Defaults()) {
		t.Fatalf("Load() = %+v, %v; want defaults", got, err)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	st := NewStore(env{dir: t.TempDir()})
	in := Defaults()
	in.UserName, in.NewSheetCount, in.EnterMove, in.AutoSave, in.AutoSaveMinutes = "  Alpha  ", 3, EnterRight, false, 5
	in.Theme, in.Palette, in.FontFamily, in.FontSize = ThemeDark, "teal", "Arial", 10
	in.ManualCalc, in.Iterative, in.MaxIterations, in.MaxChange = true, true, 50, 0.01
	in.ShowGridlines, in.DefaultZoom, in.RecentLimit, in.DefaultFolder = false, 125, 5, t.TempDir()
	saved, err := st.Save(in)
	if err != nil {
		t.Fatal(err)
	}
	if saved.UserName != "Alpha" {
		t.Fatalf("name must be trimmed, got %q", saved.UserName)
	}
	got, err := st.Load()
	if err != nil || !reflect.DeepEqual(got, saved) {
		t.Fatalf("Load() = %+v, %v; want %+v", got, err, saved)
	}
}

func TestSaveRejectsBadValues(t *testing.T) {
	st := NewStore(env{dir: t.TempDir()})
	bad := []func(*Settings){
		func(s *Settings) { s.NewSheetCount = 0 },
		func(s *Settings) { s.NewSheetCount = 256 },
		func(s *Settings) { s.EnterMove = "diagonal" },
		func(s *Settings) { s.AutoSaveMinutes = 61 },
		func(s *Settings) { s.Theme = "pink" },
		func(s *Settings) { s.Palette = "neon" },
		func(s *Settings) { s.FontFamily = "  " },
		func(s *Settings) { s.FontSize = 5 },
		func(s *Settings) { s.MaxIterations = 0 },
		func(s *Settings) { s.MaxChange = 0 },
		func(s *Settings) { s.DefaultZoom = 300 },
		func(s *Settings) { s.RecentLimit = 51 },
		func(s *Settings) { s.DefaultFolder = "/zz-no-such-folder" },
	}
	for i, mutate := range bad {
		s := Defaults()
		mutate(&s)
		if _, err := st.Save(s); err == nil {
			t.Errorf("case %d: Save(%+v) must fail", i, s)
		}
	}
}

func TestLoadRepairsHandEditedFile(t *testing.T) {
	dir := t.TempDir()
	// Missing fields keep defaults; out-of-range ones are replaced.
	raw := `{"userName":"Beta","newSheetCount":999,"enterMove":"sideways","theme":"pink","defaultFolder":"/zz-no-such-folder"}`
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := NewStore(env{dir: dir}).Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Defaults()
	want.UserName = "Beta"
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Load() = %+v, want %+v", got, want)
	}
}

func TestLoadBrokenFileReportsError(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := NewStore(env{dir: dir}).Load()
	if err == nil || !reflect.DeepEqual(got, Defaults()) {
		t.Fatalf("Load() = %+v, %v; want defaults and an error", got, err)
	}
}
