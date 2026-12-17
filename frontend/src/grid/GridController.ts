import type { BackendAPI } from "../bridge/api";
import type { CellStyle, EnterMove, ImageSpec, MutationResponse, PageSetup, SelectionStats, TraceResult, WorkbookMeta } from "../bridge/types";
import { ContextMenu } from "../ui/ContextMenu";
import { openConfirmModal, openFormulaAutocorrectModal, openInputModal, openInsertDeleteDialog } from "../ui/Modal";
import { openPasteSpecialModal } from "../ui/ExcelDialogs";
import {
  CanvasRenderer,
  computeVisibleLayout,
  type FormulaHighlight,
  readThemeFromCSS,
  type RenderState,
  SPLIT_BAR_SIZE,
  type VisibleLayout
} from "./CanvasRenderer";
import {
  type CellPos,
  type CellRange,
  cellToA1,
  clampCell,
  MAX_COLS,
  MAX_ROWS,
  normalizeRange,
  parseA1
} from "./coords";
import { computePageBreakLayout, movePageBreak, type PrintAreaRect } from "./PageBreakPreview";
import {
  COL_HEADER_HEIGHT,
  DEFAULT_COL_WIDTH,
  DEFAULT_ROW_HEIGHT,
  type OverlayViewport,
  ROW_HEADER_WIDTH,
  ViewportCache
} from "./ViewportCache";
import { VirtualScrollbars } from "./VirtualScrollbars";

const REF_COLORS = ["#2563eb", "#dc2626", "#16a34a", "#9333ea", "#ea580c", "#0891b2"];

export interface GridCallbacks {
  onSelectionChange(active: CellPos, selection: CellRange, rawInput: string, style: CellStyle): void;
  onStatsChange(stats: SelectionStats): void;
  onMetaChange(meta: WorkbookMeta): void;
  onEditorInput(value: string): void;
  onZoomChange(zoom: number): void;
  onSaveRequested(): void;
  onOpenRequested(): void;
  onFindRequested(): void;
  onGoToRequested(): void;
  onSpellcheckRequested(): void;
  onPrintRequested(): void;
  onFormatCellsRequested(): void;
  onFlashFillRequested(): void;
  onFilterHeaderClicked(col: number, screenX: number, screenY: number): void;
  onImagesChange(images: ImageSpec[]): void;
  onViewportTransform?(vp: OverlayViewport): void;
  onPageSetupChange?(ps: PageSetup): void;
  onSplitChange?(active: boolean): void;
  onCellDoubleClick?(row: number, col: number): boolean;
  /** Keyboard shortcuts handled by the shell (formatting, sheets, palette). */
  onShortcut?(action: ShortcutAction): void;
  /** Status bar mode text ("" = ready). */
  onModeText?(text: string): void;
  onError(message: string): void;
}

export type ShortcutAction =
  | "bold" | "italic" | "underline" | "strike"
  | "nextSheet" | "prevSheet" | "newSheet" | "newWorkbook"
  | "comment" | "commandPalette" | "findReplace" | "repeat"
  | "sortAsc" | "sortDesc" | "toggleFilter" | "clearFilter"
  | { numFmt: string };

/** Excel number-format shortcuts Ctrl+Shift+<digit> (by physical key, so they work on any layout). */
export const NUMFMT_SHORTCUTS: Record<string, string> = {
  Digit1: "#,##0.00",
  Digit2: "h:mm AM/PM",
  Digit3: "d-mmm-yy",
  Digit4: "$#,##0.00",
  Digit5: "0%",
  Digit6: "0.00E+00",
  Backquote: ""
};

type DragMode =
  | { kind: "none" }
  | { kind: "select" }
  | { kind: "formulaPick"; anchor: CellPos; insertAt: number }
  | { kind: "fill"; src: CellRange }
  | { kind: "move"; src: CellRange; offsetR: number; offsetC: number }
  | { kind: "resizeCol"; col: number; startX: number; origW: number }
  | { kind: "resizeRow"; row: number; startY: number; origH: number }
  | { kind: "split"; axis: "x" | "y" | "both" }
  | { kind: "pageBreak"; axis: "row" | "col"; oldIndex: number; currentIndex: number; area: PrintAreaRect };

export class GridController {
  private readonly host: HTMLElement;
  private readonly canvas: HTMLCanvasElement;
  private readonly ctx: CanvasRenderingContext2D;
  private readonly editor: HTMLTextAreaElement;

  /** The in-cell editor element, so other components (formula autocomplete) can attach to it. */
  getEditorElement(): HTMLTextAreaElement {
    return this.editor;
  }

  private readonly tooltip: HTMLDivElement;
  private readonly dropdownMenu: HTMLDivElement;
  private readonly scrollbars: VirtualScrollbars;
  private readonly contextMenu = new ContextMenu();
  private readonly api: BackendAPI;
  private readonly cb: GridCallbacks;
  private readonly renderer = new CanvasRenderer();
  readonly cache = new ViewportCache();

  state: RenderState = {
    width: 800,
    height: 600,
    zoom: 1,
    showFormulas: false,
    showGridlines: true,
    showHeaders: true,
    topRow: 0,
    leftCol: 0,
    active: { r: 0, c: 0 },
    selection: { r1: 0, c1: 0, r2: 0, c2: 0 },
    extraSelections: [],
    copyRange: null,
    fillPreview: null,
    formulaHighlights: [],
    trace: null,
    resizeGuideX: null,
    resizeGuideY: null
  };

  private layout: VisibleLayout = { rows: [], cols: [] };
  private drag: DragMode = { kind: "none" };
  private editing = false;
  private editingCell: CellPos = { r: 0, c: 0 };
  private suppressBlur = false;
  private rafScheduled = false;
  private fetchInFlight = false;
  private pendingFetch = false;
  private wheelAccX = 0;
  private wheelAccY = 0;
  private primaryMod: "Ctrl" | "Meta" = "Ctrl";
  private lastCopyOrigin: CellPos | null = null;
  private lastCopiedTSV = "";
  private lastCopiedRawTSV = "";
  private lastCopySheetId = "";
  private pendingCutRange: { sheetId: string; r1: number; c1: number; r2: number; c2: number } | null = null;
  private formatPainterSource: CellPos | null = null;
  private backgroundDataURL = "";
  private keymapPreset = "default";
  private customShortcuts: Record<string, string> = {};

  constructor(
    container: HTMLElement,
    api: BackendAPI,
    cb: GridCallbacks,
    primaryMod: "Ctrl" | "Meta"
  ) {
    this.host = container;
    this.api = api;
    this.cb = cb;
    this.primaryMod = primaryMod;

    this.canvas = document.createElement("canvas");
    this.canvas.className = "og-grid-canvas";
    this.canvas.tabIndex = 0;
    container.appendChild(this.canvas);

    const ctx = this.canvas.getContext("2d");
    if (!ctx) throw new Error("2D canvas context unavailable");
    this.ctx = ctx;

    this.editor = document.createElement("textarea");
    this.editor.rows = 1;
    this.editor.className = "og-inline-editor";
    this.editor.style.display = "none";
    container.appendChild(this.editor);

    this.tooltip = document.createElement("div");
    this.tooltip.className = "og-comment-tooltip";
    this.tooltip.style.display = "none";
    container.appendChild(this.tooltip);

    this.dropdownMenu = document.createElement("div");
    this.dropdownMenu.className = "og-val-dropdown";
    this.dropdownMenu.style.display = "none";
    container.appendChild(this.dropdownMenu);

    this.scrollbars = new VirtualScrollbars(container, {
      onScrollRow: (r) => {
        this.state.topRow = r;
        this.scheduleRender();
        void this.refreshViewport(false);
      },
      onScrollCol: (c) => {
        this.state.leftCol = c;
        this.scheduleRender();
        void this.refreshViewport(false);
      }
    });

    const ro = new ResizeObserver((entries) => {
      const rect = entries[0]?.contentRect;
      if (!rect) return;
      this.resizeCanvas(rect.width, rect.height);
    });
    ro.observe(container);

    this.bindEvents();
  }

  armFormatPainter(): void {
    this.formatPainterSource = { ...this.state.active };
    this.canvas.style.cursor = "copy";
  }

  setZoom(nextZoom: number): void {
    const clamped = Math.max(0.25, Math.min(4.0, Math.round(nextZoom * 20) / 20));
    if (clamped === this.state.zoom) return;
    this.state.zoom = clamped;
    const rect = this.host.getBoundingClientRect();
    this.resizeCanvas(rect.width, rect.height);
    this.cb.onZoomChange(clamped);
  }

  zoomToSelection(): void {
    const sel = this.getActiveSelection();
    let selW = 0;
    for (let c = sel.c1; c <= sel.c2; c++) selW += Math.max(0, this.cache.getColWidth(c));
    let selH = 0;
    for (let r = sel.r1; r <= sel.r2; r++) selH += Math.max(0, this.cache.getRowHeight(r));
    if (selW <= 0 || selH <= 0) return;

    const headerW = this.state.showHeaders ? ROW_HEADER_WIDTH : 0;
    const headerH = this.state.showHeaders ? COL_HEADER_HEIGHT : 0;
    const rect = this.host.getBoundingClientRect();
    const cssW = Math.max(100, Math.floor(rect.width) - 12);
    const cssH = Math.max(100, Math.floor(rect.height) - 12);
    const pad = 12;
    const fitW = cssW / (selW + headerW + pad);
    const fitH = cssH / (selH + headerH + pad);
    const target = Math.max(0.25, Math.min(4.0, Math.min(fitW, fitH)));

    if (sel.r1 >= this.cache.freezeRows) this.state.topRow = sel.r1;
    if (sel.c1 >= this.cache.freezeCols) this.state.leftCol = sel.c1;
    this.setZoom(target);
    this.scheduleRender();
    void this.refreshViewport(false);
  }

  setPageSetup(ps: PageSetup | null): void {
    this.state.pageSetup = ps;
    if (this.state.pageBreakMode) this.scheduleRender();
  }

  setBackground(dataURL: string | undefined): void {
    const next = dataURL ?? "";
    if (next === this.backgroundDataURL) return;
    this.backgroundDataURL = next;
    if (!next) {
      this.state.backgroundImage = null;
      this.scheduleRender();
      return;
    }
    const img = new Image();
    img.onload = () => {
      if (this.backgroundDataURL === next) {
        this.state.backgroundImage = img;
        this.scheduleRender();
      }
    };
    img.src = next;
  }

  setPageBreakMode(on: boolean): void {
    if (Boolean(this.state.pageBreakMode) === on) return;
    this.state.pageBreakMode = on;
    this.state.breakDragGuide = null;
    this.scheduleRender();
  }

  setKeymapConfig(preset: string, customShortcuts?: Record<string, string>): void {
    this.keymapPreset = preset === "excel" ? "excel" : "default";
    this.customShortcuts = customShortcuts ? { ...customShortcuts } : {};
  }

  isPageBreakMode(): boolean {
    return Boolean(this.state.pageBreakMode);
  }

  isSplitWindow(): boolean {
    return Boolean(this.state.split);
  }

  toggleSplitWindow(): boolean {
    if (this.state.split) {
      this.state.split = null;
      this.cb.onSplitChange?.(false);
      this.scheduleRender();
      return false;
    }
    const headerW = this.state.showHeaders ? ROW_HEADER_WIDTH : 0;
    const headerH = this.state.showHeaders ? COL_HEADER_HEIGHT : 0;
    const act = this.state.active;
    const rowSlot = this.layout.rows.find((s) => s.index === act.r);
    const colSlot = this.layout.cols.find((s) => s.index === act.c);

    let splitX = 0;
    let splitY = 0;
    if (act.r > this.state.topRow && rowSlot && rowSlot.pos > headerH + 24 && rowSlot.pos < this.state.height - 24) {
      splitY = Math.round(rowSlot.pos);
    }
    if (act.c > this.state.leftCol && colSlot && colSlot.pos > headerW + 24 && colSlot.pos < this.state.width - 24) {
      splitX = Math.round(colSlot.pos);
    }
    // If active cell is at top-left (e.g. A1), create a centered 4-pane split like Excel.
    if (splitX === 0 && splitY === 0) {
      splitX = Math.round(headerW + (this.state.width - headerW) / 2);
      splitY = Math.round(headerH + (this.state.height - headerH) / 2);
    }

    if (this.cache.freezeRows > 0 || this.cache.freezeCols > 0) {
      void this.api.SetFreezePanes(this.cache.sheetId, 0, 0).then((r) => {
        this.handleMutation(r);
      });
    }

    this.state.split = {
      splitX,
      splitY,
      paneTopRow: this.state.topRow,
      paneLeftCol: this.state.leftCol
    };
    this.cb.onSplitChange?.(true);
    this.scheduleRender();
    void this.refreshViewport(true);
    return true;
  }

  toggleShowFormulas(): boolean {
    this.state.showFormulas = !this.state.showFormulas;
    this.scheduleRender();
    return this.state.showFormulas;
  }

  toggleGridlines(): boolean {
    this.state.showGridlines = !this.state.showGridlines;
    this.scheduleRender();
    return this.state.showGridlines;
  }

  toggleHeaders(): boolean {
    this.state.showHeaders = !this.state.showHeaders;
    this.scheduleRender();
    return this.state.showHeaders;
  }

  toggleShowAllComments(): boolean {
    this.state.showAllComments = !this.state.showAllComments;
    this.scheduleRender();
    return this.state.showAllComments;
  }

  focusCanvas(): void {
    this.canvas.focus();
  }

  setTrace(trace: TraceResult | null): void {
    this.state.trace = trace;
    this.scheduleRender();
  }

