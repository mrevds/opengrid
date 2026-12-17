import type { ChartData, ChartType } from "../bridge/types";
import {
  DEFAULT_OVERLAY_VIEWPORT,
  overlayClipInset,
  type OverlayViewport,
  type Rect,
  screenToSheet,
  sheetToScreen
} from "../grid/ViewportCache";

const DEFAULT_SERIES_COLORS = ["#2563eb", "#10b981", "#f59e0b", "#ef4444", "#8b5cf6", "#06b6d4"];

const CHART_TYPE_LABELS: Array<[ChartType, string]> = [
  ["column", "Clustered Column"],
  ["columnStacked", "Stacked Column"],
  ["bar", "Clustered Bar"],
  ["barStacked", "Stacked Bar"],
  ["line", "Line"],
  ["area", "Area"],
  ["scatter", "Scatter (X, Y)"],
  ["pie", "Pie"],
  ["doughnut", "Doughnut"],
  ["combo", "Combo (2 axes)"],
  ["waterfall", "Waterfall"],
  ["pareto", "Pareto"],
  ["histogram", "Histogram"],
  ["boxWhisker", "Box & Whisker"],
  ["columnStacked100", "100% Stacked Column"],
  ["barStacked100", "100% Stacked Bar"],
  ["areaStacked", "Stacked Area"],
  ["radar", "Radar"],
  ["funnel", "Funnel"],
  ["bubble", "Bubble"]
];

export interface ChartOverlayCallbacks {
  onDelete(chartId: string): void;
  onGeometryChange(chartId: string, x: number, y: number, w: number, h: number): void;
  onUpdateOptions?(
    chartId: string,
    title: string,
    chartType: ChartType,
    showDataLabels: boolean,
    showTrendline: boolean,
    secondaryAxis: boolean
  ): void;
}

export class ChartOverlay {
  private readonly layer: HTMLDivElement;
  private readonly cb: ChartOverlayCallbacks;
  private listeners = new AbortController();
  private vp: OverlayViewport = DEFAULT_OVERLAY_VIEWPORT;
  private mounted: Array<{ el: HTMLDivElement; sheet: Rect }> = [];
  private palette: string[] = DEFAULT_SERIES_COLORS;
  private lastCharts: ChartData[] = [];

  constructor(gridHost: HTMLElement, cb: ChartOverlayCallbacks) {
    this.cb = cb;
    this.layer = document.createElement("div");
    this.layer.className = "og-chart-layer";
    this.layer.style.clipPath = overlayClipInset(this.vp);
    gridHost.appendChild(this.layer);
  }

