// Package dto defines JSON-serializable data transfer objects exchanged across the Wails IPC boundary.
package dto

import (
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/workbook"
)

// SheetTab describes a worksheet tab in the bottom tab bar.
type SheetTab struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	TabColor string `json:"tabColor,omitempty"`
	IsPivot  bool   `json:"isPivot,omitempty"`
	Hidden   bool   `json:"hidden,omitempty"`
}

// WorkbookMeta holds document-level metadata synchronized with the UI chrome.
type WorkbookMeta struct {
	FilePath      string     `json:"filePath"`
	FileName      string     `json:"fileName"`
	ActiveSheetID string     `json:"activeSheetId"`
	Sheets        []SheetTab `json:"sheets"`
	Dirty         bool       `json:"dirty"`
	CanUndo       bool       `json:"canUndo"`
	CanRedo       bool       `json:"canRedo"`
	UndoLabel     string     `json:"undoLabel"`
	RedoLabel     string     `json:"redoLabel"`
	AutoRecalc    bool       `json:"autoRecalc"`
	IterativeCalc bool       `json:"iterativeCalc"`
}

// ViewportRequest requests visible cells and layout geometry for a rectangular viewport.
type ViewportRequest struct {
	SheetID  string `json:"sheetId"`
	StartRow int32  `json:"startRow"`
	EndRow   int32  `json:"endRow"`
	StartCol int32  `json:"startCol"`
	EndCol   int32  `json:"endCol"`
}

// SparklineDTO delivers evaluated numeric points for an in-cell mini chart.
type SparklineDTO struct {
	Type   string    `json:"type"`
	Color  string    `json:"color,omitempty"`
	Values []float64 `json:"values"`
}

// CellDTO is the compact cell payload sent to the Canvas renderer.
type CellDTO struct {
	Row         int32               `json:"r"`
	Col         int32               `json:"c"`
	Display     string              `json:"d"`
	Raw         string              `json:"raw,omitempty"`
	Kind        uint8               `json:"k"`
	StyleID     uint32              `json:"s,omitempty"`
	Formula     bool                `json:"f,omitempty"`
	Comment     string              `json:"cm,omitempty"`
	Hyperlink   string              `json:"hl,omitempty"`
	CF          *analysis.CFOverlay `json:"cf,omitempty"`
	Sparkline   *SparklineDTO       `json:"sp,omitempty"`
	HasDropdown bool                `json:"dd,omitempty"`
}

// TraceResult holds same-sheet formula audit arrows for a cell.
type TraceResult struct {
	Origin     coord.CellRef   `json:"origin"`
	Precedents []coord.CellRef `json:"precedents"`
	Dependents []coord.CellRef `json:"dependents"`
}

// MergeDTO describes a rectangular range (used for merges and AutoFilter headers).
type MergeDTO struct {
	R1 int32 `json:"r1"`
	C1 int32 `json:"c1"`
	R2 int32 `json:"r2"`
	C2 int32 `json:"c2"`
}

// ViewportResponse delivers the sparse cells, styles, and axis overrides needed to render one frame.
type ViewportResponse struct {
	SheetID    string                  `json:"sheetId"`
	Revision   uint64                  `json:"revision"`
	Cells      []CellDTO               `json:"cells"`
	Styles     map[uint32]style.Style  `json:"styles"`
	ColWidths  map[int32]float64       `json:"colWidths"`
	RowHeights map[int32]float64       `json:"rowHeights"`
	Merges     []MergeDTO              `json:"merges"`
	AutoFilter *MergeDTO               `json:"autoFilter,omitempty"`
	RowGroups  []workbook.OutlineGroup `json:"rowGroups,omitempty"`
	ColGroups  []workbook.OutlineGroup `json:"colGroups,omitempty"`
	Tables     []workbook.TableSpec    `json:"tables,omitempty"`
	Images     []workbook.ImageSpec    `json:"images,omitempty"`
	Protected  bool                    `json:"protected,omitempty"`
	FreezeRows int32                   `json:"freezeRows"`
	FreezeCols int32                   `json:"freezeCols"`
	UsedEndRow int32                   `json:"usedEndRow"`
	UsedEndCol int32                   `json:"usedEndCol"`
}

// MutationResponse is returned after any command mutating the workbook.
type MutationResponse struct {
	Meta         WorkbookMeta `json:"meta"`
	Revision     uint64       `json:"revision"`
	FullViewport bool         `json:"fullViewport"`
}

// SelectionStats holds quick aggregates shown in the bottom status bar.
type SelectionStats struct {
	Count    int     `json:"count"`
	NumCount int     `json:"numCount"`
	Sum      float64 `json:"sum"`
	Average  float64 `json:"average"`
	Min      float64 `json:"min"`
	Max      float64 `json:"max"`
}

