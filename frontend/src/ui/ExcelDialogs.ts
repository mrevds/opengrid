// Dialogs that follow the familiar spreadsheet flow: Create Table, Conditional Formatting rules,
// Data Validation, Goal Seek, Remove Duplicates, Text to Columns and Create PivotTable.

import type { CFRule, SheetProtectionOptions, ValidationRule } from "../bridge/types";
import { button, modalShell } from "./InsertDialogs";

function labeled(body: HTMLElement, text: string, control: HTMLElement): void {
  const label = document.createElement("div");
  label.className = "og-field-label";
  label.textContent = text;
  body.append(label, control);
}

function textInput(value = "", placeholder = ""): HTMLInputElement {
  const input = document.createElement("input");
  input.className = "og-input";
  input.value = value;
  input.placeholder = placeholder;
  return input;
}

function select(options: ReadonlyArray<readonly [string, string]>, selected?: string): HTMLSelectElement {
  const sel = document.createElement("select");
  sel.className = "og-select";
  for (const [value, label] of options) {
    const o = document.createElement("option");
    o.value = value;
    o.textContent = label;
    if (value === selected) o.selected = true;
    sel.appendChild(o);
  }
  return sel;
}

function checkbox(body: HTMLElement, label: string, checked: boolean): HTMLInputElement {
  const wrap = document.createElement("label");
  wrap.className = "og-fp-item";
  const cb = document.createElement("input");
  cb.type = "checkbox";
  cb.checked = checked;
  wrap.append(cb, document.createTextNode(` ${label}`));
  body.appendChild(wrap);
  return cb;
}

function hint(body: HTMLElement, text: string): void {
  const el = document.createElement("div");
  el.className = "og-field-hint";
  el.textContent = text;
  body.appendChild(el);
}

/** Runs `submit` on Enter in any of the inputs. */
function submitOnEnter(inputs: HTMLElement[], submit: () => void): void {
  for (const input of inputs) {
    input.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        submit();
      }
    });
  }
}

// ---------------------------------------------------------------------------
// Create Table
// ---------------------------------------------------------------------------

export function openCreateTableModal(opts: {
  range: string;
  onConfirm: (range: string, hasHeaders: boolean) => void;
}): void {
  const { body, footer, close } = modalShell("Create Table");
  const range = textInput(opts.range);
  labeled(body, "Where is the data for your table?", range);
  const headers = checkbox(body, "My table has headers", true);
  const submit = (): void => {
    if (range.value.trim() === "") {
      range.focus();
      return;
    }
    close();
    opts.onConfirm(range.value.trim(), headers.checked);
  };
  submitOnEnter([range], submit);
  footer.append(button("Cancel", "og-btn", close), button("OK", "og-btn og-btn-primary", submit));
  range.focus();
  range.select();
}

// ---------------------------------------------------------------------------
// Conditional Formatting
// ---------------------------------------------------------------------------

export interface CFFormat {
  label: string;
  bgColor?: string;
  textColor?: string;
}

export const CF_FORMATS: readonly CFFormat[] = [
  { label: "Light Red Fill with Dark Red Text", bgColor: "#FFC7CE", textColor: "#9C0006" },
  { label: "Yellow Fill with Dark Yellow Text", bgColor: "#FFEB9C", textColor: "#9C5700" },
  { label: "Green Fill with Dark Green Text", bgColor: "#C6EFCE", textColor: "#006100" },
  { label: "Light Red Fill", bgColor: "#FFC7CE" },
  { label: "Red Text", textColor: "#9C0006" }
];

export const CF_PERIODS: ReadonlyArray<readonly [string, string]> = [
  ["yesterday", "Yesterday"],
  ["today", "Today"],
  ["tomorrow", "Tomorrow"],
  ["last7Days", "In the last 7 days"],
  ["lastWeek", "Last week"],
  ["thisWeek", "This week"],
  ["nextWeek", "Next week"],
  ["lastMonth", "Last month"],
  ["thisMonth", "This month"],
  ["nextMonth", "Next month"]
];

export type CFDialogKind =
  | "greater"
  | "less"
  | "between"
  | "equal"
  | "contains"
  | "time_period"
  | "duplicates"
  | "top_n"
  | "top_pct"
  | "bottom_n"
  | "bottom_pct"
  | "formula";

const CF_TITLES: Record<CFDialogKind, { title: string; prompt: string }> = {
  greater: { title: "Greater Than", prompt: "Format cells that are GREATER THAN:" },
  less: { title: "Less Than", prompt: "Format cells that are LESS THAN:" },
  between: { title: "Between", prompt: "Format cells that are BETWEEN:" },
  equal: { title: "Equal To", prompt: "Format cells that are EQUAL TO:" },
  contains: { title: "Text That Contains", prompt: "Format cells that contain the text:" },
  time_period: { title: "A Date Occurring", prompt: "Format cells that contain a date occurring:" },
  duplicates: { title: "Duplicate Values", prompt: "Format cells that contain duplicate values." },
  top_n: { title: "Top 10 Items", prompt: "Format cells that rank in the TOP:" },
  top_pct: { title: "Top 10%", prompt: "Format cells that rank in the TOP (percent):" },
  bottom_n: { title: "Bottom 10 Items", prompt: "Format cells that rank in the BOTTOM:" },
  bottom_pct: { title: "Bottom 10%", prompt: "Format cells that rank in the BOTTOM (percent):" },
  formula: { title: "New Formatting Rule", prompt: "Format values where this formula is true:" }
};

