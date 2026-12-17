package xlsxio

import (
	"path/filepath"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// TestStreamWriterLargeSheet exercises the StreamWriter fast path used for data dumps beyond
// 50,000 cells and verifies the whole sheet survives the round-trip.
func TestStreamWriterLargeSheet(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 500k-row stream writer test in -short mode")
	}
	const rows = 500_000
	wb := workbook.New()
	sh := wb.Sheets[0]
	for r := int32(0); r < rows; r++ {
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 0}, value.Number(float64(r)))
	}

	path := filepath.Join(t.TempDir(), "stream-500k.xlsx")
	if err := WriteFileAtomic(path, wb); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}

	got, err := ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	gsh := got.Sheets[0]
	if n := gsh.Grid.Count(); n != rows {
		t.Fatalf("cell count after round-trip = %d, want %d", n, rows)
	}
	if v := gsh.ValueAt(coord.CellRef{Row: 0, Col: 0}).Num; v != 0 {
		t.Fatalf("first row value = %v, want 0", v)
	}
	last := gsh.ValueAt(coord.CellRef{Row: rows - 1, Col: 0}).Num
	if last != float64(rows-1) {
		t.Fatalf("last row value = %v, want %v", last, rows-1)
	}
}
