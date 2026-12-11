package workbook

import "opengrid/internal/core/coord"

const (
	// RowHeaderPx is the width of the row header gutter in sheet-overlay pixel space (A1 starts here).
	RowHeaderPx = 54.0
	// ColHeaderPx is the height of the column header strip in sheet-overlay pixel space (A1 starts here).
	ColHeaderPx = 26.0
)

// PixelToAnchor converts sheet-space overlay pixels (A1 at RowHeaderPx, ColHeaderPx) into
// the cell beneath that point plus the pixel offset inside that cell.
func (s *Sheet) PixelToAnchor(x, y float64) (coord.CellRef, float64, float64) {
	remX := max(0, x-RowHeaderPx)
	remY := max(0, y-ColHeaderPx)
	var col, row int32
	for col < coord.MaxCols-1 {
		w := s.ColWidth(col)
		if remX < w {
			break
		}
		remX -= w
		col++
	}
	for row < coord.MaxRows-1 {
		h := s.RowHeight(row)
		if remY < h {
			break
		}
		remY -= h
		row++
	}
	return coord.CellRef{Row: row, Col: col}, remX, remY
}

// AnchorToPixel converts a cell anchor + in-cell pixel offset back into sheet-space overlay pixels.
func (s *Sheet) AnchorToPixel(ref coord.CellRef, offX, offY float64) (float64, float64) {
	x := RowHeaderPx + offX
	for c := int32(0); c < ref.Col && c < coord.MaxCols; c++ {
		x += s.ColWidth(c)
	}
	y := ColHeaderPx + offY
	for r := int32(0); r < ref.Row && r < coord.MaxRows; r++ {
		y += s.RowHeight(r)
	}
	return x, y
}

// SetChartAnchor sets ch.Anchor, OffX, OffY from its current sheet-space X/Y coordinates.
func (s *Sheet) SetChartAnchor(ch *ChartSpec) {
	ref, ox, oy := s.PixelToAnchor(ch.X, ch.Y)
	ch.Anchor = &ref
	ch.OffX, ch.OffY = ox, oy
}

// SetShapeAnchor sets sp.Anchor, OffX, OffY from its current sheet-space X/Y coordinates.
func (s *Sheet) SetShapeAnchor(sp *ShapeSpec) {
	ref, ox, oy := s.PixelToAnchor(sp.X, sp.Y)
	sp.Anchor = &ref
	sp.OffX, sp.OffY = ox, oy
}

// SetSlicerAnchor sets sl.Anchor, OffX, OffY from its current sheet-space X/Y coordinates.
func (s *Sheet) SetSlicerAnchor(sl *SlicerSpec) {
	ref, ox, oy := s.PixelToAnchor(sl.X, sl.Y)
	sl.Anchor = &ref
	sl.OffX, sl.OffY = ox, oy
}

// SetImageAnchor sets img.Anchor, OffX, OffY from its current sheet-space X/Y coordinates.
func (s *Sheet) SetImageAnchor(img *ImageSpec) {
	ref, ox, oy := s.PixelToAnchor(img.X, img.Y)
	img.Anchor = ref
	img.OffX, img.OffY = ox, oy
}

// EnsureObjectAnchors initializes missing cell anchors from sheet-space X/Y on all floating objects.
func (s *Sheet) EnsureObjectAnchors() {
	for i := range s.Charts {
		if s.Charts[i].Anchor == nil {
			s.SetChartAnchor(&s.Charts[i])
		}
	}
	for i := range s.Shapes {
		if s.Shapes[i].Anchor == nil {
			s.SetShapeAnchor(&s.Shapes[i])
		}
	}
	for i := range s.Slicers {
		if s.Slicers[i].Anchor == nil {
			s.SetSlicerAnchor(&s.Slicers[i])
		}
	}
}

// SyncObjectPositions recomputes sheet-space X/Y coordinates for every anchored floating object
// after column widths, row heights, or row/column visibility change.
func (s *Sheet) SyncObjectPositions() {
	for i := range s.Charts {
		if s.Charts[i].Anchor != nil {
			s.Charts[i].X, s.Charts[i].Y = s.AnchorToPixel(*s.Charts[i].Anchor, s.Charts[i].OffX, s.Charts[i].OffY)
		}
	}
	for i := range s.Shapes {
		if s.Shapes[i].Anchor != nil {
			s.Shapes[i].X, s.Shapes[i].Y = s.AnchorToPixel(*s.Shapes[i].Anchor, s.Shapes[i].OffX, s.Shapes[i].OffY)
		}
	}
	for i := range s.Slicers {
		if s.Slicers[i].Anchor != nil {
			s.Slicers[i].X, s.Slicers[i].Y = s.AnchorToPixel(*s.Slicers[i].Anchor, s.Slicers[i].OffX, s.Slicers[i].OffY)
		}
	}
	for i := range s.Images {
		if s.Images[i].Anchor.Valid() && (s.Images[i].X > 0 || s.Images[i].Y > 0 || s.Images[i].OffX > 0 || s.Images[i].OffY > 0) {
			s.Images[i].X, s.Images[i].Y = s.AnchorToPixel(s.Images[i].Anchor, s.Images[i].OffX, s.Images[i].OffY)
		}
	}
}
