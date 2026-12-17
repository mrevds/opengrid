import type { CellDTO, CellStyle, FontStyle, PageSetup, SparklineDTO, TraceResult } from "../bridge/types";
import { resolveCanvasFontStack } from "../ui/fonts";
import { type CellPos, type CellRange, colToName, MAX_COLS, MAX_ROWS, normalizeRange } from "./coords";
import { computePageBreakLayout } from "./PageBreakPreview";
import {
  COL_HEADER_HEIGHT,
  ROW_HEADER_WIDTH,
  type ViewportCache
} from "./ViewportCache";

export const SPLIT_BAR_SIZE = 5;

export interface SplitState {
  /** Pixel X of vertical split bar in canvas coordinates (<= headerW means no vertical split). */
  splitX: number;
  /** Pixel Y of horizontal split bar in canvas coordinates (<= headerH means no horizontal split). */
  splitY: number;
  /** Top row scrolled in the top pane (pane 0). Bottom pane uses state.topRow. */
  paneTopRow: number;
  /** Left column scrolled in the left pane (pane 0). Right pane uses state.leftCol. */
  paneLeftCol: number;
}

export interface BreakDragGuide {
  axis: "row" | "col";
  pos: number;
}

export interface GridTheme {
  bg: string;
  headerBg: string;
  headerActive: string;
  headerText: string;
  gridLine: string;
  border: string;
  text: string;
  errorText: string;
  accent: string;
  selectionFill: string;
  freezeLine: string;
  fontFamily: string;
}

export interface FormulaHighlight {
  range: CellRange;
  color: string;
}

export interface RenderState {
  width: number;
  height: number;
  zoom: number;
  showFormulas: boolean;
  showGridlines: boolean;
  showHeaders: boolean;
  r1c1?: boolean;
  showAllComments?: boolean;
  pageBreakMode?: boolean;
  pageSetup?: PageSetup | null;
  breakDragGuide?: BreakDragGuide | null;
  split?: SplitState | null;
  backgroundImage?: HTMLImageElement | null;
  topRow: number;
  leftCol: number;
  active: CellPos;
  selection: CellRange;
  extraSelections: CellRange[];
  copyRange: CellRange | null;
  fillPreview: CellRange | null;
  formulaHighlights: FormulaHighlight[];
  trace: TraceResult | null;
  resizeGuideX: number | null;
  resizeGuideY: number | null;
}

export interface AxisSlot {
  index: number;
  pos: number;
  size: number;
  pane?: 0 | 1;
}

export interface VisibleLayout {
  rows: AxisSlot[];
  cols: AxisSlot[];
}

export function readThemeFromCSS(): GridTheme {
  const cs = getComputedStyle(document.documentElement);
  const get = (name: string, fallback: string): string =>
    cs.getPropertyValue(name).trim() || fallback;
  return {
    bg: get("--og-bg", "#ffffff"),
    headerBg: get("--og-header-bg", "#f5f4f2"),
    headerActive: get("--og-header-active", "#fef3c7"),
    headerText: get("--og-text-muted", "#605e5c"),
    gridLine: get("--og-grid-line", "#e2dfdc"),
    border: get("--og-border", "#d6d3d1"),
    text: get("--og-text", "#201f1e"),
    errorText: get("--og-error", "#c50f1f"),
    accent: get("--og-accent", "#b45309"),
    selectionFill: get("--og-accent-soft", "rgba(180, 83, 9, 0.13)"),
    freezeLine: "#8a8886",
    fontFamily: get("--og-font-ui", "-apple-system, BlinkMacSystemFont, Segoe UI, Ubuntu, sans-serif")
  };
}

export function computeVisibleLayout(cache: ViewportCache, state: RenderState): VisibleLayout {
  const headerH = state.showHeaders ? COL_HEADER_HEIGHT : 0;
  const headerW = state.showHeaders ? ROW_HEADER_WIDTH : 0;
  const sp = state.split;
  const hasSplitY = Boolean(sp && sp.splitY > headerH + 20 && sp.splitY < state.height - 20);
  const hasSplitX = Boolean(sp && sp.splitX > headerW + 20 && sp.splitX < state.width - 20);

  const rows: AxisSlot[] = [];
  if (hasSplitY && sp) {
    let y = headerH;
    for (let r = sp.paneTopRow; r < MAX_ROWS && y < sp.splitY; r++) {
      const h = cache.getRowHeight(r);
      if (h <= 0) continue;
      const clipped = Math.min(h, sp.splitY - y);
      rows.push({ index: r, pos: y, size: clipped, pane: 0 });
      y += h;
    }
    y = sp.splitY + SPLIT_BAR_SIZE;
    for (let r = state.topRow; r < MAX_ROWS && y < state.height; r++) {
      const h = cache.getRowHeight(r);
      if (h <= 0) continue;
      rows.push({ index: r, pos: y, size: h, pane: 1 });
      y += h;
    }
  } else {
    let y = headerH;
    for (let r = 0; r < cache.freezeRows && y < state.height; r++) {
      const h = cache.getRowHeight(r);
      if (h <= 0) continue;
      rows.push({ index: r, pos: y, size: h, pane: 0 });
      y += h;
    }
    const scrollStartRow = Math.max(state.topRow, cache.freezeRows);
    for (let r = scrollStartRow; r < MAX_ROWS && y < state.height; r++) {
      const h = cache.getRowHeight(r);
      if (h <= 0) continue;
      rows.push({ index: r, pos: y, size: h, pane: 1 });
      y += h;
    }
  }

  const cols: AxisSlot[] = [];
  if (hasSplitX && sp) {
    let x = headerW;
    for (let c = sp.paneLeftCol; c < MAX_COLS && x < sp.splitX; c++) {
      const w = cache.getColWidth(c);
      if (w <= 0) continue;
      const clipped = Math.min(w, sp.splitX - x);
      cols.push({ index: c, pos: x, size: clipped, pane: 0 });
      x += w;
    }
    x = sp.splitX + SPLIT_BAR_SIZE;
    for (let c = state.leftCol; c < MAX_COLS && x < state.width; c++) {
      const w = cache.getColWidth(c);
      if (w <= 0) continue;
      cols.push({ index: c, pos: x, size: w, pane: 1 });
      x += w;
    }
  } else {
    let x = headerW;
    for (let c = 0; c < cache.freezeCols && x < state.width; c++) {
      const w = cache.getColWidth(c);
      if (w <= 0) continue;
      cols.push({ index: c, pos: x, size: w, pane: 0 });
      x += w;
    }
    const scrollStartCol = Math.max(state.leftCol, cache.freezeCols);
    for (let c = scrollStartCol; c < MAX_COLS && x < state.width; c++) {
      const w = cache.getColWidth(c);
      if (w <= 0) continue;
      cols.push({ index: c, pos: x, size: w, pane: 1 });
      x += w;
    }
  }

  return { rows, cols };
}

export class CanvasRenderer {
  /** Workbook default ("Normal") font for cells without their own font. */
  defaultFontFamily = "";
  defaultFontSize = 11;

