import type { CFDialogKind } from "./ExcelDialogs";
import type { AboutInfo, CellStyle, ChartType, PageSetup, ShapeKind, StylePatch, WorkbookMeta } from "../bridge/types";
import { CHART_FAMILIES, WORDART, chartThumbSVG, openGallery, wordArtThumb, type WordArtPreset } from "./InsertGallery";
import { SHAPE_GALLERY, shapeThumbSVG } from "./ShapeGeometry";
import { openBordersPopup, openColorPalettePopup } from "./ColorPickerPopup";
import { ContextMenu, type ContextMenuItem } from "./ContextMenu";
import { DEFAULT_OFFICE_FONTS, ensureSelectHasOption, EXCEL_FONT_SIZES } from "./fonts";
import { Icons } from "./Icons";
import { FORMULA_CATEGORIES } from "./FormulaCatalog";
import type { SidePanelKind } from "./SidePanels";

export type BackstagePage = "info" | "settings" | "versions";

export interface RibbonCommand {
  label: string;
  where: string;
  run(): void;
}

export type RibbonTabId = "home" | "insert" | "pageLayout" | "formulas" | "data" | "review" | "view";

/** Commands behind the dropdown menus of the Home tab. */
export type HomeCommand =
  | { kind: "paste"; mode: "formulas" | "values" | "formats" | "colwidths" | "transpose" | "dialog" | "add" | "subtract" | "multiply" | "divide" | "skipblanks" }
  | { kind: "merge"; mode: "center" | "merge" | "across" | "unmerge" }
  | { kind: "cellStyle"; name: string }
  | { kind: "insert"; what: "cellsDown" | "cellsRight" | "rows" | "cols" | "sheet" }
  | { kind: "delete"; what: "cellsUp" | "cellsLeft" | "rows" | "cols" | "sheet" }
  | { kind: "format"; action: "autofitRow" | "autofitCol" | "rowHeight" | "colWidth" | "hideRows" | "hideCols" | "showRows" | "showCols" | "renameSheet" | "tabColor" | "protect" | "unprotect" | "lockCells" | "unlockCells" }
  | { kind: "autoSum"; fn: "SUM" | "AVERAGE" | "COUNT" | "MAX" | "MIN" }
  | { kind: "fill"; dir: "down" | "right" | "up" | "left" }
  | { kind: "fillSeries" }
  | { kind: "clear"; mode: "all" | "formats" | "contents" | "comments" | "links" }
  | { kind: "goTo" }
  | { kind: "selectSpecial"; what: string };

/** Commands behind the Insert tab. Menus filled from the backend get the button as anchor. */
export type InsertCommand =
  | { kind: "recommendedPivots"; anchor: HTMLElement }
  | { kind: "pivotChart"; anchor: HTMLElement }
  | { kind: "recommendedCharts"; anchor: HTMLElement }
  | { kind: "allCharts" }
  | { kind: "chart"; type: ChartType }
  | { kind: "shape"; shape: ShapeKind }
  | { kind: "wordart"; preset: WordArtPreset }
  | { kind: "slicer" }
  | { kind: "timeline" }
  | { kind: "headerFooter" }
  | { kind: "symbol" }
  | { kind: "smartart" }
  | { kind: "screenshot-region" }
  | { kind: "screenshot-window" }
  | { kind: "equation" }
  | { kind: "object" };

/** Commands behind the Page Layout tab. Menus are built by the shell from the sheet's page setup. */
export type PageLayoutMenu =
  | "themes"
  | "background"
  | "margins"
  | "orientation"
  | "size"
  | "printArea"
  | "breaks"
  | "fitWidth"
  | "fitHeight"
  | "scale"
  | "arrangeFront"
  | "arrangeBack"
  | "arrangeAlign"
  | "arrangeGroup";
export type PageLayoutCommand =
  | { kind: "menu"; menu: PageLayoutMenu; anchor: HTMLElement }
  | { kind: "printTitles" }
  | { kind: "pageSetup" }
  | { kind: "toggle"; what: "printGridlines" | "printHeadings" }
  | { kind: "preview" };

export interface RibbonActions {
  onNew(): void;
  onOpen(): void;
  onSave(): void;
  onSaveAs(): void;
  onPrint(): void;
  /** Fills the File page's main area with the settings form. */
  onSettings(host: HTMLElement): void;
  onVersions(host: HTMLElement): void;
  onNewWindow(): void;
  onCheckUpdates(): void;
  onReportFileIssue(): void;
  onOpenRepo(): void;
  /** Called when the File page opens, to fill its main area. */
  onBackstageShow(host: HTMLElement): void;
  onUndo(): void;
  onRedo(): void;
  onCut(): void;
  onCopy(): void;
  onPaste(): void;
  onPasteValues(): void;
  onFormatPainter(): void;
  onStylePatch(patch: StylePatch): void;
  onBorderMode(mode: string): void;
  onOpenFormatCells(): void;
  onOpenMultiSort(): void;
  onAdjustDecimals(delta: number): void;
  onClearFormatting(): void;
  onToggleMerge(): void;
  onHomeCommand(cmd: HomeCommand): void;
  onInsertRow(): void;
  onDeleteRow(): void;
  onAutoSum(): void;
  onFillDown(): void;
  onSort(desc: boolean): void;
  onToggleFilter(): void;
  onClearFilter(): void;
  onToggleFind(): void;
  onCreateTable(): void;
  onCreatePivot(): void;
  onCFRuleDialog(kind: CFDialogKind): void;
  onCFQuick(kind: "above_avg" | "below_avg" | "data_bar" | "color_scale" | "icon_set", variant?: string): void;
  onCFClearAll(): void;
  onCFClearSelected(): void;
  onCFManage(): void;
  onDataValidation(): void;
  onRemoveDuplicates(): void;
  onTextToColumns(): void;
  onGoalSeek(): void;
  onInsertChart(type: ChartType): void;
  onInsertCommand(cmd: InsertCommand): void;
  onPageLayoutCommand(cmd: PageLayoutCommand): void;
  onSubtotals(): void;
  onFlashFill(): void;
  onAdvancedFilter(): void;
  onConsolidate(): void;
  onDataTable(): void;
  onScenarios(): void;
  onForecastSheet(): void;
  onSolver(): void;
  onImportCSV(): void;
  onImport1CBank(): void;
  on1CReport(): void;
  onImportData(): void;
  onImportURL(): void;
  onImportParquet(): void;
  onOpenBigData(): void;
  onCreateDashboard(): void;
  onAddKPICard(): void;
  onProfileColumn(): void;
  onFixTypes(): void;
  onRegexSplit(): void;
  onDescriptiveStats(): void;
  onRegression(): void;
  onReconcileSheets(): void;
  onInsertImage(): void;
  onInsertSparkline(type: "line" | "column" | "winloss"): void;
  onInsertHyperlink(): void;
  onEditComment(): void;
  onInsertFormulaTemplate(tpl: string): void;
  onOpenInsertFunction(): void;
  onCreateNamesFromSelection(): void;
  onOpenUseInFormula(anchor: HTMLElement): void;
  onEvaluateFormula(): void;
  onToggleShowFormulas(): boolean;
  onToggleGridlines(): boolean;
  onToggleHeaders(): boolean;
  onToggleFormulaBar(): boolean;
  onToggleStatusBar(): boolean;
  onSetPageBreakMode(on: boolean): void;
  onToggleTrace(): boolean;
  onTraceMode(mode: "precedents" | "dependents" | "off"): void;
  onRecalcNow(): void;
  onToggleAutoRecalc(): void;
  onGroupRows(): void;
  onGroupCols(): void;
  onProtectSheet(protect: boolean): void;
  onUnlockSelection(): void;
  onToggleProtectWorkbook(): void;
  onSpellcheck(): void;
  onWorkbookStats(): void;
  onNavigateComment(delta: -1 | 1): void;
  onToggleShowAllComments(): boolean;
  onDeleteAllComments(): void;
  onFreezeAtActive(): void;
  onFreezeTopRow(): void;
  onFreezeFirstCol(): void;
  onUnfreeze(): void;
  onToggleSplitWindow(): boolean;
  onZoomDelta(delta: number): void;
  onZoomReset(): void;
  onZoomToSelection(): void;
  onOpenPanel(kind: SidePanelKind): void;
  onOpenCellStylesGallery(anchor: HTMLElement): void;
}

const WAVE13_SVG = (body: string): string =>
  `<svg xmlns="http://www.w3.org/2000/svg" width="22" height="22" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">${body}</svg>`;

const WAVE13_ICONS = {
  queriesLg: WAVE13_SVG(`<path d="M3 5h14l-4.5 5v5l-5-2v-3L3 5z" fill="var(--og-accent-soft)" stroke="var(--og-accent)"/><path d="M12.5 14h4.5M12.5 16.5h3.5" stroke="#475569"/>`),
  parquetLg: WAVE13_SVG(`<rect x="3" y="3.5" width="14" height="13" rx="1.5" stroke="#475569"/><path d="M7.5 3.5v13M12.5 3.5v13" stroke="var(--og-accent)"/><path d="M3 7.5h14" stroke="#94a3b8"/>`),
  databaseLg: WAVE13_SVG(`<ellipse cx="10" cy="5.5" rx="6" ry="2.5" fill="var(--og-accent-soft)" stroke="var(--og-accent)"/><path d="M4 5.5v9c0 1.4 2.7 2.5 6 2.5s6-1.1 6-2.5v-9" stroke="#475569"/><path d="M4 10c0 1.4 2.7 2.5 6 2.5s6-1.1 6-2.5" stroke="#475569"/>`),
  bigDataLg: WAVE13_SVG(`<rect x="2.5" y="3" width="15" height="14" rx="1.5" stroke="#475569"/><path d="M2.5 7.5h15M7.5 7.5v9.5" stroke="#94a3b8"/><path d="M10.5 11.5h4.5M10.5 14h3" stroke="var(--og-accent)" stroke-width="1.6"/>`),
  dashboardLg: WAVE13_SVG(`<rect x="2.5" y="3" width="6.5" height="6" rx="1" fill="var(--og-accent-soft)" stroke="var(--og-accent)"/><rect x="11" y="3" width="6.5" height="6" rx="1" stroke="#475569"/><rect x="2.5" y="11" width="15" height="6" rx="1" stroke="#475569"/><path d="M4.5 15l3-2 2.5 1.2 4-2.5" stroke="var(--og-accent)"/>`),
  kpiCardLg: WAVE13_SVG(`<rect x="2.5" y="4" width="15" height="12" rx="1.5" stroke="#475569"/><path d="M5 8h4M5 11.5l2.5-2 2.5 1.5 3.5-3 1.5 1.2" stroke="var(--og-accent)" stroke-width="1.6"/>`)
};

export class ExcelRibbon {
  readonly element: HTMLDivElement;
  private readonly actions: RibbonActions;
  private activeTab: RibbonTabId = "home";
  private collapsed = false;
  private showGridlines = true;
  private showHeaders = true;
  private showFormulaBar = true;
  private showStatusBar = true;
  private pageBreakMode = false;
  private splitWindow = false;
  private showAllComments = false;
  private protectBookBtn: HTMLButtonElement | null = null;
  private gridlinesBtn: HTMLButtonElement | null = null;
  private formulaBarBtn: HTMLButtonElement | null = null;
  private statusBarBtn: HTMLButtonElement | null = null;
  private normalViewBtn: HTMLButtonElement | null = null;
  private pageBreakBtn: HTMLButtonElement | null = null;
  private splitBtn: HTMLButtonElement | null = null;
  private activeStyle: CellStyle = {};
  private meta: WorkbookMeta | null = null;
  private fontFamilies: string[] = [...DEFAULT_OFFICE_FONTS];
  private readonly dropMenu = new ContextMenu();

