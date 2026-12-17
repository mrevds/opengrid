// Package workbook defines the in-memory spreadsheet document model (Workbook, Sheet, merges, axis sizes).
package workbook

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/value"
)

const (
	// DefaultRowHeight is the standard row height in CSS pixels.
	DefaultRowHeight float64 = 24.0
	// DefaultColWidth is the standard column width in CSS pixels.
	DefaultColWidth float64 = 104.0
	// MaxSheetNameLen matches Excel's 31-character sheet name limit.
	MaxSheetNameLen = 31
)

var (
	// ErrInvalidSheetName is returned when a sheet name violates Excel naming rules.
	ErrInvalidSheetName = errors.New("workbook: invalid sheet name")
	// ErrDuplicateSheetName is returned when another sheet already has the requested name (case-insensitive).
	ErrDuplicateSheetName = errors.New("workbook: duplicate sheet name")
	// ErrSheetNotFound is returned when a sheet ID or name cannot be found.
	ErrSheetNotFound = errors.New("workbook: sheet not found")
	// ErrCannotDeleteLastSheet is returned when attempting to delete the only sheet in a workbook.
	ErrCannotDeleteLastSheet = errors.New("workbook: cannot delete the last remaining sheet")
	// ErrMergeOverlap is returned when a requested merge overlaps an existing merge.
	ErrMergeOverlap = errors.New("workbook: merge range overlaps existing merge")
)

// RowProps holds non-default properties for a single row.
type RowProps struct {
	Height       float64 `json:"height,omitempty"` // 0 means DefaultRowHeight
	Hidden       bool    `json:"hidden,omitempty"`
	FilterHidden bool    `json:"filterHidden,omitempty"`
	// StyleID is the whole-row style applied to empty cells of the row (0 = none).
	StyleID uint32 `json:"styleId,omitempty"`
}

// EffectiveHidden reports whether the row is hidden manually or by AutoFilter.
func (p RowProps) EffectiveHidden() bool {
	return p.Hidden || p.FilterHidden
}

// ColProps holds non-default properties for a single column.
type ColProps struct {
	Width  float64 `json:"width,omitempty"` // 0 means DefaultColWidth
	Hidden bool    `json:"hidden,omitempty"`
	// StyleID is the whole-column style applied to empty cells of the column (0 = none).
	StyleID uint32 `json:"styleId,omitempty"`
}

// LineStyleID returns the row or column style for ref (row wins, as in Excel), or 0.
func (s *Sheet) LineStyleID(ref coord.CellRef) uint32 {
	if p, ok := s.RowMeta[ref.Row]; ok && p.StyleID != 0 {
		return p.StyleID
	}
	if p, ok := s.ColMeta[ref.Col]; ok && p.StyleID != 0 {
		return p.StyleID
	}
	return 0
}

// EffectiveStyleID returns the style a cell with cellStyle actually shows:
// its own style, or the row/column style when it has none.
func (s *Sheet) EffectiveStyleID(ref coord.CellRef, cellStyle uint32) uint32 {
	if cellStyle != 0 {
		return cellStyle
	}
	return s.LineStyleID(ref)
}

// HasLineStyles reports whether any row or column carries a style.
func (s *Sheet) HasLineStyles() bool {
	for _, p := range s.ColMeta {
		if p.StyleID != 0 {
			return true
		}
	}
	for _, p := range s.RowMeta {
		if p.StyleID != 0 {
			return true
		}
	}
	return false
}

// FreezePanes describes the number of frozen header rows and columns.
type FreezePanes struct {
	Rows int32 `json:"rows"`
	Cols int32 `json:"cols"`
}

