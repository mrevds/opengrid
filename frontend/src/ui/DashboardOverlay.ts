import type { KPICardDTO } from "../bridge/types";
import {
  DEFAULT_OVERLAY_VIEWPORT,
  overlayClipInset,
  type OverlayViewport,
  type Rect,
  screenToSheet,
  sheetToScreen
} from "../grid/ViewportCache";

export interface DashboardOverlayCallbacks {
  onDelete(cardId: string): void;
  onGeometryChange(cardId: string, x: number, y: number, w: number, h: number): void;
}

const DEFAULT_KPI_ACCENT = "#2563eb";
const MIN_KPI_WIDTH = 160;
const MIN_KPI_HEIGHT = 96;

function safeColor(color?: string): string {
  if (!color) return DEFAULT_KPI_ACCENT;
  const trimmed = color.trim();
  if (/^(#[0-9a-fA-F]{3,8}|var\(--[a-zA-Z0-9-]+\)|[a-zA-Z]{3,20})$/.test(trimmed)) {
    return trimmed;
  }
  return DEFAULT_KPI_ACCENT;
}

/** Builds a compact inline SVG sparkline for a KPI card. */
export function renderSparklineSVG(values: number[], accent?: string): string {
  const nums = values.filter((v) => Number.isFinite(v));
  if (nums.length === 0) return "";
  const color = safeColor(accent);
  const w = 120;
  const h = 32;
  const padX = 3;
  const padY = 4;

  const min = Math.min(...nums);
  const max = Math.max(...nums);
  const span = max - min;

  const pts: Array<{ x: number; y: number }> =
    nums.length === 1
      ? [
          { x: padX, y: h / 2 },
          { x: w - padX, y: h / 2 }
        ]
      : nums.map((v, idx) => {
          const x = padX + (idx / (nums.length - 1)) * (w - padX * 2);
          const y = span === 0 ? h / 2 : h - padY - ((v - min) / span) * (h - padY * 2);
          return { x, y };
        });

  const pointsAttr = pts.map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(" ");
  const last = pts[pts.length - 1] ?? { x: w - padX, y: h / 2 };
  const areaAttr = `${String(padX)},${String(h - 1)} ${pointsAttr} ${(last.x).toFixed(1)},${String(h - 1)}`;

  return [
    `<svg class="og-kpi-sparkline-svg" viewBox="0 0 ${String(w)} ${String(h)}" preserveAspectRatio="none" aria-hidden="true">`,
    `<polygon fill="${color}" fill-opacity="0.12" points="${areaAttr}" />`,
    `<polyline fill="none" stroke="${color}" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" points="${pointsAttr}" />`,
    `<circle cx="${last.x.toFixed(1)}" cy="${last.y.toFixed(1)}" r="2.2" fill="${color}" />`,
    `</svg>`
  ].join("");
}

/**
 * Floating layer for Dashboard KPI cards positioned in sheet space (scrollX/scrollY/zoom aware).
 */
export class DashboardOverlay {
  private readonly layer: HTMLDivElement;
  private readonly cb: DashboardOverlayCallbacks;
  private listeners = new AbortController();
  private vp: OverlayViewport = DEFAULT_OVERLAY_VIEWPORT;
  private mounted: Array<{ el: HTMLDivElement; sheet: Rect }> = [];

  constructor(gridHost: HTMLElement, cb: DashboardOverlayCallbacks) {
    this.cb = cb;
    this.layer = document.createElement("div");
    this.layer.className = "og-dashboard-layer";
    this.layer.style.clipPath = overlayClipInset(this.vp);
    gridHost.appendChild(this.layer);
  }

  setViewport(vp: OverlayViewport): void {
    this.vp = vp;
    this.layer.style.clipPath = overlayClipInset(vp);
    for (const item of this.mounted) {
      const s = sheetToScreen(vp, item.sheet);
      item.el.style.left = `${String(s.x)}px`;
      item.el.style.top = `${String(s.y)}px`;
      item.el.style.width = `${String(s.w)}px`;
      item.el.style.height = `${String(s.h)}px`;
    }
  }

  render(cards: KPICardDTO[]): void {
    this.listeners.abort();
    this.listeners = new AbortController();
    this.layer.innerHTML = "";
    this.mounted = [];
    for (const card of cards) {
      this.layer.appendChild(this.buildCard(card));
    }
  }

  private buildCard(dto: KPICardDTO): HTMLDivElement {
    const card = document.createElement("div");
    card.className = "og-kpi-card";
    card.dataset.id = dto.id;
    const accent = safeColor(dto.accent);
    card.style.borderTopColor = accent;

    const sheetGeom: Rect = {
      x: dto.x || 24,
      y: dto.y || 24,
      w: dto.width || 220,
      h: dto.height || 124
    };
    this.mounted.push({ el: card, sheet: sheetGeom });
    this.applyScreenRect(card, sheetGeom);

    const head = document.createElement("div");
    head.className = "og-kpi-head";

    const title = document.createElement("span");
    title.className = "og-kpi-title";
    title.textContent = dto.title || dto.valueRef || "KPI";
    title.title = dto.title || dto.valueRef;

    const delBtn = document.createElement("button");
    delBtn.type = "button";
    delBtn.className = "og-btn og-btn-sm og-kpi-delete";
    delBtn.textContent = "✕";
    delBtn.title = "Delete KPI card";
    delBtn.addEventListener("mousedown", (e) => { e.stopPropagation(); });
    delBtn.addEventListener("click", (e) => {
      e.stopPropagation();
      this.cb.onDelete(dto.id);
    });

    head.append(title, delBtn);

    const body = document.createElement("div");
    body.className = "og-kpi-body";

    const mainRow = document.createElement("div");
    mainRow.className = "og-kpi-main";

    const valueEl = document.createElement("div");
    valueEl.className = "og-kpi-value";
    valueEl.textContent = dto.displayValue || "—";
    mainRow.appendChild(valueEl);

    if (dto.deltaText) {
      const deltaEl = document.createElement("span");
      const dirClass =
        dto.deltaPositive === true
          ? "positive"
          : dto.deltaPositive === false
            ? "negative"
            : "neutral";
      deltaEl.className = `og-kpi-delta ${dirClass}`;
      deltaEl.textContent = dto.deltaText;
      mainRow.appendChild(deltaEl);
    }

    body.appendChild(mainRow);

    if (Array.isArray(dto.sparkline) && dto.sparkline.length > 0) {
      const sparkEl = document.createElement("div");
      sparkEl.className = "og-kpi-sparkline";
      sparkEl.innerHTML = renderSparklineSVG(dto.sparkline, accent);
      body.appendChild(sparkEl);
    }

    const refEl = document.createElement("div");
    refEl.className = "og-kpi-ref";
    refEl.textContent = dto.valueRef;
    body.appendChild(refEl);

    card.append(head, body);
    this.makeMovable(card, head, sheetGeom, (x, y, w, h) => {
      this.cb.onGeometryChange(dto.id, x, y, w, h);
    });
    return card;
  }

  private applyScreenRect(el: HTMLElement, sheet: Rect): void {
    const s = sheetToScreen(this.vp, sheet);
    el.style.left = `${String(s.x)}px`;
    el.style.top = `${String(s.y)}px`;
    el.style.width = `${String(s.w)}px`;
    el.style.height = `${String(s.h)}px`;
  }

  private makeMovable(
    card: HTMLElement,
    handle: HTMLElement,
    geom: Rect,
    onDone: (x: number, y: number, w: number, h: number) => void
  ): void {
    const grip = document.createElement("div");
    grip.className = "og-obj-resize";
    card.appendChild(grip);

    let mode: "none" | "drag" | "resize" = "none";
    let sx = 0;
    let sy = 0;
    let moved = false;
    let origScreen: Rect = sheetToScreen(this.vp, geom);

    handle.addEventListener("mousedown", (e) => {
      if (e.button !== 0 || (e.target instanceof HTMLElement && e.target.closest("button"))) return;
      mode = "drag";
      moved = false;
      sx = e.clientX;
      sy = e.clientY;
      origScreen = sheetToScreen(this.vp, geom);
      e.preventDefault();
    });

    grip.addEventListener("mousedown", (e) => {
      e.preventDefault();
      e.stopPropagation();
      mode = "resize";
      moved = false;
      sx = e.clientX;
      sy = e.clientY;
      origScreen = sheetToScreen(this.vp, geom);
    });

    const signal = this.listeners.signal;
    window.addEventListener("mousemove", (e) => {
      if (mode === "none") return;
      const dx = e.clientX - sx;
      const dy = e.clientY - sy;
      if (Math.abs(dx) + Math.abs(dy) > 2) moved = true;
      if (mode === "drag") {
        card.style.left = `${String(origScreen.x + dx)}px`;
        card.style.top = `${String(origScreen.y + dy)}px`;
      } else {
        const z = this.vp.zoom || 1;
        card.style.width = `${String(Math.max(MIN_KPI_WIDTH * z, origScreen.w + dx))}px`;
        card.style.height = `${String(Math.max(MIN_KPI_HEIGHT * z, origScreen.h + dy))}px`;
      }
    }, { signal });

    window.addEventListener("mouseup", () => {
      if (mode === "none") return;
      mode = "none";
      if (!moved) return;
      const next = screenToSheet(this.vp, {
        x: Number.parseFloat(card.style.left) || origScreen.x,
        y: Number.parseFloat(card.style.top) || origScreen.y,
        w: Number.parseFloat(card.style.width) || origScreen.w,
        h: Number.parseFloat(card.style.height) || origScreen.h
      });
      geom.x = Math.max(0, next.x);
      geom.y = Math.max(0, next.y);
      geom.w = Math.max(MIN_KPI_WIDTH, next.w);
      geom.h = Math.max(MIN_KPI_HEIGHT, next.h);
      this.applyScreenRect(card, geom);
      onDone(geom.x, geom.y, geom.w, geom.h);
    }, { signal });
  }
}
