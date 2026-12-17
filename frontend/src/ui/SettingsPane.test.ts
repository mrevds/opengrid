// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from "vitest";
import type { UserSettings } from "../bridge/types";
import { renderSettingsPane, type SettingsPaneOptions } from "./SettingsPane";

const defaults: UserSettings = {
  userName: "",
  theme: "light",
  palette: "copper",
  fontFamily: "Calibri",
  fontSize: 11,
  newSheetCount: 1,
  manualCalc: false,
  iterative: false,
  maxIterations: 100,
  maxChange: 0.001,
  formulaAutocomplete: true,
  r1c1: false,
  allowLocalPython: false,
  enterMove: "down",
  tourDone: true,
  keepVersions: 30,
  showFormulaBar: true,
  showStatusBar: true,
  showGridlines: true,
  defaultZoom: 100,
  autoSave: true,
  autoSaveMinutes: 1,
  defaultFolder: "",
  recentLimit: 20,
  excelLikeMode: false,
  keymapPreset: "default"
};

const options = (onSave: (s: UserSettings) => Promise<UserSettings>, folder = ""): SettingsPaneOptions => ({
  fonts: ["Arial", "Calibri"],
  chooseFolder: () => Promise.resolve(folder),
  onSave
});

/** The control right after the field label with this text. */
const control = (label: string): Element => {
  const l = Array.from(card().querySelectorAll(".og-field-label")).find((x) => x.textContent === label);
  const c = l?.nextElementSibling;
  if (!c) throw new Error(`no field "${label}"`);
  return c;
};
const input = (label: string): HTMLInputElement => control(label) as HTMLInputElement;
const select = (label: string): HTMLSelectElement => control(label) as HTMLSelectElement;
const checkbox = (label: string): HTMLInputElement => {
  const row = Array.from(card().querySelectorAll(".og-check-row")).find((x) => x.textContent === label);
  const cb = row?.querySelector("input");
  if (!cb) throw new Error(`no checkbox "${label}"`);
  return cb;
};
const page = (title: string): HTMLElement => {
  const b = Array.from(card().querySelectorAll<HTMLElement>(".og-settings-tab")).find((x) => x.textContent === title);
  if (!b) throw new Error(`no page "${title}"`);
  return b;
};

