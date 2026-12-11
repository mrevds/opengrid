// Page Layout tab helpers: margin and paper presets, page-setup dialog, print-title parsing.
import type { PageMargins, PageSetup, SubtotalField } from "../bridge/types";
import { cellToA1, colToName, parseA1 } from "../grid/coords";
import { button, modalShell } from "./InsertDialogs";

export const CM_PER_INCH = 2.54;

export const MARGIN_PRESETS: Array<{ id: string; label: string; m: PageMargins }> = [
  {
    id: "normal",
    label: "Обычные",
    m: { top: 0.75, bottom: 0.75, left: 0.7, right: 0.7, header: 0.3, footer: 0.3 }
  },
  {
    id: "wide",
    label: "Широкие",
    m: { top: 1, bottom: 1, left: 1, right: 1, header: 0.5, footer: 0.5 }
  },
  {
    id: "narrow",
    label: "Узкие",
    m: { top: 0.75, bottom: 0.75, left: 0.25, right: 0.25, header: 0.3, footer: 0.3 }
  }
];

export const PAPERS: Array<[string, string]> = [
  ["A4", "21 × 29,7 см"],
  ["A3", "29,7 × 42 см"],
  ["A5", "14,8 × 21 см"],
  ["Letter", "21,6 × 27,9 см"],
  ["Legal", "21,6 × 35,6 см"]
];

export function cm(inches: number): string {
  return (inches * CM_PER_INCH).toFixed(1).replace(".", ",");
}

export function effectiveMargins(ps: PageSetup): PageMargins {
  const m = ps.margins;
  const zero =
    m.top === 0 &&
    m.bottom === 0 &&
    m.left === 0 &&
    m.right === 0 &&
    m.header === 0 &&
    m.footer === 0;
  return zero ? (MARGIN_PRESETS[0]?.m ?? m) : m;
}

export function marginPresetOf(ps: PageSetup): string {
  const m = effectiveMargins(ps);
  const hit = MARGIN_PRESETS.find((p) => JSON.stringify(p.m) === JSON.stringify(m));
  return hit?.id ?? "custom";
}

/**
 * A page setup to edit. A sheet that was never configured prints with OpenGrid's office defaults
 * (landscape, fit to one page wide, gridlines), so the first edit starts from those, not from blank.
 */
export function editablePageSetup(ps: PageSetup): PageSetup {
  const base: PageSetup = {
    ...ps,
    margins: { ...ps.margins },
    rowBreaks: Array.isArray(ps.rowBreaks) ? [...ps.rowBreaks] : [],
    colBreaks: Array.isArray(ps.colBreaks) ? [...ps.colBreaks] : []
  };
  if (ps.custom) return base;
  return {
    ...base,
    paper: "A4",
    landscape: true,
    fitToPage: true,
    fitWidth: 1,
    fitHeight: 0,
    printGridlines: true
  };
}

/** Parses "1:2", "$1:$3" or "5" into a 0-based inclusive row span. */
export function parseRowSpan(text: string): [number, number] | null {
  const t = text.replace(/\$/g, "").trim();
  if (!t) return null;
  const m = /^(\d+)(?::(\d+))?$/.exec(t);
  if (!m) throw new Error(`Строки «${text}» не распознаны — пример: 1:2`);
  const a = Number(m[1]);
  const b = Number(m[2] ?? m[1]);
  if (a < 1 || b < 1) throw new Error("Номера строк начинаются с 1");
  return [Math.min(a, b) - 1, Math.max(a, b) - 1];
}

function colIndex(letters: string): number {
  let n = 0;
  for (const ch of letters.toUpperCase()) n = n * 26 + (ch.charCodeAt(0) - 64);
  return n - 1;
}

/** Parses "A:B", "$A:$A" or "C" into a 0-based inclusive column span. */
export function parseColSpan(text: string): [number, number] | null {
  const t = text.replace(/\$/g, "").trim();
  if (!t) return null;
  const m = /^([A-Za-z]{1,3})(?::([A-Za-z]{1,3}))?$/.exec(t);
  if (!m?.[1]) throw new Error(`Столбцы «${text}» не распознаны — пример: A:B`);
  const a = colIndex(m[1]);
  const b = colIndex(m[2] ?? m[1]);
  return [Math.min(a, b), Math.max(a, b)];
}

