import { getFormulaDescription } from "./FormulaCatalog";
import { getActiveFormulaHintParts, getFormulaSignature, hasFormulaSignature, parseSignatureParams } from "./FormulaSignatures";

export interface AutocompleteTable {
  name: string;
  columns?: readonly string[];
}

export interface AutocompleteContext {
  definedNames?: readonly string[];
  tables?: readonly (AutocompleteTable | string)[];
  sheetNames?: readonly string[];
}

export type AutocompleteKind = "function" | "name" | "table" | "column" | "sheet";

export interface AutocompleteMatch {
  name: string;
  /** Number of leading characters of `name` that match what the user typed (for bold highlighting). */
  hit: number;
  kind?: AutocompleteKind;
  insertText?: string;
  description?: string;
  signature?: string;
}

export interface AutocompleteToken {
  /** Start offset of the word being typed. */
  start: number;
  /** The word being typed. */
  word: string;
  /** Token mode when completing quoted sheet names or structured table columns. */
  mode?: "sheet" | "column";
  /** Owning table name when `mode === "column"`. */
  tableName?: string;
}

const MAX_ITEMS = 10;
/** Everyday functions float to the top of the suggestions, like the ones people reach for most. */
const COMMON = [
  "SUM", "AVERAGE", "COUNT", "COUNTA", "IF", "IFERROR", "VLOOKUP", "XLOOKUP", "INDEX", "MATCH", "SUMIF", "SUMIFS",
  "COUNTIF", "COUNTIFS", "AVERAGEIF", "MAX", "MIN", "ROUND", "CONCAT", "TEXT", "TODAY", "AND", "OR", "FILTER", "SORT",
  "UNIQUE", "LEFT", "RIGHT", "MID", "LEN", "TRIM", "DATE", "NOW"
];
const COMMON_RANK = new Map(COMMON.map((n, i) => [n, i]));
const rank = (n: string): number => COMMON_RANK.get(n) ?? COMMON.length;
const CELL_REF = /^\$?[A-Za-z]{1,3}\$?\d+$/;

const KIND_LABELS: Record<AutocompleteKind, string> = {
  function: "Function",
  name: "Defined name",
  table: "Excel table",
  column: "Table column",
  sheet: "Worksheet"
};

const KIND_BADGES: Record<AutocompleteKind, string> = {
  function: "fx",
  name: "nm",
  table: "tb",
  column: "cl",
  sheet: "sh"
};

function formatSheetInsert(name: string): string {
  const isSimple = /^[A-Za-z_][A-Za-z0-9_]*$/.test(name) && !CELL_REF.test(name);
  return isSimple ? `${name}!` : `'${name.replace(/'/g, "''")}'!`;
}