/** Builds the backend rule from the answers of the dialog. */
export function buildCFRule(
  kind: CFDialogKind,
  range: CFRule["range"],
  ans: { v1: number; v2: number; text: string; period: string },
  fmt: CFFormat
): CFRule {
  const rule: CFRule = { range, kind: "greater", bgColor: fmt.bgColor, textColor: fmt.textColor };
  switch (kind) {
    case "top_n":
    case "bottom_n":
    case "top_pct":
    case "bottom_pct":
      rule.kind = "top_n";
      rule.val1 = ans.v1;
      rule.bottom = kind.startsWith("bottom");
      rule.percent = kind.endsWith("pct");
      break;
    case "time_period":
      rule.kind = "time_period";
      rule.timePeriod = ans.period;
      break;
    case "contains":
    case "formula":
      rule.kind = kind;
      rule.text = ans.text;
      break;
    case "between":
      rule.kind = "between";
      rule.val1 = ans.v1;
      rule.val2 = ans.v2;
      break;
    default:
      rule.kind = kind;
      rule.val1 = ans.v1;
  }
  return rule;
}

export function openCFRuleModal(opts: {
  kind: CFDialogKind;
  onApply: (ans: { v1: number; v2: number; text: string; period: string }, fmt: CFFormat) => void;
}): void {
  const meta = CF_TITLES[opts.kind];
  const { body, footer, close } = modalShell(meta.title);
  const prompt = document.createElement("div");
  prompt.className = "og-field-label";
  prompt.textContent = meta.prompt;
  body.appendChild(prompt);

  const numeric = ["greater", "less", "equal", "between", "top_n", "top_pct", "bottom_n", "bottom_pct"];
  const isRank = opts.kind.startsWith("top_") || opts.kind.startsWith("bottom_");
  const v1 = textInput(isRank ? "10" : "", isRank ? "" : "Value");
  v1.type = numeric.includes(opts.kind) ? "number" : "text";
  const v2 = textInput("", "Value");
  v2.type = "number";
  const text = textInput("", opts.kind === "formula" ? "=$B2>1000" : "Text");
  const period = select(CF_PERIODS, "today");

  const inputs: HTMLElement[] = [];
  if (numeric.includes(opts.kind)) {
    body.appendChild(v1);
    inputs.push(v1);
  }
  if (opts.kind === "between") {
    labeled(body, "and", v2);
    inputs.push(v2);
  }
  if (opts.kind === "contains" || opts.kind === "formula") {
    body.appendChild(text);
    inputs.push(text);
  }
  if (opts.kind === "time_period") body.appendChild(period);

  const fmtSel = select(
    [...CF_FORMATS.map((f, i) => [String(i), f.label] as const), ["custom", "Custom Format..."] as const],
    "0"
  );
  labeled(body, "with", fmtSel);
  const customRow = document.createElement("div");
  customRow.style.display = "none";
  const fillIn = document.createElement("input");
  fillIn.type = "color";
  fillIn.value = "#ffc7ce";
  const textIn = document.createElement("input");
  textIn.type = "color";
  textIn.value = "#9c0006";
  customRow.append(document.createTextNode("Fill: "), fillIn, document.createTextNode("  Font color: "), textIn);
  body.appendChild(customRow);
  fmtSel.addEventListener("change", () => { customRow.style.display = fmtSel.value === "custom" ? "block" : "none"; });

  const submit = (): void => {
    const n1 = Number(v1.value);
    const n2 = Number(v2.value);
    if (numeric.includes(opts.kind) && (v1.value.trim() === "" || !Number.isFinite(n1))) {
      v1.focus();
      return;
    }
    if (opts.kind === "between" && (v2.value.trim() === "" || !Number.isFinite(n2))) {
      v2.focus();
      return;
    }
    if ((opts.kind === "contains" || opts.kind === "formula") && text.value.trim() === "") {
      text.focus();
      return;
    }
    const fmt: CFFormat | undefined =
      fmtSel.value === "custom"
        ? { label: "Custom Format", bgColor: fillIn.value, textColor: textIn.value }
        : (CF_FORMATS[Number(fmtSel.value)] ?? CF_FORMATS[0]);
    if (!fmt) return;
    close();
    opts.onApply({ v1: n1, v2: n2, text: text.value.trim(), period: period.value }, fmt);
  };
  submitOnEnter(inputs, submit);
  footer.append(button("Cancel", "og-btn", close), button("OK", "og-btn og-btn-primary", submit));
  (inputs[0] ?? fmtSel).focus();
}

// ---------------------------------------------------------------------------
// Data Validation
// ---------------------------------------------------------------------------

