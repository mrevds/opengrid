import type { ChartData } from "../bridge/types";

const SERIES_COLORS = ["#2563eb", "#10b981", "#f59e0b", "#ef4444", "#8b5cf6", "#06b6d4"];

export interface ChartOverlayCallbacks {
  onDelete(chartId: string): void;
  onGeometryChange(chartId: string, x: number, y: number, w: number, h: number): void;
}

export class ChartOverlay {
  private readonly layer: HTMLDivElement;
  private readonly cb: ChartOverlayCallbacks;

  constructor(gridHost: HTMLElement, cb: ChartOverlayCallbacks) {
    this.cb = cb;
    this.layer = document.createElement("div");
    this.layer.className = "og-chart-layer";
    gridHost.appendChild(this.layer);
  }

  renderCharts(charts: ChartData[]): void {
    this.layer.innerHTML = "";
    for (const ch of charts) {
      this.layer.appendChild(this.buildCard(ch));
    }
  }

  private buildCard(ch: ChartData): HTMLDivElement {
    const card = document.createElement("div");
    card.className = "og-chart-card";
    let curX = ch.spec.x || 120;
    let curY = ch.spec.y || 80;
    let curW = ch.spec.width || 420;
    let curH = ch.spec.height || 270;

    card.style.left = `${String(curX)}px`;
    card.style.top = `${String(curY)}px`;
    card.style.width = `${String(curW)}px`;
    card.style.height = `${String(curH)}px`;

    const header = document.createElement("div");
    header.className = "og-chart-header";
    const title = document.createElement("span");
    title.textContent = ch.spec.title || "Chart";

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

    header.addEventListener("mousedown", (e) => {
      if (e.target === closeBtn || e.target === exportBtn) return;
      mode = "drag";
      startX = e.clientX;
      startY = e.clientY;
    });
    resizeHandle.addEventListener("mousedown", (e) => {
      e.preventDefault();
      e.stopPropagation();
      mode = "resize";
      startX = e.clientX;
      startY = e.clientY;
    });
    window.addEventListener("mousemove", (e) => {
      if (mode === "drag") {
        card.style.left = `${String(Math.max(0, curX + (e.clientX - startX)))}px`;
        card.style.top = `${String(Math.max(0, curY + (e.clientY - startY)))}px`;
      } else if (mode === "resize") {
        card.style.width = `${String(Math.max(240, curW + (e.clientX - startX)))}px`;
        card.style.height = `${String(Math.max(160, curH + (e.clientY - startY)))}px`;
      }
    });
    window.addEventListener("mouseup", () => {
      if (mode === "none") return;
      mode = "none";
      curX = Number.parseFloat(card.style.left) || curX;
      curY = Number.parseFloat(card.style.top) || curY;
      curW = Number.parseFloat(card.style.width) || curW;
      curH = Number.parseFloat(card.style.height) || curH;
      if (ch.spec.id) {
        this.cb.onGeometryChange(ch.spec.id, curX, curY, curW, curH);
      }
    });

    return card;
  }
}

