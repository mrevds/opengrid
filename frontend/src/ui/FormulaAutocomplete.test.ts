// @vitest-environment jsdom

import { afterEach, describe, expect, it } from "vitest";
import { findAutocompleteToken, FormulaAutocomplete, matchFunctions, type AutocompleteContext } from "./FormulaAutocomplete";

afterEach(() => {
  document.body.replaceChildren();
});

// jsdom has no layout, so stub scrollIntoView.
Element.prototype.scrollIntoView = function scrollIntoView(): void { /* no-op */ };

describe("findAutocompleteToken", () => {
  it("finds the word right after =", () => {
    expect(findAutocompleteToken("=SU", 3)).toEqual({ start: 1, word: "SU" });
  });
  it("finds nested words after ( , and operators", () => {
    expect(findAutocompleteToken("=SUM(A1, IF", 11)).toEqual({ start: 9, word: "IF" });
    expect(findAutocompleteToken("=1+VLO", 6)).toEqual({ start: 3, word: "VLO" });
  });
  it("ignores plain text, cell references and string literals", () => {
    expect(findAutocompleteToken("SU", 2)).toBeNull();
    expect(findAutocompleteToken("=A1", 3)).toBeNull();
    expect(findAutocompleteToken('="SU', 4)).toBeNull();
    expect(findAutocompleteToken("=SUM(", 5)).toBeNull();
  });
  it("finds quoted sheet name tokens", () => {
    expect(findAutocompleteToken("='Sh", 4)).toEqual({ start: 2, word: "Sh", mode: "sheet" });
    expect(findAutocompleteToken("=SUM('", 6)).toEqual({ start: 6, word: "", mode: "sheet" });
    expect(findAutocompleteToken("='Sheet 1'!A1+'Bo", 17)).toEqual({ start: 15, word: "Bo", mode: "sheet" });
  });
  it("finds structured table column tokens", () => {
    expect(findAutocompleteToken("=Table1[Sal", 11)).toEqual({
      start: 8,
      word: "Sal",
      mode: "column",
      tableName: "Table1"
    });
    expect(findAutocompleteToken("=SUM(SalesTbl[", 14)).toEqual({
      start: 14,
      word: "",
      mode: "column",
      tableName: "SalesTbl"
    });
    expect(findAutocompleteToken("=Table1[Sales]", 14)).toBeNull();
  });
});

describe("matchFunctions", () => {
  const names = ["SUM", "SUMIF", "SUMIFS", "SUBTOTAL", "COUNTIF", "AVERAGEIF"];
  it("lists prefix matches first, shortest first", () => {
    expect(matchFunctions(names, "su").map((m) => m.name)).toEqual(["SUM", "SUMIF", "SUMIFS", "SUBTOTAL"]);
  });
  it("puts everyday functions first", () => {
    expect(matchFunctions(["AVEDEV", "AVERAGE", "AVERAGEA"], "ave")[0]?.name).toBe("AVERAGE");
  });
  it("falls back to names containing the text", () => {
    expect(matchFunctions(names, "IF").map((m) => m.name)).toEqual(["AVERAGEIF", "COUNTIF", "SUMIF", "SUMIFS"]);
  });
  it("limits the list", () => {
    expect(matchFunctions(names, "s", 2)).toHaveLength(2);
  });
});

