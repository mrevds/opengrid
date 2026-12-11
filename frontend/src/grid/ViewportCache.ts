import type { CellDTO, CellStyle, ImageSpec, MergeDTO, OutlineGroup, TableSpec, ViewportResponse } from "../bridge/types";
import { cellKey } from "./coords";

export const DEFAULT_COL_WIDTH = 104;
export const DEFAULT_ROW_HEIGHT = 24;
export const ROW_HEADER_WIDTH = 54;
export const COL_HEADER_HEIGHT = 26;

export interface OverlayViewport {
  scrollX: number;
  scrollY: number;
  zoom: number;
  headerW: number;
  headerH: number;
}

export const DEFAULT_OVERLAY_VIEWPORT: OverlayViewport = {
  scrollX: 0,
  scrollY: 0,
  zoom: 1,
  headerW: ROW_HEADER_WIDTH,
  headerH: COL_HEADER_HEIGHT
};

export interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** Maps sheet-space overlay geometry (A1 at ROW_HEADER_WIDTH, COL_HEADER_HEIGHT) to grid-host screen pixels. */
export function sheetToScreen(vp: OverlayViewport, r: Rect): Rect {
  const z = vp.zoom || 1;
  return {
    x: (vp.headerW + (r.x - ROW_HEADER_WIDTH) - vp.scrollX) * z,
    y: (vp.headerH + (r.y - COL_HEADER_HEIGHT) - vp.scrollY) * z,
    w: r.w * z,
    h: r.h * z
  };
}

/** Inverse of sheetToScreen: converts dragged/resized screen pixels back into sheet-space pixels. */
export function screenToSheet(vp: OverlayViewport, r: Rect): Rect {
  const z = vp.zoom || 1;
  return {
    x: Math.max(0, ROW_HEADER_WIDTH + r.x / z - vp.headerW + vp.scrollX),
    y: Math.max(0, COL_HEADER_HEIGHT + r.y / z - vp.headerH + vp.scrollY),
    w: r.w / z,
    h: r.h / z
  };
}

/** CSS clip-path inset that keeps scrolled floating objects cleanly tucked behind row/column headers. */
export function overlayClipInset(vp: OverlayViewport): string {
  const z = vp.zoom || 1;
  return `inset(${String(Math.round(vp.headerH * z))}px 0px 0px ${String(Math.round(vp.headerW * z))}px)`;
}

export class ViewportCache {
  sheetId = "";
  revision = 0;
  cells = new Map<string, CellDTO>();
  styles = new Map<number, CellStyle>();
  colWidths = new Map<number, number>();
  rowHeights = new Map<number, number>();
  merges: MergeDTO[] = [];
  autoFilter: MergeDTO | null = null;
  rowGroups: OutlineGroup[] = [];
  colGroups: OutlineGroup[] = [];
  tables: TableSpec[] = [];
  images: ImageSpec[] = [];
  sheetProtected = false;
  freezeRows = 0;
  freezeCols = 0;
  usedEndRow = 0;
  usedEndCol = 0;

  loadedStartRow = 0;
  loadedEndRow = -1;
  loadedStartCol = 0;
  loadedEndCol = -1;

  applyResponse(
    resp: ViewportResponse,
    startRow: number,
    endRow: number,
    startCol: number,
    endCol: number
  ): void {
    if (resp.sheetId !== this.sheetId) {
      this.clear();
      this.sheetId = resp.sheetId;
    }
    this.revision = resp.revision;
    this.cells.clear();
    for (const cell of Array.isArray(resp.cells) ? resp.cells : []) {
      this.cells.set(cellKey(cell.r, cell.c), cell);
    }
    for (const [idStr, st] of Object.entries(resp.styles)) {
      this.styles.set(Number(idStr), st);
    }
    this.colWidths.clear();
    for (const [cStr, w] of Object.entries(resp.colWidths)) {
      this.colWidths.set(Number(cStr), w);
    }
    this.rowHeights.clear();
    for (const [rStr, h] of Object.entries(resp.rowHeights)) {
      this.rowHeights.set(Number(rStr), h);
    }
    this.merges = Array.isArray(resp.merges) ? resp.merges : [];
    this.autoFilter = resp.autoFilter ?? null;
    this.rowGroups = Array.isArray(resp.rowGroups) ? resp.rowGroups : [];
    this.colGroups = Array.isArray(resp.colGroups) ? resp.colGroups : [];
    this.tables = Array.isArray(resp.tables) ? resp.tables : [];
    this.images = Array.isArray(resp.images) ? resp.images : [];
    this.sheetProtected = Boolean(resp.protected);
    this.freezeRows = resp.freezeRows;
    this.freezeCols = resp.freezeCols;
    this.usedEndRow = resp.usedEndRow;
    this.usedEndCol = resp.usedEndCol;
    this.loadedStartRow = startRow;
    this.loadedEndRow = endRow;
    this.loadedStartCol = startCol;
    this.loadedEndCol = endCol;
  }

  /** Merges cells/styles from an extra pane viewport fetch without clearing already cached cells. */
  mergeCellsResponse(resp: ViewportResponse): void {
    if (resp.sheetId !== this.sheetId) return;
    for (const cell of Array.isArray(resp.cells) ? resp.cells : []) {
      this.cells.set(cellKey(cell.r, cell.c), cell);
    }
    for (const [idStr, st] of Object.entries(resp.styles)) {
      this.styles.set(Number(idStr), st);
    }
  }

  clear(): void {
    this.cells.clear();
    this.colWidths.clear();
    this.rowHeights.clear();
    this.merges = [];
    this.autoFilter = null;
    this.rowGroups = [];
    this.colGroups = [];
    this.tables = [];
    this.images = [];
    this.sheetProtected = false;
    this.freezeRows = 0;
    this.freezeCols = 0;
    this.usedEndRow = 0;
    this.usedEndCol = 0;
    this.loadedEndRow = -1;
    this.loadedEndCol = -1;
  }

  getCell(r: number, c: number): CellDTO | undefined {
    return this.cells.get(cellKey(r, c));
  }

  getStyle(styleId: number | undefined): CellStyle | undefined {
    if (!styleId) return undefined;
    return this.styles.get(styleId);
  }

  getColWidth(c: number): number {
    const custom = this.colWidths.get(c);
    return custom !== undefined ? custom : DEFAULT_COL_WIDTH;
  }

  getRowHeight(r: number): number {
    const custom = this.rowHeights.get(r);
    return custom !== undefined ? custom : DEFAULT_ROW_HEIGHT;
  }

  needsFetch(startRow: number, endRow: number, startCol: number, endCol: number): boolean {
    return (
      startRow < this.loadedStartRow ||
      endRow > this.loadedEndRow ||
      startCol < this.loadedStartCol ||
      endCol > this.loadedEndCol
    );
  }
}
