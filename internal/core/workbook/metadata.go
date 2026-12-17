package workbook

import (
	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
)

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
	CFTopN       CFRuleKind = "top_n"
	CFAboveAvg   CFRuleKind = "above_avg"
	CFTimePeriod CFRuleKind = "time_period"
)

// CFRule defines one conditional formatting rule persisted on a Sheet.
type CFRule struct {
	ID         string         `json:"id"`
	Range      coord.RangeRef `json:"range"`
	Kind       CFRuleKind     `json:"kind"`
	Val1       float64        `json:"val1,omitempty"`
	Val2       float64        `json:"val2,omitempty"`
	Text       string         `json:"text,omitempty"`
	BgColor    string         `json:"bgColor,omitempty"`
	TextColor  string         `json:"textColor,omitempty"`
	MinColor   string         `json:"minColor,omitempty"`
	MidColor   string         `json:"midColor,omitempty"`
	MaxColor   string         `json:"maxColor,omitempty"`
	BarColor   string         `json:"barColor,omitempty"`
	Priority   int            `json:"priority,omitempty"`
	StopIfTrue bool           `json:"stopIfTrue,omitempty"`
	Percent    bool           `json:"percent,omitempty"`
	Bottom     bool           `json:"bottom,omitempty"`
	Below      bool           `json:"below,omitempty"`
	EqualAvg   bool           `json:"equalAvg,omitempty"`
	TimePeriod string         `json:"timePeriod,omitempty"`
}

// ValidationKind defines the constraint type for Data Validation.
type ValidationKind string

// Supported Data Validation constraint kinds.
const (
	ValList          ValidationKind = "list"
	ValRange         ValidationKind = "range"
	ValNumberBetween ValidationKind = "number_between"
	ValTextLenMax    ValidationKind = "text_len_max"

	// Excel's full Allow list. Operator/Formula1/Formula2 drive the comparison.
	ValAny        ValidationKind = "any"
	ValWhole      ValidationKind = "whole"
	ValDecimal    ValidationKind = "decimal"
	ValDate       ValidationKind = "date"
	ValTime       ValidationKind = "time"
	ValTextLength ValidationKind = "text_length"
	ValCustom     ValidationKind = "custom"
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
	ErrorTitle    string          `json:"errorTitle,omitempty"`

	// Operator is between, notBetween, equal, notEqual, greaterThan, lessThan,
	// greaterThanOrEqual or lessThanOrEqual (empty means between).
	Operator string `json:"operator,omitempty"`
	// Formula1/Formula2 are the operands: a constant, a cell reference or a formula (without "=").
	Formula1 string `json:"formula1,omitempty"`
	Formula2 string `json:"formula2,omitempty"`
	// InputTitle/InputMessage are shown when the cell is selected (Input Message tab).
	InputTitle   string `json:"inputTitle,omitempty"`
	InputMessage string `json:"inputMessage,omitempty"`
	// AlertStyle is stop (default), warning or information.
	AlertStyle string `json:"alertStyle,omitempty"`
	// NoErrorAlert turns off "Show error alert after invalid data is entered".
	NoErrorAlert bool `json:"noErrorAlert,omitempty"`
	// HideDropdown turns off the in-cell dropdown of a list rule.
	HideDropdown bool `json:"hideDropdown,omitempty"`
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
	// ChartCombo combines vertical columns (left axis) with a line series (right axis).
	ChartCombo ChartType = "combo"
	// ChartWaterfall plots running cumulative positive/negative changes.
	ChartWaterfall ChartType = "waterfall"
	// ChartPareto plots descending bars with a cumulative percentage curve on the right axis.
	ChartPareto ChartType = "pareto"
	// ChartHistogram bins numeric observations into frequency intervals.
	ChartHistogram ChartType = "histogram"
	// ChartBoxWhisker plots quartiles, whiskers, mean and outliers per series.
	ChartBoxWhisker ChartType = "boxWhisker"
	// ChartColumnStacked100 stacks vertical columns normalised to 100 % per category.
	ChartColumnStacked100 ChartType = "columnStacked100"
	// ChartBarStacked100 stacks horizontal bars normalised to 100 % per category.
	ChartBarStacked100 ChartType = "barStacked100"
	// ChartAreaStacked stacks filled areas on top of each other.
	ChartAreaStacked ChartType = "areaStacked"
	// ChartRadar plots every category on its own spoke.
	ChartRadar ChartType = "radar"
	// ChartFunnel plots descending centred bars.
	ChartFunnel ChartType = "funnel"
	// ChartBubble plots X, Y and a size series.
	ChartBubble ChartType = "bubble"
)