  setPalette(accents?: string[]): void {
    const next = accents && accents.length >= 3 ? accents : DEFAULT_SERIES_COLORS;
    if (next.join(",") === this.palette.join(",")) return;
    this.palette = next;
    if (this.lastCharts.length > 0) this.renderCharts(this.lastCharts);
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
    this.lastCharts = charts;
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
    title.textContent = ch.spec.title || "Chart";

    const actions = document.createElement("div");
    actions.className = "og-chart-actions";

    const svgMarkup = renderChartSVG(ch, this.palette);

    const cfgBtn = document.createElement("button");
    cfgBtn.type = "button";
    cfgBtn.className = "og-btn";
    cfgBtn.title = "Chart options (type, data labels, trendline, secondary axis)";
    cfgBtn.textContent = "⚙";
    cfgBtn.addEventListener("click", () => {
      this.openSettingsModal(ch);
    });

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

    actions.append(cfgBtn, exportBtn, closeBtn);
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
      if (e.target === closeBtn || e.target === exportBtn || e.target === cfgBtn) return;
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

  private openSettingsModal(ch: ChartData): void {
    const id = ch.spec.id;
    if (!id || !this.cb.onUpdateOptions) return;

    const backdrop = document.createElement("div");
    backdrop.className = "og-modal-backdrop";
    const card = document.createElement("div");
    card.className = "og-modal-card";
    card.style.width = "380px";

    const head = document.createElement("div");
    head.className = "og-modal-header";
    head.textContent = "Chart Options";

    const body = document.createElement("div");
    body.className = "og-modal-body";
    body.style.cssText = "display:flex;flex-direction:column;gap:10px;";

    const titleLbl = document.createElement("label");
    titleLbl.className = "og-field-label";
    titleLbl.textContent = "Title";
    const titleInp = document.createElement("input");
    titleInp.className = "og-input";
    titleInp.value = ch.spec.title || "";

    const typeLbl = document.createElement("label");
    typeLbl.className = "og-field-label";
    typeLbl.textContent = "Chart type";
    const typeSel = document.createElement("select");
    typeSel.className = "og-select";
    for (const [val, text] of CHART_TYPE_LABELS) {
      const opt = document.createElement("option");
      opt.value = val;
      opt.textContent = text;
      if (val === ch.spec.type) opt.selected = true;
      typeSel.appendChild(opt);
    }

    const mkCheck = (label: string, checked: boolean): { wrap: HTMLLabelElement; box: HTMLInputElement } => {
      const wrap = document.createElement("label");
      wrap.style.cssText = "display:flex;align-items:center;gap:8px;font-size:13px;cursor:pointer;";
      const box = document.createElement("input");
      box.type = "checkbox";
      box.checked = checked;
      const span = document.createElement("span");
      span.textContent = label;
      wrap.append(box, span);
      return { wrap, box };
    };
    const labelsChk = mkCheck("Data labels", Boolean(ch.spec.showDataLabels));
    const trendChk = mkCheck("Trendline with equation and R²", Boolean(ch.spec.showTrendline));
    const secChk = mkCheck("Secondary vertical axis (last series)", Boolean(ch.spec.secondaryAxis) || ch.spec.type === "combo");

    body.append(titleLbl, titleInp, typeLbl, typeSel, labelsChk.wrap, trendChk.wrap, secChk.wrap);

    const footer = document.createElement("div");
    footer.className = "og-modal-footer";
    const close = (): void => { backdrop.remove(); };
    const cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.className = "og-btn";
    cancelBtn.textContent = "Cancel";
    cancelBtn.addEventListener("click", close);

    const okBtn = document.createElement("button");
    okBtn.type = "button";
    okBtn.className = "og-btn og-btn-primary";
    okBtn.textContent = "Apply";
    okBtn.addEventListener("click", () => {
      this.cb.onUpdateOptions?.(
        id,
        titleInp.value.trim() || "Chart",
        typeSel.value as ChartType,
        labelsChk.box.checked,
        trendChk.box.checked,
        secChk.box.checked
      );
      close();
    });
    footer.append(cancelBtn, okBtn);
    card.append(head, body, footer);
    backdrop.appendChild(card);
    backdrop.addEventListener("mousedown", (e) => { if (e.target === backdrop) close(); });
    document.body.appendChild(backdrop);
    titleInp.focus();
  }
}

export interface LinearTrend {
  slope: number;
  intercept: number;
  r2: number;
}

/** Ordinary least squares linear regression y = slope*x + intercept with coefficient of determination R². */
export function computeLinearTrendline(xs: number[], ys: number[]): LinearTrend | null {
  const n = Math.min(xs.length, ys.length);
  if (n < 2) return null;
  let sx = 0;
  let sy = 0;
  for (let i = 0; i < n; i++) {
    sx += xs[i] ?? 0;
    sy += ys[i] ?? 0;
  }
  const mx = sx / n;
  const my = sy / n;
  let sxx = 0;
  let sxy = 0;
  let syy = 0;
  for (let i = 0; i < n; i++) {
    const dx = (xs[i] ?? 0) - mx;
    const dy = (ys[i] ?? 0) - my;
    sxx += dx * dx;
    sxy += dx * dy;
    syy += dy * dy;
  }
  if (sxx === 0) return null;
  const slope = sxy / sxx;
  const intercept = my - slope * mx;
  let r2 = 1;
  if (syy > 0) {
    let ssRes = 0;
    for (let i = 0; i < n; i++) {
      const pred = slope * (xs[i] ?? 0) + intercept;
      const err = (ys[i] ?? 0) - pred;
      ssRes += err * err;
    }
    r2 = Math.max(0, 1 - ssRes / syy);
  }
  return { slope, intercept, r2 };
}

export interface HistogramBin {
  lo: number;
  hi: number;
  count: number;
  label: string;
}

/** Bins numeric observations into Sturges frequency intervals for a Histogram chart. */
export function computeHistogramBins(values: number[]): HistogramBin[] {
  if (values.length === 0) return [];
  let minV = values[0] ?? 0;
  let maxV = minV;
  for (const v of values) {
    if (v < minV) minV = v;
    if (v > maxV) maxV = v;
  }
  if (minV === maxV) {
    return [{ lo: minV, hi: maxV, count: values.length, label: formatTick(minV) }];
  }
  const k = Math.max(3, Math.min(10, Math.ceil(Math.log2(values.length) + 1)));
  const width = (maxV - minV) / k;
  const bins: HistogramBin[] = [];
  for (let i = 0; i < k; i++) {
    const lo = minV + i * width;
    const hi = i === k - 1 ? maxV : minV + (i + 1) * width;
    bins.push({
      lo,
      hi,
      count: 0,
      label: `${formatShortNum(lo)}–${formatShortNum(hi)}`
    });
  }
  for (const v of values) {
    let idx = Math.floor((v - minV) / width);
    if (idx < 0) idx = 0;
    if (idx >= k) idx = k - 1;
    const b = bins[idx];
    if (b) b.count++;
  }
  return bins;
}

export interface BoxStats {
  min: number;
  q1: number;
  median: number;
  q3: number;
  max: number;
  mean: number;
  whiskerLow: number;
  whiskerHigh: number;
  outliers: number[];
}

function percentile(sorted: number[], p: number): number {
  const n = sorted.length;
  if (n === 0) return 0;
  if (n === 1) return sorted[0] ?? 0;
  const idx = p * (n - 1);
  const lo = Math.floor(idx);
  const hi = Math.ceil(idx);
  const frac = idx - lo;
  return (sorted[lo] ?? 0) * (1 - frac) + (sorted[hi] ?? 0) * frac;
}

/** Computes Tukey five-number summary, mean, whiskers and outliers for a Box & Whisker plot. */
export function computeBoxStats(raw: number[]): BoxStats | null {
  if (raw.length === 0) return null;
  const sorted = [...raw].sort((a, b) => a - b);
  const q1 = percentile(sorted, 0.25);
  const median = percentile(sorted, 0.5);
  const q3 = percentile(sorted, 0.75);
  const iqr = q3 - q1;
  const lowFence = q1 - 1.5 * iqr;
  const highFence = q3 + 1.5 * iqr;
  const mean = sorted.reduce((a, b) => a + b, 0) / sorted.length;

  let whiskerLow = q1;
  let whiskerHigh = q3;
  const outliers: number[] = [];
  for (const v of sorted) {
    if (v < lowFence || v > highFence) {
      outliers.push(v);
    } else {
      if (v < whiskerLow) whiskerLow = v;
      if (v > whiskerHigh) whiskerHigh = v;
    }
  }
  return {
    min: sorted[0] ?? 0,
    q1,
    median,
    q3,
    max: sorted[sorted.length - 1] ?? 0,
    mean,
    whiskerLow,
    whiskerHigh,
    outliers
  };
}

/** Draws a chart as SVG. Axes include zero, so negative values (losses, reversals) go below the axis. */
export function renderChartSVG(ch: ChartData, palette: string[] = DEFAULT_SERIES_COLORS): string {
  const colors = palette.length > 0 ? palette : DEFAULT_SERIES_COLORS;
  const w = 380;
  const h = 210;
  const firstSeries = ch.series[0];
  if (!firstSeries || ch.categories.length === 0) {
    return `<svg viewBox="0 0 ${String(w)} ${String(h)}"><text x="20" y="40" fill="currentColor">No data</text></svg>`;
  }
  const t = ch.spec.type;
  if (t === "pie" || t === "doughnut") return renderPieSVG(ch, w, h, t === "doughnut", colors);
  if (t === "waterfall") return renderWaterfallSVG(ch, w, h, colors);
  if (t === "pareto") return renderParetoSVG(ch, w, h, colors);
  if (t === "histogram") return renderHistogramSVG(ch, w, h, colors);
  if (t === "boxWhisker") return renderBoxWhiskerSVG(ch, w, h, colors);
  if (t === "radar") return renderRadarSVG(ch, w, h, colors);
  if (t === "funnel") return renderFunnelSVG(ch, w, h, colors);
  if (t === "bubble") return renderBubbleSVG(ch, w, h, colors);
  if (t === "columnStacked100" || t === "barStacked100") {
    // Normalise every category to 100 % and draw it as an ordinary stacked chart.
    const totals = ch.categories.map((_, i) => ch.series.reduce((a, s) => a + (s.missing?.[i] ? 0 : Math.abs(s.values[i] ?? 0)), 0));
    const norm: ChartData = {
      ...ch,
      spec: { ...ch.spec, type: t === "columnStacked100" ? "columnStacked" : "barStacked" },
      series: ch.series.map((s) => ({ ...s, values: s.values.map((v, i) => ((totals[i] ?? 0) > 0 ? (v / (totals[i] ?? 1)) * 100 : 0)) }))
    };
    return renderChartSVG(norm, palette);
  }
  if (t === "areaStacked") {
    const run = new Array<number>(ch.categories.length).fill(0);
    const cum: ChartData["series"] = ch.series.map((s) => ({
      ...s,
      values: s.values.map((v, i) => {
        run[i] = (run[i] ?? 0) + (s.missing?.[i] ? 0 : v);
        return run[i] ?? 0;
      })
    }));
    // Draw the topmost series first so lower ones stay visible on top of it.
    const rev = renderChartSVG({ ...ch, spec: { ...ch.spec, type: "area" }, series: [...cum].reverse() }, [...colors.slice(0, cum.length)].reverse());
    return rev;
  }

  const horizontal = t === "bar" || t === "barStacked";
  const stacked = t === "columnStacked" || t === "barStacked";
  const useSecondary = !horizontal && !stacked && ch.series.length >= 2 && (t === "combo" || Boolean(ch.spec.secondaryAxis));
  const primaryCount = useSecondary ? ch.series.length - 1 : ch.series.length;
  const n = ch.categories.length;

  // Primary axis value extent
  let lo = 0;
  let hi = 0;
  for (let i = 0; i < n; i++) {
    let pos = 0;
    let neg = 0;
    for (let si = 0; si < primaryCount; si++) {
      const s = ch.series[si];
      if (!s || s.missing?.[i]) continue;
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

  // Secondary right Y-axis extent (for combo or secondaryAxis)
  let sLo = 0;
  let sHi = 0;
  let sStep = 1;
  if (useSecondary) {
    const sec = ch.series[ch.series.length - 1];
    if (sec) {
      for (let i = 0; i < n; i++) {
        if (sec.missing?.[i]) continue;
        const v = sec.values[i] ?? 0;
        sHi = Math.max(sHi, v);
        sLo = Math.min(sLo, v);
      }
    }
    sStep = niceStep((sHi - sLo) / 4 || 1);
    sHi = Math.ceil(sHi / sStep) * sStep;
    sLo = Math.floor(sLo / sStep) * sStep;
    if (sHi === sLo) sHi = sLo + sStep;
  }

  const legend = ch.series.length > 1;
  const padL = horizontal ? 70 : 48;
  const padR = useSecondary ? 44 : 12;
  const padT = legend ? 22 : 12;
  const padB = horizontal ? 22 : 30;
  const plotW = w - padL - padR;
  const plotH = h - padT - padB;
  const valPx = (v: number): number =>
    horizontal ? padL + ((v - lo) / (hi - lo)) * plotW : padT + plotH - ((v - lo) / (hi - lo)) * plotH;
  const secValPx = (v: number): number => padT + plotH - ((v - sLo) / (sHi - sLo)) * plotH;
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
  if (useSecondary) {
    const secColor = colors[(ch.series.length - 1) % colors.length] ?? "#f59e0b";
    parts.push(`<line x1="${String(w - padR)}" y1="${String(padT)}" x2="${String(w - padR)}" y2="${String(padT + plotH)}" stroke="${secColor}" stroke-opacity="0.5"/>`);
    for (let v = sLo; v <= sHi + sStep / 2; v += sStep) {
      const p = secValPx(v).toFixed(1);
      parts.push(`<text x="${String(w - padR + 4)}" y="${(Number(p) + 3).toFixed(1)}" font-size="8.5" text-anchor="start" fill="${secColor}">${escapeXML(formatTick(v))}</text>`);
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
  const showLabels = Boolean(ch.spec.showDataLabels);

  const drawLineSeries = (s: ChartData["series"][number], si: number, yMap: (v: number) => number, isArea: boolean, isScatter: boolean): void => {
    const color = colors[si % colors.length] ?? "#2563eb";
    const segments: Array<{ indices: number[]; pts: string[] }> = [];
    let cur: { indices: number[]; pts: string[] } | null = null;
    s.values.forEach((v, i) => {
      if (s.missing?.[i]) {
        cur = null;
        return;
      }
      const pt = `${catCenter(i).toFixed(1)},${yMap(v).toFixed(1)}`;
      if (!cur) {
        cur = { indices: [i], pts: [pt] };
        segments.push(cur);
      } else {
        cur.indices.push(i);
        cur.pts.push(pt);
      }
    });
    for (const seg of segments) {
      if (isArea && seg.pts.length > 1) {
        const firstIdx = seg.indices[0] ?? 0;
        const lastIdx = seg.indices[seg.indices.length - 1] ?? 0;
        const first = catCenter(firstIdx).toFixed(1);
        const last = catCenter(lastIdx).toFixed(1);
        parts.push(`<polygon points="${first},${zero.toFixed(1)} ${seg.pts.join(" ")} ${last},${zero.toFixed(1)}" fill="${color}" fill-opacity="0.28" stroke="none"/>`);
      }
      if (!isScatter && seg.pts.length > 1) {
        parts.push(`<polyline fill="none" stroke="${color}" stroke-width="2" points="${seg.pts.join(" ")}"/>`);
      }
    }
    s.values.forEach((v, i) => {
      if (s.missing?.[i]) return;
      const cx = catCenter(i);
      const cy = yMap(v);
      const r = isArea ? 2 : 3.5;
      parts.push(`<circle cx="${cx.toFixed(1)}" cy="${cy.toFixed(1)}" r="${String(r)}" fill="${color}">${tip(s.name, i, v)}</circle>`);
      if (showLabels) {
        parts.push(`<text x="${cx.toFixed(1)}" y="${(cy - 6).toFixed(1)}" font-size="8.5" text-anchor="middle" fill="#334155">${escapeXML(formatTick(v))}</text>`);
      }
    });
  };

  if (t === "line" || t === "scatter" || t === "area") {
    for (let si = 0; si < primaryCount; si++) {
      const s = ch.series[si];
      if (s) drawLineSeries(s, si, valPx, t === "area", t === "scatter");
    }
  } else {
    const groupW = band * 0.72;
    const barW = stacked ? groupW : groupW / Math.max(1, primaryCount);
    const posAcc = new Array<number>(n).fill(0);
    const negAcc = new Array<number>(n).fill(0);
    for (let si = 0; si < primaryCount; si++) {
      const s = ch.series[si];
      if (!s) continue;
      const color = colors[si % colors.length] ?? "#2563eb";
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
        if (showLabels) {
          if (horizontal) {
            const lx = v >= 0 ? start + len + 3 : start - 3;
            parts.push(`<text x="${lx.toFixed(1)}" y="${(off + thick / 2 + 3).toFixed(1)}" font-size="8.5" text-anchor="${v >= 0 ? "start" : "end"}" fill="#334155">${escapeXML(formatTick(v))}</text>`);
          } else {
            const ly = v >= 0 ? start - 3 : start + len + 9;
            parts.push(`<text x="${(off + thick / 2).toFixed(1)}" y="${ly.toFixed(1)}" font-size="8.5" text-anchor="middle" fill="#334155">${escapeXML(formatTick(v))}</text>`);
          }
        }
      });
    }
  }

  // Secondary series overlay (drawn as bold line on right Y-axis)
  if (useSecondary) {
    const secIdx = ch.series.length - 1;
    const sec = ch.series[secIdx];
    if (sec) drawLineSeries(sec, secIdx, secValPx, false, false);
  }

  // Linear trendline with equation & R² on primary series 0 (vertical charts)
  if (ch.spec.showTrendline && !horizontal) {
    const xs: number[] = [];
    const ys: number[] = [];
    firstSeries.values.forEach((v, i) => {
      if (firstSeries.missing?.[i]) return;
      xs.push(i + 1);
      ys.push(v);
    });
    const tr = computeLinearTrendline(xs, ys);
    if (tr) {
      const x1 = catCenter(0);
      const x2 = catCenter(n - 1);
      const y1 = Math.max(padT, Math.min(padT + plotH, valPx(tr.slope * 1 + tr.intercept)));
      const y2 = Math.max(padT, Math.min(padT + plotH, valPx(tr.slope * n + tr.intercept)));
      parts.push(`<line x1="${x1.toFixed(1)}" y1="${y1.toFixed(1)}" x2="${x2.toFixed(1)}" y2="${y2.toFixed(1)}" stroke="#dc2626" stroke-width="1.6" stroke-dasharray="5 3"/>`);
      const sign = tr.intercept >= 0 ? "+" : "−";
      const eq = `y = ${formatShortNum(tr.slope)}x ${sign} ${formatShortNum(Math.abs(tr.intercept))}  (R² = ${tr.r2.toFixed(2)})`;
      parts.push(`<rect x="${String(padL + 4)}" y="${String(padT + 2)}" width="${String(Math.min(plotW - 8, eq.length * 5.2 + 12))}" height="15" rx="3" fill="rgba(255,255,255,0.88)" stroke="#fca5a5"/>`);
      parts.push(`<text x="${String(padL + 10)}" y="${String(padT + 12.5)}" font-size="8.5" font-weight="600" fill="#b91c1c">${escapeXML(eq)}</text>`);
    }
  }

  const labelStep = !horizontal && n > 8 ? Math.ceil(n / 7) : 1;
  ch.categories.forEach((cat, i) => {
    if (labelStep > 1 && i % labelStep !== 0 && i !== n - 1) return;
    if (labelStep > 1 && i === n - 1 && (n - 1) % labelStep < Math.ceil(labelStep / 2)) return;
    const maxLen = horizontal ? 11 : 10;
    const label = escapeXML(cat.length > maxLen ? `${cat.slice(0, maxLen - 1)}…` : cat);
    parts.push(
      horizontal
        ? `<text x="${String(padL - 5)}" y="${(catCenter(i) + 3).toFixed(1)}" font-size="9" text-anchor="end" fill="#64748b">${label}</text>`
        : `<text x="${catCenter(i).toFixed(1)}" y="${String(h - 12)}" font-size="9" text-anchor="middle" fill="#64748b">${label}</text>`
    );
  });
  if (legend) {
    let lx = padL;
    ch.series.forEach((s, si) => {
      const color = colors[si % colors.length] ?? "#2563eb";
      const name = s.name.length > 14 ? `${s.name.slice(0, 13)}…` : s.name;
      parts.push(`<rect x="${String(lx)}" y="6" width="9" height="9" rx="2" fill="${color}"/>`);
      parts.push(`<text x="${String(lx + 13)}" y="14" font-size="9.5" fill="#334155">${escapeXML(name)}</text>`);
      lx += 22 + name.length * 5.6;
    });
  }
  parts.push("</svg>");
  return themeChartSvg(parts.join(""));
}

const svgOpen = (w: number, h: number): string =>
  `<svg viewBox="0 0 ${String(w)} ${String(h)}" width="100%" height="100%" xmlns="http://www.w3.org/2000/svg">`;

function renderRadarSVG(ch: ChartData, w: number, h: number, colors: string[]): string {
  const n = ch.categories.length;
  const cx = w / 2;
  const cy = h / 2 + 6;
  const R = Math.min(w, h) / 2 - 30;
  let hi = 0;
  for (const s of ch.series) for (const v of s.values) hi = Math.max(hi, v);
  const step = niceStep(hi / 4 || 1);
  hi = Math.ceil(hi / step) * step || 1;
  const pt = (i: number, v: number): [number, number] => {
    const a = -Math.PI / 2 + (2 * Math.PI * i) / Math.max(1, n);
    const r = (Math.max(0, v) / hi) * R;
    return [cx + Math.cos(a) * r, cy + Math.sin(a) * r];
  };
  const parts = [svgOpen(w, h)];
  for (let v = step; v <= hi + step / 2; v += step) {
    const ring = Array.from({ length: n }, (_, i) => pt(i, v).map((q) => q.toFixed(1)).join(",")).join(" ");
    parts.push(`<polygon points="${ring}" fill="none" stroke="#e2e6ec"/>`);
    parts.push(`<text x="${String(cx + 3)}" y="${(cy - (v / hi) * R).toFixed(1)}" font-size="8" fill="#64748b">${escapeXML(formatTick(v))}</text>`);
  }
  ch.categories.forEach((cat, i) => {
    const [x, y] = pt(i, hi);
    const [lx, ly] = pt(i, hi * 1.12);
    parts.push(`<line x1="${String(cx)}" y1="${String(cy)}" x2="${x.toFixed(1)}" y2="${y.toFixed(1)}" stroke="#e2e6ec"/>`);
    parts.push(`<text x="${lx.toFixed(1)}" y="${(ly + 3).toFixed(1)}" font-size="9" text-anchor="middle" fill="#64748b">${escapeXML(cat.length > 10 ? `${cat.slice(0, 9)}…` : cat)}</text>`);
  });
  ch.series.forEach((s, si) => {
    const color = colors[si % colors.length] ?? "#2563eb";
    const poly = s.values.map((v, i) => pt(i, s.missing?.[i] ? 0 : v).map((q) => q.toFixed(1)).join(",")).join(" ");
    parts.push(`<polygon points="${poly}" fill="${color}" fill-opacity="0.18" stroke="${color}" stroke-width="2"/>`);
    s.values.forEach((v, i) => {
      const [x, y] = pt(i, s.missing?.[i] ? 0 : v);
      parts.push(`<circle cx="${x.toFixed(1)}" cy="${y.toFixed(1)}" r="3" fill="${color}"><title>${escapeXML(`${s.name} / ${ch.categories[i] ?? ""}: ${String(v)}`)}</title></circle>`);
    });
  });
  parts.push("</svg>");
  return themeChartSvg(parts.join(""));
}

function renderFunnelSVG(ch: ChartData, w: number, h: number, colors: string[]): string {
  const s = ch.series[0];
  if (!s) return "";
  const n = ch.categories.length;
  const max = Math.max(1e-9, ...s.values.map((v) => Math.abs(v)));
  const padT = 10;
  const rowH = (h - padT * 2) / Math.max(1, n);
  const labelW = 70;
  const plotW = w - labelW - 14;
  const parts = [svgOpen(w, h)];
  s.values.forEach((v, i) => {
    const bw = Math.max(2, (Math.abs(v) / max) * plotW);
    const x = labelW + (plotW - bw) / 2;
    const y = padT + i * rowH;
    const color = colors[i % colors.length] ?? "#2563eb";
    parts.push(`<rect x="${x.toFixed(1)}" y="${(y + 2).toFixed(1)}" width="${bw.toFixed(1)}" height="${Math.max(4, rowH - 4).toFixed(1)}" fill="${color}"><title>${escapeXML(`${ch.categories[i] ?? ""}: ${String(v)}`)}</title></rect>`);
    const cat = ch.categories[i] ?? "";
    parts.push(`<text x="${String(labelW - 5)}" y="${(y + rowH / 2 + 3).toFixed(1)}" font-size="9" text-anchor="end" fill="#64748b">${escapeXML(cat.length > 11 ? `${cat.slice(0, 10)}…` : cat)}</text>`);
    parts.push(`<text x="${(labelW + plotW / 2).toFixed(1)}" y="${(y + rowH / 2 + 3).toFixed(1)}" font-size="9" text-anchor="middle" fill="#ffffff">${escapeXML(formatTick(v))}</text>`);
  });
  parts.push("</svg>");
  return themeChartSvg(parts.join(""));
}

/** Bubble chart: series 1 = X, series 2 = Y, series 3 (optional) = bubble size; categories label the bubbles. */
function renderBubbleSVG(ch: ChartData, w: number, h: number, colors: string[]): string {
  const xs = ch.series[0]?.values ?? [];
  const ys = ch.series[1]?.values ?? xs;
  const zs = ch.series[2]?.values ?? ys.map(() => 1);
  const n = Math.min(xs.length, ys.length);
  if (n === 0) return "";
  const xLo = Math.min(0, ...xs.slice(0, n));
  const xHi0 = Math.max(...xs.slice(0, n));
  const yLo = Math.min(0, ...ys.slice(0, n));
  const yHi0 = Math.max(...ys.slice(0, n));
  const xs2 = niceStep((xHi0 - xLo) / 4 || 1);
  const ys2 = niceStep((yHi0 - yLo) / 4 || 1);
  const xHi = Math.ceil(xHi0 / xs2) * xs2 || xs2;
  const yHi = Math.ceil(yHi0 / ys2) * ys2 || ys2;
  const padL = 44;
  const padR = 14;
  const padT = 14;
  const padB = 26;
  const px = (v: number): number => padL + ((v - xLo) / (xHi - xLo || 1)) * (w - padL - padR);
  const py = (v: number): number => h - padB - ((v - yLo) / (yHi - yLo || 1)) * (h - padT - padB);
  const zMax = Math.max(1e-9, ...zs.slice(0, n).map((z) => Math.abs(z)));
  const parts = [svgOpen(w, h)];
  for (let v = yLo; v <= yHi + ys2 / 2; v += ys2) {
    parts.push(`<line x1="${String(padL)}" y1="${py(v).toFixed(1)}" x2="${String(w - padR)}" y2="${py(v).toFixed(1)}" stroke="#e2e6ec"/>`);
    parts.push(`<text x="${String(padL - 5)}" y="${(py(v) + 3).toFixed(1)}" font-size="9" text-anchor="end" fill="#64748b">${escapeXML(formatTick(v))}</text>`);
  }
  for (let v = xLo; v <= xHi + xs2 / 2; v += xs2) {
    parts.push(`<text x="${px(v).toFixed(1)}" y="${String(h - 10)}" font-size="9" text-anchor="middle" fill="#64748b">${escapeXML(formatTick(v))}</text>`);
  }
  for (let i = 0; i < n; i++) {
    const r = 5 + Math.sqrt(Math.abs(zs[i] ?? 1) / zMax) * 16;
    const color = colors[i % colors.length] ?? "#2563eb";
    parts.push(`<circle cx="${px(xs[i] ?? 0).toFixed(1)}" cy="${py(ys[i] ?? 0).toFixed(1)}" r="${r.toFixed(1)}" fill="${color}" fill-opacity="0.55" stroke="${color}"><title>${escapeXML(`${ch.categories[i] ?? ""}: (${String(xs[i])}, ${String(ys[i])}) size ${String(zs[i])}`)}</title></circle>`);
  }
  parts.push("</svg>");
  return themeChartSvg(parts.join(""));
}

function renderWaterfallSVG(ch: ChartData, w: number, h: number, colors: string[]): string {
  const s = ch.series[0];
  if (!s) return "";
  const n = ch.categories.length;
  interface Bar { cat: string; from: number; to: number; val: number; isTotal: boolean }
  const bars: Bar[] = [];
  let running = 0;
  let lo = 0;
  let hi = 0;
  for (let i = 0; i < n; i++) {
    const cat = ch.categories[i] ?? "";
    const v = s.missing?.[i] ? 0 : (s.values[i] ?? 0);
    const isTotal = i === n - 1 && /^(total|grand total|balance|subtotal)/i.test(cat.trim());
    const from = isTotal ? 0 : running;
    const to = isTotal ? v : running + v;
    running = to;
    bars.push({ cat, from, to, val: v, isTotal });
    lo = Math.min(lo, from, to);
    hi = Math.max(hi, from, to);
  }
  const step = niceStep((hi - lo) / 4 || 1);
  hi = Math.ceil(hi / step) * step;
  lo = Math.floor(lo / step) * step;
  if (hi === lo) hi = lo + step;

  const padL = 48;
  const padR = 12;
  const padT = 16;
  const padB = 30;
  const plotW = w - padL - padR;
  const plotH = h - padT - padB;
  const yPx = (v: number): number => padT + plotH - ((v - lo) / (hi - lo)) * plotH;
  const band = plotW / Math.max(1, n);
  const barW = Math.max(8, band * 0.62);

  const parts: string[] = [
    `<svg viewBox="0 0 ${String(w)} ${String(h)}" width="100%" height="100%" xmlns="http://www.w3.org/2000/svg">`
  ];
  for (let v = lo; v <= hi + step / 2; v += step) {
    const p = yPx(v).toFixed(1);
    parts.push(`<line x1="${String(padL)}" y1="${p}" x2="${String(w - padR)}" y2="${p}" stroke="#e2e6ec"/>`);
    parts.push(`<text x="${String(padL - 5)}" y="${(Number(p) + 3).toFixed(1)}" font-size="9" text-anchor="end" fill="#64748b">${escapeXML(formatTick(v))}</text>`);
  }
  parts.push(`<line x1="${String(padL)}" y1="${yPx(0).toFixed(1)}" x2="${String(w - padR)}" y2="${yPx(0).toFixed(1)}" stroke="#94a3b8"/>`);

  const totalColor = colors[0] ?? "#2563eb";
  bars.forEach((b, i) => {
    const x = padL + i * band + (band - barW) / 2;
    const y1 = yPx(b.from);
    const y2 = yPx(b.to);
    const top = Math.min(y1, y2);
    const height = Math.max(1.5, Math.abs(y2 - y1));
    const fill = b.isTotal ? totalColor : b.val >= 0 ? "#16a34a" : "#dc2626";
    parts.push(`<rect x="${x.toFixed(1)}" y="${top.toFixed(1)}" width="${barW.toFixed(1)}" height="${height.toFixed(1)}" fill="${fill}"><title>${escapeXML(`${b.cat}: ${String(b.val)}`)}</title></rect>`);
    if (i < n - 1) {
      const nextX = padL + (i + 1) * band + (band - barW) / 2;
      const cy = yPx(b.to).toFixed(1);
      parts.push(`<line x1="${(x + barW).toFixed(1)}" y1="${cy}" x2="${nextX.toFixed(1)}" y2="${cy}" stroke="#94a3b8" stroke-dasharray="2.5 2"/>`);
    }
    if (ch.spec.showDataLabels) {
      const ly = b.val >= 0 ? top - 3 : top + height + 9;
      parts.push(`<text x="${(x + barW / 2).toFixed(1)}" y="${ly.toFixed(1)}" font-size="8.5" text-anchor="middle" fill="#334155">${escapeXML(formatTick(b.val))}</text>`);
    }
    const short = b.cat.length > 9 ? `${b.cat.slice(0, 8)}…` : b.cat;
    parts.push(`<text x="${(x + barW / 2).toFixed(1)}" y="${String(h - 12)}" font-size="8.5" text-anchor="middle" fill="#64748b">${escapeXML(short)}</text>`);
  });
  parts.push("</svg>");
  return themeChartSvg(parts.join(""));
}

function renderParetoSVG(ch: ChartData, w: number, h: number, colors: string[]): string {
  const s = ch.series[0];
  if (!s) return "";
  const items: Array<{ cat: string; val: number }> = [];
  for (let i = 0; i < ch.categories.length; i++) {
    if (s.missing?.[i]) continue;
    items.push({ cat: ch.categories[i] ?? "", val: Math.max(0, s.values[i] ?? 0) });
  }
  items.sort((a, b) => b.val - a.val);
  const total = items.reduce((a, b) => a + b.val, 0) || 1;
  const maxVal = items[0]?.val ?? 1;
  const step = niceStep(maxVal / 4 || 1);
  const hi = Math.max(step, Math.ceil(maxVal / step) * step);

  const padL = 46;
  const padR = 38;
  const padT = 16;
  const padB = 30;
  const plotW = w - padL - padR;
  const plotH = h - padT - padB;
  const yVal = (v: number): number => padT + plotH - (v / hi) * plotH;
  const yPct = (p: number): number => padT + plotH - p * plotH;
  const band = plotW / Math.max(1, items.length);
  const barW = Math.max(6, band * 0.68);
  const barColor = colors[0] ?? "#2563eb";
  const lineColor = colors[1] ?? "#f59e0b";

  const parts: string[] = [
    `<svg viewBox="0 0 ${String(w)} ${String(h)}" width="100%" height="100%" xmlns="http://www.w3.org/2000/svg">`
  ];
  for (let v = 0; v <= hi + step / 2; v += step) {
    const p = yVal(v).toFixed(1);
    parts.push(`<line x1="${String(padL)}" y1="${p}" x2="${String(w - padR)}" y2="${p}" stroke="#e2e6ec"/>`);
    parts.push(`<text x="${String(padL - 5)}" y="${(Number(p) + 3).toFixed(1)}" font-size="8.5" text-anchor="end" fill="#64748b">${escapeXML(formatTick(v))}</text>`);
  }
  for (const pct of [0, 0.25, 0.5, 0.75, 1]) {
    const p = yPct(pct).toFixed(1);
    parts.push(`<text x="${String(w - padR + 4)}" y="${(Number(p) + 3).toFixed(1)}" font-size="8.5" text-anchor="start" fill="${lineColor}">${String(Math.round(pct * 100))}%</text>`);
  }
  // 80% Pareto guide
  const y80 = yPct(0.8).toFixed(1);
  parts.push(`<line x1="${String(padL)}" y1="${y80}" x2="${String(w - padR)}" y2="${y80}" stroke="${lineColor}" stroke-opacity="0.45" stroke-dasharray="3 3"/>`);

  let acc = 0;
  const pts: string[] = [];
  items.forEach((it, i) => {
    acc += it.val;
    const cx = padL + band * (i + 0.5);
    const x = cx - barW / 2;
    const top = yVal(it.val);
    const bh = padT + plotH - top;
    parts.push(`<rect x="${x.toFixed(1)}" y="${top.toFixed(1)}" width="${barW.toFixed(1)}" height="${bh.toFixed(1)}" fill="${barColor}"><title>${escapeXML(`${it.cat}: ${String(it.val)} (${String(Math.round((acc / total) * 100))}%)`)}</title></rect>`);
    if (ch.spec.showDataLabels) {
      parts.push(`<text x="${cx.toFixed(1)}" y="${(top - 3).toFixed(1)}" font-size="8" text-anchor="middle" fill="#334155">${escapeXML(formatTick(it.val))}</text>`);
    }
    pts.push(`${cx.toFixed(1)},${yPct(acc / total).toFixed(1)}`);
    const short = it.cat.length > 9 ? `${it.cat.slice(0, 8)}…` : it.cat;
    parts.push(`<text x="${cx.toFixed(1)}" y="${String(h - 12)}" font-size="8.5" text-anchor="middle" fill="#64748b">${escapeXML(short)}</text>`);
  });
  if (pts.length > 1) {
    parts.push(`<polyline fill="none" stroke="${lineColor}" stroke-width="2" points="${pts.join(" ")}"/>`);
  }
  pts.forEach((p) => {
    const [cx, cy] = p.split(",");
    parts.push(`<circle cx="${cx ?? "0"}" cy="${cy ?? "0"}" r="2.8" fill="${lineColor}"/>`);
  });
  parts.push("</svg>");
  return themeChartSvg(parts.join(""));
}

function renderHistogramSVG(ch: ChartData, w: number, h: number, colors: string[]): string {
  const vals: number[] = [];
  for (const s of ch.series) {
    s.values.forEach((v, i) => {
      if (!s.missing?.[i] && Number.isFinite(v)) vals.push(v);
    });
  }
  const bins = computeHistogramBins(vals);
  if (bins.length === 0) {
    return `<svg viewBox="0 0 ${String(w)} ${String(h)}"><text x="20" y="40" fill="currentColor">No numeric data</text></svg>`;
  }
  const maxC = Math.max(...bins.map((b) => b.count), 1);
  const step = Math.max(1, Math.ceil(niceStep(maxC / 4 || 1)));
  const hi = Math.ceil(maxC / step) * step;

  const padL = 40;
  const padR = 12;
  const padT = 16;
  const padB = 30;
  const plotW = w - padL - padR;
  const plotH = h - padT - padB;
  const yPx = (v: number): number => padT + plotH - (v / hi) * plotH;
  const bw = plotW / bins.length;
  const fill = colors[0] ?? "#2563eb";

  const parts: string[] = [
    `<svg viewBox="0 0 ${String(w)} ${String(h)}" width="100%" height="100%" xmlns="http://www.w3.org/2000/svg">`
  ];
  for (let v = 0; v <= hi; v += step) {
    const p = yPx(v).toFixed(1);
    parts.push(`<line x1="${String(padL)}" y1="${p}" x2="${String(w - padR)}" y2="${p}" stroke="#e2e6ec"/>`);
    parts.push(`<text x="${String(padL - 5)}" y="${(Number(p) + 3).toFixed(1)}" font-size="8.5" text-anchor="end" fill="#64748b">${String(v)}</text>`);
  }
  bins.forEach((b, i) => {
    const x = padL + i * bw;
    const top = yPx(b.count);
    const bh = padT + plotH - top;
    parts.push(`<rect x="${x.toFixed(1)}" y="${top.toFixed(1)}" width="${Math.max(2, bw - 1).toFixed(1)}" height="${bh.toFixed(1)}" fill="${fill}" stroke="#fff" stroke-width="1"><title>${escapeXML(`[${b.label}]: ${String(b.count)}`)}</title></rect>`);
    if (ch.spec.showDataLabels && b.count > 0) {
      parts.push(`<text x="${(x + bw / 2).toFixed(1)}" y="${(top - 3).toFixed(1)}" font-size="8.5" text-anchor="middle" fill="#334155">${String(b.count)}</text>`);
    }
    const short = b.label.length > 10 ? `${b.label.slice(0, 9)}…` : b.label;
    parts.push(`<text x="${(x + bw / 2).toFixed(1)}" y="${String(h - 12)}" font-size="8" text-anchor="middle" fill="#64748b">${escapeXML(short)}</text>`);
  });
  parts.push("</svg>");
  return themeChartSvg(parts.join(""));
}

function renderBoxWhiskerSVG(ch: ChartData, w: number, h: number, colors: string[]): string {
  const entries: Array<{ name: string; stats: BoxStats }> = [];
  for (const s of ch.series) {
    const nums: number[] = [];
    s.values.forEach((v, i) => {
      if (!s.missing?.[i] && Number.isFinite(v)) nums.push(v);
    });
    const st = computeBoxStats(nums);
    if (st) entries.push({ name: s.name, stats: st });
  }
  if (entries.length === 0) {
    return `<svg viewBox="0 0 ${String(w)} ${String(h)}"><text x="20" y="40" fill="currentColor">No data</text></svg>`;
  }
  let lo = Infinity;
  let hi = -Infinity;
  for (const e of entries) {
    lo = Math.min(lo, e.stats.min);
    hi = Math.max(hi, e.stats.max);
  }
  const span = hi - lo || 1;
  const step = niceStep(span / 4 || 1);
  hi = Math.ceil((hi + span * 0.05) / step) * step;
  lo = Math.floor((lo - span * 0.05) / step) * step;
  if (hi === lo) hi = lo + step;

  const padL = 48;
  const padR = 14;
  const padT = 16;
  const padB = 30;
  const plotW = w - padL - padR;
  const plotH = h - padT - padB;
  const yPx = (v: number): number => padT + plotH - ((v - lo) / (hi - lo)) * plotH;
  const band = plotW / entries.length;
  const boxW = Math.min(46, Math.max(16, band * 0.45));

  const parts: string[] = [
    `<svg viewBox="0 0 ${String(w)} ${String(h)}" width="100%" height="100%" xmlns="http://www.w3.org/2000/svg">`
  ];
  for (let v = lo; v <= hi + step / 2; v += step) {
    const p = yPx(v).toFixed(1);
    parts.push(`<line x1="${String(padL)}" y1="${p}" x2="${String(w - padR)}" y2="${p}" stroke="#e2e6ec"/>`);
    parts.push(`<text x="${String(padL - 5)}" y="${(Number(p) + 3).toFixed(1)}" font-size="8.5" text-anchor="end" fill="#64748b">${escapeXML(formatTick(v))}</text>`);
  }

  entries.forEach((e, i) => {
    const cx = padL + band * (i + 0.5);
    const color = colors[i % colors.length] ?? "#2563eb";
    const st = e.stats;
    const yQ1 = yPx(st.q1);
    const yQ3 = yPx(st.q3);
    const yMed = yPx(st.median);
    const yLow = yPx(st.whiskerLow);
    const yHigh = yPx(st.whiskerHigh);
    const yMean = yPx(st.mean);
    const cap = boxW * 0.35;

    parts.push(`<line x1="${cx.toFixed(1)}" y1="${yHigh.toFixed(1)}" x2="${cx.toFixed(1)}" y2="${yQ3.toFixed(1)}" stroke="${color}" stroke-width="1.5"/>`);
    parts.push(`<line x1="${cx.toFixed(1)}" y1="${yQ1.toFixed(1)}" x2="${cx.toFixed(1)}" y2="${yLow.toFixed(1)}" stroke="${color}" stroke-width="1.5"/>`);
    parts.push(`<line x1="${(cx - cap).toFixed(1)}" y1="${yHigh.toFixed(1)}" x2="${(cx + cap).toFixed(1)}" y2="${yHigh.toFixed(1)}" stroke="${color}" stroke-width="1.5"/>`);
    parts.push(`<line x1="${(cx - cap).toFixed(1)}" y1="${yLow.toFixed(1)}" x2="${(cx + cap).toFixed(1)}" y2="${yLow.toFixed(1)}" stroke="${color}" stroke-width="1.5"/>`);
    parts.push(
      `<rect x="${(cx - boxW / 2).toFixed(1)}" y="${yQ3.toFixed(1)}" width="${boxW.toFixed(1)}" height="${Math.max(2, yQ1 - yQ3).toFixed(1)}" fill="${color}" fill-opacity="0.28" stroke="${color}" stroke-width="1.5"><title>${escapeXML(`${e.name}: min=${formatShortNum(st.min)}, Q1=${formatShortNum(st.q1)}, median=${formatShortNum(st.median)}, Q3=${formatShortNum(st.q3)}, max=${formatShortNum(st.max)}`)}</title></rect>`
    );
    parts.push(`<line x1="${(cx - boxW / 2).toFixed(1)}" y1="${yMed.toFixed(1)}" x2="${(cx + boxW / 2).toFixed(1)}" y2="${yMed.toFixed(1)}" stroke="${color}" stroke-width="2.2"/>`);
    // Mean "×" marker
    parts.push(`<path d="M${(cx - 3).toFixed(1)},${(yMean - 3).toFixed(1)} l6,6 M${(cx + 3).toFixed(1)},${(yMean - 3).toFixed(1)} l-6,6" stroke="${color}" stroke-width="1.4"/>`);
    for (const out of st.outliers) {
      parts.push(`<circle cx="${cx.toFixed(1)}" cy="${yPx(out).toFixed(1)}" r="2.6" fill="#fff" stroke="${color}" stroke-width="1.4"><title>Outlier: ${String(out)}</title></circle>`);
    }
    if (ch.spec.showDataLabels) {
      parts.push(`<text x="${(cx + boxW / 2 + 4).toFixed(1)}" y="${(yMed + 3).toFixed(1)}" font-size="8" fill="#334155">${escapeXML(formatTick(st.median))}</text>`);
    }
    const short = e.name.length > 12 ? `${e.name.slice(0, 11)}…` : e.name;
    parts.push(`<text x="${cx.toFixed(1)}" y="${String(h - 12)}" font-size="8.5" text-anchor="middle" fill="#64748b">${escapeXML(short)}</text>`);
  });

  parts.push("</svg>");
  return themeChartSvg(parts.join(""));
}

function niceStep(raw: number): number {
  const mag = Math.pow(10, Math.floor(Math.log10(Math.abs(raw))));
  const f = raw / mag;
  return (f <= 1 ? 1 : f <= 2 ? 2 : f <= 5 ? 5 : 10) * mag;
}

function formatTick(v: number): string {
  const a = Math.abs(v);
  if (a >= 1e9) return `${(v / 1e9).toFixed(a >= 1e10 ? 0 : 1)}B`;
  if (a >= 1e6) return `${(v / 1e6).toFixed(a >= 1e7 ? 0 : 1)}M`;
  if (a >= 1e4) return `${(v / 1e3).toFixed(0)}K`;
  return Number.isInteger(v) ? String(v) : v.toFixed(2);
}

function formatShortNum(v: number): string {
  if (Number.isInteger(v)) return String(v);
  return Math.abs(v) >= 100 ? v.toFixed(1) : v.toFixed(2);
}

function renderPieSVG(ch: ChartData, w: number, h: number, hole: boolean, colors: string[]): string {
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
    const next = angle + Math.min(frac, 0.99999) * Math.PI * 2;
    const large = frac > 0.5 ? 1 : 0;
    const color = colors[i % colors.length] ?? "#2563eb";
    const lbl = ch.categories[i] ?? `Item ${String(i + 1)}`;
    const pct = Math.round(frac * 100);
    const d = hole
      ? `M${pt(r, angle)} A${String(r)},${String(r)} 0 ${String(large)},1 ${pt(r, next)} L${pt(ri, next)} A${ri.toFixed(1)},${ri.toFixed(1)} 0 ${String(large)},0 ${pt(ri, angle)} Z`
      : `M${String(cx)},${String(cy)} L${pt(r, angle)} A${String(r)},${String(r)} 0 ${String(large)},1 ${pt(r, next)} Z`;
    parts.push(`<path d="${d}" fill="${color}" stroke="#fff" stroke-width="1"><title>${escapeXML(`${lbl}: ${String(v)} (${String(pct)}%)`)}</title></path>`);
    if (ch.spec.showDataLabels && frac >= 0.06) {
      const mid = (angle + next) / 2;
      const lr = hole ? (r + ri) / 2 : r * 0.65;
      parts.push(`<text x="${(cx + lr * Math.cos(mid)).toFixed(1)}" y="${(cy + lr * Math.sin(mid) + 3).toFixed(1)}" font-size="8.5" font-weight="600" text-anchor="middle" fill="#fff">${String(pct)}%</text>`);
    }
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
  return themeChartSvg(parts.join(""));
}

function escapeXML(s: string): string {
  return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}

/** Neutral chart colors follow the light/dark theme via CSS variables (series colors stay as set). */
const CHART_THEME: ReadonlyArray<[string, string]> = [
  ['fill="#64748b"', 'style="fill:var(--og-ch-muted,#64748b)"'],
  ['fill="#334155"', 'style="fill:var(--og-ch-text,#334155)"'],
  ['stroke="#e2e6ec"', 'style="stroke:var(--og-ch-grid,#e2e6ec)"'],
  ['stroke="#94a3b8"', 'style="stroke:var(--og-ch-axis,#94a3b8)"'],
  ['stroke="#fff"', 'style="stroke:var(--og-bg,#fff)"'],
  ['r="2.6" fill="#fff"', 'r="2.6" style="fill:var(--og-bg,#fff)"'],
  ['fill="rgba(255,255,255,0.88)"', 'style="fill:var(--og-bg,#fff);fill-opacity:0.88"']
];

export function themeChartSvg(svg: string): string {
  let out = svg;
  for (const [from, to] of CHART_THEME) out = out.split(from).join(to);
  return out;
}