export function openDataValidationModal(opts: {
  initial?: ValidationRule | null;
  onApply: (rule: Omit<ValidationRule, "range">) => void;
  onClearAll?: () => void;
}): void {
  const { body, footer, close } = modalShell("Data Validation");
  const init = opts.initial ?? null;

  // Map legacy kinds onto Excel's Allow / Data pair.
  let allowInit = "any";
  let opInit = init?.operator && init.operator !== "" ? init.operator : "between";
  let f1Init = init?.formula1 ?? "";
  let f2Init = init?.formula2 ?? "";
  if (init) {
    switch (init.kind) {
      case "list":
      case "range":
        allowInit = "list";
        break;
      case "number_between":
        allowInit = "decimal";
        opInit = "between";
        f1Init = String(init.min ?? 0);
        f2Init = String(init.max ?? 0);
        break;
      case "text_len_max":
        allowInit = "text_length";
        opInit = "lessThanOrEqual";
        f1Init = String(init.max ?? 0);
        break;
      case "text_length":
        allowInit = "text_length";
        break;
      default:
        allowInit = init.kind;
    }
  }
  const listInit = init?.kind === "list" ? (init.options ?? []).join(", ") : init?.formula1 ?? "";

  const tabBar = document.createElement("div");
  tabBar.style.cssText = "display:flex;gap:2px;border-bottom:1px solid var(--og-border,#d4d4d4);margin:-4px 0 4px";
  const panes: HTMLElement[] = [];
  const tabBtns: HTMLButtonElement[] = [];
  const showTab = (i: number): void => {
    panes.forEach((p, k) => { p.style.display = k === i ? "flex" : "none"; });
    tabBtns.forEach((t, k) => {
      t.style.borderBottomColor = k === i ? "var(--og-accent,#a9561f)" : "transparent";
      t.style.fontWeight = k === i ? "600" : "400";
    });
  };
  const mkPane = (): HTMLDivElement => {
    const d = document.createElement("div");
    d.style.cssText = "display:flex;flex-direction:column;gap:8px;min-height:250px";
    return d;
  };
  const settings = mkPane();
  const input = mkPane();
  const alertPane = mkPane();
  ["Settings", "Input Message", "Error Alert"].forEach((label, i) => {
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = label;
    b.setAttribute("role", "tab");
    b.style.cssText = "padding:6px 12px;border:0;border-bottom:2px solid transparent;background:transparent;cursor:pointer;font:inherit";
    b.addEventListener("click", () => { showTab(i); });
    tabBtns.push(b);
    tabBar.appendChild(b);
  });
  panes.push(settings, input, alertPane);
  body.append(tabBar, settings, input, alertPane);

  // ── Settings ──
  const allow = select(
    [
      ["any", "Any value"],
      ["whole", "Whole number"],
      ["decimal", "Decimal"],
      ["list", "List"],
      ["date", "Date"],
      ["time", "Time"],
      ["text_length", "Text length"],
      ["custom", "Custom"]
    ],
    allowInit
  );
  labeled(settings, "Allow:", allow);
  const ignoreBlank = checkbox(settings, "Ignore blank", init?.allowBlank ?? true);
  const ignoreWrap = ignoreBlank.parentElement as HTMLElement;
  const dropdown = checkbox(settings, "In-cell dropdown", init?.hideDropdown !== true);
  const dropdownWrap = dropdown.parentElement as HTMLElement;
  const dataSel = select(
    [
      ["between", "between"],
      ["notBetween", "not between"],
      ["equal", "equal to"],
      ["notEqual", "not equal to"],
      ["greaterThan", "greater than"],
      ["lessThan", "less than"],
      ["greaterThanOrEqual", "greater than or equal to"],
      ["lessThanOrEqual", "less than or equal to"]
    ],
    opInit
  );
  const dataWrap = document.createElement("div");
  labeled(dataWrap, "Data:", dataSel);
  const v1 = textInput(f1Init);
  const v2 = textInput(f2Init);
  const v1Label = document.createElement("div");
  v1Label.className = "og-field-label";
  const v2Label = document.createElement("div");
  v2Label.className = "og-field-label";
  const valuesWrap = document.createElement("div");
  valuesWrap.append(v1Label, v1, v2Label, v2);
  const source = textInput(listInit, "Item1, Item2, Item3  or  =$A$1:$A$10");
  const sourceWrap = document.createElement("div");
  labeled(sourceWrap, "Source:", source);
  const custom = textInput(init?.kind === "custom" ? f1Init : "", "=A1>0");
  const customWrap = document.createElement("div");
  labeled(customWrap, "Formula:", custom);
  settings.append(dataWrap, valuesWrap, sourceWrap, customWrap);

  const refresh = (): void => {
    const kind = allow.value;
    const isCmp = ["whole", "decimal", "date", "time", "text_length"].includes(kind);
    dataWrap.style.display = isCmp ? "" : "none";
    valuesWrap.style.display = isCmp ? "" : "none";
    sourceWrap.style.display = kind === "list" ? "" : "none";
    dropdownWrap.style.display = kind === "list" ? "" : "none";
    customWrap.style.display = kind === "custom" ? "" : "none";
    ignoreWrap.style.display = kind === "any" ? "none" : "";
    const between = dataSel.value === "between" || dataSel.value === "notBetween";
    const isDate = kind === "date";
    const isTime = kind === "time";
    const isLen = kind === "text_length";
    const noun = isDate ? "date" : isTime ? "time" : isLen ? "length" : "value";
    const op = dataSel.value;
    v1Label.textContent = between
      ? isDate ? "Start date:" : isTime ? "Start time:" : isLen ? "Minimum length:" : "Minimum:"
      : op === "greaterThan" || op === "greaterThanOrEqual" ? `Minimum ${noun}:`
      : op === "lessThan" || op === "lessThanOrEqual" ? `Maximum ${noun}:`
      : isDate ? "Date:" : isTime ? "Time:" : isLen ? "Length:" : "Value:";
    v2Label.textContent = isDate ? "End date:" : isTime ? "End time:" : isLen ? "Maximum length:" : "Maximum:";
    v2Label.style.display = between ? "" : "none";
    v2.style.display = between ? "" : "none";
  };
  allow.addEventListener("change", refresh);
  dataSel.addEventListener("change", refresh);

  // ── Input Message ──
  const showInput = checkbox(input, "Show input message when cell is selected", true);
  const inTitle = textInput(init?.inputTitle ?? "");
  labeled(input, "Title:", inTitle);
  const inMsg = document.createElement("textarea");
  inMsg.className = "og-input";
  inMsg.rows = 5;
  inMsg.value = init?.inputMessage ?? "";
  labeled(input, "Input message:", inMsg);

  // ── Error Alert ──
  const showErr = checkbox(alertPane, "Show error alert after invalid data is entered", init?.noErrorAlert !== true);
  const style = select(
    [
      ["stop", "Stop"],
      ["warning", "Warning"],
      ["information", "Information"]
    ],
    init?.alertStyle ?? (init && !init.strict ? "warning" : "stop")
  );
  labeled(alertPane, "Style:", style);
  const errTitle = textInput(init?.errorTitle ?? "");
  labeled(alertPane, "Title:", errTitle);
  const errMsg = document.createElement("textarea");
  errMsg.className = "og-input";
  errMsg.rows = 5;
  errMsg.value = init?.errorMessage ?? "";
  errMsg.placeholder = "This value doesn't match the data validation restrictions defined for this cell.";
  labeled(alertPane, "Error message:", errMsg);

  const submit = (): void => {
    const kind = allow.value;
    const rule: Omit<ValidationRule, "range"> = {
      kind: kind as ValidationRule["kind"],
      allowBlank: ignoreBlank.checked,
      strict: !showErr.checked || style.value === "stop",
      alertStyle: style.value as "stop" | "warning" | "information",
      noErrorAlert: !showErr.checked,
      errorTitle: errTitle.value.trim() || undefined,
      errorMessage: errMsg.value.trim() || undefined,
      inputTitle: showInput.checked ? inTitle.value.trim() || undefined : undefined,
      inputMessage: showInput.checked ? inMsg.value.trim() || undefined : undefined
    };
    if (kind === "list") {
      const raw = source.value.trim();
      if (raw === "") {
        showTab(0);
        source.focus();
        return;
      }
      if (raw.startsWith("=")) rule.formula1 = raw;
      else rule.options = raw.split(",").map((x) => x.trim()).filter((x) => x.length > 0);
      rule.hideDropdown = !dropdown.checked;
    } else if (["whole", "decimal", "date", "time", "text_length"].includes(kind)) {
      const between = dataSel.value === "between" || dataSel.value === "notBetween";
      if (v1.value.trim() === "" || (between && v2.value.trim() === "")) {
        showTab(0);
        (v1.value.trim() === "" ? v1 : v2).focus();
        return;
      }
      rule.operator = dataSel.value;
      rule.formula1 = v1.value.trim();
      if (between) rule.formula2 = v2.value.trim();
    } else if (kind === "custom") {
      if (custom.value.trim() === "") {
        showTab(0);
        custom.focus();
        return;
      }
      rule.formula1 = custom.value.trim();
    }
    close();
    opts.onApply(rule);
  };
  submitOnEnter([source, v1, v2, custom, inTitle, errTitle], submit);
  const clearBtn = button("Clear All", "og-btn", () => {
    close();
    opts.onClearAll?.();
  });
  clearBtn.style.marginRight = "auto";
  footer.append(clearBtn, button("Cancel", "og-btn", close), button("OK", "og-btn og-btn-primary", submit));
  refresh();
  showTab(0);
  allow.focus();
}

