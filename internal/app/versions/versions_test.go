package versions

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeZip(t *testing.T, path string, parts map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for n, body := range parts {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
}

func TestStoreDedupesTrimsAndGuardsIDs(t *testing.T) {
	dir := t.TempDir()
	st := Store{Root: filepath.Join(dir, "v"), Keep: 2}
	doc := filepath.Join(dir, "zz_doc.xlsx")
	base := time.Date(2026, 12, 11, 10, 0, 0, 0, time.Local)

	writeZip(t, doc, map[string]string{"xl/sheet1.xml": "Альфа", "docProps/core.xml": "10:00:00"})
	if err := st.Add(doc, base); err != nil {
		t.Fatal(err)
	}
	// Only the save time changed: no new version.
	writeZip(t, doc, map[string]string{"xl/sheet1.xml": "Альфа", "docProps/core.xml": "10:00:07"})
	if err := st.Add(doc, base.Add(7*time.Second)); err != nil {
		t.Fatal(err)
	}
	if l, _ := st.List(doc); len(l) != 1 {
		t.Fatalf("versions %d, want 1", len(l))
	}
	for i, body := range []string{"Бета", "Гамма"} {
		writeZip(t, doc, map[string]string{"xl/sheet1.xml": body})
		if err := st.Add(doc, base.Add(time.Duration(i+1)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	l, _ := st.List(doc)
	if len(l) != 2 || !l[0].SavedAt.Equal(base.Add(2*time.Minute)) {
		t.Fatalf("after trim %+v", l)
	}
	if _, err := st.PathOf(doc, l[0].ID); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "../x.xlsx", "meta.json", ".hidden"} {
		if _, err := st.PathOf(doc, bad); err == nil {
			t.Fatalf("id %q accepted", bad)
		}
	}
}
