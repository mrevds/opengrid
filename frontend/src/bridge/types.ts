export interface PlatformInfo {
  os: string;
  arch: string;
  displayServer: string;
  primaryModifier: "Ctrl" | "Meta";
  configDir: string;
  cacheDir: string;
  dataDir: string;
  autoSaveDir: string;
}

export interface SheetTab {
  id: string;
  name: string;
  tabColor?: string;
  isPivot?: boolean;
  hidden?: boolean;
}

export interface WorkbookTheme {
  id: string;
  name: string;
  accents: string[];
  majorFont: string;
  minorFont: string;
}

export interface WorkbookMeta {
  filePath: string;
  fileName: string;
  activeSheetId: string;
  sheets: SheetTab[];
  dirty: boolean;
  canUndo: boolean;
  canRedo: boolean;
  undoLabel: string;
  redoLabel: string;
  autoRecalc: boolean;
  iterativeCalc?: boolean;
  workbookProtected?: boolean;
  theme?: WorkbookTheme;
  defaultFontFamily?: string;
  defaultFontSize?: number;
}

export interface ViewportRequest {
  sheetId: string;
  startRow: number;
  endRow: number;
  startCol: number;
  endCol: number;
}

export interface CFOverlay {
  bg?: string;
  fg?: string;
  barPct?: number;
  barColor?: string;
  icon?: "up" | "mid" | "down";
}

export interface SparklineDTO {
  type: "line" | "column" | "winloss";
  color?: string;
  values: number[];
}

export interface OutlineGroup {
  id: string;
  start: number;
  end: number;
  collapsed: boolean;
}

export interface CellDTO {
  r: number;
  c: number;
  d: string;
  raw?: string;
  k: number; // 0=Empty, 1=Number, 2=String, 3=Bool, 4=Error
  s?: number;
  f?: boolean;
  cm?: string;
  hl?: string;
  cf?: CFOverlay;
  sp?: SparklineDTO;
  dd?: boolean;
}

export interface TraceResult {
  origin: { r: number; c: number };
  precedents: Array<{ r: number; c: number }>;
  dependents: Array<{ r: number; c: number }>;
}

export interface BorderSide {
  line?: number;
  color?: string;
}

export interface Borders {
  top?: BorderSide;
  right?: BorderSide;
  bottom?: BorderSide;
  left?: BorderSide;
}

export interface FontStyle {
  family?: string;
  size?: number;
  bold?: boolean;
  italic?: boolean;
  underline?: boolean;
  underlineStyle?: "" | "single" | "double" | "singleAccounting" | "doubleAccounting";
  strikethrough?: boolean;
  color?: string;
}

export interface AlignmentStyle {
  h?: number; // 0=Auto, 1=Left, 2=Center, 3=Right
  v?: number; // 0=Middle, 1=Top, 2=Bottom
  wrap?: boolean;
  indent?: number;
  rot?: number; // degrees -90..90
}

export interface CellStyle {
  font?: FontStyle;
  fill?: string;
  borders?: Borders;
  align?: AlignmentStyle;
  numFmt?: string;
}

export interface MergeDTO {
  r1: number;
  c1: number;
  r2: number;
  c2: number;
}

export interface TableSpec {
  name: string;
  range: RangeRefJSON;
  hasHeaderRow: boolean;
  hasTotalRow: boolean;
  showRowStripes: boolean;
  accentColor?: string;
}

export interface ImageSpec {
  id: string;
  anchor: { r: number; c: number };
  x: number;
  y: number;
  width: number;
  height: number;
  dataUrl: string;
  ext: string;
}

export interface CellDiffDTO {
  addr: string;
  r: number;
  c: number;
  leftVal: string;
  rightVal: string;
}

