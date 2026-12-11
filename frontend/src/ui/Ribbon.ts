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

/** Commands behind the dropdown menus of the Home ("Главная") tab. */
export type HomeCommand =
  | { kind: "paste"; mode: "formulas" | "values" | "formats" | "colwidths" | "transpose" | "add" | "subtract" | "multiply" | "divide" | "skipblanks" }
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

/** Commands behind the Insert ("Вставка") tab. Menus filled from the backend get the button as anchor. */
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
  | { kind: "symbol" };

/** Commands behind the Page Layout ("Разметка страницы") tab. Menus are built by the shell from the sheet's page setup. */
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
  onProfileColumn(): void;
  onFixTypes(): void;
  onRegexSplit(): void;
  onDescriptiveStats(): void;
  onRegression(): void;
  onImportEDOXML(): void;
  onReconcileSheets(): void;
  onOpenTemplates(): void;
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
  onSelectPalette(palette: string): void;
  onToggleTheme(): void;
}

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
  private readonly contentEl: HTMLDivElement;
  private readonly collapseBtn: HTMLButtonElement;
  private readonly backstageEl: HTMLDivElement;
  private aboutLine: HTMLDivElement | null = null;
  private backstageContent!: HTMLDivElement;
  private readonly backstagePageBtns = new Map<BackstagePage, HTMLButtonElement>();
  private readonly paletteDots: HTMLButtonElement[] = [];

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
  private traceBtn: HTMLButtonElement | null = null;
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

    const qatSave = this.iconBtn(Icons.save, "Сохранить (Cmd/Ctrl+S)", () => { this.actions.onSave(); }, "og-qat-btn");
    this.undoBtn = this.iconBtn(Icons.undo, "Отменить (Cmd/Ctrl+Z)", () => { this.actions.onUndo(); }, "og-qat-btn");
    this.redoBtn = this.iconBtn(Icons.redo, "Повторить (Cmd/Ctrl+Y)", () => { this.actions.onRedo(); }, "og-qat-btn");
    const qatPrint = this.iconBtn(Icons.print, "Печать / PDF (Cmd/Ctrl+P)", () => { this.actions.onPrint(); }, "og-qat-btn");
    qat.append(qatSave, this.undoBtn, this.redoBtn, qatPrint);

    const docCenter = document.createElement("div");
    docCenter.className = "og-doc-center";
    this.fileTitleEl = document.createElement("span");
    this.fileTitleEl.className = "og-doc-title";
    this.fileTitleEl.textContent = "Книга1.xlsx — OpenGrid";
    this.saveStatusEl = document.createElement("span");
    this.saveStatusEl.className = "og-save-pill";
    this.saveStatusEl.textContent = "Сохранено";
    docCenter.append(this.fileTitleEl, this.saveStatusEl);

    const rightBox = document.createElement("div");
    rightBox.className = "og-titlebar-right";
    const palDots = document.createElement("div");
    palDots.className = "og-palette-dots";
    const palettes: Array<[string, string, string]> = [
      ["copper", "#d97706", "Тема: Copper Amber (по умолчанию)"],
      ["emerald", "#217346", "Тема: Classic Emerald"],
      ["teal", "#0f766e", "Тема: Deep Teal"],
      ["cobalt", "#2563eb", "Тема: Cobalt Blue"],
      ["graphite", "#334155", "Тема: Graphite"]
    ];
    const dotBtns = this.paletteDots;
    for (const [id, color, label] of palettes) {
      const d = document.createElement("button");
      d.type = "button";
      d.className = "og-pal-dot";
      d.dataset.palette = id;
      d.style.background = color;
      d.title = label;
      d.addEventListener("click", () => {
        for (const b of dotBtns) b.classList.remove("active");
        d.classList.add("active");
        this.actions.onSelectPalette(id);
      });
      dotBtns.push(d);
      palDots.appendChild(d);
    }
    const themeBtn = this.iconBtn(Icons.themeToggle, "Светлая / тёмная тема", () => { this.actions.onToggleTheme(); }, "og-qat-btn");
    rightBox.append(palDots, themeBtn);

    topBar.append(qat, docCenter, rightBox);

    // 2. Ribbon Tabs Strip
    const tabBar = document.createElement("div");
    tabBar.className = "og-ribbon-tabs";

    const fileBtn = document.createElement("button");
    fileBtn.type = "button";
    fileBtn.className = "og-ribbon-file-btn";
    fileBtn.textContent = "Файл";
    fileBtn.addEventListener("click", () => { this.toggleBackstage(true); });
    tabBar.appendChild(fileBtn);

    const tabs: Array<[RibbonTabId, string]> = [
      ["home", "Главная"],
      ["insert", "Вставка"],
      ["pageLayout", "Разметка страницы"],
      ["formulas", "Формулы"],
      ["data", "Данные"],
      ["review", "Рецензирование"],
      ["view", "Вид"]
    ];
    for (const [id, label] of tabs) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "og-ribbon-tab";
      btn.textContent = label;
      btn.addEventListener("click", () => {
        if (this.collapsed) {
          this.collapsed = false;
          this.contentEl.style.display = "flex";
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
    this.collapseBtn.title = "Свернуть / развернуть ленту";
    this.collapseBtn.textContent = "⌃";
    this.collapseBtn.addEventListener("click", () => {
      this.collapsed = !this.collapsed;
      this.contentEl.style.display = this.collapsed ? "none" : "flex";
      this.collapseBtn.textContent = this.collapsed ? "⌄" : "⌃";
    });
    tabBar.append(spacer, this.collapseBtn);

    // 3. Ribbon Command Area
    this.contentEl = document.createElement("div");
    this.contentEl.className = "og-ribbon-body";
    this.contentEl.addEventListener("wheel", (e) => {
      if (this.contentEl.scrollWidth > this.contentEl.clientWidth && Math.abs(e.deltaY) > Math.abs(e.deltaX)) {
        e.preventDefault();
        this.contentEl.scrollLeft += e.deltaY;
      }
    }, { passive: false });

    this.element.append(topBar, tabBar, this.contentEl);

    // 4. File Backstage Overlay
    this.backstageEl = this.buildBackstage();
    host.appendChild(this.backstageEl);

    this.selectTab("home");
  }

  /** Every ribbon button as a searchable command (for the command palette). */
  listCommands(): RibbonCommand[] {
    const names: Record<RibbonTabId, string> = {
      home: "Главная", insert: "Вставка", pageLayout: "Разметка страницы", formulas: "Формулы",
      data: "Данные", review: "Рецензирование", view: "Вид"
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
    this.saveStatusEl.textContent = meta.dirty ? "Не сохранено" : "Сохранено";
    this.saveStatusEl.classList.toggle("dirty", meta.dirty);
    this.undoBtn.disabled = !meta.canUndo;
    this.undoBtn.title = meta.canUndo ? `Отменить: ${meta.undoLabel}` : "Нечего отменять";
    this.redoBtn.disabled = !meta.canRedo;
    this.redoBtn.title = meta.canRedo ? `Повторить: ${meta.redoLabel}` : "Нечего повторять";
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
    dev.textContent = `Разработчик: ${info.developer}`;
    const link = document.createElement("button");
    link.type = "button";
    link.className = "og-bs-dev-link";
    link.textContent = info.repoUrl.replace(/^https?:\/\//, "");
    link.title = "Открыть страницу проекта в браузере";
    link.addEventListener("click", () => { this.actions.onOpenRepo(); });
    const upd = document.createElement("button");
    upd.type = "button";
    upd.className = "og-bs-dev-link";
    upd.textContent = "Проверить обновления";
    upd.addEventListener("click", () => { this.actions.onCheckUpdates(); });
    this.aboutLine.replaceChildren(name, dev, link, upd);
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

  /** Marks the active accent palette dot (palette is chosen in the title bar or in Settings). */
  setPalette(id: string): void {
    for (const d of this.paletteDots) d.classList.toggle("active", d.dataset.palette === id);
  }

  private selectTab(id: RibbonTabId): void {
    this.activeTab = id;
    for (const [tid, btn] of this.tabButtons) {
      btn.classList.toggle("active", tid === id);
    }
    this.renderTabContent();
    this.syncStyle(this.activeStyle);
    if (this.meta) this.syncMeta(this.meta);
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
    this.traceBtn = null;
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
    // 1. Буфер обмена
    const clipContent = this.rowBox();
    const pasteBtn = this.largeBtn(Icons.pasteLg, "Вставить ▾", "Вставить из буфера (меню — специальная вставка)", () => {
      const p = (mode: Extract<HomeCommand, { kind: "paste" }>["mode"]) => () => { this.home({ kind: "paste", mode }); };
      this.openMenu(pasteBtn, [
        { label: "Вставить", shortcut: "⌘V", onClick: () => { this.actions.onPaste(); } },
        { label: "Формулы", onClick: p("formulas") },
        { label: "Значения", onClick: () => { this.actions.onPasteValues(); } },
        { label: "Форматы", onClick: p("formats") },
        { label: "Ширины столбцов", onClick: p("colwidths") },
        { label: "Транспонировать", onClick: p("transpose") },
        { separator: true },
        { label: "Сложить со значениями", onClick: p("add") },
        { label: "Вычесть из значений", onClick: p("subtract") },
        { label: "Умножить значения", onClick: p("multiply") },
        { label: "Разделить значения", onClick: p("divide") },
        { label: "Пропускать пустые ячейки", onClick: p("skipblanks") }
      ]);
    });
    clipContent.appendChild(pasteBtn);
    const clipStack = this.colStack();
    clipStack.append(
      this.smallLabeledBtn(Icons.cut, "Вырезать", () => { this.actions.onCut(); }),
      this.smallLabeledBtn(Icons.copy, "Копировать", () => { this.actions.onCopy(); }),
      this.smallLabeledBtn(Icons.painter, "Формат", () => { this.actions.onFormatPainter(); })
    );
    clipContent.appendChild(clipStack);
    this.contentEl.appendChild(this.group("Буфер обмена", clipContent));

    // 2. Шрифт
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
    const growBtn = this.miniTextBtn("A↑", "Увеличить размер шрифта", () => { stepFont(1); });
    const shrinkBtn = this.miniTextBtn("A↓", "Уменьшить размер шрифта", () => { stepFont(-1); });
    fontTop.append(this.fontFamilySel, this.fontSizeSel, growBtn, shrinkBtn);

    const fontBot = this.rowBox();
    this.boldBtn = this.miniTextBtn("Ж", "Полужирный", () => {
      this.actions.onStylePatch({ bold: !this.activeStyle.font?.bold });
    }, "font-weight:700");
    this.italicBtn = this.miniTextBtn("К", "Курсив", () => {
      this.actions.onStylePatch({ italic: !this.activeStyle.font?.italic });
    }, "font-style:italic");
    this.underBtn = this.miniTextBtn("Ч", "Подчёркнутый (Ctrl+U)", () => {
      const hasU = Boolean(this.activeStyle.font?.underline || this.activeStyle.font?.underlineStyle);
      this.actions.onStylePatch({ underline: !hasU, underlineStyle: hasU ? "" : "single" });
    }, "text-decoration:underline");
    const underMenuBtn = this.miniTextBtn("▾", "Вид подчёркивания (двойное, бухгалтерское)", () => {
      const setU = (u: "" | "single" | "double" | "singleAccounting" | "doubleAccounting") => () => {
        this.actions.onStylePatch({ underline: u !== "", underlineStyle: u });
      };
      this.openMenu(underMenuBtn, [
        { label: "Одинарное", onClick: setU("single") },
        { label: "Двойное", onClick: setU("double") },
        { label: "Бухгалтерское одинарное (по ячейке)", onClick: setU("singleAccounting") },
        { label: "Бухгалтерское двойное (по ячейке)", onClick: setU("doubleAccounting") },
        { separator: true },
        { label: "Без подчёркивания", onClick: setU("") }
      ]);
    }, "padding:0 3px;min-width:14px");
    this.strikeBtn = this.miniTextBtn("S", "Зачёркнутый", () => {
      this.actions.onStylePatch({ strikethrough: !this.activeStyle.font?.strikethrough });
    }, "text-decoration:line-through");
    const bordersBtn = this.iconBtn(Icons.borders, "Границы ячеек (меню)", () => {
      openBordersPopup(bordersBtn, (mode) => { this.actions.onBorderMode(mode); });
    });
    const fillSwatch = this.colorSwatch("Цвет заливки (палитра Excel)", "#fef08a", "fill", (c) => {
      this.actions.onStylePatch({ fillColor: c });
    });
    const textSwatch = this.colorSwatch("Цвет текста (палитра Excel)", "#c00000", "text", (c) => {
      this.actions.onStylePatch({ fontColor: c });
    });

    fontBot.append(this.boldBtn, this.italicBtn, this.underBtn, underMenuBtn, this.strikeBtn, this.miniSep(), bordersBtn, fillSwatch, textSwatch);
    fontStack.append(fontTop, fontBot);
    this.contentEl.appendChild(this.group("Шрифт", fontStack));

    // 3. Выравнивание
    const alignWrap = this.rowBox();
    const alignGrid = this.colStack();
    const vRow = this.rowBox();
    this.alignBtns["v1"] = this.iconBtn(Icons.alignTop, "По верхнему краю", () => { this.actions.onStylePatch({ vAlign: 1 }); });
    this.alignBtns["v0"] = this.iconBtn(Icons.alignMiddle, "По середине", () => { this.actions.onStylePatch({ vAlign: 0 }); });
    this.alignBtns["v2"] = this.iconBtn(Icons.alignBottom, "По нижнему краю", () => { this.actions.onStylePatch({ vAlign: 2 }); });
    const rotBtn = this.iconBtn(Icons.rotate, "Повернуть текст (0° / 45° / 90° / -45°)", () => {
      const cycle = [0, 45, 90, -45];
      const cur = this.activeStyle.align?.rot ?? 0;
      const next = cycle[(cycle.indexOf(cur) + 1) % cycle.length] ?? 0;
      this.actions.onStylePatch({ rotation: next });
    });
    vRow.append(this.alignBtns["v1"], this.alignBtns["v0"], this.alignBtns["v2"], this.miniSep(), rotBtn);

    const hRow = this.rowBox();
    this.alignBtns["h1"] = this.iconBtn(Icons.alignLeft, "По левому краю", () => { this.actions.onStylePatch({ hAlign: 1 }); });
    this.alignBtns["h2"] = this.iconBtn(Icons.alignCenter, "По центру", () => { this.actions.onStylePatch({ hAlign: 2 }); });
    this.alignBtns["h3"] = this.iconBtn(Icons.alignRight, "По правому краю", () => { this.actions.onStylePatch({ hAlign: 3 }); });
    const decIndent = this.miniTextBtn("⇤", "Уменьшить отступ", () => {
      const cur = this.activeStyle.align?.indent ?? 0;
      this.actions.onStylePatch({ indent: Math.max(0, cur - 1) });
    });
    const incIndent = this.miniTextBtn("⇥", "Увеличить отступ", () => {
      const cur = this.activeStyle.align?.indent ?? 0;
      this.actions.onStylePatch({ indent: Math.min(10, cur + 1) });
    });
    hRow.append(this.alignBtns["h1"], this.alignBtns["h2"], this.alignBtns["h3"], this.miniSep(), decIndent, incIndent);
    alignGrid.append(vRow, hRow);

    const alignRight = this.colStack();
    this.wrapBtn = this.smallLabeledBtn(Icons.wrapText, "Перенос текста", () => {
      this.actions.onStylePatch({ wrapText: !this.activeStyle.align?.wrap });
    });
    const mergeBtn = this.smallLabeledBtn(Icons.merge, "Объединить ▾", () => {
      const m = (mode: Extract<HomeCommand, { kind: "merge" }>["mode"]) => () => { this.home({ kind: "merge", mode }); };
      this.openMenu(mergeBtn, [
        { label: "Объединить и поместить в центре", onClick: m("center") },
        { label: "Объединить по строкам", onClick: m("across") },
        { label: "Объединить ячейки", onClick: m("merge") },
        { label: "Отменить объединение ячеек", onClick: m("unmerge") }
      ]);
    });
    alignRight.append(this.wrapBtn, mergeBtn);

    alignWrap.append(alignGrid, alignRight);
    this.contentEl.appendChild(this.group("Выравнивание", alignWrap));

    // 4. Число
    const numStack = this.colStack();
    this.numFmtSel = document.createElement("select");
    this.numFmtSel.className = "og-rb-select og-rb-numfmt";
    const fmts: Array<[string, string]> = [
      ["General", "Общий"],
      ["#,##0.00", "Числовой (1 234,56)"],
      ["#,##0.00;[Red](#,##0.00);\"-\"", "Бухгалтерский [Красный]"],
      ["#,##0.00 ₽", "Денежный (₽)"],
      ["$#,##0.00", "Денежный ($)"],
      ["0.0%", "Процентный (%)"],
      ["0.00E+00", "Экспоненциальный (E+)"],
      ["dd.mm.yyyy", "Краткая дата"],
      ["[$-419]d mmmm yyyy", "Длинная дата"],
      ["h:mm:ss", "Время"],
      ["[h]:mm:ss", "Длительность ([ч]:мм:сс)"],
      ["# ?/?", "Дробный"],
      ["@", "Текстовый"]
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
      this.miniTextBtn("₽", "Денежный ₽", () => { this.actions.onStylePatch({ numFmt: "#,##0.00 ₽" }); }),
      this.miniTextBtn("%", "Процентный формат", () => { this.actions.onStylePatch({ numFmt: "0.0%" }); }),
      this.miniTextBtn("000", "С разделителем разрядов", () => { this.actions.onStylePatch({ numFmt: "#,##0.00" }); }),
      this.miniSep(),
      this.miniTextBtn(".00", "Увеличить разрядность", () => { this.actions.onAdjustDecimals(1); }),
      this.miniTextBtn(".0", "Уменьшить разрядность", () => { this.actions.onAdjustDecimals(-1); })
    );
    numStack.append(this.numFmtSel, numRow);
    this.contentEl.appendChild(this.group("Число", numStack));

    // 5. Стили
    const styleRow = this.rowBox();
    styleRow.append(
      this.largeBtn(Icons.condFmtLg, "Условное\nформат.", "Условное форматирование", () => { this.actions.onOpenPanel("cf"); }),
      this.largeBtn(Icons.tableLg, "Как\nтаблицу", "Форматировать как умную таблицу", () => { this.actions.onCreateTable(); })
    );
    const stylesBtn = this.largeBtn(Icons.cellStylesLg, "Стили\nячеек ▾", "Готовые стили ячеек", () => {
      const st = (name: string) => () => { this.home({ kind: "cellStyle", name }); };
      this.openMenu(stylesBtn, [
        { label: "Обычный (сбросить)", onClick: st("normal") },
        { separator: true },
        { label: "Хороший", onClick: st("good") },
        { label: "Плохой", onClick: st("bad") },
        { label: "Нейтральный", onClick: st("neutral") },
        { separator: true },
        { label: "Название", onClick: st("title") },
        { label: "Заголовок 1", onClick: st("heading1") },
        { label: "Заголовок 2", onClick: st("heading2") },
        { label: "Заголовок 3", onClick: st("heading3") },
        { label: "Заголовок 4", onClick: st("heading4") },
        { label: "Итог", onClick: st("total") },
        { separator: true },
        { label: "Ввод", onClick: st("input") },
        { label: "Вывод", onClick: st("output") },
        { label: "Вычисление", onClick: st("calculation") },
        { label: "Контрольная ячейка", onClick: st("check") },
        { label: "Примечание", onClick: st("note") },
        { label: "Текст предупреждения", onClick: st("warning") },
        { separator: true },
        { label: "Финансовый (1 234,56)", onClick: st("comma") },
        { label: "Денежный (₽)", onClick: st("currency") },
        { label: "Процентный", onClick: st("percent") }
      ]);
    });
    styleRow.appendChild(stylesBtn);
    this.contentEl.appendChild(this.group("Стили", styleRow));

    // 6. Ячейки
    const cellStack = this.colStack();
    const insBtn = this.smallLabeledBtn(Icons.insertRow, "Вставить ▾", () => {
      const ins = (what: Extract<HomeCommand, { kind: "insert" }>["what"]) => () => { this.home({ kind: "insert", what }); };
      this.openMenu(insBtn, [
        { label: "Ячейки со сдвигом вниз", onClick: ins("cellsDown") },
        { label: "Ячейки со сдвигом вправо", onClick: ins("cellsRight") },
        { separator: true },
        { label: "Строки на лист", onClick: ins("rows") },
        { label: "Столбцы на лист", onClick: ins("cols") },
        { label: "Лист", onClick: ins("sheet") }
      ]);
    });
    const delBtn = this.smallLabeledBtn(Icons.deleteRow, "Удалить ▾", () => {
      const del = (what: Extract<HomeCommand, { kind: "delete" }>["what"]) => () => { this.home({ kind: "delete", what }); };
      this.openMenu(delBtn, [
        { label: "Ячейки со сдвигом вверх", onClick: del("cellsUp") },
        { label: "Ячейки со сдвигом влево", onClick: del("cellsLeft") },
        { separator: true },
        { label: "Строки с листа", onClick: del("rows") },
        { label: "Столбцы с листа", onClick: del("cols") },
        { label: "Лист", danger: true, onClick: del("sheet") }
      ]);
    });
    const fmtBtn = this.smallLabeledBtn(Icons.toolsLg, "Формат ▾", () => {
      const f = (action: Extract<HomeCommand, { kind: "format" }>["action"]) => () => { this.home({ kind: "format", action }); };
      this.openMenu(fmtBtn, [
        { label: "Высота строки…", onClick: f("rowHeight") },
        { label: "Автоподбор высоты строки", onClick: f("autofitRow") },
        { label: "Ширина столбца…", onClick: f("colWidth") },
        { label: "Автоподбор ширины столбца", onClick: f("autofitCol") },
        { separator: true },
        { label: "Скрыть строки", onClick: f("hideRows") },
        { label: "Скрыть столбцы", onClick: f("hideCols") },
        { label: "Отобразить строки", onClick: f("showRows") },
        { label: "Отобразить столбцы", onClick: f("showCols") },
        { separator: true },
        { label: "Переименовать лист…", onClick: f("renameSheet") },
        { label: "Цвет ярлычка…", onClick: f("tabColor") },
        { separator: true },
        { label: "Защитить лист", onClick: f("protect") },
        { label: "Снять защиту листа", onClick: f("unprotect") },
        { label: "Блокировать ячейки", onClick: f("lockCells") },
        { label: "Разблокировать ячейки", onClick: f("unlockCells") },
        { separator: true },
        { label: "Формат ячеек…", shortcut: "⌘1", onClick: () => { this.actions.onOpenFormatCells(); } }
      ]);
    });
    cellStack.append(insBtn, delBtn, fmtBtn);
    this.contentEl.appendChild(this.group("Ячейки", cellStack));

    // 7. Редактирование
    const editRow = this.rowBox();
    const editStack = this.colStack();
    const sumBtn = this.smallLabeledBtn(Icons.autoSum, "Автосумма ▾", () => {
      const fn = (f: Extract<HomeCommand, { kind: "autoSum" }>["fn"]) => () => { this.home({ kind: "autoSum", fn: f }); };
      this.openMenu(sumBtn, [
        { label: "Сумма", shortcut: "Alt+=", onClick: () => { this.actions.onAutoSum(); } },
        { label: "Среднее", onClick: fn("AVERAGE") },
        { label: "Число", onClick: fn("COUNT") },
        { label: "Максимум", onClick: fn("MAX") },
        { label: "Минимум", onClick: fn("MIN") }
      ]);
    });
    const fillBtn = this.smallLabeledBtn(Icons.fillDown, "Заполнить ▾", () => {
      const fl = (dir: Extract<HomeCommand, { kind: "fill" }>["dir"]) => () => { this.home({ kind: "fill", dir }); };
      this.openMenu(fillBtn, [
        { label: "Вниз", shortcut: "⌘D", onClick: () => { this.actions.onFillDown(); } },
        { label: "Вправо", shortcut: "⌘R", onClick: fl("right") },
        { label: "Вверх", onClick: fl("up") },
        { label: "Влево", onClick: fl("left") },
        { separator: true },
        { label: "Прогрессия…", onClick: () => { this.home({ kind: "fillSeries" }); } }
      ]);
    });
    const clearBtn = this.smallLabeledBtn(Icons.clearFmt, "Очистить ▾", () => {
      const cl = (mode: Extract<HomeCommand, { kind: "clear" }>["mode"]) => () => { this.home({ kind: "clear", mode }); };
      this.openMenu(clearBtn, [
        { label: "Очистить всё", onClick: cl("all") },
        { label: "Очистить форматы", onClick: cl("formats") },
        { label: "Очистить содержимое", shortcut: "Del", onClick: cl("contents") },
        { label: "Очистить примечания", onClick: cl("comments") },
        { label: "Очистить гиперссылки", onClick: cl("links") }
      ]);
    });
    editStack.append(sumBtn, fillBtn, clearBtn);

    const sortStack = this.colStack();
    sortStack.append(
      this.smallLabeledBtn(Icons.sortAsc, "Сорт. А→Я", () => { this.actions.onSort(false); }),
      this.smallLabeledBtn(Icons.sortDesc, "Сорт. Я→А", () => { this.actions.onSort(true); }),
      this.smallLabeledBtn(Icons.filter, "Фильтр", () => { this.actions.onToggleFilter(); })
    );
    const findBtn = this.largeBtn(Icons.findLg, "Найти и\nвыделить ▾", "Найти, заменить, перейти, выделить группу ячеек", () => {
      const sp = (what: string) => () => { this.home({ kind: "selectSpecial", what }); };
      this.openMenu(findBtn, [
        { label: "Найти и заменить…", shortcut: "⌘F", onClick: () => { this.actions.onToggleFind(); } },
        { label: "Перейти…", shortcut: "⌘G", onClick: () => { this.home({ kind: "goTo" }); } },
        { separator: true },
        { label: "Пустые ячейки", onClick: sp("blanks") },
        { label: "Константы", onClick: sp("constants") },
        { label: "Формулы", onClick: sp("formulas") },
        { label: "Числа", onClick: sp("numbers") },
        { label: "Текст", onClick: sp("text") },
        { label: "Ошибки", onClick: sp("errors") },
        { label: "Примечания", onClick: sp("comments") },
        { label: "Только видимые ячейки", onClick: sp("visible") },
        { label: "Отличия по строкам", onClick: sp("rowDiffs") },
        { label: "Отличия по столбцам", onClick: sp("colDiffs") },
        { label: "Условное форматирование", onClick: sp("conditional") },
        { label: "Проверка данных", onClick: sp("validation") }
      ]);
    });
    editRow.append(editStack, sortStack, findBtn);
    this.contentEl.appendChild(this.group("Редактирование", editRow));
  }

  private renderInsertTab(): void {
    const ins = (cmd: InsertCommand) => () => { this.actions.onInsertCommand(cmd); };

    const tblRow = this.rowBox();
    const recPivotBtn = this.largeBtn(Icons.pivotRecLg, "Рекомен-\nдуемые ▾", "Рекомендуемые сводные таблицы по выделенным данным", () => {
      this.actions.onInsertCommand({ kind: "recommendedPivots", anchor: recPivotBtn });
    });
    tblRow.append(
      this.largeBtn(Icons.pivotLg, "Сводная\nтаблица", "Мастер сводных таблиц", () => { this.actions.onOpenPanel("pivot"); }),
      recPivotBtn,
      this.largeBtn(Icons.tableLg, "Таблица", "Создать структурированную таблицу", () => { this.actions.onCreateTable(); })
    );
    this.contentEl.appendChild(this.group("Таблицы", tblRow));

    const illRow = this.rowBox();
    const shapesBtn = this.largeBtn(Icons.shapesLg, "Фигуры ▾", "Линии, прямоугольники, стрелки, выноски, звёзды…", () => {
      openGallery(
        shapesBtn,
        SHAPE_GALLERY.map((sec) => ({
          title: sec.title,
          items: sec.items.map(([shape, label]) => ({ html: shapeThumbSVG(shape), label, onClick: ins({ kind: "shape", shape }) }))
        }))
      );
    });
    illRow.append(
      this.largeBtn(Icons.imageLg, "Рисунок", "Вставить изображение PNG / JPG / GIF", () => { this.actions.onInsertImage(); }),
      shapesBtn
    );
    this.contentEl.appendChild(this.group("Иллюстрации", illRow));

    const chRow = this.rowBox();
    const chart = (type: ChartType) => ins({ kind: "chart", type });
    const recChartBtn = this.largeBtn(Icons.chartRecLg, "Рекомен-\nдуемые ▾", "Подобрать диаграмму под выделенные данные", () => {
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
        [{ label: "Все диаграммы с превью ваших данных…", onClick: ins({ kind: "allCharts" }) }]
      );
    };
    const fam = (i: number): typeof CHART_FAMILIES => CHART_FAMILIES.slice(i, i + 1);
    const colBtn = this.smallLabeledBtn(Icons.chartCol, "Гистограмма ▾", () => { chartGallery(colBtn, fam(0)); });
    const lineBtn = this.smallLabeledBtn(Icons.chartLine, "График ▾", () => { chartGallery(lineBtn, fam(1)); });
    const pieBtn = this.smallLabeledBtn(Icons.chartPie, "Круговая ▾", () => { chartGallery(pieBtn, fam(2)); });
    const chStack = this.colStack();
    chStack.append(colBtn, lineBtn, pieBtn);
    const pivotChartBtn = this.largeBtn(Icons.pivotChartLg, "Сводная\nдиаграмма ▾", "Сводная таблица с диаграммой на новом листе", () => {
      this.actions.onInsertCommand({ kind: "pivotChart", anchor: pivotChartBtn });
    });
    chRow.append(recChartBtn, chStack, pivotChartBtn);
    this.contentEl.appendChild(this.group("Диаграммы", chRow));

    const spRow = this.rowBox();
    const spStack = this.colStack();
    spStack.append(
      this.smallLabeledBtn(Icons.sparkLine, "График", () => { this.actions.onInsertSparkline("line"); }),
      this.smallLabeledBtn(Icons.sparkColumn, "Гистограмма", () => { this.actions.onInsertSparkline("column"); }),
      this.smallLabeledBtn(Icons.sparkWinLoss, "Выигрыш/проигрыш", () => { this.actions.onInsertSparkline("winloss"); })
    );
    spRow.append(spStack);
    this.contentEl.appendChild(this.group("Спарклайны", spRow));

    const fltRow = this.rowBox();
    fltRow.append(
      this.largeBtn(Icons.slicerLg, "Срез", "Кнопки-фильтр по столбцу таблицы", ins({ kind: "slicer" })),
      this.largeBtn(Icons.timelineLg, "Временная\nшкала", "Фильтр таблицы по месяцам, кварталам и годам", ins({ kind: "timeline" }))
    );
    this.contentEl.appendChild(this.group("Фильтры", fltRow));

    const linkRow = this.rowBox();
    linkRow.append(
      this.largeBtn(Icons.linkLg, "Ссылка", "Вставить гиперссылку (Cmd/Ctrl+K)", () => { this.actions.onInsertHyperlink(); }),
      this.largeBtn(Icons.commentLg, "Приме-\nчание", "Добавить или изменить примечание", () => { this.actions.onEditComment(); })
    );
    this.contentEl.appendChild(this.group("Ссылки и заметки", linkRow));

    const txtRow = this.rowBox();
    const artBtn = this.largeBtn(Icons.wordArtLg, "Фигурный\nтекст ▾", "Заголовки, плашки и штампы в готовом стиле", () => {
      openGallery(artBtn, [
        {
          title: "Фигурный текст",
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
      this.largeBtn(Icons.textBoxLg, "Надпись", "Текстовое поле поверх листа", ins({ kind: "shape", shape: "textbox" })),
      this.largeBtn(Icons.headerFooterLg, "Колон-\nтитулы", "Верхний и нижний колонтитулы при печати", ins({ kind: "headerFooter" })),
      artBtn,
      this.largeBtn(Icons.symbolLg, "Символ", "Вставить символ: ₽ € № ± ≈ × → ✓ …", ins({ kind: "symbol" }))
    );
    this.contentEl.appendChild(this.group("Текст", txtRow));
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
      menuBtn(Icons.themeLg, "Темы ▾", "Цветовая палитра и шрифты книги (сохраняется в .xlsx)", "themes"),
      menuBtn(Icons.backgroundLg, "Подложка ▾", "Фоновое изображение листа (плиткой за ячейками)", "background")
    );
    this.contentEl.appendChild(this.group("Темы", themeRow));

    const setupRow = this.rowBox();
    setupRow.append(
      menuBtn(Icons.marginsLg, "Поля ▾", "Обычные, широкие, узкие или свои поля страницы", "margins"),
      menuBtn(Icons.orientationLg, "Ориен-\nтация ▾", "Книжная или альбомная", "orientation"),
      menuBtn(Icons.paperSizeLg, "Размер ▾", "Размер бумаги: A4, A3, A5, Letter, Legal", "size"),
      menuBtn(Icons.printAreaLg, "Область\nпечати ▾", "Печатать только выделенный диапазон", "printArea"),
      menuBtn(Icons.breaksLg, "Разрывы ▾", "Начать новую страницу с активной строки или столбца", "breaks"),
      this.largeBtn(Icons.printTitlesLg, "Печатать\nзаголовки", "Строки и столбцы, которые повторяются на каждой странице", pl({ kind: "printTitles" }))
    );
    this.contentEl.appendChild(this.group("Параметры страницы", setupRow));

    const pages = (n: number): string => (n === 0 ? "авто" : n === 1 ? "1 стр." : `${String(n)} стр.`);
    const fitStack = this.colStack();
    const fitW = this.smallLabeledBtn(Icons.fitWidth, `Ширина: ${ps?.fitToPage ? pages(ps.fitWidth) : "авто"} ▾`, () => {
      this.actions.onPageLayoutCommand({ kind: "menu", menu: "fitWidth", anchor: fitW });
    });
    const fitH = this.smallLabeledBtn(Icons.fitHeight, `Высота: ${ps?.fitToPage ? pages(ps.fitHeight) : "авто"} ▾`, () => {
      this.actions.onPageLayoutCommand({ kind: "menu", menu: "fitHeight", anchor: fitH });
    });
    const scaleLabel = ps?.fitToPage ? "по размеру" : `${String(ps?.scale || 100)}%`;
    const scale = this.smallLabeledBtn(Icons.scalePct, `Масштаб: ${scaleLabel} ▾`, () => {
      this.actions.onPageLayoutCommand({ kind: "menu", menu: "scale", anchor: scale });
    });
    fitStack.append(fitW, fitH, scale);
    this.contentEl.appendChild(this.group("Вписать", fitStack));

    const optStack = this.colStack();
    const check = (label: string, on: boolean, what: "printGridlines" | "printHeadings"): HTMLButtonElement => {
      const b = this.smallLabeledBtn(on ? Icons.checkOn : Icons.checkOff, label, pl({ kind: "toggle", what }));
      b.classList.toggle("active", on);
      b.title = on ? `${label}: печатаются` : `${label}: не печатаются`;
      return b;
    };
    optStack.append(
      check("Печатать сетку", ps?.custom ? ps.printGridlines : true, "printGridlines"),
      check("Печатать номера строк и столбцов", Boolean(ps?.printHeadings), "printHeadings")
    );
    this.contentEl.appendChild(this.group("Параметры листа", optStack));

    const prRow = this.rowBox();
    prRow.append(
      this.largeBtn(Icons.pageSetupLg, "Все\nпараметры", "Поля в сантиметрах, центрирование, масштаб", pl({ kind: "pageSetup" })),
      this.largeBtn(Icons.previewLg, "Просмотр\nи печать", "Предварительный просмотр, печать и PDF (Cmd/Ctrl+P)", pl({ kind: "preview" }))
    );
    this.contentEl.appendChild(this.group("Печать", prRow));

    const arrRow = this.rowBox();
    arrRow.append(
      menuBtn(Icons.bringFrontLg, "На передний\nплан ▾", "Переместить выбранные фигуры вперёд или на самый передний план", "arrangeFront"),
      menuBtn(Icons.sendBackLg, "На задний\nплан ▾", "Переместить выбранные фигуры назад или на самый задний план", "arrangeBack"),
      menuBtn(Icons.alignObjLg, "Выровнять ▾", "Выровнять или распределить выделенные фигуры (Ctrl+клик)", "arrangeAlign"),
      menuBtn(Icons.groupObjLg, "Группи-\nровать ▾", "Объединить выделенные фигуры в группу или разгруппировать", "arrangeGroup")
    );
    this.contentEl.appendChild(this.group("Упорядочить", arrRow));
  }

  private renderFormulasTab(): void {
    const libRow = this.rowBox();
    libRow.append(
      this.largeBtn(Icons.fxLg, "Вставить\nфункцию", "Мастер функций с поиском и предпросмотром (fx)", () => { this.actions.onOpenInsertFunction(); }),
      this.largeBtn(Icons.autoSum, "Авто-\nсумма", "Вставить SUM (Alt+=)", () => { this.actions.onAutoSum(); })
    );

    // 8 category dropdown menus sourced from FORMULA_CATEGORIES (single source of truth).
    for (let i = 0; i < FORMULA_CATEGORIES.length; i += 3) {
      const stack = this.colStack();
      for (const cat of FORMULA_CATEGORIES.slice(i, i + 3)) {
        const btn = this.smallLabeledBtn(Icons.fxLg, `${cat.label} ▾`, () => {
          this.openMenu(
            btn,
            cat.items.map((item) => ({
              label: item.ruName ? `${item.ruName} (${item.name})` : item.name,
              shortcut: item.desc.slice(0, 34),
              onClick: () => {
                const insertName = item.ruName ?? item.name;
                this.actions.onInsertFormulaTemplate(`=${insertName}(`);
              }
            }))
          );
        });
        stack.appendChild(btn);
      }
      libRow.appendChild(stack);
    }
    this.contentEl.appendChild(this.group("Библиотека функций", libRow));

    const nameRow = this.rowBox();
    nameRow.append(
      this.largeBtn(Icons.namesLg, "Диспетчер\nимён", "Именованные диапазоны и константы", () => { this.actions.onOpenPanel("names"); })
    );
    const nameStack = this.colStack();
    const useNameBtn = this.smallLabeledBtn(Icons.namesLg, "Использовать в формуле ▾", () => {
      this.actions.onOpenUseInFormula(useNameBtn);
    });
    nameStack.append(
      useNameBtn,
      this.smallLabeledBtn(Icons.tableLg, "Создать из выделенного", () => { this.actions.onCreateNamesFromSelection(); })
    );
    nameRow.appendChild(nameStack);
    this.contentEl.appendChild(this.group("Определённые имена", nameRow));

    const auditRow = this.rowBox();
    this.traceBtn = this.largeBtn(Icons.traceLg, "Зависи-\nмости", "Показать влияющие и зависимые ячейки стрелками", () => {
      const on = this.actions.onToggleTrace();
      this.traceBtn?.classList.toggle("active", on);
    });
    this.showFormulasBtn = this.largeBtn(Icons.fxLg, "Показать\nформулы", "Показать формулы вместо значений (Ctrl+`)", () => {
      const on = this.actions.onToggleShowFormulas();
      this.showFormulasBtn?.classList.toggle("active", on);
    });
    const auditStack = this.colStack();
    auditStack.append(
      this.smallLabeledBtn(Icons.toolsLg, "Проверка ошибок", () => { this.actions.onOpenPanel("errors"); }),
      this.smallLabeledBtn(Icons.fxLg, "Вычислить формулу", () => { this.actions.onEvaluateFormula(); }),
      this.smallLabeledBtn(Icons.traceLg, "Окно контрольного знач.", () => { this.actions.onOpenPanel("watch"); })
    );
    auditRow.append(this.traceBtn, this.showFormulasBtn, auditStack);
    this.contentEl.appendChild(this.group("Зависимости формул", auditRow));

    const calcRow = this.rowBox();
    calcRow.append(
      this.largeBtn(Icons.recalcLg, "Пересчи-\nтать (F9)", "Принудительный пересчёт книги", () => { this.actions.onRecalcNow(); })
    );
    this.autoRecalcBtn = this.largeBtn(Icons.toolsLg, "Авто-\nрасчёт", "Автоматический / ручной пересчёт", () => {
      this.actions.onToggleAutoRecalc();
    });
    calcRow.appendChild(this.autoRecalcBtn);
    this.contentEl.appendChild(this.group("Вычисления", calcRow));
  }

  private renderDataTab(): void {
    const etlRow = this.rowBox();
    etlRow.append(
      this.largeBtn(Icons.csvImportLg, "Из CSV", "Мастер импорта CSV/TSV: кодировка, разделитель, типы столбцов (текст для ИНН и счетов), пропуск строк", () => { this.actions.onImportCSV(); }),
      this.largeBtn(Icons.sqlLg, "SQL-\nзапрос", "Выполнить SQL над листами книги", () => { this.actions.onOpenPanel("sql"); }),
      this.largeBtn(Icons.etlLg, "ETL /\nJoin", "Unpivot, объединение листов, итерации", () => { this.actions.onOpenPanel("etl"); })
    );
    this.contentEl.appendChild(this.group("Преобразование (ETL)", etlRow));

    const accRow = this.rowBox();
    accRow.append(
      this.largeBtn(Icons.bank1CLg, "Выписка\n1С", "Импорт банковской выписки в формате 1CClientBankExchange (Windows-1251 / UTF-8)", () => { this.actions.onImport1CBank(); }),
      this.largeBtn(Icons.templateLg, "Отчёт 1С\n→ таблица", "Отчёт из 1С (.xls, .xlsx): найти шапку и итоги, числа из текста — в плоскую таблицу на новом листе", () => { this.actions.on1CReport(); }),
      this.largeBtn(Icons.edoXmlLg, "XML\nЭДО", "Импорт первичных документов ЭДО из XML: УПД, счёт-фактура, акт", () => { this.actions.onImportEDOXML(); }),
      this.largeBtn(Icons.reconcileLg, "Акт\nсверки", "Сверка двух таблиц по ИНН, документу и контрагенту (с нечётким совпадением)", () => { this.actions.onReconcileSheets(); }),
      this.largeBtn(Icons.templateLg, "Шаблоны\nБУ", "Готовые бухгалтерские шаблоны с формулами: АО-1, Табель, Отпускные, ОСВ, Амортизация, Кредит", () => { this.actions.onOpenTemplates(); })
    );
    this.contentEl.appendChild(this.group("Бухгалтерия и 1С", accRow));

    const sfRow = this.rowBox();
    const sortStack = this.colStack();
    sortStack.append(
      this.smallLabeledBtn(Icons.sortAsc, "От А до Я", () => { this.actions.onSort(false); }),
      this.smallLabeledBtn(Icons.sortDesc, "От Я до А", () => { this.actions.onSort(true); }),
      this.smallLabeledBtn(Icons.toolsLg, "Настраиваемая сорт...", () => { this.actions.onOpenMultiSort(); })
    );
    sfRow.append(
      sortStack,
      this.largeBtn(Icons.filterLg, "Фильтр", "Включить / выключить автофильтр", () => { this.actions.onToggleFilter(); }),
      this.largeBtn(Icons.clearFmt, "Сбросить\nфильтр", "Очистить все фильтры на листе", () => { this.actions.onClearFilter(); }),
      this.largeBtn(Icons.advFilterLg, "Дополни-\nтельно", "Расширенный фильтр: условия из диапазона, копирование результата, уникальные записи", () => { this.actions.onAdvancedFilter(); })
    );
    this.contentEl.appendChild(this.group("Сортировка и фильтр", sfRow));

    const toolsRow = this.rowBox();
    toolsRow.append(
      this.largeBtn(Icons.flashFillLg, "Мгновенное\nзаполнение", "Заполнить столбец по образцу в первых ячейках (Ctrl+E)", () => { this.actions.onFlashFill(); }),
      this.largeBtn(Icons.consolidateLg, "Консоли-\nдация", "Свести несколько диапазонов (в том числе с разных листов) в одну таблицу", () => { this.actions.onConsolidate(); }),
      this.largeBtn(Icons.dataTableLg, "Таблица\nданных", "Анализ «что если»: подставить ряд значений в ячейку и увидеть, как меняются формулы", () => { this.actions.onDataTable(); }),
      this.largeBtn(Icons.scenarioLg, "Сценарии", "Диспетчер сценариев: наборы значений для ячеек, показ и сравнительный отчёт", () => { this.actions.onScenarios(); }),
      this.largeBtn(Icons.forecastLg, "Лист\nпрогноза", "Создать новый лист с прогнозом FORECAST.ETS, доверительным интервалом и графиком", () => { this.actions.onForecastSheet(); }),
      this.largeBtn(Icons.solverLg, "Поиск\nрешения", "Подобрать значения переменных для максимума, минимума или цели с ограничениями", () => { this.actions.onSolver(); }),
      this.largeBtn(Icons.validationLg, "Проверка\nданных", "Выпадающие списки и ограничения ввода", () => { this.actions.onOpenPanel("validation"); }),
      this.largeBtn(Icons.toolsLg, "Анализ и\nочистка", "Подбор параметра, дубликаты, текст по столбцам", () => { this.actions.onOpenPanel("tools"); })
    );
    this.contentEl.appendChild(this.group("Работа с данными", toolsRow));

    const grpRow = this.rowBox();
    grpRow.append(
      this.largeBtn(Icons.groupLg, "Групп.\nстроки", "Свернуть/развернуть группу строк (+/-)", () => { this.actions.onGroupRows(); }),
      this.largeBtn(Icons.groupLg, "Групп.\nстолбцы", "Свернуть/развернуть группу столбцов (+/-)", () => { this.actions.onGroupCols(); }),
      this.largeBtn(Icons.subtotalLg, "Промежут.\nитоги", "Итог после каждой группы строк и общий итог, со сворачиванием", () => { this.actions.onSubtotals(); })
    );
    this.contentEl.appendChild(this.group("Структура", grpRow));

    const getRow = this.rowBox();
    getRow.append(
      this.largeBtn(Icons.jsonLg, "Из JSON\n/ XML", "Импорт JSON, JSON Lines или XML: вложенные поля — отдельными столбцами", () => { this.actions.onImportData(); }),
      this.largeBtn(Icons.webLg, "Из интер-\nнета", "Загрузить JSON, XML или CSV по ссылке; Google Таблицы — по ссылке с открытым доступом", () => { this.actions.onImportURL(); })
    );
    this.contentEl.appendChild(this.group("Получить данные", getRow));

    const anRow = this.rowBox();
    anRow.append(
      this.largeBtn(Icons.profileLg, "Профиль\nстолбца", "Тип, пустые, уникальные, минимум и максимум, распределение и выбросы", () => { this.actions.onProfileColumn(); }),
      this.largeBtn(Icons.fixTypesLg, "Исправить\nтипы", "Числа и даты, сохранённые как текст, — в числа и даты; лишние пробелы — убрать", () => { this.actions.onFixTypes(); }),
      this.largeBtn(Icons.regexLg, "Разбить по\nшаблону", "Разделить столбец по регулярному выражению или вынуть из текста нужные части", () => { this.actions.onRegexSplit(); }),
      this.largeBtn(Icons.descStatsLg, "Описат.\nстатистика", "Среднее, медиана, отклонение, эксцесс и другое для каждого столбца — на новом листе", () => { this.actions.onDescriptiveStats(); }),
      this.largeBtn(Icons.regressionLg, "Регрессия", "Линейная регрессия: R², дисперсионный анализ, коэффициенты и P-значения", () => { this.actions.onRegression(); })
    );
    this.contentEl.appendChild(this.group("Анализ", anRow));
  }

  private renderReviewTab(): void {
    const proofRow = this.rowBox();
    proofRow.append(
      this.largeBtn(Icons.spellLg, "Орфо-\nграфия", "Проверить правописание текста на листе (F7)", () => { this.actions.onSpellcheck(); }),
      this.largeBtn(Icons.statsLg, "Статистика\nкниги", "Число листов, ячеек с данными, формул, таблиц, сводных, диаграмм и примечаний", () => { this.actions.onWorkbookStats(); })
    );
    this.contentEl.appendChild(this.group("Правописание", proofRow));

    const cmRow = this.rowBox();
    cmRow.append(
      this.largeBtn(Icons.commentLg, "Создать\nпримеч.", "Добавить или редактировать примечание", () => { this.actions.onEditComment(); })
    );
    const cmStack = this.colStack();
    const showAllBtn = this.smallLabeledBtn(Icons.commentLg, "Показать все", () => {
      this.showAllComments = this.actions.onToggleShowAllComments();
      showAllBtn.classList.toggle("active", this.showAllComments);
    });
    showAllBtn.classList.toggle("active", this.showAllComments);
    cmStack.append(
      this.smallLabeledBtn(Icons.undo, "Предыдущее", () => { this.actions.onNavigateComment(-1); }),
      this.smallLabeledBtn(Icons.redo, "Следующее", () => { this.actions.onNavigateComment(1); }),
      showAllBtn
    );
    cmRow.append(
      cmStack,
      this.largeBtn(Icons.clearFmt, "Удалить\nвсе", "Удалить все примечания на текущем листе", () => { this.actions.onDeleteAllComments(); })
    );
    this.contentEl.appendChild(this.group("Примечания", cmRow));

    const protRow = this.rowBox();
    this.protectBookBtn = this.largeBtn(
      Icons.protectBookLg,
      "Защитить\nкнигу",
      "Заблокировать структуру книги (добавление, удаление, переименование и перемещение листов)",
      () => { this.actions.onToggleProtectWorkbook(); }
    );
    this.protectBookBtn.classList.toggle("active", Boolean(this.meta?.workbookProtected));
    protRow.append(
      this.largeBtn(Icons.shieldLg, "Защитить\nлист", "Заблокировать редактирование формул", () => { this.actions.onProtectSheet(true); }),
      this.largeBtn(Icons.lock, "Снять\nзащиту", "Разрешить редактирование всех ячеек", () => { this.actions.onProtectSheet(false); }),
      this.largeBtn(Icons.validationLg, "Разблок.\nячейки", "Пометить выделение как поля ввода", () => { this.actions.onUnlockSelection(); }),
      this.protectBookBtn
    );
    this.contentEl.appendChild(this.group("Защита", protRow));

    const diffRow = this.rowBox();
    diffRow.append(
      this.largeBtn(Icons.diffLg, "Сравнить\nлисты", "Построчный Diff двух листов", () => { this.actions.onOpenPanel("etl"); })
    );
    this.contentEl.appendChild(this.group("Сравнение", diffRow));
  }

  private renderViewTab(): void {
    const modeRow = this.rowBox();
    this.normalViewBtn = this.largeBtn(
      Icons.normalViewLg,
      "Обычный",
      "Обычный режим просмотра листа",
      () => {
        this.pageBreakMode = false;
        this.actions.onSetPageBreakMode(false);
        this.normalViewBtn?.classList.add("active");
        this.pageBreakBtn?.classList.remove("active");
      }
    );
    this.pageBreakBtn = this.largeBtn(
      Icons.pageBreakLg,
      "Страничный\nрежим",
      "Показать границы страниц печати, приглушить непечатаемую область и перетаскивать разрывы страниц",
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
    this.contentEl.appendChild(this.group("Режимы просмотра", modeRow));

    const showRow = this.rowBox();
    const showStack1 = this.colStack();
    this.gridlinesBtn = this.smallLabeledBtn(Icons.borders, "Сетка", () => {
      this.showGridlines = this.actions.onToggleGridlines();
      this.gridlinesBtn?.classList.toggle("active", this.showGridlines);
    });
    this.gridlinesBtn.classList.toggle("active", this.showGridlines);
    const hdrBtn = this.smallLabeledBtn(Icons.tableLg, "Заголовки", () => {
      this.showHeaders = this.actions.onToggleHeaders();
      hdrBtn.classList.toggle("active", this.showHeaders);
    });
    hdrBtn.classList.toggle("active", this.showHeaders);
    showStack1.append(this.gridlinesBtn, hdrBtn);

    const showStack2 = this.colStack();
    this.formulaBarBtn = this.smallLabeledBtn(Icons.fxLg, "Строка формул", () => {
      this.showFormulaBar = this.actions.onToggleFormulaBar();
      this.formulaBarBtn?.classList.toggle("active", this.showFormulaBar);
    });
    this.formulaBarBtn.classList.toggle("active", this.showFormulaBar);
    this.statusBarBtn = this.smallLabeledBtn(Icons.statsLg, "Строка состояния", () => {
      this.showStatusBar = this.actions.onToggleStatusBar();
      this.statusBarBtn?.classList.toggle("active", this.showStatusBar);
    });
    this.statusBarBtn.classList.toggle("active", this.showStatusBar);
    showStack2.append(this.formulaBarBtn, this.statusBarBtn);

    showRow.append(showStack1, showStack2);
    this.contentEl.appendChild(this.group("Отображение", showRow));

    const frRow = this.rowBox();
    frRow.append(
      this.largeBtn(Icons.freezeLg, "Закрепить\nобласти", "Закрепить строки и столбцы по активной ячейке", () => { this.actions.onFreezeAtActive(); })
    );
    const frStack = this.colStack();
    frStack.append(
      this.smallLabeledBtn(Icons.insertRow, "Закрепить 1 строку", () => { this.actions.onFreezeTopRow(); }),
      this.smallLabeledBtn(Icons.insertCol, "Закрепить 1 столбец", () => { this.actions.onFreezeFirstCol(); }),
      this.smallLabeledBtn(Icons.clearFmt, "Снять закрепление", () => { this.actions.onUnfreeze(); })
    );
    this.splitBtn = this.largeBtn(
      Icons.splitLg,
      "Разделить\nокно",
      "Разделить лист на 2 или 4 независимо прокручиваемые области (перетащите разделитель или дважды кликните, чтобы убрать)",
      () => {
        this.splitWindow = this.actions.onToggleSplitWindow();
        this.splitBtn?.classList.toggle("active", this.splitWindow);
      }
    );
    this.splitBtn.classList.toggle("active", this.splitWindow);
    frRow.append(frStack, this.splitBtn);
    this.contentEl.appendChild(this.group("Окно", frRow));

    const zoomRow = this.rowBox();
    zoomRow.append(
      this.largeBtn(Icons.findLg, "100%", "Сбросить масштаб к 100%", () => { this.actions.onZoomReset(); }),
      this.largeBtn(Icons.zoomSelLg, "По выде-\nлению", "Подобрать масштаб так, чтобы выделенный диапазон целиком поместился в окно", () => { this.actions.onZoomToSelection(); })
    );
    const zStack = this.colStack();
    zStack.append(
      this.smallLabeledBtn(Icons.insertRow, "Увеличить (+10%)", () => { this.actions.onZoomDelta(0.1); }),
      this.smallLabeledBtn(Icons.deleteRow, "Уменьшить (-10%)", () => { this.actions.onZoomDelta(-0.1); })
    );
    zoomRow.appendChild(zStack);
    this.contentEl.appendChild(this.group("Масштаб", zoomRow));

    const macroRow = this.rowBox();
    macroRow.append(
      this.largeBtn(Icons.macroLg, "Макросы", "Консоль автоматизации (отменяемый Undo-батч)", () => { this.actions.onOpenPanel("macro"); })
    );
    this.contentEl.appendChild(this.group("Макросы", macroRow));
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
    backBtn.textContent = "← Назад к таблице";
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

    addItem(Icons.about, "Сведения", "Книга и последние файлы", () => undefined, "info");
    addItem(Icons.history, "История версий", "Открыть, сравнить, вернуть", () => undefined, "versions");

    addItem(Icons.fileNew, "Создать", "Новая пустая книга", () => { this.actions.onNew(); });
    addItem(Icons.fileNew, "Новое окно", "Ещё одна книга в отдельном окне", () => { this.actions.onNewWindow(); });
    addItem(Icons.templateLg, "Из шаблона", "АО-1, Табель, Отпускные, ОСВ, Амортизация, Кредит", () => { this.actions.onOpenTemplates(); });
    addItem(Icons.fileOpen, "Открыть...", "Открыть .xlsx, .csv или .tsv", () => { this.actions.onOpen(); });
    addItem(Icons.save, "Сохранить", "Сохранить текущую книгу", () => { this.actions.onSave(); });
    addItem(Icons.save, "Сохранить как...", "Экспорт в .xlsx или .csv", () => { this.actions.onSaveAs(); });
    addItem(Icons.lock, "Защитить паролем", "Зашифрованный .xlsx (AES)", () => { this.actions.onOpenPanel("etl"); });
    addItem(Icons.print, "Печать / PDF", "Настройки печати и экспорт в PDF", () => { this.actions.onPrint(); });
    addItem(Icons.settings, "Параметры", "Вид, формулы, правка, сохранение", () => undefined, "settings");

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
