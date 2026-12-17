// Package style defines deduplicated, immutable cell styles (font, fill, borders, alignment, number format).
package style

// DefaultStyleID is the immutable index of the default cell style.
const DefaultStyleID uint32 = 0

// HAlign controls horizontal cell text alignment.
type HAlign uint8

// Horizontal alignment modes.
const (
	// HAlignAuto aligns numbers/booleans right, text left, errors center.
	HAlignAuto HAlign = iota
	HAlignLeft
	HAlignCenter
	HAlignRight
)

// VAlign controls vertical cell text alignment.
type VAlign uint8

// Vertical alignment modes.
const (
	VAlignMiddle VAlign = iota
	VAlignTop
	VAlignBottom
)

// BorderLine defines a border stroke style.
type BorderLine uint8

// Supported cell border stroke styles.
const (
	BorderNone BorderLine = iota
	BorderThin
	BorderMedium
	BorderThick
	BorderDashed
	BorderDotted
	BorderDouble
)

// BorderSide describes one edge of a cell border.
type BorderSide struct {
	Line  BorderLine `json:"line,omitempty"`
	Color string     `json:"color,omitempty"`
	// Theme preserves the original theme palette reference of the border colour.
	Theme ThemeColor `json:"theme,omitempty"`
}

// Borders groups all four cell border edges.
type Borders struct {
	Top    BorderSide `json:"top,omitempty"`
	Right  BorderSide `json:"right,omitempty"`
	Bottom BorderSide `json:"bottom,omitempty"`
	Left   BorderSide `json:"left,omitempty"`
}

// Underline style constants matching OOXML / Excel font underline modes.
const (
	UnderlineNone             = ""
	UnderlineSingle           = "single"
	UnderlineDouble           = "double"
	UnderlineSingleAccounting = "singleAccounting"
	UnderlineDoubleAccounting = "doubleAccounting"
)

// ThemeColor references a workbook theme palette slot with an OOXML tint.
// Slot is 0 when the colour is a literal RGB value, otherwise OOXML theme index + 1
// (so 1 = lt1, 2 = dk1, ..., 5 = accent1). Tint is in the OOXML -1..1 range.
type ThemeColor struct {
	Slot int8    `json:"slot,omitempty"`
	Tint float64 `json:"tint,omitempty"`
}

// Set reports whether the colour came from a theme palette entry.
func (t ThemeColor) Set() bool { return t.Slot != 0 }

// Font describes typography attributes of a cell.
type Font struct {
	Family         string  `json:"family,omitempty"`
	Size           float32 `json:"size,omitempty"`
	Bold           bool    `json:"bold,omitempty"`
	Italic         bool    `json:"italic,omitempty"`
	Underline      bool    `json:"underline,omitempty"`
	UnderlineStyle string  `json:"underlineStyle,omitempty"` // "", "single", "double", "singleAccounting", "doubleAccounting"
	Strikethrough  bool    `json:"strikethrough,omitempty"`
	Color          string  `json:"color,omitempty"`
	// Theme preserves the original theme palette reference (with tint) so re-saved files
	// follow the workbook theme in Excel instead of being frozen to a literal RGB colour.
	Theme ThemeColor `json:"theme,omitempty"`
}

// EffectiveUnderline returns the canonical OOXML underline mode ("", "single", "double",
// "singleAccounting", "doubleAccounting"), honoring legacy Underline=true as "single".
func (f Font) EffectiveUnderline() string {
	switch f.UnderlineStyle {
	case UnderlineSingle, UnderlineDouble, UnderlineSingleAccounting, UnderlineDoubleAccounting:
		return f.UnderlineStyle
	}
	if f.Underline {
		return UnderlineSingle
	}
	return UnderlineNone
}

// Alignment describes text placement, rotation, and wrapping inside a cell.
type Alignment struct {
	Horizontal HAlign `json:"h,omitempty"`
	Vertical   VAlign `json:"v,omitempty"`
	WrapText   bool   `json:"wrap,omitempty"`
	Indent     uint8  `json:"indent,omitempty"`
	Rotation   int16  `json:"rot,omitempty"` // degrees: -90..90
}

// Style is a comparable, immutable cell style descriptor.
type Style struct {
	Font      Font       `json:"font,omitempty"`
	FillColor string     `json:"fill,omitempty"`
	FillTheme ThemeColor `json:"fillTheme,omitempty"`
	Borders   Borders    `json:"borders,omitempty"`
	Align     Alignment  `json:"align,omitempty"`
	NumFmt    string     `json:"numFmt,omitempty"`
}

// Table stores deduplicated styles indexed by uint32 StyleID.
type Table struct {
	styles []Style
	index  map[Style]uint32
}

// NewTable creates a StyleTable pre-populated with DefaultStyleID (0).
func NewTable() *Table {
	def := Style{}
	return &Table{
		styles: []Style{def},
		index:  map[Style]uint32{def: DefaultStyleID},
	}
}

// Intern returns the existing StyleID for s or registers a new one.
func (t *Table) Intern(s Style) uint32 {
	if id, ok := t.index[s]; ok {
		return id
	}
	id := uint32(len(t.styles))
	t.styles = append(t.styles, s)
	t.index[s] = id
	return id
}

// Get returns the Style for id, falling back to the default style if out of range.
func (t *Table) Get(id uint32) Style {
	if int(id) >= len(t.styles) {
		return t.styles[DefaultStyleID]
	}
	return t.styles[id]
}

// Len returns the total number of distinct styles in the table.
func (t *Table) Len() int {
	return len(t.styles)
}

// All returns a snapshot slice of all styles indexed by their StyleID.
func (t *Table) All() []Style {
	out := make([]Style, len(t.styles))
	copy(out, t.styles)
	return out
}
