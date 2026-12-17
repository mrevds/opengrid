package settings

import (
	"path/filepath"
	"testing"
	"time"
)

func TestRecentOrderLimitAndRemove(t *testing.T) {
	dir := t.TempDir()
	r := NewRecent(env{dir: dir})
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a, b, c := filepath.Join(dir, "Alpha.xlsx"), filepath.Join(dir, "Beta.xlsx"), filepath.Join(dir, "Gamma.xlsx")
	for i, p := range []string{a, b, c, a} { // reopening Alpha moves it to the top
		if err := r.Touch(p, 3, t0.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	got := r.List()
	if len(got) != 3 || got[0].Path != a || got[1].Path != c || got[2].Path != b {
		t.Fatalf("order = %+v", got)
	}
	if !got[0].OpenedAt.Equal(t0.Add(3 * time.Hour)) {
		t.Fatalf("time of reopened entry = %v", got[0].OpenedAt)
	}
	if err := r.Touch(filepath.Join(dir, "Delta.xlsx"), 3, t0); err != nil {
		t.Fatal(err)
	}
	if got := r.List(); len(got) != 3 || got[2].Path != c {
		t.Fatalf("limit must drop the oldest: %+v", got)
	}
	if err := r.Remove(a); err != nil {
		t.Fatal(err)
	}
	if got := r.List(); len(got) != 2 || got[0].Path == a {
		t.Fatalf("after remove: %+v", got)
	}
	if err := r.Trim(0); err != nil {
		t.Fatal(err)
	}
	if got := r.List(); len(got) != 0 {
		t.Fatalf("after clear: %+v", got)
	}
}

func TestRecentPinnedStayOnTopAndSurviveClear(t *testing.T) {
	dir := t.TempDir()
	r := NewRecent(env{dir: dir})
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a, b, c := filepath.Join(dir, "Alpha.xlsx"), filepath.Join(dir, "Beta.xlsx"), filepath.Join(dir, "Gamma.xlsx")
	for i, p := range []string{a, b} {
		if err := r.Touch(p, 2, t0.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.SetPinned(a, true); err != nil {
		t.Fatal(err)
	}
	// A new file with limit 1: the pinned one is kept on top and not counted.
	if err := r.Touch(c, 1, t0.Add(5*time.Hour)); err != nil {
		t.Fatal(err)
	}
	got := r.List()
	if len(got) != 2 || got[0].Path != a || !got[0].Pinned || got[1].Path != c {
		t.Fatalf("list %+v", got)
	}
	// Reopening keeps the pin.
	if err := r.Touch(a, 1, t0.Add(6*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := r.List(); !got[0].Pinned {
		t.Fatal("touch dropped the pin")
	}
	if err := r.Trim(0); err != nil {
		t.Fatal(err)
	}
	if got := r.List(); len(got) != 1 || got[0].Path != a {
		t.Fatalf("clear must keep pinned: %+v", got)
	}
	if err := r.SetPinned(filepath.Join(dir, "missing.xlsx"), true); err == nil {
		t.Fatal("pinning an unknown file must fail")
	}
}
