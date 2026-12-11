import type { CellStyle, EvalStep, FormulaPreview, PrintOptions, SortKeyDTO, StylePatch } from "../bridge/types";
import { DEFAULT_OFFICE_FONTS, ensureSelectHasOption } from "./fonts";
import { FORMULA_CATEGORIES, getFormulaDescription } from "./FormulaCatalog";
import { getFormulaSignature, parseSignatureParams } from "./FormulaSignatures";

export type UnsavedChoice = "save" | "discard" | "cancel";

export function openUnsavedChangesModal(actionDesc: string): Promise<UnsavedChoice> {
  return new Promise((resolve) => {
    const backdrop = document.createElement("div");
    backdrop.className = "og-modal-backdrop";

    const card = document.createElement("div");
    card.className = "og-modal-card";

    const head = document.createElement("div");
    head.className = "og-modal-head";
    const titleEl = document.createElement("span");
    titleEl.textContent = "Несохранённые изменения";
    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.className = "og-btn og-btn-sm";
    closeBtn.textContent = "✕";
    head.append(titleEl, closeBtn);

    const body = document.createElement("div");
    body.className = "og-modal-body";
    const msgEl = document.createElement("p");
    msgEl.style.margin = "4px 0";
    msgEl.style.lineHeight = "1.45";
    msgEl.textContent = `В текущей книге есть несохранённые изменения. Сохранить их перед действием «${actionDesc}»?`;
    body.appendChild(msgEl);

    const footer = document.createElement("div");
    footer.className = "og-modal-footer";
    const discardBtn = document.createElement("button");
    discardBtn.type = "button";
    discardBtn.className = "og-btn og-btn-danger";
    discardBtn.textContent = "Не сохранять";
    const cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.className = "og-btn";
    cancelBtn.textContent = "Отмена";
    const saveBtn = document.createElement("button");
    saveBtn.type = "button";
    saveBtn.className = "og-btn og-btn-primary";
    saveBtn.textContent = "Сохранить";
    footer.append(discardBtn, cancelBtn, saveBtn);

    const finish = (choice: UnsavedChoice): void => {
      window.removeEventListener("keydown", onKeyDown);
      backdrop.remove();
      resolve(choice);
    };
    const onKeyDown = (e: KeyboardEvent): void => {
      if (e.key === "Escape") {
        e.preventDefault();
        finish("cancel");
      }
      // Deliberately do NOT intercept Enter globally so pressing Enter activates
      // whichever button currently holds focus (Cancel/Save), never discarding by accident.
    };

    closeBtn.addEventListener("click", () => { finish("cancel"); });
    cancelBtn.addEventListener("click", () => { finish("cancel"); });
    discardBtn.addEventListener("click", () => { finish("discard"); });
    saveBtn.addEventListener("click", () => { finish("save"); });
    backdrop.addEventListener("click", (e) => {
      if (e.target === backdrop) finish("cancel");
    });
    window.addEventListener("keydown", onKeyDown);

    card.append(head, body, footer);
    backdrop.appendChild(card);
    document.body.appendChild(backdrop);
    saveBtn.focus();
  });
}

export function openConfirmModal(opts: {
  title: string;
  message: string;
  confirmLabel?: string;
  cancelLabel?: string;
  danger?: boolean;
}): Promise<boolean> {
  return new Promise((resolve) => {
    const backdrop = document.createElement("div");
    backdrop.className = "og-modal-backdrop";

    const card = document.createElement("div");
    card.className = "og-modal-card";

    const head = document.createElement("div");
    head.className = "og-modal-head";
    const titleEl = document.createElement("span");
    titleEl.textContent = opts.title;
    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.className = "og-btn og-btn-sm";
    closeBtn.textContent = "✕";
    head.append(titleEl, closeBtn);

    const body = document.createElement("div");
    body.className = "og-modal-body";
    const msgEl = document.createElement("p");
    msgEl.style.margin = "4px 0";
    msgEl.style.lineHeight = "1.45";
    msgEl.textContent = opts.message;
    body.appendChild(msgEl);

    const footer = document.createElement("div");
    footer.className = "og-modal-footer";
    const cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.className = "og-btn";
    cancelBtn.textContent = opts.cancelLabel ?? "Отмена";
    const okBtn = document.createElement("button");
    okBtn.type = "button";
    okBtn.className = opts.danger ? "og-btn og-btn-danger" : "og-btn og-btn-primary";
    okBtn.textContent = opts.confirmLabel ?? "Продолжить";
    footer.append(cancelBtn, okBtn);

    const finish = (accepted: boolean): void => {
      window.removeEventListener("keydown", onKeyDown);
      backdrop.remove();
      resolve(accepted);
    };
    const onKeyDown = (e: KeyboardEvent): void => {
      if (e.key === "Escape") {
        e.preventDefault();
        finish(false);
      }
    };

    closeBtn.addEventListener("click", () => { finish(false); });
    cancelBtn.addEventListener("click", () => { finish(false); });
    okBtn.addEventListener("click", () => { finish(true); });
    backdrop.addEventListener("click", (e) => {
      if (e.target === backdrop) finish(false);
    });
    window.addEventListener("keydown", onKeyDown);

    card.append(head, body, footer);
    backdrop.appendChild(card);
    document.body.appendChild(backdrop);
    cancelBtn.focus();
  });
}

