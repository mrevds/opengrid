export const MAX_ROWS = 1_048_576;
export const MAX_COLS = 16_384;

export interface CellPos {
  r: number;
  c: number;
}

export interface CellRange {
  r1: number;
  c1: number;
  r2: number;
  c2: number;
}

export function colToName(col: number): string {
  if (col < 0) return "";
  let n = col + 1;
  let out = "";
  while (n > 0) {
    n--;
    out = String.fromCharCode(65 + (n % 26)) + out;
    n = Math.floor(n / 26);
  }
  return out;
}

export function cellToA1(r: number, c: number): string {
  return `${colToName(c)}${String(r + 1)}`;
}

export function parseA1(raw: string): CellPos | null {
  const s = raw.trim().toUpperCase();
  const m = /^([A-Z]{1,3})([1-9]\d*)$/.exec(s);
  if (!m) return null;
  const colStr = m[1];
  const rowStr = m[2];
  if (!colStr || !rowStr) return null;

  let col = 0;
  for (let i = 0; i < colStr.length; i++) {
    col = col * 26 + (colStr.charCodeAt(i) - 64);
  }
  col -= 1;
  const row = Number.parseInt(rowStr, 10) - 1;
  if (row < 0 || row >= MAX_ROWS || col < 0 || col >= MAX_COLS) {
    return null;
  }
  return { r: row, c: col };
}

export function normalizeRange(rg: CellRange): CellRange {
  return {
    r1: Math.min(rg.r1, rg.r2),
    c1: Math.min(rg.c1, rg.c2),
    r2: Math.max(rg.r1, rg.r2),
    c2: Math.max(rg.c1, rg.c2)
  };
}

export function clampCell(r: number, c: number): CellPos {
  return {
    r: Math.max(0, Math.min(MAX_ROWS - 1, r)),
    c: Math.max(0, Math.min(MAX_COLS - 1, c))
  };
}

export function cellKey(r: number, c: number): string {
  return `${String(r)}:${String(c)}`;
}