  setSheet(sheetId: string): void {
    this.cache.sheetId = sheetId;
    this.cache.clear();
    this.state.topRow = 0;
    this.state.leftCol = 0;
    this.state.active = { r: 0, c: 0 };
    this.state.selection = { r1: 0, c1: 0, r2: 0, c2: 0 };
    this.state.extraSelections = [];
    this.state.copyRange = null;
    this.pendingCutRange = null;
    this.state.formulaHighlights = [];
    this.state.split = null;
    this.state.breakDragGuide = null;
    this.cb.onSplitChange?.(false);
    this.dropdownMenu.style.display = "none";
    void this.refreshViewport(true);
    void this.notifySelection();
  }

  jumpTo(pos: CellPos): void {
    const p = clampCell(pos.r, pos.c);
    this.state.active = p;
    this.state.selection = { r1: p.r, c1: p.c, r2: p.r, c2: p.c };
    this.ensureCellVisible(p);
    this.scheduleRender();
    void this.notifySelection();
  }

  /** Captures the active cell and top/left scroll offsets for restoring tab view state. */
  getViewState(): { row: number; col: number; scrollTop: number; scrollLeft: number } {
    return {
      row: this.state.active.r,
      col: this.state.active.c,
      scrollTop: this.state.topRow,
      scrollLeft: this.state.leftCol
    };
  }

  /** Restores active cell and scroll offsets captured by getViewState(). */
  restoreViewState(st: { row: number; col: number; scrollTop: number; scrollLeft: number }): void {
    const p = clampCell(st.row, st.col);
    this.state.active = p;
    this.state.selection = { r1: p.r, c1: p.c, r2: p.r, c2: p.c };
    this.state.extraSelections = [];
    this.state.topRow = Math.max(0, Math.min(MAX_ROWS - 1, Math.round(st.scrollTop)));
    this.state.leftCol = Math.max(0, Math.min(MAX_COLS - 1, Math.round(st.scrollLeft)));
    void this.refreshViewport(true);
    this.scheduleRender();
    void this.notifySelection();
  }

  /** Top-left pixel of a cell inside the grid host, or null when it is scrolled out of view. */
  cellScreenPos(r: number, c: number): { x: number; y: number } | null {
    const layout = computeVisibleLayout(this.cache, this.state);
    const row = layout.rows.find((s) => s.index === r);
    const col = layout.cols.find((s) => s.index === c);
    return row && col ? { x: col.pos, y: row.pos } : null;
  }

  /** Top-left sheet-space pixel of cell (r, c), independent of current scroll and zoom. */
  cellSheetPos(r: number, c: number): { x: number; y: number } {
    let x = ROW_HEADER_WIDTH + c * DEFAULT_COL_WIDTH;
    for (const [ci, w] of this.cache.colWidths) {
      if (ci >= 0 && ci < c) x += w - DEFAULT_COL_WIDTH;
    }
    let y = COL_HEADER_HEIGHT + r * DEFAULT_ROW_HEIGHT;
    for (const [ri, h] of this.cache.rowHeights) {
      if (ri >= 0 && ri < r) y += h - DEFAULT_ROW_HEIGHT;
    }
    return { x, y };
  }

  /** Returns the current sheet-to-screen scroll/zoom transform for anchored floating overlays. */
  getOverlayViewport(): OverlayViewport {
    const startRow = Math.max(this.state.topRow, this.cache.freezeRows);
    let scrollY = (startRow - this.cache.freezeRows) * DEFAULT_ROW_HEIGHT;
    for (const [r, h] of this.cache.rowHeights) {
      if (r >= this.cache.freezeRows && r < startRow) {
        scrollY += h - DEFAULT_ROW_HEIGHT;
      }
    }
    const startCol = Math.max(this.state.leftCol, this.cache.freezeCols);
    let scrollX = (startCol - this.cache.freezeCols) * DEFAULT_COL_WIDTH;
    for (const [c, w] of this.cache.colWidths) {
      if (c >= this.cache.freezeCols && c < startCol) {
        scrollX += w - DEFAULT_COL_WIDTH;
      }
    }
    return {
      scrollX,
      scrollY,
      zoom: this.state.zoom,
      headerW: this.state.showHeaders ? ROW_HEADER_WIDTH : 0,
      headerH: this.state.showHeaders ? COL_HEADER_HEIGHT : 0
    };
  }

  /** Selection clipped to the used range when whole columns/rows are selected (data operations). */
  getActiveSelection(): CellRange {
    return clipToUsed(normalizeRange(this.state.selection), this.cache.usedEndRow, this.cache.usedEndCol);
  }

  /** Raw selection, up to row 1 048 576 / column XFD (formatting applies to whole lines). */
  getFullSelection(): CellRange {
    return normalizeRange(this.state.selection);
  }

  focus(): void {
    this.canvas.focus();
  }

  /** Text shown in a cell (empty when the cell is not loaded). */
  getCellDisplay(r: number, c: number): string {
    return this.cache.getCell(r, c)?.d ?? "";
  }

  getCommentAt(r: number, c: number): string {
    return this.cache.getCell(r, c)?.cm ?? "";
  }

  getActiveCell(): CellPos {
    return { r: this.state.active.r, c: this.state.active.c };
  }

  updateFormulaHighlights(raw: string): void {
    this.state.formulaHighlights = extractFormulaHighlights(raw);
    this.scheduleRender();
  }

  /** Commits the formula bar text to the active cell, then moves the selection by (dRow, dCol). */
  async commitExternalFormulaBar(raw: string, dRow = 0, dCol = 0, fillSelection = false): Promise<void> {
    this.state.formulaHighlights = [];
    try {
      const finalRaw = await this.maybeAutocorrectFormula(raw);
      const resp = fillSelection
        ? await this.api.SetMultiSelectionInput(
            this.cache.sheetId,
            this.state.active.r,
            this.state.active.c,
            this.allSelectionRanges(),
            finalRaw
          )
        : await this.api.SetCellInput(
            this.cache.sheetId,
            this.state.active.r,
            this.state.active.c,
            finalRaw
          );
      this.handleMutation(resp);
      if (!fillSelection && (dRow !== 0 || dCol !== 0)) this.moveSelection(dRow, dCol, false);
    } catch (err) {
      this.cb.onError(String(err));
    }
    this.canvas.focus();
  }

  private allSelectionRanges(): CellRange[] {
    const out: CellRange[] = [normalizeRange(this.state.selection)];
    for (const extra of this.state.extraSelections) {
      out.push(normalizeRange(extra));
    }
    return out;
  }

  handleMutation(resp: MutationResponse): void {
    this.cb.onMetaChange(resp.meta);
    if (resp.meta.activeSheetId !== this.cache.sheetId) {
      this.setSheet(resp.meta.activeSheetId);
      return;
    }
    if (resp.fullViewport) {
      void this.refreshViewport(true);
    }
    void this.notifySelection();
  }

  async refreshViewport(force: boolean): Promise<void> {
    if (!this.cache.sheetId) return;
    const visRows = Math.ceil(this.state.height / 24) + 12;
    const visCols = Math.ceil(this.state.width / 100) + 6;
    const startRow = Math.max(0, this.state.topRow - 8);
    const endRow = Math.min(MAX_ROWS - 1, this.state.topRow + visRows);
    const startCol = Math.max(0, this.state.leftCol - 3);
    const endCol = Math.min(MAX_COLS - 1, this.state.leftCol + visCols);

    const sp = this.state.split;
    const splitNeedsExtra = Boolean(
      sp && (sp.paneTopRow !== this.state.topRow || sp.paneLeftCol !== this.state.leftCol)
    );
    if (!force && !splitNeedsExtra && !this.cache.needsFetch(startRow, endRow, startCol, endCol)) {
      this.scheduleRender();
      return;
    }

    if (this.fetchInFlight) {
      this.pendingFetch = true;
      return;
    }
    this.fetchInFlight = true;
    try {
      const resp = await this.api.GetViewport({
        sheetId: this.cache.sheetId,
        startRow,
        endRow,
        startCol,
        endCol
      });
      this.cache.applyResponse(resp, startRow, endRow, startCol, endCol);

      // Fetch any split-pane quadrants that lie outside the primary loaded window.
      if (sp) {
        const pStartRow = Math.max(0, sp.paneTopRow - 4);
        const pEndRow = Math.min(MAX_ROWS - 1, sp.paneTopRow + visRows);
        const pStartCol = Math.max(0, sp.paneLeftCol - 2);
        const pEndCol = Math.min(MAX_COLS - 1, sp.paneLeftCol + visCols);
        const extraWindows: { sr: number; er: number; sc: number; ec: number }[] = [];
        if (sp.paneTopRow !== this.state.topRow) {
          extraWindows.push({ sr: pStartRow, er: pEndRow, sc: startCol, ec: endCol });
        }
        if (sp.paneLeftCol !== this.state.leftCol) {
          extraWindows.push({ sr: startRow, er: endRow, sc: pStartCol, ec: pEndCol });
        }
        if (sp.paneTopRow !== this.state.topRow && sp.paneLeftCol !== this.state.leftCol) {
          extraWindows.push({ sr: pStartRow, er: pEndRow, sc: pStartCol, ec: pEndCol });
        }
        for (const w of extraWindows) {
          const extraResp = await this.api.GetViewport({
            sheetId: this.cache.sheetId,
            startRow: w.sr,
            endRow: w.er,
            startCol: w.sc,
            endCol: w.ec
          });
          this.cache.mergeCellsResponse(extraResp);
        }
      }

      this.cb.onImagesChange(this.cache.images);
      this.scheduleRender();
      if (force) void this.notifySelection(); // keep the formula bar in step with refreshed cells
    } finally {
      this.fetchInFlight = false;
      if (this.pendingFetch) {
        this.pendingFetch = false;
        void this.refreshViewport(true);
      }
    }
  }

  scheduleRender(): void {
    if (this.rafScheduled) return;
    this.rafScheduled = true;
    requestAnimationFrame(() => {
      this.rafScheduled = false;
      this.layout = computeVisibleLayout(this.cache, this.state);
      this.renderer.render(this.ctx, this.cache, this.state, this.layout, readThemeFromCSS());
      this.scrollbars.sync(
        this.state.topRow,
        this.state.leftCol,
        this.cache.usedEndRow,
        this.cache.usedEndCol,
        this.layout.rows.length,
        this.layout.cols.length
      );
      this.cb.onViewportTransform?.(this.getOverlayViewport());
    });
  }

  private resizeCanvas(w: number, h: number): void {
    const dpr = window.devicePixelRatio || 1;
    const cssW = Math.max(100, Math.floor(w) - 12);
    const cssH = Math.max(100, Math.floor(h) - 12);
    this.state.width = Math.floor(cssW / this.state.zoom);
    this.state.height = Math.floor(cssH / this.state.zoom);
    this.canvas.width = Math.floor(cssW * dpr);
    this.canvas.height = Math.floor(cssH * dpr);
    this.canvas.style.width = `${String(cssW)}px`;
    this.canvas.style.height = `${String(cssH)}px`;
    this.ctx.setTransform(dpr * this.state.zoom, 0, 0, dpr * this.state.zoom, 0, 0);
    void this.refreshViewport(false);
  }