export interface ViewportResponse {
  sheetId: string;
  revision: number;
  cells: CellDTO[];
  styles: Record<string, CellStyle>;
  colWidths: Record<string, number>;
  rowHeights: Record<string, number>;
  merges: MergeDTO[];
  autoFilter?: MergeDTO;
  rowGroups?: OutlineGroup[];
  colGroups?: OutlineGroup[];
  tables?: TableSpec[];
  images?: ImageSpec[];
  protected?: boolean;
  freezeRows: number;
  freezeCols: number;
  usedEndRow: number;
  usedEndCol: number;
}

export interface MutationResponse {
  meta: WorkbookMeta;
  revision: number;
  fullViewport: boolean;
}

export interface AdvancedFilterRequest {
  listRange: string;
  criteriaRange: string;
  copyTo: string;
  unique: boolean;
}

export interface ScenarioCellDTO {
  ref: string;
  value: string;
}

export interface ScenarioDTO {
  name: string;
  comment: string;
  cells: ScenarioCellDTO[] | null;
}

export interface ScenarioInput {
  name: string;
  comment: string;
  changingCells: string;
  values: string[];
}

export interface ConsolidateRequest {
  sources: string[];
  dest: string;
  func: string;
  topRow: boolean;
  leftCol: boolean;
  links: boolean;
}

export interface ForecastRequest {
  timelineRange: string;
  valuesRange: string;
  horizon: number;
  includeConfInt: boolean;
  confidenceLevel: number;
  seasonality: number;
  dataCompletion: number;
  aggregation: number;
  chartType: "line" | "column";
  includeStats: boolean;
}

export interface ForecastPreview {
  chart: ChartData;
  historyCount: number;
  stepLabel: string;
  endLabel: string;
  seasonality: number;
}

export interface SolverConstraintDTO {
  cellRef: string;
  op: "<=" | ">=" | "=" | "int" | "bin";
  rhs: string;
}

export interface SolverRequest {
  objectiveCell: string;
  goal: "max" | "min" | "value";
  targetValue: number;
  changingCells: string;
  constraints: SolverConstraintDTO[];
  nonNegative: boolean;
  method: "auto" | "simplex" | "nonlinear";
  maxIter?: number;
  createReport: boolean;
}

export interface SolverVarResultDTO {
  ref: string;
  original: number;
  final: number;
  varType: string;
}

export interface SolverConstraintResultDTO {
  cellRef: string;
  op: string;
  rhs: string;
  value: number;
  rhsValue: number;
  status: string;
  slack: number;
  satisfied: boolean;
}

export interface SolverResponse {
  mutation: MutationResponse;
  status: "optimal" | "feasible" | "infeasible" | "unbounded" | "nonlinear" | "error";
  message: string;
  methodUsed: string;
  iterations: number;
  originalObj: number;
  finalObj: number;
  variables: SolverVarResultDTO[];
  constraints: SolverConstraintResultDTO[];
  reportSheetId?: string;
  reportSheetName?: string;
}

export type CSVColumnType = "auto" | "text" | "number" | "date" | "skip";

export interface CSVWizardOptions {
  path: string;
  encoding: "auto" | "utf-8" | "windows-1251" | "cp866";
  delimiter: string;
  skipRows: number;
  decimalSep: "auto" | "," | ".";
  hasHeader: boolean;
  columnTypes: CSVColumnType[];
  destination: "newSheet" | "activeCell";
  startRow: number;
  startCol: number;
  sheetName?: string;
}

export interface CSVPreviewResponse {
  path: string;
  fileName: string;
  detectedEncoding: string;
  detectedDelimiter: string;
  totalRows: number;
  numCols: number;
  suggestedTypes: CSVColumnType[];
  rows: string[][];
  rawRows: string[][];
}

export interface CSVImportResponse {
  mutation: MutationResponse;
  rowsImported: number;
  colsImported: number;
  sheetName: string;
}

export interface FuzzyDedupRequest {
  r1: number;
  c1: number;
  r2: number;
  c2: number;
  hasHeader: boolean;
  threshold: number;
  normalizeOrg: boolean;
}

