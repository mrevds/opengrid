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
	ID        string `json:"id"`
	Name      string `json:"name"`
	TabColor  string `json:"tabColor,omitempty"`
	IsPivot   bool   `json:"isPivot,omitempty"`
	IsBigData bool   `json:"isBigData,omitempty"`
	Hidden    bool   `json:"hidden,omitempty"`
}

// WorkbookMeta holds document-level metadata synchronized with the UI chrome.
type WorkbookMeta struct {
	FilePath          string     `json:"filePath"`
	FileName          string     `json:"fileName"`
	ActiveSheetID     string     `json:"activeSheetId"`
	Sheets            []SheetTab `json:"sheets"`
	Dirty             bool       `json:"dirty"`
	CanUndo           bool       `json:"canUndo"`
	CanRedo           bool       `json:"canRedo"`
	UndoLabel         string     `json:"undoLabel"`
	RedoLabel         string     `json:"redoLabel"`
	AutoRecalc        bool       `json:"autoRecalc"`
	IterativeCalc     bool       `json:"iterativeCalc"`
	WorkbookProtected bool       `json:"workbookProtected,omitempty"`
	// PythonBlocked: the file has PY() formulas that wait for the user's approval.
	PythonBlocked bool            `json:"pythonBlocked,omitempty"`
	Theme         *workbook.Theme `json:"theme,omitempty"`
	// Workbook default ("Normal") font, used for cells without their own font.
	DefaultFontFamily string  `json:"defaultFontFamily"`
	DefaultFontSize   float32 `json:"defaultFontSize"`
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
	Row              int32               `json:"r"`
	Col              int32               `json:"c"`
	Display          string              `json:"d"`
	Raw              string              `json:"raw,omitempty"`
	Kind             uint8               `json:"k"`
	StyleID          uint32              `json:"s,omitempty"`
	Formula          bool                `json:"f,omitempty"`
	Comment          string              `json:"cm,omitempty"`
	HasThread        bool                `json:"th,omitempty"`
	ThreadResolved   bool                `json:"thr,omitempty"`
	ThreadCount      int                 `json:"thc,omitempty"`
	ThreadPreview    string              `json:"thp,omitempty"`
	Hyperlink        string              `json:"hl,omitempty"`
	CF               *analysis.CFOverlay `json:"cf,omitempty"`
	Sparkline        *SparklineDTO       `json:"sp,omitempty"`
	HasDropdown      bool                `json:"dd,omitempty"`
	ErrorExplanation string              `json:"errHint,omitempty"`
	AccountingLeft   string              `json:"al,omitempty"`
	AccountingRight  string              `json:"ar,omitempty"`
	AccountingFill   string              `json:"af,omitempty"`
	PadLeft          string              `json:"pl,omitempty"`
	PadRight         string              `json:"pr,omitempty"`
	Rich             []RichRunDTO        `json:"rt,omitempty"`
}

// RichRunDTO is one formatted span of a cell's rich text.
type RichRunDTO struct {
	Text string      `json:"t"`
	Font *style.Font `json:"f,omitempty"`
}

// TraceResult holds same-sheet formula audit arrows for a cell.
type TraceResult struct {
	Origin     coord.CellRef   `json:"origin"`
	Precedents []coord.CellRef `json:"precedents"`
	Dependents []coord.CellRef `json:"dependents"`
}

// ThreadReplyDTO is one reply inside an Excel 365 threaded comment.
type ThreadReplyDTO struct {
	ID        string `json:"id"`
	Author    string `json:"author"`
	Text      string `json:"text"`
	CreatedAt string `json:"createdAt"`
}

// ThreadCommentDTO describes a cell's threaded comment chain for the UI.
type ThreadCommentDTO struct {
	Row       int32            `json:"row"`
	Col       int32            `json:"col"`
	Addr      string           `json:"addr"`
	ID        string           `json:"id"`
	Author    string           `json:"author"`
	Text      string           `json:"text"`
	CreatedAt string           `json:"createdAt"`
	Resolved  bool             `json:"resolved"`
	Replies   []ThreadReplyDTO `json:"replies"`
}

