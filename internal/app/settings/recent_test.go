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
	a, b, c := filepath.Join(dir, "Альфа.xlsx"), filepath.Join(dir, "Бета.xlsx"), filepath.Join(dir, "Гамма.xlsx")
	for i, p := range []string{a, b, c, a} { // reopening Альфа moves it to the top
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
	if err := r.Touch(filepath.Join(dir, "Дельта.xlsx"), 3, t0); err != nil {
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
