// File → Settings, shown in the right part of the File page.

import type { EnterMove, ThemeMode, UserSettings } from "../bridge/types";
import { button } from "./InsertDialogs";

const ENTER_MOVES: readonly [EnterMove, string][] = [
  ["down", "Down"],
  ["right", "Right"],
  ["up", "Up"],
  ["left", "Left"],
  ["none", "Do not move"]
];

const THEMES: readonly [ThemeMode, string][] = [
  ["light", "Light"],
  ["dark", "Dark"],
  ["system", "System default"]
];

export const PALETTES: readonly [string, string][] = [
  ["copper", "Copper"],
  ["emerald", "Emerald"],
  ["teal", "Teal"],
  ["cobalt", "Cobalt"],
  ["graphite", "Graphite"]
];

const KEYMAP_PRESETS: readonly [string, string][] = [
  ["default", "OpenGrid Default"],
  ["excel", "Excel-like"]
];

export interface SettingsPaneOptions {
  /** Fonts offered for the default font. */
  fonts: readonly string[];
  /** Opens a folder picker; resolves to "" when cancelled. */
  chooseFolder: () => Promise<string>;
  /** Stores the settings; rejects with a message shown under the form. */
  onSave: (s: UserSettings) => Promise<UserSettings>;
  /** Optional hook to apply the Excel-like preset via backend. */
  onApplyExcelPreset?: () => Promise<UserSettings>;
  /** Optional hook to import JSON/XML settings & shortcuts via backend. */
  onImportSettings?: (payload: string) => Promise<UserSettings>;
  /** Optional hook to export settings JSON via backend. */
  onExportSettings?: () => Promise<string>;
}

type Page = { title: string; el: HTMLDivElement };