export interface FuzzyDedupResponse {
  mutation: MutationResponse;
  removed: number;
}

export interface FuzzyJoinRequest {
  rightSheetId: string;
  leftKey: string;
  rightKey: string;
  joinType: string;
  threshold: number;
  normalizeOrg: boolean;
}

export interface FillSeriesRequest {
  r1: number;
  c1: number;
  r2: number;
  c2: number;
  direction: "cols" | "rows";
  seriesType: "linear" | "growth" | "date" | "autofill";
  dateUnit: "day" | "weekday" | "month" | "year";
  step: number;
  hasStop: boolean;
  stopValue: number;
  trend: boolean;
}

export interface SheetStatsDTO {
  name?: string;
  sheets?: number;
  dataCells: number;
  formulaCells: number;
  tables: number;
  pivots: number;
  charts: number;
  images: number;
  shapes: number;
  comments: number;
  merges: number;
}

export interface WorkbookStatsDTO {
  currentSheet: SheetStatsDTO;
  workbook: SheetStatsDTO;
}

export interface CommentItemDTO {
  row: number;
  col: number;
  addr: string;
  text: string;
}

export interface SpellIssueDTO {
  sheetId: string;
  row: number;
  col: number;
  addr: string;
  word: string;
  cellText: string;
  suggestions: string[];
}

export interface AdvancedFilterResponse {
  mutation: MutationResponse;
  matched: number;
}

export interface FlashFillResponse {
  mutation: MutationResponse;
  filled: number;
}

export interface SelectionStats {
  count: number;
  numCount: number;
  sum: number;
  average: number;
  min: number;
  max: number;
}

export interface ClipboardPayload {
  tsv: string;
  rawTsv?: string;
  html: string;
}

export interface StylePatch {
  fontFamily?: string;
  bold?: boolean;
  italic?: boolean;
  underline?: boolean;
  underlineStyle?: "" | "single" | "double" | "singleAccounting" | "doubleAccounting";
  strikethrough?: boolean;
  fontColor?: string;
  fillColor?: string;
  fontSize?: number;
  hAlign?: number;
  vAlign?: number;
  rotation?: number;
  indent?: number;
  wrapText?: boolean;
  numFmt?: string;
  borderAll?: boolean;
  clearBorders?: boolean;
  borderMode?: string;
  borderColor?: string;
}

export interface SortKeyDTO {
  col: number;
  desc: boolean;
}

export interface FindMatchDTO {
  sheetId: string;
  sheetName?: string;
  ref: { r: number; c: number };
  addr: string;
  text: string;
}

export interface FindRequest {
  sheetId: string;
  query: string;
  replace: string;
  matchCase: boolean;
  wholeCell: boolean;
  regex: boolean;
  allSheets: boolean;
  lookIn: "values" | "formulas";
  onlyCell?: { r: number; c: number };
}

export interface VersionDTO {
  id: string;
  savedAt: string;
  size: number;
}

export interface VersionDiffDTO {
  sheet: string;
  addr: string;
  old: string;
  new: string;
}

export interface PasteHTMLResult {
  handled: boolean;
  rows: number;
  cols: number;
  mutation: MutationResponse;
}

export interface ReplaceResult {
  mutation: MutationResponse;
  count: number;
}

export interface PivotRequest {
  sourceSheetId: string;
  r1: number;
  c1: number;
  r2: number;
  c2: number;
  rowFieldCol: number;
  subRowFieldCol: number;
  colFieldCol: number;
  valueFieldCol: number;
  filterFieldCol: number;
  filterValue: string;
  agg: string;
  showAs: string;
  dateGroup: string;
}

export interface RangeRefJSON {
  start: { r: number; c: number };
  end: { r: number; c: number };
}

export interface CFRule {
  id?: string;
  range: RangeRefJSON;
  kind: "greater" | "less" | "between" | "equal" | "contains" | "duplicates" | "color_scale" | "data_bar" | "formula" | "icon_set";
  val1?: number;
  val2?: number;
  text?: string;
  bgColor?: string;
  textColor?: string;
  minColor?: string;
  midColor?: string;
  maxColor?: string;
  barColor?: string;
}

