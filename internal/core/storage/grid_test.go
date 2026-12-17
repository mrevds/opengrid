package storage

import (
	"testing"
	"unsafe"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func TestCellRecordLayout(t *testing.T) {
	if sz := unsafe.Sizeof(CellRecord{}); sz > 24 {
		t.Fatalf("unsafe.Sizeof(CellRecord{}) = %d, want <= 24", sz)
	}
}

func TestSparseGridSetGetClearAndChunkCleanup(t *testing.T) {
	g := NewSparseGrid()

	farCell := coord.CellRef{Row: 1_000_000, Col: 16_000}
	g.SetValue(farCell, value.String("Ubuntu"))
	g.SetValue(coord.CellRef{Row: 0, Col: 0}, value.Number(42.5))

	if g.Count() != 2 || g.ChunkCount() != 2 {
		t.Fatalf("Count=%d ChunkCount=%d, want 2 and 2", g.Count(), g.ChunkCount())
	}
	if got := g.GetValue(farCell); got != value.String("Ubuntu") {
		t.Errorf("GetValue(farCell) = %+v, want Ubuntu", got)
	}

	bounds, ok := g.UsedBounds()
	if !ok {
		t.Fatal("expected non-empty bounds")
	}
	if bounds.Start != (coord.CellRef{Row: 0, Col: 0}) || bounds.End != farCell {
		t.Errorf("unexpected bounds: %+v", bounds)
	}

	// Clearing the far cell should release its chunk completely.
	g.SetRecord(farCell, CellRecord{})
	if g.Count() != 1 || g.ChunkCount() != 1 {
		t.Errorf("after clear: Count=%d ChunkCount=%d, want 1 and 1", g.Count(), g.ChunkCount())
	}
}

func TestSparseGridRangeRectCrossChunk(t *testing.T) {
	g := NewSparseGrid()
	// Populate across a row 64-boundary and col 16-boundary (rows 60..70, cols 14..34).
	for r := int32(60); r <= 70; r++ {
		for c := int32(14); c <= 34; c++ {
			g.SetValue(coord.CellRef{Row: r, Col: c}, value.Number(float64(r*100+c)))
		}
	}

	rect := coord.RangeRef{
		Start: coord.CellRef{Row: 63, Col: 15},
		End:   coord.CellRef{Row: 65, Col: 32},
	}
	seen := 0
	g.RangeRect(rect, func(ref coord.CellRef, rec CellRecord) bool {
		seen++
		if !rect.Contains(ref) {
			t.Errorf("visited out-of-rect cell %+v", ref)
		}
		want := float64(ref.Row*100 + ref.Col)
		if rec.Num != want {
			t.Errorf("cell %+v num = %v, want %v", ref, rec.Num, want)
		}
		return true
	})
	if seen != 3*18 {
		t.Errorf("seen = %d, want %d", seen, 3*18)
	}
}

func TestSparseGridShiftRowsAndCols(t *testing.T) {
	g := NewSparseGrid()
	g.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("header"))
	g.SetValue(coord.CellRef{Row: 2, Col: 1}, value.Number(10))
	g.SetValue(coord.CellRef{Row: 3, Col: 1}, value.Number(20))

	// Insert 2 rows at row 2.
	g.ShiftRows(2, 2)
	if got := g.GetValue(coord.CellRef{Row: 0, Col: 0}); got != value.String("header") {
		t.Errorf("header moved unexpectedly: %+v", got)
	}
	if !g.GetValue(coord.CellRef{Row: 2, Col: 1}).IsEmpty() {
		t.Error("expected row 2 to be blank after insert")
	}
	if got := g.GetValue(coord.CellRef{Row: 4, Col: 1}); got != value.Number(10) {
		t.Errorf("row 4 = %+v, want 10", got)
	}
	if got := g.GetValue(coord.CellRef{Row: 5, Col: 1}); got != value.Number(20) {
		t.Errorf("row 5 = %+v, want 20", got)
	}

	// Delete 1 row at row 4 -> removes value 10, shifts 20 up to row 4.
	removed := g.ShiftRows(4, -1)
	if len(removed) != 1 || removed[0].Rec.Num != 10 {
		t.Errorf("unexpected removed snapshot: %+v", removed)
	}
	if got := g.GetValue(coord.CellRef{Row: 4, Col: 1}); got != value.Number(20) {
		t.Errorf("row 4 after delete = %+v, want 20", got)
	}
}

func BenchmarkSparseGridWrite100k(b *testing.B) {
	for i := 0; i < b.N; i++ {
		g := NewSparseGrid()
		for r := int32(0); r < 10_000; r++ {
			for c := int32(0); c < 10; c++ {
				g.SetValue(coord.CellRef{Row: r, Col: c}, value.Number(float64(r+c)))
			}
		}
	}
}

func BenchmarkSparseGridViewport50x30(b *testing.B) {
	g := NewSparseGrid()
	for r := int32(0); r < 50_000; r++ {
		for c := int32(0); c < 10; c++ {
			g.SetValue(coord.CellRef{Row: r, Col: c}, value.Number(float64(r*c)))
		}
	}
	vp := coord.RangeRef{
		Start: coord.CellRef{Row: 25_000, Col: 0},
		End:   coord.CellRef{Row: 25_049, Col: 29},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cnt := 0
		g.RangeRect(vp, func(_ coord.CellRef, _ CellRecord) bool {
			cnt++
			return true
		})
	}
}