  render(
    ctx: CanvasRenderingContext2D,
    cache: ViewportCache,
    state: RenderState,
    layout: VisibleLayout,
    theme: GridTheme
  ): void {
    const { width, height } = state;
    const sel = normalizeRange(state.selection);

    const headerH = state.showHeaders ? COL_HEADER_HEIGHT : 0;
    const headerW = state.showHeaders ? ROW_HEADER_WIDTH : 0;

    // 1. Background (solid color + optional tiled sheet background picture)
    ctx.fillStyle = theme.bg;
    ctx.fillRect(0, 0, width, height);
    const bgImg = state.backgroundImage;
    if (bgImg && bgImg.complete && bgImg.naturalWidth > 0) {
      const pat = ctx.createPattern(bgImg, "repeat");
      if (pat) {
        ctx.save();
        ctx.beginPath();
        ctx.rect(headerW, headerH, width - headerW, height - headerH);
        ctx.clip();
        ctx.globalAlpha = 0.85;
        ctx.fillStyle = pat;
        ctx.fillRect(headerW, headerH, width - headerW, height - headerH);
        ctx.restore();
      }
    }

    // 2. Grid lines (0.5px snapped for razor-sharp 1px lines on Ubuntu HiDPI)
    if (state.showGridlines) {
      ctx.strokeStyle = theme.gridLine;
      ctx.lineWidth = 1;
      ctx.beginPath();
      for (const col of layout.cols) {
        const x = Math.floor(col.pos + col.size) + 0.5;
        ctx.moveTo(x, headerH);
        ctx.lineTo(x, height);
      }
      for (const row of layout.rows) {
        const y = Math.floor(row.pos + row.size) + 0.5;
        ctx.moveTo(headerW, y);
        ctx.lineTo(width, y);
      }
      ctx.stroke();
    }

    // 2b. Structured Table visual styling (header fill, banded row stripes, total row, outer border)
    const tableHeaderCells = new Set<string>();
    const tableTotalCells = new Set<string>();
    for (const tbl of cache.tables) {
      const r1 = Math.min(tbl.range.start.r, tbl.range.end.r);
      const r2 = Math.max(tbl.range.start.r, tbl.range.end.r);
      const c1 = Math.min(tbl.range.start.c, tbl.range.end.c);
      const c2 = Math.max(tbl.range.start.c, tbl.range.end.c);
      const accent = tbl.accentColor && tbl.accentColor !== "#2563EB" ? tbl.accentColor : theme.accent;

      for (const row of layout.rows) {
        if (row.index < r1 || row.index > r2) continue;
        for (const col of layout.cols) {
          if (col.index < c1 || col.index > c2) continue;
          if (tbl.hasHeaderRow && row.index === r1) {
            ctx.fillStyle = accent;
            ctx.fillRect(col.pos, row.pos, col.size, row.size);
            tableHeaderCells.add(`${String(row.index)}:${String(col.index)}`);
          } else if (tbl.hasTotalRow && row.index === r2) {
            ctx.fillStyle = "rgba(37, 99, 235, 0.10)";
            ctx.fillRect(col.pos, row.pos, col.size, row.size);
            ctx.strokeStyle = accent;
            ctx.lineWidth = 1.5;
            ctx.beginPath();
            ctx.moveTo(col.pos, row.pos + 0.5);
            ctx.lineTo(col.pos + col.size, row.pos + 0.5);
            ctx.stroke();
            tableTotalCells.add(`${String(row.index)}:${String(col.index)}`);
          } else if (tbl.showRowStripes && (row.index - r1) % 2 === 0) {
            ctx.fillStyle = "rgba(37, 99, 235, 0.055)";
            ctx.fillRect(col.pos, row.pos, col.size, row.size);
          }
        }
      }
      this.drawRangeOverlay(ctx, layout, { r1, c1, r2, c2 }, "", accent, 1.5, false);
    }

    // 3. Cells (CF Color Scales & Data Bars, fill, borders, overflow/wrap/### text, comments, dropdowns)
    const rowMap = new Map<number, AxisSlot>();
    for (const row of layout.rows) rowMap.set(row.index, row);
    const colMap = new Map<number, AxisSlot>();
    for (const col of layout.cols) colMap.set(col.index, col);

    const hiddenByMerge = new Set<string>();
    for (const m of cache.merges) {
      for (let r = m.r1; r <= m.r2; r++) {
        for (let c = m.c1; c <= m.c2; c++) {
          if (r !== m.r1 || c !== m.c1) {
            hiddenByMerge.add(`${String(r)}:${String(c)}`);
          }
        }
      }
    }

    for (const row of layout.rows) {
      for (const col of layout.cols) {
        if (hiddenByMerge.has(`${String(row.index)}:${String(col.index)}`)) continue;

        let cellW = col.size;
        let cellH = row.size;
        const merge = cache.merges.find((m) => m.r1 === row.index && m.c1 === col.index);
        if (merge) {
          cellW = 0;
          for (let mc = merge.c1; mc <= merge.c2; mc++) cellW += cache.getColWidth(mc);
          cellH = 0;
          for (let mr = merge.r1; mr <= merge.r2; mr++) cellH += cache.getRowHeight(mr);
        }

        const cell = cache.getCell(row.index, col.index);
        if (!cell && !merge) continue;
        const st = cache.getStyle(cell?.s);

        // Compute horizontal text overflow width into empty right neighbors (Excel behavior).
        let overflowW = cellW;
        if (cell && cell.d && cell.k === 2 && !st?.align?.wrap && (st?.align?.h ?? 0) <= 1) {
          for (let nc = col.index + 1; nc < col.index + 8; nc++) {
            const neighbor = cache.getCell(row.index, nc);
            if (neighbor && neighbor.d) break;
            overflowW += cache.getColWidth(nc);
          }
        }

        const cellKeyStr = `${String(row.index)}:${String(col.index)}`;
        const isAFHeader = Boolean(
          cache.autoFilter &&
          row.index === cache.autoFilter.r1 &&
          col.index >= cache.autoFilter.c1 &&
          col.index <= cache.autoFilter.c2
        );
        try {
          this.drawCell(
            ctx,
            col.pos,
            row.pos,
            cellW,
            isAFHeader ? cellW : overflowW,
            cellH,
            cell,
            st,
            theme,
            Boolean(merge),
            row.index === state.active.r && col.index === state.active.c,
            state.showFormulas,
            tableHeaderCells.has(cellKeyStr),
            tableTotalCells.has(cellKeyStr),
            isAFHeader
          );
        } catch {
          ctx.restore();
        }
      }
    }

    // 3b. AutoFilter dropdown buttons on header row
    if (cache.autoFilter) {
      const af = cache.autoFilter;
      const afRow = rowMap.get(af.r1);
      if (afRow) {
        for (const col of layout.cols) {
          if (col.index < af.c1 || col.index > af.c2) continue;
          const bx = col.pos + col.size - 17;
          const by = afRow.pos + Math.floor((afRow.size - 14) / 2);
          ctx.fillStyle = theme.headerBg;
          ctx.strokeStyle = theme.border;
          ctx.lineWidth = 1;
          ctx.fillRect(bx, by, 14, 14);
          ctx.strokeRect(bx + 0.5, by + 0.5, 13, 13);
          ctx.fillStyle = theme.text;
          ctx.beginPath();
          ctx.moveTo(bx + 3.5, by + 5);
          ctx.lineTo(bx + 10.5, by + 5);
          ctx.lineTo(bx + 7, by + 10);
          ctx.closePath();
          ctx.fill();
        }
      }
    }

    // 4. Selection, Extra Ctrl+Click Selections, Copy, Fill Preview, Formula Reference Highlights & Active Cell border
    if (state.showAllComments) {
      this.drawAllCommentNotes(ctx, layout, cache, state.width, state.height);
    }
    const isSingleCell = sel.r1 === sel.r2 && sel.c1 === sel.c2;
    this.drawRangeOverlay(ctx, layout, sel, isSingleCell ? "" : theme.selectionFill, theme.accent, 2, false);
    for (const extra of state.extraSelections) {
      this.drawRangeOverlay(ctx, layout, normalizeRange(extra), theme.selectionFill, theme.accent, 1.5, false);
    }

    if (state.copyRange) {
      this.drawRangeOverlay(ctx, layout, normalizeRange(state.copyRange), "", theme.accent, 2, true);
    }
    if (state.fillPreview) {
      this.drawRangeOverlay(ctx, layout, normalizeRange(state.fillPreview), "", "#0f766e", 1.5, true);
    }
    for (const fh of state.formulaHighlights) {
      this.drawRangeOverlay(ctx, layout, normalizeRange(fh.range), `${fh.color}22`, fh.color, 2, true);
    }

    const activeRow = rowMap.get(state.active.r);
    const activeCol = colMap.get(state.active.c);
    if (activeRow && activeCol) {
      ctx.strokeStyle = theme.accent;
      ctx.lineWidth = 2;
      ctx.strokeRect(activeCol.pos + 1, activeRow.pos + 1, activeCol.size - 2, activeRow.size - 2);
    }

    const endRow = rowMap.get(sel.r2);
    const endCol = colMap.get(sel.c2);
    if (endRow && endCol) {
      const hx = endCol.pos + endCol.size - 4;
      const hy = endRow.pos + endRow.size - 4;
      ctx.fillStyle = theme.accent;
      ctx.fillRect(hx, hy, 7, 7);
      ctx.strokeStyle = theme.bg;
      ctx.lineWidth = 1;
      ctx.strokeRect(hx, hy, 7, 7);
    }

    // 5. Freeze pane divider lines (skipped on axes controlled by split window)
    const sp = state.split;
    const hasSplitY = Boolean(sp && sp.splitY > headerH + 20 && sp.splitY < height - 20);
    const hasSplitX = Boolean(sp && sp.splitX > headerW + 20 && sp.splitX < width - 20);

    if (!hasSplitY && cache.freezeRows > 0) {
      let fy = headerH;
      for (let r = 0; r < cache.freezeRows; r++) fy += cache.getRowHeight(r);
      ctx.strokeStyle = theme.freezeLine;
      ctx.lineWidth = 2;
      ctx.beginPath();
      ctx.moveTo(0, fy);
      ctx.lineTo(width, fy);
      ctx.stroke();
    }
    if (!hasSplitX && cache.freezeCols > 0) {
      let fx = headerW;
      for (let c = 0; c < cache.freezeCols; c++) fx += cache.getColWidth(c);
      ctx.strokeStyle = theme.freezeLine;
      ctx.lineWidth = 2;
      ctx.beginPath();
      ctx.moveTo(fx, 0);
      ctx.lineTo(fx, height);
      ctx.stroke();
    }

    // 5b. Page Break Preview overlay (dimmed non-print cells, blue breaks, "Page N" watermarks)
    if (state.pageBreakMode) {
      this.drawPageBreakPreview(ctx, cache, state, layout, headerW, headerH, theme);
    }

    // 6. Sticky Headers (including Outline Row Group +/- buttons)
    if (state.showHeaders) {
      this.drawHeaders(ctx, cache, layout, sel, width, height, theme, Boolean(state.r1c1));
    }

    // 6a. Split window divider bars (drawn across grid & headers for clear dragging)
    if (sp && (hasSplitX || hasSplitY)) {
      this.drawSplitBars(ctx, sp, hasSplitX, hasSplitY, width, height, theme);
    }

    // 6b. Formula Auditing Trace Arrows (Precedents = Blue, Dependents = Green)
    if (state.trace) {
      this.drawTraceArrows(ctx, rowMap, colMap, state.trace);
    }

    // 7. Resize drag guide line
    if (state.resizeGuideX !== null) {
      ctx.strokeStyle = theme.accent;
      ctx.lineWidth = 1.5;
      ctx.setLineDash([4, 3]);
      ctx.beginPath();
      ctx.moveTo(state.resizeGuideX + 0.5, 0);
      ctx.lineTo(state.resizeGuideX + 0.5, height);
      ctx.stroke();
      ctx.setLineDash([]);
    }
    if (state.resizeGuideY !== null) {
      ctx.strokeStyle = theme.accent;
      ctx.lineWidth = 1.5;
      ctx.setLineDash([4, 3]);
      ctx.beginPath();
      ctx.moveTo(0, state.resizeGuideY + 0.5);
      ctx.lineTo(width, state.resizeGuideY + 0.5);
      ctx.stroke();
      ctx.setLineDash([]);
    }
  }