// ---------------------------------------------------------------------------
// What-If Analysis → Goal Seek
// ---------------------------------------------------------------------------

export function openGoalSeekModal(opts: {
  defaultCell: string;
  onApply: (setCell: string, toValue: number, changingCell: string) => void;
}): void {
  const { body, footer, close } = modalShell("Goal Seek");
  const setCell = textInput(opts.defaultCell);
  const toValue = textInput("");
  toValue.type = "number";
  const changing = textInput("");
  labeled(body, "Set cell:", setCell);
  labeled(body, "To value:", toValue);
  labeled(body, "By changing cell:", changing);
  const submit = (): void => {
    if (setCell.value.trim() === "") {
      setCell.focus();
      return;
    }
    if (toValue.value.trim() === "" || !Number.isFinite(Number(toValue.value))) {
      toValue.focus();
      return;
    }
    if (changing.value.trim() === "") {
      changing.focus();
      return;
    }
    close();
    opts.onApply(setCell.value.trim(), Number(toValue.value), changing.value.trim());
  };
  submitOnEnter([setCell, toValue, changing], submit);
  footer.append(button("Cancel", "og-btn", close), button("OK", "og-btn og-btn-primary", submit));
  toValue.focus();
}

// ---------------------------------------------------------------------------
// Remove Duplicates
// ---------------------------------------------------------------------------