// ValidChartType reports whether t is one of the supported chart types.
func ValidChartType(t ChartType) bool {
	switch t {
	case ChartLine, ChartBar, ChartColumn, ChartPie, ChartScatter,
		ChartColumnStacked, ChartBarStacked, ChartArea, ChartDoughnut,
		ChartCombo, ChartWaterfall, ChartPareto, ChartHistogram, ChartBoxWhisker,
		ChartColumnStacked100, ChartBarStacked100, ChartAreaStacked, ChartRadar, ChartFunnel, ChartBubble:
		return true
	}
	return false
}

// ChartSpec persists a live chart bound to a cell range on SheetID.
type ChartSpec struct {
	ID             string         `json:"id"`
	SheetID        string         `json:"sheetId"`
	Title          string         `json:"title"`
	Type           ChartType      `json:"type"`
	DataRange      coord.RangeRef `json:"dataRange"`
	Anchor         *coord.CellRef `json:"anchor,omitempty"`
	OffX           float64        `json:"offX,omitempty"`
	OffY           float64        `json:"offY,omitempty"`
	X              float64        `json:"x"`
	Y              float64        `json:"y"`
	Width          float64        `json:"width"`
	Height         float64        `json:"height"`
	ShowDataLabels bool           `json:"showDataLabels,omitempty"`
	ShowTrendline  bool           `json:"showTrendline,omitempty"`
	SecondaryAxis  bool           `json:"secondaryAxis,omitempty"`
	// FirstRowData means DataRange has no header row: its first row is data (series are "Series n").
	FirstRowData bool `json:"firstRowData,omitempty"`
	// FirstColData means DataRange has no category column: its first column is a data series and
	// categories are 1..n.
	FirstColData bool `json:"firstColData,omitempty"`
}

// PivotValueField describes one aggregated value column in Pivot Tables v3.
type PivotValueField struct {
	Col    int32  `json:"col"`
	Agg    string `json:"agg,omitempty"`
	Label  string `json:"label,omitempty"`
	ShowAs string `json:"showAs,omitempty"`
}

// PivotCalcField defines a calculated measure evaluated over bucket totals (e.g. "Profit = Revenue - Cost").
type PivotCalcField struct {
	Name    string `json:"name"`
	Formula string `json:"formula"`
}

// PivotMeta remembers how a Pivot Table sheet was generated so it can be refreshed in 1 click.
type PivotMeta struct {
	SourceSheetID  string             `json:"sourceSheetId"`
	SourceRange    coord.RangeRef     `json:"sourceRange"`
	SourceTable    string             `json:"sourceTable,omitempty"`
	RowFieldCol    int32              `json:"rowFieldCol"`
	SubRowFieldCol int32              `json:"subRowFieldCol"` // -1 when single row level
	ColFieldCol    int32              `json:"colFieldCol"`
	ValueFieldCol  int32              `json:"valueFieldCol"`
	RowFieldCols   []int32            `json:"rowFieldCols,omitempty"`
	ColFieldCols   []int32            `json:"colFieldCols,omitempty"`
	ValueFields    []PivotValueField  `json:"valueFields,omitempty"`
	CalcFields     []PivotCalcField   `json:"calcFields,omitempty"`
	SortByCol      int                `json:"sortByCol,omitempty"` // -1 or 0 = default key order, >0 = 1-based value/row output column
	SortDesc       bool               `json:"sortDesc,omitempty"`
	FilterFieldCol int32              `json:"filterFieldCol"` // -1 when no report filter
	FilterValue    string             `json:"filterValue,omitempty"`
	Agg            string             `json:"agg"`
	ShowAs         string             `json:"showAs,omitempty"`        // "", "pct_grand", "pct_row", "pct_col"
	DateGroup      string             `json:"dateGroup,omitempty"`     // "", "year", "quarter", "month"
	SlicerFilters  map[int32][]string `json:"slicerFilters,omitempty"` // relative source col -> allowed display values
}

// EmbeddedPivot is a PivotTable whose output lives in a rectangle of a regular worksheet.
type EmbeddedPivot struct {
	ID     string         `json:"id"`
	Anchor coord.CellRef  `json:"anchor"`
	Extent coord.RangeRef `json:"extent"` // cells written by the last refresh
	Meta   PivotMeta      `json:"meta"`
}