  private drawCell(
    ctx: CanvasRenderingContext2D,
    x: number,
    y: number,
    w: number,
    overflowW: number,
    h: number,
    cell: CellDTO | undefined,
    st: CellStyle | undefined,
    theme: GridTheme,
    isMerge: boolean,
    isActive: boolean,
    showFormulas: boolean,
    isTableHeader: boolean,
    isTableTotal: boolean,
    isAutoFilterHeader = false
  ): void {
    const bgFill = cell?.cf?.bg || st?.fill;
    if (bgFill) {
      ctx.fillStyle = bgFill;
      ctx.fillRect(x, y, w, h);
    } else if (isMerge) {
      ctx.fillStyle = theme.bg;
      ctx.fillRect(x + 0.5, y + 0.5, w - 1, h - 1);
    }

    // Conditional Formatting Data Bar inside cell
    if (cell?.cf?.barPct && cell.cf.barPct > 0) {
      const barW = Math.max(2, Math.round((w - 4) * cell.cf.barPct));
      ctx.fillStyle = `${cell.cf.barColor || "#60A5FA"}55`;
      ctx.fillRect(x + 2, y + 3, barW, Math.max(4, h - 6));
      ctx.strokeStyle = cell.cf.barColor || "#3B82F6";
      ctx.lineWidth = 1;
      ctx.strokeRect(x + 2.5, y + 3.5, barW - 1, Math.max(3, h - 7));
    }

    // In-cell Sparkline mini-chart
    if (cell?.sp && Array.isArray(cell.sp.values) && cell.sp.values.length > 0) {
      drawSparkline(ctx, x + 3, y + 3, Math.max(8, w - 6), Math.max(8, h - 6), cell.sp);
    }

    if (st?.borders) {
      const drawSide = (
        line: number | undefined,
        color: string | undefined,
        x1: number,
        y1: number,
        x2: number,
        y2: number,
        horiz: boolean
      ): void => {
        if (!line) return;
        ctx.save();
        ctx.strokeStyle = color || theme.text;
        if (line === 6) {
          // BorderDouble: two crisp parallel 1px strokes
          ctx.lineWidth = 1;
          ctx.beginPath();
          if (horiz) {
            ctx.moveTo(x1, y1 - 1.5);
            ctx.lineTo(x2, y2 - 1.5);
            ctx.moveTo(x1, y1 + 1);
            ctx.lineTo(x2, y2 + 1);
          } else {
            ctx.moveTo(x1 - 1.5, y1);
            ctx.lineTo(x2 - 1.5, y2);
            ctx.moveTo(x1 + 1, y1);
            ctx.lineTo(x2 + 1, y2);
          }
          ctx.stroke();
          ctx.restore();
          return;
        }
        if (line === 4) ctx.setLineDash([4, 2]);
        else if (line === 5) ctx.setLineDash([1.5, 2]);
        ctx.lineWidth = line === 2 ? 2 : line === 3 ? 2.8 : 1;
        ctx.beginPath();
        ctx.moveTo(x1, y1);
        ctx.lineTo(x2, y2);
        ctx.stroke();
        ctx.restore();
      };
      drawSide(st.borders.top?.line, st.borders.top?.color, x, y + 0.5, x + w, y + 0.5, true);
      drawSide(st.borders.bottom?.line, st.borders.bottom?.color, x, y + h - 0.5, x + w, y + h - 0.5, true);
      drawSide(st.borders.left?.line, st.borders.left?.color, x + 0.5, y, x + 0.5, y + h, false);
      drawSide(st.borders.right?.line, st.borders.right?.color, x + w - 0.5, y, x + w - 0.5, y + h, false);
    }

    // Conditional Formatting Icon Set (up/mid/down arrows)
    if (cell?.cf?.icon) {
      const ix = x + 4;
      const iy = y + h / 2;
      ctx.save();
      if (cell.cf.icon === "up") {
        ctx.fillStyle = "#16a34a";
        ctx.beginPath();
        ctx.moveTo(ix + 5, iy - 5);
        ctx.lineTo(ix + 10, iy + 3);
        ctx.lineTo(ix, iy + 3);
        ctx.closePath();
        ctx.fill();
      } else if (cell.cf.icon === "down") {
        ctx.fillStyle = "#dc2626";
        ctx.beginPath();
        ctx.moveTo(ix, iy - 3);
        ctx.lineTo(ix + 10, iy - 3);
        ctx.lineTo(ix + 5, iy + 5);
        ctx.closePath();
        ctx.fill();
      } else {
        ctx.fillStyle = "#ca8a04";
        ctx.beginPath();
        ctx.moveTo(ix + 1, iy - 4);
        ctx.lineTo(ix + 10, iy);
        ctx.lineTo(ix + 1, iy + 4);
        ctx.closePath();
        ctx.fill();
      }
      ctx.restore();
    }

    // Purple corner triangle for Excel 365 threaded comments
    if (cell?.th) {
      ctx.fillStyle = cell.thr ? "#C4B5FD" : "#7C3AED";
      ctx.beginPath();
      ctx.moveTo(x + w - 8, y);
      ctx.lineTo(x + w, y);
      ctx.lineTo(x + w, y + 8);
      ctx.closePath();
      ctx.fill();
    }

    // Red corner triangle for legacy cell notes
    if (cell?.cm) {
      const sz = cell.th ? 4 : 7;
      ctx.fillStyle = "#ef4444";
      ctx.beginPath();
      ctx.moveTo(x + w - sz, y);
      ctx.lineTo(x + w, y);
      ctx.lineTo(x + w, y + sz);
      ctx.closePath();
      ctx.fill();
    }

    // Data Validation dropdown indicator on active cell
    if (cell?.dd && isActive) {
      const bx = x + w - 16;
      const by = y + Math.floor((h - 14) / 2);
      ctx.fillStyle = theme.headerActive;
      ctx.fillRect(bx, by, 14, 14);
      ctx.fillStyle = theme.accent;
      ctx.beginPath();
      ctx.moveTo(bx + 3, by + 5);
      ctx.lineTo(bx + 11, by + 5);
      ctx.lineTo(bx + 7, by + 10);
      ctx.closePath();
      ctx.fill();
    }

    if (!cell || !cell.d) return;

    ctx.save();
    const rightReserve = isAutoFilterHeader ? 18 : 0;
    const effW = Math.max(8, w - rightReserve);
    const clipW = st?.align?.wrap || isAutoFilterHeader ? effW : overflowW;
    ctx.beginPath();
    ctx.rect(x + 2, y + 1, Math.max(0, clipW - 4), Math.max(0, h - 2));
    ctx.clip();

    const fontSize = Math.round((st?.font?.size || this.defaultFontSize) * 1.2);
    const weight = st?.font?.bold || isTableHeader || isTableTotal ? "700" : "400";
    const italic = st?.font?.italic ? "italic " : "";
    const family = resolveCanvasFontStack(st?.font?.family || this.defaultFontFamily || undefined, theme.fontFamily);
    ctx.font = `${italic}${weight} ${String(fontSize)}px ${family}`;

    let textColor: string;
    if (cell.k === 4) {
      textColor = theme.errorText;
    } else if (cell.hl) {
      textColor = isTableHeader ? "#ffffff" : theme.accent;
    } else if (isTableHeader && !st?.font?.color && !cell.cf?.fg) {
      textColor = "#ffffff";
    } else {
      textColor = cell.cf?.fg || st?.font?.color || theme.text;
    }
    ctx.fillStyle = textColor;

    const hAlign = st?.align?.h ?? 0;
    const indentPx = (st?.align?.indent ?? 0) * 10 + (cell.cf?.icon ? 14 : 0);
    let textAlign: CanvasTextAlign = "left";
    let textX = x + 6 + indentPx;
    if (hAlign === 3 || (hAlign === 0 && (cell.k === 1 || cell.k === 3))) {
      textAlign = "right";
      textX = x + effW - 6;
    } else if (hAlign === 2 || (hAlign === 0 && cell.k === 4)) {
      textAlign = "center";
      textX = x + effW / 2;
    }

    // Multi-line Wrap Text rendering
    if (st?.align?.wrap) {
      const lines = wrapText(ctx, cell.d, Math.max(12, w - 12));
      const lineH = fontSize + 4;
      ctx.textAlign = textAlign;
      ctx.textBaseline = "top";
      let ly = y + 3;
      for (const line of lines) {
        if (ly > y + h) break;
        ctx.fillText(line, textX, ly);
        ly += lineH;
      }
      ctx.restore();
      return;
    }

    // Rotated text rendering (-90..90 degrees)
    const rot = st?.align?.rot ?? 0;
    if (rot !== 0) {
      const displayStr = showFormulas && cell.raw ? cell.raw : cell.d;
      ctx.translate(x + w / 2, y + h / 2);
      ctx.rotate((-rot * Math.PI) / 180);
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      ctx.fillText(displayStr, 0, 0);
      ctx.restore();
      return;
    }

    const vAlign = st?.align?.v ?? 0;
    let textY = y + h / 2 + 0.5;
    if (vAlign === 1) {
      ctx.textBaseline = "top";
      textY = y + 3;
    } else if (vAlign === 2) {
      ctx.textBaseline = "bottom";
      textY = y + h - 3;
    } else {
      ctx.textBaseline = "middle";
    }

    const padLeftPx = !showFormulas && cell.pl ? ctx.measureText(cell.pl).width : 0;
    const padRightPx = !showFormulas && cell.pr ? ctx.measureText(cell.pr).width : 0;

    // Excel Accounting split layout: left token pinned to left edge, numeric/dash pinned to right edge.
    if (!showFormulas && (cell.al !== undefined || cell.ar !== undefined)) {
      const leftStr = cell.al ?? "";
      const rightStr = cell.ar ?? "";
      const leftW = leftStr ? ctx.measureText(leftStr).width : 0;
      const rightW = rightStr ? ctx.measureText(rightStr).width : 0;
      const minGap = leftStr && rightStr ? 4 : 0;

      if (cell.k === 1 && padLeftPx + leftW + rightW + padRightPx + minGap > effW - 10) {
        const hashCount = Math.max(1, Math.floor((effW - 10) / Math.max(6, ctx.measureText("#").width)));
        ctx.textAlign = "right";
        ctx.fillText("#".repeat(hashCount), x + effW - 6, textY);
      } else {
        const leftX = x + 6 + indentPx + padLeftPx;
        const rightX = x + effW - 6 - padRightPx;
        if (leftStr) {
          ctx.textAlign = "left";
          ctx.fillText(leftStr, leftX, textY);
        }
        if (rightStr) {
          ctx.textAlign = "right";
          ctx.fillText(rightStr, rightX, textY);
        }
        if (cell.af && cell.af !== " ") {
          const gapStart = leftX + leftW + 1;
          const gapEnd = rightX - rightW - 1;
          const chW = ctx.measureText(cell.af).width;
          if (chW > 0 && gapEnd - gapStart >= chW) {
            const count = Math.floor((gapEnd - gapStart) / chW);
            if (count > 0) {
              ctx.textAlign = "left";
              ctx.fillText(cell.af.repeat(count), gapStart, textY);
            }
          }
        }
      }

      const uStyle = st?.font?.underlineStyle || (st?.font?.underline ? "single" : "");
      if (uStyle || cell.hl) {
        const effU = uStyle || (cell.hl ? "single" : "");
        ctx.strokeStyle = ctx.fillStyle;
        ctx.lineWidth = 1;
        if (effU === "singleAccounting") {
          const uy = y + h - 3.5;
          ctx.beginPath();
          ctx.moveTo(x + 3, uy);
          ctx.lineTo(x + w - 3, uy);
          ctx.stroke();
        } else if (effU === "doubleAccounting") {
          const uy = y + h - 5.5;
          ctx.beginPath();
          ctx.moveTo(x + 3, uy);
          ctx.lineTo(x + w - 3, uy);
          ctx.moveTo(x + 3, uy + 2.5);
          ctx.lineTo(x + w - 3, uy + 2.5);
          ctx.stroke();
        } else if (effU === "single" || effU === "double") {
          const uy = effU === "single" ? textY + fontSize * 0.45 : textY + fontSize * 0.38;
          ctx.beginPath();
          ctx.moveTo(x + 6 + indentPx + padLeftPx, uy);
          ctx.lineTo(x + effW - 6 - padRightPx, uy);
          if (effU === "double") {
            ctx.moveTo(x + 6 + indentPx + padLeftPx, uy + 2.5);
            ctx.lineTo(x + effW - 6 - padRightPx, uy + 2.5);
          }
          ctx.stroke();
        }
      }
      ctx.restore();
      return;
    }

    if (textAlign === "left") textX += padLeftPx;
    else if (textAlign === "right") textX -= padRightPx;

    // Numeric overflow -> "###" (Excel behavior when number does not fit column width)
    let displayStr = showFormulas && cell.raw ? cell.raw : cell.d;
    if (!showFormulas && cell.k === 1 && ctx.measureText(displayStr).width + padLeftPx + padRightPx > w - 10) {
      const hashCount = Math.max(1, Math.floor((w - 10) / Math.max(6, ctx.measureText("#").width)));
      displayStr = "#".repeat(hashCount);
    }

    ctx.textAlign = textAlign;
    // Hide vertical gridlines underneath overflowing text into empty right neighbors (Excel behavior).
    if (!isAutoFilterHeader && overflowW > w && textAlign === "left") {
      const measuredW = ctx.measureText(displayStr).width;
      if (measuredW > w - 10) {
        const spillW = Math.min(overflowW - w, measuredW - (w - 10) + 8);
        if (spillW > 0) {
          ctx.fillStyle = theme.bg;
          ctx.fillRect(x + w - 1, y + 1, spillW + 1, Math.max(0, h - 2));
          ctx.fillStyle = textColor;
        }
      }
    }

    // Rich text: draw each formatted run with its own font and colour.
    if (!showFormulas && cell.k === 2 && cell.rt && cell.rt.length > 0) {
      const runFont = (rf?: FontStyle): string => {
        const fs = Math.round((rf?.size || st?.font?.size || this.defaultFontSize) * 1.2);
        const fw = rf?.bold || isTableHeader || isTableTotal ? "700" : "400";
        const fi = rf?.italic ? "italic " : "";
        const ff = resolveCanvasFontStack(rf?.family || st?.font?.family || this.defaultFontFamily || undefined, theme.fontFamily);
        return `${fi}${fw} ${String(fs)}px ${ff}`;
      };
      const baseFont = ctx.font;
      const totalW = cell.rt.reduce((sum, run) => {
        ctx.font = runFont(run.f);
        return sum + ctx.measureText(run.t).width;
      }, 0);
      let rx = textX;
      if (textAlign === "right") rx = textX - totalW;
      else if (textAlign === "center") rx = textX - totalW / 2;
      const baseAlign = ctx.textAlign;
      ctx.textAlign = "left";
      for (const run of cell.rt) {
        ctx.font = runFont(run.f);
        ctx.fillStyle = run.f?.color || textColor;
        ctx.fillText(run.t, rx, textY);
        const runW = ctx.measureText(run.t).width;
        const uStyle = run.f?.underlineStyle || (run.f?.underline ? "single" : "");
        if (uStyle === "single" || uStyle === "double") {
          ctx.strokeStyle = ctx.fillStyle;
          ctx.lineWidth = 1;
          const uy = uStyle === "single" ? textY + fontSize * 0.45 : textY + fontSize * 0.38;
          ctx.beginPath();
          ctx.moveTo(rx, uy);
          ctx.lineTo(rx + runW, uy);
          if (uStyle === "double") {
            ctx.moveTo(rx, uy + 2.5);
            ctx.lineTo(rx + runW, uy + 2.5);
          }
          ctx.stroke();
        }
        if (run.f?.strikethrough) {
          ctx.strokeStyle = ctx.fillStyle;
          ctx.lineWidth = 1;
          ctx.beginPath();
          ctx.moveTo(rx, textY);
          ctx.lineTo(rx + runW, textY);
          ctx.stroke();
        }
        rx += runW;
      }
      ctx.textAlign = baseAlign;
      ctx.font = baseFont;
      ctx.fillStyle = textColor;
    } else {
      ctx.fillText(displayStr, textX, textY);
    }

    const uStyle = st?.font?.underlineStyle || (st?.font?.underline ? "single" : "");
    if (uStyle || st?.font?.strikethrough || cell.hl) {
      const m = ctx.measureText(displayStr);
      let lineStart = textX;
      if (textAlign === "right") lineStart = textX - m.width;
      else if (textAlign === "center") lineStart = textX - m.width / 2;
      ctx.strokeStyle = ctx.fillStyle;
      ctx.lineWidth = 1;
      const effU = uStyle || (cell.hl ? "single" : "");
      if (effU === "single") {
        const uy = textY + fontSize * 0.45;
        ctx.beginPath();
        ctx.moveTo(lineStart, uy);
        ctx.lineTo(lineStart + m.width, uy);
        ctx.stroke();
      } else if (effU === "double") {
        const uy = textY + fontSize * 0.38;
        ctx.beginPath();
        ctx.moveTo(lineStart, uy);
        ctx.lineTo(lineStart + m.width, uy);
        ctx.moveTo(lineStart, uy + 2.5);
        ctx.lineTo(lineStart + m.width, uy + 2.5);
        ctx.stroke();
      } else if (effU === "singleAccounting") {
        const uy = y + h - 3.5;
        ctx.beginPath();
        ctx.moveTo(x + 3, uy);
        ctx.lineTo(x + w - 3, uy);
        ctx.stroke();
      } else if (effU === "doubleAccounting") {
        const uy = y + h - 5.5;
        ctx.beginPath();
        ctx.moveTo(x + 3, uy);
        ctx.lineTo(x + w - 3, uy);
        ctx.moveTo(x + 3, uy + 2.5);
        ctx.lineTo(x + w - 3, uy + 2.5);
        ctx.stroke();
      }
      if (st?.font?.strikethrough) {
        ctx.beginPath();
        ctx.moveTo(lineStart, textY);
        ctx.lineTo(lineStart + m.width, textY);
        ctx.stroke();
      }
    }

    ctx.restore();
  }