export function openRemoveDuplicatesModal(opts: {
  range: string;
  /** Column captions of the selection: the header-row texts when `hasHeaders`, else "Column X". */
  columns: (hasHeaders: boolean) => string[];
  onConfirm: (hasHeaders: boolean, columns: number[], fuzzy: boolean, thresholdPct: number) => void;
}): void {
  const { body, footer, close } = modalShell("Remove Duplicates");
  hint(body, "To delete duplicate values, select one or more columns that contain duplicates.");
  const bar = document.createElement("div");
  bar.className = "og-row";
  const list = document.createElement("div");
  list.className = "og-fmt-cat";
  list.style.maxHeight = "180px";
  list.style.overflowY = "auto";
  const headers = checkbox(body, "My data has headers", true);
  let boxes: HTMLInputElement[] = [];
  const rebuild = (): void => {
    const keep = boxes.map((b) => b.checked);
    list.textContent = "";
    boxes = opts.columns(headers.checked).map((name, i) => {
      const row = document.createElement("label");
      row.className = "og-fp-item";
      const cb = document.createElement("input");
      cb.type = "checkbox";
      cb.checked = keep[i] ?? true;
      row.append(cb, document.createTextNode(` ${name}`));
      list.appendChild(row);
      return cb;
    });
  };
  const setAll = (v: boolean): void => { for (const b of boxes) b.checked = v; };
  bar.append(button("Select All", "og-btn", () => { setAll(true); }), button("Unselect All", "og-btn", () => { setAll(false); }));
  body.append(bar, list);
  headers.addEventListener("change", rebuild);
  rebuild();
  const fuzzy = checkbox(body, "Also match similar values (fuzzy: quotes, legal forms, typos)", false);
  const threshold = textInput("85");
  threshold.type = "number";
  threshold.min = "50";
  threshold.max = "100";
  threshold.disabled = true;
  labeled(body, "Similarity threshold, %:", threshold);
  fuzzy.addEventListener("change", () => { threshold.disabled = !fuzzy.checked; });
  const submit = (): void => {
    const cols = boxes.flatMap((b, i) => (b.checked ? [i] : []));
    if (cols.length === 0) {
      hint(body, "Select at least one column.");
      return;
    }
    const pct = Number.parseFloat(threshold.value);
    close();
    opts.onConfirm(headers.checked, cols, fuzzy.checked, Number.isFinite(pct) ? pct : 85);
  };
  footer.append(button("Cancel", "og-btn", close), button("OK", "og-btn og-btn-primary", submit));
}

// ---------------------------------------------------------------------------
// Text to Columns
// ---------------------------------------------------------------------------

export interface TextToColumnsChoice {
  delimiters: string;
  consecutive: boolean;
  qualifier: string;
}

export function openTextToColumnsModal(opts: {
  range: string;
  /** First non-empty cell texts, shown as the "Data preview". */
  sample: string[];
  onConfirm: (choice: TextToColumnsChoice) => void;
}): void {
  const { body, footer, close } = modalShell("Convert Text to Columns Wizard - Step 2 of 3");
  hint(body, `Delimiters: choose the characters that separate the text in ${opts.range}.`);
  const delimiters: Array<[string, string, boolean]> = [
    ["\t", "Tab", false],
    [";", "Semicolon", false],
    [",", "Comma", true],
    [" ", "Space", false]
  ];
  const boxes = delimiters.map(([value, label, checked]) => ({ value, cb: checkbox(body, label, checked) }));
  const otherOn = checkbox(body, "Other:", false);
  const other = textInput("");
  other.maxLength = 3;
  body.appendChild(other);
  const consecutive = checkbox(body, "Treat consecutive delimiters as one", false);
  const qualifier = select([['"', '" (double quote)'], ["'", "' (single quote)"], ["", "{none}"]], '"');
  labeled(body, "Text qualifier:", qualifier);
  const preview = document.createElement("table");
  preview.className = "og-preview-table";
  const previewLabel = document.createElement("div");
  previewLabel.className = "og-field-label";
  previewLabel.textContent = "Data preview";
  body.append(previewLabel, preview);
  const current = (): TextToColumnsChoice => ({
    delimiters: boxes.filter((b) => b.cb.checked).map((b) => (b.value === "\t" ? "\t" : b.value)).join("") + (otherOn.checked ? other.value : ""),
    consecutive: consecutive.checked,
    qualifier: qualifier.value
  });
  const redraw = (): void => {
    const c = current();
    preview.textContent = "";
    for (const line of opts.sample.slice(0, 5)) {
      const parts = splitPreview(line, c);
      const tr = document.createElement("tr");
      for (const part of parts) {
        const td = document.createElement("td");
        td.textContent = part;
        td.style.border = "1px solid var(--og-border, #ccc)";
        td.style.padding = "1px 6px";
        tr.appendChild(td);
      }
      preview.appendChild(tr);
    }
  };
  for (const el of [...boxes.map((b) => b.cb), otherOn, consecutive, qualifier]) el.addEventListener("change", redraw);
  other.addEventListener("input", () => { otherOn.checked = other.value !== ""; redraw(); });
  redraw();
  const submit = (): void => {
    const c = current();
    if (c.delimiters === "") {
      other.focus();
      return;
    }
    close();
    opts.onConfirm(c);
  };
  submitOnEnter([other], submit);
  footer.append(button("Cancel", "og-btn", close), button("Finish", "og-btn og-btn-primary", submit));
}

/** Mirrors the backend splitter for the live "Data preview". */
export function splitPreview(raw: string, c: TextToColumnsChoice): string[] {
  const out: string[] = [];
  let cur = "";
  let inQ = false;
  let lastDelim = false;
  for (let i = 0; i < raw.length; i++) {
    const ch = raw.charAt(i);
    if (c.qualifier !== "" && ch === c.qualifier && (inQ || cur === "")) {
      if (inQ && raw.charAt(i + 1) === c.qualifier) {
        cur += ch;
        i++;
      } else {
        inQ = !inQ;
      }
      lastDelim = false;
    } else if (!inQ && c.delimiters.includes(ch)) {
      if (!(c.consecutive && lastDelim)) {
        out.push(cur);
        cur = "";
      }
      lastDelim = true;
    } else {
      cur += ch;
      lastDelim = false;
    }
  }
  out.push(cur);
  return out;
}

