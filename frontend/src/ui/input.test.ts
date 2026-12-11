// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from "vitest";
import type { FindMatchDTO, FindRequest, MutationResponse, ReplaceResult } from "../bridge/types";
import { MAX_COLS, MAX_ROWS } from "../grid/coords";
import { clipToUsed, NUMFMT_SHORTCUTS } from "../grid/GridController";
import { filterCommands, openCommandPalette, type PaletteCommand } from "./CommandPalette";
import { FindBar } from "./FindBar";
import { formatShortcut, openShortcutSheet } from "./ShortcutSheet";

afterEach(() => {
  document.body.replaceChildren();
});

// jsdom has no layout, so no scrollIntoView.
Element.prototype.scrollIntoView = function scrollIntoView(): void { /* no-op */ };

describe("whole-line selection", () => {
  it("clips whole columns and rows to the used range for data commands", () => {
    expect(clipToUsed({ r1: 0, c1: 2, r2: MAX_ROWS - 1, c2: 2 }, 40, 7)).toEqual({ r1: 0, c1: 2, r2: 40, c2: 2 });
    expect(clipToUsed({ r1: 5, c1: 0, r2: 6, c2: MAX_COLS - 1 }, 40, 7)).toEqual({ r1: 5, c1: 0, r2: 6, c2: 7 });
    // A normal range is left alone.
    expect(clipToUsed({ r1: 1, c1: 1, r2: 900, c2: 3 }, 40, 7)).toEqual({ r1: 1, c1: 1, r2: 900, c2: 3 });
  });

  it("maps Ctrl+Shift+digit to Excel number formats", () => {
    expect(NUMFMT_SHORTCUTS.Digit5).toBe("0%");
    expect(NUMFMT_SHORTCUTS.Digit3).toBe("dd.mm.yyyy");
    expect(NUMFMT_SHORTCUTS.Backquote).toBe("");
  });
});

describe("command palette", () => {
  const run = vi.fn();
  const cmds: PaletteCommand[] = [
    { label: "Объединить и поместить в центре", where: "Главная › Выравнивание", run },
    { label: "Фильтр", where: "Данные › Сортировка и фильтр", run },
    { label: "Закрепить области", where: "Вид › Окно", run },
    { label: "Удалить дубликаты", where: "Данные › Работа с данными", run }
  ];

  it("finds by any word, best match first", () => {
    expect(filterCommands(cmds, "закреп").map((c) => c.label)).toEqual(["Закрепить области"]);
    expect(filterCommands(cmds, "данные").map((c) => c.label)).toEqual(["Фильтр", "Удалить дубликаты"]);
    expect(filterCommands(cmds, "фильтр данные")[0]?.label).toBe("Фильтр");
    expect(filterCommands(cmds, "нет такого")).toEqual([]);
  });

  it("runs the highlighted command with the keyboard", () => {
    const onClose = vi.fn();
    openCommandPalette(cmds, onClose);
    const input = document.querySelector<HTMLInputElement>(".og-palette-input");
    if (!input) throw new Error("no input");
    input.value = "дубл";
    input.dispatchEvent(new Event("input"));
    expect(document.querySelectorAll(".og-palette-item")).toHaveLength(1);
    input.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter" }));
    expect(run).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(document.querySelector(".og-palette")).toBeNull();
  });
});

describe("find bar", () => {
  const mutation = { sheetId: "s1" } as unknown as MutationResponse;
  const hits: FindMatchDTO[] = [
    { sheetId: "s1", sheetName: "Альфа", ref: { r: 0, c: 0 }, addr: "A1", text: "Альфа" },
    { sheetId: "s2", sheetName: "Бета", ref: { r: 3, c: 1 }, addr: "B4", text: "Альфа-2" }
  ];

  function setup() {
    const findAll = vi.fn<(req: FindRequest) => Promise<FindMatchDTO[]>>(() => Promise.resolve(hits));
    const replaceAll = vi.fn<(req: FindRequest) => Promise<ReplaceResult>>(() => Promise.resolve({ mutation, count: 2 }));
    const jump = vi.fn();
    const bar = new FindBar({ FindAll: findAll, ReplaceAll: replaceAll }, {
      getSheetId: () => "s1",
      jump,
      afterMutation: vi.fn(),
      focusGrid: vi.fn()
    });
    document.body.appendChild(bar.el);
    return { bar, findAll, replaceAll, jump };
  }

  it("sends regex, case and workbook flags and walks hits across sheets", async () => {
    const { bar, findAll, jump } = setup();
    bar.show(false);
    bar.findInput.value = "Альф.";
    for (const flag of ["regex", "allSheets", "matchCase"]) {
      bar.el.querySelector<HTMLButtonElement>(`[data-flag="${flag}"]`)?.click();
    }
    await bar.next(1);
    expect(findAll).toHaveBeenCalledWith(expect.objectContaining({
      query: "Альф.", regex: true, allSheets: true, matchCase: true, wholeCell: false, lookIn: "values"
    }));
    expect(jump).toHaveBeenLastCalledWith(hits[0]);
    await bar.next(1);
    expect(jump).toHaveBeenLastCalledWith(hits[1]);
    expect(bar.status.textContent).toBe("2 из 2 · Бета!B4");
    // Wraps around without searching again.
    await bar.next(1);
    expect(jump).toHaveBeenLastCalledWith(hits[0]);
    expect(findAll).toHaveBeenCalledTimes(1);
  });

  it("replace all reports the count; a bad regex shows the error", async () => {
    const { bar, replaceAll, findAll } = setup();
    bar.findInput.value = "Альфа";
    bar.replaceInput.value = "Гамма";
    await bar.replaceAll();
    expect(replaceAll).toHaveBeenCalledWith(expect.objectContaining({ query: "Альфа", replace: "Гамма" }));
    expect(bar.status.textContent).toBe("Заменено: 2");

    findAll.mockRejectedValueOnce(new Error("неверное регулярное выражение: missing )"));
    bar.findInput.value = "(";
    bar.findInput.dispatchEvent(new Event("input"));
    await bar.next(1);
    expect(bar.status.textContent).toBe("неверное регулярное выражение: missing )");
  });

  it("replace one targets only the current cell", async () => {
    const { bar, replaceAll } = setup();
    bar.findInput.value = "Альфа";
    await bar.next(1);
    await bar.replaceOne();
    expect(replaceAll).toHaveBeenCalledWith(expect.objectContaining({ sheetId: "s1", allSheets: false, onlyCell: { r: 0, c: 0 } }));
  });
});

describe("shortcut sheet", () => {
  it("shows ⌘ on macOS and Ctrl+ elsewhere, closes on Escape", () => {
    expect(formatShortcut("Mod+Shift+P, Alt+Q", "Meta")).toBe("⌘Shift+P, Alt+Q");
    expect(formatShortcut("Mod+B / I / U", "Control")).toBe("Ctrl+B / I / U");
    openShortcutSheet("Control");
    expect(document.querySelectorAll(".og-shortcut-row").length).toBeGreaterThan(40);
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    expect(document.querySelector(".og-shortcuts")).toBeNull();
  });
});
