// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { KPICardDTO } from "../bridge/types";
import { DashboardOverlay, renderSparklineSVG } from "./DashboardOverlay";

describe("DashboardOverlay", () => {
  let host: HTMLDivElement;

  beforeEach(() => {
    document.body.innerHTML = "";
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  it("renders KPI cards with displayValue, delta pill classes/text, and sparkline SVG", () => {
    const onDelete = vi.fn();
    const onGeometryChange = vi.fn();
    const overlay = new DashboardOverlay(host, { onDelete, onGeometryChange });

    const cards: KPICardDTO[] = [
      {
        id: "kpi-1",
        title: "Revenue",
        valueRef: "Sales!B10",
        prevRef: "Sales!B9",
        sparklineRange: "Sales!B2:B10",
        x: 100,
        y: 60,
        width: 240,
        height: 130,
        accent: "#16a34a",
        displayValue: "$128,450",
        deltaText: "+12.5%",
        deltaPositive: true,
        sparkline: [80, 95, 110, 128]
      },
      {
        id: "kpi-2",
        title: "Churn",
        valueRef: "Metrics!C5",
        x: 360,
        y: 60,
        width: 220,
        height: 130,
        displayValue: "3.2%",
        deltaText: "-4.0%",
        deltaPositive: false
      }
    ];

    overlay.render(cards);

    const rendered = host.querySelectorAll<HTMLElement>(".og-kpi-card");
    expect(rendered).toHaveLength(2);

    const first = rendered[0];
    const second = rendered[1];
    if (!first || !second) throw new Error("expected two KPI cards");

    expect(first.querySelector(".og-kpi-title")?.textContent).toBe("Revenue");
    expect(first.querySelector(".og-kpi-value")?.textContent).toBe("$128,450");
    expect(first.querySelector(".og-kpi-ref")?.textContent).toBe("Sales!B10");

    const posDelta = first.querySelector(".og-kpi-delta");
    expect(posDelta?.textContent).toBe("+12.5%");
    expect(posDelta?.classList.contains("positive")).toBe(true);
    expect(posDelta?.classList.contains("negative")).toBe(false);

    const svg = first.querySelector(".og-kpi-sparkline svg");
    expect(svg).not.toBeNull();
    expect(svg?.querySelector("polyline")).not.toBeNull();

    const negDelta = second.querySelector(".og-kpi-delta");
    expect(negDelta?.textContent).toBe("-4.0%");
    expect(negDelta?.classList.contains("negative")).toBe(true);
    expect(negDelta?.classList.contains("positive")).toBe(false);
    expect(second.querySelector(".og-kpi-sparkline")).toBeNull();
  });

  it("repositions cards when viewport scroll or zoom changes", () => {
    const overlay = new DashboardOverlay(host, {
      onDelete: vi.fn(),
      onGeometryChange: vi.fn()
    });

    overlay.render([
      {
        id: "kpi-1",
        title: "Sales",
        valueRef: "A1",
        x: 154,
        y: 126,
        width: 200,
        height: 100,
        displayValue: "42"
      }
    ]);

    overlay.setViewport({
      scrollX: 50,
      scrollY: 20,
      zoom: 1.5,
      headerW: 54,
      headerH: 26
    });

    const card = host.querySelector<HTMLElement>(".og-kpi-card");
    expect(card?.style.left).toBe("156px");
    expect(card?.style.top).toBe("159px");
    expect(card?.style.width).toBe("300px");
    expect(card?.style.height).toBe("150px");
  });

  it("invokes onDelete callback when the close button is clicked", () => {
    const onDelete = vi.fn();
    const overlay = new DashboardOverlay(host, {
      onDelete,
      onGeometryChange: vi.fn()
    });

    overlay.render([
      {
        id: "kpi-del",
        title: "Margin",
        valueRef: "B4",
        x: 80,
        y: 50,
        width: 200,
        height: 110,
        displayValue: "28%"
      }
    ]);

    const delBtn = host.querySelector<HTMLButtonElement>(".og-kpi-delete");
    if (!delBtn) throw new Error("delete button not found");
    delBtn.click();

    expect(onDelete).toHaveBeenCalledTimes(1);
    expect(onDelete).toHaveBeenCalledWith("kpi-del");
  });

  it("renders valid sparkline SVG for single-point and flat series", () => {
    expect(renderSparklineSVG([])).toBe("");
    const single = renderSparklineSVG([10], "#10b981");
    expect(single).toContain("<svg");
    expect(single).toContain("<polyline");
    expect(single).not.toContain("NaN");

    const flat = renderSparklineSVG([5, 5, 5]);
    expect(flat).toContain("<polyline");
    expect(flat).not.toContain("NaN");
  });
});