// ClonePivots deep-copies a slice of embedded pivots.
func ClonePivots(in []EmbeddedPivot) []EmbeddedPivot {
	if in == nil {
		return nil
	}
	out := make([]EmbeddedPivot, len(in))
	copy(out, in)
	return out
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
	OffX    float64       `json:"offX,omitempty"`
	OffY    float64       `json:"offY,omitempty"`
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

// PresetShapeKinds are further DrawingML preset geometries offered by the shapes gallery.
// The kind string is the OOXML preset name, so it round-trips through .xlsx as is.
var PresetShapeKinds = []ShapeKind{
	"triangle", "rtTriangle", "diamond", "pentagon", "hexagon", "octagon", "parallelogram", "trapezoid",
	"star4", "star5", "star6", "star8", "plus", "can", "frame",
	"cloud", "heart", "lightningBolt", "sun", "moon", "donut", "cube", "foldedCorner", "bevel",
	"leftArrow", "upArrow", "downArrow", "leftRightArrow", "upDownArrow", "quadArrow", "chevron", "homePlate",
	"wedgeRectCallout", "wedgeRoundRectCallout", "wedgeEllipseCallout", "cloudCallout",
	"flowChartProcess", "flowChartDecision", "flowChartInputOutput", "flowChartTerminator",
	"flowChartDocument", "flowChartPredefinedProcess", "flowChartPreparation", "flowChartConnector",
	"flowChartDelay", "flowChartDisplay", "flowChartExtract", "flowChartOr",
	"flowChartSummingJunction", "flowChartSort", "flowChartAlternateProcess",
}

// ValidShapeKind reports whether k is a supported drawing object kind.
func ValidShapeKind(k ShapeKind) bool {
	switch k {
	case ShapeTextBox, ShapeRect, ShapeRoundRect, ShapeEllipse, ShapeArrow, ShapeLine:
		return true
	}
	for _, p := range PresetShapeKinds {
		if p == k {
			return true
		}
	}
	return false
}

// ShapeSpec is a floating drawing object (text box, rectangle, arrow, …) persisted in .xlsx drawings.
type ShapeSpec struct {
	ID       string         `json:"id"`
	Kind     ShapeKind      `json:"kind"`
	Anchor   *coord.CellRef `json:"anchor,omitempty"`
	OffX     float64        `json:"offX,omitempty"`
	OffY     float64        `json:"offY,omitempty"`
	X        float64        `json:"x"`
	Y        float64        `json:"y"`
	Width    float64        `json:"width"`
	Height   float64        `json:"height"`
	Text     string         `json:"text,omitempty"`
	Fill     string         `json:"fill,omitempty"`  // "#RRGGBB" or "" for none
	Line     string         `json:"line,omitempty"`  // outline colour, "" for none
	Color    string         `json:"color,omitempty"` // text colour
	FontSize float64        `json:"fontSize,omitempty"`
	Bold     bool           `json:"bold,omitempty"`
	Italic   bool           `json:"italic,omitempty"`
	Align    string         `json:"align,omitempty"` // left, center, right
	GroupID  string         `json:"groupId,omitempty"`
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
	ID           string         `json:"id"`
	Kind         SlicerKind     `json:"kind"`
	TableName    string         `json:"tableName"`
	PivotSheetID string         `json:"pivotSheetId,omitempty"` // non-empty when slicer filters a Pivot Table sheet
	Field        string         `json:"field"`
	Caption      string         `json:"caption"`
	Anchor       *coord.CellRef `json:"anchor,omitempty"`
	OffX         float64        `json:"offX,omitempty"`
	OffY         float64        `json:"offY,omitempty"`
	X            float64        `json:"x"`
	Y            float64        `json:"y"`
	Width        float64        `json:"width"`
	Height       float64        `json:"height"`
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

// PaperSizes are the page sizes offered by Page Layout → Size, with their Excel paperSize codes and size in inches.
var PaperSizes = map[string]struct {
	Code          int
	Width, Height float64
}{
	"A4":     {9, 8.27, 11.69},
	"A3":     {8, 11.69, 16.54},
	"A5":     {11, 5.83, 8.27},
	"Letter": {1, 8.5, 11},
	"Legal":  {5, 8.5, 14},
}

// PageMargins are print margins in inches, as Excel stores them.
type PageMargins struct {
	Top    float64 `json:"top"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
	Right  float64 `json:"right"`
	Header float64 `json:"header"`
	Footer float64 `json:"footer"`
}

// Margin presets of Page Layout → Margins (Excel's "Normal", "Wide", "Narrow").
var (
	MarginsNormal = PageMargins{Top: 0.75, Bottom: 0.75, Left: 0.7, Right: 0.7, Header: 0.3, Footer: 0.3}
	MarginsWide   = PageMargins{Top: 1, Bottom: 1, Left: 1, Right: 1, Header: 0.5, Footer: 0.5}
	MarginsNarrow = PageMargins{Top: 0.75, Bottom: 0.75, Left: 0.25, Right: 0.25, Header: 0.3, Footer: 0.3}
)

// PageSetup is a sheet's print layout (Page Layout tab), persisted in .xlsx.
// The zero value means "never configured": printing then uses OpenGrid's office defaults.
type PageSetup struct {
	Custom    bool        `json:"custom"`
	Landscape bool        `json:"landscape"`
	Paper     string      `json:"paper"` // key of PaperSizes; "" = A4
	Margins   PageMargins `json:"margins"`
	// Scale is the print zoom in percent (10..400, 0 = 100). Ignored when FitToPage is set.
	Scale     int  `json:"scale"`
	FitToPage bool `json:"fitToPage"`
	FitWidth  int  `json:"fitWidth"`  // pages across, 0 = automatic
	FitHeight int  `json:"fitHeight"` // pages down, 0 = automatic
	// PrintArea limits printing to a range; nil prints the used range.
	PrintArea *coord.RangeRef `json:"printArea,omitempty"`
	// TitleRows / TitleCols repeat on every printed page (inclusive 0-based spans).
	TitleRows      *[2]int32 `json:"titleRows,omitempty"`
	TitleCols      *[2]int32 `json:"titleCols,omitempty"`
	PrintGridlines bool      `json:"printGridlines"`
	PrintHeadings  bool      `json:"printHeadings"`
	CenterH        bool      `json:"centerH"`
	CenterV        bool      `json:"centerV"`
	// RowBreaks / ColBreaks are manual page breaks: a new page starts at each listed row / column.
	RowBreaks []int32 `json:"rowBreaks"`
	ColBreaks []int32 `json:"colBreaks"`
}

// EffectiveMargins returns the margins to print with (Normal when unset).
func (p PageSetup) EffectiveMargins() PageMargins {
	if p.Margins == (PageMargins{}) {
		return MarginsNormal
	}
	return p.Margins
}

// Clone returns a deep copy.
func (p PageSetup) Clone() PageSetup {
	out := p
	if p.PrintArea != nil {
		rg := *p.PrintArea
		out.PrintArea = &rg
	}
	if p.TitleRows != nil {
		t := *p.TitleRows
		out.TitleRows = &t
	}
	if p.TitleCols != nil {
		t := *p.TitleCols
		out.TitleCols = &t
	}
	out.RowBreaks = append([]int32(nil), p.RowBreaks...)
	out.ColBreaks = append([]int32(nil), p.ColBreaks...)
	return out
}

// ThreadReply is a single follow-up message in an Excel 365 threaded comment.
type ThreadReply struct {
	ID        string `json:"id"`
	Author    string `json:"author"`
	Text      string `json:"text"`
	CreatedAt string `json:"createdAt"`
}

// ThreadComment represents a modern threaded discussion attached to a cell.
// Legacy single-string Notes remain on Sheet.Comments.
type ThreadComment struct {
	ID        string        `json:"id"`
	Author    string        `json:"author"`
	Text      string        `json:"text"`
	CreatedAt string        `json:"createdAt"`
	Resolved  bool          `json:"resolved,omitempty"`
	Replies   []ThreadReply `json:"replies,omitempty"`
}

// Clone returns a deep copy of a ThreadComment.
func (tc *ThreadComment) Clone() *ThreadComment {
	if tc == nil {
		return nil
	}
	cp := *tc
	if len(tc.Replies) > 0 {
		cp.Replies = make([]ThreadReply, len(tc.Replies))
		copy(cp.Replies, tc.Replies)
	}
	return &cp
}

// CloneThreads returns a deep copy of a sheet's threaded comment map.
func CloneThreads(src map[coord.CellRef]*ThreadComment) map[coord.CellRef]*ThreadComment {
	out := make(map[coord.CellRef]*ThreadComment, len(src))
	for k, v := range src {
		if v != nil {
			out[k] = v.Clone()
		}
	}
	return out
}

// NamedCellStyle represents a named reusable style in the Cell Styles gallery (saved in .xlsx <cellStyles>).
type NamedCellStyle struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Category  string      `json:"category"`
	BuiltIn   bool        `json:"builtIn"`
	BuiltInID int         `json:"builtInId,omitempty"`
	Style     style.Style `json:"style"`
}