export function openInputModal(opts: {
  title: string;
  label: string;
  initialValue?: string;
  placeholder?: string;
  checkboxLabel?: string;
  checkboxInitial?: boolean;
  confirmLabel?: string;
  onConfirm: (value: string, checked: boolean) => void;
}): void {
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";

  const card = document.createElement("div");
  card.className = "og-modal-card";

  const head = document.createElement("div");
  head.className = "og-modal-head";
  const titleEl = document.createElement("span");
  titleEl.textContent = opts.title;
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "og-btn og-btn-sm";
  closeBtn.textContent = "✕";
  head.append(titleEl, closeBtn);

  const body = document.createElement("div");
  body.className = "og-modal-body";
  const lbl = document.createElement("label");
  lbl.className = "og-field-label";
  lbl.textContent = opts.label;
  const input = document.createElement("input");
  input.className = "og-input";
  input.value = opts.initialValue ?? "";
  input.placeholder = opts.placeholder ?? "";
  body.append(lbl, input);

  let cb: HTMLInputElement | null = null;
  if (opts.checkboxLabel) {
    const cbLbl = document.createElement("label");
    cbLbl.className = "og-fp-item";
    cb = document.createElement("input");
    cb.type = "checkbox";
    cb.checked = Boolean(opts.checkboxInitial);
    cbLbl.append(cb, document.createTextNode(` ${opts.checkboxLabel}`));
    body.appendChild(cbLbl);
  }

  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "og-btn";
  cancelBtn.textContent = "Отмена";
  const okBtn = document.createElement("button");
  okBtn.type = "button";
  okBtn.className = "og-btn og-btn-primary";
  okBtn.textContent = opts.confirmLabel ?? "ОК";
  footer.append(cancelBtn, okBtn);

  const close = (): void => { backdrop.remove(); };
  const submit = (): void => {
    const val = input.value;
    const checked = cb?.checked ?? false;
    close();
    opts.onConfirm(val, checked);
  };

  closeBtn.addEventListener("click", close);
  cancelBtn.addEventListener("click", close);
  okBtn.addEventListener("click", submit);
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });
  input.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      submit();
    } else if (e.key === "Escape") {
      e.preventDefault();
      close();
    }
  });

  card.append(head, body, footer);
  backdrop.appendChild(card);
  document.body.appendChild(backdrop);
  input.focus();
  input.select();
}

