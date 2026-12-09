package workbook

import "opengrid/internal/core/coord"

// CFRuleKind identifies a conditional formatting rule type.
type CFRuleKind string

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

const (
	ChartLine    ChartType = "line"
	ChartBar     ChartType = "bar"
	ChartColumn  ChartType = "column"
	ChartPie     ChartType = "pie"
	ChartScatter ChartType = "scatter"
)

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
