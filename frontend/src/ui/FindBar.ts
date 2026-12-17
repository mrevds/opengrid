import type { FindMatchDTO, FindRequest, MutationResponse, ReplaceResult } from "../bridge/types";

export interface FindBarApi {
  FindAll(req: FindRequest): Promise<FindMatchDTO[]>;
  ReplaceAll(req: FindRequest): Promise<ReplaceResult>;
}

export interface FindBarHost {
  getSheetId(): string;
  jump(hit: FindMatchDTO): void;
  afterMutation(r: MutationResponse): void;
  focusGrid(): void;
}

interface Toggle {
  key: "matchCase" | "wholeCell" | "regex" | "allSheets";
  label: string;
  title: string;
}

const TOGGLES: Toggle[] = [
  { key: "matchCase", label: "Match case", title: "Match case" },
  { key: "wholeCell", label: "Match entire cell contents", title: "Match entire cell contents" },
  { key: "regex", label: "Regex", title: "Regular expression ($1 — capture group in Replace)" },
  { key: "allSheets", label: "Within: Workbook", title: "Search the entire workbook (off: Within Sheet)" }
];

/** Find & Replace bar: whole workbook, regex, match case, values or formulas. */
export class FindBar {
  readonly el: HTMLDivElement;
  readonly findInput: HTMLInputElement;
  readonly replaceInput: HTMLInputElement;
  readonly status: HTMLSpanElement;
  private readonly lookIn: HTMLSelectElement;
  private readonly flags = { matchCase: false, wholeCell: false, regex: false, allSheets: false };
  private hits: FindMatchDTO[] = [];
  private idx = -1;
  private stale = true;

  constructor(private readonly api: FindBarApi, private readonly host: FindBarHost) {
    this.el = document.createElement("div");
    this.el.className = "og-find-bar";
    this.el.style.display = "none";

    this.findInput = document.createElement("input");
    this.findInput.placeholder = "Find...";
    this.findInput.setAttribute("aria-label", "Find");
    this.replaceInput = document.createElement("input");
    this.replaceInput.placeholder = "Replace with...";
    this.replaceInput.setAttribute("aria-label", "Replace with");
    this.status = document.createElement("span");
    this.status.className = "og-find-status";

    this.lookIn = document.createElement("select");
    this.lookIn.title = "Look in";
    for (const [v, t] of [["values", "Values"], ["formulas", "Formulas"]] as const) {
      const o = document.createElement("option");
      o.value = v;
      o.textContent = t;
      this.lookIn.appendChild(o);
    }
    this.lookIn.addEventListener("change", () => { this.stale = true; });

    const toggles = TOGGLES.map((t) => {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "og-btn og-find-toggle";
      b.textContent = t.label;
      b.title = t.title;
      b.setAttribute("aria-pressed", "false");
      b.dataset.flag = t.key;
      b.addEventListener("click", () => {
        this.flags[t.key] = !this.flags[t.key];
        b.setAttribute("aria-pressed", String(this.flags[t.key]));
        b.classList.toggle("active", this.flags[t.key]);
        this.stale = true;
      });
      return b;
    });

    this.findInput.addEventListener("input", () => { this.stale = true; });
    this.findInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        void this.next(e.shiftKey ? -1 : 1);
      } else if (e.key === "Escape") {
        this.hide();
      }
    });
    this.replaceInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        void this.replaceOne();
      } else if (e.key === "Escape") {
        this.hide();
      }
    });

    const btn = (label: string, title: string, fn: () => void): HTMLButtonElement => {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "og-btn";
      b.textContent = label;
      b.title = title;
      b.addEventListener("click", fn);
      return b;
    };
    this.el.append(
      this.findInput,
      ...toggles,
      this.lookIn,
      btn("Find Next", "Next match (Enter, Shift+Enter — previous)", () => { void this.next(1); }),
      this.replaceInput,
      btn("Replace", "Replace in current cell and move to next", () => { void this.replaceOne(); }),
      btn("Replace All", "Replace all matches in one undoable action (Ctrl+Z)", () => { void this.replaceAll(); }),
      this.status,
      btn("✕", "Close (Esc)", () => { this.hide(); })
    );
  }

  get visible(): boolean {
    return this.el.style.display !== "none";
  }

  show(withReplace: boolean): void {
    this.el.style.display = "flex";
    this.stale = true;
    if (withReplace && this.findInput.value) this.replaceInput.focus();
    else this.findInput.focus();
    this.findInput.select();
  }

  hide(): void {
    this.el.style.display = "none";
    this.host.focusGrid();
  }

  toggle(): void {
    if (this.visible) this.hide();
    else this.show(false);
  }

  request(): FindRequest {
    return {
      sheetId: this.host.getSheetId(),
      query: this.findInput.value,
      replace: this.replaceInput.value,
      matchCase: this.flags.matchCase,
      wholeCell: this.flags.wholeCell,
      regex: this.flags.regex,
      allSheets: this.flags.allSheets,
      lookIn: this.lookIn.value === "formulas" ? "formulas" : "values"
    };
  }

  private async refresh(): Promise<boolean> {
    if (!this.findInput.value) {
      this.status.textContent = "";
      this.hits = [];
      return false;
    }
    try {
      this.hits = await this.api.FindAll(this.request());
    } catch (err) {
      this.status.textContent = String(err).replace(/^Error:\s*/, "");
      this.hits = [];
      return false;
    }
    this.idx = -1;
    this.stale = false;
    if (this.hits.length === 0) this.status.textContent = "Not found";
    return this.hits.length > 0;
  }

  async next(dir: 1 | -1): Promise<void> {
    if (this.stale && !(await this.refresh())) return;
    if (this.hits.length === 0) return;
    this.idx = (this.idx + dir + this.hits.length) % this.hits.length;
    const hit = this.hits[this.idx];
    if (!hit) return;
    this.status.textContent = `${String(this.idx + 1)} of ${String(this.hits.length)}` +
      (hit.sheetName && this.flags.allSheets ? ` · ${hit.sheetName}!${hit.addr}` : "");
    this.host.jump(hit);
  }

  async replaceOne(): Promise<void> {
    if (this.stale || this.idx < 0) {
      await this.next(1);
      return;
    }
    const hit = this.hits[this.idx];
    if (!hit) return;
    try {
      const res = await this.api.ReplaceAll({ ...this.request(), sheetId: hit.sheetId, allSheets: false, onlyCell: hit.ref });
      this.host.afterMutation(res.mutation);
    } catch (err) {
      this.status.textContent = String(err).replace(/^Error:\s*/, "");
      return;
    }
    this.stale = true;
    const keep = this.idx;
    if (await this.refresh()) {
      this.idx = Math.min(keep, this.hits.length) - 1;
      await this.next(1);
    }
  }

  async replaceAll(): Promise<void> {
    if (!this.findInput.value) return;
    try {
      const res = await this.api.ReplaceAll(this.request());
      this.host.afterMutation(res.mutation);
      this.status.textContent = res.count > 0 ? `Replaced: ${String(res.count)}` : "Not found";
      this.stale = true;
    } catch (err) {
      this.status.textContent = String(err).replace(/^Error:\s*/, "");
    }
  }
}
