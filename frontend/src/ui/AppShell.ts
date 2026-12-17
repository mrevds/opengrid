import type { BackendAPI } from "../bridge/api";
import type {
  PrintOptions,
  DataImportResult,
  UserSettings,
  CellStyle,
  ChartType,
  MutationResponse,
  PageSetup,
  PivotRequest,
  PivotSuggestion,
  PlatformInfo,
  ShapeKind,
  ShapeSpec,
  SelectionStats,
  StylePatch,
  WorkbookMeta,
  WorkbookTabInfo,
  CFRule
} from "../bridge/types";
import { FindBar } from "./FindBar";
import { openOptionsModal } from "./OptionsModal";
import { openUpdateDialog } from "./UpdateDialog";
import { openReportIssueDialog } from "./ReportIssueDialog";
import { openColumnProfileModal, openRegexSplitModal, openRegressionModal } from "./AnalyticsDialogs";
import { startTour, TOUR_STEPS } from "./OnboardingTour";
import { renderVersionsPane } from "./VersionsPane";
import { renderStatItems, statItems } from "./StatusStats";
import { openCommandPalette, type PaletteCommand } from "./CommandPalette";
import { openShortcutSheet } from "./ShortcutSheet";
import { cellToA1, colToName, parseA1, type CellRange } from "../grid/coords";
import { GridController, type ShortcutAction } from "../grid/GridController";
import { ChartOverlay } from "./ChartOverlay";
import { ContextMenu, type ContextMenuItem } from "./ContextMenu";
import { DashboardOverlay } from "./DashboardOverlay";
import { FilterPopup } from "./FilterPopup";
import { DEFAULT_OFFICE_FONTS } from "./fonts";
import { renderSettingsPane } from "./SettingsPane";
import { renderBackstageHome } from "./BackstageHome";
import {
  openAdvancedFilterModal,
  openCSVImportModal,
  openConsolidateModal,
  openDataTableModal,
  openFillSeriesModal,
  openForecastSheetModal,
  openReconcileModal,
  openScenarioManagerModal,
  openSolverModal,
  openSpellcheckModal,
  openWorkbookStatsModal
} from "./DataDialogs";
import { getActiveFormulaHintParts } from "./FormulaSignatures";
import { FormulaAutocomplete } from "./FormulaAutocomplete";
import { ImageOverlay } from "./ImageOverlay";
import { button, modalShell, openHeaderFooterModal, openPivotSlicerModal, openSymbolModal } from "./InsertDialogs";
import {
  CF_FORMATS,
  buildCFRule,
  openCFRuleModal,
  openCreatePivotModal,
  openCreateTableModal,
  openDataValidationModal,
  openGoalSeekModal,
  openRemoveDuplicatesModal,
  openTextToColumnsModal,
  openGoToModal,
  openMoveCopySheetModal,
  openPasswordPromptModal,
  openProtectSheetModal,
  openNameManagerModal,
  type CFDialogKind
} from "./ExcelDialogs";
import { WORDART, openRecommendedChartsDialog, openRecommendedPivotsDialog } from "./InsertGallery";
import { ObjectsOverlay } from "./ObjectsOverlay";
import { RichObjectsOverlay } from "./RichObjectsOverlay";
import { openEquationModal, openSmartArtModal } from "./RichObjectDialogs";
import { shapeDefaultSize } from "./ShapeGeometry";
import {
  openCreateNamesModal,
  openEvaluateFormulaModal,
  openFormatCellsModal,
  openConfirmModal,
  openInputModal,
  openInsertFunctionModal,
  openMultiSortModal,
  openPrintPreviewModal,
  openSparklineModal,
  openUnsavedChangesModal
} from "./Modal";
import { ExcelRibbon, type HomeCommand, type InsertCommand, type PageLayoutCommand } from "./Ribbon";
import {
  MARGIN_PRESETS,
  PAPERS,
  cm,
  editablePageSetup,
  formatArea,
  marginPresetOf,
  openPageSetupModal,
  openSubtotalModal
} from "./PageLayout";
import { openColorPalettePopup } from "./ColorPickerPopup";
import { CellStylesGallery } from "./CellStylesGallery";
import { SidePanels } from "./SidePanels";

/** Parses "A1:D20" (or a single "A1") into a normalized range. */
function parseRangeText(text: string): CellRange | null {
  const parts = text.replace(/\$/g, "").trim().split(":");
  const a = parseA1(parts[0] ?? "");
  const b = parseA1(parts[1] ?? parts[0] ?? "");
  if (!a || !b) return null;
  return { r1: Math.min(a.r, b.r), c1: Math.min(a.c, b.c), r2: Math.max(a.r, b.r), c2: Math.max(a.c, b.c) };
}

/** Color halfway between two "#RRGGBB" colors (middle stop of a two-color scale). */
function midpointHex(a: string, b: string): string {
  const ch = (hex: string, i: number): number => Number.parseInt(hex.slice(1 + i * 2, 3 + i * 2), 16);
  const mix = (i: number): string => Math.round((ch(a, i) + ch(b, i)) / 2).toString(16).padStart(2, "0");
  return `#${mix(0)}${mix(1)}${mix(2)}`;
}


export class AppShell {
  private readonly root: HTMLElement;
  private readonly api: BackendAPI;
  private readonly tabMenu = new ContextMenu();
  private readonly pageMenu = new ContextMenu();
  private readonly cellStylesGallery = new CellStylesGallery();
  private ribbon!: ExcelRibbon;
  private grid!: GridController;
  private charts!: ChartOverlay;
  private images!: ImageOverlay;
  private objects!: ObjectsOverlay;
  private richObjects!: RichObjectsOverlay;
  private dashboard!: DashboardOverlay;
  private filterPopup!: FilterPopup;
  private sidePanels!: SidePanels;
  private meta!: WorkbookMeta;
  private platform!: PlatformInfo;
  private functionNames: string[] = [];
  private settings: UserSettings | null = null;
  private formulaBarEl!: HTMLDivElement;
  private statusBarEl!: HTMLElement;
  private readonly systemDark = window.matchMedia("(prefers-color-scheme: dark)");
  private fontFamilies: string[] = [...DEFAULT_OFFICE_FONTS];
  private activeStyle: CellStyle = {};
  private traceActive = false;
  private traceMode: "both" | "precedents" | "dependents" = "both";
  private sheetBackground = "";
  private lastUiError: { message: string; stack: string } | null = null;
  private uiErrorNotified = false;

  private nameBox!: HTMLInputElement;
  private formulaInput!: HTMLInputElement;
  private formulaHint!: HTMLDivElement;
  private autocomplete!: FormulaAutocomplete;
  private wbTabsEl!: HTMLDivElement;
  private wbTabList!: HTMLDivElement;
  private workbookTabs: WorkbookTabInfo[] = [];
  private wbTabReqSeq = 0;
  private wbTabRefreshPending = false;
  private definedNames: string[] = [];
  private readonly tabViewStates = new Map<
    string,
    { sheetId: string; row: number; col: number; scrollTop: number; scrollLeft: number }
  >();
  private lastStylePatch: StylePatch | null = null;
  private tabStrip!: HTMLDivElement;
  private statusMode!: HTMLSpanElement;
  private pyBlockedBtn!: HTMLButtonElement;
  private statusStats!: HTMLSpanElement;
  private zoomSlider!: HTMLInputElement;
  private zoomLabel!: HTMLSpanElement;
  private findBar!: FindBar;
  private toastEl!: HTMLDivElement;
  private loadingOverlay!: HTMLDivElement;
  private loadingTitle!: HTMLDivElement;
  private loadingDetail!: HTMLDivElement;
  private loadingBarFill!: HTMLDivElement;
  private loadingPct!: HTMLSpanElement;
  private recoveryBanner!: HTMLDivElement;
  private imgInput!: HTMLInputElement;

  constructor(root: HTMLElement, api: BackendAPI) {
    this.root = root;
    this.api = api;
  }

  async mount(): Promise<void> {
    const [platform, meta, funcs, fonts, snapshots] = await Promise.all([
      this.api.GetPlatformInfo(),
      this.api.GetWorkbookMeta(),
      this.api.GetFunctionNames(),
      this.api.GetFontFamilies().catch(() => [...DEFAULT_OFFICE_FONTS]),
      this.api.ListRecoverySnapshots().catch(() => [] as string[])
    ]);
    this.platform = platform;
    this.meta = meta;
    this.functionNames = Array.isArray(funcs) ? funcs : [];
    if (Array.isArray(fonts) && fonts.length > 0) {
      this.fontFamilies = fonts;
    }
    const safeSnapshots = Array.isArray(snapshots) ? snapshots : [];

    this.renderLayout();
    this.ribbon.setFontFamilies(this.fontFamilies);
    // Global shortcuts that work wherever focus is (capture phase, before the grid sees them).
    window.addEventListener("keydown", (e) => {
      const mod = this.platform.primaryModifier === "Meta" ? e.metaKey : e.ctrlKey;
      if ((mod && e.shiftKey && e.code === "KeyP") || (e.altKey && !mod && e.code === "KeyQ")) {
        e.preventDefault();
        e.stopPropagation();
        this.openCommandPalette();
      } else if (e.key === "F1" && !mod) {
        e.preventDefault();
        openShortcutSheet(this.platform.primaryModifier, this.settings?.keymapPreset, this.settings?.customShortcuts);
      } else if (mod && !e.shiftKey && !e.altKey && e.code === "KeyT") {
        e.preventDefault();
        e.stopPropagation();
        void this.newWorkbookTab();
      } else if (mod && !e.shiftKey && !e.altKey && e.code === "KeyW") {
        if (this.workbookTabs.length > 1) {
          e.preventDefault();
          e.stopPropagation();
          const activeTab = this.workbookTabs.find((t) => t.active);
          if (activeTab) void this.closeWorkbookTab(activeTab);
        }
      }
    }, true);
    this.systemDark.addEventListener("change", () => {
      if (this.settings?.theme === "system") this.applyTheme();
    });
    await this.loadSettings();
    if (this.settings && !this.settings.tourDone) {
      window.setTimeout(() => { this.showTour(); }, 400);
    }
    void this.api.GetAbout().then((info) => { this.ribbon.setAbout(info); }, () => undefined);
    this.syncMeta(meta);
    this.grid.setSheet(meta.activeSheetId);
    void this.refreshCharts();
    this.refreshWorkbookTabs();
    this.refreshDefinedNames();

    if (safeSnapshots.length > 0 && safeSnapshots[0]) {
      this.showRecoveryBanner(safeSnapshots[0]);
    } else {
      void this.checkPendingCrashReport();
    }
    this.installGlobalErrorHook();

    // Listen for macOS Finder "Open With" and native Menu Bar actions.
    const wailsRuntime = (window as unknown as {
      runtime?: {
        EventsOn?: (event: string, cb: (data: unknown) => void) => void;
      };
    }).runtime;
    wailsRuntime?.EventsOn?.("opengrid:file-opened", (data: unknown) => {
      this.afterMutation(data as MutationResponse);
    });
    wailsRuntime?.EventsOn?.("opengrid:menu-action", (action: unknown) => {
      if (typeof action === "string") this.handleNativeMenuAction(action);
    });
    wailsRuntime?.EventsOn?.("opengrid:progress", (payload: unknown) => {
      const p = payload as { active?: boolean; title?: string; detail?: string; percent?: number } | null;
      if (!p) return;
      this.setLoadingState(Boolean(p.active), p.title ?? "Loading...", p.detail ?? "", p.percent ?? 0);
    });
  }

  private handleNativeMenuAction(action: string): void {
    switch (action) {
      case "file:new":
        void this.newWorkbook();
        break;
      case "file:open":
        void this.openFile();
        break;
      case "file:save":
        void this.saveFile(false);
        break;
      case "file:saveas":
        void this.saveFile(true);
        break;
      case "file:print":
        this.printSheet();
        break;
      case "edit:undo":
        void this.api.Undo().then((r) => { this.afterMutation(r); });
        break;
      case "edit:redo":
        void this.api.Redo().then((r) => { this.afterMutation(r); });
        break;
      case "edit:find":
        this.toggleFindBar();
        break;
      case "view:formulas":
        this.grid.toggleShowFormulas();
        break;
      case "view:freeze":
        this.freezeAtActive();
        break;
    }
  }