/** Finds the autocomplete token right before the caret in a formula, or null when none is being typed. */
export function findAutocompleteToken(text: string, caret: number): AutocompleteToken | null {
  if (!text.startsWith("=")) return null;
  const before = text.slice(0, caret);
  // Inside a string literal: no suggestions.
  if (((before.match(/"/g) ?? []).length & 1) === 1) return null;

  const sheetMatch = /(?:^=|[(,;+\-*/^&<>=:{\s])'((?:[^'\n]|'')*)$/.exec(before);
  if (sheetMatch) {
    const word = sheetMatch[1] ?? "";
    return { start: before.length - word.length, word, mode: "sheet" };
  }

  const colMatch = /(?:^=|[(,;+\-*/^&<>=:{\s])([A-Za-z_][A-Za-z0-9_.]*)\[([^\]\n[]*)$/.exec(before);
  if (colMatch && colMatch[1]) {
    const word = colMatch[2] ?? "";
    return {
      start: before.length - word.length,
      word,
      mode: "column",
      tableName: colMatch[1]
    };
  }

  const m = /(?:^=|[(,;+\-*/^&<>=:{\s])([A-Za-z_][A-Za-z0-9_.]*)$/.exec(before);
  if (!m || !m[1]) return null;
  const word = m[1];
  if (CELL_REF.test(word)) return null;
  return { start: before.length - word.length, word };
}

/** Names starting with the word first (alphabetical), then names that merely contain it. */
export function matchFunctions(names: readonly string[], word: string, limit = MAX_ITEMS): AutocompleteMatch[] {
  const up = word.toUpperCase();
  const starts: AutocompleteMatch[] = [];
  const contains: AutocompleteMatch[] = [];
  for (const name of names) {
    if (name.startsWith(up)) starts.push({ name, hit: up.length });
    else if (up.length >= 2 && name.includes(up)) contains.push({ name, hit: 0 });
  }
  starts.sort((a, b) => rank(a.name) - rank(b.name) || a.name.length - b.name.length || a.name.localeCompare(b.name));
  contains.sort((a, b) => a.name.localeCompare(b.name));
  return [...starts, ...contains].slice(0, limit);
}

function matchScopedList(
  items: readonly string[],
  word: string,
  buildMatch: (item: string, hit: number) => AutocompleteMatch,
  limit = MAX_ITEMS
): AutocompleteMatch[] {
  const up = word.toUpperCase();
  if (up.length === 0) {
    return items.slice(0, limit).map((item) => buildMatch(item, 0));
  }
  const starts: AutocompleteMatch[] = [];
  const contains: AutocompleteMatch[] = [];
  for (const item of items) {
    const itemUp = item.toUpperCase();
    if (itemUp.startsWith(up)) starts.push(buildMatch(item, up.length));
    else if (up.length >= 2 && itemUp.includes(up)) contains.push(buildMatch(item, 0));
  }
  starts.sort((a, b) => a.name.length - b.name.length || a.name.localeCompare(b.name));
  contains.sort((a, b) => a.name.localeCompare(b.name));
  return [...starts, ...contains].slice(0, limit);
}

function matchFormulaItems(
  names: readonly string[],
  token: AutocompleteToken,
  ctx?: AutocompleteContext,
  limit = MAX_ITEMS
): AutocompleteMatch[] {
  if (token.mode === "sheet") {
    const query = token.word.replace(/''/g, "'");
    return matchScopedList(
      ctx?.sheetNames ?? [],
      query,
      (sheet, hit) => ({
        name: sheet,
        hit,
        kind: "sheet",
        insertText: formatSheetInsert(sheet),
        description: KIND_LABELS.sheet
      }),
      limit
    );
  }

  if (token.mode === "column") {
    const target = (token.tableName ?? "").toUpperCase();
    const tables = (ctx?.tables ?? []).map((t) => (typeof t === "string" ? { name: t } : t));
    const table = tables.find((t) => t.name.toUpperCase() === target);
    return matchScopedList(
      table?.columns ?? [],
      token.word,
      (col, hit) => ({
        name: col,
        hit,
        kind: "column",
        insertText: `${col}]`,
        description: KIND_LABELS.column
      }),
      limit
    );
  }

  const up = token.word.toUpperCase();
  const starts: AutocompleteMatch[] = [];
  const contains: AutocompleteMatch[] = [];
  const pushMatch = (m: AutocompleteMatch, isStart: boolean): void => {
    if (isStart) starts.push(m);
    else contains.push(m);
  };

  for (const fn of names) {
    const fnUp = fn.toUpperCase();
    const desc = getFormulaDescription(fn);
    const sig = hasFormulaSignature(fn) ? getFormulaSignature(fn) : undefined;
    if (fnUp.startsWith(up)) {
      pushMatch({ name: fn, hit: up.length, kind: "function", description: desc, signature: sig }, true);
    } else if (up.length >= 2 && fnUp.includes(up)) {
      pushMatch({ name: fn, hit: 0, kind: "function", description: desc, signature: sig }, false);
    }
  }

  for (const defName of ctx?.definedNames ?? []) {
    const defUp = defName.toUpperCase();
    if (defUp.startsWith(up)) {
      pushMatch({ name: defName, hit: up.length, kind: "name", insertText: defName, description: KIND_LABELS.name }, true);
    } else if (up.length >= 2 && defUp.includes(up)) {
      pushMatch({ name: defName, hit: 0, kind: "name", insertText: defName, description: KIND_LABELS.name }, false);
    }
  }

  for (const rawTbl of ctx?.tables ?? []) {
    const tblName = typeof rawTbl === "string" ? rawTbl : rawTbl.name;
    const tblUp = tblName.toUpperCase();
    if (tblUp.startsWith(up)) {
      pushMatch({ name: tblName, hit: up.length, kind: "table", insertText: tblName, description: KIND_LABELS.table }, true);
    } else if (up.length >= 2 && tblUp.includes(up)) {
      pushMatch({ name: tblName, hit: 0, kind: "table", insertText: tblName, description: KIND_LABELS.table }, false);
    }
  }

  starts.sort((a, b) => {
    const ra = a.kind === "function" ? rank(a.name.toUpperCase()) : COMMON.length;
    const rb = b.kind === "function" ? rank(b.name.toUpperCase()) : COMMON.length;
    return ra - rb || a.name.length - b.name.length || a.name.localeCompare(b.name);
  });
  contains.sort((a, b) => a.name.localeCompare(b.name));
  return [...starts, ...contains].slice(0, limit);
}

type Field = HTMLInputElement | HTMLTextAreaElement;

/**
 * Excel-style formula suggestions while typing. One popup is shared by every attached field
 * (the formula bar and the in-cell editor). Up/Down choose, Tab or Enter insert, Esc closes.
 */
export class FormulaAutocomplete {
  private readonly popup: HTMLDivElement;
  private readonly snippetTip: HTMLDivElement;
  private field: Field | null = null;
  private matches: AutocompleteMatch[] = [];
  private token: AutocompleteToken | null = null;
  private selected = 0;

  private snippetField: Field | null = null;
  private snippetFnName = "";
  private snippetArgs: string[] = [];
  private snippetIndex = 0;
  private snippetOpenPos = -1;

  constructor(
    private readonly getNames: () => readonly string[],
    private readonly isEnabled: () => boolean,
    private readonly getContext?: () => AutocompleteContext,
    private readonly onTipChange?: () => void
  ) {
    this.popup = document.createElement("div");
    this.popup.className = "og-autocomplete";
    this.popup.setAttribute("role", "listbox");
    this.popup.style.display = "none";
    // Keep focus in the field when the popup is clicked.
    this.popup.addEventListener("mousedown", (e) => { e.preventDefault(); });
    document.body.appendChild(this.popup);

    this.snippetTip = document.createElement("div");
    this.snippetTip.className = "og-ac-snippet-tip";
    this.snippetTip.setAttribute("role", "status");
    this.snippetTip.style.display = "none";
    this.snippetTip.style.position = "fixed";
    this.snippetTip.style.zIndex = "1200";
    this.snippetTip.addEventListener("mousedown", (e) => { e.preventDefault(); });
    document.body.appendChild(this.snippetTip);
  }

  attach(field: Field): void {
    field.addEventListener("input", () => { this.update(field); });
    field.addEventListener("click", () => { this.update(field); });
    field.addEventListener("keyup", (e) => {
      const k = (e as KeyboardEvent).key;
      if (k === "ArrowLeft" || k === "ArrowRight" || k === "Home" || k === "End") {
        this.updateSnippet(field);
      }
    });
    field.addEventListener("blur", () => { this.hide(); });
    // Capture phase: runs before the field's own Enter/Tab/arrow handlers.
    field.addEventListener("keydown", ((e: KeyboardEvent) => { this.onKeyDown(field, e); }) as EventListener, true);
  }

  hide(): void {
    this.hidePopup();
    this.hideSnippet();
  }

  isOpen(): boolean {
    return this.popup.style.display !== "none";
  }

  private hidePopup(): void {
    this.popup.style.display = "none";
    this.matches = [];
    this.token = null;
    this.field = null;
  }

  private hideSnippet(): void {
    this.snippetTip.style.display = "none";
    this.snippetTip.replaceChildren();
    this.snippetField = null;
    this.snippetFnName = "";
    this.snippetArgs = [];
    this.snippetIndex = 0;
    this.snippetOpenPos = -1;
    this.onTipChange?.();
  }

  /** True while the argument tooltip below the field is visible (the formula-bar hint then stays hidden). */
  isTipOpen(): boolean {
    return this.snippetTip.style.display !== "none";
  }

  private isSnippetActive(field: Field): boolean {
    return this.snippetField === field && this.snippetTip.style.display !== "none" && this.snippetArgs.length > 0;
  }

  private update(field: Field): void {
    if (!this.isEnabled() || field.selectionStart !== field.selectionEnd) {
      this.hide();
      return;
    }
    const caret = field.selectionStart ?? field.value.length;
    this.updateSnippet(field);

    const token = findAutocompleteToken(field.value, caret);
    if (!token) {
      this.hidePopup();
      return;
    }
    const matches = matchFormulaItems(this.getNames(), token, this.getContext?.());
    const only = matches[0];
    const nextChar = field.value[token.start + token.word.length];
    const alreadyComplete =
      matches.length === 1 &&
      only !== undefined &&
      only.name.toUpperCase() === token.word.toUpperCase() &&
      ((only.kind === "function" && nextChar === "(") ||
        (only.kind === "column" && nextChar === "]") ||
        (only.kind === "sheet" && nextChar === "'"));
    if (matches.length === 0 || alreadyComplete) {
      this.hidePopup();
      return;
    }
    this.field = field;
    this.token = token;
    this.matches = matches;
    this.selected = 0;
    this.render();
  }

  private render(): void {
    const field = this.field;
    if (!field) return;
    this.popup.replaceChildren();

    const body = document.createElement("div");
    body.className = "og-ac-body";
    body.style.display = "flex";
    body.style.flexDirection = "row";
    body.style.alignItems = "stretch";

    const list = document.createElement("div");
    list.className = "og-ac-list";
    list.style.flex = "1 1 auto";
    list.style.minWidth = "180px";
    list.style.maxHeight = "260px";
    list.style.overflowY = "auto";

    this.matches.forEach((m, i) => {
      const kind = m.kind ?? "function";
      const row = document.createElement("div");
      row.className = `og-ac-item${i === this.selected ? " selected" : ""}`;
      row.setAttribute("role", "option");

      const fx = document.createElement("span");
      fx.className = "og-ac-fx";
      fx.textContent = KIND_BADGES[kind];

      const name = document.createElement("span");
      name.className = "og-ac-name";
      if (m.hit > 0) {
        const b = document.createElement("b");
        b.textContent = m.name.slice(0, m.hit);
        name.append(b, document.createTextNode(m.name.slice(m.hit)));
      } else {
        name.textContent = m.name;
      }

      const desc = document.createElement("span");
      desc.className = "og-ac-desc";
      desc.textContent = m.description ?? getFormulaDescription(m.name);

      row.append(fx, name, desc);
      row.addEventListener("mousedown", (e) => {
        e.preventDefault();
        this.selected = i;
        this.accept();
      });
      row.addEventListener("mousemove", () => {
        if (this.selected === i) return;
        this.selected = i;
        this.highlight();
      });
      list.appendChild(row);
    });

    const detail = document.createElement("div");
    detail.className = "og-ac-detail";
    detail.style.flex = "0 0 210px";
    detail.style.padding = "8px 10px";
    detail.style.borderLeft = "1px solid var(--og-border, #e2e8f0)";
    detail.style.display = "flex";
    detail.style.flexDirection = "column";
    detail.style.gap = "4px";
    this.renderDetail(detail, this.matches[this.selected]);

    body.append(list, detail);
    this.popup.appendChild(body);

    this.popup.style.display = "block";
    placeNear(this.popup, field.getBoundingClientRect());
  }

  private renderDetail(detail: HTMLElement, match: AutocompleteMatch | undefined): void {
    detail.replaceChildren();
    if (!match) return;
    const kind = match.kind ?? "function";

    const head = document.createElement("div");
    head.className = "og-ac-detail-head";
    head.style.display = "flex";
    head.style.alignItems = "center";
    head.style.justifyContent = "space-between";
    head.style.gap = "6px";

    const title = document.createElement("span");
    title.className = "og-ac-detail-title";
    title.style.fontWeight = "600";
    title.textContent = match.name;

    const badge = document.createElement("span");
    badge.className = "og-ac-detail-badge";
    badge.style.fontSize = "10px";
    badge.style.opacity = "0.8";
    badge.textContent = KIND_LABELS[kind];

    head.append(title, badge);
    detail.appendChild(head);

    const sigText = match.signature ?? (kind === "function" && hasFormulaSignature(match.name) ? getFormulaSignature(match.name) : "");
    if (sigText) {
      const sig = document.createElement("div");
      sig.className = "og-ac-sig";
      sig.textContent = sigText;
      detail.appendChild(sig);
    }

    const descText = match.description || (kind === "function" ? getFormulaDescription(match.name) : KIND_LABELS[kind]);
    if (descText) {
      const desc = document.createElement("div");
      desc.className = "og-ac-detail-desc";
      desc.style.fontSize = "11px";
      desc.style.lineHeight = "1.35";
      desc.textContent = descText;
      detail.appendChild(desc);
    }
  }

  private highlight(): void {
    const rows = this.popup.querySelectorAll(".og-ac-item");
    rows.forEach((row, i) => { row.classList.toggle("selected", i === this.selected); });
    const detail = this.popup.querySelector<HTMLElement>(".og-ac-detail");
    if (detail) this.renderDetail(detail, this.matches[this.selected]);
    rows[this.selected]?.scrollIntoView({ block: "nearest" });
  }

  private onKeyDown(field: Field, e: KeyboardEvent): void {
    if (e.isComposing) return;
    const stop = (): void => {
      e.preventDefault();
      e.stopImmediatePropagation();
    };

    if (this.isOpen() && this.field === field) {
      switch (e.key) {
        case "ArrowDown":
          stop();
          this.selected = (this.selected + 1) % this.matches.length;
          this.highlight();
          break;
        case "ArrowUp":
          stop();
          this.selected = (this.selected - 1 + this.matches.length) % this.matches.length;
          this.highlight();
          break;
        case "Tab":
          stop();
          this.accept();
          break;
        case "Enter":
          // Enter inserts the highlighted item only after the user navigated the list; otherwise it commits.
          if (this.selected > 0 || e.altKey) {
            stop();
            this.accept();
          } else {
            this.hide();
          }
          break;
        case "Escape":
          stop();
          this.hidePopup();
          break;
        default:
          break;
      }
      return;
    }

    if (this.isSnippetActive(field)) {
      if (e.key === "Tab") {
        stop();
        this.stepSnippet(field, e.shiftKey);
      } else if (e.key === "Escape") {
        stop();
        this.hideSnippet();
      }
    }
  }

  private accept(): void {
    const field = this.field;
    const token = this.token;
    const match = this.matches[this.selected];
    if (!field || !token || !match) return;

    const kind = match.kind ?? "function";
    const end = token.start + token.word.length;
    let replaceStart = token.start;
    let replaceEnd = end;
    let insert = "";
    let caret = 0;

    if (kind === "function") {
      const hasParen = field.value[end] === "(";
      insert = hasParen ? match.name : `${match.name}(`;
      caret = token.start + match.name.length + 1;
    } else if (kind === "column") {
      const hasCloseBracket = field.value[end] === "]";
      insert = hasCloseBracket ? match.name : `${match.name}]`;
      caret = token.start + match.name.length + 1;
    } else if (kind === "sheet") {
      if (field.value[token.start - 1] === "'") {
        replaceStart = token.start - 1;
      }
      insert = match.insertText ?? formatSheetInsert(match.name);
      if (field.value[end] === "'" && field.value[end + 1] === "!") {
        replaceEnd = end + 2;
      } else if (field.value[end] === "!") {
        replaceEnd = end + 1;
      }
      caret = replaceStart + insert.length;
    } else {
      insert = match.insertText ?? match.name;
      caret = token.start + insert.length;
    }

    field.value = field.value.slice(0, replaceStart) + insert + field.value.slice(replaceEnd);
    field.setSelectionRange(caret, caret);
    this.hidePopup();

    if (kind === "function") {
      this.activateSnippet(field, match.name, token.start + match.name.length);
    } else {
      this.hideSnippet();
    }

    field.focus();
    field.dispatchEvent(new Event("input", { bubbles: true }));
  }

  private activateSnippet(field: Field, fnName: string, openPos: number): void {
    if (!hasFormulaSignature(fnName)) {
      this.hideSnippet();
      return;
    }
    const sig = getFormulaSignature(fnName);
    const args = parseSignatureParams(sig);
    if (args.length === 0) {
      this.hideSnippet();
      return;
    }
    this.snippetField = field;
    this.snippetFnName = fnName.toUpperCase();
    this.snippetArgs = args;
    this.snippetIndex = 0;
    this.snippetOpenPos = openPos;
    this.renderSnippet(field);
  }

  private renderSnippet(field: Field): void {
    this.snippetTip.replaceChildren();
    const open = document.createElement("span");
    open.className = "og-ac-snippet-fn";
    open.textContent = `${this.snippetFnName}(`;
    this.snippetTip.appendChild(open);

    this.snippetArgs.forEach((arg, i) => {
      if (i > 0) this.snippetTip.appendChild(document.createTextNode(", "));
      const span = document.createElement("span");
      const active = i === this.snippetIndex;
      span.className = `og-ac-snippet-arg${active ? " active" : ""}`;
      if (active) {
        const strong = document.createElement("strong");
        strong.textContent = arg;
        span.appendChild(strong);
      } else {
        span.textContent = arg;
      }
      this.snippetTip.appendChild(span);
    });

    const close = document.createElement("span");
    close.className = "og-ac-snippet-fn";
    close.textContent = ")";
    this.snippetTip.appendChild(close);

    this.snippetTip.style.display = "block";
    placeNear(this.snippetTip, field.getBoundingClientRect());
    this.onTipChange?.();
  }

  private updateSnippet(field: Field): void {
    if (this.snippetField !== field || this.snippetArgs.length === 0) return;
    if (field.selectionStart !== field.selectionEnd) {
      this.hideSnippet();
      return;
    }
    const caret = field.selectionStart ?? field.value.length;
    if (caret <= this.snippetOpenPos) {
      this.hideSnippet();
      return;
    }
    const parts = getActiveFormulaHintParts(field.value, caret);
    if (!parts || parts.fnName.toUpperCase() !== this.snippetFnName) {
      this.hideSnippet();
      return;
    }
    this.snippetIndex = Math.min(parts.activeIdx, this.snippetArgs.length - 1);
    this.renderSnippet(field);
  }

  private stepSnippet(field: Field, reverse: boolean): void {
    const caret = field.selectionStart ?? field.value.length;
    if (reverse) {
      if (this.snippetIndex <= 0) return;
      const prevSep = this.findPrevTopLevelSep(field.value, caret - 1, this.snippetOpenPos);
      if (prevSep < 0) return;
      const beforeSep = this.findPrevTopLevelSep(field.value, prevSep - 1, this.snippetOpenPos);
      const start = beforeSep >= 0 ? beforeSep : this.snippetOpenPos;
      const nextCaret = field.value[start + 1] === " " ? start + 2 : start + 1;
      field.setSelectionRange(nextCaret, nextCaret);
      this.updateSnippet(field);
      return;
    }

    const { nextSep, closePos } = this.findNextTopLevelSepOrClose(field.value, caret);
    if (nextSep >= 0) {
      const nextCaret = field.value[nextSep + 1] === " " ? nextSep + 2 : nextSep + 1;
      field.setSelectionRange(nextCaret, nextCaret);
      this.updateSnippet(field);
      return;
    }

    if (this.snippetIndex < this.snippetArgs.length - 1) {
      field.value = `${field.value.slice(0, caret)}, ${field.value.slice(caret)}`;
      const nextCaret = caret + 2;
      field.setSelectionRange(nextCaret, nextCaret);
      field.dispatchEvent(new Event("input", { bubbles: true }));
      return;
    }

    if (closePos >= 0) {
      field.setSelectionRange(closePos + 1, closePos + 1);
      this.hideSnippet();
      return;
    }

    field.value = `${field.value.slice(0, caret)})${field.value.slice(caret)}`;
    const nextCaret = caret + 1;
    field.setSelectionRange(nextCaret, nextCaret);
    this.hideSnippet();
    field.dispatchEvent(new Event("input", { bubbles: true }));
  }

  private findNextTopLevelSepOrClose(text: string, from: number): { nextSep: number; closePos: number } {
    let depth = 0;
    let inStr = false;
    for (let i = from; i < text.length; i++) {
      const ch = text[i];
      if (ch === '"') {
        inStr = !inStr;
        continue;
      }
      if (inStr) continue;
      if (ch === "(") depth++;
      else if (ch === ")") {
        if (depth === 0) return { nextSep: -1, closePos: i };
        depth--;
      } else if ((ch === "," || ch === ";") && depth === 0) {
        return { nextSep: i, closePos: -1 };
      }
    }
    return { nextSep: -1, closePos: -1 };
  }

  private findPrevTopLevelSep(text: string, from: number, openPos: number): number {
    let depth = 0;
    let inStr = false;
    for (let i = from; i > openPos; i--) {
      const ch = text[i];
      if (ch === '"') {
        inStr = !inStr;
        continue;
      }
      if (inStr) continue;
      if (ch === ")") depth++;
      else if (ch === "(") depth--;
      else if ((ch === "," || ch === ";") && depth === 0) return i;
    }
    return -1;
  }
}

/** Places a fixed-position popup under `anchor`, flipping above it (and clamping horizontally) when it would leave the window. */
export function placeNear(el: HTMLElement, anchor: DOMRect): void {
  const h = el.offsetHeight;
  const w = el.offsetWidth;
  let top = anchor.bottom + 2;
  if (top + h > window.innerHeight && anchor.top - h - 2 >= 0) top = anchor.top - h - 2;
  let left = anchor.left;
  if (left + w > window.innerWidth) left = Math.max(0, window.innerWidth - w - 4);
  el.style.left = `${String(Math.round(left))}px`;
  el.style.top = `${String(Math.round(top))}px`;
}
