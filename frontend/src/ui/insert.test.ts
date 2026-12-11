import { describe, expect, it } from "vitest";
import type { ChartData } from "../bridge/types";
import { renderChartSVG } from "./ChartOverlay";
import { joinHeaderFooter, splitHeaderFooter } from "./InsertDialogs";
import { timelinePeriods } from "./ObjectsOverlay";

describe("header/footer sections", () => {
  it("splits &L/&C/&R and keeps field codes", () => {
    expect(splitHeaderFooter("&LООО Ромашка&CСтр. &P из &N&R&D")).toEqual(["ООО Ромашка", "Стр. &P из &N", "&D"]);
    expect(splitHeaderFooter("Итого")).toEqual(["", "Итого", ""]);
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
    series: [{ name: "Сумма", values }]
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
  it("skips missing points in line and column charts instead of plotting zero", () => {
    const ch: ChartData = {
      spec: { sheetId: "s", title: "Прогноз", type: "line", dataRange: { start: { r: 0, c: 0 }, end: { r: 4, c: 2 } }, x: 0, y: 0, width: 0, height: 0 },
      categories: ["Янв", "Фев", "Мар", "Апр"],
      series: [
        { name: "Факт", values: [100, 120, 0, 0], missing: [false, false, true, true] },
        { name: "Прогноз", values: [0, 120, 140, 160], missing: [true, false, false, false] }
      ]
    };
    const svg = renderChartSVG(ch);
    // 2 circles for historical + 3 circles for forecast = 5 (missing cells produce no circles).
    expect(svg.match(/<circle /g)).toHaveLength(5);
    expect(svg.match(/<polyline /g)).toHaveLength(2);
  });
});
