// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { detectNumCategory, openFormatCellsModal } from "./FormatCellsDialog";

afterEach(() => { document.body.replaceChildren(); });

describe("detectNumCategory", () => {
  it.each([
    ["General", "General"],
    ["0.00%", "Percentage"],
    ["0.00E+00", "Scientific"],
    ["@", "Text"],
    ["# ?/?", "Fraction"],
    ["h:mm:ss", "Time"],
    ["m/d/yyyy", "Date"],
    ["$#,##0.00", "Currency"],
    ["#,##0.00", "Number"],
    ['_("$"* #,##0.00_);_("$"* (#,##0.00);_("$"* "-"??_);_(@_)', "Accounting"]
  ])("%s -> %s", (code, want) => {
    expect(detectNumCategory(code)).toBe(want);
  });
});

describe("Format Cells dialog", () => {
  it("has Excel's five tabs, one OK and one Cancel, and no title-bar close button", () => {
    openFormatCellsModal({ numFmt: "0.00%" }, () => undefined);
    const tabs = Array.from(document.querySelectorAll('[role="tab"]')).map((t) => t.textContent);
    expect(tabs).toEqual(["Number", "Alignment", "Font", "Border", "Fill"]);
    const foot = Array.from(document.querySelectorAll(".og-modal-footer button")).map((b) => b.textContent);
    expect(foot).toEqual(["Cancel", "OK"]);
    expect(document.querySelectorAll(".og-modal-head button")).toHaveLength(0);
  });

  it("OK applies the chosen number format code", () => {
    let got = "";
    openFormatCellsModal({ numFmt: "0.00%" }, (p) => { got = p.numFmt ?? ""; });
    (Array.from(document.querySelectorAll(".og-modal-footer button")).find((b) => b.textContent === "OK") as HTMLButtonElement).click();
    expect(got).toBe("0.00%");
  });
});