  private readonly fileTitleEl: HTMLSpanElement;
  private readonly saveStatusEl: HTMLSpanElement;
  private readonly undoBtn: HTMLButtonElement;
  private readonly redoBtn: HTMLButtonElement;
  private readonly tabButtons = new Map<RibbonTabId, HTMLButtonElement>();
  private readonly bodyWrapEl: HTMLDivElement;
  private readonly contentEl: HTMLDivElement;
  private readonly scrollLeftBtn: HTMLButtonElement;
  private readonly scrollRightBtn: HTMLButtonElement;
  private readonly collapseBtn: HTMLButtonElement;
  private readonly backstageEl: HTMLDivElement;
  private aboutLine: HTMLDivElement | null = null;
  private backstageContent!: HTMLDivElement;
  private readonly backstagePageBtns = new Map<BackstagePage, HTMLButtonElement>();

  // Dynamic style-synced controls on Home tab
  private fontFamilySel: HTMLSelectElement | null = null;
  private fontSizeSel: HTMLSelectElement | null = null;
  private numFmtSel: HTMLSelectElement | null = null;
  private boldBtn: HTMLButtonElement | null = null;
  private italicBtn: HTMLButtonElement | null = null;
  private underBtn: HTMLButtonElement | null = null;
  private strikeBtn: HTMLButtonElement | null = null;
  private wrapBtn: HTMLButtonElement | null = null;
  private alignBtns: Partial<Record<string, HTMLButtonElement>> = {};
  private showFormulasBtn: HTMLButtonElement | null = null;
  private autoRecalcBtn: HTMLButtonElement | null = null;
  private pageSetup: PageSetup | null = null;

  constructor(host: HTMLElement, actions: RibbonActions) {
    this.actions = actions;
    this.element = document.createElement("div");
    this.element.className = "og-ribbon-root";

    // 1. Excel Green Header Bar (Quick Access + Document Title + Theme)
    const topBar = document.createElement("div");
    topBar.className = "og-titlebar";

    const qat = document.createElement("div");
    qat.className = "og-qat";

    const qatSave = this.iconBtn(Icons.save, "Save (Cmd/Ctrl+S)", () => { this.actions.onSave(); }, "og-qat-btn");
    this.undoBtn = this.iconBtn(Icons.undo, "Undo (Cmd/Ctrl+Z)", () => { this.actions.onUndo(); }, "og-qat-btn");
    this.redoBtn = this.iconBtn(Icons.redo, "Redo (Cmd/Ctrl+Y)", () => { this.actions.onRedo(); }, "og-qat-btn");
    const qatPrint = this.iconBtn(Icons.print, "Print / PDF (Cmd/Ctrl+P)", () => { this.actions.onPrint(); }, "og-qat-btn");
    qat.append(qatSave, this.undoBtn, this.redoBtn, qatPrint);

    const docCenter = document.createElement("div");
    docCenter.className = "og-doc-center";
    this.fileTitleEl = document.createElement("span");
    this.fileTitleEl.className = "og-doc-title";
    this.fileTitleEl.textContent = "Book1.xlsx — OpenGrid";
    this.saveStatusEl = document.createElement("span");
    this.saveStatusEl.className = "og-save-pill";
    this.saveStatusEl.textContent = "Saved";
    docCenter.append(this.fileTitleEl, this.saveStatusEl);

    const rightBox = document.createElement("div");
    rightBox.className = "og-titlebar-right";

    topBar.append(qat, docCenter, rightBox);

    // 2. Ribbon Tabs Strip
    const tabBar = document.createElement("div");
    tabBar.className = "og-ribbon-tabs";

    const fileBtn = document.createElement("button");
    fileBtn.type = "button";
    fileBtn.className = "og-ribbon-file-btn";
    fileBtn.textContent = "File";
    fileBtn.addEventListener("click", () => { this.toggleBackstage(true); });
    tabBar.appendChild(fileBtn);

    const tabs: Array<[RibbonTabId, string]> = [
      ["home", "Home"],
      ["insert", "Insert"],
      ["pageLayout", "Page Layout"],
      ["formulas", "Formulas"],
      ["data", "Data"],
      ["review", "Review"],
      ["view", "View"]
    ];
    for (const [id, label] of tabs) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "og-ribbon-tab";
      btn.textContent = label;
      btn.addEventListener("click", () => {
        if (this.collapsed) {
          this.collapsed = false;
          this.bodyWrapEl.style.display = "flex";
          this.collapseBtn.textContent = "⌃";
        }
        this.selectTab(id);
      });
      this.tabButtons.set(id, btn);
      tabBar.appendChild(btn);
    }

    const spacer = document.createElement("div");
    spacer.style.flex = "1";
    this.collapseBtn = document.createElement("button");
    this.collapseBtn.type = "button";
    this.collapseBtn.className = "og-ribbon-collapse";
    this.collapseBtn.title = "Collapse / expand ribbon";
    this.collapseBtn.textContent = "⌃";
    this.collapseBtn.addEventListener("click", () => {
      this.collapsed = !this.collapsed;
      this.bodyWrapEl.style.display = this.collapsed ? "none" : "flex";
      this.collapseBtn.textContent = this.collapsed ? "⌄" : "⌃";
      this.updateScrollButtons();
    });
    tabBar.append(spacer, this.collapseBtn);

    // 3. Ribbon Command Area
    this.bodyWrapEl = document.createElement("div");
    this.bodyWrapEl.className = "og-ribbon-body-wrap";

    this.scrollLeftBtn = document.createElement("button");
    this.scrollLeftBtn.type = "button";
    this.scrollLeftBtn.className = "og-ribbon-scroll-btn left";
    this.scrollLeftBtn.textContent = "‹";
    this.scrollLeftBtn.title = "Scroll ribbon left";
    this.scrollLeftBtn.setAttribute("aria-label", "Scroll ribbon left");
    this.scrollLeftBtn.addEventListener("click", () => {
      if (typeof this.contentEl.scrollBy === "function") {
        this.contentEl.scrollBy({ left: -260, behavior: "smooth" });
      } else {
        this.contentEl.scrollLeft = Math.max(0, this.contentEl.scrollLeft - 260);
      }
    });

    this.scrollRightBtn = document.createElement("button");
    this.scrollRightBtn.type = "button";
    this.scrollRightBtn.className = "og-ribbon-scroll-btn right";
    this.scrollRightBtn.textContent = "›";
    this.scrollRightBtn.title = "Scroll ribbon right";
    this.scrollRightBtn.setAttribute("aria-label", "Scroll ribbon right");
    this.scrollRightBtn.addEventListener("click", () => {
      if (typeof this.contentEl.scrollBy === "function") {
        this.contentEl.scrollBy({ left: 260, behavior: "smooth" });
      } else {
        this.contentEl.scrollLeft += 260;
      }
    });

    this.contentEl = document.createElement("div");
    this.contentEl.className = "og-ribbon-body";
    // A plain mouse wheel scrolls the ribbon sideways when it does not fit.
    this.contentEl.addEventListener("wheel", (e) => {
      const el = this.contentEl;
      if (el.scrollWidth <= el.clientWidth || Math.abs(e.deltaX) > Math.abs(e.deltaY)) return;
      el.scrollLeft += e.deltaY;
      e.preventDefault();
    }, { passive: false });
    this.contentEl.addEventListener("scroll", () => { this.updateScrollButtons(); });
    window.addEventListener("resize", () => { this.updateScrollButtons(); });
    if (typeof ResizeObserver !== "undefined") {
      new ResizeObserver(() => { this.updateScrollButtons(); }).observe(this.contentEl);
    }

    this.bodyWrapEl.append(this.scrollLeftBtn, this.contentEl, this.scrollRightBtn);
    this.element.append(topBar, tabBar, this.bodyWrapEl);

    // 4. File Backstage Overlay
    this.backstageEl = this.buildBackstage();
    host.appendChild(this.backstageEl);

