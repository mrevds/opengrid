import { describe, expect, it } from "vitest";
import {
  COL_HEADER_HEIGHT,
  ROW_HEADER_WIDTH,
  overlayClipInset,
  screenToSheet,
  sheetToScreen,
  type OverlayViewport
} from "./ViewportCache";

describe("OverlayViewport transforms", () => {
  const vp: OverlayViewport = {
    headerW: ROW_HEADER_WIDTH + 18,
    headerH: COL_HEADER_HEIGHT + 12,
    scrollX: 250,
    scrollY: 120,
    zoom: 1.25
  };

  it("maps sheet coordinates to screen coordinates with scroll and zoom", () => {
    const s = sheetToScreen(vp, { x: 450, y: 200, w: 320, h: 160 });
    expect(s.x).toBeCloseTo((vp.headerW + (450 - ROW_HEADER_WIDTH) - 250) * 1.25, 5);
    expect(s.y).toBeCloseTo((vp.headerH + (200 - COL_HEADER_HEIGHT) - 120) * 1.25, 5);
    expect(s.w).toBeCloseTo(320 * 1.25, 5);
    expect(s.h).toBeCloseTo(160 * 1.25, 5);
  });

  it("round-trips screenToSheet(sheetToScreen(r))", () => {
    const orig = { x: 312.5, y: 184, w: 400, h: 240 };
    const back = screenToSheet(vp, sheetToScreen(vp, orig));
    expect(back.x).toBeCloseTo(orig.x, 5);
    expect(back.y).toBeCloseTo(orig.y, 5);
    expect(back.w).toBeCloseTo(orig.w, 5);
    expect(back.h).toBeCloseTo(orig.h, 5);
  });

  it("clamps negative sheet coordinates to zero", () => {
    const res = screenToSheet({ ...vp, scrollX: 0, scrollY: 0 }, { x: -500, y: -500, w: 100, h: 50 });
    expect(res.x).toBe(0);
    expect(res.y).toBe(0);
  });

  it("clips overlay under column and row headers with zoom", () => {
    expect(overlayClipInset(vp)).toBe(
      `inset(${String(Math.round(vp.headerH * 1.25))}px 0px 0px ${String(Math.round(vp.headerW * 1.25))}px)`
    );
  });
});