  private renderLayout(): void {
    this.root.innerHTML = "";
    const shell = document.createElement("div");
    shell.className = "og-shell";

    this.recoveryBanner = document.createElement("div");
    this.recoveryBanner.className = "og-recovery-banner";
    this.recoveryBanner.style.display = "none";
    shell.appendChild(this.recoveryBanner);

    this.imgInput = document.createElement("input");
    this.imgInput.type = "file";
    this.imgInput.accept = "image/png,image/jpeg,image/gif";
    this.imgInput.style.display = "none";
    this.imgInput.addEventListener("change", () => { this.handleImageUpload(); });
    shell.appendChild(this.imgInput);

    // 0. Workbook Tabs Strip (Wave 15.1)
    this.wbTabsEl = document.createElement("div");
    this.wbTabsEl.className = "og-wb-tabs";
    this.wbTabsEl.setAttribute("role", "tablist");
    this.wbTabsEl.setAttribute("aria-label", "Open workbooks");
    this.wbTabList = document.createElement("div");
    this.wbTabList.className = "og-wb-tab-list";
    const addWbTabBtn = document.createElement("button");
    addWbTabBtn.type = "button";
    addWbTabBtn.className = "og-wb-tab-add";
    addWbTabBtn.textContent = "+";
    addWbTabBtn.title = "New Workbook Tab";
    addWbTabBtn.setAttribute("aria-label", "New Workbook Tab");
    addWbTabBtn.addEventListener("click", () => { void this.newWorkbookTab(); });
    const openWbTabBtn = document.createElement("button");
    openWbTabBtn.type = "button";
    openWbTabBtn.className = "og-wb-tab-open";
    openWbTabBtn.textContent = "Open Tab";
    openWbTabBtn.title = "Open File in New Tab";
    openWbTabBtn.addEventListener("click", () => { void this.openFileInNewTab(); });
    this.wbTabsEl.append(this.wbTabList, addWbTabBtn, openWbTabBtn);
    shell.appendChild(this.wbTabsEl);

    // 1. Excel Ribbon (Title Bar + Tabs + Command Groups + File Backstage)
    this.ribbon = new ExcelRibbon(shell, {
      onNew: () => { void this.newWorkbook(); },
      onOpen: () => { void this.openFile(); },
      onSave: () => { void this.saveFile(false); },
      onSaveAs: () => { void this.saveFile(true); },
      onPrint: () => { this.printSheet(); },
      onSettings: (host) => { void this.openSettings(host); },
      onCheckUpdates: () => { void this.checkUpdates(); },
      onReportFileIssue: () => { void this.openFileIssueReport(); },
      onOpenRepo: () => { this.api.OpenRepoPage().catch((err: unknown) => { this.showToast(String(err)); }); },
      onUndo: () => { void this.api.Undo().then((r) => { this.afterMutation(r); }); },
      onRedo: () => { void this.api.Redo().then((r) => { this.afterMutation(r); }); },
      onCut: () => { void this.grid.cutSelection(); },
      onCopy: () => { void this.grid.copySelection(); },
      onPaste: () => { void this.grid.pasteClipboard(); },
      onPasteValues: () => { void this.grid.pasteSpecial("values"); },
      onFormatPainter: () => { this.grid.armFormatPainter(); },
      onStylePatch: (patch) => { this.patchStyle(patch); },
      onBorderMode: (mode) => { this.applyBorderMode(mode); },
      onOpenFormatCells: () => { this.openFormatCells(); },
      onOpenMultiSort: () => { void this.openMultiSort(); },
      onAdjustDecimals: (delta) => { this.adjustDecimals(delta); },
      onClearFormatting: () => {
        const s = this.grid.getFullSelection();
        void this.api.ClearFormatting(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2).then((r) => {
          this.afterMutation(r);
        });
      },
      onHomeCommand: (cmd) => { void this.runHomeCommand(cmd); },
      onToggleMerge: () => {
        const s = this.grid.getActiveSelection();
        void this.api.ToggleMerge(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2).then((r) => {
          this.afterMutation(r);
        });
      },
      onInsertRow: () => {
        const s = this.grid.getActiveSelection();
        void this.api.InsertRows(this.meta.activeSheetId, s.r1, s.r2 - s.r1 + 1).then((r) => {
          this.afterMutation(r);
        });
      },
      onDeleteRow: () => {
        const s = this.grid.getActiveSelection();
        void this.api.DeleteRows(this.meta.activeSheetId, s.r1, s.r2 - s.r1 + 1).then((r) => {
          this.afterMutation(r);
        });
      },
      onAutoSum: () => {
        void this.api
          .AutoSum(this.meta.activeSheetId, this.grid.state.active.r, this.grid.state.active.c)
          .then((r) => { this.afterMutation(r); })
          .catch((err: unknown) => { this.showToast(String(err)); });
      },
      onFillDown: () => {
        const s = this.grid.getActiveSelection();
        void this.api.FillDown(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2).then((r) => {
          this.afterMutation(r);
        });
      },
      onSort: (desc) => { this.sortSelection(desc); },
      onToggleFilter: () => {
        const s = this.grid.getActiveSelection();
        void this.api.ToggleAutoFilter(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2).then((r) => {
          this.afterMutation(r);
        });
      },
      onClearFilter: () => {
        void this.api.ClearAutoFilter(this.meta.activeSheetId).then((r) => { this.afterMutation(r); });
      },
      onToggleFind: () => { this.toggleFindBar(); },
      onCreateTable: () => { void this.promptCreateTable(); },
      onCreatePivot: () => { void this.promptCreatePivot(); },
      onCFRuleDialog: (kind) => { this.promptCFRule(kind); },
      onCFQuick: (kind, variant) => { this.applyQuickCF(kind, variant); },
      onCFClearAll: () => {
        void this.api
          .ClearCFRules(this.meta.activeSheetId)
          .then((r) => { this.afterMutation(r); })
          .catch((err: unknown) => { this.showToast(String(err)); });
      },
      onCFClearSelected: () => {
        const sid = this.meta.activeSheetId;
        const sel = this.grid.getFullSelection();
        void (async () => {
          const rules = await this.api.ListCFRules(sid);
          let last: MutationResponse | null = null;
          for (const r of rules) {
            if (r.id === undefined) continue;
            const a = r.range;
            const hit = a.start.r <= sel.r2 && a.end.r >= sel.r1 && a.start.c <= sel.c2 && a.end.c >= sel.c1;
            if (hit) last = await this.api.RemoveCFRule(sid, r.id);
          }
          if (last) this.afterMutation(last);
        })().catch((err: unknown) => { this.showToast(String(err)); });
      },
      onCFManage: () => { this.sidePanels.open("cf"); },
      onDataValidation: () => { this.promptDataValidation(); },
      onRemoveDuplicates: () => { void this.promptRemoveDuplicates(); },
      onTextToColumns: () => { void this.promptTextToColumns(); },
      onGoalSeek: () => { this.promptGoalSeek(); },
      onInsertChart: (t) => { void this.insertChart(t); },
      onInsertCommand: (cmd) => { void this.runInsertCommand(cmd); },
      onPageLayoutCommand: (cmd) => { void this.runPageLayoutCommand(cmd); },
      onSubtotals: () => { void this.openSubtotals(); },
      onFlashFill: () => { void this.runFlashFill(); },
      onAdvancedFilter: () => { void this.openAdvancedFilter(); },
      onConsolidate: () => { this.openConsolidate(); },
      onDataTable: () => { this.openDataTable(); },
      onScenarios: () => { this.openScenarios(); },
      onForecastSheet: () => { void this.openForecastSheet(); },
      onSolver: () => { this.openSolver(); },
      onImportCSV: () => { void this.openImportCSV(); },
      onImport1CBank: () => {
        void this.api
          .Import1CBankDialog()
          .then((res) => {
            if (!res.sheetId) return;
            this.afterMutation(res.mutation);
            this.showToast(`1C bank statement: imported ${String(res.transactionCount)} transactions`);
          })
          .catch((err: unknown) => { this.showToast(String(err)); });
      },
      on1CReport: () => { void this.open1CReport(); },
      onImportData: () => {
        this.api.ImportDataDialog().then((r) => { this.afterDataImport(r); }, (e: unknown) => { this.showToast(String(e)); });
      },
      onImportURL: () => { this.openImportURL(); },
      onImportParquet: () => {
        this.api.ImportParquetDialog().then((r) => { this.afterDataImport(r); }, (e: unknown) => { this.showToast(String(e)); });
      },
      onOpenBigData: () => { void this.openBigData(); },
      onCreateDashboard: () => {
        void this.api
          .CreateDashboardSheet("")
          .then((r) => {
            this.afterMutation(r);
            this.showToast("Dashboard sheet created");
          })
          .catch((err: unknown) => { this.showToast(String(err)); });
      },
      onAddKPICard: () => { this.promptAddKPICard(); },
      onProfileColumn: () => { void this.openProfile(); },
      onFixTypes: () => { void this.fixTypes(); },
      onRegexSplit: () => { this.openRegexSplit(); },
      onDescriptiveStats: () => { void this.openDescriptiveStats(); },
      onRegression: () => { this.openRegression(); },
      onReconcileSheets: () => {
        openReconcileModal(this.meta.sheets, this.meta.activeSheetId, (req) => {
          void this.api
            .ReconcileSheets(req)
            .then((res) => {
              this.afterMutation(res.mutation);
              this.showToast(
                `Reconcile tables: matched ${String(res.matchedCount)}, mismatches ${String(res.diffCount)}, left only ${String(res.leftOnlyCount)}, right only ${String(res.rightOnlyCount)}`
              );
            })
            .catch((err: unknown) => { this.showToast(String(err)); });
        });
      },
      onInsertImage: () => { this.imgInput.click(); },
      onInsertSparkline: (t) => { this.promptSparkline(t); },
      onInsertHyperlink: () => { this.grid.promptHyperlink(); },
      onEditComment: () => { this.promptComment(); },
      onInsertFormulaTemplate: (tpl) => {
        this.formulaInput.focus();
        this.formulaInput.value = tpl;
        this.updateFormulaHint(tpl, tpl.length);
      },
      onOpenInsertFunction: () => { this.openInsertFunction(); },
      onCreateNamesFromSelection: () => { this.openCreateNamesFromSelection(); },
      onOpenUseInFormula: (anchor) => { void this.openUseInFormulaMenu(anchor); },
      onEvaluateFormula: () => { void this.openEvaluateFormula(); },
      onToggleShowFormulas: () => this.grid.toggleShowFormulas(),
      onToggleGridlines: () => this.grid.toggleGridlines(),
      onToggleHeaders: () => this.grid.toggleHeaders(),
      onToggleFormulaBar: () => {
        const next = this.formulaBarEl.style.display === "none";
        this.formulaBarEl.style.display = next ? "" : "none";
        if (this.settings) void this.updateSettings({ showFormulaBar: next });
        return next;
      },
      onToggleStatusBar: () => {
        const next = this.statusBarEl.style.display === "none";
        this.statusBarEl.style.display = next ? "" : "none";
        if (this.settings) void this.updateSettings({ showStatusBar: next });
        return next;
      },
      onSetPageBreakMode: (on) => {
        this.grid.setPageBreakMode(on);
        if (on) {
          void this.api.GetPageSetup(this.meta.activeSheetId).then((ps) => {
            this.grid.setPageSetup(ps);
          });
        }
      },
      onToggleTrace: () => {
        this.traceActive = !this.traceActive;
        if (!this.traceActive) this.grid.setTrace(null);
        else void this.refreshTrace();
        return this.traceActive;
      },
      onTraceMode: (mode) => {
        if (mode === "off") {
          this.traceActive = false;
          this.grid.setTrace(null);
          return;
        }
        this.traceActive = true;
        this.traceMode = mode;
        void this.refreshTrace();
      },
      onRecalcNow: () => {
        this.setLoadingState(true, "Recalculating workbook", "Updating dependent formulas...", 50);
        void this.api
          .RecalcNow()
          .then((r) => { this.afterMutation(r); })
          .finally(() => { this.setLoadingState(false, "", "", 100); });
      },
      onToggleAutoRecalc: () => {
        void this.api.SetAutoRecalc(!this.meta.autoRecalc).then((m) => {
          this.syncMeta(m);
          this.showToast(m.autoRecalc ? "Automatic calculation enabled" : "Manual calculation (press F9)");
        });
      },
      onGroupRows: () => {
        const s = this.grid.getActiveSelection();
        void this.api.AddRowGroup(this.meta.activeSheetId, s.r1, s.r2).then((r) => { this.afterMutation(r); });
      },
      onGroupCols: () => {
        const s = this.grid.getActiveSelection();
        void this.api.AddColGroup(this.meta.activeSheetId, s.c1, s.c2).then((r) => { this.afterMutation(r); });
      },
      onProtectSheet: (protect) => { void this.toggleSheetProtection(this.meta.activeSheetId, protect); },
      onUnlockSelection: () => {
        const s = this.grid.getActiveSelection();
        void this.api.SetRangeUnlocked(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2, true).then((r) => {
          this.afterMutation(r);
          this.showToast("Selected cells unlocked for editing");
        });
      },
      onToggleProtectWorkbook: () => {
        const next = !this.meta.workbookProtected;
        void this.api
          .SetWorkbookProtected(next)
          .then((r) => {
            this.afterMutation(r);
            this.showToast(next ? "Workbook structure protected" : "Workbook structure protection removed");
          })
          .catch((err: unknown) => { this.showToast(String(err)); });
      },
      onSpellcheck: () => { this.openSpellcheck(); },
      onWorkbookStats: () => { void this.openWorkbookStats(); },
      onNavigateComment: (delta) => { void this.navigateComment(delta); },
      onToggleShowAllComments: () => this.grid.toggleShowAllComments(),
      onDeleteAllComments: () => {
        void this.api
          .DeleteAllComments(this.meta.activeSheetId)
          .then((r) => {
            this.afterMutation(r);
            this.showToast("All comments on the sheet deleted");
          })
          .catch((err: unknown) => { this.showToast(String(err)); });
      },
      onFreezeAtActive: () => { this.freezeAtActive(); },
      onFreezeTopRow: () => {
        void this.api.SetFreezePanes(this.meta.activeSheetId, 1, 0).then((r) => { this.afterMutation(r); });
      },
      onFreezeFirstCol: () => {
        void this.api.SetFreezePanes(this.meta.activeSheetId, 0, 1).then((r) => { this.afterMutation(r); });
      },
      onUnfreeze: () => {
        void this.api.SetFreezePanes(this.meta.activeSheetId, 0, 0).then((r) => { this.afterMutation(r); });
      },
      onToggleSplitWindow: () => this.grid.toggleSplitWindow(),
      onZoomDelta: (d) => { this.grid.setZoom(this.grid.state.zoom + d); },
      onZoomReset: () => { this.grid.setZoom(1); },
      onZoomToSelection: () => { this.grid.zoomToSelection(); },
      onOpenPanel: (k) => { if (k === "names") this.openNameManager(); else this.sidePanels.open(k); },
      onOpenCellStylesGallery: (anchor) => { void this.openCellStylesGallery(anchor); },
      onBackstageShow: (host) => { void this.renderBackstage(host); },
      onVersions: (host) => { void this.renderVersions(host); },
      onNewWindow: () => { this.api.OpenInNewWindow("").catch((e: unknown) => { this.showToast(String(e)); }); }
    });
    shell.appendChild(this.ribbon.element);

    // 2. Classic Excel Formula Bar (Name Box | ✕ ✓ fx | Input)
    const formulaRow = document.createElement("div");
    formulaRow.className = "og-formula-bar";
    this.formulaBarEl = formulaRow;

    this.nameBox = document.createElement("input");
    this.nameBox.className = "og-name-box";
    this.nameBox.value = "A1";
    this.nameBox.title = "Cell reference, range (A1:D5), or defined name";
    this.nameBox.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        void this.jumpToAddressOrName(this.nameBox.value);
      } else if (e.key === "Escape") {
        this.grid.focusCanvas();
      }
    });
    formulaRow.appendChild(this.nameBox);

    const fxControls = document.createElement("div");
    fxControls.className = "og-fx-controls";

    const cancelFx = document.createElement("button");
    cancelFx.type = "button";
    cancelFx.className = "og-fx-btn";
    cancelFx.textContent = "✕";
    cancelFx.title = "Cancel (Esc)";
    cancelFx.addEventListener("click", () => {
      this.autocomplete.hide();
      this.formulaHint.style.display = "none";
      this.grid.updateFormulaHighlights("");
      void this.api
        .GetCellRaw(this.meta.activeSheetId, this.grid.state.active.r, this.grid.state.active.c)
        .then((raw) => { this.formulaInput.value = raw; });
    });

    const okFx = document.createElement("button");
    okFx.type = "button";
    okFx.className = "og-fx-btn og-fx-ok";
    okFx.textContent = "✓";
    okFx.title = "Enter (Enter)";
    okFx.addEventListener("click", () => {
      this.autocomplete.hide();
      this.formulaHint.style.display = "none";
      void this.grid.commitExternalFormulaBar(this.formulaInput.value).then(() => {
        void this.refreshCharts();
      });
    });

    const fxBtn = document.createElement("button");
    fxBtn.type = "button";
    fxBtn.className = "og-fx-btn og-fx-label";
    fxBtn.textContent = "fx";
    fxBtn.title = "Insert Function (fx)";
    fxBtn.addEventListener("click", () => { this.openInsertFunction(); });
    fxControls.append(cancelFx, okFx, fxBtn);
    formulaRow.appendChild(fxControls);

    const inputWrap = document.createElement("div");
    inputWrap.className = "og-formula-input-wrap";

    this.formulaInput = document.createElement("input");
    this.formulaInput.className = "og-formula-input";
    this.formulaInput.placeholder = "";
    this.formulaInput.addEventListener("input", () => {
      this.updateFormulaHint(this.formulaInput.value, this.formulaInput.selectionStart ?? this.formulaInput.value.length);
      this.grid.updateFormulaHighlights(this.formulaInput.value);
    });
    this.formulaInput.addEventListener("keydown", (e) => {
      if (e.isComposing || e.key === "Process") return;
      if (e.key === "Enter") {
        e.preventDefault();
        this.autocomplete.hide();
        this.formulaHint.style.display = "none";
        const fillAll = e.ctrlKey || e.metaKey;
        const [dr, dc] = this.grid.enterStep(e.shiftKey);
        void this.grid.commitExternalFormulaBar(this.formulaInput.value, dr, dc, fillAll).then(() => {
          void this.refreshCharts();
        });
      } else if (e.key === "Escape") {
        this.autocomplete.hide();
        this.formulaHint.style.display = "none";
        this.grid.updateFormulaHighlights("");
      }
    });
    inputWrap.appendChild(this.formulaInput);

    this.formulaHint = document.createElement("div");
    this.formulaHint.className = "og-formula-hint";
    this.formulaHint.style.display = "none";
    inputWrap.appendChild(this.formulaHint);

    this.autocomplete = new FormulaAutocomplete(
      () => this.functionNames,
      () => this.settings?.formulaAutocomplete !== false,
      () => ({
        definedNames: this.definedNames,
        tables: this.grid.cache.tables.map((t) => {
          const columns: string[] = [];
          if (t.hasHeaderRow) {
            for (let c = t.range.start.c; c <= t.range.end.c; c++) {
              const cell = this.grid.cache.getCell(t.range.start.r, c);
              if (cell?.d) columns.push(cell.d);
            }
          }
          return { name: t.name, columns };
        }),
        sheetNames: this.meta.sheets.map((s) => s.name)
      }),
      () => {
        // One argument tooltip at a time: the one under the field replaces the formula-bar hint.
        if (this.autocomplete.isTipOpen()) this.formulaHint.style.display = "none";
        else this.updateFormulaHint(this.formulaInput.value, this.formulaInput.selectionStart ?? this.formulaInput.value.length);
      }
    );
    this.autocomplete.attach(this.formulaInput);

    formulaRow.appendChild(inputWrap);
    shell.appendChild(formulaRow);

    // 3. Find & Replace Bar
    this.findBar = new FindBar(this.api, {
      getSheetId: () => this.meta.activeSheetId,
      jump: (hit) => {
        if (hit.sheetId === this.meta.activeSheetId) {
          this.grid.jumpTo(hit.ref);
          return;
        }
        void this.api.SwitchSheet(hit.sheetId).then((resp) => {
          this.afterMutation(resp);
          this.grid.jumpTo(hit.ref);
        });
      },
      afterMutation: (r) => { this.afterMutation(r); },
      focusGrid: () => { this.grid.focus(); }
    });
    shell.appendChild(this.findBar.el);

    // 4. Main Workspace (Grid + Dockable Side Drawer)
    const workspace = document.createElement("div");
    workspace.className = "og-workspace";

    const gridHost = document.createElement("main");
    gridHost.className = "og-grid-host";
    workspace.appendChild(gridHost);

    this.sidePanels = new SidePanels(workspace, this.api, {
      getActiveSheetId: () => this.meta.activeSheetId,
      getSheets: () => this.meta.sheets,
      getTables: () => this.grid.cache.tables,
      isIterativeCalc: () => Boolean(this.meta.iterativeCalc),
      getSelection: () => this.grid.getActiveSelection(),
      jumpToCell: (r, c) => { this.grid.jumpTo({ r, c }); },
      switchSheetAndJump: (sheetId, r, c) => {
        if (sheetId === this.meta.activeSheetId) {
          this.grid.jumpTo({ r, c });
          return;
        }
        void this.api.SwitchSheet(sheetId).then((resp) => {
          this.afterMutation(resp);
          this.grid.jumpTo({ r, c });
        });
      },
      onMutation: (r) => { this.afterMutation(r); },
      onMetaAndReload: () => { void this.grid.refreshViewport(true); },
      onError: (m) => { this.showToast(m); },
      onInfo: (m) => { this.showToast(m); }
    });
    shell.appendChild(workspace);

    // 5. Excel Sheet Tabs Strip
    const sheetBar = document.createElement("div");
    sheetBar.className = "og-sheet-bar";

    this.tabStrip = document.createElement("div");
    this.tabStrip.className = "og-tab-strip";

    const addTabBtn = document.createElement("button");
    addTabBtn.type = "button";
    addTabBtn.className = "og-add-sheet-btn";
    addTabBtn.textContent = "+";
    addTabBtn.title = "Insert new sheet";
    addTabBtn.addEventListener("click", () => {
      void this.api.AddSheet("").then((r) => { this.afterMutation(r); });
    });
    sheetBar.append(this.tabStrip, addTabBtn);
    shell.appendChild(sheetBar);

    // 6. Excel Status Bar (Ready | Stats | Zoom Slider)
    const statusBar = document.createElement("footer");
    statusBar.className = "og-status-bar";
    this.statusBarEl = statusBar;

    this.statusMode = document.createElement("span");
    this.statusMode.className = "og-status-mode";
    this.statusMode.textContent = "Ready";

    const statusRight = document.createElement("div");
    statusRight.className = "og-status-right";

    this.statusStats = document.createElement("span");
    this.statusStats.className = "og-status-stats";

    const zoomOut = document.createElement("button");
    zoomOut.type = "button";
    zoomOut.className = "og-zoom-btn";
    zoomOut.textContent = "−";
    zoomOut.title = "Zoom out";
    zoomOut.addEventListener("click", () => { this.grid.setZoom(this.grid.state.zoom - 0.1); });

    this.zoomSlider = document.createElement("input");
    this.zoomSlider.type = "range";
    this.zoomSlider.className = "og-zoom-slider";
    this.zoomSlider.min = "25";
    this.zoomSlider.max = "400";
    this.zoomSlider.step = "5";
    this.zoomSlider.value = "100";
    this.zoomSlider.addEventListener("input", () => {
      this.grid.setZoom(Number(this.zoomSlider.value) / 100);
    });

    const zoomIn = document.createElement("button");
    zoomIn.type = "button";
    zoomIn.className = "og-zoom-btn";
    zoomIn.textContent = "+";
    zoomIn.title = "Zoom in";
    zoomIn.addEventListener("click", () => { this.grid.setZoom(this.grid.state.zoom + 0.1); });

    this.zoomLabel = document.createElement("span");
    this.zoomLabel.className = "og-zoom-label";
    this.zoomLabel.textContent = "100%";
    this.zoomLabel.title = "Reset zoom to 100%";
    this.zoomLabel.addEventListener("click", () => { this.grid.setZoom(1); });

    statusRight.append(this.statusStats, zoomOut, this.zoomSlider, zoomIn, this.zoomLabel);
    this.pyBlockedBtn = document.createElement("button");
    this.pyBlockedBtn.type = "button";
    this.pyBlockedBtn.className = "og-status-py-blocked";
    this.pyBlockedBtn.textContent = "Python blocked · Run…";
    this.pyBlockedBtn.title = "This file has PY() formulas that are waiting for your approval";
    this.pyBlockedBtn.style.display = "none";
    this.pyBlockedBtn.addEventListener("click", () => { this.promptPython(this.meta); });
    statusBar.append(this.statusMode, this.pyBlockedBtn, statusRight);
    shell.appendChild(statusBar);

    this.toastEl = document.createElement("div");
    this.toastEl.className = "og-toast";
    this.toastEl.style.display = "none";
    shell.appendChild(this.toastEl);

    // 7. Loading / Progress Overlay (for heavy .xlsx open/save/recalc)
    this.loadingOverlay = document.createElement("div");
    this.loadingOverlay.className = "og-loading-overlay";
    this.loadingOverlay.style.display = "none";
    const card = document.createElement("div");
    card.className = "og-loading-card";
    const head = document.createElement("div");
    head.className = "og-loading-head";
    const spinner = document.createElement("span");
    spinner.className = "og-spinner";
    this.loadingTitle = document.createElement("div");
    this.loadingTitle.className = "og-loading-title";
    this.loadingTitle.textContent = "Loading...";
    head.append(spinner, this.loadingTitle);

    this.loadingDetail = document.createElement("div");
    this.loadingDetail.className = "og-loading-detail";

    const barRow = document.createElement("div");
    barRow.className = "og-loading-bar-row";
    const barTrack = document.createElement("div");
    barTrack.className = "og-loading-bar-track";
    this.loadingBarFill = document.createElement("div");
    this.loadingBarFill.className = "og-loading-bar-fill";
    barTrack.appendChild(this.loadingBarFill);
    this.loadingPct = document.createElement("span");
    this.loadingPct.className = "og-loading-pct";
    this.loadingPct.textContent = "0%";
    barRow.append(barTrack, this.loadingPct);

    card.append(head, this.loadingDetail, barRow);
    this.loadingOverlay.appendChild(card);
    shell.appendChild(this.loadingOverlay);

    this.root.appendChild(shell);

    this.charts = new ChartOverlay(gridHost, {
      onDelete: (chartId) => {
        void this.api.DeleteChart(this.meta.activeSheetId, chartId).then(() => {
          void this.refreshCharts();
        });
      },
      onGeometryChange: (chartId, x, y, w, h) => {
        void this.api.UpdateChartGeometry(this.meta.activeSheetId, chartId, x, y, w, h);
      },
      onUpdateOptions: (chartId, title, chartType, showDataLabels, showTrendline, secondaryAxis) => {
        void this.api
          .UpdateChartOptions(this.meta.activeSheetId, chartId, title, chartType, showDataLabels, showTrendline, secondaryAxis)
          .then((r) => { this.afterMutation(r); })
          .catch((err: unknown) => { this.showToast(String(err)); });
      }
    });

    this.images = new ImageOverlay(gridHost, {
      onDelete: (imageId) => {
        void this.api.DeleteImage(this.meta.activeSheetId, imageId).then((r) => {
          this.afterMutation(r);
        });
      },
      onGeometryChange: (imageId, x, y, w, h) => {
        void this.api.UpdateImageGeometry(this.meta.activeSheetId, imageId, x, y, w, h);
      }
    });

    const objErr = (p: Promise<unknown>): void => {
      p.then((r) => {
        if (r && typeof r === "object" && "meta" in r) this.afterMutation(r as MutationResponse);
      }).catch((err: unknown) => { this.showToast(String(err)); });
    };
    this.objects = new ObjectsOverlay(gridHost, {
      onShapeGeometry: (id, x, y, w, h) => { void this.api.UpdateShapeGeometry(this.meta.activeSheetId, id, x, y, w, h); },
      onShapesMove: (moves) => { void this.api.MoveShapes(this.meta.activeSheetId, moves); },
      onShapeEdit: (spec) => { objErr(this.api.UpdateShape(this.meta.activeSheetId, spec)); },
      onShapeDelete: (id) => { objErr(this.api.DeleteShape(this.meta.activeSheetId, id)); },
      onShapesDelete: (ids) => { objErr(this.api.DeleteShapes(this.meta.activeSheetId, ids)); },
      onShapeArrange: (ids, action) => { objErr(this.api.ArrangeShapes(this.meta.activeSheetId, ids, action)); },
      onShapeGroup: (ids, ungroup) => {
        objErr(ungroup
          ? this.api.UngroupShapes(this.meta.activeSheetId, ids)
          : this.api.GroupShapes(this.meta.activeSheetId, ids));
      },
      onSlicerGeometry: (id, x, y, w, h) => { void this.api.UpdateSlicerGeometry(this.meta.activeSheetId, id, x, y, w, h); },
      onSlicerSelect: (id, values) => { objErr(this.api.SetSlicerSelection(this.meta.activeSheetId, id, values)); },
      onTimelinePeriod: (id, from, to, level) => {
        objErr(this.api.SetTimelinePeriod(this.meta.activeSheetId, id, from, to, level));
      },
      onSlicerDelete: (id) => { objErr(this.api.DeleteSlicer(this.meta.activeSheetId, id)); }
    });

    this.richObjects = new RichObjectsOverlay(gridHost, {
      onEquationEdit: (spec) => {
        void openEquationModal(spec).then((updated) => {
          if (!updated) return;
          void this.api
            .UpdateEquation(this.meta.activeSheetId, { ...spec, ...updated })
            .then((r) => { this.afterMutation(r); })
            .catch((e: unknown) => { this.showToast(String(e)); });
        });
      },
      onEquationMove: (spec) => {
        void this.api
          .UpdateEquation(this.meta.activeSheetId, spec)
          .then((r) => { this.afterMutation(r); })
          .catch((e: unknown) => { this.showToast(String(e)); });
      },
      onEquationDelete: (id) => {
        void this.api
          .DeleteEquation(this.meta.activeSheetId, id)
          .then((r) => { this.afterMutation(r); })
          .catch((e: unknown) => { this.showToast(String(e)); });
      },
      onSmartArtEdit: (spec) => {
        void openSmartArtModal(spec).then((updated) => {
          if (!updated) return;
          void this.api
            .UpdateSmartArt(this.meta.activeSheetId, { ...spec, ...updated })
            .then((r) => { this.afterMutation(r); })
            .catch((e: unknown) => { this.showToast(String(e)); });
        });
      },
      onSmartArtMove: (spec) => {
        void this.api
          .UpdateSmartArt(this.meta.activeSheetId, spec)
          .then((r) => { this.afterMutation(r); })
          .catch((e: unknown) => { this.showToast(String(e)); });
      },
      onSmartArtDelete: (id) => {
        void this.api
          .DeleteSmartArt(this.meta.activeSheetId, id)
          .then((r) => { this.afterMutation(r); })
          .catch((e: unknown) => { this.showToast(String(e)); });
      },
      onEmbeddedOpen: (id) => {
        void this.api
          .OpenEmbeddedObject(this.meta.activeSheetId, id)
          .then((tmpPath) => {
            this.showToast(`Opened temporary copy: ${tmpPath} (click Sync after saving edits)`);
          })
          .catch((e: unknown) => { this.showToast(String(e)); });
      },
      onEmbeddedSync: (id) => {
        void this.api
          .SyncEmbeddedObject(this.meta.activeSheetId, id)
          .then((r) => {
            this.afterMutation(r);
            this.showToast("Embedded object edits synced into workbook");
          })
          .catch((e: unknown) => { this.showToast(String(e)); });
      },
      onEmbeddedMove: (id, x, y, w, h) => {
        void this.api
          .MoveEmbeddedObject(this.meta.activeSheetId, id, x, y, w, h)
          .then((r) => { this.afterMutation(r); })
          .catch((e: unknown) => { this.showToast(String(e)); });
      },
      onEmbeddedDelete: (id) => {
        void this.api
          .DeleteEmbeddedObject(this.meta.activeSheetId, id)
          .then((r) => { this.afterMutation(r); })
          .catch((e: unknown) => { this.showToast(String(e)); });
      }
    });

    this.dashboard = new DashboardOverlay(gridHost, {
      onDelete: (cardId) => {
        void this.api
          .DeleteKPICard(this.meta.activeSheetId, cardId)
          .then((r) => { this.afterMutation(r); })
          .catch((err: unknown) => { this.showToast(String(err)); });
      },
      onGeometryChange: (cardId, x, y, w, h) => {
        void this.api
          .UpdateKPICardGeometry(this.meta.activeSheetId, cardId, x, y, w, h)
          .catch((err: unknown) => { this.showToast(String(err)); });
      }
    });

    this.filterPopup = new FilterPopup(this.api, (r) => {
      this.afterMutation(r);
    }, () => this.grid.cache.autoFilter ?? undefined);

    this.grid = new GridController(
      gridHost,
      this.api,
      {
        onSelectionChange: (active, sel, raw, style) => {
          this.activeStyle = style;
          this.ribbon.syncStyle(style);
          this.nameBox.value = this.formatNameBoxRange(active, sel);
          this.formulaInput.value = raw;
          if (this.traceActive) void this.refreshTrace();
          this.showValidationInputMessage(active.r, active.c);
        },
        onStatsChange: (stats) => { this.renderStats(stats); },
        onMetaChange: (meta) => {
          this.syncMeta(meta);
          void this.refreshCharts();
        },
        onEditorInput: (val) => {
          this.formulaInput.value = val;
          this.updateFormulaHint(val, val.length);
        },
        onZoomChange: (z) => {
          const pct = Math.round(z * 100);
          this.zoomLabel.textContent = `${String(pct)}%`;
          this.zoomSlider.value = String(pct);
        },
        onSaveRequested: () => { void this.saveFile(false); },
        onOpenRequested: () => { void this.openFile(); },
        onFindRequested: () => { this.toggleFindBar(); },
        onGoToRequested: () => { this.promptGoTo(); },
        onSpellcheckRequested: () => { this.openSpellcheck(); },
        onPrintRequested: () => { this.printSheet(); },
        onFormatCellsRequested: () => { this.openFormatCells(); },
        onFlashFillRequested: () => { void this.runFlashFill(); },
        onShortcut: (a) => { this.runShortcut(a); },
        onModeText: (t) => {
          this.statusMode.textContent = t || (this.meta.autoRecalc ? "Ready" : "Manual calc (F9)");
        },
        onFilterHeaderClicked: (col, sx, sy) => {
          void this.filterPopup.open(this.meta.activeSheetId, col, sx, sy);
        },
        onImagesChange: (imgs) => { this.images.renderImages(imgs); },
        onViewportTransform: (vp) => {
          this.charts.setViewport(vp);
          this.images.setViewport(vp);
          this.objects.setViewport(vp);
          this.richObjects.setViewport(vp);
          this.dashboard.setViewport(vp);
        },
        onCellDoubleClick: (row, col) => {
          const sid = this.meta.activeSheetId;
          const activeTab = this.meta.sheets.find((s) => s.id === sid);
          if (!activeTab?.isPivot) return false;
          void this.api
            .DrillDownPivot(sid, row, col)
            .then((r) => {
              this.afterMutation(r);
              this.showToast("Pivot drill-down opened in new sheet");
            })
            .catch((err: unknown) => { this.showToast(String(err)); });
          return true;
        },
        onPageSetupChange: (ps) => {
          this.ribbon.syncPageSetup(ps);
          this.showToast("Page break updated");
        },
        onSplitChange: (active) => {
          this.ribbon.syncViewFlags({ splitWindow: active });
        },
        onError: (msg) => { this.showToast(msg); }
      },
      this.platform.primaryModifier
    );
    this.autocomplete.attach(this.grid.getEditorElement());
  }

  /** Keyboard shortcuts forwarded by the grid. */
  private runShortcut(a: ShortcutAction): void {
    const f = this.activeStyle.font;
    if (typeof a === "object") {
      this.patchStyle({ numFmt: a.numFmt });
      return;
    }
    switch (a) {
      case "sortAsc": this.sortSelection(false); return;
      case "sortDesc": this.sortSelection(true); return;
      case "toggleFilter": {
        const s = this.grid.getActiveSelection();
        void this.api.ToggleAutoFilter(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2).then((r) => { this.afterMutation(r); });
        return;
      }
      case "clearFilter":
        void this.api.ClearAutoFilter(this.meta.activeSheetId).then((r) => { this.afterMutation(r); });
        return;
      case "bold": this.patchStyle({ bold: !f?.bold }); return;
      case "italic": this.patchStyle({ italic: !f?.italic }); return;
      case "strike": this.patchStyle({ strikethrough: !f?.strikethrough }); return;
      case "underline": {
        const hasU = Boolean(f?.underline || f?.underlineStyle);
        this.patchStyle({ underline: !hasU, underlineStyle: hasU ? "" : "single" });
        return;
      }
      case "nextSheet":
      case "prevSheet": {
        const tabs = this.meta.sheets.filter((t) => !t.hidden);
        const i = tabs.findIndex((t) => t.id === this.meta.activeSheetId);
        const next = tabs[(i + (a === "nextSheet" ? 1 : -1) + tabs.length) % tabs.length];
        if (next && next.id !== this.meta.activeSheetId) {
          void this.api.SwitchSheet(next.id).then((r) => { this.afterMutation(r); });
        }
        return;
      }
      case "newSheet":
        void this.api.AddSheet("").then((r) => { this.afterMutation(r); });
        return;
      case "newWorkbook":
        void this.newWorkbook();
        return;
      case "findReplace":
        this.findBar.show(true);
        return;
      case "commandPalette":
        this.openCommandPalette();
        return;
      case "repeat":
        if (this.lastStylePatch) this.patchStyle(this.lastStylePatch);
        return;
      case "comment": {
        const act = this.grid.getActiveCell();
        const sid = this.meta.activeSheetId;
        openInputModal({
          title: "Cell Comment",
          label: "Comment text (leave empty to delete):",
          initialValue: this.grid.getCommentAt(act.r, act.c),
          onConfirm: (next) => {
            void this.api.SetComment(sid, act.r, act.c, next).then((r) => { this.afterMutation(r); });
          }
        });
        return;
      }
    }
  }

  private async checkUpdates(): Promise<void> {
    try {
      const info = await this.api.CheckForUpdates();
      openUpdateDialog(info, {
        onCopy: (text) => {
          navigator.clipboard.writeText(text).then(() => { this.showToast("Command copied"); }, () => { this.showToast("Failed to copy"); });
        },
        onOpenRelease: (url) => { this.api.OpenReleasesPage(url).catch((e: unknown) => { this.showToast(String(e)); }); }
      });
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private installGlobalErrorHook(): void {
    const capture = (message: string, stack: string): void => {
      if (!message) return;
      this.lastUiError = { message, stack };
      if (!this.uiErrorNotified) {
        this.uiErrorNotified = true;
        this.showToast("Unexpected error occurred — open Command Palette → Report Last UI Error");
      }
    };
    window.addEventListener("error", (ev) => {
      const stack = ev.error instanceof Error && ev.error.stack ? ev.error.stack : "";
      capture(ev.message || "Uncaught UI error", stack);
    });
    window.addEventListener("unhandledrejection", (ev) => {
      const reason: unknown = ev.reason;
      if (reason instanceof Error) {
        capture(reason.message || "Unhandled rejection", reason.stack ?? "");
      } else {
        capture(String(reason), "");
      }
    });
  }

  private async checkPendingCrashReport(): Promise<void> {
    try {
      const rep = await this.api.GetPendingCrashReport();
      if (!rep) return;
      openReportIssueDialog(rep, {
        onCopy: (text) => {
          navigator.clipboard.writeText(text).then(
            () => { this.showToast("Report copied"); },
            () => { this.showToast("Failed to copy"); }
          );
        },
        onDismiss: () => {
          void this.api.DismissCrashReport();
        },
        onOpenGitHub: (url) => {
          void this.api.DismissCrashReport();
          this.api.OpenIssueReportURL(url).catch((e: unknown) => { this.showToast(String(e)); });
        }
      });
    } catch {
      // ignore missing crash cache on startup
    }
  }

  private async openFileIssueReport(): Promise<void> {
    try {
      const rep = await this.api.BuildFileIssueReport("");
      openReportIssueDialog(rep, {
        onCopy: (text) => {
          navigator.clipboard.writeText(text).then(
            () => { this.showToast("Report copied"); },
            () => { this.showToast("Failed to copy"); }
          );
        },
        onDismiss: () => {
          this.grid.focus();
        },
        onOpenGitHub: (url) => {
          this.api.OpenIssueReportURL(url).catch((e: unknown) => { this.showToast(String(e)); });
        },
        onUpdateDescription: (desc) => this.api.BuildFileIssueReport(desc)
      });
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private async reportLastUiError(): Promise<void> {
    if (!this.lastUiError) {
      this.showToast("No UI errors recorded in this session");
      return;
    }
    try {
      const rep = await this.api.BuildFrontendCrashReport(this.lastUiError.message, this.lastUiError.stack);
      openReportIssueDialog(rep, {
        onCopy: (text) => {
          navigator.clipboard.writeText(text).then(
            () => { this.showToast("Report copied"); },
            () => { this.showToast("Failed to copy"); }
          );
        },
        onDismiss: () => {
          this.grid.focus();
        },
        onOpenGitHub: (url) => {
          this.api.OpenIssueReportURL(url).catch((e: unknown) => { this.showToast(String(e)); });
        }
      });
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private afterDataImport(r: DataImportResult): void {
    if (!r.sheetName) return;
    this.afterMutation(r.mutation);
    const where = r.path ? ` (from "${r.path}")` : "";
    this.showToast(`"${r.sheetName}": ${String(r.rows)} rows × ${String(r.cols)} cols${where}`);
  }

  private openImportURL(): void {
    openInputModal({
      title: "From Web",
      label: "URL to JSON, XML, or CSV. For Google Sheets, use a standard link shared with \"Anyone with the link\".",
      placeholder: "https://…",
      confirmLabel: "Import",
      onConfirm: (link) => {
        if (!link.trim()) return;
        this.showToast("Loading…");
        this.api.ImportFromURL(link).then((r) => { this.afterDataImport(r); }, (e: unknown) => { this.showToast(String(e)); });
      }
    });
  }

  private async openProfile(): Promise<void> {
    const s = this.grid.getActiveSelection();
    try {
      const p = await this.api.ProfileColumn(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c1);
      openColumnProfileModal(p, {
        onFixTypes: () => {
          void this.fixTypes({ r1: p.firstRow - 1, c1: s.c1, r2: p.lastRow - 1, c2: s.c1 });
        }
      }, () => { this.grid.focus(); });
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private async fixTypes(range?: CellRange): Promise<void> {
    const s = range ?? this.grid.getActiveSelection();
    try {
      const r = await this.api.FixTypes(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2);
      this.afterMutation(r.mutation);
      const parts: string[] = [];
      if (r.numbers) parts.push(`numbers: ${String(r.numbers)}`);
      if (r.dates) parts.push(`dates: ${String(r.dates)}`);
      if (r.trimmed) parts.push(`trimmed: ${String(r.trimmed)}`);
      this.showToast(parts.length ? `Fixed — ${parts.join(", ")}` : "Nothing to fix: no text-stored numbers or dates");
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private openRegexSplit(): void {
    const s = this.grid.getActiveSelection();
    const sample = this.grid.getCellDisplay(s.r1, s.c1);
    openRegexSplitModal(colToName(s.c1), sample, async (v) => {
      const m = await this.api.RegexSplitColumn({ sheetId: this.meta.activeSheetId, col: s.c1, r1: s.r1, r2: s.r2, pattern: v.pattern, mode: v.mode });
      this.afterMutation(m);
    }, () => { this.grid.focus(); });
  }

  private async openDescriptiveStats(): Promise<void> {
    const s = this.grid.getActiveSelection();
    const choice = await openOptionsModal({
      title: "Descriptive Statistics",
      intro: `Range ${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c2)}. Computes mean, median, mode, std dev, variance, kurtosis, skewness, min, max, sum, and count per column using live formulas on a new sheet.`,
      okLabel: "Calculate",
      checks: [{ key: "hasHeader", label: "First row contains labels", checked: true }]
    });
    if (!choice) return;
    try {
      const m = await this.api.DescriptiveStats({ sheetId: this.meta.activeSheetId, range: `${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c2)}`, hasHeader: choice.hasHeader ?? true });
      this.afterMutation(m);
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private openRegression(): void {
    const s = this.grid.getActiveSelection();
    // Default: the last selected column is Y, the others are X.
    const yCol = s.c2;
    const xEnd = s.c2 > s.c1 ? s.c2 - 1 : s.c1;
    const defaults = {
      yRange: `${cellToA1(s.r1, yCol)}:${cellToA1(s.r2, yCol)}`,
      xRange: s.c2 > s.c1 ? `${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, xEnd)}` : "",
      hasHeader: true
    };
    openRegressionModal(defaults, async (v) => {
      const m = await this.api.Regression({ sheetId: this.meta.activeSheetId, ...v });
      this.afterMutation(m);
    }, () => { this.grid.focus(); });
  }

  private async open1CReport(): Promise<void> {
    const choice = await openOptionsModal({
      title: "1C Report → Table",
      intro: "Open a report exported from 1C as .xlsx or .xls. Headers, data rows, and totals are detected automatically; the result is placed on a new sheet without changing the original.",
      okLabel: "Create table",
      checks: [
        { key: "dropTotals", label: "Remove \"Total\" and \"Grand Total\" rows", checked: true, hint: "Totals can easily be recalculated with a pivot table or filter." },
        { key: "dropEmptyCols", label: "Remove empty columns", checked: true, hint: "1C print layouts often include narrow spacer columns." },
        { key: "convertText", label: "Parse numbers and dates from text", checked: true, hint: "Values like \"1 234,56\" and \"01.03.2026\" become numbers and dates. IDs, accounts, and codes remain text." }
      ]
    });
    if (!choice) return;
    try {
      const res = await this.api.Normalize1CReport({
        sheetId: this.meta.activeSheetId,
        dropTotals: choice.dropTotals ?? true,
        dropEmptyCols: choice.dropEmptyCols ?? true,
        convertText: choice.convertText ?? true
      });
      this.afterMutation(res.mutation);
      const extra = res.totalsDropped > 0 ? `, totals removed: ${String(res.totalsDropped)}` : "";
      this.showToast(`${res.sheetName}: ${String(res.rows)} rows × ${String(res.cols)} cols, header at row ${String(res.headerRow)}${extra}`);
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private showTour(): void {
    startTour(TOUR_STEPS, () => {
      if (this.settings && !this.settings.tourDone) void this.updateSettings({ tourDone: true });
      this.grid.focus();
    });
  }

  private paletteOpen = false;

  /** Command palette (Ctrl/Cmd+Shift+P or Alt+Q): every ribbon button plus file actions. */
  private openCommandPalette(): void {
    if (this.paletteOpen) return;
    const mod = this.platform.primaryModifier === "Meta" ? "⌘" : "Ctrl+";
    const file: PaletteCommand[] = [
      { label: "New workbook", where: "File", shortcut: `${mod}N`, run: () => { void this.newWorkbook(); } },
      { label: "New Workbook Tab", where: "File", shortcut: `${mod}T`, run: () => { void this.newWorkbookTab(); } },
      { label: "Open file", where: "File", shortcut: `${mod}O`, run: () => { void this.openFile(); } },
      { label: "Open File in New Tab", where: "File", run: () => { void this.openFileInNewTab(); } },
      {
        label: "Close Workbook Tab",
        where: "File",
        shortcut: `${mod}W`,
        run: () => {
          const activeTab = this.workbookTabs.find((t) => t.active);
          if (activeTab) void this.closeWorkbookTab(activeTab);
        }
      },
      { label: "Save", where: "File", shortcut: `${mod}S`, run: () => { void this.saveFile(false); } },
      { label: "Save as", where: "File", run: () => { void this.saveFile(true); } },
      { label: "Print", where: "File", shortcut: `${mod}P`, run: () => { this.printSheet(); } },
      { label: "Options", where: "File", run: () => { this.ribbon.toggleBackstage(true); this.ribbon.showBackstagePage("settings"); } },
      { label: "Apply Excel-like Mode", where: "File", run: () => { void this.applyExcelLikeMode(); } },
      { label: "Find & Replace", where: "Edit", shortcut: `${mod}H`, run: () => { this.findBar.show(true); } },
      { label: "Go to cell", where: "Edit", shortcut: "F5", run: () => { this.promptGoTo(); } },
      { label: "Format Cells", where: "Edit", shortcut: `${mod}1`, run: () => { this.openFormatCells(); } },
      { label: "Insert Equation", where: "Insert", run: () => { void this.runInsertCommand({ kind: "equation" }); } },
      { label: "Insert SmartArt", where: "Insert", run: () => { void this.runInsertCommand({ kind: "smartart" }); } },
      { label: "Insert Screenshot", where: "Insert", run: () => { void this.runInsertCommand({ kind: "screenshot-region" }); } },
      { label: "Insert Object", where: "Insert", run: () => { void this.runInsertCommand({ kind: "object" }); } },
      {
        label: "Keyboard Shortcuts",
        where: "Help",
        shortcut: "F1",
        run: () => { openShortcutSheet(this.platform.primaryModifier, this.settings?.keymapPreset, this.settings?.customShortcuts); }
      },
      { label: "Guided Tour", where: "Help", run: () => { this.showTour(); } },
      { label: "Check for Updates", where: "Help", run: () => { void this.checkUpdates(); } },
      { label: "Report File Opened Incorrectly", where: "Help", run: () => { void this.openFileIssueReport(); } },
      ...(this.lastUiError ? [{ label: "Report Last UI Error", where: "Help", run: () => { void this.reportLastUiError(); } }] : []),
      { label: "Version History", where: "File", run: () => { this.ribbon.toggleBackstage(true); this.ribbon.showBackstagePage("versions"); } },
      { label: "New Window", where: "File", run: () => { this.api.OpenInNewWindow("").catch((e: unknown) => { this.showToast(String(e)); }); } }
    ];
    const cmds = [...file, ...this.ribbon.listCommands()];
    this.paletteOpen = true;
    openCommandPalette(cmds, () => {
      this.paletteOpen = false;
      this.grid.focus();
    });
  }

  /** Reads settings.json once at start; theme/palette from older builds (localStorage) are moved into it. */
  private async loadSettings(): Promise<void> {
    let s: UserSettings;
    try {
      s = await this.api.GetSettings();
    } catch {
      return;
    }
    const oldTheme = localStorage.getItem("opengrid-theme");
    const oldPal = localStorage.getItem("opengrid-palette");
    if (oldTheme !== null || oldPal !== null) {
      if (oldTheme === "dark" || oldTheme === "light") s.theme = oldTheme;
      if (oldPal) s.palette = oldPal;
      try {
        s = await this.api.SaveSettings(s);
        localStorage.removeItem("opengrid-theme");
        localStorage.removeItem("opengrid-palette");
      } catch {
        // keep the old keys; try again next start
      }
    }
    this.applySettings(s, true);
  }

  private async updateSettings(patch: Partial<UserSettings>): Promise<void> {
    if (!this.settings) return;
    try {
      this.applySettings(await this.api.SaveSettings({ ...this.settings, ...patch }), false);
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private applyTheme(): void {
    const t = this.settings?.theme ?? "light";
    const dark = t === "dark" || (t === "system" && this.systemDark.matches);
    if (dark) document.documentElement.setAttribute("data-theme", "dark");
    else document.documentElement.removeAttribute("data-theme");
  }

  /** Applies settings to the UI; zoom is applied only at start (it is a per-session view setting). */
  private applySettings(s: UserSettings, atStart: boolean): void {
    const prev = this.settings;
    this.settings = s;
    this.applyTheme();
    if (s.palette === "copper") document.documentElement.removeAttribute("data-palette");
    else document.documentElement.setAttribute("data-palette", s.palette);
    if (s.excelLikeMode) document.documentElement.setAttribute("data-excel-mode", "true");
    else document.documentElement.removeAttribute("data-excel-mode");
    this.grid.setKeymapConfig(s.keymapPreset || "default", s.customShortcuts);
    this.formulaBarEl.style.display = s.showFormulaBar ? "" : "none";
    this.statusBarEl.style.display = s.showStatusBar ? "" : "none";
    if (atStart || prev?.showGridlines !== s.showGridlines) this.grid.setGridlines(s.showGridlines);
    if (atStart || prev?.r1c1 !== s.r1c1) {
      this.grid.setR1C1(Boolean(s.r1c1));
      const act = this.grid.state.active;
      const sel = this.grid.getActiveSelection();
      this.nameBox.value = this.formatNameBoxRange(act, sel);
    }
    this.ribbon.syncViewFlags({
      showGridlines: this.grid.state.showGridlines,
      showFormulaBar: s.showFormulaBar,
      showStatusBar: s.showStatusBar
    });
    if (atStart) this.grid.setZoom(s.defaultZoom / 100);
    if (!s.formulaAutocomplete) this.autocomplete.hide();
    this.grid.setEnterMove(s.enterMove);
    this.grid.scheduleRender();
  }

  private async renderBackstage(host: HTMLElement): Promise<void> {
    const [info, recent] = await Promise.all([
      this.api.GetWorkbookInfo(),
      this.api.ListRecentFiles().catch(() => null)
    ]);
    const refresh = (): void => { void this.renderBackstage(host); };
    renderBackstageHome(host, info, recent ?? [], {
      onOpenRecent: (path) => {
        this.ribbon.toggleBackstage(false);
        void this.openPath(path);
      },
      onRemoveRecent: (path) => { this.api.RemoveRecentFile(path).then(refresh, (e: unknown) => { this.showToast(String(e)); }); },
      onClearRecent: () => { this.api.ClearRecentFiles().then(refresh, (e: unknown) => { this.showToast(String(e)); }); },
      onPinRecent: (path, pinned) => { this.api.SetRecentPinned(path, pinned).then(refresh, (e: unknown) => { this.showToast(String(e)); }); },
      onOpenInNewWindow: (path) => { this.api.OpenInNewWindow(path).catch((e: unknown) => { this.showToast(String(e)); }); }
    });
  }

  private async renderVersions(host: HTMLElement): Promise<void> {
    const [info, list] = await Promise.all([
      this.api.GetWorkbookInfo(),
      this.api.ListVersions().catch(() => [])
    ]);
    renderVersionsPane(host, list, {
      hasFile: Boolean(info.path),
      compare: (id) => this.api.CompareWithVersion(id),
      onError: (m) => { this.showToast(m); },
      onRestore: (id) => {
        void (async () => {
          if (info.dirty) {
            const ok = await openConfirmModal({
              title: "Open Earlier Version",
              message: "Unsaved changes will be lost. Continue?",
              confirmLabel: "Open Version"
            });
            if (!ok) return;
          }
          try {
            this.afterMutation(await this.api.RestoreVersion(id));
            this.ribbon.toggleBackstage(false);
            this.showToast("Version opened. Save the workbook to keep it.");
          } catch (e) {
            this.showToast(String(e));
          }
        })();
      }
    });
  }

  private freezeAtActive(): void {
    if (this.grid.cache.freezeRows > 0 || this.grid.cache.freezeCols > 0) {
      void this.api.SetFreezePanes(this.meta.activeSheetId, 0, 0).then((r) => { this.afterMutation(r); });
      return;
    }
    const act = this.grid.state.active;
    const fr = act.r === 0 && act.c === 0 ? 1 : act.r;
    void this.api.SetFreezePanes(this.meta.activeSheetId, fr, act.c).then((r) => { this.afterMutation(r); });
  }

  private applyBorderMode(mode: string): void {
    const s = this.grid.getActiveSelection();
    if (mode === "outer" || mode === "outer_thick") {
      void this.api
        .ApplyOuterBorder(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2, mode === "outer_thick", "#201f1e")
        .then((r) => { this.afterMutation(r); });
      return;
    }
    this.patchStyle({ borderMode: mode });
  }

  private openFormatCells(): void {
    const a = this.grid.getActiveSelection();
    void this.api.GetCellRaw(this.meta.activeSheetId, a.r1, a.c1).then((raw) => {
      const sample = raw.startsWith("=") ? "" : raw;
      openFormatCellsModal(
        this.activeStyle,
        (patch, borderMode) => {
          this.patchStyle(patch);
          if (borderMode) this.applyBorderMode(borderMode);
        },
        this.fontFamilies,
        (code) => this.api.PreviewNumberFormat(code, sample)
      );
    });
  }

  private async openMultiSort(): Promise<void> {
    const s = this.grid.getActiveSelection();
    const hdrs = await this.api.GetRangeHeaders(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2);
    const list = Array.isArray(hdrs) && hdrs.length > 0 ? hdrs : ["Column A"];
    openMultiSortModal(list, s.c1, (keys, hasHeader) => {
      void this.api
        .SortRangeMulti(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2, keys, hasHeader)
        .then((r) => { this.afterMutation(r); });
    });
  }

  private async resolveDataSelection(): Promise<{ r1: number; c1: number; r2: number; c2: number }> {
    const s = this.grid.getActiveSelection();
    if (s.r1 === s.r2 && s.c1 === s.c2) {
      const region = await this.api.GetCurrentRegion(this.meta.activeSheetId, s.r1, s.c1);
      if (region.r2 > region.r1 || region.c2 > region.c1) {
        return { r1: region.r1, c1: region.c1, r2: region.r2, c2: region.c2 };
      }
    }
    return s;
  }

  private promptSparkline(type: "line" | "column" | "winloss"): void {
    const s = this.grid.getActiveSelection();
    const isSingle = s.r1 === s.r2 && s.c1 === s.c2;
    const defRange = isSingle
      ? (s.c1 > 0 ? `${cellToA1(s.r1, Math.max(0, s.c1 - 3))}:${cellToA1(s.r1, s.c1 - 1)}` : "")
      : `${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c2)}`;
    const defTarget = isSingle ? cellToA1(s.r1, s.c1) : cellToA1(s.r1, s.c2 + 1);
    openSparklineModal(defRange, defTarget, (rangeStr, targetStr) => {
      const parts = rangeStr.split(":");
      const p1 = parseA1(parts[0] ?? "");
      const p2 = parseA1(parts[1] ?? parts[0] ?? "");
      const tgt = parseA1(targetStr);
      if (!p1 || !p2 || !tgt) {
        this.showToast("Invalid range address (example: B2:E2 and F2)");
        return;
      }
      void this.api
        .AddSparkline(this.meta.activeSheetId, tgt.r, tgt.c, p1.r, p1.c, p2.r, p2.c, type, "#217346")
        .then((r) => { this.afterMutation(r); })
        .catch((err: unknown) => { this.showToast(String(err)); });
    });
  }

  private async promptCreateTable(): Promise<void> {
    const s = await this.resolveDataSelection();
    openCreateTableModal({
      range: `${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c2)}`,
      onConfirm: (rangeText, hasHeaders) => {
        const rg = parseRangeText(rangeText);
        if (!rg) {
          this.showToast("Enter a valid range, for example A1:D20.");
          return;
        }
        void this.createTableFromRange(rg, hasHeaders);
      }
    });
  }

  private async createTableFromRange(rg: CellRange, hasHeaders: boolean): Promise<void> {
    const sid = this.meta.activeSheetId;
    try {
      const { r1 } = rg;
      let r2 = rg.r2;
      if (hasHeaders) {
        if (r2 <= r1) {
          this.showToast("A table needs a header row and at least one data row.");
          return;
        }
      } else {
        // Like Excel: put generated headers (Column1, Column2…) above the data.
        this.afterMutation(await this.api.InsertRows(sid, r1, 1));
        for (let c = rg.c1; c <= rg.c2; c++) {
          this.afterMutation(await this.api.SetCellInput(sid, r1, c, `Column${String(c - rg.c1 + 1)}`));
        }
        r2 += 1;
      }
      const name = `Table${String(this.grid.cache.tables.length + 1)}`;
      this.afterMutation(await this.api.CreateTable(sid, name, r1, rg.c1, r2, rg.c2, false));
    } catch (err: unknown) {
      this.showToast(String(err));
    }
  }

  private async promptCreatePivot(): Promise<void> {
    const s = await this.resolveDataSelection();
    openCreatePivotModal({
      range: `${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c2)}`,
      onConfirm: (rangeText, location) => {
        const rg = parseRangeText(rangeText);
        if (!rg || (rg.r1 === rg.r2 && rg.c1 === rg.c2)) {
          this.showToast("Select a range with a header row and data, for example A1:D20.");
          return;
        }
        let placement: { sheetId: string; row: number; col: number } | undefined;
        if (location) {
          const bang = location.lastIndexOf("!");
          const sheetName = bang >= 0 ? location.slice(0, bang).replace(/^'|'$/g, "") : "";
          const cell = parseA1((bang >= 0 ? location.slice(bang + 1) : location).replace(/\$/g, "").trim());
          const target = sheetName
            ? this.meta.sheets.find((x) => x.name.toLowerCase() === sheetName.toLowerCase())
            : this.meta.sheets.find((x) => x.id === this.meta.activeSheetId);
          if (!cell || !target) {
            this.showToast("The PivotTable location is not valid. Use a cell such as Sheet1!$H$2.");
            return;
          }
          placement = { sheetId: target.id, row: cell.r, col: cell.c };
        }
        this.sidePanels.open("pivot", rg, placement);
      }
    });
  }

  private cfRange(): { start: { r: number; c: number }; end: { r: number; c: number } } {
    const s = this.grid.getActiveSelection();
    return { start: { r: s.r1, c: s.c1 }, end: { r: s.r2, c: s.c2 } };
  }

  private addCFRule(rule: CFRule): void {
    void this.api
      .AddCFRule(this.meta.activeSheetId, rule)
      .then((r) => { this.afterMutation(r); })
      .catch((err: unknown) => { this.showToast(String(err)); });
  }

  private promptCFRule(kind: CFDialogKind): void {
    const range = this.cfRange();
    openCFRuleModal({
      kind,
      onApply: (ans, fmt) => { this.addCFRule(buildCFRule(kind, range, ans, fmt)); }
    });
  }

  private applyQuickCF(kind: "above_avg" | "below_avg" | "data_bar" | "color_scale" | "icon_set", variant?: string): void {
    const range = this.cfRange();
    if (kind === "above_avg" || kind === "below_avg") {
      const fmt = CF_FORMATS[kind === "above_avg" ? 2 : 0];
      this.addCFRule({
        range,
        kind: "above_avg",
        below: kind === "below_avg",
        bgColor: fmt?.bgColor,
        textColor: fmt?.textColor
      });
      return;
    }
    if (kind === "data_bar") {
      this.addCFRule({ range, kind, barColor: variant ?? "#638EC6" });
      return;
    }
    if (kind === "icon_set") {
      this.addCFRule({ range, kind });
      return;
    }
    // The first color of the name belongs to the highest values, the last one to the lowest.
    const R = "#F8696B", Y = "#FFEB84", G = "#63BE7B", B = "#5A8AC6", W = "#FCFCFF";
    const scales: Record<string, [string, string | null, string]> = {
      gyr: [G, Y, R],
      ryg: [R, Y, G],
      bwr: [B, W, R],
      rwb: [R, W, B],
      wg: [W, null, G],
      gw: [G, null, W]
    };
    const [hi, mid, lo] = scales[variant ?? "gyr"] ?? scales.gyr ?? [G, Y, R];
    this.addCFRule({ range, kind, minColor: lo, midColor: mid ?? midpointHex(lo, hi), maxColor: hi });
  }

  private inputMsgEl: HTMLDivElement | null = null;
  private inputMsgSeq = 0;

  /** Data Validation "Input Message": a small note under the selected cell, like Excel's yellow tip. */
  private showValidationInputMessage(r: number, c: number): void {
    this.inputMsgEl?.remove();
    this.inputMsgEl = null;
    const seq = ++this.inputMsgSeq;
    const getRule = (this.api as Partial<BackendAPI>).GetValidationAt;
    if (typeof getRule !== "function") return;
    void getRule.call(this.api, this.meta.activeSheetId, r, c).then((rule) => {
      if (seq !== this.inputMsgSeq || !rule) return;
      const text = (rule.inputMessage ?? "").trim();
      const title = (rule.inputTitle ?? "").trim();
      if (text === "" && title === "") return;
      const host = document.querySelector(".og-grid-host");
      const pos = this.grid.cellScreenPos(r, c);
      if (!host || !pos) return;
      const el = document.createElement("div");
      el.className = "og-input-msg";
      el.style.cssText = `position:absolute;left:${String(pos.x + 4)}px;top:${String(pos.y + 26)}px;max-width:240px;z-index:30;background:#fffbe6;border:1px solid #b8a85a;border-radius:3px;padding:6px 8px;font-size:12px;line-height:1.35;box-shadow:0 2px 6px rgba(0,0,0,.2);pointer-events:none`;
      if (title !== "") {
        const b = document.createElement("div");
        b.style.fontWeight = "600";
        b.textContent = title;
        el.appendChild(b);
      }
      if (text !== "") {
        const t = document.createElement("div");
        t.textContent = text;
        el.appendChild(t);
      }
      host.appendChild(el);
      this.inputMsgEl = el;
    });
  }

  private promptDataValidation(): void {
    const range = this.cfRange();
    const sid = this.meta.activeSheetId;
    void this.api.GetValidationAt(sid, range.start.r, range.start.c).then((initial) => {
      openDataValidationModal({
        initial,
        onApply: (rule) => {
          void this.api
            .AddValidationRule(sid, { ...rule, range })
            .then((r) => { this.afterMutation(r); })
            .catch((err: unknown) => { this.showToast(String(err)); });
        },
        onClearAll: () => {
          void this.api
            .ClearValidation(sid, range.start.r, range.start.c, range.end.r, range.end.c)
            .then((r) => { this.afterMutation(r); })
            .catch((err: unknown) => { this.showToast(String(err)); });
        }
      });
    });
  }

  private async promptRemoveDuplicates(): Promise<void> {
    const sid = this.meta.activeSheetId;
    const s = await this.resolveDataSelection();
    if (s.r1 === s.r2 && s.c1 === s.c2) {
      this.showToast("Select the cells that contain duplicates.");
      return;
    }
    const headerTexts = await Promise.all(
      Array.from({ length: Math.min(s.c2 - s.c1 + 1, 64) }, (_, k) => this.api.GetCellRaw(sid, s.r1, s.c1 + k))
    );
    openRemoveDuplicatesModal({
      range: `${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c2)}`,
      columns: (hasHeaders) =>
        headerTexts.map((t, k) => (hasHeaders && t !== "" ? t : `Column ${colToName(s.c1 + k)}`)),
      onConfirm: (hasHeaders, cols, fuzzy, pct) => {
        if (fuzzy) {
          void this.api
            .RemoveDuplicatesFuzzy(sid, { ...s, hasHeader: hasHeaders, threshold: pct / 100, normalizeOrg: true })
            .then((res) => {
              this.afterMutation(res.mutation);
              this.showToast(`${String(res.removed)} duplicate row(s) found and removed.`);
            })
            .catch((err: unknown) => { this.showToast(String(err)); });
          return;
        }
        void this.api
          .RemoveDuplicatesByColumns(sid, s.r1, s.c1, s.r2, s.c2, hasHeaders, cols)
          .then(async (res) => {
            await this.grid.refreshViewport(true);
            this.showToast(
              res.removed === 0
                ? "No duplicate values found."
                : `${String(res.removed)} duplicate values found and removed; ${String(res.remaining)} unique values remain.`
            );
          })
          .catch((err: unknown) => { this.showToast(String(err)); });
      }
    });
  }

  private async promptTextToColumns(): Promise<void> {
    const sid = this.meta.activeSheetId;
    const s = await this.resolveDataSelection();
    const sample: string[] = [];
    for (let r = s.r1; r <= Math.min(s.r2, s.r1 + 40) && sample.length < 5; r++) {
      const t = await this.api.GetCellRaw(sid, r, s.c1);
      if (t !== "") sample.push(t);
    }
    openTextToColumnsModal({
      range: `${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c1)}`,
      sample,
      onConfirm: (choice) => {
        const run = (overwrite: boolean): void => {
          void this.api
            .TextToColumnsEx(sid, s.r1, s.c1, s.r2, s.c1, { ...choice, overwrite })
            .then(async () => { await this.grid.refreshViewport(true); })
            .catch(async (err: unknown) => {
              if (!overwrite && String(err).includes("text to columns: target cell")) {
                const ok = await openConfirmModal({
                  title: "OpenGrid",
                  message: "There's already data here. Do you want to replace it?",
                  confirmLabel: "OK",
                  cancelLabel: "Cancel"
                });
                if (ok) run(true);
                return;
              }
              this.showToast(String(err));
            });
        };
        run(false);
      }
    });
  }

  private promptGoalSeek(): void {
    const sid = this.meta.activeSheetId;
    const a = this.grid.state.active;
    openGoalSeekModal({
      defaultCell: cellToA1(a.r, a.c),
      onApply: (setCell, toValue, changing) => {
        void this.api
          .GoalSeek(sid, setCell, changing, toValue)
          .then(async (res) => {
            await this.grid.refreshViewport(true);
            this.showToast(
              res.converged
                ? `Goal Seek found a solution: ${changing} = ${res.foundValue.toFixed(4)}`
                : `Goal Seek may not have found a solution (closest: ${res.foundValue.toFixed(4)})`
            );
          })
          .catch((err: unknown) => { this.showToast(String(err)); });
      }
    });
  }

  /** Executes a command from a dropdown menu of the Home tab. Errors (protection, merges) become toasts. */
  private async runHomeCommand(cmd: HomeCommand): Promise<void> {
    const sid = this.meta.activeSheetId;
    const s = this.grid.getActiveSelection();
    const act = this.grid.state.active;
    try {
      switch (cmd.kind) {
        case "paste":
          if (cmd.mode === "dialog") this.grid.openPasteSpecialDialog();
          else if (cmd.mode === "formats" || cmd.mode === "colwidths") await this.grid.pasteFromCopiedRange(cmd.mode);
          else if (cmd.mode === "formulas") await this.grid.pasteFormulas();
          else await this.grid.pasteSpecial(cmd.mode);
          return;
        case "merge":
          this.afterMutation(await this.api.MergeCells(sid, s.r1, s.c1, s.r2, s.c2, cmd.mode));
          return;
        case "cellStyle": {
          const f = this.grid.getFullSelection();
          this.afterMutation(await this.api.ApplyCellStyle(sid, f.r1, f.c1, f.r2, f.c2, cmd.name));
          return;
        }
        case "insert":
          switch (cmd.what) {
            case "cellsDown": this.afterMutation(await this.api.ShiftCells(sid, s.r1, s.c1, s.r2, s.c2, "down")); return;
            case "cellsRight": this.afterMutation(await this.api.ShiftCells(sid, s.r1, s.c1, s.r2, s.c2, "right")); return;
            case "rows": this.afterMutation(await this.api.InsertRows(sid, s.r1, s.r2 - s.r1 + 1)); return;
            case "cols": this.afterMutation(await this.api.InsertCols(sid, s.c1, s.c2 - s.c1 + 1)); return;
            case "sheet": this.afterMutation(await this.api.AddSheet("")); return;
          }
          return;
        case "delete":
          switch (cmd.what) {
            case "cellsUp": this.afterMutation(await this.api.ShiftCells(sid, s.r1, s.c1, s.r2, s.c2, "up")); return;
            case "cellsLeft": this.afterMutation(await this.api.ShiftCells(sid, s.r1, s.c1, s.r2, s.c2, "left")); return;
            case "rows": this.afterMutation(await this.api.DeleteRows(sid, s.r1, s.r2 - s.r1 + 1)); return;
            case "cols": this.afterMutation(await this.api.DeleteCols(sid, s.c1, s.c2 - s.c1 + 1)); return;
            case "sheet": this.afterMutation(await this.api.DeleteSheet(sid)); return;
          }
          return;
        case "format":
          await this.runFormatAction(cmd.action, sid, s);
          return;
        case "autoSum":
          this.afterMutation(await this.api.AutoSumFunc(sid, act.r, act.c, cmd.fn));
          return;
        case "fill": {
          const api = this.api;
          const fill = {
            down: () => api.FillDown(sid, s.r1, s.c1, s.r2, s.c2),
            right: () => api.FillRight(sid, s.r1, s.c1, s.r2, s.c2),
            up: () => api.FillUp(sid, s.r1, s.c1, s.r2, s.c2),
            left: () => api.FillLeft(sid, s.r1, s.c1, s.r2, s.c2)
          }[cmd.dir];
          this.afterMutation(await fill());
          return;
        }
        case "fillSeries": {
          const defaultDir: "cols" | "rows" = s.r2 - s.r1 >= s.c2 - s.c1 ? "cols" : "rows";
          openFillSeriesModal(defaultDir, (input) => {
            void this.api
              .FillSeries(sid, { r1: s.r1, c1: s.c1, r2: s.r2, c2: s.c2, ...input })
              .then((r) => { this.afterMutation(r); })
              .catch((err: unknown) => { this.showToast(String(err)); });
          });
          return;
        }
        case "clear": {
          const f = this.grid.getFullSelection();
          this.afterMutation(await this.api.ClearRangeMode(sid, f.r1, f.c1, f.r2, f.c2, cmd.mode));
          return;
        }
        case "goTo":
          this.promptGoTo();
          return;
        case "selectSpecial": {
          const hits = (await this.api.SelectSpecial(sid, s.r1, s.c1, s.r2, s.c2, cmd.what)) ?? [];
          if (hits.length === 0) {
            this.showToast("No matching cells found");
            return;
          }
          this.grid.selectRanges(hits);
          this.showToast(`Selected areas: ${String(hits.length)}`);
          return;
        }
      }
    } catch (err) {
      this.showToast(String(err));
    }
  }

  /** "Cells → Format" menu actions. Per-row/column dialogs are capped so a full-sheet selection stays fast. */
  private async runFormatAction(
    action: Extract<HomeCommand, { kind: "format" }>["action"],
    sid: string,
    s: { r1: number; c1: number; r2: number; c2: number }
  ): Promise<void> {
    const maxLoop = 500;
    switch (action) {
      case "autofitRow":
        for (let r = s.r1; r <= Math.min(s.r2, s.r1 + maxLoop - 1); r++) this.afterMutation(await this.api.AutoFitRow(sid, r));
        return;
      case "autofitCol":
        for (let c = s.c1; c <= Math.min(s.c2, s.c1 + maxLoop - 1); c++) this.afterMutation(await this.api.AutoFitCol(sid, c));
        return;
      case "rowHeight":
      case "colWidth": {
        const isRow = action === "rowHeight";
        openInputModal({
          title: isRow ? "Row Height" : "Column Width",
          label: isRow ? "Height in pixels (default 22):" : "Width in pixels (default 104):",
          initialValue: isRow ? "22" : "104",
          onConfirm: (raw) => {
            const v = Number(raw.replace(",", "."));
            if (!Number.isFinite(v) || v < 0 || v > 2000) {
              this.showToast("Enter a number between 0 and 2000");
              return;
            }
            void (async () => {
              if (isRow) {
                for (let r = s.r1; r <= Math.min(s.r2, s.r1 + maxLoop - 1); r++) this.afterMutation(await this.api.ResizeRow(sid, r, v));
              } else {
                for (let c = s.c1; c <= Math.min(s.c2, s.c1 + maxLoop - 1); c++) this.afterMutation(await this.api.ResizeCol(sid, c, v));
              }
            })().catch((err: unknown) => { this.showToast(String(err)); });
          }
        });
        return;
      }
      case "hideRows": this.afterMutation(await this.api.SetRowsHidden(sid, s.r1, s.r2, true)); return;
      case "showRows": this.afterMutation(await this.api.SetRowsHidden(sid, s.r1, s.r2, false)); return;
      case "hideCols": this.afterMutation(await this.api.SetColsHidden(sid, s.c1, s.c2, true)); return;
      case "showCols": this.afterMutation(await this.api.SetColsHidden(sid, s.c1, s.c2, false)); return;
      case "renameSheet": {
        const tab = this.meta.sheets.find((t) => t.id === sid);
        openInputModal({
          title: "Rename Sheet",
          label: "New sheet name (formulas update automatically):",
          initialValue: tab?.name ?? "",
          onConfirm: (next) => {
            if (next.trim() === "" || next.trim() === tab?.name) return;
            void this.api.RenameSheet(sid, next.trim())
              .then((r) => { this.afterMutation(r); })
              .catch((err: unknown) => { this.showToast(String(err)); });
          }
        });
        return;
      }
      case "tabColor": {
        const anchor = this.tabStrip.querySelector<HTMLElement>(".og-tab.active") ?? this.tabStrip;
        openColorPalettePopup(anchor, "fill", (hex) => {
          void this.api.SetSheetTabColor(sid, hex).then((r) => { this.afterMutation(r); });
        });
        return;
      }
      case "protect":
      case "unprotect":
        await this.toggleSheetProtection(sid, action === "protect");
        return;
      case "lockCells":
      case "unlockCells":
        this.afterMutation(await this.api.SetRangeUnlocked(sid, s.r1, s.c1, s.r2, s.c2, action === "unlockCells"));
        this.showToast(action === "unlockCells"
          ? "Cells will be editable on a protected sheet"
          : "Cells locked (active when sheet is protected)");
        return;
    }
  }

  /** Resolves an A1 address, range (A1:D5), or defined name and selects it on the active sheet. */
  private async jumpToAddressOrName(raw: string): Promise<void> {
    let target = raw.trim();
    if (!target) return;
    const named = (await this.api.ListNames()).find((n) => n.name.toLowerCase() === target.toLowerCase());
    if (named) target = named.refersTo;
    target = target.replace(/^=/, "").replace(/^.*!/, "").replace(/\$/g, "");
    const [a, b] = target.split(":");
    const p1 = parseA1(a ?? "");
    const p2 = b ? parseA1(b) : p1;
    if (!p1 || !p2) {
      this.showToast(`Invalid reference "${raw}"`);
      return;
    }
    this.grid.jumpTo(p1);
    if (b) this.grid.selectRanges([{ r1: p1.r, c1: p1.c, r2: p2.r, c2: p2.c }]);
    this.grid.focusCanvas();
  }

  private openInsertFunction(): void {
    const act = this.grid.state.active;
    const sid = this.meta.activeSheetId;
    openInsertFunctionModal({
      functionNames: this.functionNames,
      onPreview: (formula) => this.api.PreviewFormula(sid, act.r, act.c, formula),
      onSelectTemplate: (fnName) => {
        const tpl = `=${fnName}(`;
        this.formulaInput.value = tpl;
        this.formulaInput.focus();
        this.formulaInput.setSelectionRange(tpl.length, tpl.length);
        this.updateFormulaHint(tpl, tpl.length);
      },
      onCommitFormula: (formula) => {
        void this.api
          .SetCellInput(sid, act.r, act.c, formula)
          .then((r) => { this.afterMutation(r); })
          .catch((e: unknown) => { this.showToast(String(e)); });
      }
    });
  }

  private openCreateNamesFromSelection(): void {
    const sel = this.grid.getActiveSelection();
    const rows = sel.r2 - sel.r1 + 1;
    const cols = sel.c2 - sel.c1 + 1;
    if (rows < 2 && cols < 2) {
      this.showToast("Select a range of at least 2 rows or 2 columns with labels.");
      return;
    }
    openCreateNamesModal(
      { topRow: rows >= 2, leftCol: cols >= 2, bottomRow: false, rightCol: false },
      (edges) => {
        void this.api
          .CreateNamesFromSelection(
            this.meta.activeSheetId,
            sel.r1,
            sel.c1,
            sel.r2,
            sel.c2,
            edges.topRow,
            edges.leftCol,
            edges.bottomRow,
            edges.rightCol
          )
          .then((r) => {
            this.afterMutation(r);
            this.showToast("Names created from selection.");
          })
          .catch((e: unknown) => { this.showToast(String(e)); });
      }
    );
  }

  private async openUseInFormulaMenu(anchor: HTMLElement): Promise<void> {
    const names = await this.api.ListNames().catch(() => []);
    const rect = anchor.getBoundingClientRect();
    if (!Array.isArray(names) || names.length === 0) {
      this.showToast("No defined names in this workbook yet.");
      return;
    }
    const items: ContextMenuItem[] = names.map((n) => ({
      label: n.name,
      shortcut: n.refersTo,
      onClick: () => {
        const cur = this.formulaInput.value;
        const pos = this.formulaInput.selectionStart ?? cur.length;
        const next = cur.startsWith("=")
          ? `${cur.slice(0, pos)}${n.name}${cur.slice(pos)}`
          : `=${n.name}`;
        this.formulaInput.value = next;
        this.formulaInput.focus();
        const cursor = cur.startsWith("=") ? pos + n.name.length : next.length;
        this.formulaInput.setSelectionRange(cursor, cursor);
        this.updateFormulaHint(next, cursor);
      }
    }));
    setTimeout(() => { this.pageMenu.show(rect.left, rect.bottom + 2, items); }, 0);
  }

  private async openEvaluateFormula(): Promise<void> {
    const act = this.grid.state.active;
    try {
      const steps = await this.api.EvaluateFormulaSteps(this.meta.activeSheetId, act.r, act.c);
      if (!Array.isArray(steps) || steps.length === 0) {
        this.showToast("The active cell does not contain a formula to evaluate.");
        return;
      }
      openEvaluateFormulaModal(cellToA1(act.r, act.c), steps);
    } catch (e: unknown) {
      this.showToast(String(e));
    }
  }

  /** "Go To" (Ctrl+G / F5): jump to an address, a range or a defined name on the active sheet. */
  /** Review -> Protect Sheet / Unprotect Sheet with Excel's dialogs (options, password, confirmation). */
  private async toggleSheetProtection(sid: string, protect: boolean): Promise<void> {
    const info = await this.api.GetSheetProtection(sid);
    if (protect) {
      if (info.protected) {
        this.showToast("This sheet is already protected.");
        return;
      }
      openProtectSheetModal({
        initial: info.options,
        onProtect: (password, options) => {
          void this.api
            .ProtectSheet(sid, password, options)
            .then((r) => { this.afterMutation(r); })
            .catch((e: unknown) => { this.showToast(String(e)); });
        }
      });
      return;
    }
    if (!info.protected) return;
    const run = async (password: string): Promise<string | null> => {
      try {
        this.afterMutation(await this.api.UnprotectSheet(sid, password));
        return null;
      } catch (e) {
        return String(e).replace(/^Error:\s*/, "");
      }
    };
    if (!info.hasPassword) {
      await run("");
      return;
    }
    openPasswordPromptModal({ title: "Unprotect Sheet", label: "Password:", onSubmit: run });
  }

  /** Right-click tab -> Insert: a new sheet placed before `beforeId`, like Excel. */
  private async insertSheetBefore(beforeId: string): Promise<void> {
    const before = this.meta.sheets.findIndex((t) => t.id === beforeId);
    const n = this.meta.sheets.length;
    try {
      const r = await this.api.AddSheet(`Sheet${String(n + 1)}`);
      this.afterMutation(r);
      const newId = this.meta.activeSheetId;
      for (let k = n; k > before; k--) await this.api.MoveSheet(newId, -1).then((x) => { this.afterMutation(x); });
    } catch (e) {
      this.showToast(String(e));
    }
  }

  /** Excel's Move or Copy dialog: pick the sheet to go before and whether to copy. */
  private promptMoveOrCopySheet(sheetId: string): void {
    const names = this.meta.sheets.map((t) => ({ id: t.id, name: t.name }));
    openMoveCopySheetModal({
      sheetName: names.find((t) => t.id === sheetId)?.name ?? "",
      others: names.filter((t) => t.id !== sheetId),
      onConfirm: (beforeId, copy) => {
        void (async () => {
          try {
            let id = sheetId;
            if (copy) {
              this.afterMutation(await this.api.DuplicateSheet(sheetId));
              id = this.meta.activeSheetId;
            }
            const order = (): string[] => this.meta.sheets.map((t) => t.id);
            const target = beforeId === "" ? order().length - 1 : order().indexOf(beforeId) - (order().indexOf(id) < order().indexOf(beforeId) ? 1 : 0);
            let guard = 200;
            while (guard-- > 0) {
              const cur = order().indexOf(id);
              if (cur === target || cur < 0) break;
              this.afterMutation(await this.api.MoveSheet(id, cur < target ? 1 : -1));
            }
          } catch (e) {
            this.showToast(String(e));
          }
        })();
      }
    });
  }

  private openNameManager(): void {
    const sid = this.meta.activeSheetId;
    const act = this.grid.state.active;
    const sel = this.grid.getActiveSelection();
    const sheetName = this.meta.sheets.find((x) => x.id === sid)?.name ?? "Sheet1";
    const quoted = /^[A-Za-z_][A-Za-z0-9_]*$/.test(sheetName) ? sheetName : `'${sheetName.replace(/'/g, "''")}'`;
    const a1 = (r: number, c: number): string => `$${colToName(c)}$${String(r + 1)}`;
    const single = sel.r1 === sel.r2 && sel.c1 === sel.c2;
    const defaultRef = `=${quoted}!${a1(sel.r1, sel.c1)}${single ? "" : `:${a1(sel.r2, sel.c2)}`}`;
    openNameManagerModal({
      defaultRefersTo: defaultRef,
      load: async () => {
        const names = await this.api.ListNames();
        return Promise.all(
          names.map(async (n) => {
            const f = n.refersTo.startsWith("=") ? n.refersTo : `=${n.refersTo}`;
            const v = await this.api.PreviewFormula(sid, act.r, act.c, f).catch(() => null);
            return { name: n.name, refersTo: f, value: v ? v.value : "" };
          })
        );
      },
      onSave: async (oldName, name, refersTo) => {
        if (name === "") return "Enter a name.";
        try {
          const r = await this.api.DefineName(name, refersTo.replace(/^=/, ""));
          if (oldName !== null && oldName !== name) await this.api.DeleteName(oldName);
          this.afterMutation(r);
          return null;
        } catch (e) {
          return String(e).replace(/^Error:\s*/, "");
        }
      },
      onDelete: async (name) => { this.afterMutation(await this.api.DeleteName(name)); }
    });
  }

  private lastGoTo = "";

  private promptGoTo(): void {
    void this.api.ListNames().then((names) => {
      openGoToModal({
        names,
        lastReference: this.lastGoTo,
        onGo: (reference) => {
          this.lastGoTo = cellToA1(this.grid.state.active.r, this.grid.state.active.c);
          void this.jumpToAddressOrName(reference);
        },
        onSpecial: (kind) => {
          const sid = this.meta.activeSheetId;
          const s = this.grid.getFullSelection();
          void this.api
            .SelectSpecial(sid, s.r1, s.c1, s.r2, s.c2, kind)
            .then((hits) => {
              if (!hits || hits.length === 0) {
                this.showToast("No cells were found.");
                return;
              }
              this.grid.selectRanges(hits);
            })
            .catch((err: unknown) => { this.showToast(String(err)); });
        }
      });
    });
  }

  private promptComment(): void {
    const act = this.grid.state.active;
    const cur = this.grid.cache.getCell(act.r, act.c)?.cm ?? "";
    openInputModal({
      title: "Cell Comment",
      label: "Comment text (leave empty to delete):",
      initialValue: cur,
      onConfirm: (next) => {
        void this.api.SetComment(this.meta.activeSheetId, act.r, act.c, next).then((r) => {
          this.afterMutation(r);
        });
      }
    });
  }

  private handleImageUpload(): void {
    const file = this.imgInput.files?.[0];
    this.imgInput.value = "";
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result !== "string") return;
      const lower = file.name.toLowerCase();
      const ext = lower.endsWith(".jpg") || lower.endsWith(".jpeg")
        ? ".jpg"
        : lower.endsWith(".gif")
          ? ".gif"
          : ".png";
      const act = this.grid.state.active;
      void this.api
        .AddImage(this.meta.activeSheetId, act.r, act.c, reader.result, ext, 180, 70, 260, 170)
        .then((r) => { this.afterMutation(r); })
        .catch((err: unknown) => { this.showToast(String(err)); });
    };
    reader.readAsDataURL(file);
  }

  private updateFormulaHint(val: string, cursor: number): void {
    const parts = getActiveFormulaHintParts(val, cursor);
    if (!parts || this.autocomplete.isTipOpen()) {
      this.formulaHint.style.display = "none";
      return;
    }
    this.formulaHint.innerHTML = "";
    this.formulaHint.appendChild(document.createTextNode(`${parts.fnName}(`));
    parts.params.forEach((p, idx) => {
      if (idx > 0) this.formulaHint.appendChild(document.createTextNode(parts.separator));
      const span = document.createElement("span");
      span.textContent = p;
      if (idx === parts.activeIdx) span.className = "og-arg-active";
      this.formulaHint.appendChild(span);
    });
    this.formulaHint.appendChild(document.createTextNode(")"));
    this.formulaHint.style.display = "block";
  }

  private async refreshTrace(): Promise<void> {
    const t = await this.api.TraceCell(
      this.meta.activeSheetId,
      this.grid.state.active.r,
      this.grid.state.active.c
    );
    this.grid.setTrace({
      ...t,
      precedents: this.traceMode === "dependents" ? [] : t.precedents,
      dependents: this.traceMode === "precedents" ? [] : t.dependents
    });
  }

  private printSheet(): void {
    void this.api
      .GetPageSetup(this.meta.activeSheetId)
      .catch(() => null)
      .then((ps) => {
        const custom = Boolean(ps?.custom);
        this.printSheetWithOptions({
          landscape: custom ? Boolean(ps?.landscape) : false,
          fitToPageWidth: custom ? Boolean(ps?.fitToPage) : true,
          showGridlines: custom ? Boolean(ps?.printGridlines) : true,
          repeatHeaderRow: true,
          paper: custom ? (ps?.paper || "A4") : "A4",
          margins: custom ? "" : "normal"
        });
      });
  }

  /** Data → Subtotals: dialog over the current table, then apply (or remove) as one undo step each. */
  private async openSettings(host: HTMLElement): Promise<void> {
    const current = await this.api.GetSettings();
    renderSettingsPane(host, current, {
      fonts: this.fontFamilies,
      chooseFolder: () => this.api.ChooseFolder(),
      onSave: async (next) => {
        const saved = await this.api.SaveSettings(next);
        this.applySettings(saved, false);
        // Calculation mode may have changed: refresh values and the status bar.
        this.afterMutation(await this.api.RefreshWorkbookView());
        return saved;
      },
      onApplyExcelPreset: async () => {
        const saved = await this.api.ApplyExcelLikePreset();
        this.applySettings(saved, false);
        this.afterMutation(await this.api.RefreshWorkbookView());
        return saved;
      },
      onImportSettings: async (payload) => {
        const saved = await this.api.ImportSettingsJSON(payload);
        this.applySettings(saved, false);
        this.afterMutation(await this.api.RefreshWorkbookView());
        return saved;
      },
      onExportSettings: () => this.api.ExportSettingsJSON()
    });
  }

  private async applyExcelLikeMode(): Promise<void> {
    try {
      const saved = await this.api.ApplyExcelLikePreset();
      this.applySettings(saved, false);
      this.afterMutation(await this.api.RefreshWorkbookView());
      this.showToast("Excel-like mode applied");
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private openScenarios(): void {
    const sid = this.meta.activeSheetId;
    const s = this.grid.getActiveSelection();
    const changing = `${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c2)}`;
    openScenarioManagerModal(
      {
        list: async () => (await this.api.ListScenarios(sid)).map((x) => ({ ...x, cells: x.cells ?? [] })),
        resolve: (c) => this.api.ResolveScenarioCells(sid, c),
        save: async (oldName, input) => { this.afterMutation(await this.api.SaveScenario(sid, oldName, input)); },
        remove: async (name) => { this.afterMutation(await this.api.DeleteScenario(sid, name)); },
        show: async (name) => { this.afterMutation(await this.api.ShowScenario(sid, name)); },
        summary: async (cells) => { this.afterMutation(await this.api.ScenarioSummary(sid, cells)); },
        pivotReport: async (cells) => { this.afterMutation(await this.api.ScenarioPivotReport(sid, cells)); },
        onError: (m) => { this.showToast(m); }
      },
      changing
    );
  }

  private async openForecastSheet(): Promise<void> {
    const sid = this.meta.activeSheetId;
    const s = await this.resolveDataSelection();
    let timelineRange = "";
    let valuesRange = "";
    if (s.c2 > s.c1 && s.r2 > s.r1) {
      // Standard 2+ column table: first column = dates/timeline, second column = values.
      timelineRange = `${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c1)}`;
      valuesRange = `${cellToA1(s.r1, s.c1 + 1)}:${cellToA1(s.r2, s.c1 + 1)}`;
    } else if (s.r2 > s.r1 && s.c1 === s.c2) {
      // Single column selected: use it as timeline and the next column as values.
      timelineRange = `${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c1)}`;
      valuesRange = `${cellToA1(s.r1, s.c1 + 1)}:${cellToA1(s.r2, s.c1 + 1)}`;
    } else if (s.c2 > s.c1 && s.r1 === s.r2) {
      // Single row selected: use it as timeline and the row below as values.
      timelineRange = `${cellToA1(s.r1, s.c1)}:${cellToA1(s.r1, s.c2)}`;
      valuesRange = `${cellToA1(s.r1 + 1, s.c1)}:${cellToA1(s.r1 + 1, s.c2)}`;
    }
    openForecastSheetModal(
      { timelineRange, valuesRange },
      {
        preview: (req) => this.api.PreviewForecastSheet(sid, req),
        create: async (req) => {
          const resp = await this.api.CreateForecastSheet(sid, req);
          this.afterMutation(resp);
          this.showToast("Forecast sheet created");
        },
        onError: (m) => { this.showToast(m); }
      }
    );
  }

  private openSolver(): void {
    const sid = this.meta.activeSheetId;
    const s = this.grid.getActiveSelection();
    const objectiveCell = cellToA1(this.grid.state.active.r, this.grid.state.active.c);
    const changingCells = s.r1 !== s.r2 || s.c1 !== s.c2 ? `${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c2)}` : "";
    openSolverModal({ objectiveCell, changingCells }, async (req) => {
      const res = await this.api.RunSolver(sid, req);
      if (res.status === "optimal" || res.status === "feasible") {
        this.afterMutation(res.mutation);
        const reportNote = res.reportSheetName ? ` · report "${res.reportSheetName}"` : "";
        this.showToast(`${res.message} (objective: ${String(Number(res.finalObj.toFixed(4)))}${reportNote})`);
      }
      return res;
    });
  }

  private async openImportCSV(): Promise<void> {
    let path = "";
    try {
      path = await this.api.ChooseCSVFile();
    } catch (err) {
      this.showToast(String(err));
      return;
    }
    if (!path) return;
    const sid = this.meta.activeSheetId;
    const active = this.grid.state.active;
    openCSVImportModal(
      { path, activeCellA1: cellToA1(active.r, active.c), startRow: active.r, startCol: active.c },
      {
        chooseFile: () => this.api.ChooseCSVFile(),
        preview: (opts) => this.api.PreviewCSVFile(opts),
        importFile: async (opts) => {
          const res = await this.api.ImportCSVWithOptions(sid, opts);
          this.afterMutation(res.mutation);
          this.showToast(`Imported: ${String(res.rowsImported)} rows × ${String(res.colsImported)} cols`);
        },
        onError: (m) => { this.showToast(m); }
      }
    );
  }

  private async openWorkbookStats(): Promise<void> {
    try {
      const stats = await this.api.GetWorkbookStats(this.meta.activeSheetId);
      openWorkbookStatsModal(stats);
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private openSpellcheck(): void {
    const sid = this.meta.activeSheetId;
    openSpellcheckModal({
      check: () => this.api.CheckSheetSpelling(sid),
      replace: async (sheetId, row, col, wrongWord, replacement) => {
        this.afterMutation(await this.api.ReplaceSpellWord(sheetId, row, col, wrongWord, replacement));
      },
      addToDictionary: (word) => this.api.AddUserDictionaryWord(word),
      jumpTo: (row, col) => { this.grid.jumpTo({ r: row, c: col }); },
      onError: (m) => { this.showToast(m); }
    });
  }

  private async navigateComment(delta: -1 | 1): Promise<void> {
    try {
      const comments = await this.api.ListComments(this.meta.activeSheetId);
      if (comments.length === 0) {
        this.showToast("No comments on the sheet");
        return;
      }
      const act = this.grid.state.active;
      let targetIdx = 0;
      if (delta > 0) {
        const nextIdx = comments.findIndex((c) => c.row > act.r || (c.row === act.r && c.col > act.c));
        targetIdx = nextIdx >= 0 ? nextIdx : 0;
      } else {
        let prevIdx = -1;
        for (let i = comments.length - 1; i >= 0; i--) {
          const c = comments[i];
          if (c && (c.row < act.r || (c.row === act.r && c.col < act.c))) {
            prevIdx = i;
            break;
          }
        }
        targetIdx = prevIdx >= 0 ? prevIdx : comments.length - 1;
      }
      const target = comments[targetIdx];
      if (target) {
        this.grid.jumpTo({ r: target.row, c: target.col });
        this.showToast(`${target.addr}: ${target.text}`);
      }
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private openDataTable(): void {
    const sid = this.meta.activeSheetId;
    const s = this.grid.getActiveSelection();
    if (s.r1 === s.r2 || s.c1 === s.c2) {
      this.showToast("Select the whole table: substitution values, formulas, and result area.");
      return;
    }
    openDataTableModal(`${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c2)}`, (rowInput, colInput) => {
      void this.api
        .CreateDataTable(sid, s.r1, s.c1, s.r2, s.c2, rowInput, colInput)
        .then((r) => { this.afterMutation(r); })
        .catch((err: unknown) => { this.showToast(String(err)); });
    });
  }

  private openConsolidate(): void {
    const sid = this.meta.activeSheetId;
    const s = this.grid.getActiveSelection();
    const sheetName = this.meta.sheets.find((x) => x.id === sid)?.name ?? "";
    const quoted = /^[A-Za-z_][A-Za-z0-9_]*$/.test(sheetName) ? sheetName : `'${sheetName.replace(/'/g, "''")}'`;
    const isSingle = s.r1 === s.r2 && s.c1 === s.c2;
    const reference = isSingle ? "" : `${quoted}!${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c2)}`;
    openConsolidateModal({ reference, dest: isSingle ? cellToA1(s.r1, s.c1) : "" }, (input) => {
      void this.api
        .Consolidate(sid, input)
        .then((r) => { this.afterMutation(r); this.showToast("Consolidation complete"); })
        .catch((err: unknown) => { this.showToast(String(err)); });
    });
  }

  private async openAdvancedFilter(): Promise<void> {
    const sid = this.meta.activeSheetId;
    const s = await this.resolveDataSelection();
    const listRange = `${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c2)}`;
    openAdvancedFilterModal({ listRange }, (input) => {
      void (async () => {
        try {
          const res = await this.api.AdvancedFilter(sid, input);
          this.afterMutation(res.mutation);
          this.showToast(`Advanced Filter: ${String(res.matched)} matching records`);
        } catch (err) {
          this.showToast(String(err));
        }
      })();
    });
  }

  private async runFlashFill(): Promise<void> {
    const cell = this.grid.getActiveCell();
    try {
      const res = await this.api.FlashFill(this.meta.activeSheetId, cell.r, cell.c);
      this.afterMutation(res.mutation);
      this.showToast(`Flash Fill: filled ${String(res.filled)} cells`);
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private async openSubtotals(): Promise<void> {
    const sid = this.meta.activeSheetId;
    try {
      const s = await this.resolveDataSelection();
      const fields = await this.api.SubtotalFields(sid, s.r1, s.c1, s.r2, s.c2);
      openSubtotalModal({
        fields,
        onApply: (groupCol, fn, cols, replace) => {
          void (async () => {
            try {
              let r2 = s.r2;
              if (replace) {
                const before = await this.api.RemoveSubtotals(sid, s.r1, s.c1, s.r2, s.c2).catch(() => null);
                if (before) {
                  this.afterMutation(before);
                  const again = await this.resolveDataSelection();
                  r2 = again.r2;
                }
              }
              this.afterMutation(await this.api.ApplySubtotals(sid, s.r1, s.c1, r2, s.c2, groupCol, fn, cols));
            } catch (err) {
              this.showToast(String(err));
            }
          })();
        },
        onRemoveAll: () => {
          void this.api
            .RemoveSubtotals(sid, s.r1, s.c1, s.r2, s.c2)
            .then((r) => { this.afterMutation(r); })
            .catch((err: unknown) => { this.showToast(String(err)); });
        }
      });
    } catch (err) {
      this.showToast(String(err));
    }
  }

  /** Runs a Page Layout tab command against the active sheet's page setup (each change is one undo step). */
  private async runPageLayoutCommand(cmd: PageLayoutCommand): Promise<void> {
    const sid = this.meta.activeSheetId;
    try {
      const cur = await this.api.GetPageSetup(sid);
      const ps = editablePageSetup(cur);
      const save = (next: PageSetup, toast = ""): void => {
        void this.api
          .SetPageSetup(sid, next)
          .then((r) => {
            this.afterMutation(r);
            if (toast) this.showToast(toast);
          })
          .catch((err: unknown) => { this.showToast(String(err)); });
      };
      const mark = (on: boolean, label: string): string => `${on ? "✓ " : "    "}${label}`;
      const sel = this.grid.getActiveSelection();
      const act = this.grid.state.active;
      switch (cmd.kind) {
        case "preview":
          this.printSheet();
          return;
        case "pageSetup":
        case "printTitles": {
          const hf = await this.api.GetPageHeaderFooter(this.meta.activeSheetId);
          openPageSetupModal({
            setup: cur,
            selection: sel,
            focus: cmd.kind === "printTitles" ? "titles" : undefined,
            headerFooter: { header: hf.header ?? "", footer: hf.footer ?? "" },
            onApplyHeaderFooter: (header, footer) => {
              if (header === (hf.header ?? "") && footer === (hf.footer ?? "")) return;
              void this.api
                .SetPageHeaderFooter(this.meta.activeSheetId, header, footer)
                .then((r) => { this.afterMutation(r); })
                .catch((err: unknown) => { this.showToast(String(err)); });
            },
            onApply: (next) => { save(next); }
          });
          return;
        }
        case "toggle":
          save({ ...ps, [cmd.what]: !ps[cmd.what] });
          return;
        case "menu":
          break;
      }
      let items: ContextMenuItem[] = [];
      switch (cmd.menu) {
        case "themes": {
          const themes = await this.api.ListWorkbookThemes();
          const curId = this.meta.theme?.id ?? "office";
          items = themes.map((th) => ({
            label: mark(curId === th.id, th.name),
            shortcut: th.minorFont,
            onClick: () => {
              void this.api.SetWorkbookTheme(th.id)
                .then((r) => { this.afterMutation(r); this.showToast(`Theme "${th.name}" applied`); })
                .catch((err: unknown) => { this.showToast(String(err)); });
            }
          }));
          break;
        }
        case "background": {
          items = [
            {
              label: "Choose background image…",
              onClick: () => {
                void this.api.ChooseSheetBackground(sid)
                  .then((r) => { this.afterMutation(r); })
                  .catch((err: unknown) => { this.showToast(String(err)); });
              }
            }
          ];
          if (this.sheetBackground) {
            items.push({
              label: "Remove sheet background",
              danger: true,
              onClick: () => {
                void this.api.SetSheetBackgroundData(sid, "", "")
                  .then((r) => { this.afterMutation(r); this.showToast("Background removed"); })
                  .catch((err: unknown) => { this.showToast(String(err)); });
              }
            });
          }
          break;
        }
        case "margins": {
          const curId = marginPresetOf(ps);
          items = MARGIN_PRESETS.map((p) => ({
            label: mark(curId === p.id, p.label),
            shortcut: `${cm(p.m.top)} / ${cm(p.m.left)} cm`,
            onClick: () => { save({ ...ps, margins: { ...p.m } }); }
          }));
          items.push({ separator: true }, { label: mark(curId === "custom", "Custom Margins…"), onClick: () => {
            openPageSetupModal({ setup: cur, selection: sel, onApply: (next) => { save(next); } });
          } });
          break;
        }
        case "orientation":
          items = [
            { label: mark(!ps.landscape, "Portrait"), onClick: () => { save({ ...ps, landscape: false }); } },
            { label: mark(ps.landscape, "Landscape"), onClick: () => { save({ ...ps, landscape: true }); } }
          ];
          break;
        case "size":
          items = PAPERS.map(([id, size]) => ({
            label: mark((ps.paper || "A4") === id, id),
            shortcut: size,
            onClick: () => { save({ ...ps, paper: id }); }
          }));
          break;
        case "printArea": {
          const area = { start: { r: sel.r1, c: sel.c1 }, end: { r: sel.r2, c: sel.c2 } };
          items = [
            {
              label: "Set Print Area",
              shortcut: `${cellToA1(sel.r1, sel.c1)}:${cellToA1(sel.r2, sel.c2)}`,
              onClick: () => { save({ ...ps, printArea: area }, "Only the selected range will be printed"); }
            }
          ];
          if (ps.printArea) {
            items.push({
              label: "Clear Print Area",
              shortcut: formatArea(ps),
              onClick: () => { save({ ...ps, printArea: null }, "Entire sheet will be printed"); }
            });
          }
          break;
        }
        case "breaks": {
          const rb = ps.rowBreaks;
          const cbk = ps.colBreaks;
          items = [];
          if (act.r > 0 && !rb.includes(act.r)) {
            items.push({ label: `Insert page break before row ${String(act.r + 1)}`, onClick: () => {
              save({ ...ps, rowBreaks: [...rb, act.r] }, `Row ${String(act.r + 1)} starts a new page`);
            } });
          }
          if (act.c > 0 && !cbk.includes(act.c)) {
            items.push({ label: `Insert page break before column ${colToName(act.c)}`, onClick: () => {
              save({ ...ps, colBreaks: [...cbk, act.c] });
            } });
          }
          if (rb.includes(act.r) || cbk.includes(act.c)) {
            items.push({ label: "Remove page break here", onClick: () => {
              save({ ...ps, rowBreaks: rb.filter((x) => x !== act.r), colBreaks: cbk.filter((x) => x !== act.c) });
            } });
          }
          if (rb.length + cbk.length > 0) {
            items.push({ separator: true }, { label: "Reset all page breaks", shortcut: String(rb.length + cbk.length), onClick: () => {
              save({ ...ps, rowBreaks: [], colBreaks: [] });
            } });
          }
          if (items.length === 0) {
            items.push({ label: "Move to a row or column after the first to insert a break" });
          }
          break;
        }
        case "arrangeFront": {
          const runArr = (action: string): void => {
            void this.api.ArrangeShapes(sid, this.objects.getSelectedShapeIds(), action)
              .then((r) => { this.afterMutation(r); })
              .catch((err: unknown) => { this.showToast(String(err)); });
          };
          items = [
            { label: "Bring Forward", onClick: () => { runArr("forward"); } },
            { label: "Bring to Front", onClick: () => { runArr("front"); } }
          ];
          break;
        }
        case "arrangeBack": {
          const runArr = (action: string): void => {
            void this.api.ArrangeShapes(sid, this.objects.getSelectedShapeIds(), action)
              .then((r) => { this.afterMutation(r); })
              .catch((err: unknown) => { this.showToast(String(err)); });
          };
          items = [
            { label: "Send Backward", onClick: () => { runArr("backward"); } },
            { label: "Send to Back", onClick: () => { runArr("back"); } }
          ];
          break;
        }
        case "arrangeAlign": {
          const runArr = (action: string): void => {
            void this.api.ArrangeShapes(sid, this.objects.getSelectedShapeIds(), action)
              .then((r) => { this.afterMutation(r); })
              .catch((err: unknown) => { this.showToast(String(err)); });
          };
          items = [
            { label: "Align Left", onClick: () => { runArr("alignLeft"); } },
            { label: "Align Center", onClick: () => { runArr("alignCenter"); } },
            { label: "Align Right", onClick: () => { runArr("alignRight"); } },
            { separator: true },
            { label: "Align Top", onClick: () => { runArr("alignTop"); } },
            { label: "Align Middle", onClick: () => { runArr("alignMiddle"); } },
            { label: "Align Bottom", onClick: () => { runArr("alignBottom"); } },
            { separator: true },
            { label: "Distribute Horizontally", onClick: () => { runArr("distributeH"); } },
            { label: "Distribute Vertically", onClick: () => { runArr("distributeV"); } }
          ];
          break;
        }
        case "arrangeGroup": {
          const ids = this.objects.getSelectedShapeIds();
          items = [
            {
              label: "Group",
              onClick: () => {
                void this.api.GroupShapes(sid, ids)
                  .then((r) => { this.afterMutation(r); this.showToast("Shapes grouped"); })
                  .catch((err: unknown) => { this.showToast(String(err)); });
              }
            },
            {
              label: "Ungroup",
              onClick: () => {
                void this.api.UngroupShapes(sid, ids)
                  .then((r) => { this.afterMutation(r); this.showToast("Group ungrouped"); })
                  .catch((err: unknown) => { this.showToast(String(err)); });
              }
            }
          ];
          break;
        }
        case "fitWidth":
        case "fitHeight": {
          const key = cmd.menu;
          const curN = ps.fitToPage ? ps[key] : 0;
          items = [0, 1, 2, 3, 4, 5].map((n) => ({
            label: mark(curN === n, n === 0 ? "Automatic" : `${String(n)} ${n === 1 ? "page" : "pages"}`),
            onClick: () => {
              const next = { ...ps, [key]: n, fitToPage: true };
              if (next.fitWidth === 0 && next.fitHeight === 0) next.fitToPage = false;
              save(next);
            }
          }));
          break;
        }
        case "scale": {
          const curScale = ps.fitToPage ? -1 : ps.scale || 100;
          items = [50, 75, 85, 90, 100, 110, 125, 150, 200].map((n) => ({
            label: mark(curScale === n, `${String(n)}%`),
            onClick: () => { save({ ...ps, fitToPage: false, scale: n === 100 ? 0 : n }); }
          }));
          items.push({ separator: true }, {
            label: mark(ps.fitToPage && ps.fitWidth === 1 && ps.fitHeight === 1, "Fit Sheet on One Page"),
            onClick: () => { save({ ...ps, fitToPage: true, fitWidth: 1, fitHeight: 1 }); }
          });
          break;
        }
      }
      const r = cmd.anchor.getBoundingClientRect();
      setTimeout(() => { this.pageMenu.show(r.left, r.bottom + 2, items); }, 0);
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private printSheetWithOptions(opts: PrintOptions): void {
    const sid = this.meta.activeSheetId;
    openPrintPreviewModal({
      initialOptions: opts,
      renderHTML: (nextOpts) =>
        this.api.ExportPrintHTMLWithOptions(sid, nextOpts).catch((err: unknown) => {
          this.showToast(String(err));
          return "";
        })
    });
  }

  private showRecoveryBanner(snapshotPath: string): void {
    this.recoveryBanner.innerHTML = "";
    const msg = document.createElement("span");
    msg.textContent = "An autosave file from a previous session was found.";
    const recBtn = this.btn("Recover", "Restore unsaved workbook", () => {
      this.recoveryBanner.style.display = "none";
      void this.api.RecoverSnapshot(snapshotPath).then((r) => { this.afterMutation(r); });
    });
    const discBtn = this.btn("Discard", "Delete autosave file", () => {
      this.recoveryBanner.style.display = "none";
      void this.api.DiscardRecoverySnapshot(snapshotPath);
    });
    this.recoveryBanner.append(msg, recBtn, discBtn);
    this.recoveryBanner.style.display = "flex";
  }

  private afterMutation(resp: MutationResponse): void {
    this.grid.handleMutation(resp);
    void this.refreshCharts();
    this.sidePanels.refreshIfOpen();
    this.refreshWorkbookTabs();
    this.refreshDefinedNames();
  }

  private refreshDefinedNames(): void {
    const listFn = (this.api as Partial<BackendAPI>).ListNames;
    if (typeof listFn !== "function") return;
    void listFn.call(this.api).then(
      (names) => {
        this.definedNames = Array.isArray(names) ? names.map((n) => n.name) : [];
      },
      () => undefined
    );
  }

  private async openBigData(): Promise<void> {
    try {
      const info = await this.api.OpenBigDataDialog();
      if (!info.isBigData) return;
      const mut = await this.api.RefreshWorkbookView();
      this.afterMutation(mut);
      this.showToast(`Loaded ${info.rowCount.toLocaleString()} rows`);
      if (!this.sidePanels.isOpen("bigdata")) {
        this.sidePanels.open("bigdata");
      }
    } catch (err: unknown) {
      this.showToast(String(err));
    }
  }

  private async refreshCharts(): Promise<void> {
    if (!this.meta.activeSheetId) return;
    const sid = this.meta.activeSheetId;
    const api = this.api as Partial<BackendAPI>;
    const [list, objs, ps, kpiCards, equations, smartArts, embedded] = await Promise.all([
      this.api.GetCharts(sid),
      this.api.GetSheetObjects(sid),
      this.api.GetPageSetup(sid),
      api.ListKPICards ? api.ListKPICards(sid).catch(() => []) : Promise.resolve([]),
      api.ListEquations ? api.ListEquations(sid).catch(() => []) : Promise.resolve([]),
      api.ListSmartArts ? api.ListSmartArts(sid).catch(() => []) : Promise.resolve([]),
      api.ListEmbeddedObjects ? api.ListEmbeddedObjects(sid).catch(() => []) : Promise.resolve([])
    ]);
    if (sid !== this.meta.activeSheetId) return; // the user switched sheets meanwhile
    this.ribbon.syncPageSetup(ps);
    this.grid.setPageSetup(ps);
    this.sheetBackground = objs.background ?? "";
    this.grid.setBackground(this.sheetBackground);
    this.charts.renderCharts(Array.isArray(list) ? list : []);
    this.objects.render({
      shapes: Array.isArray(objs.shapes) ? objs.shapes : [],
      slicers: Array.isArray(objs.slicers) ? objs.slicers : []
    });
    this.richObjects.render({
      equations: Array.isArray(equations) ? equations : [],
      smartArts: Array.isArray(smartArts) ? smartArts : [],
      embedded: Array.isArray(embedded) ? embedded : []
    });
    this.dashboard.render(Array.isArray(kpiCards) ? kpiCards : []);
  }

  private promptAddKPICard(): void {
    const sid = this.meta.activeSheetId;
    const activeTab = this.meta.sheets.find((s) => s.id === sid);
    const act = this.grid.state.active;
    const defaultRef = activeTab ? `${activeTab.name}!${cellToA1(act.r, act.c)}` : cellToA1(act.r, act.c);
    const { body, footer, close } = modalShell("Add KPI Card");

    const addField = (labelText: string, initial: string, placeholder: string): HTMLInputElement => {
      const lbl = document.createElement("div");
      lbl.className = "og-field-label";
      lbl.textContent = labelText;
      const inp = document.createElement("input");
      inp.className = "og-input";
      inp.value = initial;
      inp.placeholder = placeholder;
      body.append(lbl, inp);
      return inp;
    };

    const titleIn = addField("Title", "KPI", "e.g., Total Revenue");
    const valueRefIn = addField("Value cell reference", defaultRef, "e.g., Sales!B10");
    const prevRefIn = addField("Previous value cell (optional, for delta %)", "", "e.g., Sales!B9");
    const sparkIn = addField("Sparkline range (optional)", "", "e.g., Sales!B2:B10");
    const numFmtIn = addField("Number format (optional)", "", "e.g., $#,##0");

    const accentLbl = document.createElement("div");
    accentLbl.className = "og-field-label";
    accentLbl.textContent = "Accent color";
    const accentIn = document.createElement("input");
    accentIn.type = "color";
    accentIn.className = "og-shape-color";
    accentIn.value = "#2563eb";
    body.append(accentLbl, accentIn);

    const submit = (): void => {
      const valueRef = valueRefIn.value.trim();
      if (!valueRef) {
        this.showToast("Value cell reference is required (e.g., Sales!B10).");
        return;
      }
      const spot = this.objectSpot();
      close();
      void this.api
        .AddKPICard(sid, {
          id: "",
          title: titleIn.value.trim() || "KPI",
          valueRef,
          prevRef: prevRefIn.value.trim() || undefined,
          sparklineRange: sparkIn.value.trim() || undefined,
          numFmt: numFmtIn.value.trim() || undefined,
          x: spot.x,
          y: spot.y,
          width: 220,
          height: 124,
          accent: accentIn.value
        })
        .then((r) => {
          this.afterMutation(r);
          this.showToast("KPI card added");
        })
        .catch((err: unknown) => { this.showToast(String(err)); });
    };

    footer.append(
      button("Cancel", "og-btn", () => { close(); }),
      button("Add KPI Card", "og-btn og-btn-primary", submit)
    );
    titleIn.focus();
    titleIn.select();
  }

  /** Sheet-space position for a new object: just right of the selection, anchored to that cell. */
  private objectSpot(dx = 24, dy = 0): { x: number; y: number } {
    const s = this.grid.getActiveSelection();
    const pos = this.grid.cellSheetPos(s.r1, Math.min(s.c2 + 1, 16383));
    return { x: pos.x + dx, y: pos.y + dy };
  }

  private async insertChart(type: ChartType, title = ""): Promise<void> {
    const s = await this.resolveDataSelection();
    try {
      const header = await this.api.GetCellRaw(this.meta.activeSheetId, s.r1, Math.min(s.c1 + 1, s.c2));
      const spot = this.objectSpot();
      await this.api.AddChart({
        sheetId: this.meta.activeSheetId,
        title: title || (s.c2 - s.c1 === 1 && header && !header.startsWith("=") ? header : "Chart"),
        type,
        dataRange: { start: { r: s.r1, c: s.c1 }, end: { r: s.r2, c: s.c2 } },
        x: spot.x,
        y: spot.y,
        width: 440,
        height: 280
      });
      await this.refreshCharts();
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private pivotRequest(s: { r1: number; c1: number; r2: number; c2: number }, p: PivotSuggestion): PivotRequest {
    return {
      sourceSheetId: this.meta.activeSheetId,
      r1: s.r1,
      c1: s.c1,
      r2: s.r2,
      c2: s.c2,
      rowFieldCol: p.rowFieldCol,
      subRowFieldCol: -1,
      colFieldCol: p.colFieldCol,
      valueFieldCol: p.valueFieldCol,
      filterFieldCol: -1,
      filterValue: "",
      agg: p.agg,
      showAs: "",
      dateGroup: p.dateGroup
    };
  }

  /** Runs an Insert-tab command. Backend errors (no data, protected sheet) become toasts. */
  private async runInsertCommand(cmd: InsertCommand): Promise<void> {
    const sid = this.meta.activeSheetId;
    try {
      switch (cmd.kind) {
        case "chart":
          await this.insertChart(cmd.type);
          return;
        case "recommendedCharts":
        case "allCharts": {
          const s = await this.resolveDataSelection();
          const list = cmd.kind === "allCharts" ? [] : await this.api.RecommendCharts(sid, s.r1, s.c1, s.r2, s.c2);
          const dataRange = { start: { r: s.r1, c: s.c1 }, end: { r: s.r2, c: s.c2 } };
          openRecommendedChartsDialog({
            suggestions: list,
            preview: (type) =>
              this.api.PreviewChart({ sheetId: sid, title: "", type, dataRange, x: 0, y: 0, width: 440, height: 280 }),
            onInsert: (type, title) => { void this.insertChart(type, title); }
          });
          return;
        }
        case "recommendedPivots":
        case "pivotChart": {
          const s = await this.resolveDataSelection();
          const list = await this.api.RecommendPivots(sid, s.r1, s.c1, s.r2, s.c2);
          const withChart = cmd.kind === "pivotChart";
          const chartTypeFor = (p: PivotSuggestion): ChartType =>
            p.dateGroup ? "line" : p.colFieldCol >= 0 ? "columnStacked" : "column";
          if (list.length === 0) {
            this.showToast("Could not create PivotTable: select a table with headers, text, and numeric columns");
            this.sidePanels.open("pivot");
            return;
          }
          openRecommendedPivotsDialog({
            suggestions: list,
            withChart,
            chartTypeFor,
            preview: (p) => this.api.PreviewPivot(this.pivotRequest(s, p), 14),
            onInsert: (p) => {
              const req = this.pivotRequest(s, p);
              const run = withChart ? this.api.CreatePivotChart(req, chartTypeFor(p)) : this.api.CreatePivot(req);
              void run.then((r) => { this.afterMutation(r); }).catch((err: unknown) => { this.showToast(String(err)); });
            },
            onCustom: () => { this.sidePanels.open("pivot"); }
          });
          return;
        }
        case "shape":
          await this.addShape(cmd.shape);
          return;
        case "wordart":
          await this.addShape("textbox", WORDART[cmd.preset].spec);
          return;
        case "slicer":
        case "timeline": {
          const activeTab = this.meta.sheets.find((t) => t.id === sid);
          if (activeTab?.isPivot) {
            const fields = await this.api.ListPivotFields(sid);
            if (!Array.isArray(fields) || fields.length === 0) {
              this.showToast("No field headers found in the PivotTable source range");
              return;
            }
            openPivotSlicerModal(fields, cmd.kind, (picked) => {
              void (async () => {
                for (const f of picked) {
                  try {
                    this.afterMutation(await this.api.AddPivotSlicer(sid, f, cmd.kind));
                  } catch (err) {
                    this.showToast(String(err));
                  }
                }
              })();
            });
            return;
          }
          const act = this.grid.state.active;
          const s = await this.resolveDataSelection();
          this.afterMutation(await this.api.AddSlicer(sid, act.r, act.c, s.r1, s.c1, s.r2, s.c2, cmd.kind));
          return;
        }
        case "headerFooter": {
          const hf = await this.api.GetPageHeaderFooter(sid);
          openHeaderFooterModal(hf.header ?? "", hf.footer ?? "", (header, footer) => {
            void this.api
              .SetPageHeaderFooter(sid, header, footer)
              .then((r) => {
                this.afterMutation(r);
                this.showToast(header || footer ? "Header & footer saved — visible on print (Cmd/Ctrl+P)" : "Header & footer cleared");
              })
              .catch((err: unknown) => { this.showToast(String(err)); });
          });
          return;
        }
        case "symbol":
          openSymbolModal((sym) => { void this.insertSymbol(sym); });
          return;
        case "equation": {
          const val = await openEquationModal();
          if (!val) return;
          const spot = this.objectSpot();
          this.afterMutation(
            await this.api.AddEquation(sid, {
              id: "",
              latex: val.latex,
              x: spot.x,
              y: spot.y,
              width: 260,
              height: 72,
              fontSize: val.fontSize,
              color: val.color
            })
          );
          return;
        }
        case "smartart": {
          const spec = await openSmartArtModal();
          if (!spec) return;
          const spot = this.objectSpot();
          this.afterMutation(
            await this.api.AddSmartArt(sid, {
              ...spec,
              x: spot.x,
              y: spot.y
            })
          );
          return;
        }
        case "screenshot-region":
        case "screenshot-window": {
          const mode = cmd.kind === "screenshot-window" ? "window" : "region";
          this.afterMutation(await this.api.CaptureScreenshot(sid, mode));
          this.showToast("Screenshot inserted");
          return;
        }
        case "object": {
          const spot = this.objectSpot();
          const resp = await this.api.InsertEmbeddedObjectDialog(sid, spot.x, spot.y);
          this.afterMutation(resp);
          if (resp.cancelled !== true) this.showToast("Embedded object inserted");
          return;
        }
      }
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private async addShape(kind: ShapeKind, preset: Partial<ShapeSpec> = {}): Promise<void> {
    const spot = this.objectSpot();
    const base: ShapeSpec = {
      id: "",
      kind,
      x: spot.x,
      y: spot.y,
      ...shapeDefaultSize(kind),
      text: kind === "textbox" ? "Text" : "",
      fill: kind === "textbox" ? "#ffffff" : kind === "line" ? "" : "#dbeafe",
      line: kind === "textbox" ? "#94a3b8" : kind === "line" ? "#334155" : "#2563eb",
      color: "#111827",
      fontSize: 11
    };
    this.afterMutation(await this.api.AddShape(this.meta.activeSheetId, { ...base, ...preset }));
  }

  /** Appends a symbol to the active cell's content (one undo step per symbol). */
  private async insertSymbol(sym: string): Promise<void> {
    const sid = this.meta.activeSheetId;
    const act = this.grid.state.active;
    try {
      const raw = await this.api.GetCellRaw(sid, act.r, act.c);
      this.afterMutation(await this.api.SetCellInput(sid, act.r, act.c, raw + sym));
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private pythonPromptShown = new Set<string>();

  private maybePromptPython(meta: WorkbookMeta): void {
    // A small status-bar button stays available after "Keep blocked", so approval is never lost.
    this.pyBlockedBtn.style.display = meta.pythonBlocked ? "" : "none";
    const key = meta.filePath || meta.fileName;
    if (!meta.pythonBlocked || this.pythonPromptShown.has(key)) return;
    this.pythonPromptShown.add(key);
    this.promptPython(meta);
  }

  private promptPython(meta: WorkbookMeta): void {
    void openConfirmModal({
      title: "Run Python in this file?",
      message:
        `"${meta.fileName}" contains PY() formulas that run Python code on your computer. ` +
        "Run them only if you trust where this file came from.",
      confirmLabel: "Run Python",
      cancelLabel: "Keep blocked",
      danger: true
    }).then(async (ok) => {
      if (!ok) return;
      try {
        this.afterMutation(await this.api.ApprovePythonForWorkbook());
      } catch (err) {
        this.showToast(String(err));
      }
    });
  }

  private syncMeta(meta: WorkbookMeta): void {
    this.meta = meta;
    this.maybePromptPython(meta);
    this.grid.setDefaultFont(meta.defaultFontFamily, meta.defaultFontSize);
    this.charts.setPalette(meta.theme?.accents);
    this.ribbon.syncMeta(meta);
    this.statusMode.textContent = meta.autoRecalc ? "Ready" : "Manual calc (F9)";
    this.refreshWorkbookTabs();

    this.tabStrip.innerHTML = "";
    const hiddenTabs = meta.sheets.filter((t) => Boolean(t.hidden));
    for (const tab of meta.sheets) {
      if (tab.hidden) continue;
      const el = document.createElement("button");
      el.className = `og-tab${tab.id === meta.activeSheetId ? " active" : ""}`;
      el.textContent = tab.name;
      if (tab.tabColor) {
        el.style.borderBottomColor = tab.tabColor;
      }
      el.addEventListener("click", () => {
        void this.api.SwitchSheet(tab.id).then((r) => { this.afterMutation(r); });
      });
      const promptRename = (): void => {
        openInputModal({
          title: "Rename Sheet",
          label: "New sheet name (formulas update automatically):",
          initialValue: tab.name,
          onConfirm: (nextName) => {
            if (nextName.trim() !== "" && nextName.trim() !== tab.name) {
              void this.api
                .RenameSheet(tab.id, nextName.trim())
                .then((r) => { this.afterMutation(r); })
                .catch((err: unknown) => { this.showToast(String(err)); });
            }
          }
        });
      };
      el.addEventListener("dblclick", promptRename);
      el.addEventListener("contextmenu", (e) => {
        e.preventDefault();
        this.tabMenu.show(e.clientX, e.clientY, [
          ...(tab.isPivot
            ? [{
                label: "Refresh PivotTable",
                onClick: () => {
                  void this.api.RefreshPivot(tab.id).then((r) => { this.afterMutation(r); });
                }
              }, { separator: true }]
            : []),
          ...(tab.isBigData
            ? [{
                label: "Big Data Filter & Pivot...",
                onClick: () => {
                  if (this.meta.activeSheetId !== tab.id) {
                    void this.api.SwitchSheet(tab.id).then((r) => {
                      this.afterMutation(r);
                      if (!this.sidePanels.isOpen("bigdata")) this.sidePanels.open("bigdata");
                    });
                  } else if (!this.sidePanels.isOpen("bigdata")) {
                    this.sidePanels.open("bigdata");
                  }
                }
              }, { separator: true }]
            : []),
          { label: "Insert", onClick: () => { void this.insertSheetBefore(tab.id); } },
          {
            label: "Delete",
            onClick: () => {
              void this.api
                .DeleteSheet(tab.id)
                .then((r) => { this.afterMutation(r); })
                .catch((err: unknown) => { this.showToast(String(err)); });
            }
          },
          { label: "Rename", onClick: promptRename },
          { label: "Move or Copy...", onClick: () => { this.promptMoveOrCopySheet(tab.id); } },
          { separator: true },
          {
            label: tab.id === meta.activeSheetId ? "Protect Sheet..." : "Protect Sheet (activate first)",
            onClick: () => {
              if (tab.id !== this.meta.activeSheetId) {
                void this.api.SwitchSheet(tab.id).then((r) => {
                  this.afterMutation(r);
                  void this.toggleSheetProtection(tab.id, true);
                });
              } else {
                void this.toggleSheetProtection(tab.id, true);
              }
            }
          },
          {
            label: "Tab Color",
            children: [
              ...[
                ["Red", "#FF0000"], ["Orange", "#FFC000"], ["Yellow", "#FFFF00"], ["Green", "#00B050"],
                ["Blue", "#0070C0"], ["Purple", "#7030A0"], ["Gray", "#7F7F7F"]
              ].map(([name, hex]) => ({
                label: name ?? "",
                onClick: () => { void this.api.SetSheetTabColor(tab.id, hex ?? "").then((r) => { this.afterMutation(r); }); }
              })),
              { separator: true },
              {
                label: "No Color",
                onClick: () => { void this.api.SetSheetTabColor(tab.id, "").then((r) => { this.afterMutation(r); }); }
              }
            ]
          },
          {
            label: "Hide",
            onClick: () => {
              void this.api
                .SetSheetHidden(tab.id, true)
                .then((r) => { this.afterMutation(r); })
                .catch((err: unknown) => { this.showToast(String(err)); });
            }
          },
          {
            label: hiddenTabs.length === 0 ? "Unhide (no hidden sheets)" : "Unhide...",
            children: hiddenTabs.map((ht) => ({
              label: ht.name,
              onClick: () => {
                void this.api.SetSheetHidden(ht.id, false).then((r) => { this.afterMutation(r); });
              }
            }))
          }
        ]);
      });
      this.tabStrip.appendChild(el);
    }
  }

  private renderStats(s: SelectionStats): void {
    renderStatItems(this.statusStats, statItems(s), (text, label) => {
      void navigator.clipboard.writeText(text).then(
        () => { this.showToast(`${label} copied: ${text}`); },
        () => { this.showToast("Failed to copy to clipboard"); }
      );
    });
  }

  private patchStyle(patch: StylePatch): void {
    this.lastStylePatch = patch;
    const s = this.grid.getFullSelection();
    void this.api
      .ApplyStylePatch(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2, patch)
      .then((r) => { this.afterMutation(r); });
  }

  private adjustDecimals(delta: number): void {
    const s = this.grid.getFullSelection();
    void this.api
      .AdjustDecimals(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2, delta)
      .then((r) => { this.afterMutation(r); });
  }

  private sortSelection(desc: boolean): void {
    const s = this.grid.getActiveSelection();
    void this.api
      .SortRange(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2, s.c1, desc, true)
      .then((r) => { this.afterMutation(r); });
  }

  private refreshWorkbookTabs(): void {
    const listFn = (this.api as Partial<BackendAPI>).ListWorkbookTabs;
    if (typeof listFn !== "function") return;
    if (this.wbTabRefreshPending) return;
    this.wbTabRefreshPending = true;
    queueMicrotask(() => {
      this.wbTabRefreshPending = false;
      const seq = ++this.wbTabReqSeq;
      void listFn.call(this.api).then(
        (tabs) => {
          if (seq !== this.wbTabReqSeq) return;
          this.workbookTabs = Array.isArray(tabs) ? tabs : [];
          this.renderWorkbookTabs();
        },
        () => undefined
      );
    });
  }

  private renderWorkbookTabs(): void {
    this.wbTabList.replaceChildren();
    for (const tab of this.workbookTabs) {
      const item = document.createElement("div");
      item.className = `og-wb-tab${tab.active ? " active" : ""}`;
      item.setAttribute("role", "tab");
      item.setAttribute("aria-selected", String(tab.active));
      item.title = tab.filePath || tab.title;

      const switchBtn = document.createElement("button");
      switchBtn.type = "button";
      switchBtn.className = "og-wb-tab-btn";
      const titleSpan = document.createElement("span");
      titleSpan.className = "og-wb-tab-title";
      titleSpan.textContent = tab.title || "Untitled";
      switchBtn.appendChild(titleSpan);
      if (tab.dirty) {
        const dot = document.createElement("span");
        dot.className = "og-wb-tab-dirty";
        dot.textContent = "•";
        dot.setAttribute("aria-label", "Unsaved changes");
        switchBtn.appendChild(dot);
      }
      switchBtn.addEventListener("click", () => { void this.switchWorkbookTab(tab.id); });

      const closeBtn = document.createElement("button");
      closeBtn.type = "button";
      closeBtn.className = "og-wb-tab-close";
      closeBtn.textContent = "×";
      closeBtn.title = "Close tab";
      closeBtn.setAttribute("aria-label", `Close ${tab.title || "tab"}`);
      closeBtn.addEventListener("click", (e) => {
        e.stopPropagation();
        void this.closeWorkbookTab(tab);
      });

      item.append(switchBtn, closeBtn);
      this.wbTabList.appendChild(item);
    }
  }

  private saveActiveTabViewState(): void {
    const activeTab = this.workbookTabs.find((t) => t.active);
    if (!activeTab) return;
    this.tabViewStates.set(activeTab.id, {
      sheetId: this.meta.activeSheetId,
      ...this.grid.getViewState()
    });
  }

  private async finishTabMutation(resp: MutationResponse, targetTabId?: string): Promise<void> {
    this.grid.setSheet(resp.meta.activeSheetId);
    this.afterMutation(resp);
    let resolvedTabId = targetTabId;
    if (!resolvedTabId) {
      const listFn = (this.api as Partial<BackendAPI>).ListWorkbookTabs;
      if (typeof listFn === "function") {
        const tabs = await listFn.call(this.api).catch(() => [] as WorkbookTabInfo[]);
        if (Array.isArray(tabs) && tabs.length > 0) {
          this.workbookTabs = tabs;
          this.renderWorkbookTabs();
          resolvedTabId = tabs.find((t) => t.active)?.id;
        }
      }
    }
    const saved = resolvedTabId ? this.tabViewStates.get(resolvedTabId) : undefined;
    if (saved) {
      if (
        saved.sheetId &&
        saved.sheetId !== resp.meta.activeSheetId &&
        resp.meta.sheets.some((s) => s.id === saved.sheetId)
      ) {
        const sw = await this.api.SwitchSheet(saved.sheetId);
        this.afterMutation(sw);
      }
      this.grid.restoreViewState(saved);
    }
  }

  private async newWorkbookTab(): Promise<void> {
    this.saveActiveTabViewState();
    try {
      const resp = await this.api.NewWorkbookTab();
      await this.finishTabMutation(resp);
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private async openFileInNewTab(): Promise<void> {
    this.saveActiveTabViewState();
    try {
      const resp = await this.api.OpenFileDialogInNewTab();
      await this.finishTabMutation(resp);
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private async switchWorkbookTab(tabID: string): Promise<void> {
    const activeTab = this.workbookTabs.find((t) => t.active);
    if (activeTab?.id === tabID) return;
    this.saveActiveTabViewState();
    try {
      const resp = await this.api.SwitchWorkbookTab(tabID);
      await this.finishTabMutation(resp, tabID);
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private promptSaveBeforeClosing(title: string): Promise<"save" | "discard" | "cancel"> {
    return new Promise((resolve) => {
      const backdrop = document.createElement("div");
      backdrop.className = "og-modal-backdrop";

      const card = document.createElement("div");
      card.className = "og-modal-card";

      const head = document.createElement("div");
      head.className = "og-modal-head";
      const titleEl = document.createElement("span");
      titleEl.textContent = "Unsaved Changes";
      const closeBtn = document.createElement("button");
      closeBtn.type = "button";
      closeBtn.className = "og-btn og-btn-sm";
      closeBtn.textContent = "✕";
      head.append(titleEl, closeBtn);

      const body = document.createElement("div");
      body.className = "og-modal-body";
      const msgEl = document.createElement("p");
      msgEl.style.margin = "4px 0";
      msgEl.style.lineHeight = "1.45";
      msgEl.textContent = `Save changes to "${title}" before closing?`;
      body.appendChild(msgEl);

      const footer = document.createElement("div");
      footer.className = "og-modal-footer";
      const discardBtn = document.createElement("button");
      discardBtn.type = "button";
      discardBtn.className = "og-btn og-btn-danger";
      discardBtn.textContent = "Don't Save";
      const cancelBtn = document.createElement("button");
      cancelBtn.type = "button";
      cancelBtn.className = "og-btn";
      cancelBtn.textContent = "Cancel";
      const saveBtn = document.createElement("button");
      saveBtn.type = "button";
      saveBtn.className = "og-btn og-btn-primary";
      saveBtn.textContent = "Save";
      footer.append(discardBtn, cancelBtn, saveBtn);

      const finish = (choice: "save" | "discard" | "cancel"): void => {
        window.removeEventListener("keydown", onKeyDown);
        backdrop.remove();
        resolve(choice);
      };
      const onKeyDown = (e: KeyboardEvent): void => {
        if (e.key === "Escape") {
          e.preventDefault();
          finish("cancel");
        }
      };

      closeBtn.addEventListener("click", () => { finish("cancel"); });
      cancelBtn.addEventListener("click", () => { finish("cancel"); });
      discardBtn.addEventListener("click", () => { finish("discard"); });
      saveBtn.addEventListener("click", () => { finish("save"); });
      backdrop.addEventListener("click", (e) => {
        if (e.target === backdrop) finish("cancel");
      });
      window.addEventListener("keydown", onKeyDown);

      card.append(head, body, footer);
      backdrop.appendChild(card);
      document.body.appendChild(backdrop);
      saveBtn.focus();
    });
  }

  private async closeWorkbookTab(tab: WorkbookTabInfo): Promise<void> {
    const label = tab.title || "Untitled";
    if (tab.dirty) {
      const choice = await this.promptSaveBeforeClosing(label);
      if (choice === "cancel") return;
      if (choice === "save") {
        if (!tab.active) {
          await this.switchWorkbookTab(tab.id);
        }
        await this.saveFile(false);
        if (this.meta.dirty) return;
      }
    }
    this.tabViewStates.delete(tab.id);
    if (!tab.active) {
      this.saveActiveTabViewState();
    }
    try {
      const resp = await this.api.CloseWorkbookTab(tab.id);
      if (tab.active) {
        await this.finishTabMutation(resp);
      } else {
        this.afterMutation(resp);
      }
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private async confirmDiscardUnsaved(actionDesc: string): Promise<boolean> {
    if (!this.meta.dirty) return true;
    const choice = await openUnsavedChangesModal(actionDesc, this.meta.fileName || undefined);
    if (choice === "cancel") return false;
    if (choice === "save") {
      await this.saveFile(false);
      return !this.meta.dirty;
    }
    return true;
  }

  private async newWorkbook(): Promise<void> {
    if (!(await this.confirmDiscardUnsaved("Create a new workbook"))) return;
    try {
      const resp = await this.api.NewWorkbook();
      this.afterMutation(resp);
    } catch (err) {
      this.showToast(String(err));
    }
  }

  /** Opens a file from the recent list. */
  private async openPath(path: string): Promise<void> {
    if (!(await this.confirmDiscardUnsaved("Open another file"))) return;
    try {
      this.afterMutation(await this.api.OpenFile(path));
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private async openFile(): Promise<void> {
    if (!(await this.confirmDiscardUnsaved("Open another file"))) return;
    try {
      const resp = await this.api.OpenFileDialog();
      this.afterMutation(resp);
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private async saveFile(saveAs: boolean): Promise<void> {
    try {
      const resp =
        saveAs || !this.meta.filePath
          ? await this.api.SaveFileDialog()
          : await this.api.SaveFile(this.meta.filePath);
      this.afterMutation(resp);
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private toggleFindBar(): void {
    this.findBar.toggle();
  }

  private showToast(msg: string): void {
    this.toastEl.textContent = msg;
    this.toastEl.style.display = "block";
    window.setTimeout(() => {
      this.toastEl.style.display = "none";
    }, 3500);
  }

  private setLoadingState(active: boolean, title: string, detail: string, percent: number): void {
    if (!active) {
      this.loadingOverlay.style.display = "none";
      this.statusMode.textContent = this.meta.autoRecalc ? "Ready" : "Manual calc (F9)";
      return;
    }
    const clamped = Math.max(0, Math.min(100, Math.round(percent)));
    this.loadingTitle.textContent = title || "Loading...";
    this.loadingDetail.textContent = detail;
    this.loadingBarFill.style.width = `${String(clamped)}%`;
    this.loadingPct.textContent = `${String(clamped)}%`;
    this.loadingOverlay.style.display = "flex";
    this.statusMode.textContent = detail ? `${detail} (${String(clamped)}%)` : `${title} (${String(clamped)}%)`;
  }

  private async openCellStylesGallery(anchor: HTMLElement): Promise<void> {
    const styles = await this.api.ListCellStyles();
    const sid = this.meta.activeSheetId;
    this.cellStylesGallery.open(anchor, styles, {
      onApply: (styleId) => {
        const sel = this.grid.getFullSelection();
        void this.api.ApplyCellStyle(sid, sel.r1, sel.c1, sel.r2, sel.c2, styleId).then((r) => {
          this.afterMutation(r);
        });
      },
      onSaveFromActiveCell: async (name) => {
        const act = this.grid.state.active;
        const r = await this.api.SaveCellStyleFromCell(sid, act.r, act.c, name);
        this.afterMutation(r);
      },
      onSaveCustom: async (name, category, style) => {
        const r = await this.api.SaveCustomCellStyle(name, category, style);
        this.afterMutation(r);
      },
      onDeleteCustom: async (name) => {
        const r = await this.api.DeleteCustomCellStyle(name);
        this.afterMutation(r);
      },
      onReload: () => this.api.ListCellStyles()
    });
  }

  private formatNameBoxRange(active: { r: number; c: number }, sel: { r1: number; c1: number; r2: number; c2: number }): string {
    const fmtCell = (r: number, c: number): string =>
      this.settings?.r1c1 ? `R${String(r + 1)}C${String(c + 1)}` : cellToA1(r, c);
    if (sel.r1 === sel.r2 && sel.c1 === sel.c2) {
      return fmtCell(active.r, active.c);
    }
    return `${fmtCell(sel.r1, sel.c1)}:${fmtCell(sel.r2, sel.c2)}`;
  }

  private btn(label: string, title: string, onClick: () => void): HTMLButtonElement {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "og-btn";
    b.textContent = label;
    b.title = title;
    b.addEventListener("click", onClick);
    return b;
  }
}
