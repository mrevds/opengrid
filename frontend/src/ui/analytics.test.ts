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
  header: "Amount",
  firstRow: 2,
  lastRow: 11,
  stats: {
    rows: 10, empty: 2, numbers: 5, text: 3, bools: 0, errors: 0, numbersAsText: 1, unique: 7, duplicates: 1,
    min: 1, max: 100, mean: 22, median: 3, stdDev: 43.6, q1: 2, q3: 4, outliers: 1, outlierSample: [100],
    minLen: 1, maxLen: 5, top: [{ value: "Alpha", count: 2 }],
    histogram: [{ from: 1, to: 50, count: 4 }, { from: 50, to: 100, count: 1 }], kind: "Mixed"
  }
};

describe("column profile", () => {
  it("lists the key facts and offers to fix numbers stored as text", () => {
    const rows = new Map(profileRows(profile));
    expect(rows.get("Data Type")).toBe("Mixed");
    expect(rows.get("Empty")).toBe("2 (20%)");
    expect(rows.get("Numbers stored as text")).toBe("1");
    expect(rows.get("Outliers")).toBe("1: 100");
    expect(fmtStat(1234.5678)).toBe("1,234.57");
    expect(fmtStat(0.123456)).toBe("0.1235");

    const fix = vi.fn();
    openColumnProfileModal(profile, { onFixTypes: fix });
    expect(document.querySelectorAll(".og-profile-bar")).toHaveLength(2);
    Array.from(document.querySelectorAll("button")).find((b) => b.textContent === "Fix Types")?.click();
    expect(fix).toHaveBeenCalledTimes(1);
    expect(document.querySelector(".og-profile")).toBeNull();
  });
});

describe("regex split dialog", () => {
  it("previews the split and submits the pattern", async () => {
    const submit = vi.fn(() => Promise.resolve());
    openRegexSplitModal("A", "Alpha, 12 kg", submit);
    const pattern = document.querySelector<HTMLInputElement>("input.og-mono");
    if (!pattern) throw new Error("no pattern input");
    pattern.value = ",\\s*";
    pattern.dispatchEvent(new Event("input"));
    expect(document.body.textContent).toContain("[Alpha] [12 kg]");
    pattern.value = "(";
    pattern.dispatchEvent(new Event("input"));
    expect(document.querySelector(".og-an-error")?.textContent).toBe("Invalid regular expression");
    pattern.value = "(\\d+) kg";
    Array.from(document.querySelectorAll("select"))[1]?.dispatchEvent(new Event("change"));
    Array.from(document.querySelectorAll("button")).find((b) => b.textContent === "Split")?.click();
    expect(submit).toHaveBeenCalledWith({ pattern: "(\\d+) kg", mode: "split" });
    await Promise.resolve();
  });
});

describe("options dialog", () => {
  it("returns checkbox states or null", async () => {
    const p = openOptionsModal({ title: "T", okLabel: "OK", checks: [{ key: "a", label: "A", checked: true }, { key: "b", label: "B", checked: false }] });
    Array.from(document.querySelectorAll("button")).find((b) => b.textContent === "OK")?.click();
    await expect(p).resolves.toEqual({ a: true, b: false });
    const q = openOptionsModal({ title: "T", okLabel: "OK", checks: [] });
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    await expect(q).resolves.toBeNull();
  });
});
