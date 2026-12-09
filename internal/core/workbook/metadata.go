package workbook

import "opengrid/internal/core/coord"

// CFRuleKind identifies a conditional formatting rule type.
type CFRuleKind string

// Supported conditional formatting rule kinds.
const (
	CFGreater    CFRuleKind = "greater"
	CFLess       CFRuleKind = "less"
	CFBetween    CFRuleKind = "between"
	CFEqual      CFRuleKind = "equal"
	CFContains   CFRuleKind = "contains"
	CFDuplicates CFRuleKind = "duplicates"
	CFColorScale CFRuleKind = "color_scale"
	CFDataBar    CFRuleKind = "data_bar"
	CFFormula    CFRuleKind = "formula"
	CFIconSet    CFRuleKind = "icon_set"
)

// CFRule defines one conditional formatting rule persisted on a Sheet.
type CFRule struct {
	ID        string         `json:"id"`
	Range     coord.RangeRef `json:"range"`
	Kind      CFRuleKind     `json:"kind"`
	Val1      float64        `json:"val1,omitempty"`
	Val2      float64        `json:"val2,omitempty"`
	Text      string         `json:"text,omitempty"`
	BgColor   string         `json:"bgColor,omitempty"`
	TextColor string         `json:"textColor,omitempty"`
	MinColor  string         `json:"minColor,omitempty"`
	MidColor  string         `json:"midColor,omitempty"`
	MaxColor  string         `json:"maxColor,omitempty"`
	BarColor  string         `json:"barColor,omitempty"`
}

// ValidationKind defines the constraint type for Data Validation.
type ValidationKind string

// Supported Data Validation constraint kinds.
const (
	ValList          ValidationKind = "list"
	ValRange         ValidationKind = "range"
	ValNumberBetween ValidationKind = "number_between"
	ValTextLenMax    ValidationKind = "text_len_max"
)

// ValidationRule enforces allowed cell inputs and optionally renders an in-cell dropdown.
type ValidationRule struct {
	ID            string          `json:"id"`
	Range         coord.RangeRef  `json:"range"`
	Kind          ValidationKind  `json:"kind"`
	Options       []string        `json:"options,omitempty"`
	SourceSheetID string          `json:"sourceSheetId,omitempty"`
	SourceRange   *coord.RangeRef `json:"sourceRange,omitempty"`
	Min           float64         `json:"min,omitempty"`
	Max           float64         `json:"max,omitempty"`
	AllowBlank    bool            `json:"allowBlank"`
	Strict        bool            `json:"strict"`
	ErrorMessage  string          `json:"errorMessage,omitempty"`
}

// ChartType identifies the visualization style of an embedded chart.
type ChartType string

// Supported embedded chart types.
const (
	ChartLine    ChartType = "line"
	ChartBar     ChartType = "bar"
	ChartColumn  ChartType = "column"
	ChartPie     ChartType = "pie"
	ChartScatter ChartType = "scatter"
	// ChartColumnStacked stacks series on top of each other in vertical columns.
	ChartColumnStacked ChartType = "columnStacked"
	// ChartBarStacked stacks series in horizontal bars.
	ChartBarStacked ChartType = "barStacked"
	// ChartArea fills the area below each line series.
	ChartArea ChartType = "area"
	// ChartDoughnut is a pie with a hole in the middle.
	ChartDoughnut ChartType = "doughnut"
)

// ValidChartType reports whether t is one of the supported chart types.
func ValidChartType(t ChartType) bool {
	switch t {
	case ChartLine, ChartBar, ChartColumn, ChartPie, ChartScatter,
		ChartColumnStacked, ChartBarStacked, ChartArea, ChartDoughnut:
		return true
	}
	return false
}

// ChartSpec persists a live chart bound to a cell range on SheetID.
type ChartSpec struct {
	ID        string         `json:"id"`
	SheetID   string         `json:"sheetId"`
	Title     string         `json:"title"`
	Type      ChartType      `json:"type"`
	DataRange coord.RangeRef `json:"dataRange"`
	X         float64        `json:"x"`
	Y         float64        `json:"y"`
	Width     float64        `json:"width"`
	Height    float64        `json:"height"`
}

// PivotMeta remembers how a Pivot Table sheet was generated so it can be refreshed in 1 click.
type PivotMeta struct {
	SourceSheetID  string         `json:"sourceSheetId"`
	SourceRange    coord.RangeRef `json:"sourceRange"`
	RowFieldCol    int32          `json:"rowFieldCol"`
	SubRowFieldCol int32          `json:"subRowFieldCol"` // -1 when single row level
	ColFieldCol    int32          `json:"colFieldCol"`
	ValueFieldCol  int32          `json:"valueFieldCol"`
	FilterFieldCol int32          `json:"filterFieldCol"` // -1 when no report filter
	FilterValue    string         `json:"filterValue,omitempty"`
	Agg            string         `json:"agg"`
	ShowAs         string         `json:"showAs,omitempty"`    // "", "pct_grand", "pct_row", "pct_col"
	DateGroup      string         `json:"dateGroup,omitempty"` // "", "year", "quarter", "month"
}