export function openFormatCellsModal(
  current: CellStyle,
  onApply: (patch: StylePatch, borderMode: string | null) => void,
  fontFamilies: readonly string[] = DEFAULT_OFFICE_FONTS
): void {
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";

  const card = document.createElement("div");
  card.className = "og-modal-card og-modal-wide";

  const head = document.createElement("div");
  head.className = "og-modal-head";
  const titleEl = document.createElement("span");
  titleEl.textContent = "Формат ячеек";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "og-btn og-btn-sm";
  closeBtn.textContent = "✕";
  head.append(titleEl, closeBtn);

  const body = document.createElement("div");
  body.className = "og-modal-body og-fmt-grid";

  // Number Format
  const nfIn = document.createElement("input");
  nfIn.className = "og-input";
  nfIn.value = current.numFmt || "General";
  const nfPreset = document.createElement("select");
  nfPreset.className = "og-select";
  const presets: Array<[string, string]> = [
    ["General", "Общий"],
    ["#,##0.00", "Числовой (1 234,56)"],
    ["#,##0.00;[Red](#,##0.00);\"-\"", "Бухгалтерский (красные отрицательные)"],
    ["#,##0.00 ₽", "Денежный ₽"],
    ["$#,##0.00", "Денежный $"],
    ["0.00%", "Процентный %"],
    ["0.00E+00", "Экспоненциальный"],
    ["dd.mm.yyyy", "Дата (ДД.ММ.ГГГГ)"],
    ["[h]:mm:ss", "Длительность ([ч]:мм:сс)"]
  ];
  for (const [code, label] of presets) {
    const o = document.createElement("option");
    o.value = code;
    o.textContent = label;
    if (code === nfIn.value) o.selected = true;
    nfPreset.appendChild(o);
  }
  nfPreset.addEventListener("change", () => { nfIn.value = nfPreset.value; });

  // Alignment
  const hSel = document.createElement("select");
  hSel.className = "og-select";
  for (const [v, l] of [["0", "По умолчанию"], ["1", "По левому краю"], ["2", "По центру"], ["3", "По правому краю"]] as Array<[string, string]>) {
    const o = document.createElement("option");
    o.value = v;
    o.textContent = l;
    if (Number(v) === (current.align?.h ?? 0)) o.selected = true;
    hSel.appendChild(o);
  }
  const vSel = document.createElement("select");
  vSel.className = "og-select";
  for (const [v, l] of [["1", "По верхнему краю"], ["0", "По середине"], ["2", "По нижнему краю"]] as Array<[string, string]>) {
    const o = document.createElement("option");
    o.value = v;
    o.textContent = l;
    if (Number(v) === (current.align?.v ?? 0)) o.selected = true;
    vSel.appendChild(o);
  }
  const rotIn = document.createElement("input");
  rotIn.type = "number";
  rotIn.min = "-90";
  rotIn.max = "90";
  rotIn.className = "og-input";
  rotIn.value = String(current.align?.rot ?? 0);

  const indIn = document.createElement("input");
  indIn.type = "number";
  indIn.min = "0";
  indIn.max = "10";
  indIn.className = "og-input";
  indIn.value = String(current.align?.indent ?? 0);

  const wrapCb = document.createElement("input");
  wrapCb.type = "checkbox";
  wrapCb.checked = Boolean(current.align?.wrap);
  const wrapLbl = document.createElement("label");
  wrapLbl.className = "og-fp-item";
  wrapLbl.append(wrapCb, document.createTextNode(" Переносить текст по словам"));

  // Font & Colors & Borders
  const famSel = document.createElement("select");
  famSel.className = "og-select";
  const activeFam = current.font?.family || "Calibri";
  for (const f of fontFamilies) {
    const o = document.createElement("option");
    o.value = f;
    o.textContent = f;
    famSel.appendChild(o);
  }
  ensureSelectHasOption(famSel, activeFam);
  famSel.value = activeFam;
  const sizeIn = document.createElement("input");
  sizeIn.type = "number";
  sizeIn.min = "8";
  sizeIn.max = "72";
  sizeIn.className = "og-input";
  sizeIn.value = String(current.font?.size || 11);

  const bCb = document.createElement("input");
  bCb.type = "checkbox";
  bCb.checked = Boolean(current.font?.bold);
  const iCb = document.createElement("input");
  iCb.type = "checkbox";
  iCb.checked = Boolean(current.font?.italic);
  const uSel = document.createElement("select");
  uSel.className = "og-select";
  const curU = current.font?.underlineStyle || (current.font?.underline ? "single" : "");
  for (const [val, lbl] of [
    ["", "Нет"],
    ["single", "Одинарное"],
    ["double", "Двойное"],
    ["singleAccounting", "Бухгалтерское одинарное"],
    ["doubleAccounting", "Бухгалтерское двойное"]
  ] as const) {
    const o = document.createElement("option");
    o.value = val;
    o.textContent = lbl;
    if (val === curU) o.selected = true;
    uSel.appendChild(o);
  }
  const sCb = document.createElement("input");
  sCb.type = "checkbox";
  sCb.checked = Boolean(current.font?.strikethrough);

  const styleChecks = document.createElement("div");
  styleChecks.className = "og-rb-row";
  for (const [el, txt] of [[bCb, "Жирный"], [iCb, "Курсив"], [sCb, "Зачёрк."]] as Array<[HTMLInputElement, string]>) {
    const l = document.createElement("label");
    l.className = "og-fp-item";
    l.append(el, document.createTextNode(` ${txt}`));
    styleChecks.appendChild(l);
  }

  const borderSel = document.createElement("select");
  borderSel.className = "og-select";
  for (const [m, l] of [
    ["", "(без изменений)"],
    ["all", "Все границы"],
    ["outer", "Внешние границы"],
    ["outer_thick", "Толстые внешние границы"],
    ["bottom", "Нижняя граница"],
    ["bottom_double", "Нижняя двойная граница"],
    ["dashed", "Пунктирные границы"],
    ["none", "Убрать границы"]
  ] as Array<[string, string]>) {
    const o = document.createElement("option");
    o.value = m;
    o.textContent = l;
    borderSel.appendChild(o);
  }

  const mkRow = (label: string, el: HTMLElement): HTMLDivElement => {
    const d = document.createElement("div");
    const l = document.createElement("label");
    l.className = "og-field-label";
    l.textContent = label;
    d.append(l, el);
    return d;
  };

  body.append(
    mkRow("Категория числового формата:", nfPreset),
    mkRow("Пользовательский код формата:", nfIn),
    mkRow("Шрифт:", famSel),
    mkRow("Размер шрифта (pt):", sizeIn),
    styleChecks,
    mkRow("Подчёркивание:", uSel),
    mkRow("По горизонтали:", hSel),
    mkRow("По вертикали:", vSel),
    mkRow("Поворот текста (-90..90°):", rotIn),
    mkRow("Отступ (0..10):", indIn),
    wrapLbl,
    mkRow("Границы диапазона:", borderSel)
  );

  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "og-btn";
  cancelBtn.textContent = "Отмена";
  const okBtn = document.createElement("button");
  okBtn.type = "button";
  okBtn.className = "og-btn og-btn-primary";
  okBtn.textContent = "Применить";
  footer.append(cancelBtn, okBtn);

  const close = (): void => { backdrop.remove(); };
  closeBtn.addEventListener("click", close);
  cancelBtn.addEventListener("click", close);
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });
  okBtn.addEventListener("click", () => {
    const patch: StylePatch = {
      numFmt: nfIn.value,
      fontFamily: famSel.value,
      fontSize: Number(sizeIn.value) || 11,
      bold: bCb.checked,
      italic: iCb.checked,
      underline: uSel.value !== "",
      underlineStyle: uSel.value as "" | "single" | "double" | "singleAccounting" | "doubleAccounting",
      strikethrough: sCb.checked,
      hAlign: Number(hSel.value),
      vAlign: Number(vSel.value),
      rotation: Number(rotIn.value) || 0,
      indent: Math.max(0, Math.min(10, Number(indIn.value) || 0)),
      wrapText: wrapCb.checked
    };
    const bMode = borderSel.value || null;
    close();
    onApply(patch, bMode);
  });

  card.append(head, body, footer);
  backdrop.appendChild(card);
  document.body.appendChild(backdrop);
}