export function formatRowSpan(t: [number, number] | null | undefined): string {
  return t ? `$${String(t[0] + 1)}:$${String(t[1] + 1)}` : "";
}

export function formatColSpan(t: [number, number] | null | undefined): string {
  if (!t) return "";
  return `$${colToName(t[0])}:$${colToName(t[1])}`;
}

export function formatArea(ps: PageSetup): string {
  const a = ps.printArea;
  if (!a) return "";
  return `${cellToA1(a.start.r, a.start.c)}:${cellToA1(a.end.r, a.end.c)}`;
}

function parseArea(text: string): PageSetup["printArea"] {
  const t = text.replace(/\$/g, "").trim();
  if (!t) return null;
  const [s, e] = t.includes(":") ? t.split(":") : [t, t];
  const p1 = parseA1(s ?? "");
  const p2 = parseA1(e ?? "");
  if (!p1 || !p2) throw new Error(`Диапазон «${text}» не распознан — пример: A1:F40`);
  return {
    start: { r: Math.min(p1.r, p2.r), c: Math.min(p1.c, p2.c) },
    end: { r: Math.max(p1.r, p2.r), c: Math.max(p1.c, p2.c) }
  };
}

function field(label: string, input: HTMLElement, hint = ""): HTMLLabelElement {
  const l = document.createElement("label");
  l.className = "og-ps-field";
  const t = document.createElement("span");
  t.textContent = label;
  l.append(t, input);
  if (hint) {
    const h = document.createElement("small");
    h.textContent = hint;
    l.appendChild(h);
  }
  return l;
}

function input(value: string, width = "90px", type = "text"): HTMLInputElement {
  const i = document.createElement("input");
  i.type = type;
  i.className = "og-input";
  i.value = value;
  i.style.width = width;
  return i;
}

function checkbox(label: string, on: boolean): { el: HTMLLabelElement; box: HTMLInputElement } {
  const el = document.createElement("label");
  el.className = "og-fp-item";
  const box = document.createElement("input");
  box.type = "checkbox";
  box.checked = on;
  el.append(box, document.createTextNode(` ${label}`));
  return { el, box };
}

function section(title: string): HTMLDivElement {
  const d = document.createElement("div");
  d.className = "og-ps-section";
  const h = document.createElement("div");
  h.className = "og-gallery-title";
  h.textContent = title;
  d.appendChild(h);
  return d;
}

/**
 * "Параметры страницы": everything on one form (page, margins in cm, sheet: area/titles/print options).
 * `selection` is offered by the "из выделения" buttons.
 */
