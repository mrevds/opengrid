export interface ContextMenuItem {
  label?: string;
  shortcut?: string;
  separator?: boolean;
  danger?: boolean;
  onClick?: () => void;
}

export class ContextMenu {
  private readonly el: HTMLDivElement;

  constructor() {
    this.el = document.createElement("div");
    this.el.className = "og-context-menu";
    this.el.style.display = "none";
    document.body.appendChild(this.el);

    window.addEventListener("mousedown", (e) => {
      if (!this.el.contains(e.target as Node)) {
        this.hide();
      }
    });
    window.addEventListener("keydown", (e) => {
      if (e.key === "Escape") this.hide();
    });
  }

  show(x: number, y: number, items: ContextMenuItem[]): void {
    this.el.innerHTML = "";
    for (const item of items) {
      if (item.separator) {
        const sep = document.createElement("div");
        sep.className = "og-cm-sep";
        this.el.appendChild(sep);
        continue;
      }
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = `og-cm-item${item.danger ? " danger" : ""}`;

      const lbl = document.createElement("span");
      lbl.textContent = item.label ?? "";
      btn.appendChild(lbl);

      if (item.shortcut) {
        const sc = document.createElement("span");
        sc.className = "og-cm-shortcut";
        sc.textContent = item.shortcut;
        btn.appendChild(sc);
      }

      btn.addEventListener("click", () => {
        this.hide();
        item.onClick?.();
      });
      this.el.appendChild(btn);
    }

    this.el.style.display = "block";
    const rect = this.el.getBoundingClientRect();
    const clampedX = Math.min(x, window.innerWidth - rect.width - 8);
    const clampedY = Math.min(y, window.innerHeight - rect.height - 8);
    this.el.style.left = `${String(Math.max(4, clampedX))}px`;
    this.el.style.top = `${String(Math.max(4, clampedY))}px`;
  }

  hide(): void {
    this.el.style.display = "none";
  }
}
