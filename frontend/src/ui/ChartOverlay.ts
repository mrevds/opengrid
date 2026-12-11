import type { ChartData } from "../bridge/types";
import {
  DEFAULT_OVERLAY_VIEWPORT,
  overlayClipInset,
  type OverlayViewport,
  type Rect,
  screenToSheet,
  sheetToScreen
} from "../grid/ViewportCache";

const SERIES_COLORS = ["#2563eb", "#10b981", "#f59e0b", "#ef4444", "#8b5cf6", "#06b6d4"];

export interface ChartOverlayCallbacks {
  onDelete(chartId: string): void;
  onGeometryChange(chartId: string, x: number, y: number, w: number, h: number): void;
}

export class ChartOverlay {
  private readonly layer: HTMLDivElement;
  private readonly cb: ChartOverlayCallbacks;
  private listeners = new AbortController();
  private vp: OverlayViewport = DEFAULT_OVERLAY_VIEWPORT;
  private mounted: Array<{ el: HTMLDivElement; sheet: Rect }> = [];

  constructor(gridHost: HTMLElement, cb: ChartOverlayCallbacks) {
    this.cb = cb;
    this.layer = document.createElement("div");
    this.layer.className = "og-chart-layer";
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

  renderCharts(charts: ChartData[]): void {
    // Window listeners of the previous cards must go with them, or every refresh adds two more per chart.
    this.listeners.abort();
    this.listeners = new AbortController();
    this.layer.innerHTML = "";
    this.mounted = [];
    for (const ch of charts) {
      this.layer.appendChild(this.buildCard(ch));
    }
  }

  private buildCard(ch: ChartData): HTMLDivElement {
    const card = document.createElement("div");
    card.className = "og-chart-card";
    const sheet: Rect = {
      x: ch.spec.x || 120,
      y: ch.spec.y || 80,
      w: ch.spec.width || 420,
      h: ch.spec.height || 270
    };
    const item = { el: card, sheet };
    this.mounted.push(item);

    const applyScreen = (): void => {
      const s = sheetToScreen(this.vp, sheet);
      card.style.left = `${String(s.x)}px`;
      card.style.top = `${String(s.y)}px`;
      card.style.width = `${String(s.w)}px`;
      card.style.height = `${String(s.h)}px`;
    };
    applyScreen();

    const header = document.createElement("div");
    header.className = "og-chart-header";
    const title = document.createElement("span");
    title.textContent = ch.spec.title || "Диаграмма";

    const actions = document.createElement("div");
    actions.className = "og-chart-actions";

    const svgMarkup = renderChartSVG(ch);
    const exportBtn = document.createElement("button");
    exportBtn.type = "button";
    exportBtn.className = "og-btn";
    exportBtn.title = "Export chart as SVG";
    exportBtn.textContent = "SVG";
    exportBtn.addEventListener("click", () => {
      const blob = new Blob([svgMarkup], { type: "image/svg+xml;charset=utf-8" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `${(ch.spec.title || "chart").replace(/\s+/g, "_")}.svg`;
      a.click();
      URL.revokeObjectURL(url);
    });

    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.className = "og-btn";
    closeBtn.textContent = "✕";
    closeBtn.addEventListener("click", () => {
      if (ch.spec.id) this.cb.onDelete(ch.spec.id);
    });

    actions.append(exportBtn, closeBtn);
    header.append(title, actions);
    card.appendChild(header);

    const body = document.createElement("div");
    body.className = "og-chart-body";
    body.innerHTML = svgMarkup;
    card.appendChild(body);

    const resizeHandle = document.createElement("div");
    resizeHandle.className = "og-chart-resize";
    card.appendChild(resizeHandle);

    let mode: "none" | "drag" | "resize" = "none";
    let startX = 0;
    let startY = 0;
    let origScreen: Rect = sheetToScreen(this.vp, sheet);

    header.addEventListener("mousedown", (e) => {
      if (e.target === closeBtn || e.target === exportBtn) return;
      mode = "drag";
      startX = e.clientX;
      startY = e.clientY;
      origScreen = sheetToScreen(this.vp, sheet);
    });
    resizeHandle.addEventListener("mousedown", (e) => {
      e.preventDefault();
      e.stopPropagation();
      mode = "resize";
      startX = e.clientX;
      startY = e.clientY;
      origScreen = sheetToScreen(this.vp, sheet);
    });
    const signal = this.listeners.signal;
    window.addEventListener("mousemove", (e) => {
      if (mode === "drag") {
        card.style.left = `${String(origScreen.x + (e.clientX - startX))}px`;
        card.style.top = `${String(origScreen.y + (e.clientY - startY))}px`;
      } else if (mode === "resize") {
        const minW = 240 * (this.vp.zoom || 1);
        const minH = 160 * (this.vp.zoom || 1);
        card.style.width = `${String(Math.max(minW, origScreen.w + (e.clientX - startX)))}px`;
        card.style.height = `${String(Math.max(minH, origScreen.h + (e.clientY - startY)))}px`;
      }
    }, { signal });
    window.addEventListener("mouseup", () => {
      if (mode === "none") return;
      mode = "none";
      const nextScreen: Rect = {
        x: Number.parseFloat(card.style.left) || origScreen.x,
        y: Number.parseFloat(card.style.top) || origScreen.y,
        w: Number.parseFloat(card.style.width) || origScreen.w,
        h: Number.parseFloat(card.style.height) || origScreen.h
      };
      const nextSheet = screenToSheet(this.vp, nextScreen);
      sheet.x = nextSheet.x;
      sheet.y = nextSheet.y;
      sheet.w = Math.max(240, nextSheet.w);
      sheet.h = Math.max(160, nextSheet.h);
      applyScreen();
      if (ch.spec.id) {
        this.cb.onGeometryChange(ch.spec.id, sheet.x, sheet.y, sheet.w, sheet.h);
      }
    }, { signal });

    return card;
  }
}

/** Draws a chart as SVG. Axes include zero, so negative values (losses, reversals) go below the axis. */
export function renderChartSVG(ch: ChartData): string {
  const w = 380;
  const h = 210;
  const firstSeries = ch.series[0];
  if (!firstSeries || ch.categories.length === 0) {
    return `<svg viewBox="0 0 ${String(w)} ${String(h)}"><text x="20" y="40" fill="currentColor">Нет данных</text></svg>`;
  }
  const t = ch.spec.type;
  if (t === "pie" || t === "doughnut") return renderPieSVG(ch, w, h, t === "doughnut");

  const horizontal = t === "bar" || t === "barStacked";
  const stacked = t === "columnStacked" || t === "barStacked";
  const n = ch.categories.length;

  // Value extent: stacked charts stack positives and negatives separately, like Excel.
  let lo = 0;
  let hi = 0;
  for (let i = 0; i < n; i++) {
    let pos = 0;
    let neg = 0;
    for (const s of ch.series) {
      if (s.missing?.[i]) continue;
      const v = s.values[i] ?? 0;
      if (stacked) {
        if (v >= 0) pos += v;
        else neg += v;
      } else {
        hi = Math.max(hi, v);
        lo = Math.min(lo, v);
      }
    }
    if (stacked) {
      hi = Math.max(hi, pos);
      lo = Math.min(lo, neg);
    }
  }
  const step = niceStep((hi - lo) / 4 || 1);
  hi = Math.ceil(hi / step) * step;
  lo = Math.floor(lo / step) * step;
  if (hi === lo) hi = lo + step;

  const legend = ch.series.length > 1;
  const padL = horizontal ? 70 : 48;
  const padR = 12;
  const padT = legend ? 22 : 12;
  const padB = horizontal ? 22 : 30;
  const plotW = w - padL - padR;
  const plotH = h - padT - padB;
  // Map a value to a pixel along the value axis (y for vertical charts, x for horizontal ones).
  const valPx = (v: number): number =>
    horizontal ? padL + ((v - lo) / (hi - lo)) * plotW : padT + plotH - ((v - lo) / (hi - lo)) * plotH;
  const zero = valPx(0);

  const parts: string[] = [
    `<svg viewBox="0 0 ${String(w)} ${String(h)}" width="100%" height="100%" xmlns="http://www.w3.org/2000/svg">`
  ];
  for (let v = lo; v <= hi + step / 2; v += step) {
    const p = valPx(v).toFixed(1);
    const lbl = escapeXML(formatTick(v));
    if (horizontal) {
      parts.push(`<line x1="${p}" y1="${String(padT)}" x2="${p}" y2="${String(padT + plotH)}" stroke="#e2e6ec"/>`);
      parts.push(`<text x="${p}" y="${String(h - 6)}" font-size="9" text-anchor="middle" fill="#64748b">${lbl}</text>`);
    } else {
      parts.push(`<line x1="${String(padL)}" y1="${p}" x2="${String(w - padR)}" y2="${p}" stroke="#e2e6ec"/>`);
      parts.push(`<text x="${String(padL - 5)}" y="${(Number(p) + 3).toFixed(1)}" font-size="9" text-anchor="end" fill="#64748b">${lbl}</text>`);
    }
  }
  parts.push(
    horizontal
      ? `<line x1="${zero.toFixed(1)}" y1="${String(padT)}" x2="${zero.toFixed(1)}" y2="${String(padT + plotH)}" stroke="#94a3b8"/>`
      : `<line x1="${String(padL)}" y1="${zero.toFixed(1)}" x2="${String(w - padR)}" y2="${zero.toFixed(1)}" stroke="#94a3b8"/>`
  );

  const band = (horizontal ? plotH : plotW) / Math.max(1, n);
  const catCenter = (i: number): number => (horizontal ? padT : padL) + band * (i + 0.5);
  const tip = (s: string, i: number, v: number): string => `<title>${escapeXML(`${s} / ${ch.categories[i] ?? ""}: ${String(v)}`)}</title>`;

  if (t === "line" || t === "scatter" || t === "area") {
    ch.series.forEach((s, si) => {
      const color = SERIES_COLORS[si % SERIES_COLORS.length] ?? "#2563eb";
      const segments: Array<{ indices: number[]; pts: string[] }> = [];
      let cur: { indices: number[]; pts: string[] } | null = null;
      s.values.forEach((v, i) => {
        if (s.missing?.[i]) {
          cur = null;
          return;
        }
        const pt = `${catCenter(i).toFixed(1)},${valPx(v).toFixed(1)}`;
        if (!cur) {
          cur = { indices: [i], pts: [pt] };
          segments.push(cur);
        } else {
          cur.indices.push(i);
          cur.pts.push(pt);
        }
      });
      for (const seg of segments) {
        if (t === "area" && seg.pts.length > 1) {
          const firstIdx = seg.indices[0] ?? 0;
          const lastIdx = seg.indices[seg.indices.length - 1] ?? 0;
          const first = catCenter(firstIdx).toFixed(1);
          const last = catCenter(lastIdx).toFixed(1);
          parts.push(`<polygon points="${first},${zero.toFixed(1)} ${seg.pts.join(" ")} ${last},${zero.toFixed(1)}" fill="${color}" fill-opacity="0.28" stroke="none"/>`);
        }
        if (t !== "scatter" && seg.pts.length > 1) {
          parts.push(`<polyline fill="none" stroke="${color}" stroke-width="2" points="${seg.pts.join(" ")}"/>`);
        }
      }
      s.values.forEach((v, i) => {
        if (s.missing?.[i]) return;
        const r = t === "area" ? 2 : 3.5;
        parts.push(`<circle cx="${catCenter(i).toFixed(1)}" cy="${valPx(v).toFixed(1)}" r="${String(r)}" fill="${color}">${tip(s.name, i, v)}</circle>`);
      });
    });
  } else {
    const groupW = band * 0.72;
    const barW = stacked ? groupW : groupW / Math.max(1, ch.series.length);
    const posAcc = new Array<number>(n).fill(0);
    const negAcc = new Array<number>(n).fill(0);
    ch.series.forEach((s, si) => {
      const color = SERIES_COLORS[si % SERIES_COLORS.length] ?? "#2563eb";
      s.values.forEach((v, i) => {
        if (s.missing?.[i]) return;
        let from = 0;
        if (stacked) {
          from = v >= 0 ? (posAcc[i] ?? 0) : (negAcc[i] ?? 0);
          if (v >= 0) posAcc[i] = from + v;
          else negAcc[i] = from + v;
        }
        const a = valPx(from);
        const b = valPx(from + v);
        const off = (horizontal ? padT : padL) + i * band + (band - groupW) / 2 + (stacked ? 0 : si * barW);
        const thick = Math.max(2, barW - (stacked ? 0 : 2));
        const len = Math.abs(b - a);
        const start = Math.min(a, b);
        parts.push(
          horizontal
            ? `<rect x="${start.toFixed(1)}" y="${off.toFixed(1)}" width="${len.toFixed(1)}" height="${thick.toFixed(1)}" fill="${color}">${tip(s.name, i, v)}</rect>`
            : `<rect x="${off.toFixed(1)}" y="${start.toFixed(1)}" width="${thick.toFixed(1)}" height="${len.toFixed(1)}" fill="${color}">${tip(s.name, i, v)}</rect>`
        );
      });
    });
  }

  const labelStep = !horizontal && n > 8 ? Math.ceil(n / 7) : 1;
  ch.categories.forEach((cat, i) => {
    if (labelStep > 1 && i % labelStep !== 0 && i !== n - 1) return;
    if (labelStep > 1 && i === n - 1 && (n - 1) % labelStep < Math.ceil(labelStep / 2)) return;
    const max = horizontal ? 11 : 10;
    const label = escapeXML(cat.length > max ? `${cat.slice(0, max - 1)}…` : cat);
    parts.push(
      horizontal
        ? `<text x="${String(padL - 5)}" y="${(catCenter(i) + 3).toFixed(1)}" font-size="9" text-anchor="end" fill="#64748b">${label}</text>`
        : `<text x="${catCenter(i).toFixed(1)}" y="${String(h - 12)}" font-size="9" text-anchor="middle" fill="#64748b">${label}</text>`
    );
  });
  if (legend) {
    let lx = padL;
    ch.series.forEach((s, si) => {
      const color = SERIES_COLORS[si % SERIES_COLORS.length] ?? "#2563eb";
      const name = s.name.length > 14 ? `${s.name.slice(0, 13)}…` : s.name;
      parts.push(`<rect x="${String(lx)}" y="6" width="9" height="9" rx="2" fill="${color}"/>`);
      parts.push(`<text x="${String(lx + 13)}" y="14" font-size="9.5" fill="#334155">${escapeXML(name)}</text>`);
      lx += 22 + name.length * 5.6;
    });
  }
  parts.push("</svg>");
  return parts.join("");
}

function niceStep(raw: number): number {
  const mag = Math.pow(10, Math.floor(Math.log10(Math.abs(raw))));
  const f = raw / mag;
  return (f <= 1 ? 1 : f <= 2 ? 2 : f <= 5 ? 5 : 10) * mag;
}

function formatTick(v: number): string {
  const a = Math.abs(v);
  if (a >= 1e9) return `${(v / 1e9).toFixed(a >= 1e10 ? 0 : 1)} млрд`;
  if (a >= 1e6) return `${(v / 1e6).toFixed(a >= 1e7 ? 0 : 1)} млн`;
  if (a >= 1e4) return `${(v / 1e3).toFixed(0)} тыс`;
  return Number.isInteger(v) ? String(v) : v.toFixed(2);
}

function renderPieSVG(ch: ChartData, w: number, h: number, hole: boolean): string {
  const s = ch.series[0];
  if (!s) return "";
  const total = s.values.reduce((acc, v) => acc + Math.max(0, v), 0) || 1;
  const cx = 105;
  const cy = h / 2;
  const r = 78;
  const ri = hole ? r * 0.55 : 0;
  let angle = -Math.PI / 2;
  const parts: string[] = [`<svg viewBox="0 0 ${String(w)} ${String(h)}" width="100%" height="100%" xmlns="http://www.w3.org/2000/svg">`];
  const pt = (rad: number, a: number): string => `${(cx + rad * Math.cos(a)).toFixed(1)},${(cy + rad * Math.sin(a)).toFixed(1)}`;

  s.values.forEach((v, i) => {
    const frac = Math.max(0, v) / total;
    if (frac <= 0) return;
    // A single 100% slice would be a zero-length arc; stop just short of a full turn.
    const next = angle + Math.min(frac, 0.99999) * Math.PI * 2;
    const large = frac > 0.5 ? 1 : 0;
    const color = SERIES_COLORS[i % SERIES_COLORS.length] ?? "#2563eb";
    const lbl = ch.categories[i] ?? `Item ${String(i + 1)}`;
    const pct = Math.round(frac * 100);
    const d = hole
      ? `M${pt(r, angle)} A${String(r)},${String(r)} 0 ${String(large)},1 ${pt(r, next)} L${pt(ri, next)} A${ri.toFixed(1)},${ri.toFixed(1)} 0 ${String(large)},0 ${pt(ri, angle)} Z`
      : `M${String(cx)},${String(cy)} L${pt(r, angle)} A${String(r)},${String(r)} 0 ${String(large)},1 ${pt(r, next)} Z`;
    parts.push(`<path d="${d}" fill="${color}" stroke="#fff" stroke-width="1"><title>${escapeXML(`${lbl}: ${String(v)} (${String(pct)}%)`)}</title></path>`);
    const ly = 22 + i * 17;
    if (ly < h - 6) {
      parts.push(`<rect x="200" y="${String(ly - 9)}" width="10" height="10" rx="2" fill="${color}"/>`);
      const short = lbl.length > 18 ? `${lbl.slice(0, 17)}…` : lbl;
      parts.push(`<text x="215" y="${String(ly)}" font-size="10.5" fill="#334155">${escapeXML(short)} (${String(pct)}%)</text>`);
    }
    angle = next;
  });
  if (hole) {
    parts.push(`<text x="${String(cx)}" y="${String(cy + 4)}" font-size="12" font-weight="600" text-anchor="middle" fill="#334155">${escapeXML(formatTick(total))}</text>`);
  }
  parts.push("</svg>");
  return parts.join("");
}

function escapeXML(s: string): string {
  return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}