// Sheet represents a single worksheet inside a Workbook.
type Sheet struct {
	ID        string
	Name      string
	Revision  uint64
	Hidden    bool
	Protected bool
	// Protection holds the Protect Sheet options and password hash (meaningful when Protected).
	Protection      SheetProtection
	TabColor        string
	Grid            *storage.SparseGrid
	RowMeta         map[int32]RowProps
	ColMeta         map[int32]ColProps
	Merges          []coord.RangeRef
	Freeze          FreezePanes
	Comments        map[coord.CellRef]string
	Threads         map[coord.CellRef]*ThreadComment
	RichTexts       map[coord.CellRef]RichText
	Hyperlinks      map[coord.CellRef]string
	Spills          map[coord.CellRef]coord.RangeRef // anchor cell -> active dynamic array spill range
	DynamicArrays   map[coord.CellRef]bool           // dynamic array anchor cells (cm="1" / XLDAPR, including 1x1)
	AutoFilterRange *coord.RangeRef
	ColumnFilters   map[int32]map[string]struct{} // active multi-column AutoFilter selections (AND)
	CFRules         []CFRule
	Validations     []ValidationRule
	Charts          []ChartSpec
	Images          []ImageSpec
	Shapes          []ShapeSpec
	Slicers         []SlicerSpec
	Equations       []EquationSpec
	SmartArts       []SmartArtSpec
	EmbeddedObjects []EmbeddedObjectSpec
	PageHF          PageHeaderFooter
	PageSetup       PageSetup
	Background      string // Optional tiled background image as data URL ("data:image/...;base64,...")
	BackgroundExt   string // File extension of Background (e.g. ".png", ".jpg")
	Pivot           *PivotMeta
	// EmbeddedPivots are PivotTables placed on an existing worksheet ("Existing Worksheet" in Excel).
	EmbeddedPivots []EmbeddedPivot
	IsDashboard    bool
	KPICards       []KPICardSpec
	BigData        *BigDataTable
	Tables         []TableSpec
	DataTables     []DataTable
	Scenarios      []Scenario
	RowGroups      []OutlineGroup
	ColGroups      []OutlineGroup
	Sparklines     map[coord.CellRef]SparklineSpec
	UnlockedCells  map[coord.CellRef]bool // when Protected=true, only unlocked cells are editable
	formulas       []string               // index 0 is unused (meaning no formula)
	formulaIdx     map[string]uint32
}

// NewSheet creates an empty Sheet with a stable ID and initial name.
func NewSheet(id, name string) *Sheet {
	return &Sheet{
		ID:            id,
		Name:          name,
		Revision:      1,
		Grid:          storage.NewSparseGrid(),
		RowMeta:       make(map[int32]RowProps),
		ColMeta:       make(map[int32]ColProps),
		Comments:      make(map[coord.CellRef]string),
		Threads:       make(map[coord.CellRef]*ThreadComment),
		RichTexts:     make(map[coord.CellRef]RichText),
		Hyperlinks:    make(map[coord.CellRef]string),
		Spills:        make(map[coord.CellRef]coord.RangeRef),
		DynamicArrays: make(map[coord.CellRef]bool),
		ColumnFilters: make(map[int32]map[string]struct{}),
		Sparklines:    make(map[coord.CellRef]SparklineSpec),
		UnlockedCells: make(map[coord.CellRef]bool),
		formulas:      []string{""},
		formulaIdx:    make(map[string]uint32),
	}
}

// Touch increments the sheet revision counter so UI caches invalidate cleanly.
func (s *Sheet) Touch() {
	s.Revision++
}

const maxInternedFormulas = 16384

// InternFormula registers a raw formula string (starting with '=') and returns its FormulaID.
func (s *Sheet) InternFormula(raw string) uint32 {
	if raw == "" {
		return 0
	}
	if id, ok := s.formulaIdx[raw]; ok {
		return id
	}
	id := uint32(len(s.formulas))
	s.formulas = append(s.formulas, raw)
	if len(s.formulaIdx) < maxInternedFormulas {
		s.formulaIdx[raw] = id
	}
	return id
}

// FormulaByID returns the raw formula text for id, or "" if id is 0 or out of range.
func (s *Sheet) FormulaByID(id uint32) string {
	if id == 0 || int(id) >= len(s.formulas) {
		return ""
	}
	return s.formulas[id]
}

// RawInputAt returns the editable input string for ref (formula text if formula, else value display).
func (s *Sheet) RawInputAt(ref coord.CellRef) string {
	rec := s.Grid.GetRecord(ref)
	if rec.FormulaID != 0 {
		return s.FormulaByID(rec.FormulaID)
	}
	return s.Grid.RecordToValue(rec).DisplayString()
}

// ValueAt returns the computed/stored scalar Value at ref.
func (s *Sheet) ValueAt(ref coord.CellRef) value.Value {
	return s.Grid.GetValue(ref)
}