// TableSpec defines a Structured Table (e.g. Table1) on a Sheet for structured references like Table1[@Price].
type TableSpec struct {
	Name           string         `json:"name"`
	Range          coord.RangeRef `json:"range"`
	HasHeaderRow   bool           `json:"hasHeaderRow"`
	HasTotalRow    bool           `json:"hasTotalRow"`
	ShowRowStripes bool           `json:"showRowStripes"`
	AccentColor    string         `json:"accentColor,omitempty"`
}

// ImageSpec stores an embedded picture/logo rendered as an overlay on a Sheet and persisted in .xlsx.
type ImageSpec struct {
	ID      string        `json:"id"`
	Anchor  coord.CellRef `json:"anchor"`
	X       float64       `json:"x"`
	Y       float64       `json:"y"`
	Width   float64       `json:"width"`
	Height  float64       `json:"height"`
	DataURL string        `json:"dataUrl"`
	Ext     string        `json:"ext"` // e.g. ".png", ".jpg"
}

// OutlineGroup represents a collapsible row or column group (+/- in the margin).
type OutlineGroup struct {
	ID        string `json:"id"`
	Start     int32  `json:"start"`
	End       int32  `json:"end"`
	Collapsed bool   `json:"collapsed"`
}

// SparklineType identifies a mini in-cell sparkline chart style.
type SparklineType string

// Supported in-cell sparkline types.
const (
	SparklineLine    SparklineType = "line"
	SparklineColumn  SparklineType = "column"
	SparklineWinLoss SparklineType = "winloss"
)

// SparklineSpec binds an in-cell mini chart to a numeric DataRange.
type SparklineSpec struct {
	Cell      coord.CellRef  `json:"cell"`
	DataRange coord.RangeRef `json:"dataRange"`
	Type      SparklineType  `json:"type"`
	Color     string         `json:"color,omitempty"`
}

// ShapeKind identifies a drawing object kind on the sheet's floating layer.
type ShapeKind string

// Supported floating drawing shape kinds.
const (
	ShapeTextBox   ShapeKind = "textbox"
	ShapeRect      ShapeKind = "rect"
	ShapeRoundRect ShapeKind = "roundRect"
	ShapeEllipse   ShapeKind = "ellipse"
	ShapeArrow     ShapeKind = "rightArrow"
	ShapeLine      ShapeKind = "line"
)

// ValidShapeKind reports whether k is a supported drawing object kind.
func ValidShapeKind(k ShapeKind) bool {
	switch k {
	case ShapeTextBox, ShapeRect, ShapeRoundRect, ShapeEllipse, ShapeArrow, ShapeLine:
		return true
	}
	return false
}

// ShapeSpec is a floating drawing object (text box, rectangle, arrow, …) persisted in .xlsx drawings.
type ShapeSpec struct {
	ID       string    `json:"id"`
	Kind     ShapeKind `json:"kind"`
	X        float64   `json:"x"`
	Y        float64   `json:"y"`
	Width    float64   `json:"width"`
	Height   float64   `json:"height"`
	Text     string    `json:"text,omitempty"`
	Fill     string    `json:"fill,omitempty"`  // "#RRGGBB" or "" for none
	Line     string    `json:"line,omitempty"`  // outline colour, "" for none
	Color    string    `json:"color,omitempty"` // text colour
	FontSize float64   `json:"fontSize,omitempty"`
	Bold     bool      `json:"bold,omitempty"`
	Italic   bool      `json:"italic,omitempty"`
	Align    string    `json:"align,omitempty"` // left, center, right
}

// SlicerKind distinguishes value slicers from date timelines.
type SlicerKind string

// Supported slicer and timeline kinds.
const (
	SlicerValues   SlicerKind = "slicer"
	SlicerTimeline SlicerKind = "timeline"
)

// SlicerSpec is a button panel that filters a structured table by one of its columns.
// It references the table and field by name so it survives row/column inserts.
type SlicerSpec struct {
	ID        string     `json:"id"`
	Kind      SlicerKind `json:"kind"`
	TableName string     `json:"tableName"`
	Field     string     `json:"field"`
	Caption   string     `json:"caption"`
	X         float64    `json:"x"`
	Y         float64    `json:"y"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	// Timeline state: selected inclusive period as "YYYY-MM" (empty = all), and zoom level.
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
	Level string `json:"level,omitempty"` // "month", "quarter", "year"
}

// PageHeaderFooter keeps print header/footer codes in Excel syntax (&L, &C, &R, &P, &N, &D, &T, &A, &F).
type PageHeaderFooter struct {
	Header string `json:"header,omitempty"`
	Footer string `json:"footer,omitempty"`
}