/** Fills host with the settings form: section tabs (General, Formulas, Editing, View, Saving) and a save bar. */
export function renderSettingsPane(host: HTMLElement, current: UserSettings, opts: SettingsPaneOptions): void {
  host.replaceChildren();
  const heading = document.createElement("h2");
  heading.className = "og-bs-title";
  heading.textContent = "Settings";
  const nav = document.createElement("div");
  nav.className = "og-settings-tabs";
  nav.setAttribute("role", "tablist");
  const pagesBox = document.createElement("div");
  pagesBox.className = "og-settings-pages";
  const footer = document.createElement("div");
  footer.className = "og-settings-bar";
  host.append(heading, nav, pagesBox, footer);

  const pages: Page[] = [];
  const page = (title: string): HTMLDivElement => {
    const el = document.createElement("div");
    el.className = "og-settings-page";
    pages.push({ title, el });
    pagesBox.appendChild(el);
    return el;
  };
  const field = (host: HTMLElement, text: string, control: HTMLElement, hint?: string): void => {
    const l = document.createElement("label");
    l.className = "og-field-label";
    l.textContent = text;
    host.append(l, control);
    if (hint) {
      const h = document.createElement("div");
      h.className = "og-field-hint";
      h.textContent = hint;
      host.appendChild(h);
    }
  };
  const check = (host: HTMLElement, text: string, checked: boolean): HTMLInputElement => {
    const wrap = document.createElement("label");
    wrap.className = "og-check-row";
    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.checked = checked;
    wrap.append(cb, document.createTextNode(text));
    host.appendChild(wrap);
    return cb;
  };
  const num = (value: number, min: number, max: number, step = "1"): HTMLInputElement => {
    const i = document.createElement("input");
    i.className = "og-input";
    i.type = "number";
    i.min = String(min);
    i.max = String(max);
    i.step = step;
    i.value = String(value);
    return i;
  };
  const select = (options: readonly (readonly [string, string])[], value: string): HTMLSelectElement => {
    const sel = document.createElement("select");
    sel.className = "og-select";
    for (const [code, title] of options) {
      const o = document.createElement("option");
      o.value = code;
      o.textContent = title;
      sel.appendChild(o);
    }
    sel.value = value;
    return sel;
  };

  // --- General
  const general = page("General");
  const userName = document.createElement("input");
  userName.className = "og-input";
  userName.maxLength = 64;
  userName.placeholder = "OpenGrid";
  userName.value = current.userName;
  field(general, "User name", userName, "Used as the author of comments and saved .xlsx file properties.");
  const theme = select(THEMES, current.theme);
  field(general, "Theme", theme);
  const palette = select(PALETTES, current.palette);
  field(general, "Accent palette", palette);
  const fontNames = opts.fonts.includes(current.fontFamily) ? opts.fonts : [current.fontFamily, ...opts.fonts];
  const font = select(fontNames.map((f) => [f, f] as const), current.fontFamily);
  field(general, "Default font for new workbooks", font);
  const fontSize = num(current.fontSize, 6, 72, "0.5");
  field(general, "Font size", fontSize);
  const sheets = num(current.newSheetCount, 1, 255);
  field(general, "Sheets in new workbook", sheets);
  const excelLikeMode = check(general, "Excel-like mode (familiar layout & shortcuts)", current.excelLikeMode);
  const keymapPreset = select(KEYMAP_PRESETS, current.keymapPreset || "default");
  field(general, "Keymap preset", keymapPreset);
  let draftCustomShortcuts: Record<string, string> | undefined = current.customShortcuts
    ? { ...current.customShortcuts }
    : undefined;

  const actionsRow = document.createElement("div");
  actionsRow.className = "og-settings-actions";
  const importInput = document.createElement("input");
  importInput.type = "file";
  importInput.accept = ".json,.xml,application/json,text/xml";
  importInput.style.display = "none";
  general.appendChild(actionsRow);
  general.appendChild(importInput);

  // --- Formulas
  const formulas = page("Formulas");
  const calcMode = select(
    [
      ["auto", "Automatic"],
      ["manual", "Manual (F9)"]
    ],
    current.manualCalc ? "manual" : "auto"
  );
  field(formulas, "Workbook calculation", calcMode);
  const iterative = check(formulas, "Enable iterative calculation", current.iterative);
  const maxIter = num(current.maxIterations, 1, 32767);
  field(formulas, "Maximum iterations", maxIter);
  const maxChange = num(current.maxChange, 0, 1, "0.001");
  field(formulas, "Maximum change", maxChange, "Used for formulas with circular references.");
  const syncIter = (): void => {
    maxIter.disabled = !iterative.checked;
    maxChange.disabled = !iterative.checked;
  };
  iterative.addEventListener("change", syncIter);
  syncIter();
  const autocomplete = check(formulas, "Formula autocomplete", current.formulaAutocomplete);
  const r1c1 = check(formulas, "R1C1 reference style", Boolean(current.r1c1));
  const allowLocalPython = check(
    formulas,
    "Allow local PY() formulas (requires python3)",
    current.allowLocalPython
  );

  // --- Editing
  const editing = page("Editing");
  const enter = select(ENTER_MOVES, current.enterMove);
  field(editing, "After pressing Enter, move selection", enter);

  // --- View
  const view = page("View");
  const formulaBar = check(view, "Formula Bar", current.showFormulaBar);
  const statusBar = check(view, "Status Bar", current.showStatusBar);
  const gridlines = check(view, "Gridlines", current.showGridlines);
  const zoom = num(current.defaultZoom, 50, 200, "10");
  field(view, "Default zoom, %", zoom);

  // --- Saving
  const saving = page("Saving");
  const autoSave = check(saving, "Save AutoRecover snapshot for crash recovery", current.autoSave);
  const minutes = num(current.autoSaveMinutes, 1, 60);
  field(saving, "Interval, min", minutes);
  const syncAuto = (): void => { minutes.disabled = !autoSave.checked; };
  autoSave.addEventListener("change", syncAuto);
  syncAuto();
  const folderRow = document.createElement("div");
  folderRow.className = "og-settings-folder";
  const folder = document.createElement("input");
  folder.className = "og-input";
  folder.readOnly = true;
  folder.placeholder = "Not set";
  folder.value = current.defaultFolder;
  const pick = button("Browse…", "og-btn", () => {
    opts.chooseFolder().then((dir) => { if (dir) folder.value = dir; }, (err: unknown) => { error.textContent = String(err); });
  });
  const clear = button("Clear", "og-btn", () => { folder.value = ""; });
  folderRow.append(folder, pick, clear);
  field(saving, "Default file location", folderRow, "Starting folder for Open and Save dialogs.");
  const recent = num(current.recentLimit, 0, 50);
  field(saving, "Recent files shown on File page", recent, "0 = do not remember.");
  const versions = num(current.keepVersions, 0, 200);
  field(saving, "Versions kept per file", versions, "Snapshot created on every save. 0 = disable.");

  // Navigation.
  const showPage = (idx: number): void => {
    pages.forEach((p, i) => {
      p.el.hidden = i !== idx;
      navBtns[i]?.classList.toggle("active", i === idx);
      navBtns[i]?.setAttribute("aria-selected", String(i === idx));
    });
  };
  const navBtns = pages.map((p, i) => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "og-settings-tab";
    b.setAttribute("role", "tab");
    b.textContent = p.title;
    b.addEventListener("click", () => { showPage(i); });
    nav.appendChild(b);
    return b;
  });
  showPage(0);

  const error = document.createElement("div");
  error.className = "og-field-error";
  error.setAttribute("role", "status");
  footer.appendChild(error);

  const setStatus = (msg: string, ok: boolean): void => {
    error.textContent = msg;
    error.classList.toggle("ok", ok);
  };

  const intOf = (i: HTMLInputElement): number => Number(i.value);
  const buildDraft = (): UserSettings => ({
    // Fields not on this page (tour state) are kept as they are.
    ...current,
    userName: userName.value.trim(),
    theme: theme.value as ThemeMode,
    palette: palette.value,
    fontFamily: font.value,
    fontSize: Number(fontSize.value),
    newSheetCount: intOf(sheets),
    manualCalc: calcMode.value === "manual",
    iterative: iterative.checked,
    maxIterations: intOf(maxIter),
    maxChange: Number(maxChange.value),
    formulaAutocomplete: autocomplete.checked,
    r1c1: r1c1.checked,
    allowLocalPython: allowLocalPython.checked,
    enterMove: enter.value as EnterMove,
    showFormulaBar: formulaBar.checked,
    showStatusBar: statusBar.checked,
    showGridlines: gridlines.checked,
    defaultZoom: intOf(zoom),
    autoSave: autoSave.checked,
    autoSaveMinutes: intOf(minutes),
    defaultFolder: folder.value,
    recentLimit: intOf(recent),
    keepVersions: intOf(versions),
    excelLikeMode: excelLikeMode.checked,
    keymapPreset: keymapPreset.value,
    ...(draftCustomShortcuts !== undefined ? { customShortcuts: draftCustomShortcuts } : {})
  });

  const applyDraftControls = (s: Partial<UserSettings>): void => {
    if (typeof s.userName === "string") userName.value = s.userName;
    if (s.theme) theme.value = s.theme;
    if (typeof s.palette === "string") palette.value = s.palette;
    if (typeof s.fontFamily === "string" && s.fontFamily) {
      if (!Array.from(font.options).some((o) => o.value === s.fontFamily)) {
        const opt = document.createElement("option");
        opt.value = s.fontFamily;
        opt.textContent = s.fontFamily;
        font.appendChild(opt);
      }
      font.value = s.fontFamily;
    }
    if (typeof s.fontSize === "number") fontSize.value = String(s.fontSize);
    if (typeof s.newSheetCount === "number") sheets.value = String(s.newSheetCount);
    if (typeof s.manualCalc === "boolean") calcMode.value = s.manualCalc ? "manual" : "auto";
    if (typeof s.iterative === "boolean") {
      iterative.checked = s.iterative;
      syncIter();
    }
    if (typeof s.maxIterations === "number") maxIter.value = String(s.maxIterations);
    if (typeof s.maxChange === "number") maxChange.value = String(s.maxChange);
    if (typeof s.formulaAutocomplete === "boolean") autocomplete.checked = s.formulaAutocomplete;
    if (typeof s.r1c1 === "boolean") r1c1.checked = s.r1c1;
    if (typeof s.allowLocalPython === "boolean") allowLocalPython.checked = s.allowLocalPython;
    if (s.enterMove) enter.value = s.enterMove;
    if (typeof s.showFormulaBar === "boolean") formulaBar.checked = s.showFormulaBar;
    if (typeof s.showStatusBar === "boolean") statusBar.checked = s.showStatusBar;
    if (typeof s.showGridlines === "boolean") gridlines.checked = s.showGridlines;
    if (typeof s.defaultZoom === "number") zoom.value = String(s.defaultZoom);
    if (typeof s.autoSave === "boolean") {
      autoSave.checked = s.autoSave;
      syncAuto();
    }
    if (typeof s.autoSaveMinutes === "number") minutes.value = String(s.autoSaveMinutes);
    if (typeof s.defaultFolder === "string") folder.value = s.defaultFolder;
    if (typeof s.recentLimit === "number") recent.value = String(s.recentLimit);
    if (typeof s.keepVersions === "number") versions.value = String(s.keepVersions);
    if (typeof s.excelLikeMode === "boolean") excelLikeMode.checked = s.excelLikeMode;
    if (typeof s.keymapPreset === "string" && s.keymapPreset) keymapPreset.value = s.keymapPreset;
    if (s.customShortcuts) draftCustomShortcuts = { ...s.customShortcuts };
  };

  actionsRow.append(
    button("Apply Excel-like Preset", "og-btn", () => {
      const idx = pagesIndex();
      if (opts.onApplyExcelPreset) {
        opts.onApplyExcelPreset().then(
          (saved) => {
            renderSettingsPane(host, saved, opts);
            const note = host.querySelector(".og-field-error");
            if (note) {
              note.textContent = "Excel-like preset applied";
              note.classList.add("ok");
            }
            showSaved(host, idx);
          },
          (err: unknown) => { setStatus(String(err), false); }
        );
        return;
      }
      applyDraftControls({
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
      setStatus("Excel-like preset applied to draft", true);
    }),
    button("Import Settings / Shortcuts (JSON/XML)", "og-btn", () => {
      importInput.value = "";
      importInput.click();
    }),
    button("Export Settings JSON", "og-btn", () => {
      const exportPromise = opts.onExportSettings
        ? opts.onExportSettings()
        : Promise.resolve(JSON.stringify(buildDraft(), null, 2));
      exportPromise.then(
        (jsonText) => {
          const blob = new Blob([jsonText], { type: "application/json" });
          const url = URL.createObjectURL(blob);
          try {
            const link = document.createElement("a");
            link.href = url;
            link.download = "opengrid-settings.json";
            document.body.appendChild(link);
            link.click();
            link.remove();
          } finally {
            URL.revokeObjectURL(url);
          }
          setStatus("Settings exported", true);
        },
        (err: unknown) => { setStatus(String(err), false); }
      );
    })
  );

  importInput.addEventListener("change", () => {
    const file = importInput.files?.[0];
    if (!file) return;
    const idx = pagesIndex();
    const readText = typeof file.text === "function"
      ? file.text()
      : new Promise<string>((resolve, reject) => {
          const reader = new FileReader();
          reader.onload = () => { resolve(typeof reader.result === "string" ? reader.result : ""); };
          reader.onerror = () => { reject(new Error("Failed to read file")); };
          reader.readAsText(file);
        });
    void readText.then(
      (payload) => {
        if (opts.onImportSettings) {
          return opts.onImportSettings(payload).then((saved) => {
            renderSettingsPane(host, saved, opts);
            const note = host.querySelector(".og-field-error");
            if (note) {
              note.textContent = "Settings imported";
              note.classList.add("ok");
            }
            showSaved(host, idx);
          });
        }
        const parsed = JSON.parse(payload) as Partial<UserSettings> & { shortcuts?: Record<string, string> };
        if (typeof parsed !== "object" || Array.isArray(parsed)) {
          throw new Error("Expected a JSON settings object");
        }
        applyDraftControls({
          ...parsed,
          ...(parsed.shortcuts ? { customShortcuts: parsed.shortcuts } : {})
        });
        setStatus("Settings imported into draft", true);
        return undefined;
      },
      (err: unknown) => { setStatus(String(err), false); }
    );
  });

  const submit = (): void => {
    const next = buildDraft();
    const bad = (cond: boolean, pageIdx: number, input: HTMLInputElement, msg: string): boolean => {
      if (!cond) return false;
      showPage(pageIdx);
      input.focus();
      error.textContent = msg;
      error.classList.remove("ok");
      return true;
    };
    if (
      bad(!(next.fontSize >= 6 && next.fontSize <= 72), 0, fontSize, "Font size must be between 6 and 72.") ||
      bad(!(Number.isInteger(next.newSheetCount) && next.newSheetCount >= 1 && next.newSheetCount <= 255), 0, sheets, "Sheet count must be between 1 and 255.") ||
      bad(!(Number.isInteger(next.maxIterations) && next.maxIterations >= 1 && next.maxIterations <= 32767), 1, maxIter, "Max iterations must be between 1 and 32767.") ||
      bad(!(next.maxChange > 0 && next.maxChange <= 1), 1, maxChange, "Max change must be greater than 0 and at most 1.") ||
      bad(!(Number.isInteger(next.defaultZoom) && next.defaultZoom >= 50 && next.defaultZoom <= 200), 3, zoom, "Zoom must be between 50% and 200%.") ||
      bad(!(Number.isInteger(next.autoSaveMinutes) && next.autoSaveMinutes >= 1 && next.autoSaveMinutes <= 60), 4, minutes, "AutoRecover interval must be between 1 and 60 minutes.") ||
      bad(!(Number.isInteger(next.recentLimit) && next.recentLimit >= 0 && next.recentLimit <= 50), 4, recent, "Recent files limit must be between 0 and 50.") ||
      bad(!(Number.isInteger(next.keepVersions) && next.keepVersions >= 0 && next.keepVersions <= 200), 4, versions, "Version history limit must be between 0 and 200.")
    ) {
      return;
    }
    error.textContent = "";
    opts.onSave(next).then(
      (saved) => {
        renderSettingsPane(host, saved, opts);
        const note = host.querySelector(".og-field-error");
        if (note) {
          note.textContent = "Saved";
          note.classList.add("ok");
        }
        showSaved(host, pagesIndex());
      },
      (err: unknown) => {
        error.textContent = String(err);
      }
    );
  };
  const pagesIndex = (): number => pages.findIndex((p) => !p.el.hidden);
  footer.append(
    button("Save", "og-btn og-btn-primary", submit),
    button("Discard changes", "og-btn", () => { renderSettingsPane(host, current, opts); })
  );
}

/** After re-rendering on save, stay on the section the user was editing. */
function showSaved(host: HTMLElement, idx: number): void {
  host.querySelectorAll<HTMLButtonElement>(".og-settings-tab")[idx]?.click();
}