// RowHeight returns the pixel height of row (0 if hidden).
func (s *Sheet) RowHeight(row int32) float64 {
	if p, ok := s.RowMeta[row]; ok {
		if p.EffectiveHidden() {
			return 0
		}
		if p.Height > 0 {
			return p.Height
		}
	}
	return DefaultRowHeight
}

// SetRowHeight sets a custom height for row (<= 0 resets to default).
func (s *Sheet) SetRowHeight(row int32, height float64) {
	if row < 0 || row >= coord.MaxRows {
		return
	}
	p := s.RowMeta[row]
	if height <= 0 || height == DefaultRowHeight {
		p.Height = 0
	} else {
		p.Height = height
	}
	if p == (RowProps{}) {
		delete(s.RowMeta, row)
	} else {
		s.RowMeta[row] = p
	}
	s.SyncObjectPositions()
	s.Touch()
}

// ColWidth returns the pixel width of col (0 if hidden).
func (s *Sheet) ColWidth(col int32) float64 {
	if p, ok := s.ColMeta[col]; ok {
		if p.Hidden {
			return 0
		}
		if p.Width > 0 {
			return p.Width
		}
	}
	return DefaultColWidth
}

// SetColWidth sets a custom width for col (<= 0 resets to default).
func (s *Sheet) SetColWidth(col int32, width float64) {
	if col < 0 || col >= coord.MaxCols {
		return
	}
	p := s.ColMeta[col]
	if width <= 0 || width == DefaultColWidth {
		p.Width = 0
	} else {
		p.Width = width
	}
	if p == (ColProps{}) {
		delete(s.ColMeta, col)
	} else {
		s.ColMeta[col] = p
	}
	s.SyncObjectPositions()
	s.Touch()
}

// AddMerge merges rg after checking it does not overlap existing merges.
func (s *Sheet) AddMerge(rg coord.RangeRef) error {
	n := rg.Normalize()
	if !n.Valid() || n.Start == n.End {
		return nil
	}
	for _, existing := range s.Merges {
		if existing.Intersects(n) {
			return fmt.Errorf("%w: %s overlaps %s", ErrMergeOverlap, n, existing)
		}
	}
	s.Merges = append(s.Merges, n)
	s.Touch()
	return nil
}

// RemoveMergesIntersecting removes and returns all merged ranges overlapping rg.
func (s *Sheet) RemoveMergesIntersecting(rg coord.RangeRef) []coord.RangeRef {
	n := rg.Normalize()
	var removed []coord.RangeRef
	kept := s.Merges[:0]
	for _, m := range s.Merges {
		if m.Intersects(n) {
			removed = append(removed, m)
		} else {
			kept = append(kept, m)
		}
	}
	s.Merges = kept
	if len(removed) > 0 {
		s.Touch()
	}
	return removed
}

// FindMerge returns the merged range containing ref, if any.
func (s *Sheet) FindMerge(ref coord.CellRef) (coord.RangeRef, bool) {
	for _, m := range s.Merges {
		if m.Contains(ref) {
			return m, true
		}
	}
	return coord.RangeRef{}, false
}

// MergesInRect returns all merged ranges intersecting rect.
func (s *Sheet) MergesInRect(rect coord.RangeRef) []coord.RangeRef {
	var out []coord.RangeRef
	for _, m := range s.Merges {
		if m.Intersects(rect) {
			out = append(out, m)
		}
	}
	return out
}

// ShiftRowMeta shifts custom row metadata when rows are inserted (delta > 0) or deleted (delta < 0).
func (s *Sheet) ShiftRowMeta(atRow, delta int32) map[int32]RowProps {
	if delta == 0 || len(s.RowMeta) == 0 {
		return nil
	}
	removed := make(map[int32]RowProps)
	next := make(map[int32]RowProps, len(s.RowMeta))
	for r, props := range s.RowMeta {
		if r < atRow {
			next[r] = props
			continue
		}
		if delta < 0 && r < atRow-delta {
			removed[r] = props
			continue
		}
		nr := r + delta
		if nr >= 0 && nr < coord.MaxRows {
			next[nr] = props
		} else {
			removed[r] = props
		}
	}
	s.RowMeta = next
	return removed
}

