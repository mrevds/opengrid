import type { BackendAPI } from "../bridge/api";
import type { MergeDTO, MutationResponse } from "../bridge/types";
import { openInputModal } from "./Modal";

const NUMBER_FILTERS: ReadonlyArray<readonly [string, string]> = [
  ["=", "Equals..."],
  ["<>", "Does Not Equal..."],
  [">", "Greater Than..."],
  [">=", "Greater Than Or Equal To..."],
  ["<", "Less Than..."],
  ["<=", "Less Than Or Equal To..."]
];

const TEXT_FILTERS: ReadonlyArray<readonly [string, string]> = [
  ["=", "Equals..."],
  ["<>", "Does Not Equal..."],
  ["begins", "Begins With..."],
  ["ends", "Ends With..."],
  ["contains", "Contains..."],
  ["notcontains", "Does Not Contain..."]
];

/** Builds the SUMIF-style criteria string the backend filter understands. */
export function filterCriteria(op: string, value: string): string {
  switch (op) {
    case "begins": return `${value}*`;
    case "ends": return `*${value}`;
    case "contains": return `*${value}*`;
    case "notcontains": return `<>*${value}*`;
    default: return `${op}${value}`;
  }
}

export class FilterPopup {
  private readonly el: HTMLDivElement;
  private readonly api: BackendAPI;
  private readonly onMutation: (resp: MutationResponse) => void;

  private readonly filterRange: () => MergeDTO | undefined;

  constructor(api: BackendAPI, onMutation: (resp: MutationResponse) => void, filterRange: () => MergeDTO | undefined = () => undefined) {
    this.filterRange = filterRange;
    this.api = api;
    this.onMutation = onMutation;

    this.el = document.createElement("div");
    this.el.className = "og-filter-popup";
    this.el.style.display = "none";
    document.body.appendChild(this.el);

    window.addEventListener("mousedown", (e) => {
      if (!this.el.contains(e.target as Node)) {
        this.hide();
      }
    });
  }

  async open(sheetId: string, col: number, x: number, y: number): Promise<void> {
    const values = await this.api.GetColumnUniqueValues(sheetId, col);
    this.el.innerHTML = "";

    const rg = this.filterRange();
    const menuBtn = (text: string, fn: () => void): HTMLButtonElement => {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "og-btn";
      b.style.textAlign = "left";
      b.textContent = text;
      b.addEventListener("click", () => { this.hide(); fn(); });
      this.el.appendChild(b);
      return b;
    };
    if (rg) {
      const sortBy = (desc: boolean): void => {
        void this.api.SortRange(sheetId, rg.r1, rg.c1, rg.r2, rg.c2, col, desc, true).then((r) => { this.onMutation(r); });
      };
      menuBtn("Sort A to Z", () => { sortBy(false); });
      menuBtn("Sort Z to A", () => { sortBy(true); });
    }
    menuBtn("Clear Filter From Column", () => {
      void this.api.ClearAutoFilter(sheetId).then((r) => { this.onMutation(r); });
    });
    if (rg) {
      const numeric = values.filter((v) => v !== "").every((v) => Number.isFinite(Number(v.replace(/,/g, ""))));
      const kinds = numeric ? NUMBER_FILTERS : TEXT_FILTERS;
      const sel = document.createElement("select");
      sel.className = "og-select";
      const head = document.createElement("option");
      head.value = "";
      head.textContent = numeric ? "Number Filters" : "Text Filters";
      sel.appendChild(head);
      for (const [op, label] of kinds) {
        const o = document.createElement("option");
        o.value = op;
        o.textContent = label;
        sel.appendChild(o);
      }
      sel.addEventListener("change", () => {
        const op = sel.value;
        const label = kinds.find((k) => k[0] === op)?.[1].replace("...", "") ?? "Custom Filter";
        if (op === "") return;
        this.hide();
        openInputModal({
          title: "Custom AutoFilter",
          label: `Show rows where the value ${label.toLowerCase()}:`,
          onConfirm: (v) => {
            void this.api
              .ApplyAutoFilter(sheetId, rg.r1, rg.c1, rg.r2, rg.c2, col, filterCriteria(op, v))
              .then((r) => { this.onMutation(r); });
          }
        });
      });
      this.el.appendChild(sel);
    }

    const search = document.createElement("input");
    search.className = "og-input";
    search.placeholder = "Search values...";
    this.el.appendChild(search);

    const selectAllRow = document.createElement("label");
    selectAllRow.className = "og-fp-item";
    selectAllRow.style.fontWeight = "600";
    const selectAllCb = document.createElement("input");
    selectAllCb.type = "checkbox";
    selectAllCb.checked = true;
    const selectAllSpan = document.createElement("span");
    selectAllSpan.textContent = "(Select All)";
    selectAllRow.append(selectAllCb, selectAllSpan);
    this.el.appendChild(selectAllRow);

    const list = document.createElement("div");
    list.className = "og-fp-list";
    const checks: Array<{ val: string; cb: HTMLInputElement; row: HTMLLabelElement }> = [];

    for (const val of values) {
      const row = document.createElement("label");
      row.className = "og-fp-item";
      const cb = document.createElement("input");
      cb.type = "checkbox";
      cb.checked = true;
      cb.addEventListener("change", () => {
        selectAllCb.checked = checks.every((c) => c.cb.checked);
      });
      const span = document.createElement("span");
      span.textContent = val || "(Blanks)";
      row.append(cb, span);
      list.appendChild(row);
      checks.push({ val, cb, row });
    }
    selectAllCb.addEventListener("change", () => {
      for (const item of checks) {
        if (item.row.style.display !== "none") {
          item.cb.checked = selectAllCb.checked;
        }
      }
    });
    this.el.appendChild(list);

    search.addEventListener("input", () => {
      const q = search.value.toLowerCase();
      for (const item of checks) {
        item.row.style.display = item.val.toLowerCase().includes(q) ? "flex" : "none";
      }
    });

    const actions = document.createElement("div");
    actions.className = "og-fp-actions";

    const cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.className = "og-btn";
    cancelBtn.textContent = "Cancel";
    cancelBtn.addEventListener("click", () => { this.hide(); });

    const applyBtn = document.createElement("button");
    applyBtn.type = "button";
    applyBtn.className = "og-btn og-btn-primary";
    applyBtn.textContent = "OK";
    applyBtn.addEventListener("click", () => {
      const allowed = checks.filter((c) => c.cb.checked).map((c) => c.val);
      this.hide();
      void this.api.ApplyColumnValuesFilter(sheetId, col, allowed).then((r) => {
        this.onMutation(r);
      });
    });

    actions.append(cancelBtn, applyBtn);
    this.el.appendChild(actions);

    this.el.style.left = `${String(Math.min(x, window.innerWidth - 240))}px`;
    this.el.style.top = `${String(Math.min(y + 6, window.innerHeight - 300))}px`;
    this.el.style.display = "flex";
    search.focus();
  }

  hide(): void {
    this.el.style.display = "none";
  }
}