// FormulaSuggestion describes a conservative autocorrect prompt for formula entry.
type FormulaSuggestion struct {
	HasSuggestion bool   `json:"hasSuggestion"`
	Suggested     string `json:"suggested"`
	Reason        string `json:"reason"`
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

// RemoveDupResult reports Remove Duplicates counts like Excel's summary message.
type RemoveDupResult struct {
	Removed   int `json:"removed"`
	Remaining int `json:"remaining"`
}

// MutationResponse is returned after any command mutating the workbook.
type MutationResponse struct {
	Meta         WorkbookMeta `json:"meta"`
	Revision     uint64       `json:"revision"`
	FullViewport bool         `json:"fullViewport"`
	// Cancelled is set when the user dismissed a native dialog and nothing changed.
	Cancelled bool `json:"cancelled,omitempty"`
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
	FontFamily     *string  `json:"fontFamily,omitempty"`
	Bold           *bool    `json:"bold,omitempty"`
	Italic         *bool    `json:"italic,omitempty"`
	Underline      *bool    `json:"underline,omitempty"`
	UnderlineStyle *string  `json:"underlineStyle,omitempty"` // "", "single", "double", "singleAccounting", "doubleAccounting"
	Strikethrough  *bool    `json:"strikethrough,omitempty"`
	FontColor      *string  `json:"fontColor,omitempty"`
	FillColor      *string  `json:"fillColor,omitempty"`
	FontSize       *float32 `json:"fontSize,omitempty"`
	HAlign         *uint8   `json:"hAlign,omitempty"`
	VAlign         *uint8   `json:"vAlign,omitempty"`
	Rotation       *int16   `json:"rotation,omitempty"`
	Indent         *uint8   `json:"indent,omitempty"`
	WrapText       *bool    `json:"wrapText,omitempty"`
	NumFmt         *string  `json:"numFmt,omitempty"`
	BorderAll      *bool    `json:"borderAll,omitempty"`
	ClearBorders   *bool    `json:"clearBorders,omitempty"`
	BorderMode     *string  `json:"borderMode,omitempty"` // "all","outer","outer_thick","bottom","bottom_double","top","left","right","dashed","none"
	BorderColor    *string  `json:"borderColor,omitempty"`
}

// SortKeyDTO describes one sort level for multi-column sorting.
type SortKeyDTO struct {
	Col  int32 `json:"col"`
	Desc bool  `json:"desc"`
}

// FindMatchDTO represents one search hit returned to the Find & Replace dialog.
type FindMatchDTO struct {
	SheetID   string        `json:"sheetId"`
	SheetName string        `json:"sheetName,omitempty"`
	Ref       coord.CellRef `json:"ref"`
	Addr      string        `json:"addr"`
	Text      string        `json:"text"`
}

// FindRequest configures workbook-wide Find & Replace.
type FindRequest struct {
	SheetID   string `json:"sheetId"`
	Query     string `json:"query"`
	Replace   string `json:"replace"`
	MatchCase bool   `json:"matchCase"`
	WholeCell bool   `json:"wholeCell"`
	Regex     bool   `json:"regex"`
	// AllSheets searches every visible sheet instead of SheetID only.
	AllSheets bool `json:"allSheets"`
	// LookIn is "values" (shown text) or "formulas" (what was typed).
	LookIn string `json:"lookIn"`
	// OnlyCell limits Replace to one cell of SheetID (the "Replace" button).
	OnlyCell *coord.CellRef `json:"onlyCell,omitempty"`
}

// PasteHTMLResult reports a rich paste; Handled=false means "no table, paste as text".
type PasteHTMLResult struct {
	Handled  bool             `json:"handled"`
	Rows     int32            `json:"rows"`
	Cols     int32            `json:"cols"`
	Mutation MutationResponse `json:"mutation"`
}

// ReplaceResult reports how many cells Replace All changed.
type ReplaceResult struct {
	Mutation MutationResponse `json:"mutation"`
	Count    int              `json:"count"`
}

// PivotRequest describes a Pivot Table creation request from the UI.
type PivotRequest struct {
	SourceSheetID  string                     `json:"sourceSheetId"`
	R1             int32                      `json:"r1"`
	C1             int32                      `json:"c1"`
	R2             int32                      `json:"r2"`
	C2             int32                      `json:"c2"`
	SourceTable    string                     `json:"sourceTable,omitempty"`
	RowFieldCol    int32                      `json:"rowFieldCol"`
	SubRowFieldCol int32                      `json:"subRowFieldCol"`
	ColFieldCol    int32                      `json:"colFieldCol"`
	ValueFieldCol  int32                      `json:"valueFieldCol"`
	RowFieldCols   []int32                    `json:"rowFieldCols,omitempty"`
	ColFieldCols   []int32                    `json:"colFieldCols,omitempty"`
	ValueFields    []workbook.PivotValueField `json:"valueFields,omitempty"`
	CalcFields     []workbook.PivotCalcField  `json:"calcFields,omitempty"`
	SortByCol      int                        `json:"sortByCol,omitempty"`
	SortDesc       bool                       `json:"sortDesc,omitempty"`
	FilterFieldCol int32                      `json:"filterFieldCol"`
	FilterValue    string                     `json:"filterValue"`
	Agg            string                     `json:"agg"`
	ShowAs         string                     `json:"showAs"`
	DateGroup      string                     `json:"dateGroup"`
}

// VersionDTO is one saved version of the open file.
type VersionDTO struct {
	ID      string `json:"id"`
	SavedAt string `json:"savedAt"` // local time, RFC 3339
	Size    int64  `json:"size"`
}

// VersionDiffDTO is one cell that differs between a saved version and the open workbook.
type VersionDiffDTO struct {
	Sheet string `json:"sheet"`
	Addr  string `json:"addr"`
	Old   string `json:"old"`
	New   string `json:"new"`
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

// FlashFillResponse reports how many cells Flash Fill wrote.
type FlashFillResponse struct {
	Mutation MutationResponse `json:"mutation"`
	Filled   int              `json:"filled"`
}

// AdvancedFilterRequest describes Data → Advanced filter. Ranges are A1 references; CopyTo empty
// filters the list in place.
type AdvancedFilterRequest struct {
	ListRange     string `json:"listRange"`
	CriteriaRange string `json:"criteriaRange"`
	CopyTo        string `json:"copyTo"`
	Unique        bool   `json:"unique"`
}

// AdvancedFilterResponse reports how many records passed the filter.
type AdvancedFilterResponse struct {
	Mutation MutationResponse `json:"mutation"`
	Matched  int              `json:"matched"`
}

// ConsolidateRequest describes Data → Consolidate. Func is SUM, AVERAGE, COUNT, MAX or MIN.
type ConsolidateRequest struct {
	Sources []string `json:"sources"`
	Dest    string   `json:"dest"`
	Func    string   `json:"func"`
	TopRow  bool     `json:"topRow"`
	LeftCol bool     `json:"leftCol"`
	Links   bool     `json:"links"`
}

// ScenarioCellDTO is one changing cell of a scenario (A1 address and input text).
type ScenarioCellDTO struct {
	Ref   string `json:"ref"`
	Value string `json:"value"`
}

// ScenarioDTO is a scenario shown in the Scenario Manager.
type ScenarioDTO struct {
	Name    string            `json:"name"`
	Comment string            `json:"comment"`
	Cells   []ScenarioCellDTO `json:"cells"`
}

// ScenarioInput adds or edits a scenario. Values may be empty to take the cells' current values.
type ScenarioInput struct {
	Name          string   `json:"name"`
	Comment       string   `json:"comment"`
	ChangingCells string   `json:"changingCells"`
	Values        []string `json:"values"`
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

// SheetObjects carries the floating shapes, slicers, and optional tiled background of one sheet.
type SheetObjects struct {
	Shapes     []workbook.ShapeSpec `json:"shapes"`
	Slicers    []SlicerView         `json:"slicers"`
	Background string               `json:"background,omitempty"`
}

// PivotPreview is a pivot table computed but not inserted, for the "Recommended PivotTables" dialog.
type PivotPreview struct {
	Headers   []string   `json:"headers"`
	Rows      [][]string `json:"rows"`
	TotalRows int        `json:"totalRows"`
	// What a pivot chart of it would plot: body rows without Grand Total.
	Categories []string        `json:"categories"`
	Series     []PreviewSeries `json:"series"`
}

// PreviewSeries is one plotted series of a PivotPreview.
type PreviewSeries struct {
	Name   string    `json:"name"`
	Values []float64 `json:"values"`
}

// FormulaPreview is the non-mutating evaluation result shown in the Insert Function Wizard.
type FormulaPreview struct {
	Value    string `json:"value"`
	IsError  bool   `json:"isError"`
	ErrorMsg string `json:"errorMsg,omitempty"`
}

// WatchItemDTO represents one live-evaluated row inside the Watch Window.
type WatchItemDTO struct {
	ID        string `json:"id"`
	SheetID   string `json:"sheetId"`
	SheetName string `json:"sheetName"`
	Row       int32  `json:"row"`
	Col       int32  `json:"col"`
	Addr      string `json:"addr"`
	Name      string `json:"name,omitempty"`
	Value     string `json:"value"`
	Formula   string `json:"formula,omitempty"`
}

// AboutInfo is shown in File → About.
type AboutInfo struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Developer string `json:"developer"`
	RepoURL   string `json:"repoUrl"`
}

// RecentFileDTO is one entry of the File page's recent list.
type RecentFileDTO struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Folder   string `json:"folder"`
	OpenedAt string `json:"openedAt"` // RFC 3339
	Missing  bool   `json:"missing"`  // the file no longer exists
	Pinned   bool   `json:"pinned"`
}

// WorkbookInfo describes the open workbook on the File page.
type WorkbookInfo struct {
	Name           string `json:"name"`
	Path           string `json:"path"`
	Sheets         int    `json:"sheets"`
	Cells          int64  `json:"cells"`
	SizeBytes      int64  `json:"sizeBytes"`
	ModifiedAt     string `json:"modifiedAt"`
	Creator        string `json:"creator"`
	LastModifiedBy string `json:"lastModifiedBy"`
	Dirty          bool   `json:"dirty"`
}

// ForecastRequest configures Data → Forecast Sheet.
type ForecastRequest struct {
	TimelineRange   string  `json:"timelineRange"`
	ValuesRange     string  `json:"valuesRange"`
	Horizon         int     `json:"horizon"`         // Number of future periods (>= 1, default 6)
	IncludeConfInt  bool    `json:"includeConfInt"`  // Add lower & upper confidence interval columns
	ConfidenceLevel float64 `json:"confidenceLevel"` // In (0, 1), default 0.95
	Seasonality     int     `json:"seasonality"`     // 1 = auto, 0 = none, >= 2 = manual period
	DataCompletion  int     `json:"dataCompletion"`  // 1 = interpolate, 0 = fill missing with zeros
	Aggregation     int     `json:"aggregation"`     // 1..7 (AVERAGE, COUNT, COUNTA, MAX, MEDIAN, MIN, SUM)
	ChartType       string  `json:"chartType"`       // "line" (default) or "column"
	IncludeStats    bool    `json:"includeStats"`    // Add FORECAST.ETS.STAT table
}

// ForecastPreview returns a live chart preview and detected timeline metadata without mutating the workbook.
type ForecastPreview struct {
	Chart        analysis.ChartData `json:"chart"`
	HistoryCount int                `json:"historyCount"`
	StepLabel    string             `json:"stepLabel"`
	EndLabel     string             `json:"endLabel"`
	Seasonality  int                `json:"seasonality"`
}

// SolverConstraintDTO defines one constraint row in Data → Solver.
type SolverConstraintDTO struct {
	CellRef string `json:"cellRef"` // LHS cell or range (e.g. "C5" or "B2:B4")
	Op      string `json:"op"`      // "<=", ">=", "=", "int", "bin"
	RHS     string `json:"rhs"`     // Constant ("100") or cell/range ref ("D5"); ignored for int/bin
}

// SolverRequest configures Data → Solver.
type SolverRequest struct {
	ObjectiveCell string                `json:"objectiveCell"`
	Goal          string                `json:"goal"` // "max", "min", "value"
	TargetValue   float64               `json:"targetValue"`
	ChangingCells string                `json:"changingCells"`
	Constraints   []SolverConstraintDTO `json:"constraints"`
	NonNegative   bool                  `json:"nonNegative"`
	Method        string                `json:"method"` // "auto", "simplex", "nonlinear"
	MaxIter       int                   `json:"maxIter"`
	CreateReport  bool                  `json:"createReport"`
}

// SolverVarResultDTO summarizes one decision variable before and after solving.
type SolverVarResultDTO struct {
	Ref      string  `json:"ref"`
	Original float64 `json:"original"`
	Final    float64 `json:"final"`
	VarType  string  `json:"varType"` // "Continuous", "Integer", "Binary"
}

// SolverConstraintResultDTO summarizes one expanded constraint at the final point.
type SolverConstraintResultDTO struct {
	CellRef   string  `json:"cellRef"`
	Op        string  `json:"op"`
	RHS       string  `json:"rhs"`
	Value     float64 `json:"value"`
	RHSValue  float64 `json:"rhsValue"`
	Status    string  `json:"status"` // "Binding", "Not Binding", "Violated"
	Slack     float64 `json:"slack"`
	Satisfied bool    `json:"satisfied"`
}

// SolverResponse returns the outcome of RunSolver and the workbook mutation (when committed).
type SolverResponse struct {
	Mutation        MutationResponse            `json:"mutation"`
	Status          string                      `json:"status"`
	Message         string                      `json:"message"`
	MethodUsed      string                      `json:"methodUsed"`
	Iterations      int                         `json:"iterations"`
	OriginalObj     float64                     `json:"originalObj"`
	FinalObj        float64                     `json:"finalObj"`
	Variables       []SolverVarResultDTO        `json:"variables"`
	Constraints     []SolverConstraintResultDTO `json:"constraints"`
	ReportSheetID   string                      `json:"reportSheetId,omitempty"`
	ReportSheetName string                      `json:"reportSheetName,omitempty"`
}

// CSVWizardOptions configures Data → Import CSV Wizard.
type CSVWizardOptions struct {
	Path        string   `json:"path"`
	Encoding    string   `json:"encoding"`    // "auto", "utf-8", "windows-1251", "cp866"
	Delimiter   string   `json:"delimiter"`   // "auto", ",", ";", "\t", "|", or single char
	SkipRows    int      `json:"skipRows"`    // initial raw lines to skip
	DecimalSep  string   `json:"decimalSep"`  // "auto", ",", "."
	HasHeader   bool     `json:"hasHeader"`   // first row after SkipRows is headers
	ColumnTypes []string `json:"columnTypes"` // per-column: "auto", "text", "number", "date", "skip"
	Destination string   `json:"destination"` // "newSheet" (default) or "activeCell"
	StartRow    int32    `json:"startRow"`
	StartCol    int32    `json:"startCol"`
	SheetName   string   `json:"sheetName,omitempty"`
}

// CSVPreviewResponse returns a live decoded preview for the CSV Import Wizard.
type CSVPreviewResponse struct {
	Path              string     `json:"path"`
	FileName          string     `json:"fileName"`
	DetectedEncoding  string     `json:"detectedEncoding"`
	DetectedDelimiter string     `json:"detectedDelimiter"`
	TotalRows         int        `json:"totalRows"`
	NumCols           int        `json:"numCols"`
	SuggestedTypes    []string   `json:"suggestedTypes"`
	Rows              [][]string `json:"rows"`
	RawRows           [][]string `json:"rawRows"`
}

// CSVImportResponse returns the workbook mutation and imported dimensions.
type CSVImportResponse struct {
	Mutation     MutationResponse `json:"mutation"`
	RowsImported int              `json:"rowsImported"`
	ColsImported int              `json:"colsImported"`
	SheetName    string           `json:"sheetName"`
}

// FuzzyDedupRequest configures fuzzy duplicate removal on a range.
type FuzzyDedupRequest struct {
	R1           int32   `json:"r1"`
	C1           int32   `json:"c1"`
	R2           int32   `json:"r2"`
	C2           int32   `json:"c2"`
	HasHeader    bool    `json:"hasHeader"`
	Threshold    float64 `json:"threshold"`    // 0..1 (e.g. 0.85)
	NormalizeOrg bool    `json:"normalizeOrg"` // normalize quotes, whitespace, and typos
}

// FuzzyDedupResponse returns the workbook mutation and count of removed duplicate rows.
type FuzzyDedupResponse struct {
	Mutation MutationResponse `json:"mutation"`
	Removed  int              `json:"removed"`
}

// FuzzyJoinRequest configures a fuzzy INNER/LEFT JOIN between two sheets.
type FuzzyJoinRequest struct {
	RightSheetID string  `json:"rightSheetId"`
	LeftKey      string  `json:"leftKey"`
	RightKey     string  `json:"rightKey"`
	JoinType     string  `json:"joinType"`     // "inner" or "left"
	Threshold    float64 `json:"threshold"`    // 0..1 (e.g. 0.85)
	NormalizeOrg bool    `json:"normalizeOrg"` // normalize quotes, whitespace, and typos
}

// FillSeriesRequest configures Home → Fill → Series.
type FillSeriesRequest struct {
	R1         int32   `json:"r1"`
	C1         int32   `json:"c1"`
	R2         int32   `json:"r2"`
	C2         int32   `json:"c2"`
	Direction  string  `json:"direction"`  // "cols" or "rows"
	SeriesType string  `json:"seriesType"` // "linear", "growth", "date", "autofill"
	DateUnit   string  `json:"dateUnit"`   // "day", "weekday", "month", "year"
	Step       float64 `json:"step"`
	HasStop    bool    `json:"hasStop"`
	StopValue  float64 `json:"stopValue"`
	Trend      bool    `json:"trend"`
}

// SheetStatsDTO holds counts for one sheet or the entire workbook.
type SheetStatsDTO struct {
	Name         string `json:"name,omitempty"`
	Sheets       int    `json:"sheets,omitempty"`
	DataCells    int    `json:"dataCells"`
	FormulaCells int    `json:"formulaCells"`
	Tables       int    `json:"tables"`
	Pivots       int    `json:"pivots"`
	Charts       int    `json:"charts"`
	Images       int    `json:"images"`
	Shapes       int    `json:"shapes"`
	Comments     int    `json:"comments"`
	Merges       int    `json:"merges"`
}

// WorkbookStatsDTO summarizes Review → Workbook Statistics.
type WorkbookStatsDTO struct {
	CurrentSheet SheetStatsDTO `json:"currentSheet"`
	Workbook     SheetStatsDTO `json:"workbook"`
}

// CommentItemDTO describes one cell note for Review → Previous/Next comment navigation.
type CommentItemDTO struct {
	Row  int32  `json:"row"`
	Col  int32  `json:"col"`
	Addr string `json:"addr"`
	Text string `json:"text"`
}

// SpellIssueDTO describes one unrecognized word found by Review → Spelling (F7).
type SpellIssueDTO struct {
	SheetID     string   `json:"sheetId"`
	Row         int32    `json:"row"`
	Col         int32    `json:"col"`
	Addr        string   `json:"addr"`
	Word        string   `json:"word"`
	CellText    string   `json:"cellText"`
	Suggestions []string `json:"suggestions"`
}

// ShapeMove updates the sheet-space geometry of one shape (used for batch group moves).
type ShapeMove struct {
	ID     string  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// BankImportResponse returns the mutation and summary of an imported 1CClientBankExchange file.
type BankImportResponse struct {
	Mutation         MutationResponse `json:"mutation"`
	SheetID          string           `json:"sheetId"`
	SheetName        string           `json:"sheetName"`
	TransactionCount int              `json:"transactionCount"`
	TotalCredit      float64          `json:"totalCredit"`
	TotalDebit       float64          `json:"totalDebit"`
}

// UpdateInfo compares the running version with the latest release.
type UpdateInfo struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Newer   bool   `json:"newer"`
	URL     string `json:"url"`
	Notes   string `json:"notes"`
	Command string `json:"command"` // terminal command that installs the update
}

// DataImportResult describes a sheet imported from JSON, XML, CSV or a link.
type DataImportResult struct {
	Mutation  MutationResponse `json:"mutation"`
	SheetName string           `json:"sheetName"`
	Rows      int              `json:"rows"`
	Cols      int              `json:"cols"`
	Path      string           `json:"path"` // where the records were found in the document
}

// ColumnProfileDTO is the one-click profile of a column.
type ColumnProfileDTO struct {
	Column   string               `json:"column"`
	Header   string               `json:"header"`
	FirstRow int32                `json:"firstRow"`
	LastRow  int32                `json:"lastRow"`
	Stats    analysis.ColumnStats `json:"stats"`
}

// FixTypesResult counts what "Fix Types" changed.
type FixTypesResult struct {
	Mutation MutationResponse `json:"mutation"`
	Numbers  int              `json:"numbers"`
	Dates    int              `json:"dates"`
	Trimmed  int              `json:"trimmed"`
}

// RegexSplitRequest splits column Col, rows R1..R2, by a regular expression.
type RegexSplitRequest struct {
	SheetID string `json:"sheetId"`
	Col     int32  `json:"col"`
	R1      int32  `json:"r1"`
	R2      int32  `json:"r2"`
	Pattern string `json:"pattern"`
	Mode    string `json:"mode"` // "split" | "extract"
}

// StatsRequest asks for descriptive statistics of a range like "B1:D40".
type StatsRequest struct {
	SheetID   string `json:"sheetId"`
	Range     string `json:"range"`
	HasHeader bool   `json:"hasHeader"`
}

// RegressionRequest asks for a linear regression of Y on X.
type RegressionRequest struct {
	SheetID   string `json:"sheetId"`
	YRange    string `json:"yRange"`
	XRange    string `json:"xRange"`
	HasHeader bool   `json:"hasHeader"`
}

// Report1CRequest asks to turn a 1C report sheet into a flat table.
type Report1CRequest struct {
	SheetID       string `json:"sheetId"`
	DropTotals    bool   `json:"dropTotals"`
	DropEmptyCols bool   `json:"dropEmptyCols"`
	ConvertText   bool   `json:"convertText"`
}

// Report1CResult describes the created table sheet.
type Report1CResult struct {
	Mutation      MutationResponse `json:"mutation"`
	SheetName     string           `json:"sheetName"`
	Title         string           `json:"title"`
	HeaderRow     int32            `json:"headerRow"` // 1-based
	HeaderLines   int              `json:"headerLines"`
	Rows          int              `json:"rows"`
	Cols          int              `json:"cols"`
	TotalsDropped int              `json:"totalsDropped"`
	Converted     int              `json:"converted"`
}

// ReconcileRequest configures a two-sheet accounting reconciliation.
type ReconcileRequest struct {
	LeftSheetID    string  `json:"leftSheetId"`
	RightSheetID   string  `json:"rightSheetId"`
	LeftKeyCol     int32   `json:"leftKeyCol"`
	RightKeyCol    int32   `json:"rightKeyCol"`
	LeftDocCol     int32   `json:"leftDocCol"`
	RightDocCol    int32   `json:"rightDocCol"`
	LeftNameCol    int32   `json:"leftNameCol"`
	RightNameCol   int32   `json:"rightNameCol"`
	LeftAmountCol  int32   `json:"leftAmountCol"`
	RightAmountCol int32   `json:"rightAmountCol"`
	FuzzyThreshold float64 `json:"fuzzyThreshold"`
	Tolerance      float64 `json:"tolerance"`
}

// ReconcileResponse returns the generated reconciliation report sheet and summary counts.
type ReconcileResponse struct {
	Mutation       MutationResponse `json:"mutation"`
	SheetID        string           `json:"sheetId"`
	SheetName      string           `json:"sheetName"`
	MatchedCount   int              `json:"matchedCount"`
	DiffCount      int              `json:"diffCount"`
	LeftOnlyCount  int              `json:"leftOnlyCount"`
	RightOnlyCount int              `json:"rightOnlyCount"`
	NetDiff        float64          `json:"netDiff"`
}

// DiagnosticReport holds a transparent, user-reviewable crash or file-compatibility report
// and its pre-filled GitHub issue URL. Nothing is ever transmitted without explicit user action.
type DiagnosticReport struct {
	Kind        string `json:"kind"` // "crash" or "file-issue"
	Title       string `json:"title"`
	Body        string `json:"body"`
	IssueURL    string `json:"issueUrl"`
	Timestamp   string `json:"timestamp,omitempty"`
	HasRedacted bool   `json:"hasRedacted,omitempty"`
}

// KPICardDTO delivers a dashboard KPI card's specification along with its live evaluated value, delta, and sparkline.
type KPICardDTO struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	ValueRef       string    `json:"valueRef"`
	PrevRef        string    `json:"prevRef,omitempty"`
	SparklineRange string    `json:"sparklineRange,omitempty"`
	NumFmt         string    `json:"numFmt,omitempty"`
	X              float64   `json:"x"`
	Y              float64   `json:"y"`
	Width          float64   `json:"width"`
	Height         float64   `json:"height"`
	Accent         string    `json:"accent,omitempty"`
	DisplayValue   string    `json:"displayValue"`
	DeltaText      string    `json:"deltaText,omitempty"`
	DeltaPositive  bool      `json:"deltaPositive,omitempty"`
	Sparkline      []float64 `json:"sparkline,omitempty"`
}

