package storage

import "opengrid/internal/core/value"

const (
	chunkRowShift = 6
	chunkRows     = 1 << chunkRowShift // 64
	chunkRowMask  = chunkRows - 1

	chunkColShift = 4
	chunkCols     = 1 << chunkColShift // 16
	chunkColMask  = chunkCols - 1

	chunkCells = chunkRows * chunkCols // 1024
)

// CellRecord is the compact representation of a cell's stored state.
type CellRecord struct {
	Num       float64
	StrID     uint32
	StyleID   uint32
	FormulaID uint32
	Kind      value.Kind
	Bool      bool
	Spilled   bool
	Err       value.ErrorCode
}

// IsBlank reports whether the record holds no value, no formula, and default style.
func (r CellRecord) IsBlank() bool {
	return r.Kind == value.KindEmpty && r.StyleID == 0 && r.FormulaID == 0
}

// chunk stores a 64x16 tile of cells in a flat, pointer-free layout (minimal GC scan overhead).
type chunk struct {
	present [chunkRows]uint16 // bit c in present[r] marks local cell (r, c) populated
	count   uint16
	cells   [chunkCells]CellRecord
}

func localIndex(lr, lc int32) int {
	return int(lr)<<chunkColShift | int(lc)
}

func (c *chunk) get(lr, lc int32) (CellRecord, bool) {
	if (c.present[lr] & (uint16(1) << uint(lc))) == 0 {
		return CellRecord{}, false
	}
	return c.cells[localIndex(lr, lc)], true
}

func (c *chunk) set(lr, lc int32, rec CellRecord) {
	bit := uint16(1) << uint(lc)
	idx := localIndex(lr, lc)
	if rec.IsBlank() {
		if (c.present[lr] & bit) != 0 {
			c.present[lr] &^= bit
			c.cells[idx] = CellRecord{}
			c.count--
		}
		return
	}
	if (c.present[lr] & bit) == 0 {
		c.present[lr] |= bit
		c.count++
	}
	c.cells[idx] = rec
}
