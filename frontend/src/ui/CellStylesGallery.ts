import type { CellStyle, NamedCellStyle } from "../bridge/types";

export interface CellStylesGalleryCallbacks {
  onApply(styleId: string): void;
  onSaveFromActiveCell(name: string): Promise<void>;
  onSaveCustom(name: string, category: string, style: CellStyle): Promise<void>;
  onDeleteCustom(name: string): Promise<void>;
  onReload(): Promise<NamedCellStyle[]>;
}

const BORDER_LINE_CSS: Record<number, string> = {
  1: "1px solid",
  2: "2px solid",
  3: "3px solid",
  4: "1px dashed",
  5: "1px dotted",
  6: "3px double"
};

export class CellStylesGallery {
  private readonly host: HTMLDivElement;
  private cb: CellStylesGalleryCallbacks | null = null;
  private styles: NamedCellStyle[] = [];
  private editorTargetName: string | null = null;
  private readonly onDocMouseDown = (e: MouseEvent): void => {
    if (this.host.style.display === "none") return;
    const t = e.target as Node | null;
    if (t && this.host.contains(t)) return;
    this.hide();
  };
  private readonly onDocKeyDown = (e: KeyboardEvent): void => {
    if (e.key === "Escape" && this.host.style.display !== "none") {
      this.hide();
    }
  };

  constructor() {
    this.host = document.createElement("div");
    this.host.className = "og-cs-gallery";
    this.host.style.display = "none";
    document.body.appendChild(this.host);
    document.addEventListener("mousedown", this.onDocMouseDown);
    document.addEventListener("keydown", this.onDocKeyDown);
  }

  open(anchor: HTMLElement, styles: NamedCellStyle[], cb: CellStylesGalleryCallbacks): void {
    this.styles = styles;
    this.cb = cb;
    this.editorTargetName = null;

    const r = anchor.getBoundingClientRect();
    this.host.style.display = "flex";
    const maxLeft = Math.max(8, window.innerWidth - 456);
    this.host.style.left = `${String(Math.min(Math.max(8, r.left), maxLeft))}px`;
    this.host.style.top = `${String(r.bottom + 4)}px`;
    this.render();
  }

  hide(): void {
    this.host.style.display = "none";
    this.editorTargetName = null;
  }

  private render(showEditor = false, draft?: NamedCellStyle): void {
    this.host.innerHTML = "";
    const header = document.createElement("div");
    header.className = "og-cs-header";
    const title = document.createElement("span");
    title.textContent = "Cell Styles";
    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.className = "og-btn og-btn-sm";
    closeBtn.textContent = "✕";
    closeBtn.addEventListener("click", () => { this.hide(); });
    header.append(title, closeBtn);
    this.host.appendChild(header);

    const body = document.createElement("div");
    body.className = "og-cs-body";

    const groups = new Map<string, NamedCellStyle[]>();
    for (const s of this.styles) {
      const cat = s.category || (s.builtIn ? "Other" : "Custom");
      const arr = groups.get(cat);
      if (arr) arr.push(s);
      else groups.set(cat, [s]);
    }

    for (const [cat, items] of groups) {
      const catEl = document.createElement("div");
      catEl.className = "og-cs-category";
      const lbl = document.createElement("div");
      lbl.className = "og-cs-cat-title";
      lbl.textContent = cat;
      const grid = document.createElement("div");
      grid.className = "og-cs-grid";

      for (const item of items) {
        const tile = document.createElement("div");
        tile.className = "og-cs-tile";
        tile.title = item.style.numFmt ? `${item.name} (${item.style.numFmt})` : item.name;
        this.applyPreviewStyle(tile, item.style);

        const nameBtn = document.createElement("button");
        nameBtn.type = "button";
        nameBtn.className = "og-cs-tile-btn";
        nameBtn.textContent = item.name;
        nameBtn.addEventListener("click", () => {
          this.cb?.onApply(item.id || item.name);
          this.hide();
        });
        tile.appendChild(nameBtn);

        if (!item.builtIn) {
          const ops = document.createElement("span");
          ops.className = "og-cs-tile-ops";
          const editBtn = document.createElement("button");
          editBtn.type = "button";
          editBtn.className = "og-cs-op-btn";
          editBtn.textContent = "✎";
          editBtn.title = "Modify custom style";
          editBtn.addEventListener("click", (e) => {
            e.stopPropagation();
            this.editorTargetName = item.name;
            this.render(true, item);
          });
          const delBtn = document.createElement("button");
          delBtn.type = "button";
          delBtn.className = "og-cs-op-btn";
          delBtn.textContent = "✕";
          delBtn.title = "Delete custom style";
          delBtn.addEventListener("click", (e) => {
            e.stopPropagation();
            if (!this.cb) return;
            void this.cb.onDeleteCustom(item.name).then(async () => {
              if (!this.cb) return;
              this.styles = await this.cb.onReload();
              this.render();
            });
          });
          ops.append(editBtn, delBtn);
          tile.appendChild(ops);
        }
        grid.appendChild(tile);
      }

      catEl.append(lbl, grid);
      body.appendChild(catEl);
    }

    if (showEditor) {
      body.appendChild(this.buildEditor(draft));
    }
    this.host.appendChild(body);

    const footer = document.createElement("div");
    footer.className = "og-cs-footer";
    const fromCellBtn = document.createElement("button");
    fromCellBtn.type = "button";
    fromCellBtn.className = "og-btn og-btn-sm";
    fromCellBtn.textContent = "+ New Style from Cell…";
    fromCellBtn.addEventListener("click", () => {
      const wrap = document.createElement("div");
      wrap.className = "og-cs-editor";
      const nameIn = document.createElement("input");
      nameIn.className = "og-input";
      nameIn.placeholder = "Style name (e.g., KPI Header)";
      const saveBtn = document.createElement("button");
      saveBtn.type = "button";
      saveBtn.className = "og-btn og-btn-sm og-btn-primary";
      saveBtn.textContent = "Save";
      saveBtn.addEventListener("click", () => {
        const name = nameIn.value.trim();
        if (!name || !this.cb) return;
        void this.cb.onSaveFromActiveCell(name).then(async () => {
          if (!this.cb) return;
          this.styles = await this.cb.onReload();
          this.render();
        });
      });
      wrap.append(nameIn, saveBtn);
      body.appendChild(wrap);
      nameIn.focus();
    });

    const newBtn = document.createElement("button");
    newBtn.type = "button";
    newBtn.className = "og-btn og-btn-sm og-btn-primary";
    newBtn.textContent = "+ Create Custom Style…";
    newBtn.addEventListener("click", () => {
      this.editorTargetName = null;
      this.render(true);
    });

    footer.append(fromCellBtn, newBtn);
    this.host.appendChild(footer);
  }