export function openMultiSortModal(
  headers: string[],
  startCol: number,
  onSort: (keys: SortKeyDTO[], hasHeader: boolean) => void
): void {
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";

  const card = document.createElement("div");
  card.className = "og-modal-card";

  const head = document.createElement("div");
  head.className = "og-modal-head";
  const titleEl = document.createElement("span");
  titleEl.textContent = "Настраиваемая сортировка";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "og-btn og-btn-sm";
  closeBtn.textContent = "✕";
  head.append(titleEl, closeBtn);

  const body = document.createElement("div");
  body.className = "og-modal-body";

  const hdrCb = document.createElement("input");
  hdrCb.type = "checkbox";
  hdrCb.checked = true;
  const hdrLbl = document.createElement("label");
  hdrLbl.className = "og-fp-item";
  hdrLbl.append(hdrCb, document.createTextNode(" Первая строка — заголовки столбцов"));
  body.appendChild(hdrLbl);

  const levelsWrap = document.createElement("div");
  levelsWrap.className = "og-rb-col";
  body.appendChild(levelsWrap);

  const rows: Array<{ colSel: HTMLSelectElement; dirSel: HTMLSelectElement }> = [];
  const addLevel = (defaultIdx: number): void => {
    const row = document.createElement("div");
    row.className = "og-rb-row";
    const colSel = document.createElement("select");
    colSel.className = "og-select";
    headers.forEach((h, i) => {
      const o = document.createElement("option");
      o.value = String(startCol + i);
      o.textContent = h;
      if (i === defaultIdx) o.selected = true;
      colSel.appendChild(o);
    });
    const dirSel = document.createElement("select");
    dirSel.className = "og-select";
    for (const [val, lbl] of [["asc", "По возрастанию (А→Я)"], ["desc", "По убыванию (Я→А)"]] as Array<[string, string]>) {
      const o = document.createElement("option");
      o.value = val;
      o.textContent = lbl;
      dirSel.appendChild(o);
    }
    row.append(colSel, dirSel);
    levelsWrap.appendChild(row);
    rows.push({ colSel, dirSel });
  };

  addLevel(0);
  if (headers.length > 1) addLevel(1);

  const addLvlBtn = document.createElement("button");
  addLvlBtn.type = "button";
  addLvlBtn.className = "og-btn";
  addLvlBtn.textContent = "+ Добавить уровень сортировки";
  addLvlBtn.addEventListener("click", () => { addLevel(Math.min(rows.length, headers.length - 1)); });
  body.appendChild(addLvlBtn);

  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "og-btn";
  cancelBtn.textContent = "Отмена";
  const okBtn = document.createElement("button");
  okBtn.type = "button";
  okBtn.className = "og-btn og-btn-primary";
  okBtn.textContent = "Сортировать";
  footer.append(cancelBtn, okBtn);

  const close = (): void => { backdrop.remove(); };
  closeBtn.addEventListener("click", close);
  cancelBtn.addEventListener("click", close);
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });
  okBtn.addEventListener("click", () => {
    const keys: SortKeyDTO[] = rows.map((r) => ({
      col: Number(r.colSel.value),
      desc: r.dirSel.value === "desc"
    }));
    const hasHdr = hdrCb.checked;
    close();
    onSort(keys, hasHdr);
  });

  card.append(head, body, footer);
  backdrop.appendChild(card);
  document.body.appendChild(backdrop);
}

export function openSparklineModal(
  defaultRange: string,
  defaultTarget: string,
  onConfirm: (rangeA1: string, targetA1: string) => void
): void {
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";

  const card = document.createElement("div");
  card.className = "og-modal-card";

  const head = document.createElement("div");
  head.className = "og-modal-head";
  const titleEl = document.createElement("span");
  titleEl.textContent = "Создание спарклайна (мини-графика)";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "og-btn og-btn-sm";
  closeBtn.textContent = "✕";
  head.append(titleEl, closeBtn);

  const body = document.createElement("div");
  body.className = "og-modal-body";

  const lbl1 = document.createElement("label");
  lbl1.className = "og-field-label";
  lbl1.textContent = "Диапазон числовых данных (например, B2:E2):";
  const rangeIn = document.createElement("input");
  rangeIn.className = "og-input";
  rangeIn.value = defaultRange;

  const lbl2 = document.createElement("label");
  lbl2.className = "og-field-label";
  lbl2.textContent = "Ячейка размещения мини-графика (например, F2):";
  const targetIn = document.createElement("input");
  targetIn.className = "og-input";
  targetIn.value = defaultTarget;

  body.append(lbl1, rangeIn, lbl2, targetIn);

  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "og-btn";
  cancelBtn.textContent = "Отмена";
  const okBtn = document.createElement("button");
  okBtn.type = "button";
  okBtn.className = "og-btn og-btn-primary";
  okBtn.textContent = "Вставить";
  footer.append(cancelBtn, okBtn);

  const close = (): void => { backdrop.remove(); };
  const submit = (): void => {
    const rStr = rangeIn.value.trim();
    const tStr = targetIn.value.trim();
    close();
    onConfirm(rStr, tStr);
  };

  closeBtn.addEventListener("click", close);
  cancelBtn.addEventListener("click", close);
  okBtn.addEventListener("click", submit);
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });

  card.append(head, body, footer);
  backdrop.appendChild(card);
  document.body.appendChild(backdrop);
  rangeIn.focus();
  rangeIn.select();
}

const PRINT_PAPERS: Array<[string, string]> = [
  ["A4", "A4 · 21 × 29,7 см"],
  ["A3", "A3 · 29,7 × 42 см"],
  ["A5", "A5 · 14,8 × 21 см"],
  ["Letter", "Letter · 21,6 × 27,9 см"],
  ["Legal", "Legal · 21,6 × 35,6 см"]
];
const PRINT_MARGINS: Array<[string, string]> = [
  ["normal", "Обычные"],
  ["narrow", "Узкие"],
  ["wide", "Широкие"]
];
const PRINT_FIT: Array<[NonNullable<PrintOptions["fitMode"]>, string]> = [
  ["width", "Все столбцы на одной странице"],
  ["page", "Весь лист на одной странице"],
  ["none", "Реальный размер"]
];
const PREVIEW_ZOOMS: Array<[string, string]> = [
  ["fit", "По ширине окна"],
  ["0.5", "50%"],
  ["0.75", "75%"],
  ["1", "100%"],
  ["1.5", "150%"]
];

