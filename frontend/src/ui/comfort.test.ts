// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from "vitest";
import type { SelectionStats } from "../bridge/types";
import { startTour, type TourStep } from "./OnboardingTour";
import { renderStatItems, statItems } from "./StatusStats";
import { renderVersionsPane } from "./VersionsPane";

afterEach(() => {
  document.body.replaceChildren();
});

describe("status bar aggregates", () => {
  const s: SelectionStats = { count: 4, numCount: 3, sum: 1234.5, average: 411.5, min: 0.1, max: 1000 };

  it("shows average, count, min, max, sum and copies exact values", () => {
    const items = statItems(s, "ru");
    expect(items.map((i) => i.label)).toEqual(["Среднее", "Количество", "Минимум", "Максимум", "Сумма"]);
    expect(items[4]?.shown).toBe("1 234,5");
    expect(items[4]?.copy).toBe("1234,5");
    expect(statItems(s, "en")[4]?.copy).toBe("1234.5");
    // Only text selected: just the count.
    expect(statItems({ ...s, numCount: 0 }, "en").map((i) => i.label)).toEqual(["Количество"]);
    expect(statItems({ ...s, count: 0 }, "en")).toEqual([]);

    const host = document.createElement("div");
    const onCopy = vi.fn();
    renderStatItems(host, items, onCopy);
    host.querySelectorAll("button")[2]?.click();
    expect(onCopy).toHaveBeenCalledWith("0,1", "Минимум");
  });
});

describe("version history page", () => {
  it("lists versions, compares and restores", async () => {
    const host = document.createElement("div");
    document.body.appendChild(host);
    const compare = vi.fn(() => Promise.resolve([{ sheet: "Альфа", addr: "B2", old: "10", new: "12" }]));
    const onRestore = vi.fn();
    renderVersionsPane(host, [
      { id: "20261211-120000.000.xlsx", savedAt: "2026-12-11T12:00:00+05:00", size: 4096 },
      { id: "20261211-110000.000.xlsx", savedAt: "2026-12-11T11:00:00+05:00", size: 2048 }
    ], { hasFile: true, compare, onRestore, onError: vi.fn() });
    expect(host.textContent).toContain("последняя");
    const buttons = Array.from(host.querySelectorAll("button"));
    buttons.find((b) => b.textContent === "Открыть эту версию")?.click();
    expect(onRestore).toHaveBeenCalledWith("20261211-120000.000.xlsx");
    buttons.filter((b) => b.textContent === "Сравнить с текущей")[1]?.click();
    expect(compare).toHaveBeenCalledWith("20261211-110000.000.xlsx");
    await Promise.resolve();
    await Promise.resolve();
    expect(host.querySelector(".og-diff-table")?.textContent).toContain("B2");

    renderVersionsPane(host, [], { hasFile: false, compare, onRestore, onError: vi.fn() });
    expect(host.textContent).toContain("Сохраните книгу");
  });
});

describe("first-run tour", () => {
  it("skips missing targets, walks the steps and reports completion once", () => {
    const a = document.createElement("div");
    a.className = "zz-a";
    document.body.appendChild(a);
    const steps: TourStep[] = [
      { target: ".zz-a", title: "Альфа", text: "1" },
      { target: ".zz-missing", title: "Нет", text: "2" },
      { target: ".zz-a", title: "Бета", text: "3" }
    ];
    const done = vi.fn();
    startTour(steps, done);
    const card = (): string => document.querySelector(".og-tour-card h3")?.textContent ?? "";
    expect(card()).toBe("Альфа");
    expect(document.querySelector(".og-tour-count")?.textContent).toBe("1 из 2");
    const next = Array.from(document.querySelectorAll<HTMLButtonElement>(".og-tour button")).find((b) => b.textContent === "Далее");
    next?.click();
    expect(card()).toBe("Бета");
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    expect(done).toHaveBeenCalledTimes(1);
    expect(document.querySelector(".og-tour")).toBeNull();
  });
});