  private buildEditor(draft?: NamedCellStyle): HTMLElement {
    const form = document.createElement("div");
    form.className = "og-cs-editor";
    const nameIn = document.createElement("input");
    nameIn.className = "og-input";
    nameIn.placeholder = "Style name";
    nameIn.value = draft?.name ?? "";

    const fillIn = document.createElement("input");
    fillIn.type = "color";
    fillIn.title = "Fill color";
    fillIn.value = draft?.style.fill || "#DBEAFE";

    const colorIn = document.createElement("input");
    colorIn.type = "color";
    colorIn.title = "Font color";
    colorIn.value = draft?.style.font?.color || "#1E3A8A";

    const boldLabel = document.createElement("label");
    const boldCb = document.createElement("input");
    boldCb.type = "checkbox";
    boldCb.checked = !!draft?.style.font?.bold;
    boldLabel.append(boldCb, document.createTextNode(" Bold"));

    const fmtIn = document.createElement("input");
    fmtIn.className = "og-input";
    fmtIn.placeholder = "NumFmt (optional, e.g. $#,##0.00)";
    fmtIn.value = draft?.style.numFmt ?? "";

    const saveBtn = document.createElement("button");
    saveBtn.type = "button";
    saveBtn.className = "og-btn og-btn-sm og-btn-primary";
    saveBtn.textContent = this.editorTargetName ? "Update" : "Create";
    saveBtn.addEventListener("click", () => {
      const name = nameIn.value.trim();
      if (!name || !this.cb) return;
      const st: CellStyle = {
        ...draft?.style,
        fill: fillIn.value,
        font: {
          ...draft?.style.font,
          bold: boldCb.checked,
          color: colorIn.value
        },
        numFmt: fmtIn.value.trim() || undefined
      };
      const cb = this.cb;
      const prevName = this.editorTargetName;
      const renamed = prevName !== null && name.toLowerCase() !== prevName.toLowerCase();
      void cb.onSaveCustom(name, draft?.category || "Custom", st).then(async () => {
        if (renamed && prevName) {
          await cb.onDeleteCustom(prevName);
        }
        if (!this.cb) return;
        this.editorTargetName = null;
        this.styles = await this.cb.onReload();
        this.render();
      });
    });

    form.append(nameIn, fillIn, colorIn, boldLabel, fmtIn, saveBtn);
    return form;
  }

  private applyPreviewStyle(el: HTMLElement, st: CellStyle): void {
    if (st.fill) el.style.backgroundColor = st.fill;
    if (st.font?.color) el.style.color = st.font.color;
    if (st.font?.bold) el.style.fontWeight = "700";
    if (st.font?.italic) el.style.fontStyle = "italic";
    if (st.font?.underline) el.style.textDecoration = "underline";
    if (st.font?.size && st.font.size > 12) {
      el.style.fontSize = `${String(Math.min(16, Math.max(12, Math.round(st.font.size * 0.85))))}px`;
    }
    const bot = st.borders?.bottom;
    if (bot?.line) {
      const css = BORDER_LINE_CSS[bot.line] ?? "1px solid";
      el.style.borderBottom = `${css} ${bot.color || "#334155"}`;
    }
    const top = st.borders?.top;
    if (top?.line) {
      const css = BORDER_LINE_CSS[top.line] ?? "1px solid";
      el.style.borderTop = `${css} ${top.color || "#334155"}`;
    }
  }
}
