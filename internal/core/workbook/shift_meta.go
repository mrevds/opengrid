package workbook

import (
	"maps"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

// SheetMetadataSnapshot holds a deep copy of all coordinate-indexed sheet metadata
// and workbook Named Ranges so structural Insert/Delete commands can Undo cleanly.
type SheetMetadataSnapshot struct {
	Merges          []coord.RangeRef
	Comments        map[coord.CellRef]string
	Hyperlinks      map[coord.CellRef]string
	AutoFilterRange *coord.RangeRef
	ColumnFilters   map[int32]map[string]struct{}
	CFRules         []CFRule
	Validations     []ValidationRule
	Charts          []ChartSpec
	Images          []ImageSpec
	Shapes          []ShapeSpec
	Slicers         []SlicerSpec
	Tables          []TableSpec
	RowGroups       []OutlineGroup
	ColGroups       []OutlineGroup
	Sparklines      map[coord.CellRef]SparklineSpec
	UnlockedCells   map[coord.CellRef]bool
	WorkbookNames   map[string]string
}

// ClearSpilledValues removes all secondary spilled cell values (Spilled==true) and clears sh.Spills.
// Calling this before structural row/col shifts prevents orphaned spill values from becoming user constants.
func (s *Sheet) ClearSpilledValues() {
	for anchor, rg := range s.Spills {
		n := rg.Normalize()
		for r := n.Start.Row; r <= n.End.Row; r++ {
			for c := n.Start.Col; c <= n.End.Col; c++ {
				ref := coord.CellRef{Row: r, Col: c}
				if ref == anchor {
					continue
				}
				rec := s.Grid.GetRecord(ref)
				if rec.FormulaID == 0 && rec.Spilled {
					s.Grid.SetValue(ref, value.Empty())
				}
			}
		}
	}
	clear(s.Spills)
}

// SnapshotSheetMeta captures a deep copy of coordinate-indexed metadata on sh and workbook Names.
func (wb *Workbook) SnapshotSheetMeta(sh *Sheet) SheetMetadataSnapshot {
	snap := SheetMetadataSnapshot{
		Merges:        append([]coord.RangeRef(nil), sh.Merges...),
		Comments:      maps.Clone(sh.Comments),
		Hyperlinks:    maps.Clone(sh.Hyperlinks),
		CFRules:       append([]CFRule(nil), sh.CFRules...),
		Validations:   append([]ValidationRule(nil), sh.Validations...),
		Charts:        append([]ChartSpec(nil), sh.Charts...),
		Images:        append([]ImageSpec(nil), sh.Images...),
		Shapes:        append([]ShapeSpec(nil), sh.Shapes...),
		Slicers:       append([]SlicerSpec(nil), sh.Slicers...),
		Tables:        append([]TableSpec(nil), sh.Tables...),
		RowGroups:     append([]OutlineGroup(nil), sh.RowGroups...),
		ColGroups:     append([]OutlineGroup(nil), sh.ColGroups...),
		Sparklines:    maps.Clone(sh.Sparklines),
		UnlockedCells: maps.Clone(sh.UnlockedCells),
		WorkbookNames: maps.Clone(wb.Names),
	}
	if sh.AutoFilterRange != nil {
		cp := *sh.AutoFilterRange
		snap.AutoFilterRange = &cp
	}
	if len(sh.ColumnFilters) > 0 {
		snap.ColumnFilters = make(map[int32]map[string]struct{}, len(sh.ColumnFilters))
		for col, set := range sh.ColumnFilters {
			snap.ColumnFilters[col] = maps.Clone(set)
		}
	}
	return snap
}

// RestoreSheetMeta restores coordinate-indexed metadata captured by SnapshotSheetMeta.
func (wb *Workbook) RestoreSheetMeta(sh *Sheet, snap SheetMetadataSnapshot) {
	sh.Merges = append([]coord.RangeRef(nil), snap.Merges...)
	sh.Comments = nonNilMap(snap.Comments)
	sh.Hyperlinks = nonNilMap(snap.Hyperlinks)
	sh.CFRules = append([]CFRule(nil), snap.CFRules...)
	sh.Validations = append([]ValidationRule(nil), snap.Validations...)
	sh.Charts = append([]ChartSpec(nil), snap.Charts...)
	sh.Images = append([]ImageSpec(nil), snap.Images...)
	sh.Shapes = append([]ShapeSpec(nil), snap.Shapes...)
	sh.Slicers = append([]SlicerSpec(nil), snap.Slicers...)
	sh.Tables = append([]TableSpec(nil), snap.Tables...)
	sh.RowGroups = append([]OutlineGroup(nil), snap.RowGroups...)
	sh.ColGroups = append([]OutlineGroup(nil), snap.ColGroups...)
	sh.Sparklines = nonNilMap(snap.Sparklines)
	sh.UnlockedCells = nonNilMap(snap.UnlockedCells)
	if snap.AutoFilterRange != nil {
		cp := *snap.AutoFilterRange
		sh.AutoFilterRange = &cp
	} else {
		sh.AutoFilterRange = nil
	}
	sh.ColumnFilters = make(map[int32]map[string]struct{}, len(snap.ColumnFilters))
	for col, set := range snap.ColumnFilters {
		sh.ColumnFilters[col] = maps.Clone(set)
	}
	if snap.WorkbookNames != nil {
		wb.Names = maps.Clone(snap.WorkbookNames)
	}
}

func nonNilMap[K comparable, V any](src map[K]V) map[K]V {
	if src == nil {
		return make(map[K]V)
	}
	return maps.Clone(src)
}

// ShiftMetadata updates every coordinate-indexed metadata collection on s for an insert (delta>0)
// or delete (delta<0) along rows (isCol=false) or columns (isCol=true) starting at atIndex.
func (s *Sheet) ShiftMetadata(isCol bool, atIndex, delta int32) {
	s.ShiftMetadataBand(isCol, atIndex, delta, 0, -1)
}

// ShiftMetadataBand is ShiftMetadata limited to the band [bandLo, bandHi] on the perpendicular axis
// (columns for a row shift, rows for a column shift), as used by "Insert/Delete cells" with shift.
// Cell-anchored items move only inside the band; ranges move only when they lie entirely inside it.
// bandHi < bandLo means the whole sheet (a full row/column insert or delete).
func (s *Sheet) ShiftMetadataBand(isCol bool, atIndex, delta, bandLo, bandHi int32) {
	if delta == 0 {
		return
	}
	fullBand := bandHi < bandLo
	perp := func(ref coord.CellRef) int32 {
		if isCol {
			return ref.Row
		}
		return ref.Col
	}
	inBand := func(ref coord.CellRef) bool {
		return fullBand || (perp(ref) >= bandLo && perp(ref) <= bandHi)
	}
	bandCell := func(ref coord.CellRef, isCol bool, atIndex, delta int32) (coord.CellRef, bool) {
		if !inBand(ref) {
			return ref, true
		}
		return shiftCell(ref, isCol, atIndex, delta)
	}
	bandRange := func(rg coord.RangeRef, isCol bool, atIndex, delta int32) (coord.RangeRef, bool) {
		n := rg.Normalize()
		if !inBand(n.Start) || !inBand(n.End) {
			return rg, true
		}
		return shiftRange(rg, isCol, atIndex, delta)
	}

	// Merges
	if len(s.Merges) > 0 {
		next := make([]coord.RangeRef, 0, len(s.Merges))
		for _, m := range s.Merges {
			if shifted, ok := bandRange(m, isCol, atIndex, delta); ok {
				next = append(next, shifted)
			}
		}
		s.Merges = next
	}

	// Comments
	if len(s.Comments) > 0 {
		next := make(map[coord.CellRef]string, len(s.Comments))
		for ref, text := range s.Comments {
			if shifted, ok := bandCell(ref, isCol, atIndex, delta); ok {
				next[shifted] = text
			}
		}
		s.Comments = next
	}

	// Hyperlinks
	if len(s.Hyperlinks) > 0 {
		next := make(map[coord.CellRef]string, len(s.Hyperlinks))
		for ref, link := range s.Hyperlinks {
			if shifted, ok := bandCell(ref, isCol, atIndex, delta); ok {
				next[shifted] = link
			}
		}
		s.Hyperlinks = next
	}

	// UnlockedCells
	if len(s.UnlockedCells) > 0 {
		next := make(map[coord.CellRef]bool, len(s.UnlockedCells))
		for ref, v := range s.UnlockedCells {
			if shifted, ok := bandCell(ref, isCol, atIndex, delta); ok {
				next[shifted] = v
			}
		}
		s.UnlockedCells = next
	}

	// Sparklines (both host cell and source range)
	if len(s.Sparklines) > 0 {
		next := make(map[coord.CellRef]SparklineSpec, len(s.Sparklines))
		for ref, sp := range s.Sparklines {
			shiftedRef, ok := bandCell(ref, isCol, atIndex, delta)
			if !ok {
				continue
			}
			sp.Cell = shiftedRef
			if shiftedSrc, srcOK := bandRange(sp.DataRange, isCol, atIndex, delta); srcOK {
				sp.DataRange = shiftedSrc
			}
			next[shiftedRef] = sp
		}
		s.Sparklines = next
	}

	// AutoFilterRange & ColumnFilters
	if s.AutoFilterRange != nil {
		if shifted, ok := bandRange(*s.AutoFilterRange, isCol, atIndex, delta); ok {
			s.AutoFilterRange = &shifted
		} else {
			s.AutoFilterRange = nil
		}
	}
	if isCol && fullBand && len(s.ColumnFilters) > 0 {
		next := make(map[int32]map[string]struct{}, len(s.ColumnFilters))
		for col, set := range s.ColumnFilters {
			if shifted, ok := shiftCoord(col, atIndex, delta, coord.MaxCols); ok {
				next[shifted] = set
			}
		}
		s.ColumnFilters = next
	}

	// Conditional Formatting rules
	if len(s.CFRules) > 0 {
		next := make([]CFRule, 0, len(s.CFRules))
		for _, rule := range s.CFRules {
			if shifted, ok := bandRange(rule.Range, isCol, atIndex, delta); ok {
				rule.Range = shifted
				next = append(next, rule)
			}
		}
		s.CFRules = next
	}

	// Data Validations
	if len(s.Validations) > 0 {
		next := make([]ValidationRule, 0, len(s.Validations))
		for _, vr := range s.Validations {
			if shifted, ok := bandRange(vr.Range, isCol, atIndex, delta); ok {
				vr.Range = shifted
				next = append(next, vr)
			}
		}
		s.Validations = next
	}

	// Structured Tables
	if len(s.Tables) > 0 {
		next := make([]TableSpec, 0, len(s.Tables))
		for _, tbl := range s.Tables {
			if shifted, ok := bandRange(tbl.Range, isCol, atIndex, delta); ok {
				tbl.Range = shifted
				next = append(next, tbl)
			}
		}
		s.Tables = next
	}

	// Charts
	for i := range s.Charts {
		if shifted, ok := bandRange(s.Charts[i].DataRange, isCol, atIndex, delta); ok {
			s.Charts[i].DataRange = shifted
		}
	}

	// Images
	for i := range s.Images {
		if shifted, ok := bandCell(s.Images[i].Anchor, isCol, atIndex, delta); ok {
			s.Images[i].Anchor = shifted
		}
	}

	// Outline Groups
	if !isCol && fullBand && len(s.RowGroups) > 0 {
		next := make([]OutlineGroup, 0, len(s.RowGroups))
		for _, g := range s.RowGroups {
			if s1, s2, ok := shiftSpan(g.Start, g.End, atIndex, delta, coord.MaxRows); ok {
				g.Start, g.End = s1, s2
				next = append(next, g)
			}
		}
		s.RowGroups = next
	}
	if isCol && fullBand && len(s.ColGroups) > 0 {
		next := make([]OutlineGroup, 0, len(s.ColGroups))
		for _, g := range s.ColGroups {
			if s1, s2, ok := shiftSpan(g.Start, g.End, atIndex, delta, coord.MaxCols); ok {
				g.Start, g.End = s1, s2
				next = append(next, g)
			}
		}
		s.ColGroups = next
	}
}

func shiftCoord(idx, atIndex, delta, maxLimit int32) (int32, bool) {
	if delta > 0 {
		if idx >= atIndex {
			ni := idx + delta
			if ni >= maxLimit {
				return 0, false
			}
			return ni, true
		}
		return idx, true
	}
	delEnd := atIndex - delta // delta < 0 => delEnd = atIndex + count
	if idx >= atIndex && idx < delEnd {
		return 0, false
	}
	if idx >= delEnd {
		return idx + delta, true
	}
	return idx, true
}

func shiftCell(ref coord.CellRef, isCol bool, atIndex, delta int32) (coord.CellRef, bool) {
	if isCol {
		nc, ok := shiftCoord(ref.Col, atIndex, delta, coord.MaxCols)
		if !ok {
			return coord.CellRef{}, false
		}
		return coord.CellRef{Row: ref.Row, Col: nc}, true
	}
	nr, ok := shiftCoord(ref.Row, atIndex, delta, coord.MaxRows)
	if !ok {
		return coord.CellRef{}, false
	}
	return coord.CellRef{Row: nr, Col: ref.Col}, true
}

func shiftSpan(start, end, atIndex, delta, maxLimit int32) (int32, int32, bool) {
	if start > end {
		start, end = end, start
	}
	if delta > 0 {
		if start >= atIndex {
			start += delta
		}
		if end >= atIndex {
			end += delta
		}
		if start >= maxLimit {
			return 0, 0, false
		}
		if end >= maxLimit {
			end = maxLimit - 1
		}
		return start, end, true
	}
	delStart := atIndex
	delEnd := atIndex - delta - 1 // inclusive
	if start >= delStart && end <= delEnd {
		return 0, 0, false
	}
	if end < delStart {
		return start, end, true
	}
	if start > delEnd {
		return start + delta, end + delta, true
	}
	// Partial overlap with deleted span: shrink span cleanly.
	if start >= delStart {
		start = delStart
	}
	if end > delEnd {
		end += delta
	} else {
		end = delStart - 1
	}
	if start > end || start < 0 {
		return 0, 0, false
	}
	return start, end, true
}

func shiftRange(rg coord.RangeRef, isCol bool, atIndex, delta int32) (coord.RangeRef, bool) {
	n := rg.Normalize()
	if isCol {
		c1, c2, ok := shiftSpan(n.Start.Col, n.End.Col, atIndex, delta, coord.MaxCols)
		if !ok {
			return coord.RangeRef{}, false
		}
		return coord.RangeRef{
			Start: coord.CellRef{Row: n.Start.Row, Col: c1},
			End:   coord.CellRef{Row: n.End.Row, Col: c2},
		}, true
	}
	r1, r2, ok := shiftSpan(n.Start.Row, n.End.Row, atIndex, delta, coord.MaxRows)
	if !ok {
		return coord.RangeRef{}, false
	}
	return coord.RangeRef{
		Start: coord.CellRef{Row: r1, Col: n.Start.Col},
		End:   coord.CellRef{Row: r2, Col: n.End.Col},
	}, true
}
