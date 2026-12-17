import type { EmbeddedObjectDTO, EquationDTO, SmartArtDTO } from "../bridge/types";
import {
  DEFAULT_OVERLAY_VIEWPORT,
  overlayClipInset,
  type OverlayViewport,
  type Rect,
  screenToSheet,
  sheetToScreen
} from "../grid/ViewportCache";
import { renderMathHTML, renderSmartArtSVG } from "./RichObjectDialogs";

export interface RichObjectsOverlayCallbacks {
  onEquationEdit(spec: EquationDTO): void;
  onEquationMove(spec: EquationDTO): void;
  onEquationDelete(id: string): void;
  onSmartArtEdit(spec: SmartArtDTO): void;
  onSmartArtMove(spec: SmartArtDTO): void;
  onSmartArtDelete(id: string): void;
  onEmbeddedOpen(id: string): void;
  onEmbeddedSync(id: string): void;
  onEmbeddedMove(id: string, x: number, y: number, w: number, h: number): void;
  onEmbeddedDelete(id: string): void;
}

function formatBytes(n: number): string {
  if (n < 1024) return `${String(n)} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

/** Floating sheet-space overlay for Equations, SmartArt diagrams, and Embedded Objects. */
export class RichObjectsOverlay {
  private readonly layer: HTMLDivElement;
  private readonly cb: RichObjectsOverlayCallbacks;
  private vp: OverlayViewport = DEFAULT_OVERLAY_VIEWPORT;
  private mounted: Array<{ el: HTMLElement; sheet: Rect }> = [];
  private listeners = new AbortController();

  constructor(gridHost: HTMLElement, cb: RichObjectsOverlayCallbacks) {
    this.cb = cb;
    this.layer = document.createElement("div");
    this.layer.className = "og-rich-objects-layer";
    this.layer.style.clipPath = overlayClipInset(this.vp);
    gridHost.appendChild(this.layer);
  }

  setViewport(vp: OverlayViewport): void {
    this.vp = vp;
    this.layer.style.clipPath = overlayClipInset(vp);
    for (const item of this.mounted) {
      this.applyBox(item.el, item.sheet);
    }
  }

  render(data: { equations: EquationDTO[]; smartArts: SmartArtDTO[]; embedded: EmbeddedObjectDTO[] }): void {
    this.listeners.abort();
    this.listeners = new AbortController();
    this.mounted = [];
    this.layer.replaceChildren();

    for (const eq of data.equations) {
      this.mountEquation(eq);
    }
    for (const sa of data.smartArts) {
      this.mountSmartArt(sa);
    }
    for (const emb of data.embedded) {
      this.mountEmbedded(emb);
    }
  }

  private applyBox(el: HTMLElement, sheet: Rect): void {
    const r = sheetToScreen(this.vp, sheet);
    el.style.left = `${String(r.x)}px`;
    el.style.top = `${String(r.y)}px`;
    el.style.width = `${String(r.w)}px`;
    el.style.height = `${String(r.h)}px`;
  }

  private bindDrag(el: HTMLElement, entry: { el: HTMLElement; sheet: Rect }, onCommit: (sheet: Rect) => void): void {
    const sig = this.listeners.signal;
    el.addEventListener("mousedown", (e) => {
      if (e.button !== 0 || (e.target instanceof HTMLElement && e.target.closest("button"))) return;
      e.preventDefault();
      e.stopPropagation();
      const startX = e.clientX;
      const startY = e.clientY;
      const origX = Number.parseFloat(el.style.left) || 0;
      const origY = Number.parseFloat(el.style.top) || 0;
      let moved = false;

      const onMove = (ev: MouseEvent): void => {
        const dx = ev.clientX - startX;
        const dy = ev.clientY - startY;
        if (!moved && Math.abs(dx) + Math.abs(dy) < 3) return;
        moved = true;
        el.style.left = `${String(origX + dx)}px`;
        el.style.top = `${String(origY + dy)}px`;
      };
      const onUp = (): void => {
        window.removeEventListener("mousemove", onMove);
        window.removeEventListener("mouseup", onUp);
        if (!moved) return;
        const nx = Number.parseFloat(el.style.left) || 0;
        const ny = Number.parseFloat(el.style.top) || 0;
        const nw = Number.parseFloat(el.style.width) || 120;
        const nh = Number.parseFloat(el.style.height) || 60;
        entry.sheet = screenToSheet(this.vp, { x: nx, y: ny, w: nw, h: nh });
        onCommit(entry.sheet);
      };
      window.addEventListener("mousemove", onMove, { signal: sig });
      window.addEventListener("mouseup", onUp, { signal: sig });
    }, { signal: sig });
  }

  private mountEquation(eq: EquationDTO): void {
    const card = document.createElement("div");
    card.className = "og-rich-card og-equation-card";
    card.dataset.id = eq.id;
    card.title = `${eq.latex} (double-click to edit)`;

    const body = document.createElement("div");
    body.className = "og-equation-body";
    body.innerHTML = renderMathHTML(eq.latex);
    if (eq.fontSize) body.style.fontSize = `${String(eq.fontSize)}px`;
    if (eq.color) body.style.color = eq.color;

    const del = document.createElement("button");
    del.type = "button";
    del.className = "og-rich-del";
    del.textContent = "×";
    del.title = "Delete equation";
    del.addEventListener("click", (e) => {
      e.stopPropagation();
      this.cb.onEquationDelete(eq.id);
    });

    card.addEventListener("dblclick", (e) => {
      e.stopPropagation();
      this.cb.onEquationEdit(eq);
    });

    card.append(body, del);
    const entry = { el: card, sheet: { x: eq.x, y: eq.y, w: Math.max(120, eq.width || 260), h: Math.max(44, eq.height || 72) } };
    this.applyBox(card, entry.sheet);
    this.bindDrag(card, entry, (s) => {
      this.cb.onEquationMove({ ...eq, x: s.x, y: s.y, width: s.w, height: s.h });
    });
    this.mounted.push(entry);
    this.layer.appendChild(card);
  }

  private mountSmartArt(sa: SmartArtDTO): void {
    const card = document.createElement("div");
    card.className = sa.readOnly ? "og-rich-card og-smartart-card readonly" : "og-rich-card og-smartart-card";
    card.dataset.id = sa.id;
    card.title = sa.readOnly ? "Imported diagram (read-only cache)" : "SmartArt diagram (double-click to edit)";

    const svg = renderSmartArtSVG(sa);
    const del = document.createElement("button");
    del.type = "button";
    del.className = "og-rich-del";
    del.textContent = "×";
    del.title = "Delete SmartArt";
    del.addEventListener("click", (e) => {
      e.stopPropagation();
      this.cb.onSmartArtDelete(sa.id);
    });

    card.addEventListener("dblclick", (e) => {
      e.stopPropagation();
      if (!sa.readOnly) this.cb.onSmartArtEdit(sa);
    });

    card.append(svg, del);
    const entry = { el: card, sheet: { x: sa.x, y: sa.y, w: Math.max(180, sa.width || 420), h: Math.max(120, sa.height || 240) } };
    this.applyBox(card, entry.sheet);
    this.bindDrag(card, entry, (s) => {
      this.cb.onSmartArtMove({ ...sa, x: s.x, y: s.y, width: s.w, height: s.h });
    });
    this.mounted.push(entry);
    this.layer.appendChild(card);
  }

  private mountEmbedded(emb: EmbeddedObjectDTO): void {
    const card = document.createElement("div");
    card.className = "og-rich-card og-embedded-card";
    card.dataset.id = emb.id;
    card.title = `${emb.fileName} (double-click to open)`;

    const icon = document.createElement("div");
    icon.className = "og-embedded-icon";
    icon.textContent = "FILE";

    const meta = document.createElement("div");
    meta.className = "og-embedded-meta";
    const lbl = document.createElement("div");
    lbl.className = "og-embedded-label";
    lbl.textContent = emb.label || emb.fileName;
    const sub = document.createElement("div");
    sub.className = "og-embedded-sub";
    sub.textContent = `${emb.fileName} · ${formatBytes(emb.sizeBytes)}`;
    meta.append(lbl, sub);

    const syncBtn = document.createElement("button");
    syncBtn.type = "button";
    syncBtn.className = "og-embedded-sync";
    syncBtn.textContent = "Sync";
    syncBtn.title = "Reload edited bytes back into workbook";
    syncBtn.addEventListener("click", (e) => {
      e.stopPropagation();
      this.cb.onEmbeddedSync(emb.id);
    });

    const del = document.createElement("button");
    del.type = "button";
    del.className = "og-rich-del";
    del.textContent = "×";
    del.title = "Delete embedded object";
    del.addEventListener("click", (e) => {
      e.stopPropagation();
      this.cb.onEmbeddedDelete(emb.id);
    });

    card.addEventListener("dblclick", (e) => {
      e.stopPropagation();
      this.cb.onEmbeddedOpen(emb.id);
    });

    card.append(icon, meta, syncBtn, del);
    const entry = { el: card, sheet: { x: emb.x, y: emb.y, w: Math.max(150, emb.width || 180), h: Math.max(58, emb.height || 76) } };
    this.applyBox(card, entry.sheet);
    this.bindDrag(card, entry, (s) => {
      this.cb.onEmbeddedMove(emb.id, s.x, s.y, s.w, s.h);
    });
    this.mounted.push(entry);
    this.layer.appendChild(card);
  }
}
