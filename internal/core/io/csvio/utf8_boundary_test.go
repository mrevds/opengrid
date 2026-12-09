package csvio

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func TestCSVUTF8SplitAcross4096ByteBoundary(t *testing.T) {
	// Place a 2-byte Cyrillic UTF-8 character ('П' = 0xD0 0x9F) directly across
	// byte indices 4095 and 4096 so Peek(4096) cuts the character in half.
	var buf bytes.Buffer
	buf.WriteString("A,B\n")
	// Pad with ASCII until exact length 4095.
	padLen := 4095 - buf.Len()
	buf.WriteString(strings.Repeat("a", padLen-2))
	buf.WriteString(",\n")
	if buf.Len() != 4095 {
		t.Fatalf("unexpected prefix len %d", buf.Len())
	}
	buf.WriteString("Привет,Мир\n")

	wb, err := Read(bytes.NewReader(buf.Bytes()), ReadOptions{})
	if err != nil {
		t.Fatalf("Read UTF-8 split boundary failed: %v", err)
	}
	sh := wb.ActiveSheet()
	gotA := sh.ValueAt(coord.CellRef{Row: 2, Col: 0})
	gotB := sh.ValueAt(coord.CellRef{Row: 2, Col: 1})
	if gotA != value.String("Привет") {
		t.Fatalf("A3 = %+v, want %q (UTF-8 misclassified as CP1251!)", gotA, "Привет")
	}
	if gotB != value.String("Мир") {
		t.Fatalf("B3 = %+v, want %q", gotB, "Мир")
	}
}

func TestCSVWriteFileAtomicWithBOMAndPerms(t *testing.T) {
	wb, err := Read(strings.NewReader("Товар;Цена\nХлеб;45\n"), ReadOptions{})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	outPath := filepath.Join(t.TempDir(), "export.csv")
	if err := WriteFileAtomic(outPath, wb.ActiveSheet(), ';', true); err != nil {
		t.Fatalf("WriteFileAtomic failed: %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if !bytes.HasPrefix(raw, utf8BOMBytes) {
		t.Fatalf("expected UTF-8 BOM prefix, got %x", raw[:min(4, len(raw))])
	}
	info, err := os.Stat(outPath)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if info.Mode().Perm()&0o044 == 0 {
		t.Fatalf("expected group/world readable CSV perms, got %o", info.Mode().Perm())
	}
}