  private drawAllCommentNotes(
    ctx: CanvasRenderingContext2D,
    layout: VisibleLayout,
    cache: ViewportCache,
    viewW: number,
    viewH: number
  ): void {
    ctx.save();
    ctx.font = "11px -apple-system, BlinkMacSystemFont, sans-serif";
    ctx.textBaseline = "top";
    for (const row of layout.rows) {
      for (const col of layout.cols) {
        const cell = cache.getCell(row.index, col.index);
        if (!cell?.cm) continue;
        const lines = cell.cm.split("\n").slice(0, 4);
        let maxW = 60;
        for (const l of lines) {
          maxW = Math.max(maxW, Math.min(200, ctx.measureText(l).width));
        }
        const boxW = Math.ceil(maxW + 14);
        const boxH = lines.length * 14 + 10;
        const anchorX = col.pos + col.size;
        const anchorY = row.pos;
        let bx = anchorX + 12;
        if (bx + boxW > viewW - 6) bx = Math.max(4, col.pos - boxW - 10);
        let by = Math.max(4, anchorY - 4);
        if (by + boxH > viewH - 6) by = Math.max(4, viewH - boxH - 6);

        ctx.strokeStyle = "#b45309";
        ctx.lineWidth = 1;
        ctx.beginPath();
        ctx.moveTo(anchorX - 3, anchorY + 3);
        ctx.lineTo(bx, by + 6);
        ctx.stroke();

        ctx.fillStyle = "#fef9c3";
        ctx.strokeStyle = "#ca8a04";
        ctx.fillRect(bx, by, boxW, boxH);
        ctx.strokeRect(bx + 0.5, by + 0.5, boxW - 1, boxH - 1);

        ctx.fillStyle = "#1f2937";
        lines.forEach((line, idx) => {
          const clipped = line.length > 34 ? `${line.slice(0, 33)}…` : line;
          ctx.fillText(clipped, bx + 6, by + 5 + idx * 14);
        });
      }
    }
    ctx.restore();
  }