let host: HTMLElement;
const card = (): HTMLElement => host;
const open = (s: UserSettings, o: SettingsPaneOptions): void => {
  host = document.createElement("div");
  document.body.appendChild(host);
  renderSettingsPane(host, s, o);
};
const btn = (text: string): HTMLButtonElement => {
  const b = Array.from(document.querySelectorAll<HTMLButtonElement>("button")).find((x) => x.textContent === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b;
};
const flush = async (): Promise<void> => {
  for (let i = 0; i < 5; i++) await Promise.resolve();
};

afterEach(() => {
  document.body.replaceChildren();
});

describe("settings pane", () => {
  it("shows current values on pages and saves the edited ones", async () => {
    const onSave = vi.fn((s: UserSettings) => Promise.resolve(s));
    open({ ...defaults, autoSave: false, autoSaveMinutes: 5 }, options(onSave, "/zz/Alpha"));
    const pages = Array.from(card().querySelectorAll<HTMLElement>(".og-settings-page"));
    expect(pages.map((p) => p.hidden)).toEqual([false, true, true, true, true]);
    page("Saving").click();
    expect(pages[4]?.hidden).toBe(false);
    expect(input("Interval, min").disabled).toBe(true);
    expect(input("Maximum iterations").disabled).toBe(true);

    input("User name").value = "  Alpha ";
    select("Theme").value = "system";
    select("Accent palette").value = "teal";
    select("Default font for new workbooks").value = "Arial";
    input("Font size").value = "10";
    input("Sheets in new workbook").value = "3";
    select("Workbook calculation").value = "manual";
    const iter = checkbox("Enable iterative calculation");
    iter.checked = true;
    iter.dispatchEvent(new Event("change"));
    expect(input("Maximum iterations").disabled).toBe(false);
    input("Maximum iterations").value = "50";
    checkbox("Formula autocomplete").checked = false;
    checkbox("R1C1 reference style").checked = true;
    checkbox("Allow local PY() formulas (requires python3)").checked = true;
    select("After pressing Enter, move selection").value = "right";
    checkbox("Gridlines").checked = false;
    input("Default zoom, %").value = "120";
    btn("Browse…").click();
    await flush();
    btn("Save").click();
    await flush();
    expect(onSave).toHaveBeenCalledWith({
      ...defaults,
      userName: "Alpha",
      theme: "system",
      palette: "teal",
      fontFamily: "Arial",
      fontSize: 10,
      newSheetCount: 3,
      manualCalc: true,
      iterative: true,
      maxIterations: 50,
      formulaAutocomplete: false,
      r1c1: true,
      allowLocalPython: true,
      enterMove: "right",
      showGridlines: false,
      defaultZoom: 120,
      autoSave: false,
      autoSaveMinutes: 5,
      defaultFolder: "/zz/Alpha"
    });
    // The form stays on the page with the saved values and the same section.
    expect(card().querySelector(".og-field-error")?.textContent).toBe("Saved");
    expect(input("User name").value).toBe("Alpha");
    expect(card().querySelector(".og-settings-tab.active")?.textContent).toBe("Saving");
  });

  it("discards unsaved edits", () => {
    open(defaults, options(() => Promise.resolve(defaults)));
    input("User name").value = "Beta";
    btn("Discard changes").click();
    expect(input("User name").value).toBe("");
  });

  it("keeps a font that is not installed in the list", () => {
    open({ ...defaults, fontFamily: "Beta Sans" }, options(() => Promise.resolve(defaults)));
    expect(select("Default font for new workbooks").value).toBe("Beta Sans");
  });

  it("keeps the dialog open on bad input or a backend error and shows the page with the error", async () => {
    const onSave = vi.fn(() => Promise.reject(new Error("sheet count must be between 1 and 255")));
    open(defaults, options(onSave));
    page("View").click();
    input("Sheets in new workbook").value = "0";
    btn("Save").click();
    expect(onSave).not.toHaveBeenCalled();
    expect(card().querySelector(".og-field-error")?.textContent).toContain("between 1 and 255");
    expect(card().querySelectorAll<HTMLElement>(".og-settings-page")[0]?.hidden).toBe(false);

    input("Sheets in new workbook").value = "2";
    btn("Save").click();
    await flush();
    expect(onSave).toHaveBeenCalledTimes(1);
    expect(card().querySelector(".og-field-error")?.textContent).toContain("sheet count");
  });

  it("toggles Excel-like mode and keymap preset and saves them", async () => {
    const onSave = vi.fn((s: UserSettings) => Promise.resolve(s));
    open(defaults, options(onSave));
    checkbox("Excel-like mode (familiar layout & shortcuts)").checked = true;
    select("Keymap preset").value = "excel";
    btn("Save").click();
    await flush();
    expect(onSave).toHaveBeenCalledWith({
      ...defaults,
      excelLikeMode: true,
      keymapPreset: "excel"
    });
  });

  it("applies Excel-like preset to draft controls and saves updated values", async () => {
    const onSave = vi.fn((s: UserSettings) => Promise.resolve(s));
    open({
      ...defaults,
      palette: "cobalt",
      fontFamily: "Arial",
      fontSize: 13,
      enterMove: "right",
      showFormulaBar: false,
      showGridlines: false,
      showStatusBar: false
    }, options(onSave));
    btn("Apply Excel-like Preset").click();
    expect(checkbox("Excel-like mode (familiar layout & shortcuts)").checked).toBe(true);
    expect(select("Keymap preset").value).toBe("excel");
    expect(select("Accent palette").value).toBe("emerald");
    expect(select("Default font for new workbooks").value).toBe("Calibri");
    expect(input("Font size").value).toBe("11");
    btn("Save").click();
    await flush();
    expect(onSave).toHaveBeenCalledWith({
      ...defaults,
      excelLikeMode: true,
      keymapPreset: "excel",
      palette: "emerald",
      fontFamily: "Calibri",
      fontSize: 11,
      enterMove: "down",
      showFormulaBar: true,
      showGridlines: true,
      showStatusBar: true,
      formulaAutocomplete: true
    });
  });

  it("supports optional preset, import, and export hooks", async () => {
    const onSave = vi.fn((s: UserSettings) => Promise.resolve(s));
    const presetResult: UserSettings = {
      ...defaults,
      excelLikeMode: true,
      keymapPreset: "excel",
      palette: "emerald",
      customShortcuts: { calcNow: "F9" }
    };
    const importedResult: UserSettings = {
      ...defaults,
      userName: "ImportedUser",
      excelLikeMode: true,
      keymapPreset: "excel"
    };
    const onApplyExcelPreset = vi.fn(() => Promise.resolve(presetResult));
    const onImportSettings = vi.fn(() => Promise.resolve(importedResult));
    const onExportSettings = vi.fn(() => Promise.resolve(JSON.stringify(presetResult)));

    open(defaults, {
      ...options(onSave),
      onApplyExcelPreset,
      onImportSettings,
      onExportSettings
    });

    btn("Apply Excel-like Preset").click();
    await flush();
    expect(onApplyExcelPreset).toHaveBeenCalledTimes(1);
    expect(checkbox("Excel-like mode (familiar layout & shortcuts)").checked).toBe(true);
    expect(select("Keymap preset").value).toBe("excel");

    const createObjUrl = vi.fn(() => "blob:mock");
    const revokeObjUrl = vi.fn();
    vi.stubGlobal("URL", { createObjectURL: createObjUrl, revokeObjectURL: revokeObjUrl });
    const anchorClick = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => undefined);
    btn("Export Settings JSON").click();
    await flush();
    expect(onExportSettings).toHaveBeenCalledTimes(1);
    expect(createObjUrl).toHaveBeenCalledTimes(1);
    expect(revokeObjUrl).toHaveBeenCalledTimes(1);
    anchorClick.mockRestore();
    vi.unstubAllGlobals();

    const fileInput = card().querySelector<HTMLInputElement>('input[type="file"]');
    if (!fileInput) throw new Error("missing file input");
    const mockFile = { text: () => Promise.resolve('{"userName":"ImportedUser"}') } as unknown as File;
    Object.defineProperty(fileInput, "files", { value: [mockFile], configurable: true });
    fileInput.dispatchEvent(new Event("change"));
    await flush();
    expect(onImportSettings).toHaveBeenCalledWith('{"userName":"ImportedUser"}');
    expect(input("User name").value).toBe("ImportedUser");
  });
});
