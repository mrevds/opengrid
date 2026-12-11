import type { BackendAPI } from "../bridge/api";
import type { CellStyle, EnterMove, ImageSpec, MutationResponse, SelectionStats, TraceResult, WorkbookMeta } from "../bridge/types";
import { ContextMenu } from "../ui/ContextMenu";
import { openInputModal } from "../ui/Modal";
import {
  CanvasRenderer,
  computeVisibleLayout,
  type FormulaHighlight,
  readThemeFromCSS,
  type RenderState,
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
  onPrintRequested(): void;
  onFormatCellsRequested(): void;
  onFlashFillRequested(): void;
  onFilterHeaderClicked(col: number, screenX: number, screenY: number): void;
  onImagesChange(images: ImageSpec[]): void;
  onViewportTransform?(vp: OverlayViewport): void;
  onError(message: string): void;
}

type DragMode =
  | { kind: "none" }
  | { kind: "select" }
  | { kind: "formulaPick"; anchor: CellPos; insertAt: number }
  | { kind: "fill"; src: CellRange }
  | { kind: "move"; src: CellRange; offsetR: number; offsetC: number }
  | { kind: "resizeCol"; col: number; startX: number; origW: number }
  | { kind: "resizeRow"; row: number; startY: number; origH: number };

export class GridController {
  private readonly host: HTMLElement;
  private readonly canvas: HTMLCanvasElement;
  private readonly ctx: CanvasRenderingContext2D;
  private readonly editor: HTMLTextAreaElement;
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
  private primaryMod: "Ctrl" | "Meta" = "Ctrl";
  private lastCopyOrigin: CellPos | null = null;
  private lastCopiedTSV = "";
  private lastCopiedRawTSV = "";
  private lastCopySheetId = "";
  private pendingCutRange: { sheetId: string; r1: number; c1: number; r2: number; c2: number } | null = null;
  private formatPainterSource: CellPos | null = null;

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
    const clamped = Math.max(0.5, Math.min(2.0, Math.round(nextZoom * 20) / 20));
    if (clamped === this.state.zoom) return;
    this.state.zoom = clamped;
    const rect = this.host.getBoundingClientRect();
    this.resizeCanvas(rect.width, rect.height);
    this.cb.onZoomChange(clamped);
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

  getActiveSelection(): CellRange {
    return normalizeRange(this.state.selection);
  }

  getActiveCell(): CellPos {
    return { r: this.state.active.r, c: this.state.active.c };
  }

  updateFormulaHighlights(raw: string): void {
    this.state.formulaHighlights = extractFormulaHighlights(raw);
    this.scheduleRender();
  }

