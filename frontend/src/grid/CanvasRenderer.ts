import type { CellDTO, CellStyle, SparklineDTO, TraceResult } from "../bridge/types";
import { resolveCanvasFontStack } from "../ui/fonts";
import { type CellPos, type CellRange, colToName, MAX_COLS, MAX_ROWS, normalizeRange } from "./coords";
import {
  COL_HEADER_HEIGHT,
  ROW_HEADER_WIDTH,
  type ViewportCache
} from "./ViewportCache";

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
  const rows: AxisSlot[] = [];
  let y = headerH;
  for (let r = 0; r < cache.freezeRows && y < state.height; r++) {
    const h = cache.getRowHeight(r);
    if (h <= 0) continue;
    rows.push({ index: r, pos: y, size: h });
    y += h;
  }
  const scrollStartRow = Math.max(state.topRow, cache.freezeRows);
  for (let r = scrollStartRow; r < MAX_ROWS && y < state.height; r++) {
    const h = cache.getRowHeight(r);
    if (h <= 0) continue;
    rows.push({ index: r, pos: y, size: h });
    y += h;
  }

  const cols: AxisSlot[] = [];
  let x = headerW;
  for (let c = 0; c < cache.freezeCols && x < state.width; c++) {
    const w = cache.getColWidth(c);
    if (w <= 0) continue;
    cols.push({ index: c, pos: x, size: w });
    x += w;
  }
  const scrollStartCol = Math.max(state.leftCol, cache.freezeCols);
  for (let c = scrollStartCol; c < MAX_COLS && x < state.width; c++) {
    const w = cache.getColWidth(c);
    if (w <= 0) continue;
    cols.push({ index: c, pos: x, size: w });
    x += w;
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

    // 1. Background
    ctx.fillStyle = theme.bg;
    ctx.fillRect(0, 0, width, height);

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

    // 5. Freeze pane divider lines
    if (cache.freezeRows > 0) {
      let fy = headerH;
      for (let r = 0; r < cache.freezeRows; r++) fy += cache.getRowHeight(r);
      ctx.strokeStyle = theme.freezeLine;
      ctx.lineWidth = 2;
      ctx.beginPath();
      ctx.moveTo(0, fy);
      ctx.lineTo(width, fy);
      ctx.stroke();
    }
    if (cache.freezeCols > 0) {
      let fx = headerW;
      for (let c = 0; c < cache.freezeCols; c++) fx += cache.getColWidth(c);
      ctx.strokeStyle = theme.freezeLine;
      ctx.lineWidth = 2;
      ctx.beginPath();
      ctx.moveTo(fx, 0);
      ctx.lineTo(fx, height);
      ctx.stroke();
    }

    // 6. Sticky Headers (including Outline Row Group +/- buttons)
    if (state.showHeaders) {
      this.drawHeaders(ctx, cache, layout, sel, width, height, theme);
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

    // Red corner triangle for cell comments (Excel convention)
    if (cell?.cm) {
      ctx.fillStyle = "#ef4444";
      ctx.beginPath();
      ctx.moveTo(x + w - 7, y);
      ctx.lineTo(x + w, y);
      ctx.lineTo(x + w, y + 7);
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

    // Numeric overflow -> "###" (Excel behavior when number does not fit column width)
    let displayStr = showFormulas && cell.raw ? cell.raw : cell.d;
    if (!showFormulas && cell.k === 1 && ctx.measureText(displayStr).width > w - 10) {
      const hashCount = Math.max(1, Math.floor((w - 10) / Math.max(6, ctx.measureText("#").width)));
      displayStr = "#".repeat(hashCount);
    }

    const vAlign = st?.align?.v ?? 0;
    ctx.textAlign = textAlign;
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

    ctx.fillText(displayStr, textX, textY);

    if (st?.font?.underline || st?.font?.strikethrough || cell.hl) {
      const m = ctx.measureText(displayStr);
      let lineStart = textX;
      if (textAlign === "right") lineStart = textX - m.width;
      else if (textAlign === "center") lineStart = textX - m.width / 2;
      ctx.strokeStyle = ctx.fillStyle;
      ctx.lineWidth = 1;
      if (st?.font?.underline || cell.hl) {
        ctx.beginPath();
        ctx.moveTo(lineStart, textY + fontSize * 0.45);
        ctx.lineTo(lineStart + m.width, textY + fontSize * 0.45);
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

  private drawRangeOverlay(
    ctx: CanvasRenderingContext2D,
    layout: VisibleLayout,
    rg: CellRange,
    fill: string,
    stroke: string,
    lineWidth: number,
    dashed: boolean
  ): void {
    let minX = Infinity;
    let maxX = -Infinity;
    let minY = Infinity;
    let maxY = -Infinity;

    for (const col of layout.cols) {
      if (col.index >= rg.c1 && col.index <= rg.c2) {
        if (col.pos < minX) minX = col.pos;
        if (col.pos + col.size > maxX) maxX = col.pos + col.size;
      }
    }
    for (const row of layout.rows) {
      if (row.index >= rg.r1 && row.index <= rg.r2) {
        if (row.pos < minY) minY = row.pos;
        if (row.pos + row.size > maxY) maxY = row.pos + row.size;
      }
    }

    if (!Number.isFinite(minX) || !Number.isFinite(minY)) return;
    const rw = maxX - minX;
    const rh = maxY - minY;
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

  private drawHeaders(
    ctx: CanvasRenderingContext2D,
    cache: ViewportCache,
    layout: VisibleLayout,
    sel: CellRange,
    width: number,
    height: number,
    theme: GridTheme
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
      ctx.fillText(colToName(col.index), col.pos + col.size / 2, COL_HEADER_HEIGHT / 2 + 0.5);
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