  private drawRangeOverlay(
    ctx: CanvasRenderingContext2D,
    layout: VisibleLayout,
    rg: CellRange,
    fill: string,
    stroke: string,
    lineWidth: number,
    dashed: boolean
  ): void {
    // Group by split pane pairs so overlays never stretch across a split divider bar.
    const rowPanes: AxisSlot[][] = [[], []];
    const colPanes: AxisSlot[][] = [[], []];
    for (const row of layout.rows) {
      if (row.index >= rg.r1 && row.index <= rg.r2) {
        (row.pane === 0 ? rowPanes[0] : rowPanes[1])?.push(row);
      }
    }
    for (const col of layout.cols) {
      if (col.index >= rg.c1 && col.index <= rg.c2) {
        (col.pane === 0 ? colPanes[0] : colPanes[1])?.push(col);
      }
    }

    for (const rList of rowPanes) {
      if (rList.length === 0) continue;
      let minY = Infinity;
      let maxY = -Infinity;
      for (const row of rList) {
        if (row.pos < minY) minY = row.pos;
        if (row.pos + row.size > maxY) maxY = row.pos + row.size;
      }
      for (const cList of colPanes) {
        if (cList.length === 0) continue;
        let minX = Infinity;
        let maxX = -Infinity;
        for (const col of cList) {
          if (col.pos < minX) minX = col.pos;
          if (col.pos + col.size > maxX) maxX = col.pos + col.size;
        }
        const rw = maxX - minX;
        const rh = maxY - minY;
        if (rw <= 0 || rh <= 0) continue;
        if (fill) {
          ctx.fillStyle = fill;
          ctx.fillRect(minX, minY, rw, rh);
        }
        if (stroke) {
          ctx.strokeStyle = stroke;
          ctx.lineWidth = lineWidth;
          if (dashed) ctx.setLineDash([5, 3]);
          ctx.strokeRect(minX + 0.5, minY + 0.5, rw - 1, rh - 1);
          if (dashed) ctx.setLineDash([]);
        }
      }
    }
  }

