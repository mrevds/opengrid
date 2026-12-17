import type {
  CellDiffDTO,
  CellStyle,
  CFRule,
  FormulaSuggestion,
  NamedCellStyle,
  ThreadCommentDTO,
  ChartData,
  ChartSpec,
  ChartSuggestion,
  PageHeaderFooter,
  PageSetup,
  EquationDTO,
  SmartArtDTO,
  EmbeddedObjectDTO,
  SubtotalField,
  PivotSuggestion,
  SheetObjects,
  ShapeMove,
  ShapeSpec,
  ClipboardPayload,
  DefinedNameDTO,
  SheetProtectionOptions,
  EvalStep,
  FindMatchDTO,
  FindRequest,
  ReplaceResult,
  PasteHTMLResult,
  VersionDTO,
  VersionDiffDTO,
  FormulaIssue,
  FormulaPreview,
  GoalSeekResult,
  MacroResponse,
  MergeDTO,
  MutationResponse,
  FlashFillResponse,
  AdvancedFilterRequest,
  AdvancedFilterResponse,
  ConsolidateRequest,
  ScenarioDTO,
  ScenarioCellDTO,
  ScenarioInput,
  ForecastRequest,
  ForecastPreview,
  SolverRequest,
  SolverResponse,
  CSVWizardOptions,
  CSVPreviewResponse,
  CSVImportResponse,
  FuzzyDedupRequest,
  FuzzyDedupResponse,
  FuzzyJoinRequest,
  FillSeriesRequest,
  WorkbookStatsDTO,
  CommentItemDTO,
  SpellIssueDTO,
  PivotPreview,
  PivotRequest,
  PlatformInfo,
  PrintOptions,
  SelectionStats,
  SortKeyDTO,
  SQLQueryResponse,
  StylePatch,
  TraceResult,
  ValidationRule,
  ViewportRequest,
  ViewportResponse,
  WatchItemDTO,
  WorkbookMeta,
  WorkbookTheme,
  UserSettings,
  AboutInfo,
  RecentFile,
  WorkbookInfo,
  BankImportResponse,
  Report1CRequest,
  Report1CResult,
  DataImportResult,
  UpdateInfo,
  ColumnProfile,
  FixTypesResult,
  RegexSplitRequest,
  StatsRequest,
  RegressionRequest,
  ReconcileRequest,
  ReconcileResponse,
  DiagnosticReport,
  PowerQuery,
  KPICardSpec,
  KPICardDTO,
  DBConnectionSpec,
  BigDataSheetInfo,
  WorkbookTabInfo
} from "./types";

