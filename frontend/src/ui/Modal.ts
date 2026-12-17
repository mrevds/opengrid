import type { EvalStep, FormulaPreview, PrintOptions, SortKeyDTO } from "../bridge/types";
import { FORMULA_CATEGORIES, getFormulaDescription } from "./FormulaCatalog";
import { getFormulaSignature, parseSignatureParams } from "./FormulaSignatures";

export type UnsavedChoice = "save" | "discard" | "cancel";

export function openUnsavedChangesModal(actionDesc: string, workbookName?: string): Promise<UnsavedChoice> {
  return new Promise((resolve) => {
    const backdrop = document.createElement("div");
    backdrop.className = "og-modal-backdrop";

    const card = document.createElement("div");
    card.className = "og-modal-card";

    const head = document.createElement("div");
    head.className = "og-modal-head";
    const titleEl = document.createElement("span");
    titleEl.textContent = "Unsaved Changes";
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
    msgEl.textContent = workbookName
      ? `"${workbookName}" has unsaved changes. Save before "${actionDesc}"?`
      : `The current workbook has unsaved changes. Save before "${actionDesc}"?`;
    body.appendChild(msgEl);

    const footer = document.createElement("div");
    footer.className = "og-modal-footer";
    const discardBtn = document.createElement("button");
    discardBtn.type = "button";
    discardBtn.className = "og-btn og-btn-danger";
    discardBtn.textContent = "Don't Save";
    const cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.className = "og-btn";
    cancelBtn.textContent = "Cancel";
    const saveBtn = document.createElement("button");
    saveBtn.type = "button";
    saveBtn.className = "og-btn og-btn-primary";
    saveBtn.textContent = "Save";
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
    cancelBtn.textContent = opts.cancelLabel ?? "Cancel";
    const okBtn = document.createElement("button");
    okBtn.type = "button";
    okBtn.className = opts.danger ? "og-btn og-btn-danger" : "og-btn og-btn-primary";
    okBtn.textContent = opts.confirmLabel ?? "Continue";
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
  cancelBtn.textContent = "Cancel";
  const okBtn = document.createElement("button");
  okBtn.type = "button";
  okBtn.className = "og-btn og-btn-primary";
  okBtn.textContent = opts.confirmLabel ?? "OK";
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

export { openFormatCellsModal } from "./FormatCellsDialog";

export function openMultiSortModal(
  headers: string[],
  startCol: number,
  onSort: (keys: SortKeyDTO[], hasHeader: boolean) => void
): void {
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";

  const card = document.createElement("div");
  card.className = "og-modal-card og-modal-wide";
  card.style.width = "560px";

  const head = document.createElement("div");
  head.className = "og-modal-head";
  const titleEl = document.createElement("span");
  titleEl.textContent = "Sort";
  head.appendChild(titleEl);

  const body = document.createElement("div");
  body.className = "og-modal-body";

  const bar = document.createElement("div");
  bar.className = "og-rb-row";
  bar.style.cssText = "display:flex;gap:6px;align-items:center;flex-wrap:wrap";
  const mkBtn = (label: string): HTMLButtonElement => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "og-btn";
    b.textContent = label;
    return b;
  };
  const addBtn = mkBtn("Add Level");
  const delBtn = mkBtn("Delete Level");
  const copyBtn = mkBtn("Copy Level");
  const hdrCb = document.createElement("input");
  hdrCb.type = "checkbox";
  hdrCb.checked = true;
  const hdrLbl = document.createElement("label");
  hdrLbl.className = "og-fp-item";
  hdrLbl.style.marginLeft = "auto";
  hdrLbl.append(hdrCb, document.createTextNode(" My data has headers"));
  bar.append(addBtn, delBtn, copyBtn, hdrLbl);
  body.appendChild(bar);

  const grid = document.createElement("div");
  grid.style.cssText = "display:grid;grid-template-columns:70px 1fr 130px 1fr;gap:6px 8px;align-items:center";
  body.appendChild(grid);

  interface Level {
    label: HTMLElement;
    colSel: HTMLSelectElement;
    onSel: HTMLSelectElement;
    dirSel: HTMLSelectElement;
  }
  const levels: Level[] = [];
  let selected = 0;

  const colLabel = (i: number): string => {
    const h = headers[i] ?? "";
    return hdrCb.checked ? h : `Column ${String.fromCharCode(65 + ((startCol + i) % 26))}`;
  };
  const relabel = (): void => {
    levels.forEach((lv, i) => {
      lv.label.textContent = i === 0 ? "Sort by" : "Then by";
      lv.label.style.fontWeight = i === selected ? "600" : "400";
    });
    delBtn.disabled = levels.length <= 1;
  };
  const refreshColumnNames = (): void => {
    for (const lv of levels) {
      Array.from(lv.colSel.options).forEach((o, i) => { o.textContent = colLabel(i); });
    }
  };

  const buildGridHeader = (): void => {
    for (const t of ["", "Column", "Sort On", "Order"]) {
      const h = document.createElement("div");
      h.className = "og-field-label";
      h.textContent = t;
      grid.appendChild(h);
    }
  };
  buildGridHeader();

  const addLevel = (colIdx: number, desc = false): void => {
    const label = document.createElement("div");
    label.style.cursor = "pointer";
    const colSel = document.createElement("select");
    colSel.className = "og-select";
    headers.forEach((_, i) => {
      const o = document.createElement("option");
      o.value = String(startCol + i);
      o.textContent = colLabel(i);
      colSel.appendChild(o);
    });
    colSel.selectedIndex = Math.max(0, Math.min(colIdx, headers.length - 1));
    const onSel = document.createElement("select");
    onSel.className = "og-select";
    const oo = document.createElement("option");
    oo.textContent = "Cell Values";
    onSel.appendChild(oo);
    const dirSel = document.createElement("select");
    dirSel.className = "og-select";
    for (const [val, lbl] of [["asc", "A to Z"], ["desc", "Z to A"]] as Array<[string, string]>) {
      const o = document.createElement("option");
      o.value = val;
      o.textContent = lbl;
      dirSel.appendChild(o);
    }
    dirSel.value = desc ? "desc" : "asc";
    const lv: Level = { label, colSel, onSel, dirSel };
    levels.push(lv);
    const idx = levels.length - 1;
    const pick = (): void => { selected = levels.indexOf(lv); relabel(); };
    label.addEventListener("click", pick);
    for (const el of [colSel, onSel, dirSel]) el.addEventListener("focus", pick);
    grid.append(label, colSel, onSel, dirSel);
    selected = idx;
    relabel();
  };
  const removeLevel = (idx: number): void => {
    const lv = levels[idx];
    if (!lv || levels.length <= 1) return;
    for (const el of [lv.label, lv.colSel, lv.onSel, lv.dirSel]) el.remove();
    levels.splice(idx, 1);
    selected = Math.min(selected, levels.length - 1);
    relabel();
  };

  addLevel(0);
  addBtn.addEventListener("click", () => { addLevel(Math.min(levels.length, headers.length - 1)); });
  delBtn.addEventListener("click", () => { removeLevel(selected); });
  copyBtn.addEventListener("click", () => {
    const src = levels[selected];
    if (src) addLevel(src.colSel.selectedIndex, src.dirSel.value === "desc");
  });
  hdrCb.addEventListener("change", refreshColumnNames);

  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  const cancelBtn = mkBtn("Cancel");
  const okBtn = mkBtn("OK");
  okBtn.className = "og-btn og-btn-primary";
  footer.append(cancelBtn, okBtn);

  const close = (): void => {
    document.removeEventListener("keydown", onKey, true);
    backdrop.remove();
  };
  const onKey = (e: KeyboardEvent): void => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      close();
    }
  };
  document.addEventListener("keydown", onKey, true);
  cancelBtn.addEventListener("click", close);
  backdrop.addEventListener("mousedown", (e) => {
    if (e.target === backdrop) close();
  });
  okBtn.addEventListener("click", () => {
    const keys: SortKeyDTO[] = levels.map((l) => ({ col: Number(l.colSel.value), desc: l.dirSel.value === "desc" }));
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
  titleEl.textContent = "Create Sparkline";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "og-btn og-btn-sm";
  closeBtn.textContent = "✕";
  head.append(titleEl, closeBtn);

  const body = document.createElement("div");
  body.className = "og-modal-body";

  const lbl1 = document.createElement("label");
  lbl1.className = "og-field-label";
  lbl1.textContent = "Data range (e.g., B2:E2):";
  const rangeIn = document.createElement("input");
  rangeIn.className = "og-input";
  rangeIn.value = defaultRange;

  const lbl2 = document.createElement("label");
  lbl2.className = "og-field-label";
  lbl2.textContent = "Location cell (e.g., F2):";
  const targetIn = document.createElement("input");
  targetIn.className = "og-input";
  targetIn.value = defaultTarget;

  body.append(lbl1, rangeIn, lbl2, targetIn);

  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "og-btn";
  cancelBtn.textContent = "Cancel";
  const okBtn = document.createElement("button");
  okBtn.type = "button";
  okBtn.className = "og-btn og-btn-primary";
  okBtn.textContent = "Insert";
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
  ["A4", "A4 · 21 × 29.7 cm"],
  ["A3", "A3 · 29.7 × 42 cm"],
  ["A5", "A5 · 14.8 × 21 cm"],
  ["Letter", "Letter · 21.6 × 27.9 cm"],
  ["Legal", "Legal · 21.6 × 35.6 cm"]
];
const PRINT_MARGINS: Array<[string, string]> = [
  ["normal", "Normal"],
  ["narrow", "Narrow"],
  ["wide", "Wide"]
];
const PRINT_FIT: Array<[NonNullable<PrintOptions["fitMode"]>, string]> = [
  ["width", "Fit all columns on one page"],
  ["page", "Fit sheet on one page"],
  ["none", "Actual size"]
];
const PREVIEW_ZOOMS: Array<[string, string]> = [
  ["fit", "Fit page width"],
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
  card.setAttribute("aria-label", "Print");

  // ---- Left: settings ----
  const side = document.createElement("aside");
  side.className = "og-print-side";
  const title = document.createElement("div");
  title.className = "og-print-title";
  title.textContent = "Print";
  const printBtn = document.createElement("button");
  printBtn.type = "button";
  printBtn.className = "og-btn og-btn-primary og-print-go";
  printBtn.textContent = "Print…";
  const pagesInfo = document.createElement("div");
  pagesInfo.className = "og-print-pages-info";
  pagesInfo.textContent = "Preparing…";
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
  for (const [landscape, text] of [[false, "Portrait"], [true, "Landscape"]] as Array<[boolean, string]>) {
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
  section("Orientation", orient);

  const paperItems = PRINT_PAPERS.some(([v]) => v === cur.paper) ? PRINT_PAPERS : [["", "As in sheet settings"] as [string, string], ...PRINT_PAPERS];
  section("Paper size", select(paperItems, cur.paper ?? "", (v) => { cur.paper = v; reload(); }));
  const marginItems = PRINT_MARGINS.some(([v]) => v === cur.margins) ? PRINT_MARGINS : [["", "As in sheet settings"] as [string, string], ...PRINT_MARGINS];
  section("Margins", select(marginItems, cur.margins ?? "", (v) => { cur.margins = v; reload(); }));
  section("Scaling", select(PRINT_FIT, cur.fitMode, (v) => {
    cur.fitMode = v as PrintOptions["fitMode"];
    cur.fitToPageWidth = v !== "none";
    reload();
  }));

  const checks = document.createElement("div");
  checks.className = "og-print-checks";
  checks.append(
    check("Gridlines", cur.showGridlines, (v) => { cur.showGridlines = v; reload(); }),
    check("Repeat header row on every page", cur.repeatHeaderRow, (v) => { cur.repeatHeaderRow = v; reload(); })
  );
  section("View", checks);
  const pageTotals = document.createElement("div");
  pageTotals.className = "og-print-checks";
  pageTotals.append(
    check("Subtotal per page", Boolean(cur.pageSubtotals), (v) => { cur.pageSubtotals = v; reload(); }),
    check("Page N of M", Boolean(cur.pageNumbers), (v) => { cur.pageNumbers = v; reload(); })
  );
  section("Page totals", pageTotals);

  const spacer = document.createElement("div");
  spacer.className = "og-print-spacer";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "og-btn";
  closeBtn.textContent = "Close";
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
  zoomSel.title = "Preview zoom";
  bar.append(pageLabel, zoomSel);
  const iframe = document.createElement("iframe");
  iframe.className = "og-print-frame";
  iframe.title = "Print preview";
  main.append(bar, iframe);

  const pagesOf = (): HTMLElement[] => {
    const doc = iframe.contentDocument;
    return doc ? Array.from(doc.querySelectorAll<HTMLElement>(".og-page")) : [];
  };
  const pagesWord = (n: number): string => {
    return n === 1 ? "page" : "pages";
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
    pageLabel.textContent = `Page ${String(idx + 1)} of ${String(pages.length)}`;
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
      pagesInfo.textContent = "Preparing…";
      void opts.renderHTML({ ...cur }).then((html) => {
        if (my === seq) iframe.srcdoc = html;
      });
    }, 60);
  };
  iframe.addEventListener("load", () => {
    const n = pagesOf().length;
    pagesInfo.textContent = n > 0 ? `${String(n)} ${pagesWord(n)}` : "";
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
  titleEl.textContent = "Insert Function (fx)";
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
  search.placeholder = "Search by function name or description (e.g., SUM, XLOOKUP, bond, lookup)...";

  const catSel = document.createElement("select");
  catSel.className = "og-input og-fn-cat-select";
  const allOpt = document.createElement("option");
  allOpt.value = "all";
  allOpt.textContent = "All categories";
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
    desc: string;
    catId: string;
  }
  const byName = new Map<string, SearchItem>();
  for (const cat of FORMULA_CATEGORIES) {
    for (const item of cat.items) {
      byName.set(item.name.toUpperCase(), {
        name: item.name,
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
        catId: "other"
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
      resultPreview.textContent = "Enter arguments to preview the result (or click \"Insert\" to enter in the formula bar).";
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
          ? `Result: ${res.errorMsg || res.value || "Error"}`
          : `Result (${formula}): ${res.value}`;
      });
    }, 120);
  };

  const renderArgFields = (item: SearchItem | undefined): void => {
    argsBox.innerHTML = "";
    argInputs = [];
    activeFnName = item?.name ?? "";
    if (!item) {
      sigPreview.textContent = "No functions found";
      descPreview.textContent = "";
      resultPreview.textContent = "";
      return;
    }
    const sig = getFormulaSignature(item.name);
    sigPreview.textContent = sig;
    descPreview.textContent = item.desc || "Built-in worksheet function.";

    const params = parseSignatureParams(sig);
    for (const param of params.slice(0, 6)) {
      const row = document.createElement("div");
      row.className = "og-fn-arg-row";
      const lbl = document.createElement("label");
      lbl.className = "og-fn-arg-label";
      lbl.textContent = param;
      const inp = document.createElement("input");
      inp.className = "og-input";
      inp.placeholder = param.startsWith("[") ? "optional" : "value or range (e.g. A1:A10)";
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
      nameSpan.textContent = it.name;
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
  cancelBtn.textContent = "Cancel";
  const okBtn = document.createElement("button");
  okBtn.type = "button";
  okBtn.className = "og-btn og-btn-primary";
  okBtn.textContent = "Insert";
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
  titleEl.textContent = `Evaluate Formula — ${cellAddr}`;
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
      ? `Step ${String(idx + 1)} of ${String(steps.length)} — final result`
      : `Step ${String(idx + 1)} of ${String(steps.length)} — the underlined expression will be evaluated next`;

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
      ? `Result: ${st.result}`
      : `${st.subExpr}  →  ${st.result}`;
    if (st.explanation) {
      detailBox.textContent += `\n${st.explanation}`;
    }

    prevBtn.disabled = idx === 0;
    nextBtn.textContent = isLast ? "Restart" : "Evaluate";
  };

  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  const prevBtn = document.createElement("button");
  prevBtn.type = "button";
  prevBtn.className = "og-btn";
  prevBtn.textContent = "Back";
  const nextBtn = document.createElement("button");
  nextBtn.type = "button";
  nextBtn.className = "og-btn og-btn-primary";
  nextBtn.textContent = "Evaluate";
  footer.append(prevBtn, nextBtn);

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
  titleEl.textContent = "Create Names from Selection";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "og-btn og-btn-sm";
  closeBtn.textContent = "✕";
  head.append(titleEl, closeBtn);

  const body = document.createElement("div");
  body.className = "og-modal-body";
  const hint = document.createElement("div");
  hint.className = "og-field-label";
  hint.textContent = "Create names from values in:";

  const mkCheck = (labelText: string, checked: boolean): { wrap: HTMLLabelElement; cb: HTMLInputElement } => {
    const wrap = document.createElement("label");
    wrap.className = "og-check-row";
    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.checked = checked;
    wrap.append(cb, document.createTextNode(labelText));
    return { wrap, cb };
  };

  const top = mkCheck("Top row", defaults.topRow);
  const left = mkCheck("Left column", defaults.leftCol);
  const bottom = mkCheck("Bottom row", defaults.bottomRow);
  const right = mkCheck("Right column", defaults.rightCol);

  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "og-btn";
  cancelBtn.textContent = "Cancel";
  const okBtn = document.createElement("button");
  okBtn.type = "button";
  okBtn.className = "og-btn og-btn-primary";
  okBtn.textContent = "Create";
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

export function openFormulaAutocorrectModal(original: string, suggested: string, reason: string): Promise<boolean> {
  return new Promise((resolve) => {
    const backdrop = document.createElement("div");
    backdrop.className = "og-modal-backdrop";

    const card = document.createElement("div");
    card.className = "og-modal";
    card.style.maxWidth = "460px";

    const head = document.createElement("div");
    head.className = "og-modal-head";
    const titleEl = document.createElement("span");
    titleEl.textContent = "Formula Correction";
    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.className = "og-btn og-btn-sm";
    closeBtn.textContent = "✕";
    head.append(titleEl, closeBtn);

    const body = document.createElement("div");
    body.className = "og-modal-body";
    const msg = document.createElement("p");
    msg.textContent = `Did you mean this formula? (${reason})`;
    const origPre = document.createElement("code");
    origPre.style.display = "block";
    origPre.style.opacity = "0.75";
    origPre.textContent = `Entered: ${original}`;
    const sugPre = document.createElement("code");
    sugPre.style.display = "block";
    sugPre.style.fontWeight = "600";
    sugPre.textContent = `Suggested: ${suggested}`;
    body.append(msg, origPre, sugPre);

    const footer = document.createElement("div");
    footer.className = "og-modal-footer";
    const keepBtn = document.createElement("button");
    keepBtn.type = "button";
    keepBtn.className = "og-btn";
    keepBtn.textContent = "Keep as Typed";
    const acceptBtn = document.createElement("button");
    acceptBtn.type = "button";
    acceptBtn.className = "og-btn og-btn-primary";
    acceptBtn.textContent = "Accept Suggestion";
    footer.append(keepBtn, acceptBtn);

    const done = (ok: boolean): void => {
      window.removeEventListener("keydown", onKeyDown);
      backdrop.remove();
      resolve(ok);
    };
    const onKeyDown = (e: KeyboardEvent): void => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        done(false);
      }
    };

    closeBtn.addEventListener("click", () => { done(false); });
    keepBtn.addEventListener("click", () => { done(false); });
    acceptBtn.addEventListener("click", () => { done(true); });
    backdrop.addEventListener("click", (e) => {
      if (e.target === backdrop) done(false);
    });
    window.addEventListener("keydown", onKeyDown);

    card.append(head, body, footer);
    backdrop.appendChild(card);
    document.body.appendChild(backdrop);
    acceptBtn.focus();
  });
}

export type InsertDeleteChoice = "right" | "down" | "left" | "up" | "row" | "col";

/** Excel's Insert / Delete dialog: shift cells or insert/delete entire rows or columns. */
export function openInsertDeleteDialog(kind: "Insert" | "Delete", onChoose: (what: InsertDeleteChoice) => void): void {
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";
  const card = document.createElement("div");
  card.className = "og-modal-card";
  card.setAttribute("role", "dialog");
  const head = document.createElement("div");
  head.className = "og-modal-head";
  const title = document.createElement("span");
  title.textContent = kind;
  head.appendChild(title);
  const body = document.createElement("div");
  body.className = "og-modal-body";
  const options: Array<[InsertDeleteChoice, string]> =
    kind === "Insert"
      ? [["right", "Shift cells right"], ["down", "Shift cells down"], ["row", "Entire row"], ["col", "Entire column"]]
      : [["left", "Shift cells left"], ["up", "Shift cells up"], ["row", "Entire row"], ["col", "Entire column"]];
  let choice: InsertDeleteChoice = options[1]?.[0] ?? "down";
  options.forEach(([val, label], i) => {
    const l = document.createElement("label");
    l.className = "og-fp-item";
    const r = document.createElement("input");
    r.type = "radio";
    r.name = "og-insdel";
    r.checked = i === 1;
    r.addEventListener("change", () => { choice = val; });
    l.append(r, document.createTextNode(` ${label}`));
    body.appendChild(l);
  });
  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  const cancel = document.createElement("button");
  cancel.type = "button";
  cancel.className = "og-btn";
  cancel.textContent = "Cancel";
  const ok = document.createElement("button");
  ok.type = "button";
  ok.className = "og-btn og-btn-primary";
  ok.textContent = "OK";
  footer.append(cancel, ok);
  const close = (): void => {
    document.removeEventListener("keydown", onKey, true);
    backdrop.remove();
  };
  const onKey = (e: KeyboardEvent): void => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      close();
    } else if (e.key === "Enter") {
      e.preventDefault();
      e.stopPropagation();
      ok.click();
    }
  };
  document.addEventListener("keydown", onKey, true);
  cancel.addEventListener("click", close);
  ok.addEventListener("click", () => {
    close();
    onChoose(choice);
  });
  backdrop.addEventListener("mousedown", (e) => {
    if (e.target === backdrop) close();
  });
  card.append(head, body, footer);
  backdrop.appendChild(card);
  document.body.appendChild(backdrop);
  ok.focus();
}