export function openPageSetupModal(opts: {
  setup: PageSetup;
  selection: { r1: number; c1: number; r2: number; c2: number };
  focus?: "titles";
  onApply: (ps: PageSetup) => void;
}): void {
  const ps = editablePageSetup(opts.setup);
  const { body, footer, close, backdrop } = modalShell(
    opts.focus === "titles" ? "Печатать заголовки" : "Параметры страницы"
  );
  backdrop.querySelector(".og-modal-card")?.classList.add("og-modal-pagesetup");

  // Page
  const page = section("Страница");
  const paper = document.createElement("select");
  paper.className = "og-select";
  for (const [id, size] of PAPERS) {
    const o = document.createElement("option");
    o.value = id;
    o.textContent = `${id} (${size})`;
    paper.appendChild(o);
  }
  paper.value = ps.paper || "A4";
  const orient = document.createElement("select");
  orient.className = "og-select";
  for (const [v, l] of [
    ["portrait", "Книжная"],
    ["landscape", "Альбомная"]
  ] as const) {
    const o = document.createElement("option");
    o.value = v;
    o.textContent = l;
    orient.appendChild(o);
  }
  orient.value = ps.landscape ? "landscape" : "portrait";
  const mode = document.createElement("select");
  mode.className = "og-select";
  for (const [v, l] of [
    ["scale", "Установить масштаб"],
    ["fit", "Разместить не более чем на"]
  ] as const) {
    const o = document.createElement("option");
    o.value = v;
    o.textContent = l;
    mode.appendChild(o);
  }
  mode.value = ps.fitToPage ? "fit" : "scale";
  const scale = input(String(ps.scale || 100), "60px", "number");
  scale.min = "10";
  scale.max = "400";
  const fw = input(String(ps.fitWidth), "50px", "number");
  const fh = input(String(ps.fitHeight), "50px", "number");
  const scaleRow = document.createElement("div");
  scaleRow.className = "og-ps-row";
  const syncMode = (): void => {
    scaleRow.innerHTML = "";
    if (mode.value === "fit") {
      scaleRow.append(
        mode,
        fw,
        document.createTextNode(" стр. в ширину и "),
        fh,
        document.createTextNode(" стр. в высоту (0 — авто)")
      );
    } else {
      scaleRow.append(mode, scale, document.createTextNode(" % от натуральной величины"));
    }
  };
  mode.addEventListener("change", syncMode);
  syncMode();
  const pageRow = document.createElement("div");
  pageRow.className = "og-ps-row";
  pageRow.append(field("Бумага", paper), field("Ориентация", orient));
  page.append(pageRow, scaleRow);

  // Margins in cm
  const marg = section("Поля, см");
  const m = effectiveMargins(ps);
  const mk = (v: number): HTMLInputElement => {
    const i = input(cm(v), "64px");
    i.inputMode = "decimal";
    return i;
  };
  const mi = {
    top: mk(m.top),
    bottom: mk(m.bottom),
    left: mk(m.left),
    right: mk(m.right),
    header: mk(m.header),
    footer: mk(m.footer)
  };
  const mRow1 = document.createElement("div");
  mRow1.className = "og-ps-row";
  mRow1.append(
    field("Верхнее", mi.top),
    field("Нижнее", mi.bottom),
    field("Левое", mi.left),
    field("Правое", mi.right)
  );
  const mRow2 = document.createElement("div");
  mRow2.className = "og-ps-row";
  const cH = checkbox("Центрировать по горизонтали", ps.centerH);
  const cV = checkbox("по вертикали", ps.centerV);
  mRow2.append(
    field("Верхний колонтитул", mi.header),
    field("Нижний колонтитул", mi.footer),
    cH.el,
    cV.el
  );
  marg.append(mRow1, mRow2);

  // Sheet
  const sheet = section("Лист");
  const area = input(formatArea(ps), "140px");
  area.placeholder = "весь лист";
  const rows = input(formatRowSpan(ps.titleRows), "90px");
  rows.placeholder = "$1:$1";
  const cols = input(formatColSpan(ps.titleCols), "90px");
  cols.placeholder = "$A:$A";
  const s = opts.selection;
  const fromSel = (target: HTMLInputElement, kind: "area" | "rows" | "cols"): HTMLButtonElement =>
    button("из выделения", "og-btn og-btn-sm", () => {
      if (kind === "area") target.value = `${cellToA1(s.r1, s.c1)}:${cellToA1(s.r2, s.c2)}`;
      if (kind === "rows") target.value = formatRowSpan([s.r1, s.r2]);
      if (kind === "cols") target.value = formatColSpan([s.c1, s.c2]);
    });
  const sRow1 = document.createElement("div");
  sRow1.className = "og-ps-row";
  sRow1.append(field("Область печати", area), fromSel(area, "area"));
  const sRow2 = document.createElement("div");
  sRow2.className = "og-ps-row";
  sRow2.append(
    field("Сквозные строки", rows, "повторяются сверху на каждой странице"),
    fromSel(rows, "rows"),
    field("Сквозные столбцы", cols, "повторяются слева"),
    fromSel(cols, "cols")
  );
  const grid = checkbox("Печатать сетку", ps.printGridlines);
  const heads = checkbox(
    "Печатать заголовки строк и столбцов (1, 2, 3… / A, B, C…)",
    ps.printHeadings
  );
  const sRow3 = document.createElement("div");
  sRow3.className = "og-ps-row";
  sRow3.append(grid.el, heads.el);
  sheet.append(sRow1, sRow2, sRow3);

  const err = document.createElement("div");
  err.className = "og-field-hint og-ps-error";

  if (opts.focus === "titles") {
    body.append(sheet, err);
  } else {
    body.append(page, marg, sheet, err);
  }
  setTimeout(() => {
    (opts.focus === "titles" ? rows : paper).focus();
  }, 0);

  const num = (i: HTMLInputElement, what: string): number => {
    const v = Number(i.value.replace(",", ".").trim());
    if (!Number.isFinite(v) || v < 0 || v > 25)
      throw new Error(`${what}: введите число сантиметров от 0 до 25`);
    return v / CM_PER_INCH;
  };
  const apply = (): void => {
    try {
      const out: PageSetup = { ...ps };
      if (opts.focus !== "titles") {
        out.paper = paper.value;
        out.landscape = orient.value === "landscape";
        if (mode.value === "fit") {
          out.fitToPage = true;
          out.fitWidth = Math.max(0, Math.round(Number(fw.value) || 0));
          out.fitHeight = Math.max(0, Math.round(Number(fh.value) || 0));
        } else {
          const sc = Math.round(Number(scale.value));
          if (!(sc >= 10 && sc <= 400)) throw new Error("Масштаб: от 10 до 400 %");
          out.fitToPage = false;
          out.scale = sc === 100 ? 0 : sc;
        }
        out.margins = {
          top: num(mi.top, "Верхнее поле"),
          bottom: num(mi.bottom, "Нижнее поле"),
          left: num(mi.left, "Левое поле"),
          right: num(mi.right, "Правое поле"),
          header: num(mi.header, "Верхний колонтитул"),
          footer: num(mi.footer, "Нижний колонтитул")
        };
        out.centerH = cH.box.checked;
        out.centerV = cV.box.checked;
      }
      out.printArea = parseArea(area.value);
      out.titleRows = parseRowSpan(rows.value);
      out.titleCols = parseColSpan(cols.value);
      out.printGridlines = grid.box.checked;
      out.printHeadings = heads.box.checked;
      close();
      opts.onApply(out);
    } catch (e) {
      err.textContent = e instanceof Error ? e.message : String(e);
    }
  };
  body.addEventListener("keydown", (e) => {
    if (e.key === "Enter") apply();
  });
  footer.append(button("Отмена", "og-btn", close), button("ОК", "og-btn og-btn-primary", apply));
}

