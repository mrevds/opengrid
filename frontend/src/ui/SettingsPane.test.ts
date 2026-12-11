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
  enterMove: "down",
  numberLocale: "en",
  tourDone: true,
  keepVersions: 30,
  showFormulaBar: true,
  showStatusBar: true,
  showGridlines: true,
  defaultZoom: 100,
  autoSave: true,
  autoSaveMinutes: 1,
  defaultFolder: "",
  recentLimit: 20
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
    open({ ...defaults, autoSave: false, autoSaveMinutes: 5 }, options(onSave, "/zz/Альфа"));
    const pages = Array.from(card().querySelectorAll<HTMLElement>(".og-settings-page"));
    expect(pages.map((p) => p.hidden)).toEqual([false, true, true, true, true]);
    page("Сохранение").click();
    expect(pages[4]?.hidden).toBe(false);
    expect(input("Интервал, мин").disabled).toBe(true);
    expect(input("Предельное число итераций").disabled).toBe(true);

    input("Имя пользователя").value = "  Альфа ";
    select("Тема").value = "system";
    select("Цвет оформления").value = "teal";
    select("Шрифт новых книг").value = "Arial";
    input("Размер шрифта").value = "10";
    input("Число листов в новой книге").value = "3";
    select("Вычисления в книге").value = "manual";
    const iter = checkbox("Включить итеративные вычисления");
    iter.checked = true;
    iter.dispatchEvent(new Event("change"));
    expect(input("Предельное число итераций").disabled).toBe(false);
    input("Предельное число итераций").value = "50";
    checkbox("Подсказывать функции при вводе формул").checked = false;
    select("После нажатия Enter переходить").value = "right";
    checkbox("Сетка").checked = false;
    input("Масштаб при запуске, %").value = "120";
    btn("Выбрать…").click();
    await flush();
    btn("Сохранить").click();
    await flush();
    expect(onSave).toHaveBeenCalledWith({
      ...defaults,
      userName: "Альфа",
      theme: "system",
      palette: "teal",
      fontFamily: "Arial",
      fontSize: 10,
      newSheetCount: 3,
      manualCalc: true,
      iterative: true,
      maxIterations: 50,
      formulaAutocomplete: false,
      enterMove: "right",
      showGridlines: false,
      defaultZoom: 120,
      autoSave: false,
      autoSaveMinutes: 5,
      defaultFolder: "/zz/Альфа"
    });
    // The form stays on the page with the saved values and the same section.
    expect(card().querySelector(".og-field-error")?.textContent).toBe("Сохранено");
    expect(input("Имя пользователя").value).toBe("Альфа");
    expect(card().querySelector(".og-settings-tab.active")?.textContent).toBe("Сохранение");
  });

  it("discards unsaved edits", () => {
    open(defaults, options(() => Promise.resolve(defaults)));
    input("Имя пользователя").value = "Бета";
    btn("Отменить изменения").click();
    expect(input("Имя пользователя").value).toBe("");
  });

  it("keeps a font that is not installed in the list", () => {
    open({ ...defaults, fontFamily: "Бета Sans" }, options(() => Promise.resolve(defaults)));
    expect(select("Шрифт новых книг").value).toBe("Бета Sans");
  });

  it("keeps the dialog open on bad input or a backend error and shows the page with the error", async () => {
    const onSave = vi.fn(() => Promise.reject(new Error("число листов должно быть от 1 до 255")));
    open(defaults, options(onSave));
    page("Вид").click();
    input("Число листов в новой книге").value = "0";
    btn("Сохранить").click();
    expect(onSave).not.toHaveBeenCalled();
    expect(card().querySelector(".og-field-error")?.textContent).toContain("от 1 до 255");
    expect(card().querySelectorAll<HTMLElement>(".og-settings-page")[0]?.hidden).toBe(false);

    input("Число листов в новой книге").value = "2";
    btn("Сохранить").click();
    await flush();
    expect(onSave).toHaveBeenCalledTimes(1);
    expect(card().querySelector(".og-field-error")?.textContent).toContain("число листов");
  });
});