describe("FormulaAutocomplete UI", () => {
  const fnNames = ["SUM", "SUMIF", "SUMIFS", "IF", "IFERROR", "AVERAGE"];
  const defaultCtx: AutocompleteContext = {
    definedNames: ["myNetMargin", "TaxRate"],
    tables: [
      { name: "Table1", columns: ["Region", "Sales", "Cost"] },
      { name: "BudgetTbl", columns: ["Dept", "Amount"] }
    ],
    sheetNames: ["Sheet1", "Sheet 2", "Bob's Data"]
  };

  function setup(ctx: AutocompleteContext = defaultCtx) {
    const field = document.createElement("textarea");
    document.body.appendChild(field);
    const ac = new FormulaAutocomplete(
      () => fnNames,
      () => true,
      () => ctx
    );
    ac.attach(field);
    field.focus();
    return { field, ac };
  }

  function typeText(field: HTMLTextAreaElement, value: string, caret = value.length): void {
    field.value = value;
    field.setSelectionRange(caret, caret);
    field.dispatchEvent(new Event("input", { bubbles: true }));
  }

  function pressKey(field: HTMLTextAreaElement, key: string, opts: KeyboardEventInit = {}): KeyboardEvent {
    const ev = new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true, ...opts });
    field.dispatchEvent(ev);
    return ev;
  }

  it("navigates with ArrowDown/ArrowUp, updates side detail panel, and accepts via Enter/Tab/mouse or closes on Esc", () => {
    const { field, ac } = setup();
    typeText(field, "=su");

    expect(ac.isOpen()).toBe(true);
    const popup = document.querySelector<HTMLElement>(".og-autocomplete");
    expect(popup).not.toBeNull();
    expect(popup?.querySelector(".og-ac-list")).not.toBeNull();
    expect(popup?.querySelector(".og-ac-detail")).not.toBeNull();

    const detailText = (): string => popup?.querySelector(".og-ac-detail")?.textContent ?? "";
    expect(detailText()).toContain("SUM");
    expect(detailText()).toContain("Function");
    expect(detailText()).toContain("SUM(number1, [number2], ...)");
    expect(detailText()).toContain("Sum of numbers and ranges");

    // ArrowDown moves selection to SUMIF and updates side description panel.
    pressKey(field, "ArrowDown");
    const items = popup?.querySelectorAll(".og-ac-item") ?? [];
    expect(items[0]?.classList.contains("selected")).toBe(false);
    expect(items[1]?.classList.contains("selected")).toBe(true);
    expect(detailText()).toContain("SUMIF");
    expect(detailText()).toContain("SUMIF(range, criteria, [sum_range])");

    // Hovering third row (SUMIFS) updates detail panel too.
    items[2]?.dispatchEvent(new MouseEvent("mousemove", { bubbles: true }));
    expect(items[2]?.classList.contains("selected")).toBe(true);
    expect(detailText()).toContain("SUMIFS");

    // ArrowUp returns to SUMIF, Enter accepts when selected > 0.
    pressKey(field, "ArrowUp");
    expect(items[1]?.classList.contains("selected")).toBe(true);
    pressKey(field, "Enter");
    expect(field.value).toBe("=SUMIF(");
    expect(ac.isOpen()).toBe(false);

    // Esc closes popup without modifying field.
    typeText(field, "=su");
    expect(ac.isOpen()).toBe(true);
    pressKey(field, "Escape");
    expect(ac.isOpen()).toBe(false);
    expect(field.value).toBe("=su");

    // Mouse click accepts suggestion.
    typeText(field, "=av");
    expect(ac.isOpen()).toBe(true);
    const avRow = document.querySelector<HTMLElement>(".og-ac-item");
    avRow?.dispatchEvent(new MouseEvent("mousedown", { bubbles: true }));
    expect(field.value).toBe("=AVERAGE(");
  });

  it("completes defined names and table names without opening parentheses", () => {
    const { field, ac } = setup();

    typeText(field, "=myN");
    expect(ac.isOpen()).toBe(true);
    expect(document.querySelector(".og-ac-detail")?.textContent).toContain("Defined name");
    pressKey(field, "Tab");
    expect(field.value).toBe("=myNetMargin");
    expect(field.selectionStart).toBe("=myNetMargin".length);

    typeText(field, "=Tab");
    expect(ac.isOpen()).toBe(true);
    expect(document.querySelector(".og-ac-detail")?.textContent).toContain("Excel table");
    pressKey(field, "Tab");
    expect(field.value).toBe("=Table1");
    expect(field.selectionStart).toBe("=Table1".length);
  });

  it("completes structured table columns as Table1[Sales]", () => {
    const { field, ac } = setup();

    typeText(field, "=Table1[Sal");
    expect(ac.isOpen()).toBe(true);
    expect(document.querySelector(".og-ac-detail")?.textContent).toContain("Table column");
    pressKey(field, "Tab");
    expect(field.value).toBe("=Table1[Sales]");
    expect(field.selectionStart).toBe("=Table1[Sales]".length);
  });

  it("completes quoted sheet names with appropriate quoting and trailing !", () => {
    const { field, ac } = setup();

    typeText(field, "='Sh");
    expect(ac.isOpen()).toBe(true);
    expect(document.querySelector(".og-ac-detail")?.textContent).toContain("Worksheet");
    // Select "Sheet 2" (second row after "Sheet1").
    pressKey(field, "ArrowDown");
    pressKey(field, "Enter");
    expect(field.value).toBe("='Sheet 2'!");

    // Single-quote in sheet name is escaped as ''.
    typeText(field, "='Bob");
    expect(ac.isOpen()).toBe(true);
    pressKey(field, "Tab");
    expect(field.value).toBe("='Bob''s Data'!");

    // Simple sheet name does not add extra quotes.
    typeText(field, "='Sheet1");
    expect(ac.isOpen()).toBe(true);
    pressKey(field, "Tab");
    expect(field.value).toBe("=Sheet1!");
  });

  it("shows argument placeholder tooltip on IF( and steps through parameters with Tab", () => {
    const { field } = setup();

    typeText(field, "=if");
    pressKey(field, "Tab");
    expect(field.value).toBe("=IF(");

    const tip = document.querySelector<HTMLElement>(".og-ac-snippet-tip");
    expect(tip).not.toBeNull();
    expect(tip?.style.display).toBe("block");

    const activeArg = (): string | null => tip?.querySelector(".og-ac-snippet-arg.active")?.textContent ?? null;
    expect(activeArg()).toBe("logical_test");

    // Type first arg and press Tab -> advances to value_if_true.
    typeText(field, "=IF(A1>0");
    expect(activeArg()).toBe("logical_test");
    const tab1 = pressKey(field, "Tab");
    expect(tab1.defaultPrevented).toBe(true);
    expect(field.value).toBe("=IF(A1>0, ");
    expect(activeArg()).toBe("value_if_true");

    // Type second arg and press Tab -> advances to [value_if_false].
    typeText(field, "=IF(A1>0, 100");
    pressKey(field, "Tab");
    expect(field.value).toBe("=IF(A1>0, 100, ");
    expect(activeArg()).toBe("[value_if_false]");

    // Shift+Tab jumps back to value_if_true.
    pressKey(field, "Tab", { shiftKey: true });
    expect(activeArg()).toBe("value_if_true");

    // Tab forward again, then Tab at final arg closes ).
    pressKey(field, "Tab");
    expect(activeArg()).toBe("[value_if_false]");
    typeText(field, "=IF(A1>0, 100, 0");
    pressKey(field, "Tab");
    expect(field.value).toBe("=IF(A1>0, 100, 0)");
    expect(tip?.style.display).toBe("none");
  });

  it("updates active parameter on manual comma and hides snippet tip on Esc", () => {
    const { field } = setup();

    typeText(field, "=if");
    pressKey(field, "Tab");
    const tip = document.querySelector<HTMLElement>(".og-ac-snippet-tip");
    expect(tip?.style.display).toBe("block");

    typeText(field, "=IF(A1>0, ");
    expect(tip?.querySelector(".og-ac-snippet-arg.active")?.textContent).toBe("value_if_true");

    pressKey(field, "Escape");
    expect(tip?.style.display).toBe("none");
  });
});
