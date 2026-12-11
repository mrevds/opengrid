// File → Settings, shown in the right part of the File page.

import type { EnterMove, NumberLocale, ThemeMode, UserSettings } from "../bridge/types";
import { button } from "./InsertDialogs";

const ENTER_MOVES: readonly [EnterMove, string][] = [
  ["down", "Вниз"],
  ["right", "Вправо"],
  ["up", "Вверх"],
  ["left", "Влево"],
  ["none", "Не перемещать"]
];

const NUMBER_LOCALES: readonly [NumberLocale, string][] = [
  ["en", "1,234.56 · March"],
  ["ru", "1 234,56 · март"]
];

const THEMES: readonly [ThemeMode, string][] = [
  ["light", "Светлая"],
  ["dark", "Тёмная"],
  ["system", "Как в системе"]
];

export const PALETTES: readonly [string, string][] = [
  ["copper", "Медь"],
  ["emerald", "Изумруд"],
  ["teal", "Морская волна"],
  ["cobalt", "Кобальт"],
  ["graphite", "Графит"]
];

export interface SettingsPaneOptions {
  /** Fonts offered for the default font. */
  fonts: readonly string[];
  /** Opens a folder picker; resolves to "" when cancelled. */
  chooseFolder: () => Promise<string>;
  /** Stores the settings; rejects with a message shown under the form. */
  onSave: (s: UserSettings) => Promise<UserSettings>;
}

type Page = { title: string; el: HTMLDivElement };