// BigDataSheetInfo describes a columnar 10M+ row BigData sheet's dimensions and active filter state.
type BigDataSheetInfo struct {
	SheetID     string   `json:"sheetId"`
	IsBigData   bool     `json:"isBigData"`
	SourcePath  string   `json:"sourcePath,omitempty"`
	Format      string   `json:"format,omitempty"`
	RowCount    int64    `json:"rowCount"`
	VisibleRows int64    `json:"visibleRows"`
	ColCount    int      `json:"colCount"`
	Headers     []string `json:"headers,omitempty"`
}

// WorkbookTabInfo describes an open workbook tab in the single-window multi-workbook bar.
type WorkbookTabInfo struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	FilePath string `json:"filePath"`
	Dirty    bool   `json:"dirty"`
	Active   bool   `json:"active"`
}

// EquationDTO describes an office equation floating over a worksheet.
type EquationDTO struct {
	ID       string  `json:"id"`
	Latex    string  `json:"latex"`
	OMML     string  `json:"omml,omitempty"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
	FontSize float64 `json:"fontSize,omitempty"`
	Color    string  `json:"color,omitempty"`
}

// SmartArtNodeDTO describes one hierarchical text item inside a SmartArt diagram.
type SmartArtNodeDTO struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Level int    `json:"level"`
}

// SmartArtDTO describes an editable SmartArt diagram or read-only imported diagram cache.
type SmartArtDTO struct {
	ID           string               `json:"id"`
	Layout       string               `json:"layout"`
	Category     string               `json:"category"`
	Palette      string               `json:"palette,omitempty"`
	Nodes        []SmartArtNodeDTO    `json:"nodes"`
	X            float64              `json:"x"`
	Y            float64              `json:"y"`
	Width        float64              `json:"width"`
	Height       float64              `json:"height"`
	CachedShapes []workbook.ShapeSpec `json:"cachedShapes,omitempty"`
	ReadOnly     bool                 `json:"readOnly,omitempty"`
}

// EmbeddedObjectDTO describes a file embedded inside a worksheet without transferring raw binary bytes.
type EmbeddedObjectDTO struct {
	ID        string  `json:"id"`
	FileName  string  `json:"fileName"`
	MimeType  string  `json:"mimeType"`
	Label     string  `json:"label"`
	SizeBytes int64   `json:"sizeBytes"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Width     float64 `json:"width"`
	Height    float64 `json:"height"`
}
