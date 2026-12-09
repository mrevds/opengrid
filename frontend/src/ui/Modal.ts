import type { CellStyle, SortKeyDTO, StylePatch } from "../bridge/types";
import { DEFAULT_OFFICE_FONTS, ensureSelectHasOption } from "./fonts";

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
  const uCb = document.createElement("input");
  uCb.type = "checkbox";
  uCb.checked = Boolean(current.font?.underline);
  const sCb = document.createElement("input");
  sCb.type = "checkbox";
  sCb.checked = Boolean(current.font?.strikethrough);

  const styleChecks = document.createElement("div");
  styleChecks.className = "og-rb-row";
  for (const [el, txt] of [[bCb, "Жирный"], [iCb, "Курсив"], [uCb, "Подчёрк."], [sCb, "Зачёрк."]] as Array<[HTMLInputElement, string]>) {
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
      underline: uCb.checked,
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