/** Fills host with the settings form: section tabs (General, Formulas, Editing, View, Saving) and a save bar. */
export function renderSettingsPane(host: HTMLElement, current: UserSettings, opts: SettingsPaneOptions): void {
  host.replaceChildren();
  const heading = document.createElement("h2");
  heading.className = "og-bs-title";
  heading.textContent = "Параметры";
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
  const general = page("Общие");
  const userName = document.createElement("input");
  userName.className = "og-input";
  userName.maxLength = 64;
  userName.placeholder = "OpenGrid";
  userName.value = current.userName;
  field(general, "Имя пользователя", userName, "Пишется автором примечаний и в свойства сохраняемых .xlsx.");
  const theme = select(THEMES, current.theme);
  field(general, "Тема", theme);
  const palette = select(PALETTES, current.palette);
  field(general, "Цвет оформления", palette);
  const fontNames = opts.fonts.includes(current.fontFamily) ? opts.fonts : [current.fontFamily, ...opts.fonts];
  const font = select(fontNames.map((f) => [f, f] as const), current.fontFamily);
  field(general, "Шрифт новых книг", font);
  const fontSize = num(current.fontSize, 6, 72, "0.5");
  field(general, "Размер шрифта", fontSize);
  const sheets = num(current.newSheetCount, 1, 255);
  field(general, "Число листов в новой книге", sheets);

  // --- Formulas
  const formulas = page("Формулы");
  const calcMode = select(
    [
      ["auto", "Автоматически"],
      ["manual", "Вручную (F9)"]
    ],
    current.manualCalc ? "manual" : "auto"
  );
  field(formulas, "Вычисления в книге", calcMode);
  const iterative = check(formulas, "Включить итеративные вычисления", current.iterative);
  const maxIter = num(current.maxIterations, 1, 32767);
  field(formulas, "Предельное число итераций", maxIter);
  const maxChange = num(current.maxChange, 0, 1, "0.001");
  field(formulas, "Относительная погрешность", maxChange, "Нужны для формул с циклическими ссылками.");
  const syncIter = (): void => {
    maxIter.disabled = !iterative.checked;
    maxChange.disabled = !iterative.checked;
  };
  iterative.addEventListener("change", syncIter);
  syncIter();
  const autocomplete = check(formulas, "Подсказывать функции при вводе формул", current.formulaAutocomplete);

  // --- Editing
  const editing = page("Правка");
  const enter = select(ENTER_MOVES, current.enterMove);
  field(editing, "После нажатия Enter переходить", enter);
  const locale = select(NUMBER_LOCALES, current.numberLocale);
  field(editing, "Числа и даты", locale, "Ввод понимает оба вида: 1 234,56 и 1234.56.");

  // --- View
  const view = page("Вид");
  const formulaBar = check(view, "Строка формул", current.showFormulaBar);
  const statusBar = check(view, "Строка состояния", current.showStatusBar);
  const gridlines = check(view, "Сетка", current.showGridlines);
  const zoom = num(current.defaultZoom, 50, 200, "10");
  field(view, "Масштаб при запуске, %", zoom);

  // --- Saving
  const saving = page("Сохранение");
  const autoSave = check(saving, "Сохранять копию для восстановления после сбоя", current.autoSave);
  const minutes = num(current.autoSaveMinutes, 1, 60);
  field(saving, "Интервал, мин", minutes);
  const syncAuto = (): void => { minutes.disabled = !autoSave.checked; };
  autoSave.addEventListener("change", syncAuto);
  syncAuto();
  const folderRow = document.createElement("div");
  folderRow.className = "og-settings-folder";
  const folder = document.createElement("input");
  folder.className = "og-input";
  folder.readOnly = true;
  folder.placeholder = "Не выбрана";
  folder.value = current.defaultFolder;
  const pick = button("Выбрать…", "og-btn", () => {
    opts.chooseFolder().then((dir) => { if (dir) folder.value = dir; }, (err: unknown) => { error.textContent = String(err); });
  });
  const clear = button("Сбросить", "og-btn", () => { folder.value = ""; });
  folderRow.append(folder, pick, clear);
  field(saving, "Папка по умолчанию", folderRow, "С неё начинаются окна открытия и сохранения.");
  const recent = num(current.recentLimit, 0, 50);
  field(saving, "Последних файлов на странице «Файл»", recent, "0 — не запоминать.");
  const versions = num(current.keepVersions, 0, 200);
  field(saving, "Версий каждого файла в истории", versions, "Копия при каждом сохранении. 0 — не хранить.");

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

  const intOf = (i: HTMLInputElement): number => Number(i.value);
  const submit = (): void => {
    const next: UserSettings = {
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
      enterMove: enter.value as EnterMove,
      numberLocale: locale.value as NumberLocale,
      showFormulaBar: formulaBar.checked,
      showStatusBar: statusBar.checked,
      showGridlines: gridlines.checked,
      defaultZoom: intOf(zoom),
      autoSave: autoSave.checked,
      autoSaveMinutes: intOf(minutes),
      defaultFolder: folder.value,
      recentLimit: intOf(recent),
      keepVersions: intOf(versions)
    };
    const bad = (cond: boolean, pageIdx: number, input: HTMLInputElement, msg: string): boolean => {
      if (!cond) return false;
      showPage(pageIdx);
      input.focus();
      error.textContent = msg;
      error.classList.remove("ok");
      return true;
    };
    if (
      bad(!(next.fontSize >= 6 && next.fontSize <= 72), 0, fontSize, "Размер шрифта — от 6 до 72.") ||
      bad(!(Number.isInteger(next.newSheetCount) && next.newSheetCount >= 1 && next.newSheetCount <= 255), 0, sheets, "Число листов — от 1 до 255.") ||
      bad(!(Number.isInteger(next.maxIterations) && next.maxIterations >= 1 && next.maxIterations <= 32767), 1, maxIter, "Число итераций — от 1 до 32767.") ||
      bad(!(next.maxChange > 0 && next.maxChange <= 1), 1, maxChange, "Погрешность — больше 0 и не больше 1.") ||
      bad(!(Number.isInteger(next.defaultZoom) && next.defaultZoom >= 50 && next.defaultZoom <= 200), 3, zoom, "Масштаб — от 50 до 200%.") ||
      bad(!(Number.isInteger(next.autoSaveMinutes) && next.autoSaveMinutes >= 1 && next.autoSaveMinutes <= 60), 4, minutes, "Интервал автосохранения — от 1 до 60 минут.") ||
      bad(!(Number.isInteger(next.recentLimit) && next.recentLimit >= 0 && next.recentLimit <= 50), 4, recent, "Последних файлов — от 0 до 50.") ||
      bad(!(Number.isInteger(next.keepVersions) && next.keepVersions >= 0 && next.keepVersions <= 200), 4, versions, "Версий — от 0 до 200.")
    ) {
      return;
    }
    error.textContent = "";
    opts.onSave(next).then(
      (saved) => {
        renderSettingsPane(host, saved, opts);
        const note = host.querySelector(".og-field-error");
        if (note) {
          note.textContent = "Сохранено";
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
    button("Сохранить", "og-btn og-btn-primary", submit),
    button("Отменить изменения", "og-btn", () => { renderSettingsPane(host, current, opts); })
  );
}

/** After re-rendering on save, stay on the section the user was editing. */
function showSaved(host: HTMLElement, idx: number): void {
  host.querySelectorAll<HTMLButtonElement>(".og-settings-tab")[idx]?.click();
}