function renderChartSVG(ch: ChartData): string {
  const w = 380;
  const h = 210;
  const padL = 42;
  const padR = 14;
  const padT = 14;
  const padB = 34;
  const plotW = w - padL - padR;
  const plotH = h - padT - padB;

  const firstSeries = ch.series[0];
  if (!firstSeries || ch.categories.length === 0) {
    return `<svg viewBox="0 0 ${String(w)} ${String(h)}"><text x="20" y="40" fill="currentColor">No data</text></svg>`;
  }

  if (ch.spec.type === "pie") {
    return renderPieSVG(ch, w, h);
  }

  let maxVal = 0;
  for (const s of ch.series) {
    for (const v of s.values) {
      if (v > maxVal) maxVal = v;
    }
  }
  if (maxVal <= 0) maxVal = 1;

  const parts: string[] = [
    `<svg viewBox="0 0 ${String(w)} ${String(h)}" width="100%" height="100%" xmlns="http://www.w3.org/2000/svg">`
  ];

  for (let i = 0; i <= 4; i++) {
    const y = padT + (plotH * i) / 4;
    const val = maxVal * (1 - i / 4);
    parts.push(`<line x1="${String(padL)}" y1="${y.toFixed(1)}" x2="${String(w - padR)}" y2="${y.toFixed(1)}" stroke="#e2e6ec" stroke-width="1"/>`);
    parts.push(`<text x="${String(padL - 5)}" y="${(y + 3).toFixed(1)}" font-size="10" text-anchor="end" fill="#64748b">${val.toFixed(0)}</text>`);
  }

  const n = ch.categories.length;
  const stepX = plotW / Math.max(1, n);

  if (ch.spec.type === "line" || ch.spec.type === "scatter") {
    ch.series.forEach((s, si) => {
      const color = SERIES_COLORS[si % SERIES_COLORS.length] ?? "#2563eb";
      const pts: string[] = [];
      s.values.forEach((v, i) => {
        const cx = padL + stepX * (i + 0.5);
        const cy = padT + plotH - (Math.max(0, v) / maxVal) * plotH;
        const tip = `${s.name} / ${ch.categories[i] ?? ""}: ${String(v)}`;
        pts.push(`${cx.toFixed(1)},${cy.toFixed(1)}`);
        parts.push(`<circle cx="${cx.toFixed(1)}" cy="${cy.toFixed(1)}" r="4" fill="${color}"><title>${escapeXML(tip)}</title></circle>`);
      });
      if (ch.spec.type === "line" && pts.length > 1) {
        parts.push(`<polyline fill="none" stroke="${color}" stroke-width="2" points="${pts.join(" ")}"/>`);
      }
    });
  } else {
    const groupW = stepX * 0.72;
    const barW = groupW / Math.max(1, ch.series.length);
    ch.series.forEach((s, si) => {
      const color = SERIES_COLORS[si % SERIES_COLORS.length] ?? "#2563eb";
      s.values.forEach((v, i) => {
        const bh = (Math.max(0, v) / maxVal) * plotH;
        const bx = padL + i * stepX + (stepX - groupW) / 2 + si * barW;
        const by = padT + plotH - bh;
        const tip = `${s.name} / ${ch.categories[i] ?? ""}: ${String(v)}`;
        parts.push(`<rect x="${bx.toFixed(1)}" y="${by.toFixed(1)}" width="${Math.max(3, barW - 2).toFixed(1)}" height="${bh.toFixed(1)}" rx="2" fill="${color}"><title>${escapeXML(tip)}</title></rect>`);
      });
    });
  }

  ch.categories.forEach((cat, i) => {
    const x = padL + stepX * (i + 0.5);
    const label = cat.length > 9 ? `${cat.slice(0, 8)}…` : cat;
    parts.push(`<text x="${x.toFixed(1)}" y="${String(h - 10)}" font-size="10" text-anchor="middle" fill="#64748b">${escapeXML(label)}</text>`);
  });

  parts.push("</svg>");
  return parts.join("");
}

function renderPieSVG(ch: ChartData, w: number, h: number): string {
  const s = ch.series[0];
  if (!s) return "";
  const total = s.values.reduce((acc, v) => acc + Math.max(0, v), 0) || 1;
  const cx = 115;
  const cy = h / 2;
  const r = 74;
  let angle = -Math.PI / 2;
  const parts: string[] = [`<svg viewBox="0 0 ${String(w)} ${String(h)}" width="100%" height="100%" xmlns="http://www.w3.org/2000/svg">`];

  s.values.forEach((v, i) => {
    const frac = Math.max(0, v) / total;
    const nextAngle = angle + frac * Math.PI * 2;
    const x1 = cx + r * Math.cos(angle);
    const y1 = cy + r * Math.sin(angle);
    const x2 = cx + r * Math.cos(nextAngle);
    const y2 = cy + r * Math.sin(nextAngle);
    const large = frac > 0.5 ? 1 : 0;
    const color = SERIES_COLORS[i % SERIES_COLORS.length] ?? "#2563eb";
    const lbl = ch.categories[i] ?? `Item ${String(i + 1)}`;
    parts.push(`<path d="M${String(cx)},${String(cy)} L${x1.toFixed(1)},${y1.toFixed(1)} A${String(r)},${String(r)} 0 ${String(large)},1 ${x2.toFixed(1)},${y2.toFixed(1)} Z" fill="${color}"><title>${escapeXML(`${lbl}: ${String(v)} (${String(Math.round(frac * 100))}%)`)}</title></path>`);

    const ly = 24 + i * 18;
    parts.push(`<rect x="215" y="${String(ly - 9)}" width="10" height="10" rx="2" fill="${color}"/>`);
    parts.push(`<text x="231" y="${String(ly)}" font-size="11" fill="#334155">${escapeXML(lbl)} (${String(Math.round(frac * 100))}%)</text>`);
    angle = nextAngle;
  });

  parts.push("</svg>");
  return parts.join("");
}

function escapeXML(s: string): string {
  return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}