  private drawHeaders(
    ctx: CanvasRenderingContext2D,
    cache: ViewportCache,
    layout: VisibleLayout,
    sel: CellRange,
    width: number,
    height: number,
    theme: GridTheme,
    r1c1 = false
  ): void {
    ctx.fillStyle = theme.headerBg;
    ctx.fillRect(ROW_HEADER_WIDTH, 0, width - ROW_HEADER_WIDTH, COL_HEADER_HEIGHT);

    ctx.font = `600 12px ${theme.fontFamily}`;
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";

    for (const col of layout.cols) {
      const active = col.index >= sel.c1 && col.index <= sel.c2;
      if (active) {
        ctx.fillStyle = theme.headerActive;
        ctx.fillRect(col.pos, 0, col.size, COL_HEADER_HEIGHT);
      }
      ctx.font = `${active ? "700" : "500"} 12px ${theme.fontFamily}`;
      ctx.fillStyle = active ? theme.accent : theme.headerText;
      ctx.fillText(r1c1 ? String(col.index + 1) : colToName(col.index), col.pos + col.size / 2, COL_HEADER_HEIGHT / 2 + 0.5);
      if (active) {
        ctx.fillStyle = theme.accent;
        ctx.fillRect(col.pos, COL_HEADER_HEIGHT - 2.5, col.size, 2.5);
      }

      // Outline Column Group +/- toggle button in top-left of column header
      const cGrp = cache.colGroups.find((g) => g.start === col.index || (g.collapsed && g.start - 1 === col.index));
      if (cGrp) {
        const bx = col.pos + 3;
        const by = Math.floor((COL_HEADER_HEIGHT - 12) / 2);
        ctx.fillStyle = theme.bg;
        ctx.strokeStyle = theme.accent;
        ctx.lineWidth = 1;
        ctx.fillRect(bx, by, 12, 12);
        ctx.strokeRect(bx + 0.5, by + 0.5, 11, 11);
        ctx.fillStyle = theme.accent;
        ctx.fillText(cGrp.collapsed ? "+" : "−", bx + 6, by + 6.5);
      }

      ctx.strokeStyle = theme.border;
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(Math.floor(col.pos + col.size) + 0.5, 0);
      ctx.lineTo(Math.floor(col.pos + col.size) + 0.5, COL_HEADER_HEIGHT);
      ctx.stroke();
    }

    ctx.fillStyle = theme.headerBg;
    ctx.fillRect(0, COL_HEADER_HEIGHT, ROW_HEADER_WIDTH, height - COL_HEADER_HEIGHT);

    for (const row of layout.rows) {
      const active = row.index >= sel.r1 && row.index <= sel.r2;
      if (active) {
        ctx.fillStyle = theme.headerActive;
        ctx.fillRect(0, row.pos, ROW_HEADER_WIDTH, row.size);
      }
      ctx.font = `${active ? "700" : "500"} 11.5px ${theme.fontFamily}`;
      ctx.fillStyle = active ? theme.accent : theme.headerText;
      ctx.fillText(String(row.index + 1), ROW_HEADER_WIDTH / 2 + 4, row.pos + row.size / 2 + 0.5);
      if (active) {
        ctx.fillStyle = theme.accent;
        ctx.fillRect(ROW_HEADER_WIDTH - 2.5, row.pos, 2.5, row.size);
      }

      // Outline Row Group +/- toggle button on the left edge of row header
      const grp = cache.rowGroups.find((g) => g.start === row.index || (g.collapsed && g.start - 1 === row.index));
      if (grp) {
        const bx = 3;
        const by = row.pos + Math.floor((row.size - 12) / 2);
        ctx.fillStyle = theme.bg;
        ctx.strokeStyle = theme.accent;
        ctx.lineWidth = 1;
        ctx.fillRect(bx, by, 12, 12);
        ctx.strokeRect(bx + 0.5, by + 0.5, 11, 11);
        ctx.fillStyle = theme.accent;
        ctx.fillText(grp.collapsed ? "+" : "−", bx + 6, by + 6.5);
      }

      ctx.strokeStyle = theme.border;
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(0, Math.floor(row.pos + row.size) + 0.5);
      ctx.lineTo(ROW_HEADER_WIDTH, Math.floor(row.pos + row.size) + 0.5);
      ctx.stroke();
    }

    ctx.fillStyle = theme.headerBg;
    ctx.fillRect(0, 0, ROW_HEADER_WIDTH, COL_HEADER_HEIGHT);
    // Classic Excel corner "Select All" triangle
    ctx.fillStyle = "#b3b0ad";
    ctx.beginPath();
    ctx.moveTo(ROW_HEADER_WIDTH - 4, COL_HEADER_HEIGHT - 14);
    ctx.lineTo(ROW_HEADER_WIDTH - 4, COL_HEADER_HEIGHT - 4);
    ctx.lineTo(ROW_HEADER_WIDTH - 14, COL_HEADER_HEIGHT - 4);
    ctx.closePath();
    ctx.fill();
    ctx.strokeStyle = theme.border;
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.moveTo(0, COL_HEADER_HEIGHT - 0.5);
    ctx.lineTo(width, COL_HEADER_HEIGHT - 0.5);
    ctx.moveTo(ROW_HEADER_WIDTH - 0.5, 0);
    ctx.lineTo(ROW_HEADER_WIDTH - 0.5, height);
    ctx.stroke();
  }