interface WailsAppBinding {
  GetPlatformInfo(): Promise<PlatformInfo>;
  GetSettings(): Promise<UserSettings>;
  SaveSettings(s: UserSettings): Promise<UserSettings>;
  GetAbout(): Promise<AboutInfo>;
  CheckForUpdates(): Promise<UpdateInfo>;
  OpenReleasesPage(url: string): Promise<void>;
  OpenRepoPage(): Promise<void>;
  GetPendingCrashReport(): Promise<DiagnosticReport | null>;
  DismissCrashReport(): Promise<void>;
  BuildFileIssueReport(description: string): Promise<DiagnosticReport>;
  BuildFrontendCrashReport(message: string, stack: string): Promise<DiagnosticReport>;
  OpenIssueReportURL(issueUrl: string): Promise<void>;
  ChooseFolder(): Promise<string>;
  RefreshWorkbookView(): Promise<MutationResponse>;
  OpenFile(path: string): Promise<MutationResponse>;
  ListRecentFiles(): Promise<RecentFile[] | null>;
  RemoveRecentFile(path: string): Promise<void>;
  ClearRecentFiles(): Promise<void>;
  GetWorkbookInfo(): Promise<WorkbookInfo>;
  GetFunctionNames(): Promise<string[]>;
  GetFontFamilies(): Promise<string[]>;
  GetWorkbookMeta(): Promise<WorkbookMeta>;
  GetViewport(req: ViewportRequest): Promise<ViewportResponse>;
  GetCellRaw(sheetId: string, row: number, col: number): Promise<string>;
  GetCellStyle(sheetId: string, row: number, col: number): Promise<CellStyle>;
  GetSelectionStats(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<SelectionStats>;
  FindEdgeCell(sheetId: string, row: number, col: number, dRow: number, dCol: number): Promise<{ r: number; c: number }>;
  SetCellInputConfirmed(sheetId: string, row: number, col: number, raw: string): Promise<MutationResponse>;
  SetCellInput(sheetId: string, row: number, col: number, raw: string): Promise<MutationResponse>;
  CheckFormulaSuggestion?(raw: string): Promise<FormulaSuggestion>;
  ClearRange(sheetId: string, r1: number, c1: number, r2: number, c2: number, clearStyles: boolean): Promise<MutationResponse>;
  ClearFormatting(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<MutationResponse>;
  PreviewNumberFormat(code: string, raw: string): Promise<string>;
  AdjustDecimals(sheetId: string, r1: number, c1: number, r2: number, c2: number, delta: number): Promise<MutationResponse>;
  ApplyStylePatch(sheetId: string, r1: number, c1: number, r2: number, c2: number, patch: StylePatch): Promise<MutationResponse>;
  CopyFormatRange(sheetId: string, srcR: number, srcC: number, r1: number, c1: number, r2: number, c2: number): Promise<MutationResponse>;
  CopyRange(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<ClipboardPayload>;
  PasteTSV(sheetId: string, startRow: number, startCol: number, tsv: string, srcRow: number, srcCol: number, shiftFormulas: boolean): Promise<MutationResponse>;
  PasteSpecial(sheetId: string, startRow: number, startCol: number, tsv: string, mode: string): Promise<MutationResponse>;
  AutoFillWithMode(sheetId: string, srcR1: number, srcC1: number, srcR2: number, srcC2: number, dstR1: number, dstC1: number, dstR2: number, dstC2: number, mode: string): Promise<MutationResponse>;
  AutoFill(sheetId: string, srcR1: number, srcC1: number, srcR2: number, srcC2: number, dstR1: number, dstC1: number, dstR2: number, dstC2: number): Promise<MutationResponse>;
  AutoFillDownAdjacent(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<MutationResponse>;
  TraceCell(sheetId: string, row: number, col: number): Promise<TraceResult>;
  SetAutoRecalc(enabled: boolean): Promise<WorkbookMeta>;
  RecalcNow(): Promise<MutationResponse>;
  DuplicateSheet(sheetId: string): Promise<MutationResponse>;
  MoveSheet(sheetId: string, delta: number): Promise<MutationResponse>;
  SetSheetTabColor(sheetId: string, color: string): Promise<MutationResponse>;
  RefreshPivot(sheetId: string): Promise<MutationResponse>;
  ListImportedQueries(): Promise<Array<{ name: string; m: string }>>;
  UpdateChartGeometry(sheetId: string, chartId: string, x: number, y: number, w: number, h: number): Promise<void>;
  ExportPrintHTML(sheetId: string): Promise<string>;
  ExportPrintHTMLWithOptions(sheetId: string, opts: PrintOptions): Promise<string>;
  AutoSum(sheetId: string, row: number, col: number): Promise<MutationResponse>;
  FillDown(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<MutationResponse>;
  FillRight(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<MutationResponse>;
  FillSeries(sheetId: string, req: FillSeriesRequest): Promise<MutationResponse>;
  SetMultiSelectionInput(sheetId: string, anchorRow: number, anchorCol: number, ranges: MergeDTO[], raw: string): Promise<MutationResponse>;
  FlashFill(sheetId: string, row: number, col: number): Promise<FlashFillResponse>;
  AdvancedFilter(sheetId: string, req: AdvancedFilterRequest): Promise<AdvancedFilterResponse>;
  Consolidate(sheetId: string, req: ConsolidateRequest): Promise<MutationResponse>;
  ListScenarios(sheetId: string): Promise<ScenarioDTO[]>;
  ResolveScenarioCells(sheetId: string, changing: string): Promise<ScenarioCellDTO[]>;
  SaveScenario(sheetId: string, oldName: string, input: ScenarioInput): Promise<MutationResponse>;
  DeleteScenario(sheetId: string, name: string): Promise<MutationResponse>;
  ShowScenario(sheetId: string, name: string): Promise<MutationResponse>;
  ScenarioSummary(sheetId: string, resultCells: string): Promise<MutationResponse>;
  PreviewForecastSheet(sheetId: string, req: ForecastRequest): Promise<ForecastPreview>;
  CreateForecastSheet(sheetId: string, req: ForecastRequest): Promise<MutationResponse>;
  RunSolver(sheetId: string, req: SolverRequest): Promise<SolverResponse>;
  ChooseCSVFile(): Promise<string>;
  PreviewCSVFile(opts: CSVWizardOptions): Promise<CSVPreviewResponse>;
  ImportCSVWithOptions(sheetId: string, opts: CSVWizardOptions): Promise<CSVImportResponse>;
  CreateDataTable(sheetId: string, r1: number, c1: number, r2: number, c2: number, rowInput: string, colInput: string): Promise<MutationResponse>;
  GetCurrentRegion(sheetId: string, row: number, col: number): Promise<MergeDTO>;
  RemoveDuplicates(sheetId: string, r1: number, c1: number, r2: number, c2: number, hasHeader: boolean): Promise<number>;
  RemoveDuplicatesFuzzy(sheetId: string, req: FuzzyDedupRequest): Promise<FuzzyDedupResponse>;
  TextToColumnsEx(sheetId: string, r1: number, c1: number, r2: number, c2: number, req: { delimiters: string; consecutive: boolean; qualifier: string; overwrite: boolean }): Promise<number>;
  RemoveDuplicatesByColumns(sheetId: string, r1: number, c1: number, r2: number, c2: number, hasHeader: boolean, cols: number[]): Promise<{ removed: number; remaining: number }>;
  TextToColumns(sheetId: string, r1: number, c1: number, r2: number, c2: number, delimiter: string): Promise<number>;
  GoalSeek(sheetId: string, targetA1: string, changingA1: string, goalVal: number): Promise<GoalSeekResult>;
  AddRowGroup(sheetId: string, r1: number, r2: number): Promise<MutationResponse>;
  ToggleRowGroup(sheetId: string, groupId: string): Promise<MutationResponse>;
  GetSheetProtection(sheetId: string): Promise<{ protected: boolean; hasPassword: boolean; options: SheetProtectionOptions }>;
  ProtectSheet(sheetId: string, password: string, options: SheetProtectionOptions): Promise<MutationResponse>;
  UnprotectSheet(sheetId: string, password: string): Promise<MutationResponse>;
  SetSheetProtected(sheetId: string, isProtected: boolean): Promise<MutationResponse>;
  SetWorkbookProtected(isProtected: boolean): Promise<MutationResponse>;
  GetWorkbookStats(sheetId: string): Promise<WorkbookStatsDTO>;
  ListComments(sheetId: string): Promise<CommentItemDTO[]>;
  DeleteAllComments(sheetId: string): Promise<MutationResponse>;
  AddThreadComment(sheetId: string, row: number, col: number, text: string): Promise<MutationResponse>;
  ReplyThreadComment(sheetId: string, row: number, col: number, text: string): Promise<MutationResponse>;
  ResolveThreadComment(sheetId: string, row: number, col: number, resolved: boolean): Promise<MutationResponse>;
  DeleteThreadComment(sheetId: string, row: number, col: number): Promise<MutationResponse>;
  ListThreadComments(sheetId: string): Promise<ThreadCommentDTO[]>;
  CheckSheetSpelling(sheetId: string): Promise<SpellIssueDTO[]>;
  ReplaceSpellWord(sheetId: string, row: number, col: number, wrongWord: string, replacement: string): Promise<MutationResponse>;
  AddUserDictionaryWord(word: string): Promise<void>;
  SetRangeUnlocked(sheetId: string, r1: number, c1: number, r2: number, c2: number, unlocked: boolean): Promise<MutationResponse>;
  AddSparkline(sheetId: string, targetRow: number, targetCol: number, r1: number, c1: number, r2: number, c2: number, sparkType: string, color: string): Promise<MutationResponse>;
  OpenCellHyperlink(sheetId: string, row: number, col: number): Promise<void>;
  CreateTable(sheetId: string, name: string, r1: number, c1: number, r2: number, c2: number, hasTotalRow: boolean): Promise<MutationResponse>;
  DeleteTable(sheetId: string, name: string): Promise<MutationResponse>;
  AddColGroup(sheetId: string, c1: number, c2: number): Promise<MutationResponse>;
  ToggleColGroup(sheetId: string, groupId: string): Promise<MutationResponse>;
  SetHyperlink(sheetId: string, row: number, col: number, url: string): Promise<MutationResponse>;
  AddImage(sheetId: string, anchorRow: number, anchorCol: number, dataUrl: string, ext: string, x: number, y: number, w: number, h: number): Promise<MutationResponse>;
  UpdateImageGeometry(sheetId: string, imageId: string, x: number, y: number, w: number, h: number): Promise<void>;
  DeleteImage(sheetId: string, imageId: string): Promise<MutationResponse>;
  SetIterativeCalc(enabled: boolean, maxIter: number, maxChange: number): Promise<MutationResponse>;
  UnpivotToNewSheet(sheetId: string, r1: number, c1: number, r2: number, c2: number, idCols: number): Promise<MutationResponse>;
  JoinSheetsToNew(leftSheetId: string, rightSheetId: string, leftKey: string, rightKey: string, joinType: string): Promise<MutationResponse>;
  JoinSheetsFuzzyToNew(leftSheetId: string, req: FuzzyJoinRequest): Promise<MutationResponse>;
  DiffWithSheet(sheetA: string, sheetB: string): Promise<CellDiffDTO[]>;
  SaveEncryptedDialog(password: string): Promise<MutationResponse>;
  OpenEncryptedDialog(password: string): Promise<MutationResponse>;
  ApplyOuterBorder(sheetId: string, r1: number, c1: number, r2: number, c2: number, thick: boolean, color: string): Promise<MutationResponse>;
  MoveRange(sheetId: string, srcR1: number, srcC1: number, srcR2: number, srcC2: number, dstR: number, dstC: number): Promise<MutationResponse>;
  AutoFitRow(sheetId: string, row: number): Promise<MutationResponse>;
  SortRangeMulti(sheetId: string, r1: number, c1: number, r2: number, c2: number, keys: SortKeyDTO[], hasHeader: boolean): Promise<MutationResponse>;
  SetSheetHidden(sheetId: string, hidden: boolean): Promise<MutationResponse>;
  ListCFRules(sheetId: string): Promise<CFRule[]>;
  RemoveCFRule(sheetId: string, ruleId: string): Promise<MutationResponse>;
  MoveCFRule(sheetId: string, ruleId: string, delta: number): Promise<MutationResponse>;
  UpdateCFRuleOptions(sheetId: string, ruleId: string, stopIfTrue: boolean): Promise<MutationResponse>;
  GetRangeHeaders(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<string[]>;
  Undo(): Promise<MutationResponse>;
  Redo(): Promise<MutationResponse>;
  ResizeCol(sheetId: string, col: number, width: number): Promise<MutationResponse>;
  AutoFitCol(sheetId: string, col: number): Promise<MutationResponse>;
  ResizeRow(sheetId: string, row: number, height: number): Promise<MutationResponse>;
  InsertRows(sheetId: string, atRow: number, count: number): Promise<MutationResponse>;
  DeleteRows(sheetId: string, atRow: number, count: number): Promise<MutationResponse>;
  InsertCols(sheetId: string, atCol: number, count: number): Promise<MutationResponse>;
  DeleteCols(sheetId: string, atCol: number, count: number): Promise<MutationResponse>;
  SetRowHidden(sheetId: string, row: number, hidden: boolean): Promise<MutationResponse>;
  SetColHidden(sheetId: string, col: number, hidden: boolean): Promise<MutationResponse>;
  SetComment(sheetId: string, row: number, col: number, text: string): Promise<MutationResponse>;
  ToggleMerge(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<MutationResponse>;
  // Home tab
  ShiftCells(sheetId: string, r1: number, c1: number, r2: number, c2: number, direction: "down" | "right" | "up" | "left"): Promise<MutationResponse>;
  MergeCells(sheetId: string, r1: number, c1: number, r2: number, c2: number, mode: "center" | "merge" | "across" | "unmerge"): Promise<MutationResponse>;
  ClearRangeMode(sheetId: string, r1: number, c1: number, r2: number, c2: number, mode: "all" | "formats" | "contents" | "comments" | "links"): Promise<MutationResponse>;
  SelectSpecial(sheetId: string, r1: number, c1: number, r2: number, c2: number, kind: string): Promise<MergeDTO[] | null>;
  ApplyCellStyle(sheetId: string, r1: number, c1: number, r2: number, c2: number, name: string): Promise<MutationResponse>;
  ListCellStyles(): Promise<NamedCellStyle[]>;
  SaveCustomCellStyle(name: string, category: string, style: CellStyle): Promise<MutationResponse>;
  SaveCellStyleFromCell(sheetId: string, row: number, col: number, name: string): Promise<MutationResponse>;
  DeleteCustomCellStyle(name: string): Promise<MutationResponse>;
  FillUp(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<MutationResponse>;
  FillLeft(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<MutationResponse>;
  SetRowsHidden(sheetId: string, r1: number, r2: number, hidden: boolean): Promise<MutationResponse>;
  SetColsHidden(sheetId: string, c1: number, c2: number, hidden: boolean): Promise<MutationResponse>;
  AutoSumFunc(sheetId: string, row: number, col: number, fn: string): Promise<MutationResponse>;
  PasteFromRange(srcSheetId: string, r1: number, c1: number, r2: number, c2: number, dstSheetId: string, dstRow: number, dstCol: number, mode: "formats" | "colwidths"): Promise<MutationResponse>;
  SetFreezePanes(sheetId: string, rows: number, cols: number): Promise<MutationResponse>;
  SortRange(sheetId: string, r1: number, c1: number, r2: number, c2: number, sortCol: number, desc: boolean, hasHeader: boolean): Promise<MutationResponse>;
  ToggleAutoFilter(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<MutationResponse>;
  GetColumnUniqueValues(sheetId: string, col: number): Promise<string[]>;
  ApplyAutoFilter(sheetId: string, r1: number, c1: number, r2: number, c2: number, filterCol: number, criteria: string): Promise<MutationResponse>;
  ApplyColumnValuesFilter(sheetId: string, col: number, allowedValues: string[]): Promise<MutationResponse>;
  ClearAutoFilter(sheetId: string): Promise<MutationResponse>;
  FindInSheet(sheetId: string, queryText: string, matchCase: boolean, wholeCell: boolean): Promise<FindMatchDTO[]>;
  FindAll(req: FindRequest): Promise<FindMatchDTO[]>;
  ReplaceAll(req: FindRequest): Promise<ReplaceResult>;
  ListVersions(): Promise<VersionDTO[]>;
  SetRecentPinned(path: string, pinned: boolean): Promise<void>;
  OpenInNewWindow(path: string): Promise<void>;
  RestoreVersion(id: string): Promise<MutationResponse>;
  CompareWithVersion(id: string): Promise<VersionDiffDTO[]>;
  PasteHTML(sheetId: string, startRow: number, startCol: number, html: string): Promise<PasteHTMLResult>;
  ReplaceInSheet(sheetId: string, findText: string, replaceText: string, matchCase: boolean, wholeCell: boolean): Promise<MutationResponse>;
  AddCFRule(sheetId: string, rule: CFRule): Promise<MutationResponse>;
  ClearCFRules(sheetId: string): Promise<MutationResponse>;
  AddValidationRule(sheetId: string, rule: ValidationRule): Promise<MutationResponse>;
  GetValidationAt(sheetId: string, row: number, col: number): Promise<ValidationRule | null>;
  ClearValidation(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<MutationResponse>;
  GetDropdownOptions(sheetId: string, row: number, col: number): Promise<string[]>;
  AddChart(spec: ChartSpec): Promise<ChartData>;
  GetCharts(sheetId: string): Promise<ChartData[]>;
  DeleteChart(sheetId: string, chartId: string): Promise<void>;
  CreatePivot(req: PivotRequest): Promise<MutationResponse>;
  CreatePivotAt(req: PivotRequest, sheetId: string, row: number, col: number): Promise<MutationResponse>;
  RefreshEmbeddedPivots(sheetId: string): Promise<MutationResponse>;
  EmbeddedPivotAt(sheetId: string, row: number, col: number): Promise<boolean>;
  DefineName(name: string, refersTo: string): Promise<MutationResponse>;
  DeleteName(name: string): Promise<MutationResponse>;
  ListNames(): Promise<DefinedNameDTO[]>;
  RunSQL(sqlText: string, materialize: boolean): Promise<SQLQueryResponse>;
  RunMacro(sheetId: string, source: string): Promise<MacroResponse>;
  StartMacroRecording(): Promise<void>;
  StopMacroRecording(): Promise<string>;
  IsMacroRecording(): Promise<boolean>;
  GetRecordedMacro(): Promise<string>;
  ListRecoverySnapshots(): Promise<string[]>;
  RecoverSnapshot(path: string): Promise<MutationResponse>;
  DiscardRecoverySnapshot(path: string): Promise<void>;
  AddSheet(name: string): Promise<MutationResponse>;
  SwitchSheet(sheetId: string): Promise<MutationResponse>;
  RenameSheet(sheetId: string, newName: string): Promise<MutationResponse>;
  DeleteSheet(sheetId: string): Promise<MutationResponse>;
  NewWorkbook(): Promise<MutationResponse>;
  OpenFileDialog(): Promise<MutationResponse>;
  SaveFileDialog(): Promise<MutationResponse>;
  SaveFile(path: string): Promise<MutationResponse>;

  // Insert tab
  RecommendCharts(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<ChartSuggestion[]>;
  RecommendPivots(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<PivotSuggestion[]>;
  CreatePivotChart(req: PivotRequest, chartType: string): Promise<MutationResponse>;
  PreviewChart(spec: ChartSpec): Promise<ChartData>;
  PreviewPivot(req: PivotRequest, maxRows: number): Promise<PivotPreview>;
  AddShape(sheetId: string, spec: ShapeSpec): Promise<MutationResponse>;
  UpdateShape(sheetId: string, spec: ShapeSpec): Promise<MutationResponse>;
  UpdateShapeGeometry(sheetId: string, shapeId: string, x: number, y: number, w: number, h: number): Promise<void>;
  MoveShapes(sheetId: string, moves: ShapeMove[]): Promise<void>;
  DeleteShape(sheetId: string, shapeId: string): Promise<MutationResponse>;
  DeleteShapes(sheetId: string, shapeIds: string[]): Promise<MutationResponse>;
  GroupShapes(sheetId: string, shapeIds: string[]): Promise<MutationResponse>;
  UngroupShapes(sheetId: string, shapeIds: string[]): Promise<MutationResponse>;
  ArrangeShapes(sheetId: string, shapeIds: string[], action: string): Promise<MutationResponse>;
  ListWorkbookThemes(): Promise<WorkbookTheme[]>;
  SetWorkbookTheme(themeId: string): Promise<MutationResponse>;
  ChooseSheetBackground(sheetId: string): Promise<MutationResponse>;
  SetSheetBackgroundData(sheetId: string, ext: string, dataURL: string): Promise<MutationResponse>;
  UpdateChartOptions(
    sheetId: string,
    chartId: string,
    title: string,
    chartType: string,
    showDataLabels: boolean,
    showTrendline: boolean,
    secondaryAxis: boolean
  ): Promise<MutationResponse>;
  Import1CBankDialog(): Promise<BankImportResponse>;
  Normalize1CReport(req: Report1CRequest): Promise<Report1CResult>;
  ImportDataDialog(): Promise<DataImportResult>;
  ImportFromURL(link: string): Promise<DataImportResult>;
  ProfileColumn(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<ColumnProfile>;
  FixTypes(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<FixTypesResult>;
  RegexSplitColumn(req: RegexSplitRequest): Promise<MutationResponse>;
  DescriptiveStats(req: StatsRequest): Promise<MutationResponse>;
  Regression(req: RegressionRequest): Promise<MutationResponse>;
  ReconcileSheets(req: ReconcileRequest): Promise<ReconcileResponse>;
  AddSlicer(sheetId: string, row: number, col: number, r1: number, c1: number, r2: number, c2: number, kind: string): Promise<MutationResponse>;
  ListPivotFields(sheetId: string): Promise<string[]>;
  AddPivotSlicer(sheetId: string, fieldName: string, kind: string): Promise<MutationResponse>;
  SetSlicerSelection(sheetId: string, slicerId: string, values: string[]): Promise<MutationResponse>;
  SetTimelinePeriod(sheetId: string, slicerId: string, from: string, to: string, level: string): Promise<MutationResponse>;
  UpdateSlicerGeometry(sheetId: string, slicerId: string, x: number, y: number, w: number, h: number): Promise<void>;
  DeleteSlicer(sheetId: string, slicerId: string): Promise<MutationResponse>;
  GetSheetObjects(sheetId: string): Promise<SheetObjects>;
  SetPageHeaderFooter(sheetId: string, header: string, footer: string): Promise<MutationResponse>;
  GetPageHeaderFooter(sheetId: string): Promise<PageHeaderFooter>;

  // Page Layout tab
  GetPageSetup(sheetId: string): Promise<PageSetup>;
  SetPageSetup(sheetId: string, ps: PageSetup): Promise<MutationResponse>;

  // Data → Subtotal
  SubtotalFields(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<SubtotalField[]>;
  ApplySubtotals(
    sheetId: string,
    r1: number,
    c1: number,
    r2: number,
    c2: number,
    groupCol: number,
    fn: string,
    totalCols: number[]
  ): Promise<MutationResponse>;
  RemoveSubtotals(sheetId: string, r1: number, c1: number, r2: number, c2: number): Promise<MutationResponse>;

  // Formulas tab (Wave 3)
  PreviewFormula(sheetId: string, row: number, col: number, formula: string): Promise<FormulaPreview>;
  EvaluateFormulaSteps(sheetId: string, row: number, col: number): Promise<EvalStep[]>;
  CheckSheetErrors(sheetId: string): Promise<FormulaIssue[]>;
  ConvertTextToNumber(sheetId: string, row: number, col: number): Promise<MutationResponse>;
  AddWatch(sheetId: string, row: number, col: number): Promise<WatchItemDTO[]>;
  RemoveWatch(watchId: string): Promise<WatchItemDTO[]>;
  ListWatches(): Promise<WatchItemDTO[]>;
  CreateNamesFromSelection(
    sheetId: string,
    r1: number,
    c1: number,
    r2: number,
    c2: number,
    topRow: boolean,
    leftCol: boolean,
    bottomRow: boolean,
    rightCol: boolean
  ): Promise<MutationResponse>;

  // Wave 13: Pivot v3, Scenario PivotTable, Power Query, Dashboard KPI Cards, Parquet
  DrillDownPivot(sheetId: string, row: number, col: number): Promise<MutationResponse>;
  ScenarioPivotReport(sheetId: string, resultCells: string): Promise<MutationResponse>;
  ListPowerQueries(): Promise<PowerQuery[]>;
  SavePowerQuery(q: PowerQuery): Promise<MutationResponse>;
  DeletePowerQuery(id: string): Promise<MutationResponse>;
  RunPowerQuery(id: string): Promise<MutationResponse>;
  RefreshAllPowerQueries(): Promise<MutationResponse>;
  CreateDashboardSheet(name?: string): Promise<MutationResponse>;
  IsDashboardSheet(sheetId: string): Promise<boolean>;
  ApprovePythonForWorkbook(): Promise<MutationResponse>;
  ListKPICards(sheetId: string): Promise<KPICardDTO[]>;
  AddKPICard(sheetId: string, spec: KPICardSpec): Promise<MutationResponse>;
  UpdateKPICardGeometry(sheetId: string, cardId: string, x: number, y: number, w: number, h: number): Promise<void>;
  DeleteKPICard(sheetId: string, cardId: string): Promise<MutationResponse>;
  ImportParquetDialog(): Promise<DataImportResult>;
  ImportParquetBytes(name: string, dataB64: string): Promise<DataImportResult>;

  // Wave 13.2 & 13.4: Database Connections & BigData (10M+ rows)
  ListDBConnections(): Promise<DBConnectionSpec[]>;
  SaveDBConnection(spec: DBConnectionSpec, password: string): Promise<MutationResponse>;
  DeleteDBConnection(id: string): Promise<MutationResponse>;
  TestDBConnection(spec: DBConnectionSpec, password: string): Promise<void>;
  RunDBConnection(id: string, password: string): Promise<MutationResponse>;
  OpenBigDataDialog(): Promise<BigDataSheetInfo>;
  GetBigDataInfo(sheetId: string): Promise<BigDataSheetInfo>;
  FilterBigDataSheet(sheetId: string, colIdx: number, op: string, val: string): Promise<BigDataSheetInfo>;
  PivotBigDataSheet(sheetId: string, groupCol: number, valCol: number, agg: string): Promise<MutationResponse>;

  // Wave 15: Workbook tabs & Excel-like settings import/export
  ListWorkbookTabs(): Promise<WorkbookTabInfo[]>;
  NewWorkbookTab(): Promise<MutationResponse>;
  OpenFileInNewTab(path: string): Promise<MutationResponse>;
  OpenFileDialogInNewTab(): Promise<MutationResponse>;
  SwitchWorkbookTab(tabID: string): Promise<MutationResponse>;
  CloseWorkbookTab(tabID: string): Promise<MutationResponse>;
  ApplyExcelLikePreset(): Promise<UserSettings>;
  ImportSettingsJSON(payload: string): Promise<UserSettings>;
  ExportSettingsJSON(): Promise<string>;

  // Wave 17 Section 4: Equations, SmartArt, Embedded Objects & Screenshot
  ListEquations(sheetId: string): Promise<EquationDTO[]>;
  AddEquation(sheetId: string, req: EquationDTO): Promise<MutationResponse>;
  UpdateEquation(sheetId: string, req: EquationDTO): Promise<MutationResponse>;
  DeleteEquation(sheetId: string, id: string): Promise<MutationResponse>;
  ListSmartArts(sheetId: string): Promise<SmartArtDTO[]>;
  AddSmartArt(sheetId: string, req: SmartArtDTO): Promise<MutationResponse>;
  UpdateSmartArt(sheetId: string, req: SmartArtDTO): Promise<MutationResponse>;
  DeleteSmartArt(sheetId: string, id: string): Promise<MutationResponse>;
  ListEmbeddedObjects(sheetId: string): Promise<EmbeddedObjectDTO[]>;
  InsertEmbeddedObjectFile(sheetId: string, filePath: string, label: string, x: number, y: number): Promise<MutationResponse>;
  InsertEmbeddedObjectDialog(sheetId: string, x: number, y: number): Promise<MutationResponse>;
  OpenEmbeddedObject(sheetId: string, id: string): Promise<string>;
  SyncEmbeddedObject(sheetId: string, id: string): Promise<MutationResponse>;
  MoveEmbeddedObject(sheetId: string, id: string, x: number, y: number, w: number, h: number): Promise<MutationResponse>;
  DeleteEmbeddedObject(sheetId: string, id: string): Promise<MutationResponse>;
  CaptureScreenshot(sheetId: string, mode: string): Promise<MutationResponse>;
}

declare global {
  interface Window {
    go?: {
      app?: {
        App?: WailsAppBinding;
      };
    };
  }
}

export function getBackend(): WailsAppBinding {
  const binding = window.go?.app?.App;
  if (!binding) {
    throw new Error("OpenGrid Go backend binding (window.go.app.App) is not available.");
  }
  return binding;
}

export type BackendAPI = WailsAppBinding;
