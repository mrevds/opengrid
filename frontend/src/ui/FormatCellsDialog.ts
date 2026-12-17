import type { CellStyle, StylePatch } from "../bridge/types";
import { DEFAULT_OFFICE_FONTS, ensureSelectHasOption } from "./fonts";

type NumCategory =
  | "General"
  | "Number"
  | "Currency"
  | "Accounting"
  | "Date"
  | "Time"
  | "Percentage"
  | "Fraction"
  | "Scientific"
  | "Text"
  | "Custom";

const CATEGORIES: NumCategory[] = ["General", "Number", "Currency", "Accounting", "Date", "Time", "Percentage", "Fraction", "Scientific", "Text", "Custom"];

const CURRENCY_SYMBOLS: Array<[string, string]> = [
  ["$", "$ English (United States)"],
  ["€", "€ Euro"],
  ["£", "£ English (United Kingdom)"],
  ["¥", "¥ Yen"],
  ["", "None"]
];

const DATE_TYPES: Array<[string, string]> = [
  ["m/d/yyyy", "3/14/2012"],
  ["[$-F800]dddd, mmmm dd, yyyy", "Wednesday, March 14, 2012"],
  ["d-mmm", "14-Mar"],
  ["d-mmm-yy", "14-Mar-12"],
  ["mmm-yy", "Mar-12"],
  ["mmmm d, yyyy", "March 14, 2012"],
  ["dd.mm.yyyy", "14.03.2012"],
  ["yyyy-mm-dd", "2012-03-14"]
];

const TIME_TYPES: Array<[string, string]> = [
  ["h:mm AM/PM", "1:30 PM"],
  ["h:mm:ss AM/PM", "1:30:55 PM"],
  ["hh:mm", "13:30"],
  ["hh:mm:ss", "13:30:55"],
  ["[h]:mm:ss", "37:30:55"],
  ["m/d/yyyy h:mm", "3/14/2012 13:30"]
];

const FRACTION_TYPES: Array<[string, string]> = [
  ["# ?/?", "Up to one digit (1/4)"],
  ["# ??/??", "Up to two digits (21/25)"],
  ["# ???/???", "Up to three digits (312/943)"],
  ["# ?/2", "As halves (1/2)"],
  ["# ?/4", "As quarters (2/4)"],
  ["# ?/8", "As eighths (4/8)"],
  ["# ??/16", "As sixteenths (8/16)"]
];

const PALETTE = [
  "#FFFFFF", "#000000", "#E7E6E6", "#44546A", "#4472C4", "#ED7D31", "#A5A5A5", "#FFC000", "#5B9BD5", "#70AD47",
  "#F2F2F2", "#7F7F7F", "#D0CECE", "#D6DCE4", "#D9E2F3", "#FBE5D5", "#EDEDED", "#FFF2CC", "#DEEBF6", "#E2EFD9",
  "#D8D8D8", "#595959", "#AEAAAA", "#ADB9CA", "#B4C6E7", "#F7CBAC", "#DBDBDB", "#FFE599", "#BDD7EE", "#C5E0B3",
  "#C00000", "#FF0000", "#FFC000", "#FFFF00", "#92D050", "#00B050", "#00B0F0", "#0070C0", "#002060", "#7030A0"
];

