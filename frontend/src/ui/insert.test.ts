import { describe, expect, it } from "vitest";
import type { ChartData } from "../bridge/types";
import { renderChartSVG } from "./ChartOverlay";
import { joinHeaderFooter, splitHeaderFooter } from "./InsertDialogs";
import { timelinePeriods } from "./ObjectsOverlay";

describe("header/footer sections", () => {
  it("splits &L/&C/&R and keeps field codes", () => {
    expect(splitHeaderFooter("&LAcme Corp&CPage &P of &N&R&D")).toEqual(["Acme Corp", "Page &P of &N", "&D"]);
    expect(splitHeaderFooter("Total")).toEqual(["", "Total", ""]);
  });
  it("round-trips through join", () => {
    const parts: [string, string, string] = ["&A", "", "&D &T"];
    expect(splitHeaderFooter(joinHeaderFooter(parts))).toEqual(parts);
    expect(joinHeaderFooter(["", "", ""])).toBe("");
  });
});

describe("timeline periods", () => {
  it("fills gaps between months and crosses years", () => {
    const p = timelinePeriods(["2025-11", "2026-02"], "month").map((x) => x.from);
    expect(p).toEqual(["2025-11", "2025-12", "2026-01", "2026-02"]);
  });
  it("groups quarters and years", () => {
    expect(timelinePeriods(["2026-02", "2026-08"], "quarter").map((x) => `${x.from}..${x.to}`)).toEqual([
      "2026-01..2026-03",
      "2026-04..2026-06",
      "2026-07..2026-09"
    ]);
    expect(timelinePeriods(["2025-12", "2026-01"], "year").map((x) => x.label)).toEqual(["2025", "2026"]);
  });
});

describe("chart SVG", () => {
  const data = (type: ChartData["spec"]["type"], values: number[]): ChartData => ({
    spec: { sheetId: "s", title: "t", type, dataRange: { start: { r: 0, c: 0 }, end: { r: 0, c: 0 } }, x: 0, y: 0, width: 0, height: 0 },
    categories: values.map((_, i) => `C${String(i)}`),
    series: [{ name: "Amount", values }]
  });
  it("draws negative columns below the zero line", () => {
    const svg = renderChartSVG(data("column", [100, -50]));
    expect(svg).toContain("-50");
    const heights = [...svg.matchAll(/<rect x="[\d.]+" y="([\d.]+)" width="[\d.]+" height="([\d.]+)"/g)].map((m) => [Number(m[1]), Number(m[2])]);
    expect(heights).toHaveLength(2);
    const [pos, neg] = heights;
    // The negative bar starts where the positive one ends (the zero line).
    expect(Math.abs((pos?.[0] ?? 0) + (pos?.[1] ?? 0) - (neg?.[0] ?? -1))).toBeLessThan(0.2);
  });
  it("renders every chart type", () => {
    for (const t of ["column", "columnStacked", "bar", "barStacked", "line", "area", "pie", "doughnut", "scatter"] as const) {
      expect(renderChartSVG(data(t, [3, 5, 2]))).toMatch(/^<svg[\s\S]*<\/svg>$/);
    }
  });
  it("renders the Excel chart types added later", () => {
    const two = (type: ChartData["spec"]["type"]): ChartData => ({
      ...data(type, [30, 50, 20]),
      series: [
        { name: "A", values: [30, 50, 20] },
        { name: "B", values: [10, 20, 70] },
        { name: "C", values: [5, 9, 2] }
      ]
    });
    for (const t of ["columnStacked100", "barStacked100", "areaStacked", "radar", "funnel", "bubble"] as const) {
      expect(renderChartSVG(two(t))).toMatch(/^<svg[\s\S]*<\/svg>$/);
    }
    // 100 % stacked: every column reaches the same height (axis tops out at 100).
    expect(renderChartSVG(two("columnStacked100"))).toContain(">100<");
    expect(renderChartSVG(two("radar"))).toContain("<polygon");
    expect((renderChartSVG(two("bubble")).match(/<circle/g) ?? []).length).toBe(3);
  });
  it("skips missing points in line and column charts instead of plotting zero", () => {
    const ch: ChartData = {
      spec: { sheetId: "s", title: "Forecast", type: "line", dataRange: { start: { r: 0, c: 0 }, end: { r: 4, c: 2 } }, x: 0, y: 0, width: 0, height: 0 },
      categories: ["Jan", "Feb", "Mar", "Apr"],
      series: [
        { name: "Actual", values: [100, 120, 0, 0], missing: [false, false, true, true] },
        { name: "Forecast", values: [0, 120, 140, 160], missing: [true, false, false, false] }
      ]
    };
    const svg = renderChartSVG(ch);
    // 2 circles for historical + 3 circles for forecast = 5 (missing cells produce no circles).
    expect(svg.match(/<circle /g)).toHaveLength(5);
    expect(svg.match(/<polyline /g)).toHaveLength(2);
  });
});
