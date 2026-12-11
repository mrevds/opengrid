import { describe, expect, it } from "vitest";
import type { ChartData, ChartType } from "../bridge/types";
import {
  computeBoxStats,
  computeHistogramBins,
  computeLinearTrendline,
  renderChartSVG
} from "./ChartOverlay";
import { CHART_FAMILIES, chartThumbSVG } from "./InsertGallery";
import { SHAPE_GALLERY, shapeGeometry, shapeThumbSVG } from "./ShapeGeometry";

describe("Wave 6 — Shapes gallery & geometry", () => {
  it("provides valid SVG geometry and thumbnail for every gallery shape including cloud, heart, and flowchart", () => {
    const allKinds = SHAPE_GALLERY.flatMap((g) => g.items.map(([k]) => k));
    expect(allKinds).toContain("cloud");
    expect(allKinds).toContain("heart");
    expect(allKinds).toContain("flowChartDecision");
    expect(allKinds).toContain("flowChartDocument");
    expect(allKinds).toContain("cloudCallout");
    for (const kind of allKinds) {
      const geom = shapeGeometry(kind);
      expect(geom.tag).toBeTruthy();
      expect(shapeThumbSVG(kind)).toMatch(/^<svg[\s\S]*<\/svg>$/);
    }
  });
});

describe("Wave 6 — Charts: combo, waterfall, pareto, histogram, boxWhisker, trendline, data labels", () => {
  const sampleData = (type: ChartType, extras: Partial<ChartData["spec"]> = {}): ChartData => ({
    spec: {
      sheetId: "s",
      title: "Test",
      type,
      dataRange: { start: { r: 0, c: 0 }, end: { r: 5, c: 2 } },
      x: 0,
      y: 0,
      width: 420,
      height: 260,
      ...extras
    },
    categories: ["A", "B", "C", "D", "Итого"],
    series: [
      { name: "Выручка", values: [100, 40, -25, 35, 150] },
      { name: "Маржа %", values: [15, 22, 18, 26, 24] }
    ]
  });

  it("renders SVG and thumbnails for all Wave 6 chart types", () => {
    const wave6Types: ChartType[] = ["combo", "waterfall", "pareto", "histogram", "boxWhisker"];
    const listed = CHART_FAMILIES.flatMap((f) => f.types.map(([k]) => k));
    for (const t of wave6Types) {
      expect(listed).toContain(t);
      expect(chartThumbSVG(t)).toMatch(/^<svg[\s\S]*<\/svg>$/);
      const svg = renderChartSVG(sampleData(t, { showDataLabels: true }));
      expect(svg).toMatch(/^<svg[\s\S]*<\/svg>$/);
    }
  });

  it("renders linear trendline with exact equation and R² = 1.00 on linear data", () => {
    const tr = computeLinearTrendline([1, 2, 3, 4], [5, 7, 9, 11]);
    expect(tr).not.toBeNull();
    expect(tr?.slope).toBeCloseTo(2, 6);
    expect(tr?.intercept).toBeCloseTo(3, 6);
    expect(tr?.r2).toBeCloseTo(1, 6);

    const ch: ChartData = {
      spec: {
        sheetId: "s",
        title: "Тренд",
        type: "scatter",
        dataRange: { start: { r: 0, c: 0 }, end: { r: 4, c: 1 } },
        x: 0,
        y: 0,
        width: 400,
        height: 240,
        showTrendline: true,
        showDataLabels: true
      },
      categories: ["1", "2", "3", "4"],
      series: [{ name: "Y", values: [5, 7, 9, 11] }]
    };
    const svg = renderChartSVG(ch);
    expect(svg).toContain("y = 2x + 3");
    expect(svg).toContain("R² = 1.00");
  });

  it("computes histogram bins covering all observations", () => {
    const vals = [10, 12, 15, 18, 22, 25, 27, 30, 35, 40];
    const bins = computeHistogramBins(vals);
    expect(bins.length).toBeGreaterThanOrEqual(3);
    const totalCount = bins.reduce((acc, b) => acc + b.count, 0);
    expect(totalCount).toBe(vals.length);
  });

  it("computes box & whisker quartiles and identifies Tukey outliers", () => {
    const st = computeBoxStats([10, 12, 13, 14, 15, 16, 17, 18, 100]);
    expect(st).not.toBeNull();
    expect(st?.median).toBe(15);
    expect(st?.outliers).toEqual([100]);
    expect(st?.whiskerHigh).toBe(18);
  });

  it("draws Pareto sorted descending with cumulative percentage curve", () => {
    const svg = renderChartSVG({
      spec: {
        sheetId: "s",
        title: "Парето",
        type: "pareto",
        dataRange: { start: { r: 0, c: 0 }, end: { r: 3, c: 1 } },
        x: 0,
        y: 0,
        width: 400,
        height: 240
      },
      categories: ["Малый", "Большой", "Средний"],
      series: [{ name: "Дефекты", values: [10, 70, 20] }]
    });
    expect(svg).toContain("100%");
    expect(svg).toContain("<polyline");
    // "Большой" should appear before "Средний" in the rendered SVG order
    expect(svg.indexOf("Большой")).toBeLessThan(svg.indexOf("Средний"));
  });
});