/** Print preview: settings on the left, the sheet laid out on real paper pages on the right. */
export function openPrintPreviewModal(opts: {
  initialOptions: PrintOptions;
  renderHTML: (printOpts: PrintOptions) => Promise<string>;
}): void {
  const cur: PrintOptions = { ...opts.initialOptions };
  if (!cur.fitMode) cur.fitMode = cur.fitToPageWidth ? "width" : "none";

  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";
  const card = document.createElement("div");
  card.className = "og-modal-card og-print-dialog";
  card.setAttribute("role", "dialog");
  card.setAttribute("aria-label", "Печать");

  // ---- Left: settings ----
  const side = document.createElement("aside");
  side.className = "og-print-side";
  const title = document.createElement("div");
  title.className = "og-print-title";
  title.textContent = "Печать";
  const printBtn = document.createElement("button");
  printBtn.type = "button";
  printBtn.className = "og-btn og-btn-primary og-print-go";
  printBtn.textContent = "Печать…";
  const pagesInfo = document.createElement("div");
  pagesInfo.className = "og-print-pages-info";
  pagesInfo.textContent = "Подготовка…";
  side.append(title, printBtn, pagesInfo);

  const section = (label: string, control: HTMLElement): void => {
    const box = document.createElement("div");
    box.className = "og-print-field";
    const l = document.createElement("div");
    l.className = "og-print-label";
    l.textContent = label;
    box.append(l, control);
    side.appendChild(box);
  };
  const select = (items: Array<[string, string]>, value: string, onChange: (v: string) => void): HTMLSelectElement => {
    const el = document.createElement("select");
    el.className = "og-select og-print-select";
    for (const [v, text] of items) el.add(new Option(text, v, false, v === value));
    el.addEventListener("change", () => { onChange(el.value); });
    return el;
  };
  const check = (label: string, initial: boolean, onChange: (v: boolean) => void): HTMLLabelElement => {
    const lbl = document.createElement("label");
    lbl.className = "og-print-check";
    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.checked = initial;
    cb.addEventListener("change", () => { onChange(cb.checked); });
    lbl.append(cb, document.createTextNode(label));
    return lbl;
  };

  // Orientation as two paper-shaped toggle buttons.
  const orient = document.createElement("div");
  orient.className = "og-print-orient";
  const orientBtns: HTMLButtonElement[] = [];
  for (const [landscape, text] of [[false, "Книжная"], [true, "Альбомная"]] as Array<[boolean, string]>) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "og-print-orient-btn" + (landscape ? " is-landscape" : "");
    const icon = document.createElement("span");
    icon.className = "og-print-orient-icon";
    b.append(icon, document.createTextNode(text));
    b.addEventListener("click", () => {
      cur.landscape = landscape;
      syncOrient();
      reload();
    });
    orientBtns.push(b);
    orient.appendChild(b);
  }
  const syncOrient = (): void => {
    orientBtns.forEach((b, i) => { b.classList.toggle("active", (i === 1) === cur.landscape); });
  };
  syncOrient();
  section("Ориентация", orient);

  const paperItems = PRINT_PAPERS.some(([v]) => v === cur.paper) ? PRINT_PAPERS : [["", "Как в настройках листа"] as [string, string], ...PRINT_PAPERS];
  section("Размер бумаги", select(paperItems, cur.paper ?? "", (v) => { cur.paper = v; reload(); }));
  const marginItems = PRINT_MARGINS.some(([v]) => v === cur.margins) ? PRINT_MARGINS : [["", "Как в настройках листа"] as [string, string], ...PRINT_MARGINS];
  section("Поля", select(marginItems, cur.margins ?? "", (v) => { cur.margins = v; reload(); }));
  section("Масштаб", select(PRINT_FIT, cur.fitMode, (v) => {
    cur.fitMode = v as PrintOptions["fitMode"];
    cur.fitToPageWidth = v !== "none";
    reload();
  }));

  const checks = document.createElement("div");
  checks.className = "og-print-checks";
  checks.append(
    check("Линии сетки", cur.showGridlines, (v) => { cur.showGridlines = v; reload(); }),
    check("Шапка таблицы на каждой странице", cur.repeatHeaderRow, (v) => { cur.repeatHeaderRow = v; reload(); })
  );
  section("Вид", checks);
  const oneC = document.createElement("div");
  oneC.className = "og-print-checks";
  oneC.append(
    check("«Итого по странице»", Boolean(cur.pageSubtotals), (v) => { cur.pageSubtotals = v; reload(); }),
    check("«Лист N из M» внизу", Boolean(cur.oneCPageNumbers), (v) => { cur.oneCPageNumbers = v; reload(); })
  );
  section("Как в 1С", oneC);

  const spacer = document.createElement("div");
  spacer.className = "og-print-spacer";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "og-btn";
  closeBtn.textContent = "Закрыть";
  side.append(spacer, closeBtn);

  // ---- Right: paper preview ----
  const main = document.createElement("div");
  main.className = "og-print-main";
  const bar = document.createElement("div");
  bar.className = "og-print-bar";
  const pageLabel = document.createElement("span");
  pageLabel.className = "og-print-page-label";
  const zoomSel = select(PREVIEW_ZOOMS, "fit", () => { applyZoom(); });
  zoomSel.classList.add("og-print-zoom");
  zoomSel.title = "Масштаб просмотра";
  bar.append(pageLabel, zoomSel);
  const iframe = document.createElement("iframe");
  iframe.className = "og-print-frame";
  iframe.title = "Предпросмотр печати";
  main.append(bar, iframe);

  const pagesOf = (): HTMLElement[] => {
    const doc = iframe.contentDocument;
    return doc ? Array.from(doc.querySelectorAll<HTMLElement>(".og-page")) : [];
  };
  const pagesWord = (n: number): string => {
    const m10 = n % 10, m100 = n % 100;
    if (m10 === 1 && m100 !== 11) return "страница";
    if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return "страницы";
    return "страниц";
  };
  const updatePageLabel = (): void => {
    const pages = pagesOf();
    const win = iframe.contentWindow;
    if (pages.length === 0 || !win) {
      pageLabel.textContent = "";
      return;
    }
    const zoom = Number(iframe.contentDocument?.documentElement.style.zoom || "1") || 1;
    const mid = win.scrollY / zoom + win.innerHeight / zoom / 3;
    let idx = 0;
    pages.forEach((p, i) => { if (p.offsetTop <= mid) idx = i; });
    pageLabel.textContent = `Страница ${String(idx + 1)} из ${String(pages.length)}`;
  };
  const applyZoom = (): void => {
    const doc = iframe.contentDocument;
    const first = pagesOf()[0];
    if (!doc || !first) return;
    let z = Number(zoomSel.value);
    if (zoomSel.value === "fit") z = Math.min(1, Math.max(0.2, (iframe.clientWidth - 64) / first.offsetWidth));
    doc.documentElement.style.zoom = String(z);
    updatePageLabel();
  };

  let seq = 0;
  let timer = 0;
  const reload = (): void => {
    window.clearTimeout(timer);
    timer = window.setTimeout(() => {
      const my = ++seq;
      pagesInfo.textContent = "Подготовка…";
      void opts.renderHTML({ ...cur }).then((html) => {
        if (my === seq) iframe.srcdoc = html;
      });
    }, 60);
  };
  iframe.addEventListener("load", () => {
    const n = pagesOf().length;
    pagesInfo.textContent = n > 0 ? `${String(n)} ${pagesWord(n)} бумаги` : "";
    applyZoom();
    iframe.contentWindow?.addEventListener("scroll", updatePageLabel, { passive: true });
  });
  const onResize = (): void => { if (zoomSel.value === "fit") applyZoom(); };

  const close = (): void => {
    window.clearTimeout(timer);
    window.removeEventListener("keydown", onKeyDown);
    window.removeEventListener("resize", onResize);
    backdrop.remove();
  };
  const onKeyDown = (e: KeyboardEvent): void => {
    if (e.key === "Escape") {
      e.preventDefault();
      close();
    } else if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "p") {
      e.preventDefault();
      printBtn.click();
    }
  };
  closeBtn.addEventListener("click", close);
  printBtn.addEventListener("click", () => {
    iframe.contentWindow?.focus();
    iframe.contentWindow?.print();
  });
  backdrop.addEventListener("click", (e) => { if (e.target === backdrop) close(); });
  window.addEventListener("keydown", onKeyDown);
  window.addEventListener("resize", onResize);

  card.append(side, main);
  backdrop.appendChild(card);
  document.body.appendChild(backdrop);
  reload();
  printBtn.focus();
}