// ---------------------------------------------------------------------------
// Name Manager / New Name
// ---------------------------------------------------------------------------

export interface NameRow {
  name: string;
  value: string;
  refersTo: string;
}

/** Excel's New Name / Edit Name dialog. */
export function openEditNameModal(opts: {
  title: string;
  name: string;
  refersTo: string;
  onOk: (name: string, refersTo: string) => Promise<string | null>;
}): void {
  const { body, footer, close } = modalShell(opts.title);
  const name = textInput(opts.name);
  const scope = select([["wb", "Workbook"]], "wb");
  scope.disabled = true;
  const refers = textInput(opts.refersTo);
  const err = document.createElement("div");
  err.className = "og-field-hint";
  err.style.color = "#b42318";
  labeled(body, "Name:", name);
  labeled(body, "Scope:", scope);
  labeled(body, "Refers to:", refers);
  body.appendChild(err);
  const ok = (): void => {
    void opts.onOk(name.value.trim(), refers.value.trim()).then((msg) => {
      if (msg === null) close();
      else err.textContent = msg;
    });
  };
  submitOnEnter([name, refers], ok);
  footer.append(button("Cancel", "og-btn", close), button("OK", "og-btn og-btn-primary", ok));
  name.focus();
}

/** Excel's Name Manager: a Name / Value / Refers To / Scope list with New, Edit, Delete and Close. */
export function openNameManagerModal(opts: {
  load: () => Promise<NameRow[]>;
  onSave: (oldName: string | null, name: string, refersTo: string) => Promise<string | null>;
  onDelete: (name: string) => Promise<void>;
  defaultRefersTo: string;
}): void {
  const { body, footer, close } = modalShell("Name Manager");
  const bar = document.createElement("div");
  bar.className = "og-row";
  const table = document.createElement("table");
  table.className = "og-preview-table";
  table.style.width = "100%";
  const wrap = document.createElement("div");
  wrap.style.maxHeight = "260px";
  wrap.style.overflowY = "auto";
  wrap.appendChild(table);
  let rows: NameRow[] = [];
  let selected = -1;
  const edit = (): void => {
    const r = rows[selected];
    if (!r) return;
    openEditNameModal({
      title: "Edit Name",
      name: r.name,
      refersTo: r.refersTo,
      onOk: async (n, ref) => {
        const msg = await opts.onSave(r.name, n, ref);
        if (msg === null) await reload();
        return msg;
      }
    });
  };
  const draw = (): void => {
    table.textContent = "";
    const head = document.createElement("tr");
    for (const h of ["Name", "Value", "Refers To", "Scope"]) {
      const th = document.createElement("th");
      th.textContent = h;
      th.style.textAlign = "left";
      th.style.padding = "2px 8px";
      head.appendChild(th);
    }
    table.appendChild(head);
    rows.forEach((r, i) => {
      const tr = document.createElement("tr");
      tr.style.cursor = "pointer";
      if (i === selected) tr.style.background = "var(--og-accent-soft, #fde7d9)";
      for (const t of [r.name, r.value, r.refersTo, "Workbook"]) {
        const td = document.createElement("td");
        td.textContent = t;
        td.style.padding = "2px 8px";
        tr.appendChild(td);
      }
      tr.addEventListener("click", () => { selected = i; draw(); });
      tr.addEventListener("dblclick", edit);
      table.appendChild(tr);
    });
  };
  async function reload(): Promise<void> {
    rows = await opts.load();
    if (selected >= rows.length) selected = -1;
    draw();
  }
  const add = (): void => {
    openEditNameModal({
      title: "New Name",
      name: "",
      refersTo: opts.defaultRefersTo,
      onOk: async (n, ref) => {
        const msg = await opts.onSave(null, n, ref);
        if (msg === null) await reload();
        return msg;
      }
    });
  };
  const del = (): void => {
    const r = rows[selected];
    if (!r) return;
    void opts.onDelete(r.name).then(reload);
  };
  bar.append(button("New…", "og-btn", add), button("Edit…", "og-btn", edit), button("Delete", "og-btn", del));
  body.append(bar, wrap);
  footer.append(button("Close", "og-btn og-btn-primary", close));
  void reload();
}

// ---------------------------------------------------------------------------
// Protect Sheet / Unprotect Sheet
// ---------------------------------------------------------------------------


const PROTECT_ITEMS: ReadonlyArray<readonly [keyof SheetProtectionOptions, string]> = [
  ["formatCells", "Format cells"],
  ["formatColumns", "Format columns"],
  ["formatRows", "Format rows"],
  ["insertColumns", "Insert columns"],
  ["insertRows", "Insert rows"],
  ["insertHyperlinks", "Insert hyperlinks"],
  ["deleteColumns", "Delete columns"],
  ["deleteRows", "Delete rows"],
  ["sort", "Sort"],
  ["autoFilter", "Use AutoFilter"],
  ["pivotTables", "Use PivotTable and PivotChart"],
  ["objects", "Edit objects"],
  ["scenarios", "Edit scenarios"]
];

function passwordInput(): HTMLInputElement {
  const el = textInput("");
  el.type = "password";
  el.autocomplete = "off";
  return el;
}