// ClipboardPayload carries TSV (evaluated display values for external apps),
// RawTSV (raw formulas for internal paste), and HTML table markup.
type ClipboardPayload struct {
	TSV    string `json:"tsv"`
	RawTSV string `json:"rawTsv"`
	HTML   string `json:"html"`
}

// StylePatch describes partial style fields toggled or set from the formatting toolbar.
type StylePatch struct {
	FontFamily    *string  `json:"fontFamily,omitempty"`
	Bold          *bool    `json:"bold,omitempty"`
	Italic        *bool    `json:"italic,omitempty"`
	Underline     *bool    `json:"underline,omitempty"`
	Strikethrough *bool    `json:"strikethrough,omitempty"`
	FontColor     *string  `json:"fontColor,omitempty"`
	FillColor     *string  `json:"fillColor,omitempty"`
	FontSize      *float32 `json:"fontSize,omitempty"`
	HAlign        *uint8   `json:"hAlign,omitempty"`
	VAlign        *uint8   `json:"vAlign,omitempty"`
	Rotation      *int16   `json:"rotation,omitempty"`
	Indent        *uint8   `json:"indent,omitempty"`
	WrapText      *bool    `json:"wrapText,omitempty"`
	NumFmt        *string  `json:"numFmt,omitempty"`
	BorderAll     *bool    `json:"borderAll,omitempty"`
	ClearBorders  *bool    `json:"clearBorders,omitempty"`
	BorderMode    *string  `json:"borderMode,omitempty"` // "all","outer","outer_thick","bottom","bottom_double","top","left","right","dashed","none"
	BorderColor   *string  `json:"borderColor,omitempty"`
}

// SortKeyDTO describes one sort level for multi-column sorting.
type SortKeyDTO struct {
	Col  int32 `json:"col"`
	Desc bool  `json:"desc"`
}

// FindMatchDTO represents one search hit returned to the Find & Replace dialog.
type FindMatchDTO struct {
	SheetID string        `json:"sheetId"`
	Ref     coord.CellRef `json:"ref"`
	Addr    string        `json:"addr"`
	Text    string        `json:"text"`
}

// PivotRequest describes a Pivot Table creation request from the UI.
type PivotRequest struct {
	SourceSheetID  string `json:"sourceSheetId"`
	R1             int32  `json:"r1"`
	C1             int32  `json:"c1"`
	R2             int32  `json:"r2"`
	C2             int32  `json:"c2"`
	RowFieldCol    int32  `json:"rowFieldCol"`
	SubRowFieldCol int32  `json:"subRowFieldCol"`
	ColFieldCol    int32  `json:"colFieldCol"`
	ValueFieldCol  int32  `json:"valueFieldCol"`
	FilterFieldCol int32  `json:"filterFieldCol"`
	FilterValue    string `json:"filterValue"`
	Agg            string `json:"agg"`
	ShowAs         string `json:"showAs"`
	DateGroup      string `json:"dateGroup"`
}

// CellDiffDTO represents a single differing cell between two sheets for the Compare Sheets drawer.
type CellDiffDTO struct {
	Addr     string `json:"addr"`
	Row      int32  `json:"r"`
	Col      int32  `json:"c"`
	LeftVal  string `json:"leftVal"`
	RightVal string `json:"rightVal"`
}

// DefinedNameDTO represents one named range / constant entry for Name Manager UI.
type DefinedNameDTO struct {
	Name     string `json:"name"`
	RefersTo string `json:"refersTo"`
}

// SQLQueryResponse delivers formatted string rows from an in-memory SQL query.
type SQLQueryResponse struct {
	Columns    []string     `json:"columns"`
	Rows       [][]string   `json:"rows"`
	NewSheetID string       `json:"newSheetId,omitempty"`
	Meta       WorkbookMeta `json:"meta"`
}

// MacroResponse returns execution summary and updated workbook metadata.
type MacroResponse struct {
	CommandsApplied int          `json:"commandsApplied"`
	Logs            []string     `json:"logs"`
	Meta            WorkbookMeta `json:"meta"`
}

// SlicerItem is one button of a slicer.
type SlicerItem struct {
	Value    string `json:"value"`
	Selected bool   `json:"selected"`
	HasData  bool   `json:"hasData"` // false when other filters leave no rows with this value
}

// SlicerView is a slicer or timeline with the state needed to draw it.
type SlicerView struct {
	Spec     workbook.SlicerSpec `json:"spec"`
	Items    []SlicerItem        `json:"items"`
	Periods  []string            `json:"periods"` // timeline: months "YYYY-MM" that have data
	Filtered bool                `json:"filtered"`
	Error    string              `json:"error,omitempty"`
}

// SheetObjects carries the floating shapes and slicers of one sheet.
type SheetObjects struct {
	Shapes  []workbook.ShapeSpec `json:"shapes"`
	Slicers []SlicerView         `json:"slicers"`
}