  private bindEvents(): void {
    this.canvas.addEventListener("wheel", (e) => {
      e.preventDefault();
      if (e.ctrlKey || e.metaKey) {
        const delta = e.deltaY < 0 ? 0.1 : -0.1;
        this.setZoom(this.state.zoom + delta);
        return;
      }
      if (this.editing) void this.finishEdit(true);
      this.dropdownMenu.style.display = "none";
      // Trackpads send many tiny deltas; rounding each one swallows the gesture. Accumulate the
      // remainder, and follow only the dominant axis so a sideways swipe does not drift vertically.
      const rawY = e.shiftKey ? 0 : e.deltaY;
      const rawX = e.shiftKey ? (e.deltaX || e.deltaY) : e.deltaX;
      const horizontal = Math.abs(rawX) > Math.abs(rawY);
      this.wheelAccY = horizontal ? 0 : this.wheelAccY + rawY / 24;
      this.wheelAccX = horizontal || e.shiftKey ? this.wheelAccX + rawX / 50 : 0;
      const stepRows = Math.trunc(this.wheelAccY);
      const stepCols = Math.trunc(this.wheelAccX);
      this.wheelAccY -= stepRows;
      this.wheelAccX -= stepCols;
      if (stepRows === 0 && stepCols === 0) return;
      const { x, y } = this.localXY(e);
      const sp = this.state.split;
      const headerW = this.state.showHeaders ? ROW_HEADER_WIDTH : 0;
      const headerH = this.state.showHeaders ? COL_HEADER_HEIGHT : 0;
      const inTopPane = Boolean(sp && sp.splitY > headerH + 20 && y < sp.splitY);
      const inLeftPane = Boolean(sp && sp.splitX > headerW + 20 && x < sp.splitX);

      if (e.shiftKey) {
        if (inLeftPane && sp) {
          sp.paneLeftCol = Math.max(0, Math.min(MAX_COLS - 1, sp.paneLeftCol + stepCols));
        } else {
          this.state.leftCol = Math.max(0, Math.min(MAX_COLS - 1, this.state.leftCol + stepCols));
        }
      } else {
        if (inTopPane && sp) {
          sp.paneTopRow = Math.max(0, Math.min(MAX_ROWS - 1, sp.paneTopRow + stepRows));
        } else {
          this.state.topRow = Math.max(0, Math.min(MAX_ROWS - 1, this.state.topRow + stepRows));
        }
        if (inLeftPane && sp) {
          sp.paneLeftCol = Math.max(0, Math.min(MAX_COLS - 1, sp.paneLeftCol + stepCols));
        } else {
          this.state.leftCol = Math.max(0, Math.min(MAX_COLS - 1, this.state.leftCol + stepCols));
        }
      }
      this.scheduleRender();
      void this.refreshViewport(false);
    }, { passive: false });

    // Right-click Context Menu (header-aware for Column/Row headers vs. Cells)
    this.canvas.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      const { x, y } = this.localXY(e);
      const sid = this.cache.sheetId;
      const modLbl = this.primaryMod === "Meta" ? "⌘" : "Ctrl+";

      // Column header context menu
      if (this.state.showHeaders && y <= COL_HEADER_HEIGHT && x > ROW_HEADER_WIDTH) {
        const col = this.colAtX(x);
        if (col !== null) {
          const curSel = normalizeRange(this.state.selection);
          if (col < curSel.c1 || col > curSel.c2) {
            this.state.active = { r: this.state.topRow, c: col };
            this.state.selection = { r1: 0, c1: col, r2: MAX_ROWS - 1, c2: col };
            this.scheduleRender();
            void this.notifySelection();
          }
          const sel = this.getActiveSelection();
          this.contextMenu.show(e.clientX, e.clientY, [
            { label: "Cut", shortcut: `${modLbl}X`, onClick: () => { void this.cutSelection(); } },
            { label: "Copy", shortcut: `${modLbl}C`, onClick: () => { void this.copySelection(); } },
            { label: "Paste", shortcut: `${modLbl}V`, onClick: () => { void this.pasteClipboard(); } },
            { separator: true },
            {
              label: "Insert Column Left",
              onClick: () => { void this.api.InsertCols(sid, sel.c1, sel.c2 - sel.c1 + 1).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Delete Column(s)",
              danger: true,
              onClick: () => { void this.api.DeleteCols(sid, sel.c1, sel.c2 - sel.c1 + 1).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Clear Contents",
              shortcut: "Del",
              onClick: () => { void this.api.ClearRange(sid, sel.r1, sel.c1, sel.r2, sel.c2, false).then((r) => { this.handleMutation(r); }); }
            },
            { separator: true },
            {
              label: "Hide Column(s)",
              onClick: () => { void this.api.SetColsHidden(sid, sel.c1, sel.c2, true).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Unhide Columns",
              onClick: () => {
                void this.api.SetColsHidden(sid, Math.max(0, sel.c1 - 1), sel.c2 + 1, false).then((r) => { this.handleMutation(r); });
              }
            },
            {
              label: "AutoFit Column Width",
              onClick: () => { void this.api.AutoFitCol(sid, sel.c1).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Column Width...",
              onClick: () => {
                openInputModal({
                  title: "Column Width",
                  label: "Width in pixels (default 104):",
                  initialValue: String(Math.round(this.cache.getColWidth(sel.c1))),
                  onConfirm: (raw) => {
                    const v = Number(raw.replace(",", "."));
                    if (Number.isFinite(v) && v >= 0 && v <= 2000) {
                      void this.api.ResizeCol(sid, sel.c1, v).then((r) => { this.handleMutation(r); });
                    }
                  }
                });
              }
            }
          ]);
          return;
        }
      }

      // Row header context menu
      if (this.state.showHeaders && x <= ROW_HEADER_WIDTH && y > COL_HEADER_HEIGHT) {
        const row = this.rowAtY(y);
        if (row !== null) {
          const curSel = normalizeRange(this.state.selection);
          if (row < curSel.r1 || row > curSel.r2) {
            this.state.active = { r: row, c: this.state.leftCol };
            this.state.selection = { r1: row, c1: 0, r2: row, c2: MAX_COLS - 1 };
            this.scheduleRender();
            void this.notifySelection();
          }
          const sel = this.getActiveSelection();
          this.contextMenu.show(e.clientX, e.clientY, [
            { label: "Cut", shortcut: `${modLbl}X`, onClick: () => { void this.cutSelection(); } },
            { label: "Copy", shortcut: `${modLbl}C`, onClick: () => { void this.copySelection(); } },
            { label: "Paste", shortcut: `${modLbl}V`, onClick: () => { void this.pasteClipboard(); } },
            { separator: true },
            {
              label: "Insert Row Above",
              onClick: () => { void this.api.InsertRows(sid, sel.r1, sel.r2 - sel.r1 + 1).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Delete Row(s)",
              danger: true,
              onClick: () => { void this.api.DeleteRows(sid, sel.r1, sel.r2 - sel.r1 + 1).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Clear Contents",
              shortcut: "Del",
              onClick: () => { void this.api.ClearRange(sid, sel.r1, sel.c1, sel.r2, sel.c2, false).then((r) => { this.handleMutation(r); }); }
            },
            { separator: true },
            {
              label: "Hide Row(s)",
              onClick: () => { void this.api.SetRowsHidden(sid, sel.r1, sel.r2, true).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Unhide Rows",
              onClick: () => {
                void this.api.SetRowsHidden(sid, Math.max(0, sel.r1 - 1), sel.r2 + 1, false).then((r) => { this.handleMutation(r); });
              }
            },
            {
              label: "AutoFit Row Height",
              onClick: () => { void this.api.AutoFitRow(sid, sel.r1).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Row Height...",
              onClick: () => {
                openInputModal({
                  title: "Row Height",
                  label: "Height in pixels (default 22):",
                  initialValue: String(Math.round(this.cache.getRowHeight(sel.r1))),
                  onConfirm: (raw) => {
                    const v = Number(raw.replace(",", "."));
                    if (Number.isFinite(v) && v >= 0 && v <= 2000) {
                      void this.api.ResizeRow(sid, sel.r1, v).then((r) => { this.handleMutation(r); });
                    }
                  }
                });
              }
            }
          ]);
          return;
        }
      }

      const cell = this.hitCell(x, y);
      if (cell) {
        const curSel = normalizeRange(this.state.selection);
        if (cell.r < curSel.r1 || cell.r > curSel.r2 || cell.c < curSel.c1 || cell.c > curSel.c2) {
          this.state.active = cell;
          this.state.selection = { r1: cell.r, c1: cell.c, r2: cell.r, c2: cell.c };
          this.scheduleRender();
          void this.notifySelection();
        }
      }
      const sel = this.getActiveSelection();
      const menuX = e.clientX;
      const menuY = e.clientY;
      const menuCell = this.state.active;
      void this.api.EmbeddedPivotAt(sid, menuCell.r, menuCell.c).catch(() => false).then((inPivot) => {
      this.contextMenu.show(menuX, menuY, [
        ...(inPivot
          ? [
              { label: "Refresh PivotTable", onClick: () => { void this.api.RefreshEmbeddedPivots(sid).then((r) => { this.handleMutation(r); }); } },
              { separator: true }
            ]
          : []),
        { label: "Cut", shortcut: `${modLbl}X`, onClick: () => { void this.cutSelection(); } },
        { label: "Copy", shortcut: `${modLbl}C`, onClick: () => { void this.copySelection(); } },
        { label: "Paste", shortcut: `${modLbl}V`, onClick: () => { void this.pasteClipboard(); } },
        {
          label: "Paste Special",
          children: [
            { label: "Paste Special...", onClick: () => { this.openPasteSpecialDialog(); } },
            { separator: true },
            { label: "Values", onClick: () => { void this.pasteSpecial("values"); } },
            { label: "Formulas", onClick: () => { void this.pasteFormulas(); } },
            { label: "Formatting", onClick: () => { void this.pasteFromCopiedRange("formats"); } },
            { label: "Transpose", onClick: () => { void this.pasteSpecial("transpose"); } }
          ]
        },
        { separator: true },
        {
          label: "Insert...",
          onClick: () => {
            openInsertDeleteDialog("Insert", (what) => {
              const call =
                what === "right" ? this.api.ShiftCells(sid, sel.r1, sel.c1, sel.r2, sel.c2, "right")
                : what === "down" ? this.api.ShiftCells(sid, sel.r1, sel.c1, sel.r2, sel.c2, "down")
                : what === "row" ? this.api.InsertRows(sid, sel.r1, sel.r2 - sel.r1 + 1)
                : this.api.InsertCols(sid, sel.c1, sel.c2 - sel.c1 + 1);
              void call.then((r) => { this.handleMutation(r); });
            });
          }
        },
        {
          label: "Delete...",
          onClick: () => {
            openInsertDeleteDialog("Delete", (what) => {
              const call =
                what === "left" ? this.api.ShiftCells(sid, sel.r1, sel.c1, sel.r2, sel.c2, "left")
                : what === "up" ? this.api.ShiftCells(sid, sel.r1, sel.c1, sel.r2, sel.c2, "up")
                : what === "row" ? this.api.DeleteRows(sid, sel.r1, sel.r2 - sel.r1 + 1)
                : this.api.DeleteCols(sid, sel.c1, sel.c2 - sel.c1 + 1);
              void call.then((r) => { this.handleMutation(r); });
            });
          }
        },
        {
          label: "Clear Contents",
          shortcut: "Del",
          onClick: () => {
            void this.api.ClearRange(sid, sel.r1, sel.c1, sel.r2, sel.c2, false).then((r) => { this.handleMutation(r); });
          }
        },
        { separator: true },
        {
          label: "Filter",
          children: [
            { label: "Toggle Filter", onClick: () => { this.cb.onShortcut?.("toggleFilter"); } },
            { label: "Clear Filter", onClick: () => { this.cb.onShortcut?.("clearFilter"); } }
          ]
        },
        {
          label: "Sort",
          children: [
            { label: "Sort A to Z", onClick: () => { this.cb.onShortcut?.("sortAsc"); } },
            { label: "Sort Z to A", onClick: () => { this.cb.onShortcut?.("sortDesc"); } }
          ]
        },
        { separator: true },
        {
          label: "Insert Comment...",
          onClick: () => {
            const act = this.state.active;
            const cur = this.cache.getCell(act.r, act.c)?.cm ?? "";
            openInputModal({
              title: "Cell Comment",
              label: "Comment text (leave empty to delete):",
              initialValue: cur,
              onConfirm: (next) => {
                void this.api.SetComment(sid, act.r, act.c, next).then((r) => {
                  this.handleMutation(r);
                });
              }
            });
          }
        },
        { label: "Format Cells...", shortcut: `${modLbl}1`, onClick: () => { this.cb.onFormatCellsRequested(); } },
        { label: "Format Painter", onClick: () => { this.armFormatPainter(); } },
        {
          label: "Link...",
          shortcut: `${modLbl}K`,
          onClick: () => { this.promptHyperlink(); }
        }
      ]);
      });
    });

    this.canvas.addEventListener("mousedown", (e) => {
      if (e.button !== 0) return;
      this.dropdownMenu.style.display = "none";

      const { x, y } = this.localXY(e);

      // Point-and-click formula reference insertion when editing a formula!
      if (this.editing && this.editor.value.startsWith("=")) {
        const picked = this.hitCell(x, y);
        if (picked) {
          e.preventDefault();
          this.suppressBlur = true;
          const insertAt = this.editor.selectionStart;
          const addr = cellToA1(picked.r, picked.c);
          const before = this.editor.value.slice(0, insertAt);
          const after = this.editor.value.slice(this.editor.selectionEnd);
          this.editor.value = before + addr + after;
          const newCursor = insertAt + addr.length;
          this.editor.setSelectionRange(newCursor, newCursor);
          this.cb.onEditorInput(this.editor.value);
          this.updateFormulaHighlights(this.editor.value);
          this.drag = { kind: "formulaPick", anchor: picked, insertAt };
          return;
        }
      }

      this.canvas.focus();
      if (this.editing) void this.finishEdit(true);

      // Split window divider drag
      const splitHit = this.hitSplitBar(x, y);
      if (splitHit) {
        this.drag = { kind: "split", axis: splitHit };
        return;
      }

      // Page Break Preview divider drag
      const pbHit = this.hitPageBreak(x, y);
      if (pbHit) {
        this.drag = {
          kind: "pageBreak",
          axis: pbHit.axis,
          oldIndex: pbHit.oldIndex,
          currentIndex: pbHit.oldIndex,
          area: pbHit.area
        };
        this.state.breakDragGuide = { axis: pbHit.axis, pos: pbHit.axis === "row" ? y : x };
        this.scheduleRender();
        return;
      }

      // AutoFilter header dropdown click
      if (this.cache.autoFilter) {
        const af = this.cache.autoFilter;
        const afRow = this.layout.rows.find((s) => s.index === af.r1);
        if (afRow && y >= afRow.pos && y <= afRow.pos + afRow.size) {
          for (const col of this.layout.cols) {
            if (col.index >= af.c1 && col.index <= af.c2 && x >= col.pos + col.size - 19 && x <= col.pos + col.size) {
              this.cb.onFilterHeaderClicked(col.index, e.clientX, e.clientY);
              return;
            }
          }
        }
      }

      // Corner "Select All" triangle click (0, 0)
      if (this.state.showHeaders && x <= ROW_HEADER_WIDTH && y <= COL_HEADER_HEIGHT) {
        this.state.active = { r: 0, c: 0 };
        this.state.selection = {
          r1: 0,
          c1: 0,
          r2: MAX_ROWS - 1,
          c2: MAX_COLS - 1
        };
        this.state.extraSelections = [];
        this.scheduleRender();
        void this.notifySelection();
        return;
      }

      // Column header click or resize
      if (this.state.showHeaders && y <= COL_HEADER_HEIGHT && x > ROW_HEADER_WIDTH) {
        const hitResize = this.hitColResize(x);
        if (hitResize !== null) {
          this.drag = {
            kind: "resizeCol",
            col: hitResize,
            startX: x,
            origW: this.cache.getColWidth(hitResize)
          };
          this.state.resizeGuideX = x;
          this.scheduleRender();
          return;
        }
        const col = this.colAtX(x);
        if (col !== null) {
          // Click on Outline Column Group +/- box in left 18px of column header
          const colSlot = this.layout.cols.find((s) => s.index === col);
          if (colSlot && x - colSlot.pos <= 18) {
            const cGrp = this.cache.colGroups.find(
              (g) => g.start === col || (g.collapsed && g.start - 1 === col)
            );
            if (cGrp) {
              void this.api.ToggleColGroup(this.cache.sheetId, cGrp.id).then((r) => {
                this.handleMutation(r);
              });
              return;
            }
          }
          this.state.active = { r: this.state.topRow, c: col };
          this.state.selection = { r1: 0, c1: col, r2: MAX_ROWS - 1, c2: col };
          this.scheduleRender();
          void this.notifySelection();
        }
        return;
      }

      // Row header click, Outline +/- toggle, or resize
      if (this.state.showHeaders && x <= ROW_HEADER_WIDTH && y > COL_HEADER_HEIGHT) {
        const hitResize = this.hitRowResize(y);
        if (hitResize !== null) {
          this.drag = {
            kind: "resizeRow",
            row: hitResize,
            startY: y,
            origH: this.cache.getRowHeight(hitResize)
          };
          this.state.resizeGuideY = y;
          this.scheduleRender();
          return;
        }
        const row = this.rowAtY(y);
        if (row !== null) {
          // Click on Outline +/- box in left 16px of row header
          if (x <= 18) {
            const grp = this.cache.rowGroups.find(
              (g) => g.start === row || (g.collapsed && g.start - 1 === row)
            );
            if (grp) {
              void this.api.ToggleRowGroup(this.cache.sheetId, grp.id).then((r) => {
                this.handleMutation(r);
              });
              return;
            }
          }
          this.state.active = { r: row, c: this.state.leftCol };
          this.state.selection = { r1: row, c1: 0, r2: row, c2: MAX_COLS - 1 };
          this.state.extraSelections = [];
          this.scheduleRender();
          void this.notifySelection();
        }
        return;
      }

      // Fill Handle
      if (this.hitFillHandle(x, y)) {
        const src = this.getActiveSelection();
        this.drag = { kind: "fill", src };
        this.state.fillPreview = src;
        this.scheduleRender();
        return;
      }

      // Drag & Drop move selection when grabbing the green selection border
      if (this.hitSelectionBorder(x, y)) {
        const src = this.getActiveSelection();
        const picked = this.hitCell(x, y);
        this.drag = {
          kind: "move",
          src,
          offsetR: picked ? picked.r - src.r1 : 0,
          offsetC: picked ? picked.c - src.c1 : 0
        };
        this.state.fillPreview = src;
        this.canvas.style.cursor = "grabbing";
        this.scheduleRender();
        return;
      }

      // Data Validation dropdown click on active cell
      const cell = this.hitCell(x, y);
      if (!cell) return;
      if (cell.r === this.state.active.r && cell.c === this.state.active.c) {
        const dtoCell = this.cache.getCell(cell.r, cell.c);
        const colSlot = this.layout.cols.find((s) => s.index === cell.c);
        if (dtoCell?.dd && colSlot && x >= colSlot.pos + colSlot.size - 18) {
          void this.openValidationDropdown(cell);
          return;
        }
      }

      const modClick = this.primaryMod === "Meta" ? e.metaKey : e.ctrlKey;
      if (modClick) {
        // Ctrl+Click opens hyperlink if present; otherwise adds disjoint multi-selection!
        const dtoCell = this.cache.getCell(cell.r, cell.c);
        if (dtoCell?.hl) {
          void this.api.OpenCellHyperlink(this.cache.sheetId, cell.r, cell.c);
          return;
        }
        this.state.extraSelections = [...this.state.extraSelections, normalizeRange(this.state.selection)];
        this.state.active = cell;
        this.state.selection = { r1: cell.r, c1: cell.c, r2: cell.r, c2: cell.c };
      } else if (e.shiftKey) {
        this.state.selection = {
          r1: this.state.active.r,
          c1: this.state.active.c,
          r2: cell.r,
          c2: cell.c
        };
      } else {
        this.state.extraSelections = [];
        this.state.active = cell;
        this.state.selection = { r1: cell.r, c1: cell.c, r2: cell.r, c2: cell.c };
      }
      this.drag = { kind: "select" };
      this.scheduleRender();
      void this.notifySelection();
    });

    window.addEventListener("mousemove", (e) => {
      const { x, y } = this.localXY(e);
      if (this.drag.kind === "none") {
        const splitHover = this.hitSplitBar(x, y);
        const pbHover = splitHover ? null : this.hitPageBreak(x, y);
        if (this.formatPainterSource) {
          this.canvas.style.cursor = "copy";
        } else if (splitHover === "both") {
          this.canvas.style.cursor = "move";
        } else if (splitHover === "x" || pbHover?.axis === "col") {
          this.canvas.style.cursor = "col-resize";
        } else if (splitHover === "y" || pbHover?.axis === "row") {
          this.canvas.style.cursor = "row-resize";
        } else if (y <= COL_HEADER_HEIGHT && this.hitColResize(x) !== null) {
          this.canvas.style.cursor = "col-resize";
        } else if (x <= ROW_HEADER_WIDTH && this.hitRowResize(y) !== null) {
          this.canvas.style.cursor = "row-resize";
        } else if (this.hitFillHandle(x, y)) {
          this.canvas.style.cursor = "crosshair";
        } else if (this.hitSelectionBorder(x, y)) {
          this.canvas.style.cursor = "grab";
        } else {
          this.canvas.style.cursor = "cell";
        }
        this.updateCommentTooltip(x, y);
        return;
      }

      switch (this.drag.kind) {
        case "split": {
          const sp = this.state.split;
          if (!sp) return;
          if (this.drag.axis === "x" || this.drag.axis === "both") {
            sp.splitX = Math.max(0, Math.min(this.state.width, Math.round(x)));
          }
          if (this.drag.axis === "y" || this.drag.axis === "both") {
            sp.splitY = Math.max(0, Math.min(this.state.height, Math.round(y)));
          }
          this.scheduleRender();
          return;
        }
        case "pageBreak": {
          if (this.drag.axis === "row") {
            const snap = this.snapRowBoundary(y);
            this.drag.currentIndex = snap.index;
            this.state.breakDragGuide = { axis: "row", pos: snap.pos };
          } else {
            const snap = this.snapColBoundary(x);
            this.drag.currentIndex = snap.index;
            this.state.breakDragGuide = { axis: "col", pos: snap.pos };
          }
          this.scheduleRender();
          return;
        }
        case "resizeCol":
          this.state.resizeGuideX = x;
          this.scheduleRender();
          return;
        case "resizeRow":
          this.state.resizeGuideY = y;
          this.scheduleRender();
          return;
        case "select": {
          const cell = this.hitCell(x, y);
          if (cell) {
            this.state.selection = {
              r1: this.state.active.r,
              c1: this.state.active.c,
              r2: cell.r,
              c2: cell.c
            };
            this.scheduleRender();
          }
          return;
        }
        case "formulaPick": {
          const cell = this.hitCell(x, y);
          if (cell) {
            const rg = normalizeRange({
              r1: this.drag.anchor.r,
              c1: this.drag.anchor.c,
              r2: cell.r,
              c2: cell.c
            });
            const refText =
              rg.r1 === rg.r2 && rg.c1 === rg.c2
                ? cellToA1(rg.r1, rg.c1)
                : `${cellToA1(rg.r1, rg.c1)}:${cellToA1(rg.r2, rg.c2)}`;
            const before = this.editor.value.slice(0, this.drag.insertAt);
            const after = this.editor.value.slice(this.editor.selectionEnd);
            this.editor.value = before + refText + after;
            const endPos = this.drag.insertAt + refText.length;
            this.editor.setSelectionRange(endPos, endPos);
            this.cb.onEditorInput(this.editor.value);
            this.updateFormulaHighlights(this.editor.value);
          }
          return;
        }
        case "fill": {
          const cell = this.hitCell(x, y);
          if (cell) {
            const s = this.drag.src;
            this.state.fillPreview = {
              r1: Math.min(s.r1, cell.r),
              c1: Math.min(s.c1, cell.c),
              r2: Math.max(s.r2, cell.r),
              c2: Math.max(s.c2, cell.c)
            };
            this.scheduleRender();
          }
          return;
        }
        case "move": {
          const cell = this.hitCell(x, y);
          if (cell) {
            const s = this.drag.src;
            const rows = s.r2 - s.r1;
            const cols = s.c2 - s.c1;
            const nr = Math.max(0, cell.r - this.drag.offsetR);
            const nc = Math.max(0, cell.c - this.drag.offsetC);
            this.state.fillPreview = { r1: nr, c1: nc, r2: nr + rows, c2: nc + cols };
            this.scheduleRender();
          }
          return;
        }
      }
    });

    window.addEventListener("mouseup", (e) => {
      if (this.drag.kind === "none") return;
      const d = this.drag;
      this.drag = { kind: "none" };
      const { x, y } = this.localXY(e);

      if (d.kind === "formulaPick") {
        this.suppressBlur = false;
        this.editor.focus();
        return;
      }

      if (d.kind === "split") {
        const sp = this.state.split;
        if (sp) {
          const headerW = this.state.showHeaders ? ROW_HEADER_WIDTH : 0;
          const headerH = this.state.showHeaders ? COL_HEADER_HEIGHT : 0;
          if (sp.splitX <= headerW + 20 || sp.splitX >= this.state.width - 20) sp.splitX = 0;
          if (sp.splitY <= headerH + 20 || sp.splitY >= this.state.height - 20) sp.splitY = 0;
          if (sp.splitX === 0 && sp.splitY === 0) {
            this.state.split = null;
            this.cb.onSplitChange?.(false);
          }
        }
        this.scheduleRender();
        return;
      }

      if (d.kind === "pageBreak") {
        this.state.breakDragGuide = null;
        if (d.currentIndex !== d.oldIndex) {
          const base = this.state.pageSetup ?? defaultPageSetup();
          const nextPS = movePageBreak(base, d.axis, d.oldIndex, d.currentIndex, d.area);
          this.state.pageSetup = nextPS;
          this.cb.onPageSetupChange?.(nextPS);
          void this.api.SetPageSetup(this.cache.sheetId, nextPS).then((r) => {
            this.handleMutation(r);
          }).catch((err: unknown) => {
            this.cb.onError(String(err));
          });
        }
        this.scheduleRender();
        return;
      }

      if (d.kind === "resizeCol") {
        this.state.resizeGuideX = null;
        const newW = Math.max(28, Math.round(d.origW + (x - d.startX)));
        void this.api.ResizeCol(this.cache.sheetId, d.col, newW).then((r) => {
          this.handleMutation(r);
        });
      } else if (d.kind === "resizeRow") {
        this.state.resizeGuideY = null;
        const newH = Math.max(18, Math.round(d.origH + (y - d.startY)));
        void this.api.ResizeRow(this.cache.sheetId, d.row, newH).then((r) => {
          this.handleMutation(r);
        });
      } else if (d.kind === "fill" && this.state.fillPreview) {
        const dst = normalizeRange(this.state.fillPreview);
        this.state.fillPreview = null;
        this.state.selection = dst;
        void this.api
          .AutoFill(
            this.cache.sheetId,
            d.src.r1,
            d.src.c1,
            d.src.r2,
            d.src.c2,
            dst.r1,
            dst.c1,
            dst.r2,
            dst.c2
          )
          .then((r) => {
            this.handleMutation(r);
            this.showAutoFillOptions(d.src, dst);
          });
      } else if (d.kind === "move" && this.state.fillPreview) {
        const dst = normalizeRange(this.state.fillPreview);
        this.state.fillPreview = null;
        if (dst.r1 !== d.src.r1 || dst.c1 !== d.src.c1) {
          this.state.active = { r: dst.r1, c: dst.c1 };
          this.state.selection = dst;
          void this.api
            .MoveRange(this.cache.sheetId, d.src.r1, d.src.c1, d.src.r2, d.src.c2, dst.r1, dst.c1)
            .then((r) => { this.handleMutation(r); });
        }
      } else if (d.kind === "select") {
        if (this.formatPainterSource) {
          const src = this.formatPainterSource;
          this.formatPainterSource = null;
          const sel = this.getActiveSelection();
          void this.api
            .CopyFormatRange(this.cache.sheetId, src.r, src.c, sel.r1, sel.c1, sel.r2, sel.c2)
            .then((r) => {
              this.handleMutation(r);
            });
        }
        void this.notifySelection();
      }
      this.scheduleRender();
    });

    this.canvas.addEventListener("dblclick", (e) => {
      const { x, y } = this.localXY(e);
      // Double-click split divider -> remove split on that axis (Excel behavior)
      const splitHit = this.hitSplitBar(x, y);
      if (splitHit && this.state.split) {
        if (splitHit === "x" || splitHit === "both") this.state.split.splitX = 0;
        if (splitHit === "y" || splitHit === "both") this.state.split.splitY = 0;
        if (this.state.split.splitX === 0 && this.state.split.splitY === 0) {
          this.state.split = null;
          this.cb.onSplitChange?.(false);
        }
        this.scheduleRender();
        return;
      }
      // Double-click Fill Handle -> auto-fill down to end of adjacent column!
      if (this.hitFillHandle(x, y)) {
        const sel = this.getActiveSelection();
        void this.api
          .AutoFillDownAdjacent(this.cache.sheetId, sel.r1, sel.c1, sel.r2, sel.c2)
          .then((r) => {
            this.handleMutation(r);
          });
        return;
      }
      // Double-click column border -> Auto-Fit column width!
      if (y <= COL_HEADER_HEIGHT && x > ROW_HEADER_WIDTH) {
        const col = this.hitColResize(x);
        if (col !== null) {
          void this.api.AutoFitCol(this.cache.sheetId, col).then((r) => {
            this.handleMutation(r);
          });
          return;
        }
      }
      // Double-click row border -> Auto-Fit row height!
      if (x <= ROW_HEADER_WIDTH && y > COL_HEADER_HEIGHT) {
        const row = this.hitRowResize(y);
        if (row !== null) {
          void this.api.AutoFitRow(this.cache.sheetId, row).then((r) => {
            this.handleMutation(r);
          });
          return;
        }
      }
      const cell = this.hitCell(x, y);
      if (cell) {
        if (this.cb.onCellDoubleClick?.(cell.r, cell.c)) {
          return;
        }
        this.state.active = cell;
        void this.beginEdit(cell, null);
      }
    });

    // Shortcuts bound by physical event.code (works on Russian & English Ubuntu layouts).
    this.canvas.addEventListener("keydown", (e) => {
      this.hideAutoFillOptions();
      if (e.isComposing || e.key === "Process") return;
      if (this.editing) return;
      const mod = this.primaryMod === "Meta" ? e.metaKey : e.ctrlKey;

      // Alt+= -> Excel AutoSum
      if (e.altKey && !mod && e.code === "Equal") {
        e.preventDefault();
        void this.api
          .AutoSum(this.cache.sheetId, this.state.active.r, this.state.active.c)
          .then((r) => { this.handleMutation(r); })
          .catch((err: unknown) => { this.cb.onError(String(err)); });
        return;
      }

      // End mode: End, then an arrow jumps like Ctrl+arrow.
      if (this.endMode && !mod && e.key.startsWith("Arrow")) {
        e.preventDefault();
        this.setEndMode(false);
        const d: Record<string, [number, number]> = {
          ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1]
        };
        const [dr, dc] = d[e.key] ?? [0, 0];
        void this.jumpEdge(dr, dc, e.shiftKey);
        return;
      }
      if (this.endMode && e.key !== "Shift") this.setEndMode(false);

      if (this.dispatchCustomShortcut(e)) return;

      if (this.handleExtraShortcut(e, mod)) return;

      if (mod) {
        switch (e.code) {
          case "KeyA":
            e.preventDefault();
            void this.api
              .GetCurrentRegion(this.cache.sheetId, this.state.active.r, this.state.active.c)
              .then((rg) => {
                this.state.selection = { r1: rg.r1, c1: rg.c1, r2: rg.r2, c2: rg.c2 };
                this.state.extraSelections = [];
                this.scheduleRender();
                void this.notifySelection();
              });
            return;
          case "KeyD": {
            e.preventDefault();
            const sel = this.getActiveSelection();
            void this.api
              .FillDown(this.cache.sheetId, sel.r1, sel.c1, sel.r2, sel.c2)
              .then((r) => { this.handleMutation(r); });
            return;
          }
          case "KeyE":
            e.preventDefault();
            this.cb.onFlashFillRequested();
            return;
          case "KeyR": {
            e.preventDefault();
            const sel = this.getActiveSelection();
            void this.api
              .FillRight(this.cache.sheetId, sel.r1, sel.c1, sel.r2, sel.c2)
              .then((r) => { this.handleMutation(r); });
            return;
          }
          case "KeyL":
            if (e.shiftKey) {
              e.preventDefault();
              const sel = this.getActiveSelection();
              void this.api
                .ToggleAutoFilter(this.cache.sheetId, sel.r1, sel.c1, sel.r2, sel.c2)
                .then((r) => { this.handleMutation(r); });
              return;
            }
            break;
          case "KeyK":
            e.preventDefault();
            this.promptHyperlink();
            return;
          case "Digit1":
            e.preventDefault();
            this.cb.onFormatCellsRequested();
            return;
          case "Semicolon": {
            e.preventDefault();
            const now = new Date();
            const pad = (n: number): string => String(n).padStart(2, "0");
            const stamp = e.shiftKey
              ? `${pad(now.getHours())}:${pad(now.getMinutes())}`
              : `${pad(now.getDate())}.${pad(now.getMonth() + 1)}.${String(now.getFullYear())}`;
            void this.api
              .SetCellInput(this.cache.sheetId, this.state.active.r, this.state.active.c, stamp)
              .then((r) => { this.handleMutation(r); })
              .catch((err: unknown) => { this.cb.onError(String(err)); });
            return;
          }
          case "Space":
            e.preventDefault();
            if (e.shiftKey) {
              this.selectAll();
              return;
            }
            this.state.selection = {
              r1: 0,
              c1: this.state.active.c,
              r2: MAX_ROWS - 1,
              c2: this.state.active.c
            };
            this.scheduleRender();
            void this.notifySelection();
            return;
          case "KeyZ":
            e.preventDefault();
            if (e.shiftKey) {
              void this.api.Redo().then((r) => { this.handleMutation(r); });
            } else {
              void this.api.Undo().then((r) => { this.handleMutation(r); });
            }
            return;
          case "KeyY":
            e.preventDefault();
            void this.api.Redo().then((r) => { this.handleMutation(r); });
            return;
          case "KeyC":
            e.preventDefault();
            void this.copySelection();
            return;
          case "KeyV":
            e.preventDefault();
            if (e.altKey || (e.metaKey && e.ctrlKey)) {
              this.openPasteSpecialDialog(); // Ctrl+Alt+V (Windows) / Ctrl+Cmd+V (Mac)
            } else if (e.shiftKey) {
              void this.pasteSpecial("values");
            } else {
              void this.pasteClipboard();
            }
            return;
          case "KeyX":
            e.preventDefault();
            void this.cutSelection();
            return;
          case "KeyS":
            e.preventDefault();
            this.cb.onSaveRequested();
            return;
          case "KeyO":
            e.preventDefault();
            this.cb.onOpenRequested();
            return;
          case "KeyF":
          case "KeyH":
            e.preventDefault();
            this.cb.onFindRequested();
            return;
          case "KeyP":
            e.preventDefault();
            this.cb.onPrintRequested();
            return;
          case "KeyG":
            e.preventDefault();
            this.cb.onGoToRequested();
            return;
          case "Backquote":
            e.preventDefault();
            this.toggleShowFormulas();
            return;
          case "Home":
            e.preventDefault();
            this.jumpTo({ r: 0, c: 0 });
            return;
          case "ArrowUp":
            e.preventDefault();
            void this.jumpEdge(-1, 0, e.shiftKey);
            return;
          case "ArrowDown":
            e.preventDefault();
            void this.jumpEdge(1, 0, e.shiftKey);
            return;
          case "ArrowLeft":
            e.preventDefault();
            void this.jumpEdge(0, -1, e.shiftKey);
            return;
          case "ArrowRight":
            e.preventDefault();
            void this.jumpEdge(0, 1, e.shiftKey);
            return;
        }
      }

      if (e.shiftKey && !mod && e.code === "Space") {
        e.preventDefault();
        this.state.selection = {
          r1: this.state.active.r,
          c1: 0,
          r2: this.state.active.r,
          c2: MAX_COLS - 1
        };
        this.scheduleRender();
        void this.notifySelection();
        return;
      }

      switch (e.key) {
        case "ArrowUp":
          e.preventDefault();
          this.moveSelection(-1, 0, e.shiftKey);
          return;
        case "ArrowDown":
          e.preventDefault();
          this.moveSelection(1, 0, e.shiftKey);
          return;
        case "ArrowLeft":
          e.preventDefault();
          this.moveSelection(0, -1, e.shiftKey);
          return;
        case "ArrowRight":
          e.preventDefault();
          this.moveSelection(0, 1, e.shiftKey);
          return;
        case "Tab":
          e.preventDefault();
          this.noteTabStart();
          this.moveSelection(0, e.shiftKey ? -1 : 1, false);
          return;
        case "Enter": {
          e.preventDefault();
          const [dr, dc] = this.enterStep(e.shiftKey);
          const row = this.state.active.r;
          this.moveSelection(dr, dc, false);
          this.returnToTabStart(row, dr);
          return;
        }
        case "PageDown":
          e.preventDefault();
          this.moveSelection(25, 0, e.shiftKey);
          return;
        case "PageUp":
          e.preventDefault();
          this.moveSelection(-25, 0, e.shiftKey);
          return;
        case "F2":
          e.preventDefault();
          void this.beginEdit(this.state.active, null);
          return;
        case "F4":
          if (this.keymapPreset === "excel") {
            e.preventDefault();
            this.toggleActiveCellAbsRefOrRepeat();
            return;
          }
          break;
        case "F5":
          e.preventDefault();
          this.cb.onGoToRequested();
          return;
        case "F7":
          e.preventDefault();
          this.cb.onSpellcheckRequested();
          return;
        case "F9":
          e.preventDefault();
          void this.api.RecalcNow().then((r) => { this.handleMutation(r); });
          return;
        case "Delete":
        case "Backspace": {
          e.preventDefault();
          const sel = this.getActiveSelection();
          void this.api
            .ClearRange(this.cache.sheetId, sel.r1, sel.c1, sel.r2, sel.c2, false)
            .then((r) => {
              this.handleMutation(r);
            });
          return;
        }
        case "Escape":
          this.state.copyRange = null;
          this.pendingCutRange = null;
          this.formatPainterSource = null;
          this.dropdownMenu.style.display = "none";
          this.scheduleRender();
          return;
      }

      // Excel for Mac: Ctrl+G is Go To (Cmd+G also works here). A held Ctrl never types a character.
      if (e.ctrlKey && !e.metaKey && e.code === "KeyG") {
        e.preventDefault();
        this.cb.onGoToRequested();
        return;
      }
      if (!mod && !e.ctrlKey && !e.altKey && e.key.length === 1) {
        e.preventDefault();
        void this.beginEdit(this.state.active, e.key);
      }
    });

    this.editor.addEventListener("input", () => {
      this.cb.onEditorInput(this.editor.value);
      this.updateFormulaHighlights(this.editor.value);
    });

    this.editor.addEventListener("keydown", (e) => {
      // Do not commit or intercept keys while an IME composition (CJK, etc.) is active.
      if (e.isComposing || e.key === "Process") return;
      // Alt+Enter inserts a literal newline inside the cell!
      if (e.key === "Enter" && e.altKey) {
        e.preventDefault();
        const start = this.editor.selectionStart;
        const end = this.editor.selectionEnd;
        this.editor.value = `${this.editor.value.slice(0, start)}\n${this.editor.value.slice(end)}`;
        this.editor.setSelectionRange(start + 1, start + 1);
        this.editor.style.height = `${String(Math.max(44, this.editor.scrollHeight))}px`;
        this.cb.onEditorInput(this.editor.value);
        return;
      }
      // F4 inside a formula cycles the cell reference under cursor: A1 -> $A$1 -> A$1 -> $A1 -> A1
      const toggleRefCombo = this.customShortcuts["toggleRef"];
      const isToggleRef = e.key === "F4" || (toggleRefCombo ? matchesShortcutCombo(e, toggleRefCombo, this.primaryMod) : false);
      if (isToggleRef && this.editor.value.startsWith("=")) {
        e.preventDefault();
        const cycled = cycleF4AnchorAtCursor(this.editor.value, this.editor.selectionStart);
        if (cycled) {
          this.editor.value = cycled.text;
          this.editor.setSelectionRange(cycled.cursor, cycled.cursor);
          this.cb.onEditorInput(this.editor.value);
          this.updateFormulaHighlights(this.editor.value);
        }
        return;
      }
      if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
        e.preventDefault();
        void this.finishEdit(true, true).then(() => {
          this.canvas.focus();
        });
        return;
      }
      if (e.key === "Enter") {
        e.preventDefault();
        const [dr, dc] = this.enterStep(e.shiftKey);
        const row = this.state.active.r;
        void this.finishEdit(true).then((ok) => {
          if (!ok) return;
          this.moveSelection(dr, dc, false);
          this.returnToTabStart(row, dr);
          this.canvas.focus();
        });
      } else if (e.key === "Tab") {
        e.preventDefault();
        this.noteTabStart();
        void this.finishEdit(true).then((ok) => {
          if (!ok) return;
          this.moveSelection(0, e.shiftKey ? -1 : 1, false);
          this.canvas.focus();
        });
      } else if (e.key === "Escape") {
        e.preventDefault();
        void this.finishEdit(false).then(() => {
          this.canvas.focus();
        });
      }
    });

    this.editor.addEventListener("blur", () => {
      if (this.editing && !this.suppressBlur) {
        void this.finishEdit(true);
      }
    });
  }

  private endMode = false;

  private setEndMode(on: boolean): void {
    this.endMode = on;
    this.cb.onModeText?.(on ? "End Mode" : "");
  }

  /** Selects the whole sheet (corner button, Ctrl+Shift+Space). */
  selectAll(): void {
    this.state.active = { r: 0, c: 0 };
    this.state.selection = { r1: 0, c1: 0, r2: MAX_ROWS - 1, c2: MAX_COLS - 1 };
    this.state.extraSelections = [];
    this.scheduleRender();
    void this.notifySelection();
  }

  /** Moves or extends the selection to an absolute cell. */
  private goToCell(target: CellPos, extend: boolean): void {
    const t = clampCell(target.r, target.c);
    if (extend) {
      this.state.selection = { r1: this.state.active.r, c1: this.state.active.c, r2: t.r, c2: t.c };
    } else {
      this.state.active = t;
      this.state.selection = { r1: t.r, c1: t.c, r2: t.r, c2: t.c };
    }
    this.ensureCellVisible(t);
    this.scheduleRender();
    void this.notifySelection();
  }

  private toggleActiveCellAbsRefOrRepeat(): void {
    const act = this.state.active;
    const cell = this.cache.getCell(act.r, act.c);
    const raw = cell?.raw ?? "";
    if (raw.startsWith("=")) {
      const m = /(\$?)([A-Z]{1,3})(\$?)([1-9]\d*)/i.exec(raw);
      if (m) {
        const cycled = cycleF4AnchorAtCursor(raw, m.index + m[0].length);
        if (cycled && cycled.text !== raw) {
          void this.api
            .SetCellInput(this.cache.sheetId, act.r, act.c, cycled.text)
            .then((r) => { this.handleMutation(r); })
            .catch((err: unknown) => { this.cb.onError(String(err)); });
          return;
        }
      }
    }
    this.cb.onShortcut?.("repeat");
  }

  private dispatchCustomShortcut(e: KeyboardEvent): boolean {
    const entries = Object.entries(this.customShortcuts);
    if (entries.length === 0) return false;
    const sid = this.cache.sheetId;
    const act = this.state.active;
    const sel = this.getActiveSelection();
    const run = (p: Promise<MutationResponse>): true => {
      e.preventDefault();
      void p.then((r) => { this.handleMutation(r); }).catch((err: unknown) => { this.cb.onError(String(err)); });
      return true;
    };
    const emit = (action: ShortcutAction): true => {
      e.preventDefault();
      this.cb.onShortcut?.(action);
      return true;
    };
    for (const [action, combo] of entries) {
      if (!matchesShortcutCombo(e, combo, this.primaryMod)) continue;
      switch (action) {
        case "autosum":
          return run(this.api.AutoSum(sid, act.r, act.c));
        case "newSheet":
          return emit("newSheet");
        case "autoFilter":
          return run(this.api.ToggleAutoFilter(sid, sel.r1, sel.c1, sel.r2, sel.c2));
        case "formatCells":
          e.preventDefault();
          this.cb.onFormatCellsRequested();
          return true;
        case "calcNow":
          return run(this.api.RecalcNow());
        case "toggleRef":
          e.preventDefault();
          this.toggleActiveCellAbsRefOrRepeat();
          return true;
        case "bold":
        case "italic":
        case "underline":
        case "strike":
        case "nextSheet":
        case "prevSheet":
        case "newWorkbook":
        case "comment":
        case "commandPalette":
        case "findReplace":
        case "repeat":
          return emit(action);
        case "save":
          e.preventDefault();
          this.cb.onSaveRequested();
          return true;
        case "open":
          e.preventDefault();
          this.cb.onOpenRequested();
          return true;
        case "print":
          e.preventDefault();
          this.cb.onPrintRequested();
          return true;
        case "goTo":
          e.preventDefault();
          this.cb.onGoToRequested();
          return true;
        case "spellcheck":
          e.preventDefault();
          this.cb.onSpellcheckRequested();
          return true;
        case "flashFill":
          e.preventDefault();
          this.cb.onFlashFillRequested();
          return true;
        case "fillDown":
          return run(this.api.FillDown(sid, sel.r1, sel.c1, sel.r2, sel.c2));
        case "fillRight":
          return run(this.api.FillRight(sid, sel.r1, sel.c1, sel.r2, sel.c2));
        case "undo":
          return run(this.api.Undo());
        case "redo":
          return run(this.api.Redo());
        case "showFormulas":
          e.preventDefault();
          this.toggleShowFormulas();
          return true;
      }
    }
    return false;
  }

  /** Excel shortcuts not covered by the main switch. Returns true when handled. */
  private handleExtraShortcut(e: KeyboardEvent, mod: boolean): boolean {
    const shortcut = (a: ShortcutAction): true => {
      e.preventDefault();
      this.cb.onShortcut?.(a);
      return true;
    };
    const sel = normalizeRange(this.state.selection);
    const fullRows = sel.c1 === 0 && sel.c2 === MAX_COLS - 1;
    const fullCols = sel.r1 === 0 && sel.r2 === MAX_ROWS - 1;
    const sid = this.cache.sheetId;
    const run = (p: Promise<MutationResponse>): true => {
      e.preventDefault();
      void p.then((r) => { this.handleMutation(r); }).catch((err: unknown) => { this.cb.onError(String(err)); });
      return true;
    };

    if (mod && e.shiftKey && e.code in NUMFMT_SHORTCUTS) {
      return shortcut({ numFmt: NUMFMT_SHORTCUTS[e.code] ?? "" });
    }
    if (mod && !e.shiftKey && !e.altKey) {
      switch (e.code) {
        case "KeyB": case "Digit2": return shortcut("bold");
        case "KeyI": case "Digit3": return shortcut("italic");
        case "KeyU": case "Digit4": return shortcut("underline");
        case "Digit5": return shortcut("strike");
        case "KeyN": return shortcut("newWorkbook");
        case "PageDown": return shortcut("nextSheet");
        case "PageUp": return shortcut("prevSheet");
        case "KeyH": return shortcut("findReplace");
        case "Digit9": return run(this.api.SetRowsHidden(sid, sel.r1, sel.r2, true));
        case "Digit0": return run(this.api.SetColsHidden(sid, sel.c1, sel.c2, true));
        case "End": {
          e.preventDefault();
          this.goToCell({ r: this.cache.usedEndRow, c: this.cache.usedEndCol }, false);
          return true;
        }
        case "Minus": case "NumpadSubtract":
          if (fullRows) return run(this.api.DeleteRows(sid, sel.r1, sel.r2 - sel.r1 + 1));
          if (fullCols) return run(this.api.DeleteCols(sid, sel.c1, sel.c2 - sel.c1 + 1));
          return run(this.api.ShiftCells(sid, sel.r1, sel.c1, sel.r2, sel.c2, "up"));
        case "NumpadAdd":
          return this.insertCellsShortcut(e, sel, fullRows, fullCols, run);
        case "Quote":
          // Ctrl+' copies the formula from the cell above into the editor.
          e.preventDefault();
          if (this.state.active.r > 0) {
            const above = this.cache.getCell(this.state.active.r - 1, this.state.active.c);
            void this.beginEdit(this.state.active, above?.raw ?? above?.d ?? "");
          }
          return true;
      }
    }
    if (mod && e.shiftKey && !e.altKey) {
      switch (e.code) {
        case "Equal":
          return this.insertCellsShortcut(e, sel, fullRows, fullCols, run);
        case "Digit9": return run(this.api.SetRowsHidden(sid, sel.r1, sel.r2, false));
        case "Digit0": return run(this.api.SetColsHidden(sid, sel.c1, sel.c2, false));
        case "Digit8": {
          e.preventDefault();
          void this.api.GetCurrentRegion(sid, this.state.active.r, this.state.active.c).then((rg) => {
            this.state.selection = { r1: rg.r1, c1: rg.c1, r2: rg.r2, c2: rg.c2 };
            this.scheduleRender();
            void this.notifySelection();
          });
          return true;
        }
        case "End":
          e.preventDefault();
          this.goToCell({ r: this.cache.usedEndRow, c: this.cache.usedEndCol }, true);
          return true;
        case "Home":
          e.preventDefault();
          this.goToCell({ r: 0, c: 0 }, true);
          return true;
        case "Quote": {
          // Ctrl+Shift+" copies the value from the cell above.
          e.preventDefault();
          if (this.state.active.r > 0) {
            const above = this.cache.getCell(this.state.active.r - 1, this.state.active.c);
            void this.beginEdit(this.state.active, above?.d ?? "");
          }
          return true;
        }
      }
    }
    if (!mod && !e.altKey) {
      switch (e.key) {
        case "End":
          e.preventDefault();
          this.setEndMode(!this.endMode);
          return true;
        case "Home":
          e.preventDefault();
          this.goToCell({ r: this.state.active.r, c: this.cache.freezeCols }, e.shiftKey);
          return true;
        case "F11":
          if (e.shiftKey) return shortcut("newSheet");
          break;
        case "F2":
          if (e.shiftKey) return shortcut("comment");
          break;
      }
    }
    if (e.altKey && !mod && e.key === "ArrowDown") {
      e.preventDefault();
      void this.openValidationDropdown(this.state.active);
      return true;
    }
    return false;
  }

  private insertCellsShortcut(
    e: KeyboardEvent, sel: CellRange, fullRows: boolean, fullCols: boolean,
    run: (p: Promise<MutationResponse>) => true
  ): true {
    const sid = this.cache.sheetId;
    if (fullRows) return run(this.api.InsertRows(sid, sel.r1, sel.r2 - sel.r1 + 1));
    if (fullCols) return run(this.api.InsertCols(sid, sel.c1, sel.c2 - sel.c1 + 1));
    e.preventDefault();
    return run(this.api.ShiftCells(sid, sel.r1, sel.c1, sel.r2, sel.c2, "down"));
  }

  private async jumpEdge(dRow: number, dCol: number, extend: boolean): Promise<void> {
    const start = extend
      ? { r: this.state.selection.r2, c: this.state.selection.c2 }
      : this.state.active;
    const target = await this.api.FindEdgeCell(this.cache.sheetId, start.r, start.c, dRow, dCol);
    if (extend) {
      this.state.selection = {
        r1: this.state.active.r,
        c1: this.state.active.c,
        r2: target.r,
        c2: target.c
      };
    } else {
      this.state.active = target;
      this.state.selection = { r1: target.r, c1: target.c, r2: target.r, c2: target.c };
    }
    this.ensureCellVisible(target);
    this.scheduleRender();
    void this.notifySelection();
  }

  private async openValidationDropdown(cell: CellPos): Promise<void> {
    const opts = await this.api.GetDropdownOptions(this.cache.sheetId, cell.r, cell.c);
    if (opts.length === 0) return;

    const rowSlot = this.layout.rows.find((s) => s.index === cell.r);
    const colSlot = this.layout.cols.find((s) => s.index === cell.c);
    if (!rowSlot || !colSlot) return;

    this.dropdownMenu.innerHTML = "";
    for (const opt of opts) {
      const item = document.createElement("div");
      item.className = "og-ac-item";
      item.textContent = opt;
      item.addEventListener("click", () => {
        this.dropdownMenu.style.display = "none";
        void this.api.SetCellInput(this.cache.sheetId, cell.r, cell.c, opt).then((r) => {
          this.handleMutation(r);
        });
      });
      this.dropdownMenu.appendChild(item);
    }
    this.dropdownMenu.style.left = `${String(colSlot.pos)}px`;
    this.dropdownMenu.style.top = `${String(rowSlot.pos + rowSlot.size)}px`;
    this.dropdownMenu.style.minWidth = `${String(colSlot.size)}px`;
    this.dropdownMenu.style.display = "block";
  }

  private updateCommentTooltip(x: number, y: number): void {
    const cell = this.hitCell(x, y);
    if (!cell) {
      this.tooltip.style.display = "none";
      return;
    }
    const dtoCell = this.cache.getCell(cell.r, cell.c);
    const parts: string[] = [];
    if (dtoCell?.errHint) parts.push(dtoCell.errHint);
    if (dtoCell?.th || dtoCell?.thp) {
      const meta: string[] = [];
      const thc = dtoCell.thc ?? 0;
      if (thc > 1) meta.push(`${String(thc)} messages`);
      if (dtoCell.thr) meta.push("Resolved");
      const suffix = meta.length > 0 ? ` (${meta.join(", ")})` : "";
      parts.push(dtoCell.thp ? `${dtoCell.thp}${suffix}` : `Threaded comment${suffix}`);
    }
    if (dtoCell?.cm) parts.push(dtoCell.cm);
    if (parts.length === 0) {
      this.tooltip.style.display = "none";
      return;
    }
    this.tooltip.textContent = parts.join("\n");
    this.tooltip.style.left = `${String(Math.min(x + 14, this.host.clientWidth - 260))}px`;
    this.tooltip.style.top = `${String(Math.max(4, y - 8))}px`;
    this.tooltip.style.display = "block";
  }

  private async beginEdit(cell: CellPos, initialChar: string | null): Promise<void> {
    this.editing = true;
    this.editingCell = cell;
    this.ensureCellVisible(cell);
    this.layout = computeVisibleLayout(this.cache, this.state);

    const rowSlot = this.layout.rows.find((s) => s.index === cell.r);
    const colSlot = this.layout.cols.find((s) => s.index === cell.c);
    const x = colSlot ? colSlot.pos : ROW_HEADER_WIDTH;
    const y = rowSlot ? rowSlot.pos : COL_HEADER_HEIGHT;
    const w = Math.max(120, colSlot ? colSlot.size : 104);
    const h = rowSlot ? rowSlot.size : 24;

    let initialVal = initialChar ?? "";
    if (initialChar === null) {
      initialVal = await this.api.GetCellRaw(this.cache.sheetId, cell.r, cell.c);
    }

    this.editor.style.left = `${String(x)}px`;
    this.editor.style.top = `${String(y)}px`;
    this.editor.style.minWidth = `${String(w)}px`;
    this.editor.style.height = `${String(h)}px`;
    this.editor.style.display = "block";
    this.editor.value = initialVal;
    this.editor.focus();
    this.cb.onEditorInput(initialVal);
    this.updateFormulaHighlights(initialVal);
  }

  private async maybeAutocorrectFormula(raw: string): Promise<string> {
    if (!raw.trimStart().startsWith("=") || !this.api.CheckFormulaSuggestion) {
      return raw;
    }
    try {
      const sug = await this.api.CheckFormulaSuggestion(raw);
      if (sug.hasSuggestion && sug.suggested) {
        const accept = await openFormulaAutocorrectModal(raw, sug.suggested, sug.reason);
        if (accept) return sug.suggested;
      }
    } catch {
      // ignore suggestion check errors and commit original input
    }
    return raw;
  }

  /** Resolves false when the entry was rejected by Data Validation (the selection must stay put). */
  private async finishEdit(commit: boolean, fillSelection = false): Promise<boolean> {
    if (!this.editing) return true;
    this.editing = false;
    let val = this.editor.value;
    const target = this.editingCell;
    this.editor.style.display = "none";
    this.state.formulaHighlights = [];
    this.scheduleRender();
    if (!commit) {
      void this.notifySelection();
      return true;
    }
    try {
      val = await this.maybeAutocorrectFormula(val);
      const resp = fillSelection
        ? await this.api.SetMultiSelectionInput(this.cache.sheetId, target.r, target.c, this.allSelectionRanges(), val)
        : await this.api.SetCellInput(this.cache.sheetId, target.r, target.c, val);
      this.handleMutation(resp);
      return true;
    } catch (err) {
      const msg = String(err);
      const soft = /validation-(warning|information): ([\s\S]*)$/.exec(msg);
      if (soft) {
        // Excel's Warning ("Continue?" Yes/No) and Information (OK/Cancel) alerts: the entry may be kept.
        const warning = soft[1] === "warning";
        const keep = await openConfirmModal({
          title: "OpenGrid",
          message: warning ? `${soft[2] ?? msg}\n\nContinue?` : (soft[2] ?? msg),
          confirmLabel: warning ? "Yes" : "OK",
          cancelLabel: warning ? "No" : "Cancel"
        });
        if (keep) {
          try {
            const resp = await this.api.SetCellInputConfirmed(this.cache.sheetId, target.r, target.c, val);
            this.handleMutation(resp);
            return true;
          } catch (err2) {
            this.cb.onError(String(err2));
            return true;
          }
        }
        this.state.active = target;
        this.state.selection = { r1: target.r, c1: target.c, r2: target.r, c2: target.c };
        this.scheduleRender();
        void this.notifySelection();
        if (warning) await this.beginEdit(target, val);
        else this.canvas.focus();
        return false;
      }
      const m = /validation: ([\s\S]*)$/.exec(msg);
      if (m) {
        // Excel's "Stop" alert: Retry puts the cell back into edit mode with what was typed.
        const retry = await openConfirmModal({
          title: "OpenGrid",
          message: m[1] ?? msg,
          confirmLabel: "Retry",
          cancelLabel: "Cancel"
        });
        this.state.active = target;
        this.state.selection = { r1: target.r, c1: target.c, r2: target.r, c2: target.c };
        this.scheduleRender();
        void this.notifySelection();
        if (retry) await this.beginEdit(target, val);
        else this.canvas.focus();
        return false;
      }
      this.cb.onError(msg);
      return true;
    }
  }

  private moveSelection(dRow: number, dCol: number, extend: boolean): void {
    if (extend) {
      const next = clampCell(this.state.selection.r2 + dRow, this.state.selection.c2 + dCol);
      this.state.selection = {
        r1: this.state.active.r,
        c1: this.state.active.c,
        r2: next.r,
        c2: next.c
      };
      this.ensureCellVisible(next);
    } else {
      const next = clampCell(this.state.active.r + dRow, this.state.active.c + dCol);
      this.state.active = next;
      this.state.selection = { r1: next.r, c1: next.c, r2: next.r, c2: next.c };
      this.ensureCellVisible(next);
    }
    this.scheduleRender();
    void this.notifySelection();
  }

  private ensureCellVisible(pos: CellPos): void {
    const visibleRows = Math.max(1, this.layout.rows.length - this.cache.freezeRows - 1);
    const visibleCols = Math.max(1, this.layout.cols.length - this.cache.freezeCols - 1);
    let scrolled = false;
    if (pos.r >= this.cache.freezeRows) {
      if (pos.r < this.state.topRow) {
        this.state.topRow = pos.r;
        scrolled = true;
      } else if (pos.r >= this.state.topRow + visibleRows) {
        this.state.topRow = Math.max(this.cache.freezeRows, pos.r - visibleRows + 1);
        scrolled = true;
      }
    }
    if (pos.c >= this.cache.freezeCols) {
      if (pos.c < this.state.leftCol) {
        this.state.leftCol = pos.c;
        scrolled = true;
      } else if (pos.c >= this.state.leftCol + visibleCols) {
        this.state.leftCol = Math.max(this.cache.freezeCols, pos.c - visibleCols + 1);
        scrolled = true;
      }
    }
    if (scrolled) {
      void this.refreshViewport(false);
    }
  }

  private enterMove: EnterMove = "down";

  // Excel: after typing across a row with Tab, Enter returns to the column where the Tab run began.
  private tabStart: { row: number; col: number } | null = null;

  private noteTabStart(): void {
    const a = this.state.active;
    if (this.tabStart?.row !== a.r) this.tabStart = { row: a.r, col: a.c };
  }

  private returnToTabStart(fromRow: number, dr: number): void {
    const ts = this.tabStart;
    this.tabStart = null;
    if (ts?.row !== fromRow || dr === 0) return;
    this.goToCell({ r: this.state.active.r, c: ts.col }, false);
  }

  /** Workbook default font from the meta (falls back to Excel's Calibri 11). */
  setDefaultFont(family: string | undefined, size: number | undefined): void {
    this.renderer.defaultFontFamily = family ?? "";
    this.renderer.defaultFontSize = size && size > 0 ? size : 11;
    this.scheduleRender();
  }

  setGridlines(show: boolean): void {
    this.state.showGridlines = show;
    this.scheduleRender();
  }

  /** Enables or disables R1C1 column header numbering (1, 2, 3...). */
  setR1C1(enabled: boolean): void {
    this.state.r1c1 = enabled;
    this.scheduleRender();
  }

  /** Sets where Enter moves the selection (File → Settings). */
  setEnterMove(move: EnterMove): void {
    this.enterMove = move;
  }

  /** Row/column step for Enter; Shift+Enter goes the opposite way. */
  enterStep(shift: boolean): [number, number] {
    const sign = shift ? -1 : 1;
    switch (this.enterMove) {
      case "right":
        return [0, sign];
      case "up":
        return [-sign, 0];
      case "left":
        return [0, -sign];
      case "none":
        return [0, 0];
      default:
        return [sign, 0];
    }
  }

  // Bumped on every selection notification; replies to older requests are dropped so a slow reply for
  // the previous cell never overwrites the formula bar of the current one.
  private selectionSeq = 0;

  private async notifySelection(): Promise<void> {
    if (!this.cache.sheetId) return;
    const seq = ++this.selectionSeq;
    const sel = this.getActiveSelection();
    const active = { ...this.state.active };
    const [raw, stats, st] = await Promise.all([
      this.api.GetCellRaw(this.cache.sheetId, active.r, active.c),
      this.api.GetSelectionStats(this.cache.sheetId, sel.r1, sel.c1, sel.r2, sel.c2),
      this.api.GetCellStyle(this.cache.sheetId, active.r, active.c)
    ]);
    if (seq !== this.selectionSeq) return;
    this.cb.onSelectionChange(active, sel, raw, st);
    this.cb.onStatsChange(stats);
  }

  async copySelection(): Promise<void> {
    const sel = this.getActiveSelection();
    const payload = await this.api.CopyRange(this.cache.sheetId, sel.r1, sel.c1, sel.r2, sel.c2);
    this.state.copyRange = sel;
    this.pendingCutRange = null;
    this.lastCopySheetId = this.cache.sheetId;
    this.lastCopyOrigin = { r: sel.r1, c: sel.c1 };
    this.lastCopiedTSV = payload.tsv;
    this.lastCopiedRawTSV = payload.rawTsv ?? payload.tsv;
    try {
      const item = new ClipboardItem({
        "text/plain": new Blob([payload.tsv], { type: "text/plain" }),
        "text/html": new Blob([payload.html], { type: "text/html" })
      });
      await navigator.clipboard.write([item]);
    } catch {
      try {
        await navigator.clipboard.writeText(payload.tsv);
      } catch {
        // Fallback internal clipboard still works.
      }
    }
    this.scheduleRender();
  }

  async cutSelection(): Promise<void> {
    await this.copySelection();
    const sel = this.getActiveSelection();
    // Excel behavior: defer clearing the source range until the user actually pastes internally.
    this.pendingCutRange = { sheetId: this.cache.sheetId, ...sel };
    this.scheduleRender();
  }

  async pasteClipboard(): Promise<void> {
    const { text, html } = await this.readClipboardRich();
    if (!text && !html) return;
    const internalMatch = this.lastCopyOrigin !== null && text === this.lastCopiedTSV;
    // From Excel / Google Sheets / a web page: keep formatting and merges.
    if (!internalMatch && html && /<table/i.test(html)) {
      try {
        const res = await this.api.PasteHTML(this.cache.sheetId, this.state.active.r, this.state.active.c, html);
        if (res.handled) {
          this.state.selection = {
            r1: this.state.active.r,
            c1: this.state.active.c,
            r2: Math.min(MAX_ROWS - 1, this.state.active.r + res.rows - 1),
            c2: Math.min(MAX_COLS - 1, this.state.active.c + res.cols - 1)
          };
          this.handleMutation(res.mutation);
          return;
        }
      } catch (err) {
        this.cb.onError(String(err));
        return;
      }
    }
    if (!text) return;
    if (
      internalMatch &&
      this.pendingCutRange &&
      this.pendingCutRange.sheetId === this.cache.sheetId
    ) {
      const cut = this.pendingCutRange;
      this.pendingCutRange = null;
      this.state.copyRange = null;
      const resp = await this.api.MoveRange(
        this.cache.sheetId,
        cut.r1,
        cut.c1,
        cut.r2,
        cut.c2,
        this.state.active.r,
        this.state.active.c
      );
      this.handleMutation(resp);
      return;
    }
    const payloadText = internalMatch ? this.lastCopiedRawTSV : text;
    const resp = await this.api.PasteTSV(
      this.cache.sheetId,
      this.state.active.r,
      this.state.active.c,
      payloadText,
      this.lastCopyOrigin?.r ?? 0,
      this.lastCopyOrigin?.c ?? 0,
      internalMatch
    );
    this.handleMutation(resp);
  }

  private autoFillBtn: HTMLButtonElement | null = null;

  private hideAutoFillOptions(): void {
    this.autoFillBtn?.remove();
    this.autoFillBtn = null;
  }

  /** Excel's "AutoFill Options" button next to the filled range: Copy Cells / Fill Series / Formatting only / Without formatting. */
  private showAutoFillOptions(src: CellRange, dst: CellRange): void {
    this.hideAutoFillOptions();
    const pos = this.cellScreenPos(dst.r2, dst.c2);
    if (!pos) return;
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "og-autofill-btn";
    btn.textContent = "▦▾";
    btn.title = "AutoFill Options";
    btn.style.position = "absolute";
    btn.style.left = `${String(pos.x + 70)}px`;
    btn.style.top = `${String(pos.y + 22)}px`;
    btn.style.zIndex = "20";
    btn.addEventListener("mousedown", (e) => { e.stopPropagation(); });
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      const r = btn.getBoundingClientRect();
      const redo = (mode: string): void => {
        void (async () => {
          try {
            this.handleMutation(await this.api.Undo());
            this.handleMutation(
              await this.api.AutoFillWithMode(this.cache.sheetId, src.r1, src.c1, src.r2, src.c2, dst.r1, dst.c1, dst.r2, dst.c2, mode)
            );
          } catch (err) {
            this.cb.onError(String(err));
          }
        })();
        this.hideAutoFillOptions();
      };
      this.contextMenu.show(r.left, r.bottom + 2, [
        { label: "Copy Cells", onClick: () => { redo("copy"); } },
        { label: "Fill Series", onClick: () => { redo("series"); } },
        { label: "Fill Formatting Only", onClick: () => { redo("formats"); } },
        { label: "Fill Without Formatting", onClick: () => { redo("noformats"); } }
      ]);
    });
    this.host.appendChild(btn);
    this.autoFillBtn = btn;
    window.setTimeout(() => { if (this.autoFillBtn === btn) this.hideAutoFillOptions(); }, 20000);
  }

  /** Excel's Paste Special dialog (Ctrl+Alt+V). */
  openPasteSpecialDialog(): void {
    openPasteSpecialModal((c) => {
      const extras = [c.operation === "none" ? "" : c.operation, c.skipBlanks ? "skipblanks" : "", c.transpose ? "transpose" : ""].filter(Boolean);
      const run = async (): Promise<void> => {
        if (c.what === "formats" || c.what === "colwidths") {
          await this.pasteFromCopiedRange(c.what);
        } else if (c.what === "values") {
          await this.pasteSpecial(["values", ...extras].join("+"));
        } else if (extras.length > 0) {
          await this.pasteSpecial(extras.join("+"));
        } else if (c.what === "formulas") {
          await this.pasteFormulas();
        } else {
          await this.pasteClipboard();
        }
      };
      void run().catch((err: unknown) => { this.cb.onError(String(err)); });
    });
  }

  async pasteSpecial(mode: string): Promise<void> {
    const text = await this.readClipboardText();
    if (!text) return;
    const resp = await this.api.PasteSpecial(
      this.cache.sheetId,
      this.state.active.r,
      this.state.active.c,
      text,
      mode
    );
    this.handleMutation(resp);
  }

  /** Paste only formats or column widths of the range last copied inside OpenGrid. */
  async pasteFromCopiedRange(mode: "formats" | "colwidths"): Promise<void> {
    const src = this.state.copyRange;
    if (!src || !this.lastCopySheetId) {
      this.cb.onError("Copy cells in OpenGrid first (Ctrl+C)");
      return;
    }
    const n = normalizeRange(src);
    const resp = await this.api.PasteFromRange(
      this.lastCopySheetId, n.r1, n.c1, n.r2, n.c2,
      this.cache.sheetId, this.state.active.r, this.state.active.c, mode
    );
    this.handleMutation(resp);
  }

  /** Paste formulas (not formats) of the range last copied inside OpenGrid, adjusting references. */
  async pasteFormulas(): Promise<void> {
    if (this.lastCopyOrigin === null) {
      await this.pasteClipboard();
      return;
    }
    const resp = await this.api.PasteTSV(
      this.cache.sheetId,
      this.state.active.r,
      this.state.active.c,
      this.lastCopiedRawTSV,
      this.lastCopyOrigin.r,
      this.lastCopyOrigin.c,
      true
    );
    this.handleMutation(resp);
  }

  /** Select several ranges at once (Go To Special). The last range becomes the active one. */
  selectRanges(ranges: CellRange[]): void {
    const norm = ranges.map((r) => normalizeRange(r));
    const last = norm.at(-1);
    if (!last) return;
    this.state.extraSelections = norm.slice(0, -1);
    this.state.selection = last;
    this.state.active = { r: last.r1, c: last.c1 };
    this.ensureCellVisible(this.state.active);
    this.scheduleRender();
    void this.notifySelection();
  }

  /** Reads text and HTML from the system clipboard in one request (one permission prompt). */
  private async readClipboardRich(): Promise<{ text: string; html: string }> {
    try {
      const items = await navigator.clipboard.read();
      let text = "";
      let html = "";
      for (const item of items) {
        if (!html && item.types.includes("text/html")) html = await (await item.getType("text/html")).text();
        if (!text && item.types.includes("text/plain")) text = await (await item.getType("text/plain")).text();
      }
      if (text || html) return { text, html };
    } catch {
      // clipboard.read is unavailable or denied: fall back to plain text.
    }
    return { text: await this.readClipboardText(), html: "" };
  }

  private async readClipboardText(): Promise<string> {
    let text = this.lastCopiedTSV;
    try {
      const clipText = await navigator.clipboard.readText();
      if (clipText) text = clipText;
    } catch {
      // Fallback internal clipboard.
    }
    return text;
  }

  private localXY(e: MouseEvent): { x: number; y: number } {
    const rect = this.canvas.getBoundingClientRect();
    return {
      x: (e.clientX - rect.left) / this.state.zoom,
      y: (e.clientY - rect.top) / this.state.zoom
    };
  }

  private colAtX(x: number): number | null {
    for (const col of this.layout.cols) {
      if (x >= col.pos && x < col.pos + col.size) return col.index;
    }
    return null;
  }

  private rowAtY(y: number): number | null {
    for (const row of this.layout.rows) {
      if (y >= row.pos && y < row.pos + row.size) return row.index;
    }
    return null;
  }

  private hitCell(x: number, y: number): CellPos | null {
    const headerW = this.state.showHeaders ? ROW_HEADER_WIDTH : 0;
    const headerH = this.state.showHeaders ? COL_HEADER_HEIGHT : 0;
    if (x < headerW || y < headerH) return null;
    const r = this.rowAtY(y);
    const c = this.colAtX(x);
    if (r === null || c === null) return null;
    return { r, c };
  }

  private hitColResize(x: number): number | null {
    for (const col of this.layout.cols) {
      if (Math.abs(x - (col.pos + col.size)) <= 4) return col.index;
    }
    return null;
  }

  private hitRowResize(y: number): number | null {
    for (const row of this.layout.rows) {
      if (Math.abs(y - (row.pos + row.size)) <= 4) return row.index;
    }
    return null;
  }

  promptHyperlink(): void {
    const act = this.state.active;
    const cur = this.cache.getCell(act.r, act.c)?.hl ?? "";
    openInputModal({
      title: "Hyperlink",
      label: "URL (leave empty to delete):",
      initialValue: cur || "https://",
      onConfirm: (next) => {
        void this.api
          .SetHyperlink(this.cache.sheetId, act.r, act.c, next)
          .then((r) => { this.handleMutation(r); })
          .catch((err: unknown) => { this.cb.onError(String(err)); });
      }
    });
  }

  private hitSelectionBorder(x: number, y: number): boolean {
    if (x <= ROW_HEADER_WIDTH || y <= COL_HEADER_HEIGHT || this.hitFillHandle(x, y)) return false;
    const sel = this.getActiveSelection();
    let minX = Infinity;
    let maxX = -Infinity;
    let minY = Infinity;
    let maxY = -Infinity;
    for (const col of this.layout.cols) {
      if (col.index >= sel.c1 && col.index <= sel.c2) {
        if (col.pos < minX) minX = col.pos;
        if (col.pos + col.size > maxX) maxX = col.pos + col.size;
      }
    }
    for (const row of this.layout.rows) {
      if (row.index >= sel.r1 && row.index <= sel.r2) {
        if (row.pos < minY) minY = row.pos;
        if (row.pos + row.size > maxY) maxY = row.pos + row.size;
      }
    }
    if (!Number.isFinite(minX) || !Number.isFinite(minY)) return false;
    const tol = 4;
    const onH = (Math.abs(y - minY) <= tol || Math.abs(y - maxY) <= tol) && x >= minX - tol && x <= maxX + tol;
    const onV = (Math.abs(x - minX) <= tol || Math.abs(x - maxX) <= tol) && y >= minY - tol && y <= maxY + tol;
    return onH || onV;
  }

  private hitFillHandle(x: number, y: number): boolean {
    const sel = this.getActiveSelection();
    const row = this.layout.rows.find((s) => s.index === sel.r2);
    const col = this.layout.cols.find((s) => s.index === sel.c2);
    if (!row || !col) return false;
    return Math.abs(x - (col.pos + col.size)) <= 6 && Math.abs(y - (row.pos + row.size)) <= 6;
  }

  private hitSplitBar(x: number, y: number): "x" | "y" | "both" | null {
    const sp = this.state.split;
    if (!sp) return null;
    const headerW = this.state.showHeaders ? ROW_HEADER_WIDTH : 0;
    const headerH = this.state.showHeaders ? COL_HEADER_HEIGHT : 0;
    const hasX = sp.splitX > headerW + 20 && sp.splitX < this.state.width - 20;
    const hasY = sp.splitY > headerH + 20 && sp.splitY < this.state.height - 20;
    const onX = hasX && x >= sp.splitX - 3 && x <= sp.splitX + SPLIT_BAR_SIZE + 3;
    const onY = hasY && y >= sp.splitY - 3 && y <= sp.splitY + SPLIT_BAR_SIZE + 3;
    if (onX && onY) return "both";
    if (onX) return "x";
    if (onY) return "y";
    return null;
  }

  private hitPageBreak(
    x: number,
    y: number
  ): { axis: "row" | "col"; oldIndex: number; area: PrintAreaRect } | null {
    if (!this.state.pageBreakMode) return null;
    const headerW = this.state.showHeaders ? ROW_HEADER_WIDTH : 0;
    const headerH = this.state.showHeaders ? COL_HEADER_HEIGHT : 0;
    if (x <= headerW || y <= headerH) return null;

    const pb = computePageBreakLayout(
      this.state.pageSetup ?? null,
      this.cache.usedEndRow,
      this.cache.usedEndCol,
      (r) => this.cache.getRowHeight(r),
      (c) => this.cache.getColWidth(c)
    );
    const pa = pb.printArea;
    let minX = Infinity;
    let maxX = -Infinity;
    let minY = Infinity;
    let maxY = -Infinity;
    for (const col of this.layout.cols) {
      if (col.index >= pa.c1 && col.index <= pa.c2) {
        if (col.pos < minX) minX = col.pos;
        if (col.pos + col.size > maxX) maxX = col.pos + col.size;
      }
    }
    for (const row of this.layout.rows) {
      if (row.index >= pa.r1 && row.index <= pa.r2) {
        if (row.pos < minY) minY = row.pos;
        if (row.pos + row.size > maxY) maxY = row.pos + row.size;
      }
    }
    if (!Number.isFinite(minX) || !Number.isFinite(minY)) return null;

    if (x >= minX - 4 && x <= maxX + 4) {
      for (const br of pb.rowBreaks) {
        const slot = this.layout.rows.find((s) => s.index === br.index);
        if (slot && Math.abs(y - slot.pos) <= 5) {
          return { axis: "row", oldIndex: br.index, area: pa };
        }
      }
    }
    if (y >= minY - 4 && y <= maxY + 4) {
      for (const bc of pb.colBreaks) {
        const slot = this.layout.cols.find((s) => s.index === bc.index);
        if (slot && Math.abs(x - slot.pos) <= 5) {
          return { axis: "col", oldIndex: bc.index, area: pa };
        }
      }
    }
    return null;
  }

  private snapRowBoundary(y: number): { index: number; pos: number } {
    let bestIdx = 0;
    let bestPos = this.state.showHeaders ? COL_HEADER_HEIGHT : 0;
    let bestDist = Infinity;
    for (const row of this.layout.rows) {
      const dTop = Math.abs(y - row.pos);
      if (dTop < bestDist) {
        bestDist = dTop;
        bestIdx = row.index;
        bestPos = row.pos;
      }
      const dBot = Math.abs(y - (row.pos + row.size));
      if (dBot < bestDist) {
        bestDist = dBot;
        bestIdx = row.index + 1;
        bestPos = row.pos + row.size;
      }
    }
    return { index: bestIdx, pos: bestPos };
  }

  private snapColBoundary(x: number): { index: number; pos: number } {
    let bestIdx = 0;
    let bestPos = this.state.showHeaders ? ROW_HEADER_WIDTH : 0;
    let bestDist = Infinity;
    for (const col of this.layout.cols) {
      const dLeft = Math.abs(x - col.pos);
      if (dLeft < bestDist) {
        bestDist = dLeft;
        bestIdx = col.index;
        bestPos = col.pos;
      }
      const dRight = Math.abs(x - (col.pos + col.size));
      if (dRight < bestDist) {
        bestDist = dRight;
        bestIdx = col.index + 1;
        bestPos = col.pos + col.size;
      }
    }
    return { index: bestIdx, pos: bestPos };
  }
}

function defaultPageSetup(): PageSetup {
  return {
    custom: true,
    landscape: false,
    paper: "A4",
    margins: { top: 0.75, bottom: 0.75, left: 0.7, right: 0.7, header: 0.3, footer: 0.3 },
    scale: 100,
    fitToPage: false,
    fitWidth: 1,
    fitHeight: 1,
    printGridlines: false,
    printHeadings: false,
    centerH: false,
    centerV: false,
    rowBreaks: [],
    colBreaks: []
  };
}

function extractFormulaHighlights(raw: string): FormulaHighlight[] {
  if (!raw.startsWith("=")) return [];
  const regex = /\$?[A-Z]{1,3}\$?[1-9]\d*(?::\$?[A-Z]{1,3}\$?[1-9]\d*)?/gi;
  const matches = raw.match(regex);
  if (!matches) return [];

  const out: FormulaHighlight[] = [];
  for (let i = 0; i < matches.length; i++) {
    const token = matches[i];
    if (!token) continue;
    const clean = token.replace(/\$/g, "");
    const parts = clean.split(":");
    const p1 = parts[0] ? parseA1(parts[0]) : null;
    if (!p1) continue;
    const p2 = parts[1] ? parseA1(parts[1]) : p1;
    if (!p2) continue;
    out.push({
      range: { r1: p1.r, c1: p1.c, r2: p2.r, c2: p2.c },
      color: REF_COLORS[i % REF_COLORS.length] ?? "#2563eb"
    });
  }
  return out;
}

function matchesShortcutCombo(e: KeyboardEvent, combo: string, primaryMod: "Ctrl" | "Meta"): boolean {
  const trimmed = combo.trim();
  if (!trimmed) return false;
  const parts = trimmed.split("+").map((p) => p.trim()).filter((p) => p.length > 0);
  if (trimmed.endsWith("+")) parts.push("+");
  if (parts.length === 0) return false;

  let needCtrl = false;
  let needMeta = false;
  let needAlt = false;
  let needShift = false;
  let keyToken = "";

  for (const part of parts) {
    const low = part.toLowerCase();
    if (low === "mod") {
      if (primaryMod === "Meta") needMeta = true;
      else needCtrl = true;
    } else if (low === "ctrl" || low === "control") {
      needCtrl = true;
    } else if (low === "cmd" || low === "meta" || low === "command") {
      needMeta = true;
    } else if (low === "alt" || low === "option") {
      needAlt = true;
    } else if (low === "shift") {
      needShift = true;
    } else {
      keyToken = part;
    }
  }
  if (!keyToken) return false;
  if (e.ctrlKey !== needCtrl || e.metaKey !== needMeta || e.altKey !== needAlt || e.shiftKey !== needShift) {
    return false;
  }

  const upper = keyToken.toUpperCase();
  if (/^[A-Z]$/.test(upper)) {
    return e.code === `Key${upper}` || e.key.toUpperCase() === upper;
  }
  if (/^[0-9]$/.test(keyToken)) {
    return e.code === `Digit${keyToken}` || e.key === keyToken;
  }
  if (/^F([1-9]|1[0-2])$/i.test(keyToken)) {
    return e.key.toUpperCase() === upper || e.code.toUpperCase() === upper;
  }
  const codeMap: Record<string, string> = {
    "=": "Equal",
    "+": "Equal",
    "-": "Minus",
    "`": "Backquote",
    ";": "Semicolon",
    "'": "Quote",
    "SPACE": "Space"
  };
  const expectedCode = codeMap[upper];
  if (expectedCode && e.code === expectedCode) return true;
  return e.key.toLowerCase() === keyToken.toLowerCase();
}

function cycleF4AnchorAtCursor(text: string, cursor: number): { text: string; cursor: number } | null {
  const re = /(\$?)([A-Z]{1,3})(\$?)([1-9]\d*)/gi;
  let match = re.exec(text);
  while (match) {
    const start = match.index;
    const end = start + match[0].length;
    if (cursor >= start && cursor <= end) {
      const absCol = match[1] === "$";
      const col = match[2] ?? "";
      const absRow = match[3] === "$";
      const row = match[4] ?? "";
      let next: string;
      if (!absCol && !absRow) next = `$${col}$${row}`;
      else if (absCol && absRow) next = `${col}$${row}`;
      else if (!absCol && absRow) next = `$${col}${row}`;
      else next = `${col}${row}`;
      return {
        text: text.slice(0, start) + next + text.slice(end),
        cursor: start + next.length
      };
    }
    match = re.exec(text);
  }
  return null;
}

/** Clips whole-column/row selections to the used area so data commands stay small. */
export function clipToUsed(sel: CellRange, usedEndRow: number, usedEndCol: number): CellRange {
  const out = { ...sel };
  if (sel.r1 === 0 && sel.r2 === MAX_ROWS - 1) out.r2 = Math.max(0, usedEndRow);
  if (sel.c1 === 0 && sel.c2 === MAX_COLS - 1) out.c2 = Math.max(0, usedEndCol);
  return out;
}
