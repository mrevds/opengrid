import { describe, expect, it } from "vitest";
import type { PageSetup, ViewportResponse } from "../bridge/types";
import { computeVisibleLayout, type RenderState, SPLIT_BAR_SIZE } from "./CanvasRenderer";
import { computePageBreakLayout, movePageBreak } from "./PageBreakPreview";
import { COL_HEADER_HEIGHT, DEFAULT_COL_WIDTH, DEFAULT_ROW_HEIGHT, ROW_HEADER_WIDTH, ViewportCache } from "./ViewportCache";

function basePageSetup(overrides: Partial<PageSetup> = {}): PageSetup {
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
    colBreaks: [],
    ...overrides
  };
}

function baseRenderState(overrides: Partial<RenderState> = {}): RenderState {
  return {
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
    resizeGuideY: null,
    ...overrides
  };
}

describe("Wave 5 View — PageBreakPreview", () => {
  it("computes automatic page breaks and page numbering down-then-across for A4 portrait", () => {
    const ps = basePageSetup();
    // 100 rows x 15 cols at default 24px x 104px spans multiple A4 pages vertically & horizontally
    const pb = computePageBreakLayout(
      ps,
      99,
      14,
      () => DEFAULT_ROW_HEIGHT,
      () => DEFAULT_COL_WIDTH
    );
    expect(pb.printArea).toEqual({ r1: 0, c1: 0, r2: 99, c2: 14 });
    expect(pb.rowBreaks.length).toBeGreaterThan(0);
    expect(pb.colBreaks.length).toBeGreaterThan(0);
    expect(pb.rowBreaks.every((b) => !b.manual)).toBe(true);
    expect(pb.colBreaks.every((b) => !b.manual)).toBe(true);

    const expectedPages = (pb.rowBreaks.length + 1) * (pb.colBreaks.length + 1);
    expect(pb.pages.length).toBe(expectedPages);
    expect(pb.pages[0]?.pageNumber).toBe(1);
    // Page 2 is below Page 1 (same column range, higher row range)
    expect(pb.pages[1]?.c1).toBe(pb.pages[0]?.c1);
    expect(pb.pages[1]?.r1).toBe((pb.pages[0]?.r2 ?? 0) + 1);
  });

  it("respects printArea and manual breaks, and supports landscape orientation", () => {
    const psPortrait = basePageSetup({
      printArea: { start: { r: 2, c: 1 }, end: { r: 25, c: 12 } },
      rowBreaks: [10],
      colBreaks: [5]
    });
    const pb = computePageBreakLayout(
      psPortrait,
      50,
      20,
      () => DEFAULT_ROW_HEIGHT,
      () => DEFAULT_COL_WIDTH
    );
    expect(pb.printArea).toEqual({ r1: 2, c1: 1, r2: 25, c2: 12 });
    expect(pb.rowBreaks.some((b) => b.index === 10 && b.manual)).toBe(true);
    expect(pb.colBreaks.some((b) => b.index === 5 && b.manual)).toBe(true);

    // Landscape fits more columns per page than portrait
    const pbPort = computePageBreakLayout(basePageSetup({ landscape: false }), 10, 15, () => 24, () => 104);
    const pbLand = computePageBreakLayout(basePageSetup({ landscape: true }), 10, 15, () => 24, () => 104);
    expect(pbLand.colBreaks.length).toBeLessThan(pbPort.colBreaks.length);
  });

  it("moves a manual or auto break with movePageBreak and removes it when dragged outside printArea", () => {
    const area = { r1: 0, c1: 0, r2: 40, c2: 10 };
    const ps = basePageSetup({ rowBreaks: [15], colBreaks: [4] });

    const moved = movePageBreak(ps, "row", 15, 22, area);
    expect(moved.rowBreaks).toEqual([22]);
    expect(moved.colBreaks).toEqual([4]);

    // Dragging an automatic break (not yet in rowBreaks) inserts a manual break at the target
    const promoted = movePageBreak(ps, "row", 30, 28, area);
    expect(promoted.rowBreaks).toEqual([15, 28]);

    // Dragging outside printArea removes the break
    const removed = movePageBreak(moved, "row", 22, 0, area);
    expect(removed.rowBreaks).toEqual([]);
  });
});

describe("Wave 5 View — Split Window layout & ViewportCache merge", () => {
  it("computes 4-pane split layout with independent paneTopRow / paneLeftCol and SPLIT_BAR_SIZE gap", () => {
    const cache = new ViewportCache();
    const state = baseRenderState({
      width: 900,
      height: 600,
      topRow: 30,
      leftCol: 10,
      split: {
        splitX: 350,
        splitY: 220,
        paneTopRow: 0,
        paneLeftCol: 0
      }
    });

    const layout = computeVisibleLayout(cache, state);
    const topPaneRows = layout.rows.filter((r) => r.pane === 0);
    const botPaneRows = layout.rows.filter((r) => r.pane === 1);
    const leftPaneCols = layout.cols.filter((c) => c.pane === 0);
    const rightPaneCols = layout.cols.filter((c) => c.pane === 1);

    expect(topPaneRows.length).toBeGreaterThan(0);
    expect(botPaneRows.length).toBeGreaterThan(0);
    expect(leftPaneCols.length).toBeGreaterThan(0);
    expect(rightPaneCols.length).toBeGreaterThan(0);

    expect(topPaneRows[0]?.index).toBe(0);
    expect(topPaneRows[0]?.pos).toBe(COL_HEADER_HEIGHT);
    expect(botPaneRows[0]?.index).toBe(30);
    expect(botPaneRows[0]?.pos).toBe(220 + SPLIT_BAR_SIZE);

    expect(leftPaneCols[0]?.index).toBe(0);
    expect(leftPaneCols[0]?.pos).toBe(ROW_HEADER_WIDTH);
    expect(rightPaneCols[0]?.index).toBe(10);
    expect(rightPaneCols[0]?.pos).toBe(350 + SPLIT_BAR_SIZE);
  });

  it("supports 2-pane horizontal-only split without splitting columns", () => {
    const cache = new ViewportCache();
    const state = baseRenderState({
      topRow: 20,
      leftCol: 2,
      split: {
        splitX: 0,
        splitY: 200,
        paneTopRow: 0,
        paneLeftCol: 2
      }
    });

    const layout = computeVisibleLayout(cache, state);
    expect(layout.rows.some((r) => r.pane === 0)).toBe(true);
    expect(layout.rows.some((r) => r.pane === 1)).toBe(true);
    // Columns are not split (only pane 1 scrollable cols)
    expect(layout.cols.every((c) => c.pane === 1)).toBe(true);
    expect(layout.cols[0]?.index).toBe(2);
  });

  it("merges secondary split-pane viewport cells into ViewportCache without wiping primary cells", () => {
    const cache = new ViewportCache();
    const makeResp = (r: number, c: number, d: string): ViewportResponse => ({
      sheetId: "sheet-1",
      revision: 1,
      cells: [{ r, c, d, k: 2 }],
      styles: {},
      colWidths: {},
      rowHeights: {},
      merges: [],
      rowGroups: [],
      colGroups: [],
      tables: [],
      images: [],
      freezeRows: 0,
      freezeCols: 0,
      usedEndRow: 50,
      usedEndCol: 10
    });

    cache.applyResponse(makeResp(40, 0, "Bottom"), 35, 60, 0, 10);
    cache.mergeCellsResponse(makeResp(0, 0, "Top"));

    expect(cache.getCell(40, 0)?.d).toBe("Bottom");
    expect(cache.getCell(0, 0)?.d).toBe("Top");
  });
});
