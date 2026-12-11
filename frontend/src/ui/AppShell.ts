import type { BackendAPI } from "../bridge/api";
import type {
  UserSettings,
  CellStyle,
  ChartType,
  FindMatchDTO,
  MutationResponse,
  PageSetup,
  PivotRequest,
  PivotSuggestion,
  PlatformInfo,
  ShapeKind,
  ShapeSpec,
  SelectionStats,
  StylePatch,
  WorkbookMeta
} from "../bridge/types";
import { cellToA1, colToName, parseA1 } from "../grid/coords";
import { GridController } from "../grid/GridController";
import { ChartOverlay } from "./ChartOverlay";
import { ContextMenu, type ContextMenuItem } from "./ContextMenu";
import { FilterPopup } from "./FilterPopup";
import { DEFAULT_OFFICE_FONTS } from "./fonts";
import { renderSettingsPane } from "./SettingsPane";
import { renderBackstageHome } from "./BackstageHome";
import {
  openAdvancedFilterModal,
  openCSVImportModal,
  openConsolidateModal,
  openDataTableModal,
  openForecastSheetModal,
  openScenarioManagerModal,
  openSolverModal
} from "./DataDialogs";
import { getActiveFormulaHintParts } from "./FormulaSignatures";
import { ImageOverlay } from "./ImageOverlay";
import { openHeaderFooterModal, openSymbolModal } from "./InsertDialogs";
import { WORDART, openRecommendedChartsDialog, openRecommendedPivotsDialog } from "./InsertGallery";
import { ObjectsOverlay } from "./ObjectsOverlay";
import { shapeDefaultSize } from "./ShapeGeometry";
import {
  openCreateNamesModal,
  openEvaluateFormulaModal,
  openFormatCellsModal,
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
import { SidePanels } from "./SidePanels";

export class AppShell {
  private readonly root: HTMLElement;
  private readonly api: BackendAPI;
  private readonly tabMenu = new ContextMenu();
  private readonly pageMenu = new ContextMenu();
  private ribbon!: ExcelRibbon;
  private grid!: GridController;
  private charts!: ChartOverlay;
  private images!: ImageOverlay;
  private objects!: ObjectsOverlay;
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

  private nameBox!: HTMLInputElement;
  private formulaInput!: HTMLInputElement;
  private formulaHint!: HTMLDivElement;
  private acList!: HTMLDivElement;
  private tabStrip!: HTMLDivElement;
  private statusMode!: HTMLSpanElement;
  private statusStats!: HTMLSpanElement;
  private zoomSlider!: HTMLInputElement;
  private zoomLabel!: HTMLSpanElement;
  private findBar!: HTMLDivElement;
  private findInput!: HTMLInputElement;
  private replaceInput!: HTMLInputElement;
  private findStatus!: HTMLSpanElement;
  private toastEl!: HTMLDivElement;
  private loadingOverlay!: HTMLDivElement;
  private loadingTitle!: HTMLDivElement;
  private loadingDetail!: HTMLDivElement;
  private loadingBarFill!: HTMLDivElement;
  private loadingPct!: HTMLSpanElement;
  private recoveryBanner!: HTMLDivElement;
  private imgInput!: HTMLInputElement;
  private findHits: FindMatchDTO[] = [];
  private findHitIdx = 0;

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
    this.systemDark.addEventListener("change", () => {
      if (this.settings?.theme === "system") this.applyTheme();
    });
    await this.loadSettings();
    void this.api.GetAbout().then((info) => { this.ribbon.setAbout(info); }, () => undefined);
    this.syncMeta(meta);
    this.grid.setSheet(meta.activeSheetId);
    void this.refreshCharts();

    if (safeSnapshots.length > 0 && safeSnapshots[0]) {
      this.showRecoveryBanner(safeSnapshots[0]);
    }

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
      this.setLoadingState(Boolean(p.active), p.title ?? "Загрузка...", p.detail ?? "", p.percent ?? 0);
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
      case "view:theme":
        this.toggleTheme();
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

    // 1. Excel Ribbon (Title Bar + Tabs + Command Groups + File Backstage)
    this.ribbon = new ExcelRibbon(shell, {
      onNew: () => { void this.newWorkbook(); },
      onOpen: () => { void this.openFile(); },
      onSave: () => { void this.saveFile(false); },
      onSaveAs: () => { void this.saveFile(true); },
      onPrint: () => { this.printSheet(); },
      onSettings: (host) => { void this.openSettings(host); },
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
        const s = this.grid.getActiveSelection();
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
      onToggleTrace: () => {
        this.traceActive = !this.traceActive;
        if (!this.traceActive) this.grid.setTrace(null);
        else void this.refreshTrace();
        return this.traceActive;
      },
      onRecalcNow: () => {
        this.setLoadingState(true, "Пересчёт книги", "Обновление зависимых формул...", 50);
        void this.api
          .RecalcNow()
          .then((r) => { this.afterMutation(r); })
          .finally(() => { this.setLoadingState(false, "", "", 100); });
      },
      onToggleAutoRecalc: () => {
        void this.api.SetAutoRecalc(!this.meta.autoRecalc).then((m) => {
          this.syncMeta(m);
          this.showToast(m.autoRecalc ? "Автоматический пересчёт включён" : "Ручной пересчёт (нажмите F9)");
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
      onProtectSheet: (protect) => {
        void this.api.SetSheetProtected(this.meta.activeSheetId, protect).then((r) => {
          this.afterMutation(r);
          this.showToast(protect ? "Лист защищён" : "Защита листа снята");
        });
      },
      onUnlockSelection: () => {
        const s = this.grid.getActiveSelection();
        void this.api.SetRangeUnlocked(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2, true).then((r) => {
          this.afterMutation(r);
          this.showToast("Выделенные ячейки разблокированы для ввода");
        });
      },
      onFreezeAtActive: () => { this.freezeAtActive(); },
      onFreezeTopRow: () => {
        void this.api.SetFreezePanes(this.meta.activeSheetId, 1, 0).then((r) => { this.afterMutation(r); });
      },
      onUnfreeze: () => {
        void this.api.SetFreezePanes(this.meta.activeSheetId, 0, 0).then((r) => { this.afterMutation(r); });
      },
      onZoomDelta: (d) => { this.grid.setZoom(this.grid.state.zoom + d); },
      onZoomReset: () => { this.grid.setZoom(1); },
      onOpenPanel: (k) => { this.sidePanels.open(k); },
      onSelectPalette: (pal) => { void this.updateSettings({ palette: pal }); },
      onBackstageShow: (host) => { void this.renderBackstage(host); },
      onToggleTheme: () => { this.toggleTheme(); }
    });
    shell.appendChild(this.ribbon.element);

    // 2. Classic Excel Formula Bar (Name Box | ✕ ✓ fx | Input)
    const formulaRow = document.createElement("div");
    formulaRow.className = "og-formula-bar";
    this.formulaBarEl = formulaRow;

    this.nameBox = document.createElement("input");
    this.nameBox.className = "og-name-box";
    this.nameBox.value = "A1";
    this.nameBox.title = "Имя ячейки, диапазона (A1:D5) или именованного диапазона";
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
    cancelFx.title = "Отмена (Esc)";
    cancelFx.addEventListener("click", () => {
      this.acList.style.display = "none";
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
    okFx.title = "Ввод (Enter)";
    okFx.addEventListener("click", () => {
      this.acList.style.display = "none";
      this.formulaHint.style.display = "none";
      void this.grid.commitExternalFormulaBar(this.formulaInput.value).then(() => {
        void this.refreshCharts();
      });
    });

    const fxBtn = document.createElement("button");
    fxBtn.type = "button";
    fxBtn.className = "og-fx-btn og-fx-label";
    fxBtn.textContent = "fx";
    fxBtn.title = "Вставить функцию (fx)";
    fxBtn.addEventListener("click", () => { this.openInsertFunction(); });
    fxControls.append(cancelFx, okFx, fxBtn);
    formulaRow.appendChild(fxControls);

    const inputWrap = document.createElement("div");
    inputWrap.className = "og-formula-input-wrap";

    this.formulaInput = document.createElement("input");
    this.formulaInput.className = "og-formula-input";
    this.formulaInput.placeholder = "";
    this.formulaInput.addEventListener("input", () => {
      this.updateAutocomplete(this.formulaInput.value);
      this.updateFormulaHint(this.formulaInput.value, this.formulaInput.selectionStart ?? this.formulaInput.value.length);
      this.grid.updateFormulaHighlights(this.formulaInput.value);
    });
    this.formulaInput.addEventListener("keydown", (e) => {
      if (e.isComposing || e.key === "Process") return;
      if (e.key === "Enter") {
        e.preventDefault();
        this.acList.style.display = "none";
        this.formulaHint.style.display = "none";
        const [dr, dc] = this.grid.enterStep(e.shiftKey);
        void this.grid.commitExternalFormulaBar(this.formulaInput.value, dr, dc).then(() => {
          void this.refreshCharts();
        });
      } else if (e.key === "Escape") {
        this.acList.style.display = "none";
        this.formulaHint.style.display = "none";
        this.grid.updateFormulaHighlights("");
      }
    });
    inputWrap.appendChild(this.formulaInput);

    this.formulaHint = document.createElement("div");
    this.formulaHint.className = "og-formula-hint";
    this.formulaHint.style.display = "none";
    inputWrap.appendChild(this.formulaHint);

    this.acList = document.createElement("div");
    this.acList.className = "og-autocomplete";
    this.acList.style.display = "none";
    inputWrap.appendChild(this.acList);

    formulaRow.appendChild(inputWrap);
    shell.appendChild(formulaRow);

    // 3. Find & Replace Bar
    this.findBar = document.createElement("div");
    this.findBar.className = "og-find-bar";
    this.findBar.style.display = "none";

    this.findInput = document.createElement("input");
    this.findInput.placeholder = "Найти...";
    this.replaceInput = document.createElement("input");
    this.replaceInput.placeholder = "Заменить на...";
    this.findStatus = document.createElement("span");
    this.findStatus.className = "og-find-status";

    const runFind = (): void => {
      void this.api.FindInSheet(this.meta.activeSheetId, this.findInput.value, false, false).then((hits) => {
        const list = Array.isArray(hits) ? hits : [];
        this.findHits = list;
        this.findHitIdx = 0;
        this.findStatus.textContent = `Найдено: ${String(list.length)}`;
        if (list[0]) this.grid.jumpTo(list[0].ref);
      });
    };
    this.findInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") runFind();
      else if (e.key === "Escape") this.findBar.style.display = "none";
    });

    const nextBtn = this.btn("Далее", "Следующее совпадение", () => {
      if (this.findHits.length === 0) {
        runFind();
        return;
      }
      this.findHitIdx = (this.findHitIdx + 1) % this.findHits.length;
      const hit = this.findHits[this.findHitIdx];
      if (hit) this.grid.jumpTo(hit.ref);
    });
    const replaceAllBtn = this.btn("Заменить все", "Заменить все совпадения", () => {
      void this.api
        .ReplaceInSheet(this.meta.activeSheetId, this.findInput.value, this.replaceInput.value, false, false)
        .then((r) => {
          this.afterMutation(r);
          runFind();
        });
    });
    const closeFind = this.btn("✕", "Закрыть", () => { this.findBar.style.display = "none"; });
    this.findBar.append(this.findInput, this.replaceInput, nextBtn, replaceAllBtn, this.findStatus, closeFind);
    shell.appendChild(this.findBar);

    // 4. Main Workspace (Grid + Dockable Side Drawer)
    const workspace = document.createElement("div");
    workspace.className = "og-workspace";

    const gridHost = document.createElement("main");
    gridHost.className = "og-grid-host";
    workspace.appendChild(gridHost);

    this.sidePanels = new SidePanels(workspace, this.api, {
      getActiveSheetId: () => this.meta.activeSheetId,
      getSheets: () => this.meta.sheets,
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
      onPrintWithOptions: (opts) => { this.printSheetWithOptions(opts); },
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
    addTabBtn.title = "Создать новый лист";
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
    this.statusMode.textContent = "Готово";

    const statusRight = document.createElement("div");
    statusRight.className = "og-status-right";

    this.statusStats = document.createElement("span");
    this.statusStats.className = "og-status-stats";

    const zoomOut = document.createElement("button");
    zoomOut.type = "button";
    zoomOut.className = "og-zoom-btn";
    zoomOut.textContent = "−";
    zoomOut.title = "Уменьшить масштаб";
    zoomOut.addEventListener("click", () => { this.grid.setZoom(this.grid.state.zoom - 0.1); });

    this.zoomSlider = document.createElement("input");
    this.zoomSlider.type = "range";
    this.zoomSlider.className = "og-zoom-slider";
    this.zoomSlider.min = "50";
    this.zoomSlider.max = "200";
    this.zoomSlider.step = "10";
    this.zoomSlider.value = "100";
    this.zoomSlider.addEventListener("input", () => {
      this.grid.setZoom(Number(this.zoomSlider.value) / 100);
    });

    const zoomIn = document.createElement("button");
    zoomIn.type = "button";
    zoomIn.className = "og-zoom-btn";
    zoomIn.textContent = "+";
    zoomIn.title = "Увеличить масштаб";
    zoomIn.addEventListener("click", () => { this.grid.setZoom(this.grid.state.zoom + 0.1); });

    this.zoomLabel = document.createElement("span");
    this.zoomLabel.className = "og-zoom-label";
    this.zoomLabel.textContent = "100%";
    this.zoomLabel.title = "Сбросить масштаб к 100%";
    this.zoomLabel.addEventListener("click", () => { this.grid.setZoom(1); });

    statusRight.append(this.statusStats, zoomOut, this.zoomSlider, zoomIn, this.zoomLabel);
    statusBar.append(this.statusMode, statusRight);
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
    this.loadingTitle.textContent = "Загрузка...";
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
      onShapeEdit: (spec) => { objErr(this.api.UpdateShape(this.meta.activeSheetId, spec)); },
      onShapeDelete: (id) => { objErr(this.api.DeleteShape(this.meta.activeSheetId, id)); },
      onSlicerGeometry: (id, x, y, w, h) => { void this.api.UpdateSlicerGeometry(this.meta.activeSheetId, id, x, y, w, h); },
      onSlicerSelect: (id, values) => { objErr(this.api.SetSlicerSelection(this.meta.activeSheetId, id, values)); },
      onTimelinePeriod: (id, from, to, level) => {
        objErr(this.api.SetTimelinePeriod(this.meta.activeSheetId, id, from, to, level));
      },
      onSlicerDelete: (id) => { objErr(this.api.DeleteSlicer(this.meta.activeSheetId, id)); }
    });

    this.filterPopup = new FilterPopup(this.api, (r) => {
      this.afterMutation(r);
    });

    this.grid = new GridController(
      gridHost,
      this.api,
      {
        onSelectionChange: (active, sel, raw, style) => {
          this.activeStyle = style;
          this.ribbon.syncStyle(style);
          this.nameBox.value =
            sel.r1 === sel.r2 && sel.c1 === sel.c2
              ? cellToA1(active.r, active.c)
              : `${cellToA1(sel.r1, sel.c1)}:${cellToA1(sel.r2, sel.c2)}`;
          this.formulaInput.value = raw;
          if (this.traceActive) void this.refreshTrace();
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
        onPrintRequested: () => { this.printSheet(); },
        onFormatCellsRequested: () => { this.openFormatCells(); },
        onFlashFillRequested: () => { void this.runFlashFill(); },
        onFilterHeaderClicked: (col, sx, sy) => {
          void this.filterPopup.open(this.meta.activeSheetId, col, sx, sy);
        },
        onImagesChange: (imgs) => { this.images.renderImages(imgs); },
        onViewportTransform: (vp) => {
          this.charts.setViewport(vp);
          this.images.setViewport(vp);
          this.objects.setViewport(vp);
        },
        onError: (msg) => { this.showToast(msg); }
      },
      this.platform.primaryModifier
    );
  }

  private toggleTheme(): void {
    const next = document.documentElement.getAttribute("data-theme") === "dark" ? "light" : "dark";
    void this.updateSettings({ theme: next });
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
    this.ribbon.setPalette(s.palette);
    this.formulaBarEl.style.display = s.showFormulaBar ? "" : "none";
    this.statusBarEl.style.display = s.showStatusBar ? "" : "none";
    if (atStart || prev?.showGridlines !== s.showGridlines) this.grid.setGridlines(s.showGridlines);
    if (atStart) this.grid.setZoom(s.defaultZoom / 100);
    if (!s.formulaAutocomplete) this.acList.style.display = "none";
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
      onClearRecent: () => { this.api.ClearRecentFiles().then(refresh, (e: unknown) => { this.showToast(String(e)); }); }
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
    openFormatCellsModal(
      this.activeStyle,
      (patch, borderMode) => {
        this.patchStyle(patch);
        if (borderMode) this.applyBorderMode(borderMode);
      },
      this.fontFamilies
    );
  }

  private async openMultiSort(): Promise<void> {
    const s = this.grid.getActiveSelection();
    const hdrs = await this.api.GetRangeHeaders(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2);
    const list = Array.isArray(hdrs) && hdrs.length > 0 ? hdrs : ["Столбец A"];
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
        this.showToast("Некорректный адрес диапазона (пример: B2:E2 и F2)");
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
    if (s.r2 <= s.r1) {
      this.showToast("Поставьте курсор внутрь таблицы или выделите минимум 2 строки (заголовок и данные).");
      return;
    }
    openInputModal({
      title: "Форматировать как таблицу",
      label: `Диапазон ${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c2)}. Имя умной таблицы:`,
      initialValue: `Table${String(this.grid.cache.tables.length + 1)}`,
      checkboxLabel: "Последняя строка — строка итогов",
      checkboxInitial: false,
      confirmLabel: "Создать",
      onConfirm: (tblName, hasTotals) => {
        if (!tblName.trim()) return;
        void this.api
          .CreateTable(this.meta.activeSheetId, tblName.trim(), s.r1, s.c1, s.r2, s.c2, hasTotals)
          .then((r) => { this.afterMutation(r); })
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
          if (cmd.mode === "formats" || cmd.mode === "colwidths") await this.grid.pasteFromCopiedRange(cmd.mode);
          else if (cmd.mode === "formulas") await this.grid.pasteFormulas();
          else await this.grid.pasteSpecial(cmd.mode);
          return;
        case "merge":
          this.afterMutation(await this.api.MergeCells(sid, s.r1, s.c1, s.r2, s.c2, cmd.mode));
          return;
        case "cellStyle":
          this.afterMutation(await this.api.ApplyCellStyle(sid, s.r1, s.c1, s.r2, s.c2, cmd.name));
          return;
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
        case "clear":
          this.afterMutation(await this.api.ClearRangeMode(sid, s.r1, s.c1, s.r2, s.c2, cmd.mode));
          return;
        case "goTo":
          this.promptGoTo();
          return;
        case "selectSpecial": {
          const hits = (await this.api.SelectSpecial(sid, s.r1, s.c1, s.r2, s.c2, cmd.what)) ?? [];
          if (hits.length === 0) {
            this.showToast("Ячейки не найдены");
            return;
          }
          this.grid.selectRanges(hits);
          this.showToast(`Выделено областей: ${String(hits.length)}`);
          return;
        }
      }
    } catch (err) {
      this.showToast(String(err));
    }
  }

  /** "Ячейки → Формат" menu actions. Per-row/column dialogs are capped so a full-sheet selection stays fast. */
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
          title: isRow ? "Высота строки" : "Ширина столбца",
          label: isRow ? "Высота в пикселях (по умолчанию 22):" : "Ширина в пикселях (по умолчанию 104):",
          initialValue: isRow ? "22" : "104",
          onConfirm: (raw) => {
            const v = Number(raw.replace(",", "."));
            if (!Number.isFinite(v) || v < 0 || v > 2000) {
              this.showToast("Введите число от 0 до 2000");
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
          title: "Переименовать лист",
          label: "Новое имя листа (формулы обновятся автоматически):",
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
        this.afterMutation(await this.api.SetSheetProtected(sid, action === "protect"));
        this.showToast(action === "protect" ? "Лист защищён" : "Защита листа снята");
        return;
      case "lockCells":
      case "unlockCells":
        this.afterMutation(await this.api.SetRangeUnlocked(sid, s.r1, s.c1, s.r2, s.c2, action === "unlockCells"));
        this.showToast(action === "unlockCells"
          ? "Ячейки будут доступны для ввода на защищённом листе"
          : "Ячейки заблокированы (действует, когда лист защищён)");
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
      this.showToast(`Не понимаю адрес «${raw}»`);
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
      this.showToast("Выделите диапазон минимум из 2 строк или 2 столбцов с заголовками.");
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
            this.showToast("Имена созданы из выделенного диапазона.");
          })
          .catch((e: unknown) => { this.showToast(String(e)); });
      }
    );
  }

  private async openUseInFormulaMenu(anchor: HTMLElement): Promise<void> {
    const names = await this.api.ListNames().catch(() => []);
    const rect = anchor.getBoundingClientRect();
    if (!Array.isArray(names) || names.length === 0) {
      this.showToast("В книге пока нет определённых имён.");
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
        this.showToast("В активной ячейке нет формулы для пошагового вычисления.");
        return;
      }
      openEvaluateFormulaModal(cellToA1(act.r, act.c), steps);
    } catch (e: unknown) {
      this.showToast(String(e));
    }
  }

  /** "Перейти" (Ctrl+G / F5): jump to an address, a range or a defined name on the active sheet. */
  private promptGoTo(): void {
    openInputModal({
      title: "Перейти",
      label: "Адрес (B7, A1:D20) или имя диапазона:",
      onConfirm: (raw) => { void this.jumpToAddressOrName(raw); }
    });
  }

  private promptComment(): void {
    const act = this.grid.state.active;
    const cur = this.grid.cache.getCell(act.r, act.c)?.cm ?? "";
    openInputModal({
      title: "Примечание к ячейке",
      label: "Текст примечания (оставьте пустым для удаления):",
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
    if (!parts) {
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
    this.grid.setTrace(t);
  }

  private printSheet(): void {
    void this.api
      .GetPageSetup(this.meta.activeSheetId)
      .catch(() => null)
      .then((ps) => {
        const custom = Boolean(ps?.custom);
        this.printSheetWithOptions({
          landscape: custom ? Boolean(ps?.landscape) : true,
          fitToPageWidth: custom ? Boolean(ps?.fitToPage) : true,
          showGridlines: custom ? Boolean(ps?.printGridlines) : true,
          repeatHeaderRow: true
        });
      });
  }

  /** Data → «Промежуточные итоги»: dialog over the current table, then apply (or remove) as one undo step each. */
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
      }
    });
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
          this.showToast("Лист прогноза создан");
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
        const reportNote = res.reportSheetName ? ` · отчёт «${res.reportSheetName}»` : "";
        this.showToast(`${res.message} (цель: ${String(Number(res.finalObj.toFixed(4)))}${reportNote})`);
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
          this.showToast(`Импортировано: ${String(res.rowsImported)} строк × ${String(res.colsImported)} столбцов`);
        },
        onError: (m) => { this.showToast(m); }
      }
    );
  }

  private openDataTable(): void {
    const sid = this.meta.activeSheetId;
    const s = this.grid.getActiveSelection();
    if (s.r1 === s.r2 || s.c1 === s.c2) {
      this.showToast("Выделите всю таблицу: значения для подстановки, формулы и место для результатов.");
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
        .then((r) => { this.afterMutation(r); this.showToast("Консолидация выполнена"); })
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
          this.showToast(`Расширенный фильтр: найдено записей — ${String(res.matched)}`);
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
      this.showToast(`Мгновенное заполнение: заполнено ячеек — ${String(res.filled)}`);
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
        case "printTitles":
          openPageSetupModal({
            setup: cur,
            selection: sel,
            focus: cmd.kind === "printTitles" ? "titles" : undefined,
            onApply: (next) => { save(next); }
          });
          return;
        case "toggle":
          save({ ...ps, [cmd.what]: !ps[cmd.what] });
          return;
        case "menu":
          break;
      }
      let items: ContextMenuItem[] = [];
      switch (cmd.menu) {
        case "margins": {
          const curId = marginPresetOf(ps);
          items = MARGIN_PRESETS.map((p) => ({
            label: mark(curId === p.id, p.label),
            shortcut: `${cm(p.m.top)} / ${cm(p.m.left)} см`,
            onClick: () => { save({ ...ps, margins: { ...p.m } }); }
          }));
          items.push({ separator: true }, { label: mark(curId === "custom", "Настраиваемые поля…"), onClick: () => {
            openPageSetupModal({ setup: cur, selection: sel, onApply: (next) => { save(next); } });
          } });
          break;
        }
        case "orientation":
          items = [
            { label: mark(!ps.landscape, "Книжная"), onClick: () => { save({ ...ps, landscape: false }); } },
            { label: mark(ps.landscape, "Альбомная"), onClick: () => { save({ ...ps, landscape: true }); } }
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
              label: "Задать по выделению",
              shortcut: `${cellToA1(sel.r1, sel.c1)}:${cellToA1(sel.r2, sel.c2)}`,
              onClick: () => { save({ ...ps, printArea: area }, "Печататься будет только выделенный диапазон"); }
            }
          ];
          if (ps.printArea) {
            items.push({
              label: "Убрать область печати",
              shortcut: formatArea(ps),
              onClick: () => { save({ ...ps, printArea: null }, "Печатается весь лист"); }
            });
          }
          break;
        }
        case "breaks": {
          const rb = ps.rowBreaks;
          const cbk = ps.colBreaks;
          items = [];
          if (act.r > 0 && !rb.includes(act.r)) {
            items.push({ label: `Разрыв страницы перед строкой ${String(act.r + 1)}`, onClick: () => {
              save({ ...ps, rowBreaks: [...rb, act.r] }, `Строка ${String(act.r + 1)} начнёт новую страницу`);
            } });
          }
          if (act.c > 0 && !cbk.includes(act.c)) {
            items.push({ label: `Разрыв страницы перед столбцом ${colToName(act.c)}`, onClick: () => {
              save({ ...ps, colBreaks: [...cbk, act.c] });
            } });
          }
          if (rb.includes(act.r) || cbk.includes(act.c)) {
            items.push({ label: "Удалить разрыв страницы здесь", onClick: () => {
              save({ ...ps, rowBreaks: rb.filter((x) => x !== act.r), colBreaks: cbk.filter((x) => x !== act.c) });
            } });
          }
          if (rb.length + cbk.length > 0) {
            items.push({ separator: true }, { label: "Сбросить все разрывы страниц", shortcut: String(rb.length + cbk.length), onClick: () => {
              save({ ...ps, rowBreaks: [], colBreaks: [] });
            } });
          }
          if (items.length === 0) {
            items.push({ label: "Встаньте на строку ниже первой, чтобы вставить разрыв" });
          }
          break;
        }
        case "fitWidth":
        case "fitHeight": {
          const key = cmd.menu;
          const curN = ps.fitToPage ? ps[key] : 0;
          items = [0, 1, 2, 3, 4, 5].map((n) => ({
            label: mark(curN === n, n === 0 ? "Автоматически" : `${String(n)} стр.`),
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
            label: mark(ps.fitToPage && ps.fitWidth === 1 && ps.fitHeight === 1, "Вписать лист на одну страницу"),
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

  private printSheetWithOptions(opts: {
    landscape: boolean;
    fitToPageWidth: boolean;
    showGridlines: boolean;
    repeatHeaderRow: boolean;
  }): void {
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
    msg.textContent = "Обнаружен файл автосохранения от предыдущей сессии.";
    const recBtn = this.btn("Восстановить", "Восстановить несохранённую книгу", () => {
      this.recoveryBanner.style.display = "none";
      void this.api.RecoverSnapshot(snapshotPath).then((r) => { this.afterMutation(r); });
    });
    const discBtn = this.btn("Отклонить", "Удалить файл автосохранения", () => {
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
  }

  private async refreshCharts(): Promise<void> {
    if (!this.meta.activeSheetId) return;
    const sid = this.meta.activeSheetId;
    const [list, objs, ps] = await Promise.all([
      this.api.GetCharts(sid),
      this.api.GetSheetObjects(sid),
      this.api.GetPageSetup(sid)
    ]);
    if (sid !== this.meta.activeSheetId) return; // the user switched sheets meanwhile
    this.ribbon.syncPageSetup(ps);
    this.charts.renderCharts(Array.isArray(list) ? list : []);
    this.objects.render({
      shapes: Array.isArray(objs.shapes) ? objs.shapes : [],
      slicers: Array.isArray(objs.slicers) ? objs.slicers : []
    });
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
        title: title || (s.c2 - s.c1 === 1 && header && !header.startsWith("=") ? header : "Диаграмма"),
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
            this.showToast("Не нашёл, что сводить: выделите таблицу с заголовками, где есть текстовый и числовой столбец");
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
                this.showToast(header || footer ? "Колонтитулы сохранены — видны при печати (Cmd/Ctrl+P)" : "Колонтитулы убраны");
              })
              .catch((err: unknown) => { this.showToast(String(err)); });
          });
          return;
        }
        case "symbol":
          openSymbolModal((sym) => { void this.insertSymbol(sym); });
          return;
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
      text: kind === "textbox" ? "Текст" : "",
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

  private syncMeta(meta: WorkbookMeta): void {
    this.meta = meta;
    this.grid.setDefaultFont(meta.defaultFontFamily, meta.defaultFontSize);
    this.ribbon.syncMeta(meta);
    this.statusMode.textContent = meta.autoRecalc ? "Готово" : "Ручной пересчёт (F9)";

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
          title: "Переименовать лист",
          label: "Новое имя листа (формулы обновятся автоматически):",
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
                label: "Обновить сводную таблицу",
                onClick: () => {
                  void this.api.RefreshPivot(tab.id).then((r) => { this.afterMutation(r); });
                }
              }, { separator: true }]
            : []),
          {
            label: "Дублировать лист",
            onClick: () => {
              void this.api.DuplicateSheet(tab.id).then((r) => { this.afterMutation(r); });
            }
          },
          {
            label: "Переименовать...",
            onClick: promptRename
          },
          {
            label: "Сдвинуть влево",
            onClick: () => { void this.api.MoveSheet(tab.id, -1).then((r) => { this.afterMutation(r); }); }
          },
          {
            label: "Сдвинуть вправо",
            onClick: () => { void this.api.MoveSheet(tab.id, 1).then((r) => { this.afterMutation(r); }); }
          },
          { separator: true },
          {
            label: "Скрыть лист",
            onClick: () => {
              void this.api
                .SetSheetHidden(tab.id, true)
                .then((r) => { this.afterMutation(r); })
                .catch((err: unknown) => { this.showToast(String(err)); });
            }
          },
          ...hiddenTabs.map((ht) => ({
            label: `Показать лист «${ht.name}»`,
            onClick: () => {
              void this.api.SetSheetHidden(ht.id, false).then((r) => { this.afterMutation(r); });
            }
          })),
          { separator: true },
          {
            label: "Цвет ярлычка: Зелёный",
            onClick: () => { void this.api.SetSheetTabColor(tab.id, "#217346").then((r) => { this.afterMutation(r); }); }
          },
          {
            label: "Цвет ярлычка: Синий",
            onClick: () => { void this.api.SetSheetTabColor(tab.id, "#2563eb").then((r) => { this.afterMutation(r); }); }
          },
          {
            label: "Без цвета",
            onClick: () => { void this.api.SetSheetTabColor(tab.id, "").then((r) => { this.afterMutation(r); }); }
          },
          { separator: true },
          {
            label: "Удалить лист",
            danger: true,
            onClick: () => {
              void this.api
                .DeleteSheet(tab.id)
                .then((r) => { this.afterMutation(r); })
                .catch((err: unknown) => { this.showToast(String(err)); });
            }
          }
        ]);
      });
      this.tabStrip.appendChild(el);
    }
  }

  private renderStats(s: SelectionStats): void {
    if (s.numCount > 0) {
      const fmt = (n: number): string =>
        n.toLocaleString("ru-RU", { minimumFractionDigits: 0, maximumFractionDigits: 2 });
      this.statusStats.textContent =
        `Среднее: ${fmt(s.average)}    Количество: ${String(s.count)}    Сумма: ${fmt(s.sum)}`;
    } else if (s.count > 0) {
      this.statusStats.textContent = `Количество: ${String(s.count)}`;
    } else {
      this.statusStats.textContent = "";
    }
  }

  private patchStyle(patch: StylePatch): void {
    const s = this.grid.getActiveSelection();
    void this.api
      .ApplyStylePatch(this.meta.activeSheetId, s.r1, s.c1, s.r2, s.c2, patch)
      .then((r) => { this.afterMutation(r); });
  }

  private adjustDecimals(delta: number): void {
    const s = this.grid.getActiveSelection();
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

  private async confirmDiscardUnsaved(actionDesc: string): Promise<boolean> {
    if (!this.meta.dirty) return true;
    const choice = await openUnsavedChangesModal(actionDesc);
    if (choice === "cancel") return false;
    if (choice === "save") {
      await this.saveFile(false);
      return !this.meta.dirty;
    }
    return true;
  }

  private async newWorkbook(): Promise<void> {
    if (!(await this.confirmDiscardUnsaved("Создать новую книгу"))) return;
    try {
      const resp = await this.api.NewWorkbook();
      this.afterMutation(resp);
    } catch (err) {
      this.showToast(String(err));
    }
  }

  /** Opens a file from the recent list. */
  private async openPath(path: string): Promise<void> {
    if (!(await this.confirmDiscardUnsaved("Открыть другой файл"))) return;
    try {
      this.afterMutation(await this.api.OpenFile(path));
    } catch (err) {
      this.showToast(String(err));
    }
  }

  private async openFile(): Promise<void> {
    if (!(await this.confirmDiscardUnsaved("Открыть другой файл"))) return;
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
    const show = this.findBar.style.display === "none";
    this.findBar.style.display = show ? "flex" : "none";
    if (show) this.findInput.focus();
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
      this.statusMode.textContent = this.meta.autoRecalc ? "Готово" : "Ручной пересчёт (F9)";
      return;
    }
    const clamped = Math.max(0, Math.min(100, Math.round(percent)));
    this.loadingTitle.textContent = title || "Загрузка...";
    this.loadingDetail.textContent = detail;
    this.loadingBarFill.style.width = `${String(clamped)}%`;
    this.loadingPct.textContent = `${String(clamped)}%`;
    this.loadingOverlay.style.display = "flex";
    this.statusMode.textContent = detail ? `${detail} (${String(clamped)}%)` : `${title} (${String(clamped)}%)`;
  }

  private updateAutocomplete(val: string): void {
    const m = this.settings?.formulaAutocomplete === false ? null : /=([A-Za-zА-Яа-яЁё.]+)$/.exec(val);
    if (!m || !m[1]) {
      this.acList.style.display = "none";
      return;
    }
    const prefix = m[1].toUpperCase();
    const matches = this.functionNames.filter((fn) => fn.startsWith(prefix)).slice(0, 8);
    if (matches.length === 0) {
      this.acList.style.display = "none";
      return;
    }
    this.acList.innerHTML = "";
    for (const fn of matches) {
      const item = document.createElement("div");
      item.className = "og-ac-item";
      item.textContent = `${fn}()`;
      item.addEventListener("mousedown", (e) => {
        e.preventDefault();
        this.formulaInput.value = val.slice(0, val.length - prefix.length) + fn + "(";
        this.acList.style.display = "none";
        this.formulaInput.focus();
        this.updateFormulaHint(this.formulaInput.value, this.formulaInput.value.length);
      });
      this.acList.appendChild(item);
    }
    this.acList.style.display = "block";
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
