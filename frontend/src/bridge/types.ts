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
  ref: { r: number; c: number };
  addr: string;
  text: string;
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
  | "scatter";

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
}

export interface ChartSeries {
  name: string;
  values: number[];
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

export type ShapeKind = "textbox" | "rect" | "roundRect" | "ellipse" | "rightArrow" | "line";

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
}

export interface SlicerSpec {
  id: string;
  kind: "slicer" | "timeline";
  tableName: string;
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
}

export interface PageHeaderFooter {
  header?: string;
  footer?: string;
}