export interface ValidationRule {
  id?: string;
  range: RangeRefJSON;
  kind: "list" | "range" | "number_between" | "text_len_max";
  options?: string[];
  min?: number;
  max?: number;
  allowBlank: boolean;
  strict: boolean;
  errorMessage?: string;
}

export type ChartType =
  | "column"
  | "columnStacked"
  | "bar"
  | "barStacked"
  | "line"
  | "area"
  | "pie"
  | "doughnut"
  | "scatter"
  | "combo"
  | "waterfall"
  | "pareto"
  | "histogram"
  | "boxWhisker";

export interface ChartSpec {
  id?: string;
  sheetId: string;
  title: string;
  type: ChartType;
  dataRange: RangeRefJSON;
  x: number;
  y: number;
  width: number;
  height: number;
  showDataLabels?: boolean;
  showTrendline?: boolean;
  secondaryAxis?: boolean;
}

export interface ChartSeries {
  name: string;
  values: number[];
  missing?: boolean[];
}

export interface ChartData {
  spec: ChartSpec;
  categories: string[];
  series: ChartSeries[];
}

export interface DefinedNameDTO {
  name: string;
  refersTo: string;
}

export interface SQLQueryResponse {
  columns: string[];
  rows: string[][];
  newSheetId?: string;
  meta: WorkbookMeta;
}

export interface MacroResponse {
  commandsApplied: number;
  logs: string[];
  meta: WorkbookMeta;
}

export interface GoalSeekResult {
  converged: boolean;
  foundValue: number;
  targetResult: number;
  iterations: number;
}

export interface PrintOptions {
  landscape: boolean;
  fitToPageWidth: boolean;
  showGridlines: boolean;
  repeatHeaderRow: boolean;
  pageSubtotals?: boolean;
  oneCPageNumbers?: boolean;
  /** Paper size key (A4, A3, A5, Letter, Legal); empty keeps the sheet's. */
  paper?: string;
  /** Margin preset: normal, narrow or wide; empty keeps the sheet's. */
  margins?: string;
  /** width = all columns on one page, page = whole sheet on one page, none = actual size. */
  fitMode?: "width" | "page" | "none";
}

export interface ChartSuggestion {
  type: ChartType;
  title: string;
  reason: string;
}

export interface PivotSuggestion {
  title: string;
  reason: string;
  rowFieldCol: number;
  colFieldCol: number;
  valueFieldCol: number;
  agg: string;
  dateGroup: string;
}

export type ShapeKind =
  | "textbox"
  | "rect"
  | "roundRect"
  | "ellipse"
  | "rightArrow"
  | "line"
  | "triangle"
  | "rtTriangle"
  | "diamond"
  | "pentagon"
  | "hexagon"
  | "octagon"
  | "parallelogram"
  | "trapezoid"
  | "star4"
  | "star5"
  | "star6"
  | "star8"
  | "plus"
  | "can"
  | "frame"
  | "cloud"
  | "heart"
  | "lightningBolt"
  | "sun"
  | "moon"
  | "donut"
  | "cube"
  | "foldedCorner"
  | "bevel"
  | "leftArrow"
  | "upArrow"
  | "downArrow"
  | "leftRightArrow"
  | "upDownArrow"
  | "quadArrow"
  | "chevron"
  | "homePlate"
  | "wedgeRectCallout"
  | "wedgeRoundRectCallout"
  | "wedgeEllipseCallout"
  | "cloudCallout"
  | "flowChartProcess"
  | "flowChartDecision"
  | "flowChartInputOutput"
  | "flowChartTerminator"
  | "flowChartDocument"
  | "flowChartPredefinedProcess"
  | "flowChartPreparation"
  | "flowChartConnector"
  | "flowChartDelay"
  | "flowChartDisplay"
  | "flowChartExtract"
  | "flowChartOr"
  | "flowChartSummingJunction"
  | "flowChartSort"
  | "flowChartAlternateProcess";