  /** Commits the formula bar text to the active cell, then moves the selection by (dRow, dCol). */
  async commitExternalFormulaBar(raw: string, dRow = 0, dCol = 0): Promise<void> {
    this.state.formulaHighlights = [];
    try {
      const resp = await this.api.SetCellInput(
        this.cache.sheetId,
        this.state.active.r,
        this.state.active.c,
        raw
      );
      this.handleMutation(resp);
      if (dRow !== 0 || dCol !== 0) this.moveSelection(dRow, dCol, false);
    } catch (err) {
      this.cb.onError(String(err));
    }
    this.canvas.focus();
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

    if (!force && !this.cache.needsFetch(startRow, endRow, startCol, endCol)) {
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
      this.cb.onImagesChange(this.cache.images);
      this.scheduleRender();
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
      const stepRows = Math.round(e.deltaY / 28);
      const stepCols = Math.round((e.shiftKey ? e.deltaY : e.deltaX) / 60);
      if (e.shiftKey) {
        this.state.leftCol = Math.max(0, Math.min(MAX_COLS - 1, this.state.leftCol + stepCols));
      } else {
        this.state.topRow = Math.max(0, Math.min(MAX_ROWS - 1, this.state.topRow + stepRows));
        this.state.leftCol = Math.max(0, Math.min(MAX_COLS - 1, this.state.leftCol + stepCols));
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
            this.state.selection = { r1: 0, c1: col, r2: Math.min(MAX_ROWS - 1, Math.max(999, this.cache.usedEndRow)), c2: col };
            this.scheduleRender();
            void this.notifySelection();
          }
          const sel = normalizeRange(this.state.selection);
          this.contextMenu.show(e.clientX, e.clientY, [
            { label: "Вырезать", shortcut: `${modLbl}X`, onClick: () => { void this.cutSelection(); } },
            { label: "Копировать", shortcut: `${modLbl}C`, onClick: () => { void this.copySelection(); } },
            { label: "Вставить", shortcut: `${modLbl}V`, onClick: () => { void this.pasteClipboard(); } },
            { separator: true },
            {
              label: "Вставить столбец слева",
              onClick: () => { void this.api.InsertCols(sid, sel.c1, sel.c2 - sel.c1 + 1).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Удалить столбец(ы)",
              danger: true,
              onClick: () => { void this.api.DeleteCols(sid, sel.c1, sel.c2 - sel.c1 + 1).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Очистить содержимое",
              shortcut: "Del",
              onClick: () => { void this.api.ClearRange(sid, sel.r1, sel.c1, sel.r2, sel.c2, false).then((r) => { this.handleMutation(r); }); }
            },
            { separator: true },
            {
              label: "Скрыть столбец(ы)",
              onClick: () => { void this.api.SetColsHidden(sid, sel.c1, sel.c2, true).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Показать скрытые столбцы",
              onClick: () => {
                void this.api.SetColsHidden(sid, Math.max(0, sel.c1 - 1), sel.c2 + 1, false).then((r) => { this.handleMutation(r); });
              }
            },
            {
              label: "Автоподбор ширины столбца",
              onClick: () => { void this.api.AutoFitCol(sid, sel.c1).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Ширина столбца...",
              onClick: () => {
                openInputModal({
                  title: "Ширина столбца",
                  label: "Ширина в пикселях (по умолчанию 104):",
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
            this.state.selection = { r1: row, c1: 0, r2: row, c2: Math.max(50, this.cache.usedEndCol) };
            this.scheduleRender();
            void this.notifySelection();
          }
          const sel = normalizeRange(this.state.selection);
          this.contextMenu.show(e.clientX, e.clientY, [
            { label: "Вырезать", shortcut: `${modLbl}X`, onClick: () => { void this.cutSelection(); } },
            { label: "Копировать", shortcut: `${modLbl}C`, onClick: () => { void this.copySelection(); } },
            { label: "Вставить", shortcut: `${modLbl}V`, onClick: () => { void this.pasteClipboard(); } },
            { separator: true },
            {
              label: "Вставить строку выше",
              onClick: () => { void this.api.InsertRows(sid, sel.r1, sel.r2 - sel.r1 + 1).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Удалить строку(и)",
              danger: true,
              onClick: () => { void this.api.DeleteRows(sid, sel.r1, sel.r2 - sel.r1 + 1).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Очистить содержимое",
              shortcut: "Del",
              onClick: () => { void this.api.ClearRange(sid, sel.r1, sel.c1, sel.r2, sel.c2, false).then((r) => { this.handleMutation(r); }); }
            },
            { separator: true },
            {
              label: "Скрыть строку(и)",
              onClick: () => { void this.api.SetRowsHidden(sid, sel.r1, sel.r2, true).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Показать скрытые строки",
              onClick: () => {
                void this.api.SetRowsHidden(sid, Math.max(0, sel.r1 - 1), sel.r2 + 1, false).then((r) => { this.handleMutation(r); });
              }
            },
            {
              label: "Автоподбор высоты строки",
              onClick: () => { void this.api.AutoFitRow(sid, sel.r1).then((r) => { this.handleMutation(r); }); }
            },
            {
              label: "Высота строки...",
              onClick: () => {
                openInputModal({
                  title: "Высота строки",
                  label: "Высота в пикселях (по умолчанию 22):",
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
      const sel = normalizeRange(this.state.selection);
      this.contextMenu.show(e.clientX, e.clientY, [
        { label: "Вырезать", shortcut: `${modLbl}X`, onClick: () => { void this.cutSelection(); } },
        { label: "Копировать", shortcut: `${modLbl}C`, onClick: () => { void this.copySelection(); } },
        { label: "Вставить", shortcut: `${modLbl}V`, onClick: () => { void this.pasteClipboard(); } },
        { label: "Вставить только значения", onClick: () => { void this.pasteSpecial("values"); } },
        { label: "Транспонировать при вставке", onClick: () => { void this.pasteSpecial("transpose"); } },
        { separator: true },
        { label: "Формат по образцу", onClick: () => { this.armFormatPainter(); } },
        {
          label: "Добавить / изменить примечание...",
          onClick: () => {
            const act = this.state.active;
            const cur = this.cache.getCell(act.r, act.c)?.cm ?? "";
            openInputModal({
              title: "Примечание к ячейке",
              label: "Текст примечания (оставьте пустым для удаления):",
              initialValue: cur,
              onConfirm: (next) => {
                void this.api.SetComment(sid, act.r, act.c, next).then((r) => {
                  this.handleMutation(r);
                });
              }
            });
          }
        },
        {
          label: "Гиперссылка...",
          shortcut: `${modLbl}K`,
          onClick: () => { this.promptHyperlink(); }
        },
        { separator: true },
        {
          label: "Вставить строку выше",
          onClick: () => {
            void this.api.InsertRows(sid, sel.r1, sel.r2 - sel.r1 + 1).then((r) => { this.handleMutation(r); });
          }
        },
        {
          label: "Удалить строку(и)",
          danger: true,
          onClick: () => {
            void this.api.DeleteRows(sid, sel.r1, sel.r2 - sel.r1 + 1).then((r) => { this.handleMutation(r); });
          }
        },
        {
          label: "Вставить столбец слева",
          onClick: () => {
            void this.api.InsertCols(sid, sel.c1, sel.c2 - sel.c1 + 1).then((r) => { this.handleMutation(r); });
          }
        },
        {
          label: "Удалить столбец(ы)",
          danger: true,
          onClick: () => {
            void this.api.DeleteCols(sid, sel.c1, sel.c2 - sel.c1 + 1).then((r) => { this.handleMutation(r); });
          }
        },
        {
          label: "Скрыть строку",
          onClick: () => {
            void this.api.SetRowHidden(sid, sel.r1, true).then((r) => { this.handleMutation(r); });
          }
        },
        {
          label: "Автоподбор ширины столбца",
          onClick: () => {
            void this.api.AutoFitCol(sid, sel.c1).then((r) => { this.handleMutation(r); });
          }
        },
        { separator: true },
        {
          label: "Очистить содержимое",
          shortcut: "Del",
          onClick: () => {
            void this.api.ClearRange(sid, sel.r1, sel.c1, sel.r2, sel.c2, false).then((r) => { this.handleMutation(r); });
          }
        },
        {
          label: "Очистить всё (текст и формат)",
          onClick: () => {
            void this.api.ClearRange(sid, sel.r1, sel.c1, sel.r2, sel.c2, true).then((r) => { this.handleMutation(r); });
          }
        }
      ]);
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
          r2: Math.max(99, this.cache.usedEndRow),
          c2: Math.max(25, this.cache.usedEndCol)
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
          this.state.selection = { r1: 0, c1: col, r2: Math.min(MAX_ROWS - 1, Math.max(999, this.cache.usedEndRow)), c2: col };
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
          this.state.selection = { r1: row, c1: 0, r2: row, c2: Math.max(50, this.cache.usedEndCol) };
          this.state.extraSelections = [];
          this.scheduleRender();
          void this.notifySelection();
        }
        return;
      }

      // Fill Handle
      if (this.hitFillHandle(x, y)) {
        const src = normalizeRange(this.state.selection);
        this.drag = { kind: "fill", src };
        this.state.fillPreview = src;
        this.scheduleRender();
        return;
      }

      // Drag & Drop move selection when grabbing the green selection border
      if (this.hitSelectionBorder(x, y)) {
        const src = normalizeRange(this.state.selection);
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
        if (this.formatPainterSource) {
          this.canvas.style.cursor = "copy";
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
          const sel = normalizeRange(this.state.selection);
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
      // Double-click Fill Handle -> auto-fill down to end of adjacent column!
      if (this.hitFillHandle(x, y)) {
        const sel = normalizeRange(this.state.selection);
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
        this.state.active = cell;
        void this.beginEdit(cell, null);
      }
    });

    // Shortcuts bound by physical event.code (works on Russian & English Ubuntu layouts).
    this.canvas.addEventListener("keydown", (e) => {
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
            const sel = normalizeRange(this.state.selection);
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
            const sel = normalizeRange(this.state.selection);
            void this.api
              .FillRight(this.cache.sheetId, sel.r1, sel.c1, sel.r2, sel.c2)
              .then((r) => { this.handleMutation(r); });
            return;
          }
          case "KeyL":
            if (e.shiftKey) {
              e.preventDefault();
              const sel = normalizeRange(this.state.selection);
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
            this.state.selection = {
              r1: 0,
              c1: this.state.active.c,
              r2: Math.min(MAX_ROWS - 1, Math.max(999, this.cache.usedEndRow)),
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
            if (e.shiftKey) {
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
          c2: Math.max(50, this.cache.usedEndCol)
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
          this.moveSelection(0, e.shiftKey ? -1 : 1, false);
          return;
        case "Enter": {
          e.preventDefault();
          const [dr, dc] = this.enterStep(e.shiftKey);
          this.moveSelection(dr, dc, false);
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
        case "F5":
          e.preventDefault();
          this.cb.onGoToRequested();
          return;
        case "F9":
          e.preventDefault();
          void this.api.RecalcNow().then((r) => { this.handleMutation(r); });
          return;
        case "Delete":
        case "Backspace": {
          e.preventDefault();
          const sel = normalizeRange(this.state.selection);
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

      if (!mod && !e.altKey && e.key.length === 1) {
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
      if (e.key === "F4" && this.editor.value.startsWith("=")) {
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
      if (e.key === "Enter") {
        e.preventDefault();
        const [dr, dc] = this.enterStep(e.shiftKey);
        void this.finishEdit(true).then(() => {
          this.moveSelection(dr, dc, false);
          this.canvas.focus();
        });
      } else if (e.key === "Tab") {
        e.preventDefault();
        void this.finishEdit(true).then(() => {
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
    if (!dtoCell?.cm) {
      this.tooltip.style.display = "none";
      return;
    }
    this.tooltip.textContent = dtoCell.cm;
    this.tooltip.style.left = `${String(Math.min(x + 14, this.host.clientWidth - 220))}px`;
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

  private async finishEdit(commit: boolean): Promise<void> {
    if (!this.editing) return;
    this.editing = false;
    const val = this.editor.value;
    const target = this.editingCell;
    this.editor.style.display = "none";
    this.state.formulaHighlights = [];
    this.scheduleRender();
    if (!commit) {
      void this.notifySelection();
      return;
    }
    try {
      const resp = await this.api.SetCellInput(this.cache.sheetId, target.r, target.c, val);
      this.handleMutation(resp);
    } catch (err) {
      this.cb.onError(String(err));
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
    const sel = normalizeRange(this.state.selection);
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
    const sel = normalizeRange(this.state.selection);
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
    const sel = normalizeRange(this.state.selection);
    // Excel behavior: defer clearing the source range until the user actually pastes internally.
    this.pendingCutRange = { sheetId: this.cache.sheetId, ...sel };
    this.scheduleRender();
  }

  async pasteClipboard(): Promise<void> {
    const text = await this.readClipboardText();
    if (!text) return;
    const internalMatch = this.lastCopyOrigin !== null && text === this.lastCopiedTSV;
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
      this.cb.onError("Сначала скопируйте ячейки в OpenGrid (Ctrl+C)");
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
      title: "Гиперссылка",
      label: "Адрес URL (оставьте пустым для удаления):",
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
    const sel = normalizeRange(this.state.selection);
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
    const sel = normalizeRange(this.state.selection);
    const row = this.layout.rows.find((s) => s.index === sel.r2);
    const col = this.layout.cols.find((s) => s.index === sel.c2);
    if (!row || !col) return false;
    return Math.abs(x - (col.pos + col.size)) <= 6 && Math.abs(y - (row.pos + row.size)) <= 6;
  }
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
