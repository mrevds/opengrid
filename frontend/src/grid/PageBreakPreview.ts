import type { PageSetup } from "../bridge/types";

export interface PrintAreaRect {
  r1: number;
  c1: number;
  r2: number;
  c2: number;
}

export interface PageBreakLine {
  /** 0-based row or column index where the new page starts (line is drawn at its top/left edge). */
  index: number;
  manual: boolean;
}

export interface PageBox {
  pageNumber: number;
  r1: number;
  c1: number;
  r2: number;
  c2: number;
}

export interface PageBreakLayout {
  printArea: PrintAreaRect;
  rowBreaks: PageBreakLine[];
  colBreaks: PageBreakLine[];
  pages: PageBox[];
}

const CSS_PX_PER_INCH = 96;

/** Paper dimensions in inches (portrait), matching internal/core/io/printio/printio.go. */
function paperInches(paper: string): [number, number] {
  switch (paper) {
    case "A3":
      return [11.69, 16.54];
    case "A5":
      return [5.83, 8.27];
    case "Letter":
      return [8.5, 11.0];
    case "Legal":
      return [8.5, 14.0];
    default: // A4
      return [8.27, 11.69];
  }
}

/** Computes printable bounds, manual + automatic page breaks, and page numbers for Page Break Preview. */
export function computePageBreakLayout(
  ps: PageSetup | null,
  usedEndRow: number,
  usedEndCol: number,
  getRowHeight: (r: number) => number,
  getColWidth: (c: number) => number
): PageBreakLayout {
  let r1 = 0;
  let c1 = 0;
  let r2 = Math.max(0, usedEndRow);
  let c2 = Math.max(0, usedEndCol);

  if (ps?.printArea) {
    const pa = ps.printArea;
    r1 = Math.min(pa.start.r, pa.end.r);
    c1 = Math.min(pa.start.c, pa.end.c);
    r2 = Math.max(pa.start.r, pa.end.r);
    c2 = Math.max(pa.start.c, pa.end.c);
  }
  const printArea: PrintAreaRect = { r1, c1, r2, c2 };

  const [rawW, rawH] = paperInches(ps?.paper ?? "A4");
  const pageW = ps?.landscape ? rawH : rawW;
  const pageH = ps?.landscape ? rawW : rawH;
  const mLeft = ps?.margins.left ?? 0.7;
  const mRight = ps?.margins.right ?? 0.7;
  const mTop = ps?.margins.top ?? 0.75;
  const mBottom = ps?.margins.bottom ?? 0.75;

  const usableW = Math.max(120, (pageW - mLeft - mRight) * CSS_PX_PER_INCH);
  const usableH = Math.max(120, (pageH - mTop - mBottom) * CSS_PX_PER_INCH);

  let totalW = 0;
  for (let c = c1; c <= c2; c++) totalW += Math.max(0, getColWidth(c));
  let totalH = 0;
  for (let r = r1; r <= r2; r++) totalH += Math.max(0, getRowHeight(r));

  let zoom = 1;
  if (ps?.fitToPage) {
    if (ps.fitWidth > 0 && totalW > 0) zoom = Math.min(zoom, (usableW * ps.fitWidth) / totalW);
    if (ps.fitHeight > 0 && totalH > 0) zoom = Math.min(zoom, (usableH * ps.fitHeight) / totalH);
    zoom = Math.max(0.1, zoom);
  } else if (ps && ps.scale > 0) {
    zoom = Math.max(0.1, ps.scale / 100);
  }

  const effW = usableW / zoom;
  const effH = usableH / zoom;

  const rawRowBreaks = ps && Array.isArray(ps.rowBreaks) ? ps.rowBreaks : [];
  const rawColBreaks = ps && Array.isArray(ps.colBreaks) ? ps.colBreaks : [];
  const manualRows = new Set<number>(
    rawRowBreaks.filter((r) => r > r1 && r <= r2)
  );
  const manualCols = new Set<number>(
    rawColBreaks.filter((c) => c > c1 && c <= c2)
  );

  // Walk rows to emit manual breaks and automatic overflow breaks.
  const rowBreaks: PageBreakLine[] = [];
  let accH = 0;
  for (let r = r1; r <= r2; r++) {
    const h = Math.max(0, getRowHeight(r));
    if (r > r1 && manualRows.has(r)) {
      rowBreaks.push({ index: r, manual: true });
      accH = h;
      continue;
    }
    if (r > r1 && accH > 0 && accH + h > effH + 1) {
      rowBreaks.push({ index: r, manual: false });
      accH = h;
      continue;
    }
    accH += h;
  }

  // Walk columns to emit manual breaks and automatic overflow breaks.
  const colBreaks: PageBreakLine[] = [];
  let accW = 0;
  for (let c = c1; c <= c2; c++) {
    const w = Math.max(0, getColWidth(c));
    if (c > c1 && manualCols.has(c)) {
      colBreaks.push({ index: c, manual: true });
      accW = w;
      continue;
    }
    if (c > c1 && accW > 0 && accW + w > effW + 1) {
      colBreaks.push({ index: c, manual: false });
      accW = w;
      continue;
    }
    accW += w;
  }

  const rowStarts = [r1, ...rowBreaks.map((b) => b.index), r2 + 1];
  const colStarts = [c1, ...colBreaks.map((b) => b.index), c2 + 1];
  const pages: PageBox[] = [];
  let pageNumber = 1;
  // Excel default page order: down, then across.
  for (let ci = 0; ci < colStarts.length - 1; ci++) {
    for (let ri = 0; ri < rowStarts.length - 1; ri++) {
      const pr1 = rowStarts[ri] ?? r1;
      const pr2 = (rowStarts[ri + 1] ?? r2 + 1) - 1;
      const pc1 = colStarts[ci] ?? c1;
      const pc2 = (colStarts[ci + 1] ?? c2 + 1) - 1;
      if (pr2 >= pr1 && pc2 >= pc1) {
        pages.push({ pageNumber: pageNumber++, r1: pr1, c1: pc1, r2: pr2, c2: pc2 });
      }
    }
  }

  return { printArea, rowBreaks, colBreaks, pages };
}

/** Returns a cloned PageSetup with a dragged page break moved from oldIndex to newIndex (or removed if dragged outside printArea). */
export function movePageBreak(
  ps: PageSetup,
  axis: "row" | "col",
  oldIndex: number,
  newIndex: number,
  area: PrintAreaRect
): PageSetup {
  const curRows = Array.isArray(ps.rowBreaks) ? ps.rowBreaks : [];
  const curCols = Array.isArray(ps.colBreaks) ? ps.colBreaks : [];
  const list = axis === "row" ? [...curRows] : [...curCols];
  const filtered = list.filter((x) => x !== oldIndex);
  const lo = axis === "row" ? area.r1 + 1 : area.c1 + 1;
  const hi = axis === "row" ? area.r2 : area.c2;
  if (newIndex >= lo && newIndex <= hi && !filtered.includes(newIndex)) {
    filtered.push(newIndex);
  }
  filtered.sort((a, b) => a - b);
  return {
    ...ps,
    custom: true,
    rowBreaks: axis === "row" ? filtered : [...curRows],
    colBreaks: axis === "col" ? filtered : [...curCols]
  };
}