export interface ShapeSpec {
  id: string;
  kind: ShapeKind;
  x: number;
  y: number;
  width: number;
  height: number;
  text?: string;
  fill?: string;
  line?: string;
  color?: string;
  fontSize?: number;
  bold?: boolean;
  italic?: boolean;
  align?: string;
  groupId?: string;
}

export interface ShapeMove {
  id: string;
  x: number;
  y: number;
  width: number;
  height: number;
}

export type ArrangeAction =
  | "front"
  | "forward"
  | "backward"
  | "back"
  | "alignLeft"
  | "alignCenter"
  | "alignRight"
  | "alignTop"
  | "alignMiddle"
  | "alignBottom"
  | "distributeH"
  | "distributeV";

export interface BankImportResponse {
  mutation: MutationResponse;
  sheetId: string;
  sheetName: string;
  transactionCount: number;
  totalCredit: number;
  totalDebit: number;
}

export interface EDOImportResponse {
  mutation: MutationResponse;
  sheetId: string;
  sheetName: string;
  docKind: string;
  docNumber: string;
  itemCount: number;
  total: number;
}

export interface ReconcileRequest {
  leftSheetId: string;
  rightSheetId: string;
  leftKeyCol: number;
  rightKeyCol: number;
  leftDocCol: number;
  rightDocCol: number;
  leftNameCol: number;
  rightNameCol: number;
  leftAmountCol: number;
  rightAmountCol: number;
  fuzzyThreshold: number;
  tolerance: number;
}

export interface ReconcileResponse {
  mutation: MutationResponse;
  sheetId: string;
  sheetName: string;
  matchedCount: number;
  diffCount: number;
  leftOnlyCount: number;
  rightOnlyCount: number;
  netDiff: number;
}

export interface TemplateInfo {
  id: string;
  name: string;
  category: string;
  description: string;
  sheetName: string;
}

export interface SlicerSpec {
  id: string;
  kind: "slicer" | "timeline";
  tableName: string;
  pivotSheetId?: string;
  field: string;
  caption: string;
  x: number;
  y: number;
  width: number;
  height: number;
  from?: string;
  to?: string;
  level?: "month" | "quarter" | "year";
}

export interface SlicerItem {
  value: string;
  selected: boolean;
  hasData: boolean;
}

export interface SlicerView {
  spec: SlicerSpec;
  items: SlicerItem[];
  periods: string[];
  filtered: boolean;
  error?: string;
}

export interface SheetObjects {
  shapes: ShapeSpec[];
  slicers: SlicerView[];
  background?: string;
}

export interface PageHeaderFooter {
  header?: string;
  footer?: string;
}

export interface PivotPreview {
  headers: string[];
  rows: string[][];
  totalRows: number;
  categories: string[];
  series: ChartSeries[];
}

export interface PageMargins {
  top: number;
  bottom: number;
  left: number;
  right: number;
  header: number;
  footer: number;
}

/** Print layout of a sheet (Page Layout tab). Margins are in inches, as in .xlsx. */
export interface PageSetup {
  custom: boolean;
  landscape: boolean;
  paper: string;
  margins: PageMargins;
  scale: number;
  fitToPage: boolean;
  fitWidth: number;
  fitHeight: number;
  printArea?: RangeRefJSON | null;
  titleRows?: [number, number] | null;
  titleCols?: [number, number] | null;
  printGridlines: boolean;
  printHeadings: boolean;
  centerH: boolean;
  centerV: boolean;
  rowBreaks: number[];
  colBreaks: number[];
}

export interface SubtotalField {
  offset: number;
  header: string;
  numeric: boolean;
}

export interface FormulaPreview {
  value: string;
  isError: boolean;
  errorMsg?: string;
}