/** Excel's Protect Sheet dialog: password plus the list of actions still allowed to all users. */
export function openProtectSheetModal(opts: {
  initial?: SheetProtectionOptions;
  onProtect: (password: string, options: SheetProtectionOptions) => void;
}): void {
  const { body, footer, close } = modalShell("Protect Sheet");
  const pw = passwordInput();
  labeled(body, "Password to unprotect sheet (optional):", pw);
  const label = document.createElement("div");
  label.className = "og-field-label";
  label.textContent = "Allow all users of this worksheet to:";
  body.appendChild(label);
  const init = opts.initial ?? {};
  const selLocked = checkbox(body, "Select locked cells", !(init.noSelectLocked ?? false));
  const selUnlocked = checkbox(body, "Select unlocked cells", !(init.noSelectUnlocked ?? false));
  const boxes = PROTECT_ITEMS.map(([key, text]) => ({ key, cb: checkbox(body, text, init[key] ?? false) }));
  const ok = (): void => {
    const options: SheetProtectionOptions = {
      noSelectLocked: !selLocked.checked,
      noSelectUnlocked: !selUnlocked.checked
    };
    for (const { key, cb } of boxes) options[key] = cb.checked;
    const password = pw.value;
    if (password === "") {
      close();
      opts.onProtect("", options);
      return;
    }
    // Excel asks to type the password a second time.
    close();
    openPasswordPromptModal({
      title: "Confirm Password",
      label: "Reenter password to proceed:",
      onSubmit: (again) => {
        if (again !== password) return "Confirmation password is not identical.";
        opts.onProtect(password, options);
        return null;
      }
    });
  };
  submitOnEnter([pw], ok);
  footer.append(button("Cancel", "og-btn", close), button("OK", "og-btn og-btn-primary", ok));
  pw.focus();
}

/** A one-field password prompt. `onSubmit` returns an error text to keep the dialog open, or null to close. */
export function openPasswordPromptModal(opts: {
  title: string;
  label: string;
  onSubmit: (password: string) => string | null | Promise<string | null>;
}): void {
  const { body, footer, close } = modalShell(opts.title);
  const pw = passwordInput();
  labeled(body, opts.label, pw);
  const err = document.createElement("div");
  err.className = "og-field-hint";
  err.style.color = "#b42318";
  body.appendChild(err);
  const ok = (): void => {
    void Promise.resolve(opts.onSubmit(pw.value)).then((msg) => {
      if (msg === null) close();
      else err.textContent = msg;
    });
  };
  submitOnEnter([pw], ok);
  footer.append(button("Cancel", "og-btn", close), button("OK", "og-btn og-btn-primary", ok));
  pw.focus();
}

// ---------------------------------------------------------------------------
// Move or Copy (sheet)
// ---------------------------------------------------------------------------

export function openMoveCopySheetModal(opts: {
  sheetName: string;
  others: ReadonlyArray<{ id: string; name: string }>;
  onConfirm: (beforeId: string, copy: boolean) => void;
}): void {
  const { body, footer, close } = modalShell("Move or Copy");
  hint(body, `Move selected sheet: ${opts.sheetName}`);
  const book = select([["this", "(this book)"]], "this");
  book.disabled = true;
  labeled(body, "To book:", book);
  const list = select([...opts.others.map((o) => [o.id, o.name] as const), ["", "(move to end)"] as const], "");
  list.size = Math.min(8, opts.others.length + 1);
  labeled(body, "Before sheet:", list);
  const copy = checkbox(body, "Create a copy", false);
  const ok = (): void => {
    close();
    opts.onConfirm(list.value, copy.checked);
  };
  footer.append(button("Cancel", "og-btn", close), button("OK", "og-btn og-btn-primary", ok));
}

// ---------------------------------------------------------------------------
// Paste Special
// ---------------------------------------------------------------------------

export interface PasteSpecialChoice {
  what: "all" | "formulas" | "values" | "formats" | "colwidths";
  operation: "none" | "add" | "subtract" | "multiply" | "divide";
  skipBlanks: boolean;
  transpose: boolean;
}

function radioGroup<T extends string>(
  body: HTMLElement,
  title: string,
  name: string,
  items: ReadonlyArray<readonly [T, string]>,
  initial: T
): () => T {
  const label = document.createElement("div");
  label.className = "og-field-label";
  label.textContent = title;
  body.appendChild(label);
  let chosen = initial;
  for (const [value, text] of items) {
    const row = document.createElement("label");
    row.className = "og-fp-item";
    const radio = document.createElement("input");
    radio.type = "radio";
    radio.name = name;
    radio.checked = value === initial;
    radio.addEventListener("change", () => { chosen = value; });
    row.append(radio, document.createTextNode(` ${text}`));
    body.appendChild(row);
  }
  return () => chosen;
}