/** Data → «Промежуточные итоги» dialog (Excel's Subtotal). */
export function openSubtotalModal(opts: {
  fields: SubtotalField[];
  onApply: (groupCol: number, fn: string, totalCols: number[], replace: boolean) => void;
  onRemoveAll: () => void;
}): void {
  const { body, footer, close } = modalShell("Промежуточные итоги");
  const mkSelect = (items: Array<[string, string]>): HTMLSelectElement => {
    const sel = document.createElement("select");
    sel.className = "og-select";
    for (const [v, l] of items) {
      const o = document.createElement("option");
      o.value = v;
      o.textContent = l;
      sel.appendChild(o);
    }
    return sel;
  };
  const name = (f: SubtotalField): string => f.header || `Столбец ${String(f.offset + 1)}`;
  const group = mkSelect(opts.fields.map((f) => [String(f.offset), name(f)]));
  const firstText = opts.fields.find((f) => !f.numeric);
  if (firstText) group.value = String(firstText.offset);
  const fn = mkSelect([
    ["SUM", "Сумма"],
    ["COUNT", "Количество"],
    ["AVERAGE", "Среднее"],
    ["MAX", "Максимум"],
    ["MIN", "Минимум"]
  ]);
  const checks = document.createElement("div");
  checks.className = "og-st-checks";
  const boxes: Array<[number, HTMLInputElement]> = [];
  for (const f of opts.fields) {
    const c = checkbox(name(f), f.numeric);
    boxes.push([f.offset, c.box]);
    checks.appendChild(c.el);
  }
  const replace = checkbox("Заменить текущие итоги", true);
  const hint = document.createElement("div");
  hint.className = "og-field-hint";
  hint.textContent =
    "Строки должны быть отсортированы по столбцу группировки: итог вставляется там, где значение меняется. " +
    "Слева появятся кнопки −/+ для сворачивания групп.";
  const err = document.createElement("div");
  err.className = "og-field-hint og-ps-error";
  body.append(field("При каждом изменении в:", group), field("Операция:", fn), field("Добавить итоги по:", checks), replace.el, hint, err);
  const remove = button("Убрать все", "og-btn", () => {
    close();
    opts.onRemoveAll();
  });
  remove.classList.add("og-picker-extra");
  footer.append(
    remove,
    button("Отмена", "og-btn", close),
    button("ОК", "og-btn og-btn-primary", () => {
      const cols = boxes.filter(([, b]) => b.checked).map(([o]) => o);
      if (cols.length === 0) {
        err.textContent = "Отметьте хотя бы один столбец";
        return;
      }
      close();
      opts.onApply(Number(group.value), fn.value, cols, replace.box.checked);
    })
  );
}