    this.selectTab("home");
  }

  /** Every ribbon button as a searchable command (for the command palette). */
  listCommands(): RibbonCommand[] {
    const names: Record<RibbonTabId, string> = {
      home: "Home", insert: "Insert", pageLayout: "Page Layout", formulas: "Formulas",
      data: "Data", review: "Review", view: "View"
    };
    const keep = this.activeTab;
    const out: RibbonCommand[] = [];
    for (const tab of this.tabButtons.keys()) {
      this.selectTab(tab);
      const buttons = Array.from(this.contentEl.querySelectorAll("button"));
      buttons.forEach((b, index) => {
        const text = b.textContent.replace(/\s+/g, " ").trim();
        const title = b.title.trim();
        let label = title || text;
        if (!label || label.length < 2 || /^[▾⌃⌄]$/.test(label)) return;
        if (text && title && !title.toLowerCase().includes(text.toLowerCase()) && text.length > 2) {
          label = `${text} — ${title}`;
        }
        const group = b.closest(".og-rb-group")?.querySelector(".og-rb-group-label")?.textContent ?? "";
        out.push({
          label,
          where: group ? `${names[tab]} › ${group}` : names[tab],
          run: () => {
            this.selectTab(tab);
            this.contentEl.querySelectorAll("button")[index]?.click();
          }
        });
      });
    }
    this.selectTab(keep);
    return out;
  }

  syncMeta(meta: WorkbookMeta): void {
    this.meta = meta;
    this.fileTitleEl.textContent = `${meta.fileName} — OpenGrid`;
    this.saveStatusEl.textContent = meta.dirty ? "Unsaved" : "Saved";
    this.saveStatusEl.classList.toggle("dirty", meta.dirty);
    this.undoBtn.disabled = !meta.canUndo;
    this.undoBtn.title = meta.canUndo ? `Undo: ${meta.undoLabel}` : "Nothing to undo";
    this.redoBtn.disabled = !meta.canRedo;
    this.redoBtn.title = meta.canRedo ? `Redo: ${meta.redoLabel}` : "Nothing to redo";
    if (this.autoRecalcBtn) {
      this.autoRecalcBtn.classList.toggle("active", meta.autoRecalc);
    }
    if (this.protectBookBtn) {
      this.protectBookBtn.classList.toggle("active", Boolean(meta.workbookProtected));
    }
  }

  setFontFamilies(fonts: string[]): void {
    if (fonts.length > 0) {
      this.fontFamilies = fonts;
      if (this.activeTab === "home") {
        this.renderTabContent();
        this.syncStyle(this.activeStyle);
        if (this.meta) this.syncMeta(this.meta);
      }
    }
  }

  syncStyle(st: CellStyle): void {
    this.activeStyle = st;
    if (this.boldBtn) this.boldBtn.classList.toggle("active", Boolean(st.font?.bold));
    if (this.italicBtn) this.italicBtn.classList.toggle("active", Boolean(st.font?.italic));
    if (this.underBtn) this.underBtn.classList.toggle("active", Boolean(st.font?.underline || st.font?.underlineStyle));
    if (this.strikeBtn) this.strikeBtn.classList.toggle("active", Boolean(st.font?.strikethrough));
    if (this.wrapBtn) this.wrapBtn.classList.toggle("active", Boolean(st.align?.wrap));
    if (this.fontFamilySel) {
      const fam = st.font?.family || "Calibri";
      ensureSelectHasOption(this.fontFamilySel, fam);
      this.fontFamilySel.value = fam;
    }
    if (this.fontSizeSel) {
      const sz = st.font?.size ? String(Math.round(st.font.size)) : "11";
      ensureSelectHasOption(this.fontSizeSel, sz);
      this.fontSizeSel.value = sz;
    }
    if (this.numFmtSel) this.numFmtSel.value = st.numFmt || "General";

    const h = st.align?.h ?? 0;
    const v = st.align?.v ?? 0;
    this.alignBtns["h1"]?.classList.toggle("active", h === 1);
    this.alignBtns["h2"]?.classList.toggle("active", h === 2);
    this.alignBtns["h3"]?.classList.toggle("active", h === 3);
    this.alignBtns["v1"]?.classList.toggle("active", v === 1);
    this.alignBtns["v0"]?.classList.toggle("active", v === 0);
    this.alignBtns["v2"]?.classList.toggle("active", v === 2);
  }

  /** Keeps the Page Layout tab's labels and check boxes in step with the active sheet. */
  syncPageSetup(ps: PageSetup): void {
    this.pageSetup = ps;
    if (this.activeTab === "pageLayout") this.renderTabContent();
  }

  /** Shows the version, developer and project link at the bottom of the File menu. */
  setAbout(info: AboutInfo): void {
    if (!this.aboutLine) return;
    const name = document.createElement("div");
    name.className = "og-bs-dev-app";
    name.textContent = `${info.name} ${info.version}`;
    const dev = document.createElement("div");
    dev.className = "og-bs-dev-name";
    dev.textContent = `Developer: ${info.developer}`;
    const link = document.createElement("button");
    link.type = "button";
    link.className = "og-bs-dev-link";
    link.textContent = info.repoUrl.replace(/^https?:\/\//, "");
    link.title = "Open project page in browser";
    link.addEventListener("click", () => { this.actions.onOpenRepo(); });
    const upd = document.createElement("button");
    upd.type = "button";
    upd.className = "og-bs-dev-link";
    upd.textContent = "Check for Updates";
    upd.addEventListener("click", () => { this.actions.onCheckUpdates(); });
    const rep = document.createElement("button");
    rep.type = "button";
    rep.className = "og-bs-dev-link";
    rep.textContent = "Report File Issue";
    rep.title = "Send anonymous file structure details if this file opened incorrectly";
    rep.addEventListener("click", () => { this.actions.onReportFileIssue(); });
    this.aboutLine.replaceChildren(name, dev, link, upd, rep);
  }

  toggleBackstage(show: boolean): void {
    this.backstageEl.style.display = show ? "flex" : "none";
    if (show) this.showBackstagePage("info");
  }

  /** Opens a page of the File menu in the right part: workbook info or settings. */
  showBackstagePage(page: BackstagePage): void {
    for (const [id, btn] of this.backstagePageBtns) btn.classList.toggle("active", id === page);
    if (page === "settings") this.actions.onSettings(this.backstageContent);
    else if (page === "versions") this.actions.onVersions(this.backstageContent);
    else this.actions.onBackstageShow(this.backstageContent);
  }

  private selectTab(id: RibbonTabId): void {
    this.activeTab = id;
    for (const [tid, btn] of this.tabButtons) {
      btn.classList.toggle("active", tid === id);
    }
    this.renderTabContent();
    this.syncStyle(this.activeStyle);
    if (this.meta) this.syncMeta(this.meta);
    this.updateScrollButtons();
    if (typeof requestAnimationFrame === "function") {
      requestAnimationFrame(() => { this.updateScrollButtons(); });
    }
  }

  private updateScrollButtons(): void {
    const el = this.contentEl;
    const canLeft = !this.collapsed && el.scrollLeft > 1;
    const canRight = !this.collapsed && el.scrollLeft + el.clientWidth < el.scrollWidth - 1;
    this.scrollLeftBtn.style.display = canLeft ? "flex" : "none";
    this.scrollRightBtn.style.display = canRight ? "flex" : "none";
  }

  private renderTabContent(): void {
    this.contentEl.innerHTML = "";
    this.fontFamilySel = null;
    this.fontSizeSel = null;
    this.numFmtSel = null;
    this.boldBtn = null;
    this.italicBtn = null;
    this.underBtn = null;
    this.strikeBtn = null;
    this.wrapBtn = null;
    this.alignBtns = {};
    this.showFormulasBtn = null;
    this.autoRecalcBtn = null;
    this.protectBookBtn = null;

    switch (this.activeTab) {
      case "home":
        this.renderHomeTab();
        break;
      case "insert":
        this.renderInsertTab();
        break;
      case "pageLayout":
        this.renderPageLayoutTab();
        break;
      case "formulas":
        this.renderFormulasTab();
        break;
      case "data":
        this.renderDataTab();
        break;
      case "review":
        this.renderReviewTab();
        break;
      case "view":
        this.renderViewTab();
        break;
    }
  }

  private renderHomeTab(): void {
    // 1. Clipboard
    const clipContent = this.rowBox();
    const pasteBtn = this.largeBtn(Icons.pasteLg, "Paste ▾", "Paste from clipboard (menu: Paste Special)", () => {
      const p = (mode: Extract<HomeCommand, { kind: "paste" }>["mode"]) => () => { this.home({ kind: "paste", mode }); };
      this.openMenu(pasteBtn, [
        { label: "Paste", shortcut: "⌘V", onClick: () => { this.actions.onPaste(); } },
        { label: "Paste Special…", shortcut: "⌃⌥V", onClick: p("dialog") },
        { separator: true },
        { label: "Formulas", onClick: p("formulas") },
        { label: "Values", onClick: () => { this.actions.onPasteValues(); } },
        { label: "Formats", onClick: p("formats") },
        { label: "Column Widths", onClick: p("colwidths") },
        { label: "Transpose", onClick: p("transpose") },
        { separator: true },
        { label: "Add", onClick: p("add") },
        { label: "Subtract", onClick: p("subtract") },
        { label: "Multiply", onClick: p("multiply") },
        { label: "Divide", onClick: p("divide") },
        { label: "Skip Blanks", onClick: p("skipblanks") }
      ]);
    });
    clipContent.appendChild(pasteBtn);
    const clipStack = this.colStack();
    clipStack.append(
      this.smallLabeledBtn(Icons.cut, "Cut", () => { this.actions.onCut(); }),
      this.smallLabeledBtn(Icons.copy, "Copy", () => { this.actions.onCopy(); }),
      this.smallLabeledBtn(Icons.painter, "Format Painter", () => { this.actions.onFormatPainter(); })
    );
    clipContent.appendChild(clipStack);
    this.contentEl.appendChild(this.group("Clipboard", clipContent));

    // 2. Font
    const fontStack = this.colStack();
    const fontTop = this.rowBox();
    this.fontFamilySel = document.createElement("select");
    this.fontFamilySel.className = "og-rb-select og-rb-font";
    for (const f of this.fontFamilies) {
      const o = document.createElement("option");
      o.value = f;
      o.textContent = f;
      this.fontFamilySel.appendChild(o);
    }
    this.fontFamilySel.addEventListener("change", () => {
      if (this.fontFamilySel) this.actions.onStylePatch({ fontFamily: this.fontFamilySel.value });
    });

    this.fontSizeSel = document.createElement("select");
    this.fontSizeSel.className = "og-rb-select og-rb-size";
    for (const sz of EXCEL_FONT_SIZES) {
      const o = document.createElement("option");
      o.value = String(sz);
      o.textContent = String(sz);
      if (sz === 11) o.selected = true;
      this.fontSizeSel.appendChild(o);
    }
    this.fontSizeSel.addEventListener("change", () => {
      if (this.fontSizeSel) this.actions.onStylePatch({ fontSize: Number(this.fontSizeSel.value) });
    });
    const stepFont = (dir: 1 | -1): void => {
      const cur = this.activeStyle.font?.size ?? 11;
      const sizes = [...EXCEL_FONT_SIZES];
      const next = dir > 0 ? sizes.find((sz) => sz > cur) ?? cur : [...sizes].reverse().find((sz) => sz < cur) ?? cur;
      if (next !== cur) this.actions.onStylePatch({ fontSize: next });
    };
    const growBtn = this.miniTextBtn("A↑", "Increase Font Size", () => { stepFont(1); });
    const shrinkBtn = this.miniTextBtn("A↓", "Decrease Font Size", () => { stepFont(-1); });
    fontTop.append(this.fontFamilySel, this.fontSizeSel, growBtn, shrinkBtn);

    const fontBot = this.rowBox();
    this.boldBtn = this.miniTextBtn("B", "Bold", () => {
      this.actions.onStylePatch({ bold: !this.activeStyle.font?.bold });
    }, "font-weight:700");
    this.italicBtn = this.miniTextBtn("I", "Italic", () => {
      this.actions.onStylePatch({ italic: !this.activeStyle.font?.italic });
    }, "font-style:italic");
    this.underBtn = this.miniTextBtn("U", "Underline (Ctrl+U)", () => {
      const hasU = Boolean(this.activeStyle.font?.underline || this.activeStyle.font?.underlineStyle);
      this.actions.onStylePatch({ underline: !hasU, underlineStyle: hasU ? "" : "single" });
    }, "text-decoration:underline");
    const underMenuBtn = this.miniTextBtn("▾", "Underline Style (Double, Accounting)", () => {
      const setU = (u: "" | "single" | "double" | "singleAccounting" | "doubleAccounting") => () => {
        this.actions.onStylePatch({ underline: u !== "", underlineStyle: u });
      };
      this.openMenu(underMenuBtn, [
        { label: "Single", onClick: setU("single") },
        { label: "Double", onClick: setU("double") },
        { label: "Single Accounting", onClick: setU("singleAccounting") },
        { label: "Double Accounting", onClick: setU("doubleAccounting") },
        { separator: true },
        { label: "No Underline", onClick: setU("") }
      ]);
    }, "padding:0 3px;min-width:14px");
    this.strikeBtn = this.miniTextBtn("S", "Strikethrough", () => {
      this.actions.onStylePatch({ strikethrough: !this.activeStyle.font?.strikethrough });
    }, "text-decoration:line-through");
    const bordersBtn = this.iconBtn(Icons.borders, "Borders", () => {
      openBordersPopup(bordersBtn, (mode) => { this.actions.onBorderMode(mode); });
    });
    const fillSwatch = this.colorSwatch("Fill Color", "#fef08a", "fill", (c) => {
      this.actions.onStylePatch({ fillColor: c });
    });
    const textSwatch = this.colorSwatch("Font Color", "#c00000", "text", (c) => {
      this.actions.onStylePatch({ fontColor: c });
    });

    fontBot.append(this.boldBtn, this.italicBtn, this.underBtn, underMenuBtn, this.strikeBtn, this.miniSep(), bordersBtn, fillSwatch, textSwatch);
    fontStack.append(fontTop, fontBot);
    this.contentEl.appendChild(this.group("Font", fontStack));

    // 3. Alignment
    const alignWrap = this.rowBox();
    const alignGrid = this.colStack();
    const vRow = this.rowBox();
    this.alignBtns["v1"] = this.iconBtn(Icons.alignTop, "Top Align", () => { this.actions.onStylePatch({ vAlign: 1 }); });
    this.alignBtns["v0"] = this.iconBtn(Icons.alignMiddle, "Middle Align", () => { this.actions.onStylePatch({ vAlign: 0 }); });
    this.alignBtns["v2"] = this.iconBtn(Icons.alignBottom, "Bottom Align", () => { this.actions.onStylePatch({ vAlign: 2 }); });
    const rotBtn = this.iconBtn(Icons.rotate, "Orientation (0° / 45° / 90° / -45°)", () => {
      const cycle = [0, 45, 90, -45];
      const cur = this.activeStyle.align?.rot ?? 0;
      const next = cycle[(cycle.indexOf(cur) + 1) % cycle.length] ?? 0;
      this.actions.onStylePatch({ rotation: next });
    });
    vRow.append(this.alignBtns["v1"], this.alignBtns["v0"], this.alignBtns["v2"], this.miniSep(), rotBtn);

    const hRow = this.rowBox();
    this.alignBtns["h1"] = this.iconBtn(Icons.alignLeft, "Align Left", () => { this.actions.onStylePatch({ hAlign: 1 }); });
    this.alignBtns["h2"] = this.iconBtn(Icons.alignCenter, "Align Center", () => { this.actions.onStylePatch({ hAlign: 2 }); });
    this.alignBtns["h3"] = this.iconBtn(Icons.alignRight, "Align Right", () => { this.actions.onStylePatch({ hAlign: 3 }); });
    const decIndent = this.miniTextBtn("⇤", "Decrease Indent", () => {
      const cur = this.activeStyle.align?.indent ?? 0;
      this.actions.onStylePatch({ indent: Math.max(0, cur - 1) });
    });
    const incIndent = this.miniTextBtn("⇥", "Increase Indent", () => {
      const cur = this.activeStyle.align?.indent ?? 0;
      this.actions.onStylePatch({ indent: Math.min(10, cur + 1) });
    });
    hRow.append(this.alignBtns["h1"], this.alignBtns["h2"], this.alignBtns["h3"], this.miniSep(), decIndent, incIndent);
    alignGrid.append(vRow, hRow);

    const alignRight = this.colStack();
    this.wrapBtn = this.smallLabeledBtn(Icons.wrapText, "Wrap Text", () => {
      this.actions.onStylePatch({ wrapText: !this.activeStyle.align?.wrap });
    });
    const mergeBtn = this.smallLabeledBtn(Icons.merge, "Merge ▾", () => {
      const m = (mode: Extract<HomeCommand, { kind: "merge" }>["mode"]) => () => { this.home({ kind: "merge", mode }); };
      this.openMenu(mergeBtn, [
        { label: "Merge & Center", onClick: m("center") },
        { label: "Merge Across", onClick: m("across") },
        { label: "Merge Cells", onClick: m("merge") },
        { label: "Unmerge Cells", onClick: m("unmerge") }
      ]);
    });
    alignRight.append(this.wrapBtn, mergeBtn);

    alignWrap.append(alignGrid, alignRight);
    this.contentEl.appendChild(this.group("Alignment", alignWrap));

    // 4. Number
    const numStack = this.colStack();
    this.numFmtSel = document.createElement("select");
    this.numFmtSel.className = "og-rb-select og-rb-numfmt";
    const fmts: Array<[string, string]> = [
      ["General", "General"],
      ["#,##0.00", "Number (1,234.56)"],
      ["#,##0.00;[Red](#,##0.00);\"-\"", "Accounting [Red]"],
      ["$#,##0.00", "Currency ($)"],
      ["#,##0.00 ₽", "Currency (₽)"],
      ["0.0%", "Percent (%)"],
      ["0.00E+00", "Scientific (E+)"],
      ["dd.mm.yyyy", "Short Date"],
      ["mmmm d, yyyy", "Long Date"],
      ["h:mm:ss", "Time"],
      ["[h]:mm:ss", "Duration ([h]:mm:ss)"],
      ["# ?/?", "Fraction"],
      ["@", "Text"]
    ];
    for (const [code, lbl] of fmts) {
      const o = document.createElement("option");
      o.value = code;
      o.textContent = lbl;
      this.numFmtSel.appendChild(o);
    }
    this.numFmtSel.addEventListener("change", () => {
      if (this.numFmtSel) this.actions.onStylePatch({ numFmt: this.numFmtSel.value });
    });

    const numRow = this.rowBox();
    numRow.append(
      this.miniTextBtn("$", "Currency $", () => { this.actions.onStylePatch({ numFmt: "$#,##0.00" }); }),
      this.miniTextBtn("%", "Percent Style", () => { this.actions.onStylePatch({ numFmt: "0.0%" }); }),
      this.miniTextBtn("000", "Comma Style", () => { this.actions.onStylePatch({ numFmt: "#,##0.00" }); }),
      this.miniSep(),
      this.miniTextBtn(".00", "Increase Decimal", () => { this.actions.onAdjustDecimals(1); }),
      this.miniTextBtn(".0", "Decrease Decimal", () => { this.actions.onAdjustDecimals(-1); })
    );
    numStack.append(this.numFmtSel, numRow);
    this.contentEl.appendChild(this.group("Number", numStack));

    // 5. Styles
    const styleRow = this.rowBox();
    const cfBtn: HTMLButtonElement = this.largeBtn(Icons.condFmtLg, "Conditional\nFormatting ▾", "Highlight cells, top/bottom rules, data bars, color scales, icon sets", () => {
      const dlg = (kind: CFDialogKind) => () => { this.actions.onCFRuleDialog(kind); };
      const quick = (kind: "above_avg" | "below_avg" | "data_bar" | "color_scale" | "icon_set", variant?: string) => () => { this.actions.onCFQuick(kind, variant); };
      this.openMenu(cfBtn, [
        {
          label: "Highlight Cells Rules",
          children: [
            { label: "Greater Than…", onClick: dlg("greater") },
            { label: "Less Than…", onClick: dlg("less") },
            { label: "Between…", onClick: dlg("between") },
            { label: "Equal To…", onClick: dlg("equal") },
            { label: "Text that Contains…", onClick: dlg("contains") },
            { label: "A Date Occurring…", onClick: dlg("time_period") },
            { label: "Duplicate Values…", onClick: dlg("duplicates") }
          ]
        },
        {
          label: "Top/Bottom Rules",
          children: [
            { label: "Top 10 Items…", onClick: dlg("top_n") },
            { label: "Top 10%…", onClick: dlg("top_pct") },
            { label: "Bottom 10 Items…", onClick: dlg("bottom_n") },
            { label: "Bottom 10%…", onClick: dlg("bottom_pct") },
            { label: "Above Average", onClick: quick("above_avg") },
            { label: "Below Average", onClick: quick("below_avg") }
          ]
        },
        {
          label: "Data Bars",
          children: [
            { label: "Green Data Bar", onClick: quick("data_bar", "#63BE7B") },
            { label: "Blue Data Bar", onClick: quick("data_bar", "#638EC6") },
            { label: "Red Data Bar", onClick: quick("data_bar", "#FF555A") },
            { label: "Orange Data Bar", onClick: quick("data_bar", "#FFB628") }
          ]
        },
        {
          label: "Color Scales",
          children: [
            { label: "Green - Yellow - Red", onClick: quick("color_scale", "gyr") },
            { label: "Red - Yellow - Green", onClick: quick("color_scale", "ryg") },
            { label: "Blue - White - Red", onClick: quick("color_scale", "bwr") },
            { label: "Red - White - Blue", onClick: quick("color_scale", "rwb") },
            { label: "White - Green", onClick: quick("color_scale", "wg") },
            { label: "Green - White", onClick: quick("color_scale", "gw") }
          ]
        },
        { label: "Icon Sets", children: [{ label: "3 Arrows", onClick: quick("icon_set") }] },
        { separator: true },
        { label: "New Rule…", onClick: dlg("formula") },
        {
          label: "Clear Rules",
          children: [
            { label: "Clear Rules from Selected Cells", onClick: () => { this.actions.onCFClearSelected(); } },
            { label: "Clear Rules from Entire Sheet", onClick: () => { this.actions.onCFClearAll(); } }
          ]
        },
        { label: "Manage Rules…", onClick: () => { this.actions.onCFManage(); } }
      ]);
    });
    styleRow.append(
      cfBtn,
      this.largeBtn(Icons.tableLg, "Format as\nTable", "Format as a structured table", () => { this.actions.onCreateTable(); })
    );
    const stylesBtn = this.largeBtn(Icons.cellStylesLg, "Cell\nStyles ▾", "Live cell styles gallery", () => {
      this.actions.onOpenCellStylesGallery(stylesBtn);
    });
    styleRow.appendChild(stylesBtn);
    this.contentEl.appendChild(this.group("Styles", styleRow));

    // 6. Cells
    const cellStack = this.colStack();
    const insBtn = this.smallLabeledBtn(Icons.insertRow, "Insert ▾", () => {
      const ins = (what: Extract<HomeCommand, { kind: "insert" }>["what"]) => () => { this.home({ kind: "insert", what }); };
      this.openMenu(insBtn, [
        { label: "Shift Cells Down", onClick: ins("cellsDown") },
        { label: "Shift Cells Right", onClick: ins("cellsRight") },
        { separator: true },
        { label: "Sheet Rows", onClick: ins("rows") },
        { label: "Sheet Columns", onClick: ins("cols") },
        { label: "Sheet", onClick: ins("sheet") }
      ]);
    });
    const delBtn = this.smallLabeledBtn(Icons.deleteRow, "Delete ▾", () => {
      const del = (what: Extract<HomeCommand, { kind: "delete" }>["what"]) => () => { this.home({ kind: "delete", what }); };
      this.openMenu(delBtn, [
        { label: "Shift Cells Up", onClick: del("cellsUp") },
        { label: "Shift Cells Left", onClick: del("cellsLeft") },
        { separator: true },
        { label: "Sheet Rows", onClick: del("rows") },
        { label: "Sheet Columns", onClick: del("cols") },
        { label: "Sheet", danger: true, onClick: del("sheet") }
      ]);
    });
    const fmtBtn = this.smallLabeledBtn(Icons.toolsLg, "Format ▾", () => {
      const f = (action: Extract<HomeCommand, { kind: "format" }>["action"]) => () => { this.home({ kind: "format", action }); };
      this.openMenu(fmtBtn, [
        { label: "Row Height…", onClick: f("rowHeight") },
        { label: "AutoFit Row Height", onClick: f("autofitRow") },
        { label: "Column Width…", onClick: f("colWidth") },
        { label: "AutoFit Column Width", onClick: f("autofitCol") },
        { separator: true },
        { label: "Hide Rows", onClick: f("hideRows") },
        { label: "Hide Columns", onClick: f("hideCols") },
        { label: "Unhide Rows", onClick: f("showRows") },
        { label: "Unhide Columns", onClick: f("showCols") },
        { separator: true },
        { label: "Rename Sheet…", onClick: f("renameSheet") },
        { label: "Tab Color…", onClick: f("tabColor") },
        { separator: true },
        { label: "Protect Sheet", onClick: f("protect") },
        { label: "Unprotect Sheet", onClick: f("unprotect") },
        { label: "Lock Cells", onClick: f("lockCells") },
        { label: "Unlock Cells", onClick: f("unlockCells") },
        { separator: true },
        { label: "Format Cells…", shortcut: "⌘1", onClick: () => { this.actions.onOpenFormatCells(); } }
      ]);
    });
    cellStack.append(insBtn, delBtn, fmtBtn);
    this.contentEl.appendChild(this.group("Cells", cellStack));

    // 7. Editing
    const editRow = this.rowBox();
    const editStack = this.colStack();
    const sumBtn = this.smallLabeledBtn(Icons.autoSum, "AutoSum ▾", () => {
      const fn = (f: Extract<HomeCommand, { kind: "autoSum" }>["fn"]) => () => { this.home({ kind: "autoSum", fn: f }); };
      this.openMenu(sumBtn, [
        { label: "Sum", shortcut: "Alt+=", onClick: () => { this.actions.onAutoSum(); } },
        { label: "Average", onClick: fn("AVERAGE") },
        { label: "Count Numbers", onClick: fn("COUNT") },
        { label: "Max", onClick: fn("MAX") },
        { label: "Min", onClick: fn("MIN") }
      ]);
    });
    const fillBtn = this.smallLabeledBtn(Icons.fillDown, "Fill ▾", () => {
      const fl = (dir: Extract<HomeCommand, { kind: "fill" }>["dir"]) => () => { this.home({ kind: "fill", dir }); };
      this.openMenu(fillBtn, [
        { label: "Down", shortcut: "⌘D", onClick: () => { this.actions.onFillDown(); } },
        { label: "Right", shortcut: "⌘R", onClick: fl("right") },
        { label: "Up", onClick: fl("up") },
        { label: "Left", onClick: fl("left") },
        { separator: true },
        { label: "Series…", onClick: () => { this.home({ kind: "fillSeries" }); } }
      ]);
    });
    const clearBtn = this.smallLabeledBtn(Icons.clearFmt, "Clear ▾", () => {
      const cl = (mode: Extract<HomeCommand, { kind: "clear" }>["mode"]) => () => { this.home({ kind: "clear", mode }); };
      this.openMenu(clearBtn, [
        { label: "Clear All", onClick: cl("all") },
        { label: "Clear Formats", onClick: cl("formats") },
        { label: "Clear Contents", shortcut: "Del", onClick: cl("contents") },
        { label: "Clear Comments", onClick: cl("comments") },
        { label: "Clear Hyperlinks", onClick: cl("links") }
      ]);
    });
    editStack.append(sumBtn, fillBtn, clearBtn);

    const sortStack = this.colStack();
    sortStack.append(
      this.smallLabeledBtn(Icons.sortAsc, "Sort A→Z", () => { this.actions.onSort(false); }),
      this.smallLabeledBtn(Icons.sortDesc, "Sort Z→A", () => { this.actions.onSort(true); }),
      this.smallLabeledBtn(Icons.filter, "Filter", () => { this.actions.onToggleFilter(); })
    );
    const findBtn = this.largeBtn(Icons.findLg, "Find &\nSelect ▾", "Find, replace, go to, and select special cells", () => {
      const sp = (what: string) => () => { this.home({ kind: "selectSpecial", what }); };
      this.openMenu(findBtn, [
        { label: "Find & Replace…", shortcut: "⌘F", onClick: () => { this.actions.onToggleFind(); } },
        { label: "Go To…", shortcut: "⌘G", onClick: () => { this.home({ kind: "goTo" }); } },
        { separator: true },
        { label: "Blanks", onClick: sp("blanks") },
        { label: "Constants", onClick: sp("constants") },
        { label: "Formulas", onClick: sp("formulas") },
        { label: "Numbers", onClick: sp("numbers") },
        { label: "Text", onClick: sp("text") },
        { label: "Errors", onClick: sp("errors") },
        { label: "Comments", onClick: sp("comments") },
        { label: "Visible Cells Only", onClick: sp("visible") },
        { label: "Row Differences", onClick: sp("rowDiffs") },
        { label: "Column Differences", onClick: sp("colDiffs") },
        { label: "Conditional Formatting", onClick: sp("conditional") },
        { label: "Data Validation", onClick: sp("validation") }
      ]);
    });
    editRow.append(editStack, sortStack, findBtn);
    this.contentEl.appendChild(this.group("Editing", editRow));
  }

  private renderInsertTab(): void {
    const ins = (cmd: InsertCommand) => () => { this.actions.onInsertCommand(cmd); };

    const tblRow = this.rowBox();
    const recPivotBtn = this.largeBtn(Icons.pivotRecLg, "Recom-\nmended ▾", "Recommended PivotTables for the selected data", () => {
      this.actions.onInsertCommand({ kind: "recommendedPivots", anchor: recPivotBtn });
    });
    tblRow.append(
      this.largeBtn(Icons.pivotLg, "Pivot-\nTable", "Summarize data with a PivotTable", () => { this.actions.onCreatePivot(); }),
      recPivotBtn,
      this.largeBtn(Icons.tableLg, "Table", "Create a structured table", () => { this.actions.onCreateTable(); })
    );
    this.contentEl.appendChild(this.group("Tables", tblRow));

    const illRow = this.rowBox();
    const shapesBtn = this.largeBtn(Icons.shapesLg, "Shapes ▾", "Lines, rectangles, arrows, callouts, stars…", () => {
      openGallery(
        shapesBtn,
        SHAPE_GALLERY.map((sec) => ({
          title: sec.title,
          items: sec.items.map(([shape, label]) => ({ html: shapeThumbSVG(shape), label, onClick: ins({ kind: "shape", shape }) }))
        }))
      );
    });
    const screenshotBtn = this.largeBtn(Icons.imageLg, "Screen-\nshot ▾", "Capture screen region or window into sheet", () => {
      this.openMenu(screenshotBtn, [
        { label: "Capture Screen Region", onClick: ins({ kind: "screenshot-region" }) },
        { label: "Capture Window", onClick: ins({ kind: "screenshot-window" }) }
      ]);
    });
    illRow.append(
      this.largeBtn(Icons.imageLg, "Pictures", "Insert PNG / JPG / GIF image", () => { this.actions.onInsertImage(); }),
      shapesBtn,
      this.largeBtn(Icons.shapesLg, "SmartArt", "Insert editable diagram or hierarchy chart", ins({ kind: "smartart" })),
      screenshotBtn
    );
    this.contentEl.appendChild(this.group("Illustrations", illRow));

    const chRow = this.rowBox();
    const chart = (type: ChartType) => ins({ kind: "chart", type });
    const recChartBtn = this.largeBtn(Icons.chartRecLg, "Recom-\nmended ▾", "Suggest a chart for the selected data", () => {
      this.actions.onInsertCommand({ kind: "recommendedCharts", anchor: recChartBtn });
    });
    const chartGallery = (anchor: HTMLElement, families: typeof CHART_FAMILIES): void => {
      openGallery(
        anchor,
        families.map((f) => ({
          title: f.title,
          size: "lg" as const,
          items: f.types.map(([type, label]) => ({ html: chartThumbSVG(type), label, caption: label, onClick: chart(type) }))
        })),
        [{ label: "All Charts Preview…", onClick: ins({ kind: "allCharts" }) }]
      );
    };
    const fam = (i: number): typeof CHART_FAMILIES => CHART_FAMILIES.slice(i, i + 1);
    const colBtn = this.smallLabeledBtn(Icons.chartCol, "Column ▾", () => { chartGallery(colBtn, fam(0)); });
    const lineBtn = this.smallLabeledBtn(Icons.chartLine, "Line ▾", () => { chartGallery(lineBtn, fam(1)); });
    const pieBtn = this.smallLabeledBtn(Icons.chartPie, "Pie ▾", () => { chartGallery(pieBtn, fam(2)); });
    const chStack = this.colStack();
    chStack.append(colBtn, lineBtn, pieBtn);
    const pivotChartBtn = this.largeBtn(Icons.pivotChartLg, "Pivot-\nChart ▾", "PivotTable with chart on a new sheet", () => {
      this.actions.onInsertCommand({ kind: "pivotChart", anchor: pivotChartBtn });
    });
    chRow.append(recChartBtn, chStack, pivotChartBtn);
    this.contentEl.appendChild(this.group("Charts", chRow));

    const spRow = this.rowBox();
    const spStack = this.colStack();
    spStack.append(
      this.smallLabeledBtn(Icons.sparkLine, "Line", () => { this.actions.onInsertSparkline("line"); }),
      this.smallLabeledBtn(Icons.sparkColumn, "Column", () => { this.actions.onInsertSparkline("column"); }),
      this.smallLabeledBtn(Icons.sparkWinLoss, "Win/Loss", () => { this.actions.onInsertSparkline("winloss"); })
    );
    spRow.append(spStack);
    this.contentEl.appendChild(this.group("Sparklines", spRow));

    const fltRow = this.rowBox();
    fltRow.append(
      this.largeBtn(Icons.slicerLg, "Slicer", "Filter table values with clickable buttons", ins({ kind: "slicer" })),
      this.largeBtn(Icons.timelineLg, "Timeline", "Filter table by months, quarters, and years", ins({ kind: "timeline" }))
    );
    this.contentEl.appendChild(this.group("Filters", fltRow));

    const linkRow = this.rowBox();
    linkRow.append(
      this.largeBtn(Icons.linkLg, "Link", "Insert hyperlink (Cmd/Ctrl+K)", () => { this.actions.onInsertHyperlink(); }),
      this.largeBtn(Icons.commentLg, "New\nComment", "Open threaded comments panel (replies & resolve)", () => { this.actions.onOpenPanel("comments"); }),
      this.largeBtn(Icons.commentLg, "New\nNote", "Add or edit a legacy cell note", () => { this.actions.onEditComment(); })
    );
    this.contentEl.appendChild(this.group("Links & Comments", linkRow));

    const txtRow = this.rowBox();
    const artBtn = this.largeBtn(Icons.wordArtLg, "WordArt ▾", "Styled titles, badges, and stamps", () => {
      openGallery(artBtn, [
        {
          title: "WordArt",
          size: "lg",
          items: (Object.keys(WORDART) as WordArtPreset[]).map((preset) => ({
            html: wordArtThumb(preset),
            label: WORDART[preset].label,
            caption: WORDART[preset].label,
            onClick: ins({ kind: "wordart", preset })
          }))
        }
      ]);
    });
    txtRow.append(
      this.largeBtn(Icons.textBoxLg, "Text Box", "Floating text box over the sheet", ins({ kind: "shape", shape: "textbox" })),
      this.largeBtn(Icons.headerFooterLg, "Header &\nFooter", "Page header and footer for printing", ins({ kind: "headerFooter" })),
      artBtn,
      this.largeBtn(Icons.fileNew, "Object", "Embed a file or document inside the sheet", ins({ kind: "object" })),
      this.largeBtn(Icons.symbolLg, "Equation", "Insert formatted mathematical equation (m:oMath)", ins({ kind: "equation" })),
      this.largeBtn(Icons.symbolLg, "Symbol", "Insert symbol: ₽ € № ± ≈ × → ✓ …", ins({ kind: "symbol" }))
    );
    this.contentEl.appendChild(this.group("Text", txtRow));

    const dashRow = this.rowBox();
    dashRow.append(
      this.largeBtn(WAVE13_ICONS.dashboardLg, "Dashboard", "Create a new Dashboard sheet for KPI cards and charts", () => { this.actions.onCreateDashboard(); }),
      this.largeBtn(WAVE13_ICONS.kpiCardLg, "KPI Card", "Pin a live KPI card with value, delta, and sparkline", () => { this.actions.onAddKPICard(); })
    );
    this.contentEl.appendChild(this.group("Dashboard", dashRow));
  }

  private renderPageLayoutTab(): void {
    const pl = (cmd: PageLayoutCommand) => () => { this.actions.onPageLayoutCommand(cmd); };
    const menuBtn = (icon: string, label: string, title: string, menu: PageLayoutMenu): HTMLButtonElement => {
      const b = this.largeBtn(icon, label, title, () => {
        this.actions.onPageLayoutCommand({ kind: "menu", menu, anchor: b });
      });
      return b;
    };
    const ps = this.pageSetup;
    const themeRow = this.rowBox();
    themeRow.append(
      menuBtn(Icons.themeLg, "Themes ▾", "Workbook color palette and fonts (saved in .xlsx)", "themes"),
      menuBtn(Icons.backgroundLg, "Back-\nground ▾", "Tiled background image behind sheet cells", "background")
    );
    this.contentEl.appendChild(this.group("Themes", themeRow));

    const setupRow = this.rowBox();
    setupRow.append(
      menuBtn(Icons.marginsLg, "Margins ▾", "Normal, wide, narrow, or custom page margins", "margins"),
      menuBtn(Icons.orientationLg, "Orien-\ntation ▾", "Portrait or Landscape", "orientation"),
      menuBtn(Icons.paperSizeLg, "Size ▾", "Paper size: A4, A3, A5, Letter, Legal", "size"),
      menuBtn(Icons.printAreaLg, "Print\nArea ▾", "Print only the selected range", "printArea"),
      menuBtn(Icons.breaksLg, "Breaks ▾", "Start a new page at the active row or column", "breaks"),
      this.largeBtn(Icons.printTitlesLg, "Print\nTitles", "Rows and columns repeated on every printed page", pl({ kind: "printTitles" }))
    );
    this.contentEl.appendChild(this.group("Page Setup", setupRow));

    const pages = (n: number): string => (n === 0 ? "Auto" : n === 1 ? "1 page" : `${String(n)} pages`);
    const fitStack = this.colStack();
    const fitW = this.smallLabeledBtn(Icons.fitWidth, `Width: ${ps?.fitToPage ? pages(ps.fitWidth) : "Auto"} ▾`, () => {
      this.actions.onPageLayoutCommand({ kind: "menu", menu: "fitWidth", anchor: fitW });
    });
    const fitH = this.smallLabeledBtn(Icons.fitHeight, `Height: ${ps?.fitToPage ? pages(ps.fitHeight) : "Auto"} ▾`, () => {
      this.actions.onPageLayoutCommand({ kind: "menu", menu: "fitHeight", anchor: fitH });
    });
    const scaleLabel = ps?.fitToPage ? "Fit to page" : `${String(ps?.scale || 100)}%`;
    const scale = this.smallLabeledBtn(Icons.scalePct, `Scale: ${scaleLabel} ▾`, () => {
      this.actions.onPageLayoutCommand({ kind: "menu", menu: "scale", anchor: scale });
    });
    fitStack.append(fitW, fitH, scale);
    this.contentEl.appendChild(this.group("Scale to Fit", fitStack));

    const optStack = this.colStack();
    const check = (label: string, on: boolean, what: "printGridlines" | "printHeadings"): HTMLButtonElement => {
      const b = this.smallLabeledBtn(on ? Icons.checkOn : Icons.checkOff, label, pl({ kind: "toggle", what }));
      b.classList.toggle("active", on);
      b.title = on ? `${label}: printed` : `${label}: hidden on print`;
      return b;
    };
    optStack.append(
      check("Print Gridlines", ps?.custom ? ps.printGridlines : true, "printGridlines"),
      check("Print Headings", Boolean(ps?.printHeadings), "printHeadings")
    );
    this.contentEl.appendChild(this.group("Sheet Options", optStack));

    const prRow = this.rowBox();
    prRow.append(
      this.largeBtn(Icons.pageSetupLg, "Page\nSetup", "Margins in cm, centering, and scaling", pl({ kind: "pageSetup" })),
      this.largeBtn(Icons.previewLg, "Print\nPreview", "Print preview, print, and PDF export (Cmd/Ctrl+P)", pl({ kind: "preview" }))
    );
    this.contentEl.appendChild(this.group("Print", prRow));

    const arrRow = this.rowBox();
    arrRow.append(
      menuBtn(Icons.bringFrontLg, "Bring\nForward ▾", "Move selected shapes forward or to front", "arrangeFront"),
      menuBtn(Icons.sendBackLg, "Send\nBackward ▾", "Move selected shapes backward or to back", "arrangeBack"),
      menuBtn(Icons.alignObjLg, "Align ▾", "Align or distribute selected shapes (Ctrl+click)", "arrangeAlign"),
      menuBtn(Icons.groupObjLg, "Group ▾", "Group or ungroup selected shapes", "arrangeGroup")
    );
    this.contentEl.appendChild(this.group("Arrange", arrRow));
  }

  private renderFormulasTab(): void {
    const libRow = this.rowBox();
    libRow.append(
      this.largeBtn(Icons.fxLg, "Insert\nFunction", "Function Wizard with search and preview (fx)", () => { this.actions.onOpenInsertFunction(); }),
      this.largeBtn(Icons.autoSum, "Auto-\nSum", "Insert SUM (Alt+=)", () => { this.actions.onAutoSum(); })
    );

    // 8 category dropdown menus sourced from FORMULA_CATEGORIES (single source of truth).
    for (let i = 0; i < FORMULA_CATEGORIES.length; i += 3) {
      const stack = this.colStack();
      for (const cat of FORMULA_CATEGORIES.slice(i, i + 3)) {
        const btn = this.smallLabeledBtn(Icons.fxLg, `${cat.label} ▾`, () => {
          this.openMenu(
            btn,
            cat.items.map((item) => ({
              label: item.name,
              shortcut: item.desc.slice(0, 34),
              onClick: () => {
                this.actions.onInsertFormulaTemplate(`=${item.name}(`);
              }
            }))
          );
        });
        stack.appendChild(btn);
      }
      libRow.appendChild(stack);
    }
    this.contentEl.appendChild(this.group("Function Library", libRow));

    const nameRow = this.rowBox();
    nameRow.append(
      this.largeBtn(Icons.namesLg, "Name\nManager", "Defined names and constants", () => { this.actions.onOpenPanel("names"); })
    );
    const nameStack = this.colStack();
    const useNameBtn = this.smallLabeledBtn(Icons.namesLg, "Use in Formula ▾", () => {
      this.actions.onOpenUseInFormula(useNameBtn);
    });
    nameStack.append(
      useNameBtn,
      this.smallLabeledBtn(Icons.tableLg, "Create from Selection", () => { this.actions.onCreateNamesFromSelection(); })
    );
    nameRow.appendChild(nameStack);
    this.contentEl.appendChild(this.group("Defined Names", nameRow));

    const auditRow = this.rowBox();
    const traceStack = this.colStack();
    traceStack.append(
      this.smallLabeledBtn(Icons.traceLg, "Trace Precedents", () => { this.actions.onTraceMode("precedents"); }),
      this.smallLabeledBtn(Icons.traceLg, "Trace Dependents", () => { this.actions.onTraceMode("dependents"); }),
      this.smallLabeledBtn(Icons.traceLg, "Remove Arrows", () => { this.actions.onTraceMode("off"); })
    );
    this.showFormulasBtn = this.largeBtn(Icons.fxLg, "Show\nFormulas", "Display formulas instead of values (Ctrl+`)", () => {
      const on = this.actions.onToggleShowFormulas();
      this.showFormulasBtn?.classList.toggle("active", on);
    });
    const auditStack = this.colStack();
    auditStack.append(
      this.smallLabeledBtn(Icons.toolsLg, "Error Checking", () => { this.actions.onOpenPanel("errors"); }),
      this.smallLabeledBtn(Icons.fxLg, "Evaluate Formula", () => { this.actions.onEvaluateFormula(); }),
      this.smallLabeledBtn(Icons.traceLg, "Watch Window", () => { this.actions.onOpenPanel("watch"); })
    );
    auditRow.append(traceStack, this.showFormulasBtn, auditStack);
    this.contentEl.appendChild(this.group("Formula Auditing", auditRow));

    const calcRow = this.rowBox();
    calcRow.append(
      this.largeBtn(Icons.recalcLg, "Calculate\nNow (F9)", "Force full workbook recalculation", () => { this.actions.onRecalcNow(); })
    );
    this.autoRecalcBtn = this.largeBtn(Icons.toolsLg, "Calculation\nOptions ▾", "Automatic or Manual calculation", () => {
      const auto = this.meta?.autoRecalc ?? true;
      this.openMenu(this.autoRecalcBtn as HTMLElement, [
        { label: `${auto ? "✓ " : "   "}Automatic`, onClick: () => { if (!auto) this.actions.onToggleAutoRecalc(); } },
        { label: `${auto ? "   " : "✓ "}Manual`, onClick: () => { if (auto) this.actions.onToggleAutoRecalc(); } }
      ]);
    });
    calcRow.appendChild(this.autoRecalcBtn);
    this.contentEl.appendChild(this.group("Calculation", calcRow));
  }

  private renderDataTab(): void {
    const etlRow = this.rowBox();
    etlRow.append(
      this.largeBtn(WAVE13_ICONS.queriesLg, "Queries", "Power Query pipelines: filter, sort, join, group, unpivot, save & refresh", () => { this.actions.onOpenPanel("queries"); }),
      this.largeBtn(Icons.sqlLg, "SQL\nQuery", "Run SQL queries over workbook sheets", () => { this.actions.onOpenPanel("sql"); }),
      this.largeBtn(Icons.etlLg, "ETL /\nJoin", "Unpivot, merge sheets, diff", () => { this.actions.onOpenPanel("etl"); })
    );
    this.contentEl.appendChild(this.group("Transform (ETL)", etlRow));

    const accRow = this.rowBox();
    accRow.append(
      this.largeBtn(Icons.bank1CLg, "1C Bank\nStatement", "Import a 1CClientBankExchange bank statement (Windows-1251 / CP866 / UTF-8)", () => { this.actions.onImport1CBank(); }),
      this.largeBtn(Icons.templateLg, "1C Report\n→ Table", "Normalize a 1C report (.xls, .xlsx): find headers and totals, convert text numbers/dates into a flat table", () => { this.actions.on1CReport(); }),
      this.largeBtn(Icons.reconcileLg, "Reconcile\nTables", "Reconcile two tables by key column, document number, and fuzzy name match", () => { this.actions.onReconcileSheets(); })
    );
    this.contentEl.appendChild(this.group("1C & Reconcile", accRow));

    const sfRow = this.rowBox();
    const sortStack = this.colStack();
    sortStack.append(
      this.smallLabeledBtn(Icons.sortAsc, "Sort A to Z", () => { this.actions.onSort(false); }),
      this.smallLabeledBtn(Icons.sortDesc, "Sort Z to A", () => { this.actions.onSort(true); }),
      this.smallLabeledBtn(Icons.toolsLg, "Custom Sort...", () => { this.actions.onOpenMultiSort(); })
    );
    sfRow.append(
      sortStack,
      this.largeBtn(Icons.filterLg, "Filter", "Toggle AutoFilter", () => { this.actions.onToggleFilter(); }),
      this.largeBtn(Icons.clearFmt, "Clear\nFilter", "Clear all filters on the sheet", () => { this.actions.onClearFilter(); }),
      this.largeBtn(Icons.advFilterLg, "Ad-\nvanced", "Advanced Filter: criteria range, copy results, unique records", () => { this.actions.onAdvancedFilter(); })
    );
    this.contentEl.appendChild(this.group("Sort & Filter", sfRow));

    const toolsRow = this.rowBox();
    const whatIfBtn: HTMLButtonElement = this.largeBtn(Icons.scenarioLg, "What-If\nAnalysis ▾", "Scenario Manager, Goal Seek, Data Table", () => {
      this.openMenu(whatIfBtn, [
        { label: "Scenario Manager…", onClick: () => { this.actions.onScenarios(); } },
        { label: "Goal Seek…", onClick: () => { this.actions.onGoalSeek(); } },
        { label: "Data Table…", onClick: () => { this.actions.onDataTable(); } }
      ]);
    });
    toolsRow.append(
      this.largeBtn(Icons.flashFillLg, "Flash\nFill", "Fill column by example from the first cells (Ctrl+E)", () => { this.actions.onFlashFill(); }),
      this.largeBtn(Icons.textToColsLg, "Text to\nColumns", "Split text in a column into several columns", () => { this.actions.onTextToColumns(); }),
      this.largeBtn(Icons.removeDupLg, "Remove\nDuplicates", "Delete rows with duplicate values", () => { this.actions.onRemoveDuplicates(); }),
      this.largeBtn(Icons.validationLg, "Data\nValidation", "Restrict what can be entered in a cell", () => { this.actions.onDataValidation(); }),
      this.largeBtn(Icons.consolidateLg, "Consoli-\ndate", "Combine multiple ranges (across sheets) into one table", () => { this.actions.onConsolidate(); }),
      whatIfBtn,
      this.largeBtn(Icons.forecastLg, "Forecast\nSheet", "Create a forecast sheet with FORECAST.ETS, confidence bounds, and chart", () => { this.actions.onForecastSheet(); }),
      this.largeBtn(Icons.solverLg, "Solver", "Find optimal values to maximize, minimize, or reach a target with constraints", () => { this.actions.onSolver(); })
    );
    this.contentEl.appendChild(this.group("Data Tools", toolsRow));

    const grpRow = this.rowBox();
    grpRow.append(
      this.largeBtn(Icons.groupLg, "Group\nRows", "Collapse or expand row groups (+/-)", () => { this.actions.onGroupRows(); }),
      this.largeBtn(Icons.groupLg, "Group\nColumns", "Collapse or expand column groups (+/-)", () => { this.actions.onGroupCols(); }),
      this.largeBtn(Icons.subtotalLg, "Sub-\ntotal", "Insert group subtotals and grand total with outline levels", () => { this.actions.onSubtotals(); })
    );
    this.contentEl.appendChild(this.group("Outline", grpRow));

    const getRow = this.rowBox();
    getRow.append(
      this.largeBtn(Icons.csvImportLg, "From\nText/CSV", "CSV/TSV Import Wizard: encoding, delimiter, column types (text for IDs/codes), skip rows", () => { this.actions.onImportCSV(); }),
      this.largeBtn(Icons.jsonLg, "From JSON\n/ XML", "Import JSON, JSON Lines, or XML as columns", () => { this.actions.onImportData(); }),
      this.largeBtn(Icons.webLg, "From\nWeb", "Fetch JSON, XML, CSV, or public Google Sheets by URL", () => { this.actions.onImportURL(); }),
      this.largeBtn(WAVE13_ICONS.parquetLg, "From\nParquet", "Import an Apache Parquet (.parquet) file into a new sheet", () => { this.actions.onImportParquet(); }),
      this.largeBtn(WAVE13_ICONS.databaseLg, "From\nDatabase", "Connect to SQLite, PostgreSQL, MySQL, ClickHouse, or SQL Server", () => { this.actions.onOpenPanel("db"); }),
      this.largeBtn(WAVE13_ICONS.bigDataLg, "Big Data\n(10M+)", "Open large CSV or Parquet datasets (10M+ rows) with fast filter & pivot", () => { this.actions.onOpenBigData(); })
    );
    this.contentEl.appendChild(this.group("Get Data", getRow));

    const anRow = this.rowBox();
    anRow.append(
      this.largeBtn(Icons.profileLg, "Column\nProfile", "Data type, blanks, uniques, min/max, distribution, and outliers", () => { this.actions.onProfileColumn(); }),
      this.largeBtn(Icons.fixTypesLg, "Fix\nTypes", "Convert text numbers/dates to real values and trim spaces", () => { this.actions.onFixTypes(); }),
      this.largeBtn(Icons.regexLg, "Regex\nSplit", "Split or extract column text using a regular expression", () => { this.actions.onRegexSplit(); }),
      this.largeBtn(Icons.descStatsLg, "Descrip.\nStats", "Mean, median, std dev, kurtosis, and more on a new sheet", () => { this.actions.onDescriptiveStats(); }),
      this.largeBtn(Icons.regressionLg, "Regression", "Linear regression: R², ANOVA, coefficients, and P-values", () => { this.actions.onRegression(); })
    );
    this.contentEl.appendChild(this.group("Analyze", anRow));

    // Excel's Data tab order: Get Data, Sort & Filter, Data Tools, Outline - OpenGrid extras follow.
    this.orderGroups(["Get Data", "Sort & Filter", "Data Tools", "Outline", "Transform (ETL)", "Analyze", "1C & Reconcile"]);
  }

  /** Re-orders the groups already rendered into the ribbon content by their captions. */
  private orderGroups(order: string[]): void {
    const groups = Array.from(this.contentEl.children) as HTMLElement[];
    const rank = (g: HTMLElement): number => {
      const i = order.indexOf(g.querySelector(".og-rb-group-label")?.textContent ?? "");
      return i < 0 ? order.length : i;
    };
    groups.sort((a, b) => rank(a) - rank(b));
    for (const g of groups) this.contentEl.appendChild(g);
  }

  private renderReviewTab(): void {
    const proofRow = this.rowBox();
    proofRow.append(
      this.largeBtn(Icons.spellLg, "Spelling", "Check spelling of text on the sheet (F7)", () => { this.actions.onSpellcheck(); }),
      this.largeBtn(Icons.statsLg, "Workbook\nStats", "Sheet count, data cells, formulas, tables, pivots, charts, and comments", () => { this.actions.onWorkbookStats(); })
    );
    this.contentEl.appendChild(this.group("Proofing", proofRow));

    const cmRow = this.rowBox();
    cmRow.append(
      this.largeBtn(Icons.commentLg, "New\nComment", "Open threaded comments panel (replies & resolve)", () => { this.actions.onOpenPanel("comments"); }),
      this.largeBtn(Icons.commentLg, "New\nNote", "Add or edit a legacy cell note", () => { this.actions.onEditComment(); })
    );
    const cmStack = this.colStack();
    const showAllBtn = this.smallLabeledBtn(Icons.commentLg, "Show All", () => {
      this.showAllComments = this.actions.onToggleShowAllComments();
      showAllBtn.classList.toggle("active", this.showAllComments);
    });
    showAllBtn.classList.toggle("active", this.showAllComments);
    cmStack.append(
      this.smallLabeledBtn(Icons.undo, "Previous", () => { this.actions.onNavigateComment(-1); }),
      this.smallLabeledBtn(Icons.redo, "Next", () => { this.actions.onNavigateComment(1); }),
      showAllBtn
    );
    cmRow.append(
      cmStack,
      this.largeBtn(Icons.clearFmt, "Delete\nAll", "Delete all comments on the active sheet", () => { this.actions.onDeleteAllComments(); })
    );
    this.contentEl.appendChild(this.group("Comments", cmRow));

    const protRow = this.rowBox();
    this.protectBookBtn = this.largeBtn(
      Icons.protectBookLg,
      "Protect\nWorkbook",
      "Lock workbook structure (prevent adding, deleting, renaming, or moving sheets)",
      () => { this.actions.onToggleProtectWorkbook(); }
    );
    this.protectBookBtn.classList.toggle("active", Boolean(this.meta?.workbookProtected));
    protRow.append(
      this.largeBtn(Icons.shieldLg, "Protect\nSheet", "Lock formula cells from editing", () => { this.actions.onProtectSheet(true); }),
      this.largeBtn(Icons.lock, "Unprotect\nSheet", "Allow editing all cells", () => { this.actions.onProtectSheet(false); }),
      this.largeBtn(Icons.validationLg, "Unlock\nCells", "Mark selection as editable input cells", () => { this.actions.onUnlockSelection(); }),
      this.protectBookBtn
    );
    this.contentEl.appendChild(this.group("Protect", protRow));

    const diffRow = this.rowBox();
    diffRow.append(
      this.largeBtn(Icons.diffLg, "Compare\nSheets", "Row-by-row diff between two sheets", () => { this.actions.onOpenPanel("etl"); })
    );
    this.contentEl.appendChild(this.group("Compare", diffRow));
  }

  private renderViewTab(): void {
    const modeRow = this.rowBox();
    this.normalViewBtn = this.largeBtn(
      Icons.normalViewLg,
      "Normal",
      "Normal worksheet view",
      () => {
        this.pageBreakMode = false;
        this.actions.onSetPageBreakMode(false);
        this.normalViewBtn?.classList.add("active");
        this.pageBreakBtn?.classList.remove("active");
      }
    );
    this.pageBreakBtn = this.largeBtn(
      Icons.pageBreakLg,
      "Page Break\nPreview",
      "Show print page boundaries, dim non-printable area, and drag page breaks",
      () => {
        this.pageBreakMode = true;
        this.actions.onSetPageBreakMode(true);
        this.normalViewBtn?.classList.remove("active");
        this.pageBreakBtn?.classList.add("active");
      }
    );
    this.normalViewBtn.classList.toggle("active", !this.pageBreakMode);
    this.pageBreakBtn.classList.toggle("active", this.pageBreakMode);
    modeRow.append(this.normalViewBtn, this.pageBreakBtn);
    this.contentEl.appendChild(this.group("Workbook Views", modeRow));

    const showRow = this.rowBox();
    const showStack1 = this.colStack();
    this.gridlinesBtn = this.smallLabeledBtn(Icons.borders, "Gridlines", () => {
      this.showGridlines = this.actions.onToggleGridlines();
      this.gridlinesBtn?.classList.toggle("active", this.showGridlines);
    });
    this.gridlinesBtn.classList.toggle("active", this.showGridlines);
    const hdrBtn = this.smallLabeledBtn(Icons.tableLg, "Headings", () => {
      this.showHeaders = this.actions.onToggleHeaders();
      hdrBtn.classList.toggle("active", this.showHeaders);
    });
    hdrBtn.classList.toggle("active", this.showHeaders);
    showStack1.append(this.gridlinesBtn, hdrBtn);

    const showStack2 = this.colStack();
    this.formulaBarBtn = this.smallLabeledBtn(Icons.fxLg, "Formula Bar", () => {
      this.showFormulaBar = this.actions.onToggleFormulaBar();
      this.formulaBarBtn?.classList.toggle("active", this.showFormulaBar);
    });
    this.formulaBarBtn.classList.toggle("active", this.showFormulaBar);
    this.statusBarBtn = this.smallLabeledBtn(Icons.statsLg, "Status Bar", () => {
      this.showStatusBar = this.actions.onToggleStatusBar();
      this.statusBarBtn?.classList.toggle("active", this.showStatusBar);
    });
    this.statusBarBtn.classList.toggle("active", this.showStatusBar);
    showStack2.append(this.formulaBarBtn, this.statusBarBtn);

    showRow.append(showStack1, showStack2);
    this.contentEl.appendChild(this.group("Show", showRow));

    const frRow = this.rowBox();
    frRow.append(
      this.largeBtn(Icons.freezeLg, "Freeze\nPanes", "Freeze rows and columns above and left of the active cell", () => { this.actions.onFreezeAtActive(); })
    );
    const frStack = this.colStack();
    frStack.append(
      this.smallLabeledBtn(Icons.insertRow, "Freeze Top Row", () => { this.actions.onFreezeTopRow(); }),
      this.smallLabeledBtn(Icons.insertCol, "Freeze First Column", () => { this.actions.onFreezeFirstCol(); }),
      this.smallLabeledBtn(Icons.clearFmt, "Unfreeze Panes", () => { this.actions.onUnfreeze(); })
    );
    this.splitBtn = this.largeBtn(
      Icons.splitLg,
      "Split\nWindow",
      "Split the worksheet into 2 or 4 independently scrollable panes (drag divider or double-click to remove)",
      () => {
        this.splitWindow = this.actions.onToggleSplitWindow();
        this.splitBtn?.classList.toggle("active", this.splitWindow);
      }
    );
    this.splitBtn.classList.toggle("active", this.splitWindow);
    frRow.append(frStack, this.splitBtn);
    this.contentEl.appendChild(this.group("Window", frRow));

    const zoomRow = this.rowBox();
    zoomRow.append(
      this.largeBtn(Icons.findLg, "100%", "Reset zoom to 100%", () => { this.actions.onZoomReset(); }),
      this.largeBtn(Icons.zoomSelLg, "Zoom to\nSelection", "Fit the selected range into the window", () => { this.actions.onZoomToSelection(); })
    );
    const zStack = this.colStack();
    zStack.append(
      this.smallLabeledBtn(Icons.insertRow, "Zoom In (+10%)", () => { this.actions.onZoomDelta(0.1); }),
      this.smallLabeledBtn(Icons.deleteRow, "Zoom Out (-10%)", () => { this.actions.onZoomDelta(-0.1); })
    );
    zoomRow.appendChild(zStack);
    this.contentEl.appendChild(this.group("Zoom", zoomRow));

    const macroRow = this.rowBox();
    macroRow.append(
      this.largeBtn(Icons.macroLg, "Macros", "Automation console (undoable batch)", () => { this.actions.onOpenPanel("macro"); })
    );
    this.contentEl.appendChild(this.group("Macros", macroRow));
  }

  syncViewFlags(flags: {
    showGridlines?: boolean;
    showFormulaBar?: boolean;
    showStatusBar?: boolean;
    pageBreakMode?: boolean;
    splitWindow?: boolean;
  }): void {
    if (flags.showGridlines !== undefined) {
      this.showGridlines = flags.showGridlines;
      this.gridlinesBtn?.classList.toggle("active", this.showGridlines);
    }
    if (flags.showFormulaBar !== undefined) {
      this.showFormulaBar = flags.showFormulaBar;
      this.formulaBarBtn?.classList.toggle("active", this.showFormulaBar);
    }
    if (flags.showStatusBar !== undefined) {
      this.showStatusBar = flags.showStatusBar;
      this.statusBarBtn?.classList.toggle("active", this.showStatusBar);
    }
    if (flags.pageBreakMode !== undefined) {
      this.pageBreakMode = flags.pageBreakMode;
      this.normalViewBtn?.classList.toggle("active", !this.pageBreakMode);
      this.pageBreakBtn?.classList.toggle("active", this.pageBreakMode);
    }
    if (flags.splitWindow !== undefined) {
      this.splitWindow = flags.splitWindow;
      this.splitBtn?.classList.toggle("active", this.splitWindow);
    }
  }

  private buildBackstage(): HTMLDivElement {
    const overlay = document.createElement("div");
    overlay.className = "og-backstage-overlay";
    overlay.style.display = "none";
    overlay.addEventListener("click", (e) => {
      if (e.target === overlay) this.toggleBackstage(false);
    });

    const sidebar = document.createElement("div");
    sidebar.className = "og-backstage-nav";

    const backBtn = document.createElement("button");
    backBtn.type = "button";
    backBtn.className = "og-bs-back";
    backBtn.textContent = "← Back to Sheet";
    backBtn.addEventListener("click", () => { this.toggleBackstage(false); });
    sidebar.appendChild(backBtn);

    const addItem = (icon: string, label: string, sub: string, fn: () => void, page?: BackstagePage): void => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "og-bs-item";
      const ic = document.createElement("span");
      ic.className = "og-bs-icon";
      ic.innerHTML = icon;
      const txt = document.createElement("div");
      txt.className = "og-bs-txt";
      const main = document.createElement("div");
      main.textContent = label;
      const hint = document.createElement("div");
      hint.className = "og-bs-sub";
      hint.textContent = sub;
      txt.append(main, hint);
      btn.append(ic, txt);
      btn.addEventListener("click", () => {
        if (page) {
          this.showBackstagePage(page);
          return;
        }
        this.toggleBackstage(false);
        fn();
      });
      if (page) this.backstagePageBtns.set(page, btn);
      sidebar.appendChild(btn);
    };

    addItem(Icons.about, "Info", "Workbook details and recent files", () => undefined, "info");
    addItem(Icons.history, "Version History", "Open, compare, and restore", () => undefined, "versions");

    addItem(Icons.fileNew, "New", "New blank workbook", () => { this.actions.onNew(); });
    addItem(Icons.fileNew, "New Window", "Another workbook in a separate window", () => { this.actions.onNewWindow(); });
    addItem(Icons.fileOpen, "Open...", "Open .xlsx, .csv, or .tsv", () => { this.actions.onOpen(); });
    addItem(Icons.save, "Save", "Save current workbook", () => { this.actions.onSave(); });
    addItem(Icons.save, "Save As...", "Export to .xlsx or .csv", () => { this.actions.onSaveAs(); });
    addItem(Icons.lock, "Encrypt with Password", "Encrypted .xlsx (AES)", () => { this.actions.onOpenPanel("etl"); });
    addItem(Icons.print, "Print / PDF", "Page setup and PDF export", () => { this.actions.onPrint(); });
    addItem(Icons.settings, "Options", "View, formulas, editing, and save settings", () => undefined, "settings");

    this.aboutLine = document.createElement("div");
    this.aboutLine.className = "og-bs-dev";
    sidebar.appendChild(this.aboutLine);

    const pane = document.createElement("div");
    pane.className = "og-backstage-pane";
    this.backstageContent = document.createElement("div");
    this.backstageContent.className = "og-bs-content";
    pane.appendChild(this.backstageContent);

    overlay.append(sidebar, pane);
    return overlay;
  }

  private group(label: string, content: HTMLElement): HTMLDivElement {
    const g = document.createElement("div");
    g.className = "og-rb-group";
    const body = document.createElement("div");
    body.className = "og-rb-group-body";
    body.appendChild(content);
    const cap = document.createElement("div");
    cap.className = "og-rb-group-label";
    cap.textContent = label;
    g.append(body, cap);
    return g;
  }

  private rowBox(): HTMLDivElement {
    const d = document.createElement("div");
    d.className = "og-rb-row";
    return d;
  }

  private colStack(): HTMLDivElement {
    const d = document.createElement("div");
    d.className = "og-rb-col";
    return d;
  }

  private miniSep(): HTMLSpanElement {
    const s = document.createElement("span");
    s.className = "og-rb-mini-sep";
    return s;
  }

  private home(cmd: HomeCommand): void {
    this.actions.onHomeCommand(cmd);
  }

  /** Opens a dropdown menu right under the ribbon button that triggered it. */
  private openMenu(anchor: HTMLElement, items: ContextMenuItem[]): void {
    const r = anchor.getBoundingClientRect();
    // Defer so the window mousedown listener that closes menus does not close this one.
    setTimeout(() => { this.dropMenu.show(r.left, r.bottom + 2, items); }, 0);
  }

  private largeBtn(iconHtml: string, label: string, title: string, onClick: () => void): HTMLButtonElement {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "og-rb-lg-btn";
    b.title = title;
    const ic = document.createElement("span");
    ic.className = "og-rb-lg-icon";
    ic.innerHTML = iconHtml;
    const tx = document.createElement("span");
    tx.className = "og-rb-lg-label";
    tx.textContent = label;
    b.append(ic, tx);
    b.addEventListener("click", onClick);
    return b;
  }

  private smallLabeledBtn(iconHtml: string, label: string, onClick: () => void): HTMLButtonElement {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "og-rb-sm-btn";
    const ic = document.createElement("span");
    ic.className = "og-rb-sm-icon";
    ic.innerHTML = iconHtml;
    const tx = document.createElement("span");
    tx.textContent = label;
    b.append(ic, tx);
    b.addEventListener("click", onClick);
    return b;
  }

  private iconBtn(iconHtml: string, title: string, onClick: () => void, extraClass = "og-rb-icon-btn"): HTMLButtonElement {
    const b = document.createElement("button");
    b.type = "button";
    b.className = extraClass;
    b.title = title;
    b.innerHTML = iconHtml;
    b.addEventListener("click", onClick);
    return b;
  }

  private miniTextBtn(text: string, title: string, onClick: () => void, inlineStyle = ""): HTMLButtonElement {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "og-rb-icon-btn";
    b.title = title;
    b.textContent = text;
    if (inlineStyle) b.setAttribute("style", inlineStyle);
    b.addEventListener("click", onClick);
    return b;
  }

  private colorSwatch(title: string, initial: string, mode: "fill" | "text", onChange: (color: string) => void): HTMLButtonElement {
    const wrap = document.createElement("button");
    wrap.type = "button";
    wrap.className = "og-rb-swatch";
    wrap.title = title;
    const glyph = document.createElement("span");
    glyph.className = "og-rb-swatch-glyph";
    glyph.textContent = mode === "text" ? "A" : "▧";
    const bar = document.createElement("span");
    bar.className = "og-rb-swatch-bar";
    bar.style.background = initial;
    wrap.append(glyph, bar);
    wrap.addEventListener("click", () => {
      openColorPalettePopup(wrap, mode, (hex) => {
        bar.style.background = hex || (mode === "text" ? "#000000" : "transparent");
        onChange(hex);
      });
    });
    return wrap;
  }
}
