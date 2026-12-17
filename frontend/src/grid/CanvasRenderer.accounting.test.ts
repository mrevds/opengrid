import { describe, expect, it } from "vitest";
import type { CellDTO } from "../bridge/types";
import { CanvasRenderer, type GridTheme } from "./CanvasRenderer";

interface DrawTextCall {
  text: string;
  x: number;
  y: number;
  align: CanvasTextAlign;
}

interface DrawCellHost {
  drawCell: (
    ctx: CanvasRenderingContext2D,
    x: number,
    y: number,
    w: number,
    overflowW: number,
    h: number,
    cell: CellDTO | undefined,
    st: undefined,
    theme: GridTheme,
    isMerge: boolean,
    isActive: boolean,
    showFormulas: boolean,
    isTableHeader: boolean,
    isTableTotal: boolean,
    isAutoFilterHeader?: boolean
  ) => void;
}

function makeMockCtx(calls: DrawTextCall[]): CanvasRenderingContext2D {
  const ctx: Record<string, unknown> = {
    font: "",
    fillStyle: "#000",
    strokeStyle: "#000",
    lineWidth: 1,
    textAlign: "left",
    textBaseline: "middle",
    save: () => {},
    restore: () => {},
    beginPath: () => {},
    rect: () => {},
    clip: () => {},
    moveTo: () => {},
    lineTo: () => {},
    stroke: () => {},
    fillRect: () => {},
    translate: () => {},
    rotate: () => {},
    measureText: (txt: string) => ({ width: txt.length * 7 }),
    fillText: (text: string, x: number, y: number) => {
      calls.push({ text, x, y, align: ctx.textAlign as CanvasTextAlign });
    }
  };
  return ctx as unknown as CanvasRenderingContext2D;
}

const dummyTheme: GridTheme = {
  bg: "#fff",
  headerBg: "#f5f5f5",
  headerActive: "#e5e5e5",
  headerText: "#333",
  gridLine: "#e5e5e5",
  border: "#d4d4d4",
  text: "#111",
  errorText: "#c50f1f",
  accent: "#2563eb",
  selectionFill: "rgba(0,0,0,0.1)",
  freezeLine: "#999",
  fontFamily: "sans-serif"
};

describe("CanvasRenderer Accounting format", () => {
  it("pins currency symbol left and aligns positive/negative/zero with _) padding", () => {
    const renderer = new CanvasRenderer() as unknown as DrawCellHost;
    const x = 50;
    const y = 30;
    const w = 140;
    const h = 24;

    const renderSingle = (cell: CellDTO): DrawTextCall[] => {
      const calls: DrawTextCall[] = [];
      const ctx = makeMockCtx(calls);
      renderer.drawCell(ctx, x, y, w, w, h, cell, undefined, dummyTheme, false, false, false, false, false, false);
      return calls;
    };

    const posCalls = renderSingle({
      r: 0,
      c: 0,
      d: "$ 1,234.50",
      k: 1,
      al: "$",
      ar: "1,234.50",
      pl: "(",
      pr: ")"
    });
    expect(posCalls).toHaveLength(2);
    expect(posCalls[0]).toMatchObject({ text: "$", align: "left", x: x + 6 + 7 });
    expect(posCalls[1]).toMatchObject({ text: "1,234.50", align: "right", x: x + w - 6 - 7 });

    const negCalls = renderSingle({
      r: 1,
      c: 0,
      d: "$ (1,234.50)",
      k: 1,
      al: "$",
      ar: "(1,234.50)",
      pl: "(",
      pr: ""
    });
    expect(negCalls).toHaveLength(2);
    expect(negCalls[0]).toMatchObject({ text: "$", align: "left", x: x + 6 + 7 });
    expect(negCalls[1]).toMatchObject({ text: "(1,234.50)", align: "right", x: x + w - 6 });

    const zeroCalls = renderSingle({
      r: 2,
      c: 0,
      d: "$ -",
      k: 1,
      al: "$",
      ar: "-",
      pl: "(",
      pr: "00)"
    });
    expect(zeroCalls).toHaveLength(2);
    expect(zeroCalls[1]).toMatchObject({ text: "-", align: "right", x: x + w - 6 - 21 });
  });

  it("renders ### when a numeric accounting cell overflows narrow column width", () => {
    const renderer = new CanvasRenderer() as unknown as DrawCellHost;
    const calls: DrawTextCall[] = [];
    const ctx = makeMockCtx(calls);
    renderer.drawCell(
      ctx,
      50,
      30,
      36,
      36,
      24,
      { r: 0, c: 0, d: "$ 1,234,567.89", k: 1, al: "$", ar: "1,234,567.89", pl: "(", pr: ")" },
      undefined,
      dummyTheme,
      false,
      false,
      false,
      false,
      false,
      false
    );
    expect(calls).toHaveLength(1);
    expect(calls[0]?.text).toMatch(/^#+$/);
  });
});