/** Guesses which Number-tab category a number format code belongs to. */
export function detectNumCategory(code: string): NumCategory {
  const c = code.trim();
  if (c === "" || c.toLowerCase() === "general") return "General";
  if (c === "@") return "Text";
  if (/(^|[^\\"])%/.test(c)) return "Percentage";
  if (/E[+-]0/i.test(c)) return "Scientific";
  if (/\?\/|#\/#/.test(c)) return "Fraction";
  if (/_\(|_-|\* /.test(c) && /[$€£¥]|"-"/.test(c)) return "Accounting";
  if (/[hs]/i.test(c) && /:/.test(c)) return "Time";
  if (/[dmy]/i.test(c) && !/#|0/.test(c)) return "Date";
  if (/[$€£¥]/.test(c)) return "Currency";
  if (/^#,##0(\.0+)?$|^0(\.0+)?$|^#,##0(\.0+)?;/.test(c)) return "Number";
  return "Custom";
}

function decimalsOf(code: string): number {
  const m = /\.(0+)/.exec(code);
  return m?.[1]?.length ?? 0;
}

/**
 * Builds the Excel-style tabbed Format Cells dialog (Number, Alignment, Font, Border, Fill).
 * `preview` renders the Sample box for a number format code.
 */
export function openFormatCellsModal(
  current: CellStyle,
  onApply: (patch: StylePatch, borderMode: string | null) => void,
  fontFamilies: readonly string[] = DEFAULT_OFFICE_FONTS,
  preview?: (code: string) => Promise<string>
): void {
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";
  const card = document.createElement("div");
  card.className = "og-modal-card og-fmtcells";
  card.setAttribute("role", "dialog");
  card.style.width = "520px";

  const head = document.createElement("div");
  head.className = "og-modal-head";
  const titleEl = document.createElement("span");
  titleEl.textContent = "Format Cells";
  head.appendChild(titleEl);

  const tabBar = document.createElement("div");
  tabBar.className = "og-fmt-tabs";
  tabBar.style.cssText = "display:flex;gap:2px;padding:6px 10px 0;border-bottom:1px solid var(--og-border,#d4d4d4)";
  const panes = document.createElement("div");
  panes.className = "og-modal-body";
  panes.style.minHeight = "340px";

  const field = (label: string, el: HTMLElement): HTMLDivElement => {
    const d = document.createElement("div");
    d.style.cssText = "display:flex;flex-direction:column;gap:3px";
    const l = document.createElement("label");
    l.className = "og-field-label";
    l.textContent = label;
    d.append(l, el);
    return d;
  };
  const select = (opts: Array<[string, string]>, value: string): HTMLSelectElement => {
    const s = document.createElement("select");
    s.className = "og-select";
    for (const [v, t] of opts) {
      const o = document.createElement("option");
      o.value = v;
      o.textContent = t;
      s.appendChild(o);
    }
    s.value = value;
    return s;
  };
  const check = (label: string, on: boolean): { wrap: HTMLLabelElement; box: HTMLInputElement } => {
    const wrap = document.createElement("label");
    wrap.className = "og-fp-item";
    const box = document.createElement("input");
    box.type = "checkbox";
    box.checked = on;
    wrap.append(box, document.createTextNode(` ${label}`));
    return { wrap, box };
  };
  const numberInput = (value: number, min: number, max: number): HTMLInputElement => {
    const i = document.createElement("input");
    i.type = "number";
    i.className = "og-input";
    i.min = String(min);
    i.max = String(max);
    i.value = String(value);
    return i;
  };

  // ───────────────────────────── Number ─────────────────────────────
  const numPane = document.createElement("div");
  numPane.style.cssText = "display:flex;gap:12px";
  const catList = document.createElement("div");
  catList.style.cssText = "width:130px;border:1px solid var(--og-border,#d4d4d4);border-radius:4px;overflow:auto;max-height:320px;flex:none";
  const catHead = document.createElement("div");
  catHead.className = "og-field-label";
  catHead.textContent = "Category:";
  const numRight = document.createElement("div");
  numRight.style.cssText = "flex:1;display:flex;flex-direction:column;gap:8px;min-width:0";
  const sampleBox = document.createElement("div");
  sampleBox.style.cssText = "border:1px solid var(--og-border,#d4d4d4);border-radius:4px;padding:6px 8px;min-height:18px";
  const sampleLabel = document.createElement("div");
  sampleLabel.className = "og-field-label";
  sampleLabel.textContent = "Sample";
  const sampleVal = document.createElement("div");
  sampleVal.style.cssText = "font-weight:600;word-break:break-all";
  sampleBox.append(sampleLabel, sampleVal);
  const optBox = document.createElement("div");
  optBox.style.cssText = "display:flex;flex-direction:column;gap:8px";
  const descEl = document.createElement("div");
  descEl.style.cssText = "font-size:11px;opacity:.75;line-height:1.35";
  numRight.append(sampleBox, optBox, descEl);

  let category: NumCategory = detectNumCategory(current.numFmt ?? "");
  let code = current.numFmt && current.numFmt !== "" ? current.numFmt : "General";
  const catButtons = new Map<NumCategory, HTMLButtonElement>();
  let previewSeq = 0;
  const refreshSample = (): void => {
    const seq = ++previewSeq;
    if (!preview) {
      sampleVal.textContent = code;
      return;
    }
    void preview(code).then((t) => {
      if (seq === previewSeq) sampleVal.textContent = t;
    });
  };

  const DESCRIPTIONS: Record<NumCategory, string> = {
    General: "General format cells have no specific number format.",
    Number: "Number is used for general display of numbers. Currency and Accounting offer specialized formatting for monetary value.",
    Currency: "Currency formats are used for general monetary values. Use Accounting formats to align decimal points in a column.",
    Accounting: "Accounting formats line up the currency symbols and decimal points in a column.",
    Date: "Date formats display date and time serial numbers as date values.",
    Time: "Time formats display date and time serial numbers as time values.",
    Percentage: "Percentage formats multiply the cell value by 100 and display the result with a percent symbol.",
    Fraction: "Fraction formats display the number as a fraction.",
    Scientific: "Scientific format displays a number in exponential notation.",
    Text: "Text format cells are treated as text even when a number is in the cell. The cell is displayed exactly as entered.",
    Custom: "Type the number format code, using one of the existing codes as a starting point."
  };

  const renderOptions = (): void => {
    optBox.replaceChildren();
    descEl.textContent = DESCRIPTIONS[category];
    const setCode = (c: string): void => {
      code = c;
      refreshSample();
    };
    const negStyles = (symbol: string, dec: number, thousands: boolean): Array<[string, string]> => {
      const num = `${thousands ? "#,##0" : "0"}${dec > 0 ? `.${"0".repeat(dec)}` : ""}`;
      const sample = thousands ? (1234.1).toLocaleString("en-US", { minimumFractionDigits: dec, maximumFractionDigits: dec }) : (1234.1).toFixed(dec);
      return [
        [`${symbol}${num}`, `-${symbol}${sample}`],
        [`${symbol}${num};[Red]-${symbol}${num}`, `-${symbol}${sample} (red)`],
        [`${symbol}${num};(${symbol}${num})`, `(${symbol}${sample})`],
        [`${symbol}${num};[Red](${symbol}${num})`, `(${symbol}${sample}) (red)`]
      ];
    };
    switch (category) {
      case "General":
      case "Text": {
        setCode(category === "General" ? "General" : "@");
        break;
      }
      case "Number":
      case "Currency":
      case "Accounting":
      case "Percentage":
      case "Scientific": {
        const dec = numberInput(Math.min(30, decimalsOf(code) || (category === "Percentage" || category === "Scientific" ? (decimalsOf(code) || 2) : 2)), 0, 30);
        if (decimalsOf(code) === 0 && /^General$/i.test(current.numFmt ?? "General")) dec.value = "2";
        const row: HTMLElement[] = [field("Decimal places:", dec)];
        let thousands: ReturnType<typeof check> | null = null;
        let symbol: HTMLSelectElement | null = null;
        let neg: HTMLSelectElement | null = null;
        if (category === "Number") {
          thousands = check("Use 1000 Separator (,)", /#,##0/.test(code));
          row.push(thousands.wrap);
        }
        if (category === "Currency" || category === "Accounting") {
          const cur = /[$€£¥]/.exec(code)?.[0] ?? "$";
          symbol = select(CURRENCY_SYMBOLS, cur);
          row.push(field("Symbol:", symbol));
        }
        optBox.append(...row);
        const rebuild = (): void => {
          const d = Math.max(0, Math.min(30, Math.floor(Number(dec.value) || 0)));
          const decStr = d > 0 ? `.${"0".repeat(d)}` : "";
          const use1000 = thousands?.box.checked ?? true;
          const sym = symbol?.value ?? "";
          switch (category) {
            case "Number": {
              const pos = negStyles("", d, use1000);
              const idx = Math.max(0, Number(neg?.value ?? 0));
              setCode(pos[idx]?.[0] ?? pos[0]?.[0] ?? "0");
              break;
            }
            case "Currency": {
              const pos = negStyles(sym, d, true);
              const idx = Math.max(0, Number(neg?.value ?? 0));
              setCode(pos[idx]?.[0] ?? pos[0]?.[0] ?? "0");
              break;
            }
            case "Accounting": {
              const n = `#,##0${decStr}`;
              const q = sym ? `"${sym}"` : "";
              setCode(`_(${q}* ${n}_);_(${q}* (${n});_(${q}* "-"??_);_(@_)`);
              break;
            }
            case "Percentage":
              setCode(`0${decStr}%`);
              break;
            default:
              setCode(`0${decStr}E+00`);
          }
        };
        if (category === "Number" || category === "Currency") {
          const d0 = Math.max(0, Math.min(30, Math.floor(Number(dec.value) || 0)));
          const sym0 = symbol?.value ?? "";
          const opts = negStyles(category === "Currency" ? sym0 : "", d0, category === "Currency" ? true : (thousands?.box.checked ?? true));
          neg = select(opts.map(([, label], i) => [String(i), label] as [string, string]), "0");
          optBox.appendChild(field("Negative numbers:", neg));
          neg.addEventListener("change", rebuild);
        }
        dec.addEventListener("input", rebuild);
        thousands?.box.addEventListener("change", rebuild);
        symbol?.addEventListener("change", rebuild);
        rebuild();
        break;
      }
      case "Date":
      case "Time":
      case "Fraction": {
        const types = category === "Date" ? DATE_TYPES : category === "Time" ? TIME_TYPES : FRACTION_TYPES;
        const sel = select(types, types.some(([c]) => c === code) ? code : (types[0]?.[0] ?? ""));
        sel.size = Math.min(8, types.length);
        sel.style.height = "auto";
        optBox.appendChild(field("Type:", sel));
        sel.addEventListener("change", () => { setCode(sel.value); });
        setCode(sel.value);
        break;
      }
      case "Custom": {
        const inp = document.createElement("input");
        inp.className = "og-input";
        inp.value = code;
        optBox.appendChild(field("Type:", inp));
        const list = select(
          [
            "General", "0", "0.00", "#,##0", "#,##0.00", "0%", "0.00%", "0.00E+00", "# ?/?", "m/d/yyyy", "d-mmm-yy", "h:mm AM/PM", "h:mm:ss", "@",
            "#,##0.00;[Red]-#,##0.00", "$#,##0.00", "[h]:mm:ss"
          ].map((c) => [c, c] as [string, string]),
          code
        );
        list.size = 8;
        list.style.height = "auto";
        optBox.appendChild(list);
        list.addEventListener("change", () => { inp.value = list.value; setCode(list.value); });
        inp.addEventListener("input", () => { setCode(inp.value); });
        refreshSample();
        break;
      }
    }
  };

  const selectCategory = (c: NumCategory): void => {
    category = c;
    for (const [k, b] of catButtons) b.classList.toggle("og-fmt-cat-active", k === c);
    renderOptions();
  };
  for (const c of CATEGORIES) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "og-fmt-cat";
    b.textContent = c;
    b.style.cssText = "display:block;width:100%;text-align:left;padding:4px 8px;border:0;background:transparent;cursor:pointer;font:inherit";
    b.addEventListener("click", () => {
      if (c === "Custom" || c !== category) selectCategory(c);
    });
    catButtons.set(c, b);
    catList.appendChild(b);
  }
  const catWrap = document.createElement("div");
  catWrap.style.cssText = "display:flex;flex-direction:column;gap:3px;flex:none";
  catWrap.append(catHead, catList);
  numPane.append(catWrap, numRight);

  // ───────────────────────────── Alignment ─────────────────────────────
  const alignPane = document.createElement("div");
  alignPane.style.cssText = "display:flex;flex-direction:column;gap:10px";
  const hSel = select([["0", "General"], ["1", "Left (Indent)"], ["2", "Center"], ["3", "Right (Indent)"]], String(current.align?.h ?? 0));
  const vSel = select([["1", "Top"], ["0", "Center"], ["2", "Bottom"]], String(current.align?.v ?? 0));
  const indIn = numberInput(current.align?.indent ?? 0, 0, 10);
  const rotIn = numberInput(current.align?.rot ?? 0, -90, 90);
  const wrap = check("Wrap text", Boolean(current.align?.wrap));
  const hv = document.createElement("div");
  hv.style.cssText = "display:grid;grid-template-columns:1fr 1fr;gap:10px";
  hv.append(field("Horizontal:", hSel), field("Vertical:", vSel), field("Indent:", indIn), field("Orientation (degrees):", rotIn));
  const textCtl = document.createElement("div");
  textCtl.style.cssText = "display:flex;flex-direction:column;gap:6px";
  const tcHead = document.createElement("div");
  tcHead.className = "og-field-label";
  tcHead.textContent = "Text control";
  textCtl.append(tcHead, wrap.wrap);
  alignPane.append(hv, textCtl);

  // ───────────────────────────── Font ─────────────────────────────
  const fontPane = document.createElement("div");
  fontPane.style.cssText = "display:flex;flex-direction:column;gap:10px";
  const famSel = document.createElement("select");
  famSel.className = "og-select";
  for (const f of fontFamilies) {
    const o = document.createElement("option");
    o.value = f;
    o.textContent = f;
    famSel.appendChild(o);
  }
  const activeFam = current.font?.family ?? "Calibri";
  ensureSelectHasOption(famSel, activeFam);
  famSel.value = activeFam;
  const styleSel = select(
    [["regular", "Regular"], ["italic", "Italic"], ["bold", "Bold"], ["bolditalic", "Bold Italic"]],
    current.font?.bold === true ? (current.font.italic === true ? "bolditalic" : "bold") : current.font?.italic === true ? "italic" : "regular"
  );
  const sizeIn = numberInput(current.font?.size ?? 11, 1, 409);
  const curU = current.font?.underlineStyle ?? (current.font?.underline === true ? "single" : "");
  const uSel = select(
    [["", "None"], ["single", "Single"], ["double", "Double"], ["singleAccounting", "Single Accounting"], ["doubleAccounting", "Double Accounting"]],
    curU
  );
  const colorIn = document.createElement("input");
  colorIn.type = "color";
  colorIn.value = /^#[0-9a-f]{6}$/i.test(current.font?.color ?? "") ? (current.font?.color ?? "#000000") : "#000000";
  const strike = check("Strikethrough", Boolean(current.font?.strikethrough));
  const fontGrid = document.createElement("div");
  fontGrid.style.cssText = "display:grid;grid-template-columns:1fr 1fr;gap:10px";
  fontGrid.append(field("Font:", famSel), field("Font style:", styleSel), field("Size:", sizeIn), field("Underline:", uSel), field("Color:", colorIn));
  const effects = document.createElement("div");
  effects.style.cssText = "display:flex;flex-direction:column;gap:6px";
  const effHead = document.createElement("div");
  effHead.className = "og-field-label";
  effHead.textContent = "Effects";
  effects.append(effHead, strike.wrap);
  const fontPreview = document.createElement("div");
  fontPreview.textContent = "AaBbCcYyZz";
  fontPreview.style.cssText = "border:1px solid var(--og-border,#d4d4d4);border-radius:4px;padding:14px;text-align:center;font-size:18px";
  const updateFontPreview = (): void => {
    fontPreview.style.fontFamily = famSel.value;
    fontPreview.style.fontWeight = styleSel.value.startsWith("bold") ? "700" : "400";
    fontPreview.style.fontStyle = styleSel.value.endsWith("italic") ? "italic" : "normal";
    fontPreview.style.color = colorIn.value;
    fontPreview.style.textDecoration = [uSel.value !== "" ? "underline" : "", strike.box.checked ? "line-through" : ""].filter(Boolean).join(" ") || "none";
  };
  for (const el of [famSel, styleSel, uSel, colorIn, strike.box]) el.addEventListener("input", updateFontPreview);
  updateFontPreview();
  fontPane.append(fontGrid, effects, field("Preview", fontPreview));

  // ───────────────────────────── Border ─────────────────────────────
  const borderPane = document.createElement("div");
  borderPane.style.cssText = "display:flex;flex-direction:column;gap:10px";
  let borderMode: string | null = null;
  const borderBtns: HTMLButtonElement[] = [];
  const presetRow = document.createElement("div");
  presetRow.style.cssText = "display:flex;flex-wrap:wrap;gap:6px";
  for (const [m, l] of [
    ["none", "None"],
    ["outer", "Outline"],
    ["all", "All Borders"],
    ["outer_thick", "Thick Box"],
    ["bottom", "Bottom"],
    ["bottom_double", "Bottom Double"],
    ["dashed", "Dashed"]
  ] as Array<[string, string]>) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "og-btn";
    b.textContent = l;
    b.addEventListener("click", () => {
      borderMode = borderMode === m ? null : m;
      for (const x of borderBtns) x.classList.toggle("og-btn-primary", x === b && borderMode === m);
    });
    borderBtns.push(b);
    presetRow.appendChild(b);
  }
  const bColor = document.createElement("input");
  bColor.type = "color";
  bColor.value = "#000000";
  borderPane.append(field("Presets:", presetRow), field("Color:", bColor));
  const bNote = document.createElement("div");
  bNote.style.cssText = "font-size:11px;opacity:.75";
  bNote.textContent = "Pick a preset to change the borders of the selected cells; leave none selected to keep the current borders.";
  borderPane.appendChild(bNote);

  // ───────────────────────────── Fill ─────────────────────────────
  const fillPane = document.createElement("div");
  fillPane.style.cssText = "display:flex;flex-direction:column;gap:10px";
  let fill: string | null = null;
  const noFill = document.createElement("button");
  noFill.type = "button";
  noFill.className = "og-btn";
  noFill.textContent = "No Color";
  const swatches = document.createElement("div");
  swatches.style.cssText = "display:grid;grid-template-columns:repeat(10,24px);gap:4px";
  const swBtns: HTMLButtonElement[] = [];
  const customFill = document.createElement("input");
  customFill.type = "color";
  customFill.value = /^#[0-9a-f]{6}$/i.test(current.fill ?? "") ? (current.fill ?? "#ffffff") : "#ffffff";
  const fillSample = document.createElement("div");
  fillSample.style.cssText = "border:1px solid var(--og-border,#d4d4d4);border-radius:4px;height:34px";
  const setFill = (c: string | null): void => {
    fill = c;
    fillSample.style.background = c ?? "transparent";
    for (const b of swBtns) b.style.outline = b.dataset.color === c ? "2px solid #2563eb" : "none";
  };
  for (const c of PALETTE) {
    const b = document.createElement("button");
    b.type = "button";
    b.dataset.color = c;
    b.title = c;
    b.style.cssText = `width:24px;height:24px;border:1px solid #bbb;border-radius:3px;background:${c};cursor:pointer`;
    b.addEventListener("click", () => { setFill(c); });
    swBtns.push(b);
    swatches.appendChild(b);
  }
  noFill.addEventListener("click", () => { setFill(""); });
  customFill.addEventListener("input", () => { setFill(customFill.value); });
  fillPane.append(field("Background Color:", noFill), swatches, field("More colors:", customFill), field("Sample", fillSample));

  // ───────────────────────────── Tabs ─────────────────────────────
  const tabs: Array<[string, HTMLElement]> = [
    ["Number", numPane],
    ["Alignment", alignPane],
    ["Font", fontPane],
    ["Border", borderPane],
    ["Fill", fillPane]
  ];
  const tabButtons: HTMLButtonElement[] = [];
  const showTab = (idx: number): void => {
    tabs.forEach(([, pane], i) => {
      pane.style.display = i === idx ? (pane === numPane ? "flex" : "flex") : "none";
    });
    tabButtons.forEach((b, i) => {
      b.setAttribute("aria-selected", String(i === idx));
      b.style.borderBottomColor = i === idx ? "var(--og-accent,#a9561f)" : "transparent";
      b.style.fontWeight = i === idx ? "600" : "400";
    });
  };
  tabs.forEach(([label], i) => {
    const b = document.createElement("button");
    b.type = "button";
    b.setAttribute("role", "tab");
    b.textContent = label;
    b.style.cssText = "padding:6px 12px;border:0;border-bottom:2px solid transparent;background:transparent;cursor:pointer;font:inherit";
    b.addEventListener("click", () => { showTab(i); });
    tabButtons.push(b);
    tabBar.appendChild(b);
  });
  for (const [, pane] of tabs) panes.appendChild(pane);

  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "og-btn";
  cancelBtn.textContent = "Cancel";
  const okBtn = document.createElement("button");
  okBtn.type = "button";
  okBtn.className = "og-btn og-btn-primary";
  okBtn.textContent = "OK";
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
    const patch: StylePatch = {
      numFmt: code,
      fontFamily: famSel.value,
      fontSize: Math.max(1, Math.min(409, Number(sizeIn.value) || 11)),
      bold: styleSel.value.startsWith("bold"),
      italic: styleSel.value.endsWith("italic"),
      underline: uSel.value !== "",
      underlineStyle: uSel.value as "" | "single" | "double" | "singleAccounting" | "doubleAccounting",
      strikethrough: strike.box.checked,
      fontColor: colorIn.value,
      hAlign: Number(hSel.value),
      vAlign: Number(vSel.value),
      rotation: Number(rotIn.value) || 0,
      indent: Math.max(0, Math.min(10, Number(indIn.value) || 0)),
      wrapText: wrap.box.checked
    };
    if (fill !== null) patch.fillColor = fill;
    if (borderMode !== null && borderMode !== "none") patch.borderColor = bColor.value;
    const bMode = borderMode;
    close();
    onApply(patch, bMode);
  });

  card.append(head, tabBar, panes, footer);
  backdrop.appendChild(card);
  document.body.appendChild(backdrop);
  selectCategory(category);
  showTab(0);
}
