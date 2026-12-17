package storage

import (
	"math/bits"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

type chunkKey uint64

func makeChunkKey(cr, cc int32) chunkKey {
	return chunkKey(uint64(uint32(cr))<<32 | uint64(uint32(cc)))
}

func splitChunkKey(k chunkKey) (cr, cc int32) {
	return int32(k >> 32), int32(k & 0xffffffff)
}

// SparseGrid stores spreadsheet cells in lazily allocated 64x16 chunks.
type SparseGrid struct {
	chunks  map[chunkKey]*chunk
	strings *StringPool
	count   int64
}

// NewSparseGrid creates an empty SparseGrid with its own StringPool.
func NewSparseGrid() *SparseGrid {
	return &SparseGrid{
		chunks:  make(map[chunkKey]*chunk),
		strings: NewStringPool(),
	}
}

// Strings returns the underlying StringPool used to intern text values.
func (g *SparseGrid) Strings() *StringPool {
	return g.strings
}

// Count returns the total number of non-blank cell records stored in the grid.
func (g *SparseGrid) Count() int64 {
	return g.count
}

// ChunkCount returns the number of allocated 64x16 chunks.
func (g *SparseGrid) ChunkCount() int {
	return len(g.chunks)
}

// GetRecord returns the raw CellRecord at ref (zero value if absent).
func (g *SparseGrid) GetRecord(ref coord.CellRef) CellRecord {
	if !ref.Valid() {
		return CellRecord{}
	}
	ck := makeChunkKey(ref.Row>>chunkRowShift, ref.Col>>chunkColShift)
	ch, ok := g.chunks[ck]
	if !ok {
		return CellRecord{}
	}
	rec, _ := ch.get(ref.Row&chunkRowMask, ref.Col&chunkColMask)
	return rec
}

// SetRecord writes rec at ref, automatically allocating or freeing chunks as needed.
func (g *SparseGrid) SetRecord(ref coord.CellRef, rec CellRecord) {
	if !ref.Valid() {
		return
	}
	ck := makeChunkKey(ref.Row>>chunkRowShift, ref.Col>>chunkColShift)
	ch, ok := g.chunks[ck]
	if rec.IsBlank() {
		if !ok {
			return
		}
		prevCount := ch.count
		ch.set(ref.Row&chunkRowMask, ref.Col&chunkColMask, rec)
		g.count -= int64(prevCount - ch.count)
		if ch.count == 0 {
			delete(g.chunks, ck)
		}
		return
	}

	if !ok {
		ch = &chunk{}
		g.chunks[ck] = ch
	}
	prevCount := ch.count
	ch.set(ref.Row&chunkRowMask, ref.Col&chunkColMask, rec)
	g.count += int64(ch.count) - int64(prevCount)
}

// GetValue resolves the typed Value stored at ref.
func (g *SparseGrid) GetValue(ref coord.CellRef) value.Value {
	rec := g.GetRecord(ref)
	return g.RecordToValue(rec)
}

// RecordToValue converts a compact CellRecord into a typed Value using the grid's StringPool.
func (g *SparseGrid) RecordToValue(rec CellRecord) value.Value {
	switch rec.Kind {
	case value.KindEmpty:
		return value.Empty()
	case value.KindNumber:
		return value.Value{Kind: value.KindNumber, Num: rec.Num}
	case value.KindString:
		return value.String(g.strings.Get(rec.StrID))
	case value.KindBool:
		return value.Bool(rec.Bool)
	case value.KindError:
		return value.Error(rec.Err)
	default:
		return value.Empty()
	}
}

// SetValue updates the value fields of ref while preserving its StyleID and FormulaID.
// Writing a direct value always clears the Spilled flag so user edits are never wiped as spill cache.
func (g *SparseGrid) SetValue(ref coord.CellRef, v value.Value) {
	rec := g.GetRecord(ref)
	rec.Spilled = false
	g.ApplyValue(&rec, v)
	g.SetRecord(ref, rec)
}

// SetSpilledValue writes a secondary dynamic-array spilled value at ref, marking Spilled=true.
func (g *SparseGrid) SetSpilledValue(ref coord.CellRef, v value.Value) {
	rec := g.GetRecord(ref)
	rec.Spilled = true
	g.ApplyValue(&rec, v)
	g.SetRecord(ref, rec)
}

// ApplyValue writes v into rec without altering StyleID or FormulaID.
func (g *SparseGrid) ApplyValue(rec *CellRecord, v value.Value) {
	rec.Kind = v.Kind
	rec.Num = 0
	rec.StrID = 0
	rec.Bool = false
	rec.Err = value.ErrNone

	switch v.Kind {
	case value.KindNumber:
		rec.Num = v.Num
	case value.KindString:
		rec.StrID = g.strings.Intern(v.Str)
	case value.KindBool:
		rec.Bool = v.Bool
	case value.KindError:
		rec.Err = v.Err
	}
}

// RangeRect visits every non-blank cell inside rect in row-major chunk order.
// Iteration stops early if fn returns false.
func (g *SparseGrid) RangeRect(rect coord.RangeRef, fn func(ref coord.CellRef, rec CellRecord) bool) {
	n := rect.Normalize()
	if !n.Valid() || len(g.chunks) == 0 {
		return
	}

	crStart := n.Start.Row >> chunkRowShift
	crEnd := n.End.Row >> chunkRowShift
	ccStart := n.Start.Col >> chunkColShift
	ccEnd := n.End.Col >> chunkColShift

	for cr := crStart; cr <= crEnd; cr++ {
		baseRow := cr << chunkRowShift
		lrStart := int32(0)
		if cr == crStart {
			lrStart = n.Start.Row & chunkRowMask
		}
		lrEnd := int32(chunkRowMask)
		if cr == crEnd {
			lrEnd = n.End.Row & chunkRowMask
		}

		for cc := ccStart; cc <= ccEnd; cc++ {
			ch, ok := g.chunks[makeChunkKey(cr, cc)]
			if !ok {
				continue
			}
			baseCol := cc << chunkColShift
			lcStart := int32(0)
			if cc == ccStart {
				lcStart = n.Start.Col & chunkColMask
			}
			lcEnd := int32(chunkColMask)
			if cc == ccEnd {
				lcEnd = n.End.Col & chunkColMask
			}

			// Build a 16-bit column mask covering [lcStart, lcEnd].
			width := uint(lcEnd - lcStart + 1)
			var colMask uint16
			if width >= chunkCols {
				colMask = ^uint16(0)
			} else {
				colMask = ((uint16(1) << width) - 1) << uint(lcStart)
			}

			for lr := lrStart; lr <= lrEnd; lr++ {
				rowBits := ch.present[lr] & colMask
				for rowBits != 0 {
					lc := int32(bits.TrailingZeros16(rowBits))
					rowBits &^= uint16(1) << uint(lc)
					ref := coord.CellRef{Row: baseRow + lr, Col: baseCol + lc}
					if !fn(ref, ch.cells[localIndex(lr, lc)]) {
						return
					}
				}
			}
		}
	}
}

// ForEach visits every populated cell in the entire grid.
func (g *SparseGrid) ForEach(fn func(ref coord.CellRef, rec CellRecord) bool) {
	for ck, ch := range g.chunks {
		cr, cc := splitChunkKey(ck)
		baseRow := cr << chunkRowShift
		baseCol := cc << chunkColShift
		for lr := int32(0); lr < chunkRows; lr++ {
			rowBits := ch.present[lr]
			for rowBits != 0 {
				lc := int32(bits.TrailingZeros16(rowBits))
				rowBits &^= uint16(1) << uint(lc)
				ref := coord.CellRef{Row: baseRow + lr, Col: baseCol + lc}
				if !fn(ref, ch.cells[localIndex(lr, lc)]) {
					return
				}
			}
		}
	}
}

// UsedBounds returns the minimal bounding RangeRef containing all populated cells.
func (g *SparseGrid) UsedBounds() (coord.RangeRef, bool) {
	if g.count == 0 {
		return coord.RangeRef{}, false
	}
	minR, minC := coord.MaxRows, coord.MaxCols
	maxR, maxC := int32(-1), int32(-1)
	g.ForEach(func(ref coord.CellRef, _ CellRecord) bool {
		if ref.Row < minR {
			minR = ref.Row
		}
		if ref.Row > maxR {
			maxR = ref.Row
		}
		if ref.Col < minC {
			minC = ref.Col
		}
		if ref.Col > maxC {
			maxC = ref.Col
		}
		return true
	})
	return coord.RangeRef{
		Start: coord.CellRef{Row: minR, Col: minC},
		End:   coord.CellRef{Row: maxR, Col: maxC},
	}, true
}

// CellSnapshot holds a cell coordinate and its record, used for undo snapshots and structural shifts.
type CellSnapshot struct {
	Ref coord.CellRef
	Rec CellRecord
}

// ShiftRows inserts (delta > 0) or deletes (delta < 0) rows starting at atRow.
// It returns any records overwritten/removed by a deletion (or pushed past MaxRows) for Undo support.
func (g *SparseGrid) ShiftRows(atRow, delta int32) []CellSnapshot {
	return g.ShiftRowsBand(atRow, delta, 0, coord.MaxCols-1)
}

// ShiftRowsBand is ShiftRows restricted to columns [colLo, colHi]: cells outside the band stay put.
// It implements Excel's "Insert cells → shift down" / "Delete cells → shift up".
func (g *SparseGrid) ShiftRowsBand(atRow, delta, colLo, colHi int32) []CellSnapshot {
	if delta == 0 || atRow < 0 || atRow >= coord.MaxRows || colLo > colHi {
		return nil
	}

	var moved []CellSnapshot
	var removed []CellSnapshot

	g.ForEach(func(ref coord.CellRef, rec CellRecord) bool {
		if ref.Row < atRow || ref.Col < colLo || ref.Col > colHi {
			return true
		}
		if delta < 0 && ref.Row < atRow-delta {
			removed = append(removed, CellSnapshot{Ref: ref, Rec: rec})
			return true
		}
		newRow := ref.Row + delta
		if newRow < 0 || newRow >= coord.MaxRows {
			removed = append(removed, CellSnapshot{Ref: ref, Rec: rec})
			return true
		}
		moved = append(moved, CellSnapshot{Ref: ref, Rec: rec})
		return true
	})

	// Clear old slots for both removed and moved records.
	for _, s := range removed {
		g.SetRecord(s.Ref, CellRecord{})
	}
	for _, s := range moved {
		g.SetRecord(s.Ref, CellRecord{})
	}
	// Re-insert moved records at their shifted row positions.
	for _, s := range moved {
		g.SetRecord(coord.CellRef{Row: s.Ref.Row + delta, Col: s.Ref.Col}, s.Rec)
	}
	return removed
}

// ShiftCols inserts (delta > 0) or deletes (delta < 0) columns starting at atCol.
// It returns any records removed or pushed past MaxCols for Undo support.
func (g *SparseGrid) ShiftCols(atCol, delta int32) []CellSnapshot {
	return g.ShiftColsBand(atCol, delta, 0, coord.MaxRows-1)
}

// ShiftColsBand is ShiftCols restricted to rows [rowLo, rowHi]: cells outside the band stay put.
// It implements Excel's "Insert cells → shift right" / "Delete cells → shift left".
func (g *SparseGrid) ShiftColsBand(atCol, delta, rowLo, rowHi int32) []CellSnapshot {
	if delta == 0 || atCol < 0 || atCol >= coord.MaxCols || rowLo > rowHi {
		return nil
	}

	var moved []CellSnapshot
	var removed []CellSnapshot

	g.ForEach(func(ref coord.CellRef, rec CellRecord) bool {
		if ref.Col < atCol || ref.Row < rowLo || ref.Row > rowHi {
			return true
		}
		if delta < 0 && ref.Col < atCol-delta {
			removed = append(removed, CellSnapshot{Ref: ref, Rec: rec})
			return true
		}
		newCol := ref.Col + delta
		if newCol < 0 || newCol >= coord.MaxCols {
			removed = append(removed, CellSnapshot{Ref: ref, Rec: rec})
			return true
		}
		moved = append(moved, CellSnapshot{Ref: ref, Rec: rec})
		return true
	})

	for _, s := range removed {
		g.SetRecord(s.Ref, CellRecord{})
	}
	for _, s := range moved {
		g.SetRecord(s.Ref, CellRecord{})
	}
	for _, s := range moved {
		g.SetRecord(coord.CellRef{Row: s.Ref.Row, Col: s.Ref.Col + delta}, s.Rec)
	}
	return removed
}

// BulkWriter accelerates sequential row-major inserts by caching the last accessed 64x16 chunk.
type BulkWriter struct {
	grid      *SparseGrid
	lastKey   chunkKey
	lastChunk *chunk
}

// NewBulkWriter returns a BulkWriter bound to g.
func (g *SparseGrid) NewBulkWriter() *BulkWriter {
	return &BulkWriter{grid: g}
}

// Set writes a non-blank CellRecord at ref using cached chunk lookups.
func (w *BulkWriter) Set(ref coord.CellRef, rec CellRecord) {
	if !ref.Valid() {
		return
	}
	if rec.IsBlank() {
		w.grid.SetRecord(ref, rec)
		return
	}
	ck := makeChunkKey(ref.Row>>chunkRowShift, ref.Col>>chunkColShift)
	ch := w.lastChunk
	if ch == nil || ck != w.lastKey {
		var ok bool
		ch, ok = w.grid.chunks[ck]
		if !ok {
			ch = &chunk{}
			w.grid.chunks[ck] = ch
		}
		w.lastKey = ck
		w.lastChunk = ch
	}
	prevCount := ch.count
	ch.set(ref.Row&chunkRowMask, ref.Col&chunkColMask, rec)
	w.grid.count += int64(ch.count) - int64(prevCount)
}