export interface InsertFunctionOptions {
  functionNames: readonly string[];
  onPreview?: (formula: string) => Promise<FormulaPreview>;
  onSelectTemplate: (fnName: string) => void;
  onCommitFormula?: (formula: string) => void;
}

export function openInsertFunctionModal(opts: InsertFunctionOptions): void {
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";

  const card = document.createElement("div");
  card.className = "og-modal-card og-modal-wide";

  const head = document.createElement("div");
  head.className = "og-modal-head";
  const titleEl = document.createElement("span");
  titleEl.textContent = "Мастер функций (fx)";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "og-btn og-btn-sm";
  closeBtn.textContent = "✕";
  head.append(titleEl, closeBtn);

  const body = document.createElement("div");
  body.className = "og-modal-body";

  const filterRow = document.createElement("div");
  filterRow.className = "og-fn-filter-row";

  const search = document.createElement("input");
  search.className = "og-input";
  search.placeholder = "Поиск по имени или описанию (например: НДС, СУММ, облигация, поиск)...";

  const catSel = document.createElement("select");
  catSel.className = "og-input og-fn-cat-select";
  const allOpt = document.createElement("option");
  allOpt.value = "all";
  allOpt.textContent = "Все категории";
  catSel.appendChild(allOpt);
  for (const cat of FORMULA_CATEGORIES) {
    const o = document.createElement("option");
    o.value = cat.id;
    o.textContent = cat.label;
    catSel.appendChild(o);
  }
  filterRow.append(search, catSel);

  const list = document.createElement("div");
  list.className = "og-fn-list";

  const sigPreview = document.createElement("div");
  sigPreview.className = "og-fn-sig";

  const descPreview = document.createElement("div");
  descPreview.className = "og-fn-desc";

  const argsBox = document.createElement("div");
  argsBox.className = "og-fn-wizard-args";

  const resultPreview = document.createElement("div");
  resultPreview.className = "og-fn-preview";

  // Build searchable catalog combining FORMULA_CATEGORIES and backend registry names.
  interface SearchItem {
    name: string;
    ruName?: string;
    desc: string;
    catId: string;
  }
  const byName = new Map<string, SearchItem>();
  for (const cat of FORMULA_CATEGORIES) {
    for (const item of cat.items) {
      byName.set(item.name.toUpperCase(), {
        name: item.name,
        ruName: item.ruName,
        desc: item.desc,
        catId: cat.id
      });
    }
  }
  for (const raw of opts.functionNames) {
    const key = raw.toUpperCase();
    if (!byName.has(key)) {
      byName.set(key, {
        name: raw,
        desc: getFormulaDescription(raw),
        catId: "other_ru"
      });
    }
  }
  const allItems = Array.from(byName.values()).sort((a, b) => a.name.localeCompare(b.name));

  let filtered: SearchItem[] = allItems;
  let selectedIdx = 0;
  let activeFnName = "";
  let argInputs: HTMLInputElement[] = [];
  let previewTimer: number | null = null;
  let previewSeq = 0;

  const close = (): void => {
    if (previewTimer !== null) window.clearTimeout(previewTimer);
    window.removeEventListener("keydown", onKeyDown);
    backdrop.remove();
  };

  const buildCurrentFormula = (): string | null => {
    if (!activeFnName) return null;
    const rawVals = argInputs.map((inp) => inp.value.trim());
    let lastNonEmpty = -1;
    for (let i = rawVals.length - 1; i >= 0; i--) {
      if (rawVals[i]) {
        lastNonEmpty = i;
        break;
      }
    }
    if (lastNonEmpty < 0) return null;
    return `=${activeFnName}(${rawVals.slice(0, lastNonEmpty + 1).join(", ")})`;
  };

  const schedulePreview = (): void => {
    if (!opts.onPreview) {
      resultPreview.textContent = "";
      return;
    }
    const formula = buildCurrentFormula();
    if (!formula) {
      resultPreview.className = "og-fn-preview";
      resultPreview.textContent = "Введите аргументы для предпросмотра результата (или нажмите «Вставить» для ввода в строке формул).";
      return;
    }
    if (previewTimer !== null) window.clearTimeout(previewTimer);
    const seq = ++previewSeq;
    const previewFn = opts.onPreview;
    previewTimer = window.setTimeout(() => {
      void previewFn(formula).then((res) => {
        if (seq !== previewSeq) return;
        resultPreview.className = `og-fn-preview${res.isError ? " error" : ""}`;
        resultPreview.textContent = res.isError
          ? `Результат: ${res.errorMsg || res.value || "Ошибка"}`
          : `Результат (${formula}): ${res.value}`;
      });
    }, 120);
  };

  const renderArgFields = (item: SearchItem | undefined): void => {
    argsBox.innerHTML = "";
    argInputs = [];
    activeFnName = item?.name ?? "";
    if (!item) {
      sigPreview.textContent = "Функции не найдены";
      descPreview.textContent = "";
      resultPreview.textContent = "";
      return;
    }
    const sig = getFormulaSignature(item.name);
    sigPreview.textContent = item.ruName ? `${sig}   [${item.ruName}]` : sig;
    descPreview.textContent = item.desc || "Встроенная функция таблицы.";

    const params = parseSignatureParams(sig);
    for (const param of params.slice(0, 6)) {
      const row = document.createElement("div");
      row.className = "og-fn-arg-row";
      const lbl = document.createElement("label");
      lbl.className = "og-fn-arg-label";
      lbl.textContent = param;
      const inp = document.createElement("input");
      inp.className = "og-input";
      inp.placeholder = param.startsWith("[") ? "необязательно" : "значение или диапазон (напр. A1:A10)";
      inp.addEventListener("input", schedulePreview);
      row.append(lbl, inp);
      argsBox.appendChild(row);
      argInputs.push(inp);
    }
    schedulePreview();
  };

  const commit = (): void => {
    const chosen = filtered[selectedIdx];
    if (!chosen) return;
    const built = buildCurrentFormula();
    close();
    if (built && opts.onCommitFormula) {
      opts.onCommitFormula(built);
    } else {
      opts.onSelectTemplate(chosen.name);
    }
  };

  const renderList = (): void => {
    const q = search.value.trim().toLowerCase();
    const cat = catSel.value;
    filtered = allItems.filter((it) => {
      if (cat !== "all" && it.catId !== cat) return false;
      if (!q) return true;
      return (
        it.name.toLowerCase().includes(q) ||
        (it.ruName?.toLowerCase().includes(q) ?? false) ||
        it.desc.toLowerCase().includes(q)
      );
    });
    if (selectedIdx >= filtered.length) selectedIdx = 0;
    list.innerHTML = "";
    const visible = filtered.slice(0, 120);
    for (let i = 0; i < visible.length; i++) {
      const it = visible[i];
      if (!it) continue;
      const row = document.createElement("button");
      row.type = "button";
      row.className = `og-fn-item${i === selectedIdx ? " active" : ""}`;
      const nameSpan = document.createElement("strong");
      nameSpan.textContent = it.ruName ? `${it.name} (${it.ruName})` : it.name;
      const sigSpan = document.createElement("span");
      sigSpan.className = "og-fn-item-sig";
      sigSpan.textContent = it.desc || getFormulaSignature(it.name);
      row.append(nameSpan, sigSpan);
      row.addEventListener("click", () => {
        selectedIdx = i;
        renderList();
      });
      row.addEventListener("dblclick", () => {
        selectedIdx = i;
        activeFnName = it.name;
        commit();
      });
      list.appendChild(row);
    }
    renderArgFields(visible[selectedIdx]);
  };

  search.addEventListener("input", () => {
    selectedIdx = 0;
    renderList();
  });
  catSel.addEventListener("change", () => {
    selectedIdx = 0;
    renderList();
  });
  search.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      if (selectedIdx + 1 < Math.min(filtered.length, 120)) {
        selectedIdx++;
        renderList();
      }
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      if (selectedIdx > 0) {
        selectedIdx--;
        renderList();
      }
    } else if (e.key === "Enter") {
      e.preventDefault();
      commit();
    }
  });

  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "og-btn";
  cancelBtn.textContent = "Отмена";
  const okBtn = document.createElement("button");
  okBtn.type = "button";
  okBtn.className = "og-btn og-btn-primary";
  okBtn.textContent = "Вставить";
  footer.append(cancelBtn, okBtn);

  const onKeyDown = (e: KeyboardEvent): void => {
    if (e.key === "Escape") {
      e.preventDefault();
      close();
    }
  };

  closeBtn.addEventListener("click", close);
  cancelBtn.addEventListener("click", close);
  okBtn.addEventListener("click", commit);
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });
  window.addEventListener("keydown", onKeyDown);

  body.append(filterRow, list, sigPreview, descPreview, argsBox, resultPreview);
  card.append(head, body, footer);
  backdrop.appendChild(card);
  document.body.appendChild(backdrop);
  renderList();
  search.focus();
}