  private drawTraceArrows(
    ctx: CanvasRenderingContext2D,
    rowMap: Map<number, AxisSlot>,
    colMap: Map<number, AxisSlot>,
    trace: TraceResult
  ): void {
    const center = (p: { r: number; c: number }): { x: number; y: number } | null => {
      const r = rowMap.get(p.r);
      const c = colMap.get(p.c);
      if (!r || !c) return null;
      return { x: c.pos + c.size / 2, y: r.pos + r.size / 2 };
    };
    const orig = center(trace.origin);
    if (!orig) return;

    const arrow = (from: { x: number; y: number }, to: { x: number; y: number }, color: string): void => {
      ctx.save();
      ctx.strokeStyle = color;
      ctx.fillStyle = color;
      ctx.lineWidth = 1.8;
      ctx.beginPath();
      ctx.moveTo(from.x, from.y);
      ctx.lineTo(to.x, to.y);
      ctx.stroke();

      ctx.beginPath();
      ctx.arc(from.x, from.y, 3.5, 0, Math.PI * 2);
      ctx.fill();

      const angle = Math.atan2(to.y - from.y, to.x - from.x);
      const head = 8;
      ctx.beginPath();
      ctx.moveTo(to.x, to.y);
      ctx.lineTo(to.x - head * Math.cos(angle - 0.45), to.y - head * Math.sin(angle - 0.45));
      ctx.lineTo(to.x - head * Math.cos(angle + 0.45), to.y - head * Math.sin(angle + 0.45));
      ctx.closePath();
      ctx.fill();
      ctx.restore();
    };

    for (const p of trace.precedents) {
      const pt = center(p);
      if (pt) arrow(pt, orig, "#2563eb");
    }
    for (const d of trace.dependents) {
      const pt = center(d);
      if (pt) arrow(orig, pt, "#16a34a");
    }
  }