export interface EvalStep {
  formula: string;
  highlightStart: number;
  highlightEnd: number;
  subExpr: string;
  result: string;
  isError: boolean;
}

export type FormulaIssueKind = "error" | "number_as_text" | "inconsistent_formula" | "empty_ref";

export interface FormulaIssue {
  sheetId: string;
  row: number;
  col: number;
  addr: string;
  kind: FormulaIssueKind;
  title: string;
  detail: string;
  formula?: string;
  value: string;
}

export interface WatchItemDTO {
  id: string;
  sheetId: string;
  sheetName: string;
  row: number;
  col: number;
  addr: string;
  name?: string;
  value: string;
  formula?: string;
}

export type NumberLocale = "en" | "ru";

export type EnterMove = "down" | "right" | "up" | "left" | "none";

export type ThemeMode = "light" | "dark" | "system";

export interface UserSettings {
  // General
  userName: string;
  theme: ThemeMode;
  palette: string;
  fontFamily: string;
  fontSize: number;
  newSheetCount: number;
  // Formulas
  manualCalc: boolean;
  iterative: boolean;
  maxIterations: number;
  maxChange: number;
  formulaAutocomplete: boolean;
  // Editing
  enterMove: EnterMove;
  numberLocale: NumberLocale;
  tourDone: boolean;
  keepVersions: number;
  // View
  showFormulaBar: boolean;
  showStatusBar: boolean;
  showGridlines: boolean;
  defaultZoom: number;
  // Saving
  autoSave: boolean;
  autoSaveMinutes: number;
  defaultFolder: string;
  recentLimit: number;
}

export interface UpdateInfo {
  current: string;
  latest: string;
  newer: boolean;
  url: string;
  notes: string;
  command: string;
}

export interface DataImportResult {
  mutation: MutationResponse;
  sheetName: string;
  rows: number;
  cols: number;
  path: string;
}

export interface ColumnStats {
  rows: number;
  empty: number;
  numbers: number;
  text: number;
  bools: number;
  errors: number;
  numbersAsText: number;
  unique: number;
  duplicates: number;
  min: number;
  max: number;
  mean: number;
  median: number;
  stdDev: number;
  q1: number;
  q3: number;
  outliers: number;
  outlierSample: number[];
  minLen: number;
  maxLen: number;
  top: { value: string; count: number }[];
  histogram: { from: number; to: number; count: number }[];
  kind: string;
}

export interface ColumnProfile {
  column: string;
  header: string;
  firstRow: number;
  lastRow: number;
  stats: ColumnStats;
}

export interface FixTypesResult {
  mutation: MutationResponse;
  numbers: number;
  dates: number;
  trimmed: number;
}

export interface RegexSplitRequest {
  sheetId: string;
  col: number;
  r1: number;
  r2: number;
  pattern: string;
  mode: "split" | "extract";
}

export interface StatsRequest {
  sheetId: string;
  range: string;
  hasHeader: boolean;
}

export interface RegressionRequest {
  sheetId: string;
  yRange: string;
  xRange: string;
  hasHeader: boolean;
}

export interface Report1CRequest {
  sheetId: string;
  dropTotals: boolean;
  dropEmptyCols: boolean;
  convertText: boolean;
}

export interface Report1CResult {
  mutation: MutationResponse;
  sheetName: string;
  title: string;
  headerRow: number;
  headerLines: number;
  rows: number;
  cols: number;
  totalsDropped: number;
  converted: number;
}

export interface RecentFile {
  path: string;
  name: string;
  folder: string;
  openedAt: string;
  missing: boolean;
  pinned: boolean;
}

export interface WorkbookInfo {
  name: string;
  path: string;
  sheets: number;
  cells: number;
  sizeBytes: number;
  modifiedAt: string;
  creator: string;
  lastModifiedBy: string;
  dirty: boolean;
}

export interface AboutInfo {
  name: string;
  version: string;
  developer: string;
  repoUrl: string;
}
