import type { BackendAPI } from "../bridge/api";
import type { MutationResponse } from "../bridge/types";

export class FilterPopup {
  private readonly el: HTMLDivElement;
  private readonly api: BackendAPI;
  private readonly onMutation: (resp: MutationResponse) => void;

  constructor(api: BackendAPI, onMutation: (resp: MutationResponse) => void) {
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

    const title = document.createElement("div");
    title.className = "og-fp-title";
    title.textContent = "Фильтр значений";
    this.el.appendChild(title);

    const search = document.createElement("input");
    search.className = "og-input";
    search.placeholder = "Поиск значений...";
    this.el.appendChild(search);

    const selectAllRow = document.createElement("label");
    selectAllRow.className = "og-fp-item";
    selectAllRow.style.fontWeight = "600";
    const selectAllCb = document.createElement("input");
    selectAllCb.type = "checkbox";
    selectAllCb.checked = true;
    const selectAllSpan = document.createElement("span");
    selectAllSpan.textContent = "(Выбрать все)";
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
      span.textContent = val || "(Пустые)";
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

    const clearBtn = document.createElement("button");
    clearBtn.type = "button";
    clearBtn.className = "og-btn";
    clearBtn.textContent = "Сбросить";
    clearBtn.addEventListener("click", () => {
      this.hide();
      void this.api.ClearAutoFilter(sheetId).then((r) => { this.onMutation(r); });
    });

    const applyBtn = document.createElement("button");
    applyBtn.type = "button";
    applyBtn.className = "og-btn og-btn-primary";
    applyBtn.textContent = "Применить";
    applyBtn.addEventListener("click", () => {
      const allowed = checks.filter((c) => c.cb.checked).map((c) => c.val);
      this.hide();
      void this.api.ApplyColumnValuesFilter(sheetId, col, allowed).then((r) => {
        this.onMutation(r);
      });
    });

    actions.append(clearBtn, applyBtn);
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