  private drawPageBreakPreview(
    ctx: CanvasRenderingContext2D,
    cache: ViewportCache,
    state: RenderState,
    layout: VisibleLayout,
    headerW: number,
    headerH: number,
    theme: GridTheme
  ): void {
    const pb = computePageBreakLayout(
      state.pageSetup ?? null,
      cache.usedEndRow,
      cache.usedEndCol,
      (r) => cache.getRowHeight(r),
      (c) => cache.getColWidth(c)
    );
    const { printArea, rowBreaks, colBreaks, pages } = pb;

    ctx.save();
    ctx.beginPath();
    ctx.rect(headerW, headerH, state.width - headerW, state.height - headerH);
    ctx.clip();

    // 1. Dim everything outside the printable area (Excel Page Break Preview style)
    ctx.fillStyle = "rgba(100, 116, 139, 0.24)";
    for (const row of layout.rows) {
      const outRow = row.index < printArea.r1 || row.index > printArea.r2;
      if (outRow) {
        ctx.fillRect(headerW, row.pos, state.width - headerW, row.size);
        continue;
      }
      for (const col of layout.cols) {
        if (col.index < printArea.c1 || col.index > printArea.c2) {
          ctx.fillRect(col.pos, row.pos, col.size, row.size);
        }
      }
    }

    // Helper to locate screen rect of a cell range within the visible layout
    const rangeRect = (r1: number, c1: number, r2: number, c2: number): { x1: number; y1: number; x2: number; y2: number } | null => {
      let x1 = Infinity;
      let y1 = Infinity;
      let x2 = -Infinity;
      let y2 = -Infinity;
      for (const col of layout.cols) {
        if (col.index >= c1 && col.index <= c2) {
          if (col.pos < x1) x1 = col.pos;
          if (col.pos + col.size > x2) x2 = col.pos + col.size;
        }
      }
      for (const row of layout.rows) {
        if (row.index >= r1 && row.index <= r2) {
          if (row.pos < y1) y1 = row.pos;
          if (row.pos + row.size > y2) y2 = row.pos + row.size;
        }
      }
      if (!Number.isFinite(x1) || !Number.isFinite(y1)) return null;
      return { x1, y1, x2, y2 };
    };

    // 2. Centered translucent "Page N" watermark inside each visible page box
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    for (const pg of pages) {
      const rect = rangeRect(pg.r1, pg.c1, pg.r2, pg.c2);
      if (!rect) continue;
      const pw = rect.x2 - rect.x1;
      const ph = rect.y2 - rect.y1;
      if (pw < 48 || ph < 24) continue;
      const fontSize = Math.max(14, Math.min(32, Math.floor(Math.min(pw / 4.2, ph / 2.2))));
      ctx.font = `700 ${String(fontSize)}px ${theme.fontFamily}`;
      ctx.fillStyle = "rgba(37, 99, 235, 0.16)";
      ctx.fillText(`Page ${String(pg.pageNumber)}`, rect.x1 + pw / 2, rect.y1 + ph / 2);
    }

    // 3. Outer solid blue border around print area
    const paRect = rangeRect(printArea.r1, printArea.c1, printArea.r2, printArea.c2);
    if (paRect) {
      ctx.strokeStyle = "#1d4ed8";
      ctx.lineWidth = 2.5;
      ctx.setLineDash([]);
      ctx.strokeRect(
        paRect.x1 + 1,
        paRect.y1 + 1,
        Math.max(1, paRect.x2 - paRect.x1 - 2),
        Math.max(1, paRect.y2 - paRect.y1 - 2)
      );

      // 4. Horizontal page break lines (solid = manual, dashed = auto)
      for (const br of rowBreaks) {
        for (const row of layout.rows) {
          if (row.index !== br.index) continue;
          ctx.strokeStyle = br.manual ? "#1d4ed8" : "#3b82f6";
          ctx.lineWidth = br.manual ? 2.5 : 1.75;
          ctx.setLineDash(br.manual ? [] : [7, 4]);
          ctx.beginPath();
          ctx.moveTo(paRect.x1, row.pos + 0.5);
          ctx.lineTo(paRect.x2, row.pos + 0.5);
          ctx.stroke();
        }
      }

      // 5. Vertical page break lines (solid = manual, dashed = auto)
      for (const bc of colBreaks) {
        for (const col of layout.cols) {
          if (col.index !== bc.index) continue;
          ctx.strokeStyle = bc.manual ? "#1d4ed8" : "#3b82f6";
          ctx.lineWidth = bc.manual ? 2.5 : 1.75;
          ctx.setLineDash(bc.manual ? [] : [7, 4]);
          ctx.beginPath();
          ctx.moveTo(col.pos + 0.5, paRect.y1);
          ctx.lineTo(col.pos + 0.5, paRect.y2);
          ctx.stroke();
        }
      }
      ctx.setLineDash([]);
    }

    // 6. Active break drag preview guide
    if (state.breakDragGuide) {
      ctx.strokeStyle = "#1d4ed8";
      ctx.lineWidth = 2.5;
      ctx.setLineDash([4, 3]);
      ctx.beginPath();
      if (state.breakDragGuide.axis === "row") {
        ctx.moveTo(headerW, state.breakDragGuide.pos + 0.5);
        ctx.lineTo(state.width, state.breakDragGuide.pos + 0.5);
      } else {
        ctx.moveTo(state.breakDragGuide.pos + 0.5, headerH);
        ctx.lineTo(state.breakDragGuide.pos + 0.5, state.height);
      }
      ctx.stroke();
      ctx.setLineDash([]);
    }

    ctx.restore();
  }

  private drawSplitBars(
    ctx: CanvasRenderingContext2D,
    sp: SplitState,
    hasSplitX: boolean,
    hasSplitY: boolean,
    width: number,
    height: number,
    theme: GridTheme
  ): void {
    ctx.save();
    if (hasSplitY) {
      ctx.fillStyle = theme.headerBg;
      ctx.fillRect(0, sp.splitY, width, SPLIT_BAR_SIZE);
      ctx.strokeStyle = theme.freezeLine;
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(0, sp.splitY + 0.5);
      ctx.lineTo(width, sp.splitY + 0.5);
      ctx.moveTo(0, sp.splitY + SPLIT_BAR_SIZE - 0.5);
      ctx.lineTo(width, sp.splitY + SPLIT_BAR_SIZE - 0.5);
      ctx.stroke();
    }
    if (hasSplitX) {
      ctx.fillStyle = theme.headerBg;
      ctx.fillRect(sp.splitX, 0, SPLIT_BAR_SIZE, height);
      ctx.strokeStyle = theme.freezeLine;
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(sp.splitX + 0.5, 0);
      ctx.lineTo(sp.splitX + 0.5, height);
      ctx.moveTo(sp.splitX + SPLIT_BAR_SIZE - 0.5, 0);
      ctx.lineTo(sp.splitX + SPLIT_BAR_SIZE - 0.5, height);
      ctx.stroke();
    }
    if (hasSplitX && hasSplitY) {
      ctx.fillStyle = theme.border;
      ctx.fillRect(sp.splitX + 1, sp.splitY + 1, SPLIT_BAR_SIZE - 2, SPLIT_BAR_SIZE - 2);
    }
    ctx.restore();
  }
}

function wrapText(ctx: CanvasRenderingContext2D, text: string, maxWidth: number): string[] {
  const result: string[] = [];
  for (const para of text.split("\n")) {
    const words = para.split(" ");
    let cur = "";
    for (const word of words) {
      const candidate = cur ? `${cur} ${word}` : word;
      if (ctx.measureText(candidate).width <= maxWidth) {
        cur = candidate;
      } else {
        if (cur) result.push(cur);
        cur = word;
      }
    }
    if (cur) result.push(cur);
  }
  return result;
}

function drawSparkline(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  sp: SparklineDTO
): void {
  const vals = sp.values;
  if (vals.length === 0) return;
  let minV = vals[0] ?? 0;
  let maxV = minV;
  for (const v of vals) {
    if (v < minV) minV = v;
    if (v > maxV) maxV = v;
  }
  const span = maxV - minV || 1;
  const color = sp.color || "#2563eb";

  ctx.save();
  if (sp.type === "column" || sp.type === "winloss") {
    const bw = Math.max(2, w / vals.length - 1);
    for (let i = 0; i < vals.length; i++) {
      const v = vals[i] ?? 0;
      if (sp.type === "winloss") {
        ctx.fillStyle = v >= 0 ? "#16a34a" : "#dc2626";
        const bh = h / 2 - 1;
        const by = v >= 0 ? y : y + h / 2 + 1;
        ctx.fillRect(x + i * (bw + 1), by, bw, Math.max(2, bh));
      } else {
        ctx.fillStyle = color;
        const bh = Math.max(2, ((v - Math.min(0, minV)) / span) * h);
        ctx.fillRect(x + i * (bw + 1), y + h - bh, bw, bh);
      }
    }
  } else {
    ctx.strokeStyle = color;
    ctx.lineWidth = 1.6;
    ctx.beginPath();
    for (let i = 0; i < vals.length; i++) {
      const v = vals[i] ?? 0;
      const px = vals.length === 1 ? x + w / 2 : x + (i / (vals.length - 1)) * w;
      const py = y + h - ((v - minV) / span) * h;
      if (i === 0) ctx.moveTo(px, py);
      else ctx.lineTo(px, py);
    }
    ctx.stroke();
  }
  ctx.restore();
}