export function openEvaluateFormulaModal(cellAddr: string, steps: readonly EvalStep[]): void {
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";

  const card = document.createElement("div");
  card.className = "og-modal-card og-modal-wide";

  const head = document.createElement("div");
  head.className = "og-modal-head";
  const titleEl = document.createElement("span");
  titleEl.textContent = `Вычисление формулы — ${cellAddr}`;
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "og-btn og-btn-sm";
  closeBtn.textContent = "✕";
  head.append(titleEl, closeBtn);

  const body = document.createElement("div");
  body.className = "og-modal-body";

  const stepMeta = document.createElement("div");
  stepMeta.className = "og-eval-meta";

  const formulaBox = document.createElement("div");
  formulaBox.className = "og-eval-box";

  const detailBox = document.createElement("div");
  detailBox.className = "og-eval-detail";

  let idx = 0;

  const renderStep = (): void => {
    const st = steps[idx];
    if (!st) return;
    const isLast = idx >= steps.length - 1;
    stepMeta.textContent = isLast
      ? `Шаг ${String(idx + 1)} из ${String(steps.length)} — итоговый результат`
      : `Шаг ${String(idx + 1)} из ${String(steps.length)} — подчёркнутое выражение будет вычислено следующим`;

    formulaBox.innerHTML = "";
    const chars = Array.from(st.formula);
    const hs = Math.max(0, Math.min(st.highlightStart, chars.length));
    const he = Math.max(hs, Math.min(st.highlightEnd, chars.length));
    if (hs > 0) formulaBox.appendChild(document.createTextNode(chars.slice(0, hs).join("")));
    const mark = document.createElement("mark");
    mark.className = `og-eval-mark${st.isError ? " error" : ""}`;
    mark.textContent = chars.slice(hs, he).join("");
    formulaBox.appendChild(mark);
    if (he < chars.length) formulaBox.appendChild(document.createTextNode(chars.slice(he).join("")));

    detailBox.className = `og-eval-detail${st.isError ? " error" : ""}`;
    detailBox.textContent = isLast
      ? `Итог: ${st.result}`
      : `${st.subExpr}  →  ${st.result}`;

    prevBtn.disabled = idx === 0;
    nextBtn.textContent = isLast ? "Сначала" : "Вычислить";
  };

  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  const prevBtn = document.createElement("button");
  prevBtn.type = "button";
  prevBtn.className = "og-btn";
  prevBtn.textContent = "Назад";
  const nextBtn = document.createElement("button");
  nextBtn.type = "button";
  nextBtn.className = "og-btn og-btn-primary";
  nextBtn.textContent = "Вычислить";
  const doneBtn = document.createElement("button");
  doneBtn.type = "button";
  doneBtn.className = "og-btn";
  doneBtn.textContent = "Закрыть";
  footer.append(prevBtn, nextBtn, doneBtn);

  const close = (): void => {
    window.removeEventListener("keydown", onKeyDown);
    backdrop.remove();
  };
  const onKeyDown = (e: KeyboardEvent): void => {
    if (e.key === "Escape") {
      e.preventDefault();
      close();
    } else if (e.key === "Enter") {
      e.preventDefault();
      nextBtn.click();
    }
  };

  prevBtn.addEventListener("click", () => {
    if (idx > 0) {
      idx--;
      renderStep();
    }
  });
  nextBtn.addEventListener("click", () => {
    if (idx < steps.length - 1) idx++;
    else idx = 0;
    renderStep();
  });
  closeBtn.addEventListener("click", close);
  doneBtn.addEventListener("click", close);
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });
  window.addEventListener("keydown", onKeyDown);

  body.append(stepMeta, formulaBox, detailBox);
  card.append(head, body, footer);
  backdrop.appendChild(card);
  document.body.appendChild(backdrop);
  renderStep();
  nextBtn.focus();
}