/** Excel's Paste Special dialog: Paste (what), Operation, Skip blanks, Transpose. */
export function openPasteSpecialModal(onChoose: (c: PasteSpecialChoice) => void): void {
  const { body, footer, close } = modalShell("Paste Special");
  const what = radioGroup<PasteSpecialChoice["what"]>(body, "Paste", "og-ps-what", [
    ["all", "All"],
    ["formulas", "Formulas"],
    ["values", "Values"],
    ["formats", "Formats"],
    ["colwidths", "Column widths"]
  ], "all");
  const operation = radioGroup<PasteSpecialChoice["operation"]>(body, "Operation", "og-ps-op", [
    ["none", "None"],
    ["add", "Add"],
    ["subtract", "Subtract"],
    ["multiply", "Multiply"],
    ["divide", "Divide"]
  ], "none");
  const skip = checkbox(body, "Skip blanks", false);
  const transpose = checkbox(body, "Transpose", false);
  const ok = (): void => {
    close();
    onChoose({ what: what(), operation: operation(), skipBlanks: skip.checked, transpose: transpose.checked });
  };
  footer.append(button("Cancel", "og-btn", close), button("OK", "og-btn og-btn-primary", ok));
}

// ---------------------------------------------------------------------------
// Go To / Go To Special
// ---------------------------------------------------------------------------

export const GO_TO_SPECIAL_KINDS: ReadonlyArray<readonly [string, string]> = [
  ["comments", "Comments"],
  ["constants", "Constants"],
  ["formulas", "Formulas"],
  ["blanks", "Blanks"],
  ["conditional", "Conditional formats"],
  ["validation", "Data validation"],
  ["visible", "Visible cells only"],
  ["rowDiffs", "Row differences"],
  ["colDiffs", "Column differences"],
  ["numbers", "Constants / formulas: Numbers"],
  ["text", "Constants / formulas: Text"],
  ["errors", "Constants / formulas: Errors"]
];

/** Excel's Go To dialog: a list of defined names, a Reference box, OK / Cancel and a Special… button. */
export function openGoToModal(opts: {
  names: ReadonlyArray<{ name: string; refersTo: string }>;
  lastReference: string;
  onGo: (reference: string) => void;
  onSpecial: (kind: string) => void;
}): void {
  const { body, footer, close } = modalShell("Go To");
  const label = document.createElement("div");
  label.className = "og-field-label";
  label.textContent = "Go to:";
  const list = document.createElement("div");
  list.className = "og-fmt-cat";
  list.style.maxHeight = "150px";
  list.style.overflowY = "auto";
  const ref = textInput(opts.lastReference);
  for (const n of opts.names) {
    const row = document.createElement("div");
    row.className = "og-fp-item";
    row.textContent = n.name;
    row.style.cursor = "pointer";
    row.addEventListener("click", () => { ref.value = n.name; });
    row.addEventListener("dblclick", () => { close(); opts.onGo(n.name); });
    list.appendChild(row);
  }
  if (opts.names.length > 0) body.append(label, list);
  labeled(body, "Reference:", ref);
  const go = (): void => {
    const v = ref.value.trim();
    if (v === "") return;
    close();
    opts.onGo(v);
  };
  submitOnEnter([ref], go);
  const special = button("Special…", "og-btn", () => {
    close();
    openGoToSpecialModal(opts.onSpecial);
  });
  footer.append(special, button("Cancel", "og-btn", close), button("OK", "og-btn og-btn-primary", go));
  ref.focus();
  ref.select();
}

export function openGoToSpecialModal(onPick: (kind: string) => void): void {
  const { body, footer, close } = modalShell("Go To Special");
  const label = document.createElement("div");
  label.className = "og-field-label";
  label.textContent = "Select";
  body.appendChild(label);
  let chosen = "comments";
  for (const [kind, text] of GO_TO_SPECIAL_KINDS) {
    const row = document.createElement("label");
    row.className = "og-fp-item";
    const radio = document.createElement("input");
    radio.type = "radio";
    radio.name = "og-goto-special";
    radio.checked = kind === chosen;
    radio.addEventListener("change", () => { chosen = kind; });
    row.append(radio, document.createTextNode(` ${text}`));
    body.appendChild(row);
  }
  const ok = (): void => {
    close();
    onPick(chosen);
  };
  footer.append(button("Cancel", "og-btn", close), button("OK", "og-btn og-btn-primary", ok));
}

// ---------------------------------------------------------------------------
// Create PivotTable
// ---------------------------------------------------------------------------

export function openCreatePivotModal(opts: {
  range: string;
  /** Called with the source range and, for "Existing Worksheet", the typed location (e.g. "Sheet1!$H$2"). */
  onConfirm: (range: string, location?: string) => void;
}): void {
  const { body, footer, close } = modalShell("Create PivotTable");
  const range = textInput(opts.range);
  labeled(body, "Select a table or range:", range);
  const where = radioGroup<"new" | "existing">(
    body,
    "Choose where you want the PivotTable to be placed",
    "og-pivot-where",
    [["new", "New Worksheet"], ["existing", "Existing Worksheet"]],
    "new"
  );
  const location = textInput("");
  location.placeholder = "Location, e.g. Sheet1!$H$2";
  labeled(body, "Location:", location);
  location.disabled = true;
  body.querySelectorAll<HTMLInputElement>("input[name='og-pivot-where']").forEach((r) => {
    r.addEventListener("change", () => {
      location.disabled = where() !== "existing";
      if (!location.disabled) location.focus();
    });
  });
  const submit = (): void => {
    if (range.value.trim() === "") {
      range.focus();
      return;
    }
    if (where() === "existing" && location.value.trim() === "") {
      location.focus();
      return;
    }
    close();
    opts.onConfirm(range.value.trim(), where() === "existing" ? location.value.trim() : undefined);
  };
  submitOnEnter([range, location], submit);
  footer.append(button("Cancel", "og-btn", close), button("OK", "og-btn og-btn-primary", submit));
  range.focus();
  range.select();
}
