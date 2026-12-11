// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from "vitest";
import type { ColumnProfile } from "../bridge/types";
import { fmtStat, openColumnProfileModal, openRegexSplitModal, profileRows } from "./AnalyticsDialogs";
import { openOptionsModal } from "./OptionsModal";

afterEach(() => {
  document.body.replaceChildren();
});

const profile: ColumnProfile = {
  column: "B",
  header: "Сумма",
  firstRow: 2,
  lastRow: 11,
  stats: {
    rows: 10, empty: 2, numbers: 5, text: 3, bools: 0, errors: 0, numbersAsText: 1, unique: 7, duplicates: 1,
    min: 1, max: 100, mean: 22, median: 3, stdDev: 43.6, q1: 2, q3: 4, outliers: 1, outlierSample: [100],
    minLen: 1, maxLen: 5, top: [{ value: "Альфа", count: 2 }],
    histogram: [{ from: 1, to: 50, count: 4 }, { from: 50, to: 100, count: 1 }], kind: "Смешанный"
  }
};

describe("column profile", () => {
  it("lists the key facts and offers to fix numbers stored as text", () => {
    const rows = new Map(profileRows(profile, "en"));
    expect(rows.get("Тип данных")).toBe("Смешанный");
    expect(rows.get("Пустых")).toBe("2 (20%)");
    expect(rows.get("Числа, сохранённые как текст")).toBe("1");
    expect(rows.get("Выбросы")).toBe("1: 100");
    expect(fmtStat(1234.5678, "en")).toBe("1,234.57");
    expect(fmtStat(0.123456, "ru")).toBe("0,1235");

    const fix = vi.fn();
    openColumnProfileModal(profile, { onFixTypes: fix });
    expect(document.querySelectorAll(".og-profile-bar")).toHaveLength(2);
    Array.from(document.querySelectorAll("button")).find((b) => b.textContent === "Исправить типы")?.click();
    expect(fix).toHaveBeenCalledTimes(1);
    expect(document.querySelector(".og-profile")).toBeNull();
  });
});

describe("regex split dialog", () => {
  it("previews the split and submits the pattern", async () => {
    const submit = vi.fn(() => Promise.resolve());
    openRegexSplitModal("A", "Альфа, 12 кг", submit);
    const pattern = document.querySelector<HTMLInputElement>("input.og-mono");
    if (!pattern) throw new Error("no pattern input");
    pattern.value = ",\\s*";
    pattern.dispatchEvent(new Event("input"));
    expect(document.body.textContent).toContain("[Альфа] [12 кг]");
    pattern.value = "(";
    pattern.dispatchEvent(new Event("input"));
    expect(document.querySelector(".og-an-error")?.textContent).toBe("Неверное регулярное выражение");
    pattern.value = "(\\d+) кг";
    Array.from(document.querySelectorAll("select"))[1]?.dispatchEvent(new Event("change"));
    Array.from(document.querySelectorAll("button")).find((b) => b.textContent === "Разбить")?.click();
    expect(submit).toHaveBeenCalledWith({ pattern: "(\\d+) кг", mode: "split" });
    await Promise.resolve();
  });
});

describe("options dialog", () => {
  it("returns checkbox states or null", async () => {
    const p = openOptionsModal({ title: "Т", okLabel: "ОК", checks: [{ key: "a", label: "А", checked: true }, { key: "b", label: "Б", checked: false }] });
    Array.from(document.querySelectorAll("button")).find((b) => b.textContent === "ОК")?.click();
    await expect(p).resolves.toEqual({ a: true, b: false });
    const q = openOptionsModal({ title: "Т", okLabel: "ОК", checks: [] });
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    await expect(q).resolves.toBeNull();
  });
});