export function openCreateNamesModal(
  defaults: { topRow: boolean; leftCol: boolean; bottomRow: boolean; rightCol: boolean },
  onConfirm: (edges: { topRow: boolean; leftCol: boolean; bottomRow: boolean; rightCol: boolean }) => void
): void {
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";

  const card = document.createElement("div");
  card.className = "og-modal-card";

  const head = document.createElement("div");
  head.className = "og-modal-head";
  const titleEl = document.createElement("span");
  titleEl.textContent = "Создать имена из выделенного диапазона";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "og-btn og-btn-sm";
  closeBtn.textContent = "✕";
  head.append(titleEl, closeBtn);

  const body = document.createElement("div");
  body.className = "og-modal-body";
  const hint = document.createElement("div");
  hint.className = "og-field-label";
  hint.textContent = "Создать имена на основе значений в:";

  const mkCheck = (labelText: string, checked: boolean): { wrap: HTMLLabelElement; cb: HTMLInputElement } => {
    const wrap = document.createElement("label");
    wrap.className = "og-check-row";
    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.checked = checked;
    wrap.append(cb, document.createTextNode(labelText));
    return { wrap, cb };
  };

  const top = mkCheck("строке выше", defaults.topRow);
  const left = mkCheck("столбце слева", defaults.leftCol);
  const bottom = mkCheck("строке ниже", defaults.bottomRow);
  const right = mkCheck("столбце справа", defaults.rightCol);

  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "og-btn";
  cancelBtn.textContent = "Отмена";
  const okBtn = document.createElement("button");
  okBtn.type = "button";
  okBtn.className = "og-btn og-btn-primary";
  okBtn.textContent = "Создать";
  footer.append(cancelBtn, okBtn);

  const close = (): void => {
    window.removeEventListener("keydown", onKeyDown);
    backdrop.remove();
  };
  const submit = (): void => {
    close();
    onConfirm({
      topRow: top.cb.checked,
      leftCol: left.cb.checked,
      bottomRow: bottom.cb.checked,
      rightCol: right.cb.checked
    });
  };
  const onKeyDown = (e: KeyboardEvent): void => {
    if (e.key === "Escape") {
      e.preventDefault();
      close();
    } else if (e.key === "Enter") {
      e.preventDefault();
      submit();
    }
  };

  closeBtn.addEventListener("click", close);
  cancelBtn.addEventListener("click", close);
  okBtn.addEventListener("click", submit);
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });
  window.addEventListener("keydown", onKeyDown);

  body.append(hint, top.wrap, left.wrap, bottom.wrap, right.wrap);
  card.append(head, body, footer);
  backdrop.appendChild(card);
  document.body.appendChild(backdrop);
  okBtn.focus();
}