// ShiftColMeta shifts custom column metadata when columns are inserted or deleted.
func (s *Sheet) ShiftColMeta(atCol, delta int32) map[int32]ColProps {
	if delta == 0 || len(s.ColMeta) == 0 {
		return nil
	}
	removed := make(map[int32]ColProps)
	next := make(map[int32]ColProps, len(s.ColMeta))
	for c, props := range s.ColMeta {
		if c < atCol {
			next[c] = props
			continue
		}
		if delta < 0 && c < atCol-delta {
			removed[c] = props
			continue
		}
		nc := c + delta
		if nc >= 0 && nc < coord.MaxCols {
			next[nc] = props
		} else {
			removed[c] = props
		}
	}
	s.ColMeta = next
	return removed
}

// FindEdgeCell implements Excel's Ctrl+Arrow jump along (dRow, dCol).
func (s *Sheet) FindEdgeCell(start coord.CellRef, dRow, dCol int32) coord.CellRef {
	if !start.Valid() || (dRow == 0 && dCol == 0) {
		return start
	}
	isFilled := func(r, c int32) bool {
		rec := s.Grid.GetRecord(coord.CellRef{Row: r, Col: c})
		return rec.Kind != value.KindEmpty || rec.FormulaID != 0
	}

	bounds, hasData := s.Grid.UsedBounds()
	if !hasData {
		return jumpToSheetBoundary(start, dRow, dCol)
	}

	curFilled := isFilled(start.Row, start.Col)
	nextR, nextC := start.Row+dRow, start.Col+dCol
	if !(coord.CellRef{Row: nextR, Col: nextC}).Valid() {
		return start
	}
	nextFilled := isFilled(nextR, nextC)

	if curFilled && nextFilled {
		// Walk until the last consecutive filled cell.
		r, c := nextR, nextC
		for {
			nr, nc := r+dRow, c+dCol
			if !(coord.CellRef{Row: nr, Col: nc}).Valid() || !isFilled(nr, nc) {
				return coord.CellRef{Row: r, Col: c}
			}
			r, c = nr, nc
		}
	}

	// Otherwise jump to the next filled cell in direction (dRow, dCol) within UsedBounds,
	// or to the sheet edge if none exists.
	r, c := nextR, nextC
	for r >= 0 && r < coord.MaxRows && c >= 0 && c < coord.MaxCols {
		if dRow > 0 && r > bounds.End.Row {
			return coord.CellRef{Row: coord.MaxRows - 1, Col: start.Col}
		}
		if dRow < 0 && r < bounds.Start.Row {
			return coord.CellRef{Row: 0, Col: start.Col}
		}
		if dCol > 0 && c > bounds.End.Col {
			return coord.CellRef{Row: start.Row, Col: coord.MaxCols - 1}
		}
		if dCol < 0 && c < bounds.Start.Col {
			return coord.CellRef{Row: start.Row, Col: 0}
		}
		if isFilled(r, c) {
			return coord.CellRef{Row: r, Col: c}
		}
		r += dRow
		c += dCol
	}
	return jumpToSheetBoundary(start, dRow, dCol)
}

func jumpToSheetBoundary(start coord.CellRef, dRow, dCol int32) coord.CellRef {
	switch {
	case dRow < 0:
		return coord.CellRef{Row: 0, Col: start.Col}
	case dRow > 0:
		return coord.CellRef{Row: coord.MaxRows - 1, Col: start.Col}
	case dCol < 0:
		return coord.CellRef{Row: start.Row, Col: 0}
	case dCol > 0:
		return coord.CellRef{Row: start.Row, Col: coord.MaxCols - 1}
	default:
		return start
	}
}

// ValidateSheetName enforces Excel worksheet naming constraints.
func ValidateSheetName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return fmt.Errorf("%w: empty name", ErrInvalidSheetName)
	}
	if utf8.RuneCountInString(name) > MaxSheetNameLen {
		return fmt.Errorf("%w: exceeds %d characters", ErrInvalidSheetName, MaxSheetNameLen)
	}
	if strings.HasPrefix(name, "'") || strings.HasSuffix(name, "'") {
		return fmt.Errorf("%w: cannot start or end with single quote", ErrInvalidSheetName)
	}
	if strings.ContainsAny(name, `\/*?[]:`) {
		return fmt.Errorf("%w: contains forbidden character", ErrInvalidSheetName)
	}
	return nil
}
