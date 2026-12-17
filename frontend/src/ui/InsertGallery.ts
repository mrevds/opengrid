// Visual pickers of the Insert tab: drop-down galleries (shapes, charts, WordArt) and the
// "Recommended charts / PivotTables" dialogs with live previews of the user's own data.
import type {
  ChartData,
  ChartSuggestion,
  ChartType,
  PivotPreview,
  PivotSuggestion,
  ShapeSpec
} from "../bridge/types";
import { renderChartSVG } from "./ChartOverlay";
import { button, modalShell } from "./InsertDialogs";

export interface GalleryItem {
  html: string;
  label: string;
  /** Text under the tile; tiles without a caption show the label as a tooltip only. */
  caption?: string;
  onClick: () => void;
}

export interface GallerySection {
  title: string;
  items: GalleryItem[];
  /** Tile size: "sm" icon grid (shapes), "lg" picture tiles with captions (charts, WordArt). */
  size?: "sm" | "lg";
}

let openPopup: { el: HTMLElement; close: () => void } | null = null;

/** Opens a gallery under the anchor button. One gallery at a time; Esc or a click outside closes it. */
export function openGallery(
  anchor: HTMLElement,
  sections: GallerySection[],
  footer: Array<{ label: string; onClick: () => void }> = []
): void {
  openPopup?.close();
  const pop = document.createElement("div");
  pop.className = "og-gallery";
  const close = (): void => {
    pop.remove();
    window.removeEventListener("mousedown", onDown, true);
    window.removeEventListener("keydown", onKey, true);
    if (openPopup?.el === pop) openPopup = null;
  };
  const onDown = (e: MouseEvent): void => {
    if (!pop.contains(e.target as Node) && !anchor.contains(e.target as Node)) close();
  };
  const onKey = (e: KeyboardEvent): void => {
    if (e.key === "Escape") {
      e.stopPropagation();
      close();
    }
  };
  for (const sec of sections) {
    const h = document.createElement("div");
    h.className = "og-gallery-title";
    h.textContent = sec.title;
    const grid = document.createElement("div");
    grid.className = `og-gallery-grid ${sec.size === "lg" ? "lg" : "sm"}`;
    for (const it of sec.items) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "og-gallery-tile";
      b.title = it.label;
      b.innerHTML = it.html;
      if (it.caption) {
        const cap = document.createElement("span");
        cap.className = "og-gallery-cap";
        cap.textContent = it.caption;
        b.appendChild(cap);
      }
      b.addEventListener("click", () => {
        close();
        it.onClick();
      });
      grid.appendChild(b);
    }
    pop.append(h, grid);
  }
  if (footer.length > 0) {
    const f = document.createElement("div");
    f.className = "og-gallery-footer";
    for (const it of footer) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "og-cm-item";
      b.textContent = it.label;
      b.addEventListener("click", () => {
        close();
        it.onClick();
      });
      f.appendChild(b);
    }
    pop.appendChild(f);
  }
  document.body.appendChild(pop);
  const r = anchor.getBoundingClientRect();
  const w = pop.offsetWidth;
  pop.style.left = `${String(Math.max(6, Math.min(r.left, window.innerWidth - w - 6)))}px`;
  pop.style.top = `${String(r.bottom + 3)}px`;
  pop.style.maxHeight = `${String(Math.max(160, window.innerHeight - r.bottom - 16))}px`;
  setTimeout(() => {
    window.addEventListener("mousedown", onDown, true);
    window.addEventListener("keydown", onKey, true);
  }, 0);
  openPopup = { el: pop, close };
}

// --- chart thumbnails ---

const C1 = "#2563eb";
const C2 = "#10b981";
const C3 = "#f59e0b";

/** Small schematic picture of a chart type (not data-bound), for galleries and lists. */
export function chartThumbSVG(type: ChartType): string {
  const axis = `<path d="M6 40h52" stroke="#94a3b8" stroke-width="1"/>`;
  let body = "";
  switch (type) {
    case "column":
      body = `${axis}<rect x="9" y="18" width="5" height="22" fill="${C1}"/><rect x="15" y="26" width="5" height="14" fill="${C2}"/><rect x="25" y="10" width="5" height="30" fill="${C1}"/><rect x="31" y="20" width="5" height="20" fill="${C2}"/><rect x="41" y="22" width="5" height="18" fill="${C1}"/><rect x="47" y="14" width="5" height="26" fill="${C2}"/>`;
      break;
    case "columnStacked":
      body = `${axis}<rect x="10" y="22" width="8" height="18" fill="${C1}"/><rect x="10" y="12" width="8" height="10" fill="${C2}"/><rect x="28" y="16" width="8" height="24" fill="${C1}"/><rect x="28" y="6" width="8" height="10" fill="${C2}"/><rect x="46" y="26" width="8" height="14" fill="${C1}"/><rect x="46" y="18" width="8" height="8" fill="${C2}"/>`;
      break;
    case "columnStacked100":
      body = `${axis}<rect x="10" y="6" width="8" height="34" fill="${C2}"/><rect x="10" y="22" width="8" height="18" fill="${C1}"/><rect x="28" y="6" width="8" height="34" fill="${C2}"/><rect x="28" y="14" width="8" height="26" fill="${C1}"/><rect x="46" y="6" width="8" height="34" fill="${C2}"/><rect x="46" y="28" width="8" height="12" fill="${C1}"/>`;
      break;
    case "barStacked100":
      body = `<path d="M8 4v38" stroke="#94a3b8"/><rect x="8" y="8" width="26" height="7" fill="${C1}"/><rect x="34" y="8" width="16" height="7" fill="${C2}"/><rect x="8" y="19" width="18" height="7" fill="${C1}"/><rect x="26" y="19" width="24" height="7" fill="${C2}"/><rect x="8" y="30" width="32" height="7" fill="${C1}"/><rect x="40" y="30" width="10" height="7" fill="${C2}"/>`;
      break;
    case "areaStacked":
      body = `${axis}<path d="M8 40V30l10-6 10 3 10-8 12 4v17z" fill="${C2}" fill-opacity=".7"/><path d="M8 30l10-6 10 3 10-8 12 4v-8l-12-4-10 8-10-3-10 6z" fill="${C1}" fill-opacity=".7"/>`;
      break;
    case "radar":
      body = `<polygon points="32,6 52,20 45,41 19,41 12,20" fill="none" stroke="#cbd5e1"/><polygon points="32,12 46,22 40,36 24,36 18,22" fill="${C1}" fill-opacity=".35" stroke="${C1}" stroke-width="1.6"/>`;
      break;
    case "funnel":
      body = `<rect x="8" y="6" width="48" height="7" fill="${C1}"/><rect x="14" y="16" width="36" height="7" fill="${C2}"/><rect x="20" y="26" width="24" height="7" fill="${C3}"/><rect x="26" y="36" width="12" height="7" fill="${C1}"/>`;
      break;
    case "bubble":
      body = `${axis}<path d="M8 4v36" stroke="#94a3b8"/><circle cx="20" cy="28" r="6" fill="${C1}" fill-opacity=".6"/><circle cx="38" cy="18" r="9" fill="${C2}" fill-opacity=".6"/><circle cx="50" cy="31" r="4" fill="${C3}" fill-opacity=".7"/>`;
      break;
    case "bar":
      body = `<path d="M8 4v38" stroke="#94a3b8"/><rect x="8" y="7" width="34" height="4" fill="${C1}"/><rect x="8" y="12" width="24" height="4" fill="${C2}"/><rect x="8" y="21" width="44" height="4" fill="${C1}"/><rect x="8" y="26" width="30" height="4" fill="${C2}"/><rect x="8" y="34" width="20" height="4" fill="${C1}"/>`;
      break;
    case "barStacked":
      body = `<path d="M8 4v38" stroke="#94a3b8"/><rect x="8" y="8" width="26" height="7" fill="${C1}"/><rect x="34" y="8" width="14" height="7" fill="${C2}"/><rect x="8" y="19" width="18" height="7" fill="${C1}"/><rect x="26" y="19" width="22" height="7" fill="${C2}"/><rect x="8" y="30" width="32" height="7" fill="${C1}"/><rect x="40" y="30" width="10" height="7" fill="${C2}"/>`;
      break;
    case "line":
      body = `${axis}<polyline points="8,30 18,20 28,25 38,10 50,15" fill="none" stroke="${C1}" stroke-width="2.2"/><polyline points="8,36 18,32 28,34 38,26 50,28" fill="none" stroke="${C2}" stroke-width="2.2"/>`;
      break;
    case "area":
      body = `${axis}<path d="M8 40V28l10-10 10 6 10-14 12 6v24z" fill="${C1}" fill-opacity=".55" stroke="${C1}"/><path d="M8 40v-6l10-4 10 3 10-7 12 3v11z" fill="${C2}" fill-opacity=".7"/>`;
      break;
    case "pie":
      body = `<circle cx="32" cy="23" r="17" fill="${C2}"/><path d="M32 23V6a17 17 0 0 1 15.3 24.4z" fill="${C1}"/><path d="M32 23l15.3 7.4A17 17 0 0 1 24 38z" fill="${C3}"/>`;
      break;
    case "doughnut":
      body = `<circle cx="32" cy="23" r="17" fill="${C2}"/><path d="M32 23V6a17 17 0 0 1 15.3 24.4z" fill="${C1}"/><path d="M32 23l15.3 7.4A17 17 0 0 1 24 38z" fill="${C3}"/><circle cx="32" cy="23" r="8.5" fill="var(--og-bg, #fff)"/>`;
      break;
    case "scatter":
      body = `${axis}<path d="M8 4v36" stroke="#94a3b8"/>${[
        [14, 32],
        [19, 27],
        [24, 29],
        [29, 20],
        [34, 22],
        [40, 14],
        [46, 12],
        [51, 8]
      ]
        .map(([x, y]) => `<circle cx="${String(x)}" cy="${String(y)}" r="2.2" fill="${C1}"/>`)
        .join("")}`;
      break;
    case "combo":
      body = `${axis}<rect x="10" y="22" width="7" height="18" fill="${C1}"/><rect x="23" y="14" width="7" height="26" fill="${C1}"/><rect x="36" y="19" width="7" height="21" fill="${C1}"/><rect x="49" y="11" width="7" height="29" fill="${C1}"/><polyline points="13.5,26 26.5,14 39.5,20 52.5,8" fill="none" stroke="${C3}" stroke-width="2.2"/>`;
      break;
    case "waterfall":
      body = `${axis}<rect x="8" y="22" width="8" height="18" fill="${C2}"/><rect x="20" y="12" width="8" height="10" fill="${C2}"/><rect x="32" y="12" width="8" height="14" fill="#ef4444"/><rect x="44" y="26" width="10" height="14" fill="${C1}"/>`;
      break;
    case "pareto":
      body = `${axis}<rect x="9" y="10" width="8" height="30" fill="${C1}"/><rect x="21" y="20" width="8" height="20" fill="${C1}"/><rect x="33" y="28" width="8" height="12" fill="${C1}"/><rect x="45" y="34" width="8" height="6" fill="${C1}"/><polyline points="13,24 25,14 37,9 49,6" fill="none" stroke="${C3}" stroke-width="2"/>`;
      break;
    case "histogram":
      body = `${axis}<rect x="8" y="30" width="10" height="10" fill="${C1}" stroke="#fff"/><rect x="18" y="18" width="10" height="22" fill="${C1}" stroke="#fff"/><rect x="28" y="8" width="10" height="32" fill="${C1}" stroke="#fff"/><rect x="38" y="16" width="10" height="24" fill="${C1}" stroke="#fff"/><rect x="48" y="28" width="10" height="12" fill="${C1}" stroke="#fff"/>`;
      break;
    case "boxWhisker":
      body = `${axis}<line x1="20" y1="8" x2="20" y2="36" stroke="${C1}" stroke-width="1.5"/><rect x="14" y="15" width="12" height="14" fill="${C1}" fill-opacity=".35" stroke="${C1}"/><line x1="14" y1="22" x2="26" y2="22" stroke="${C1}" stroke-width="2"/><line x1="44" y1="6" x2="44" y2="34" stroke="${C2}" stroke-width="1.5"/><rect x="38" y="13" width="12" height="14" fill="${C2}" fill-opacity=".35" stroke="${C2}"/><line x1="38" y1="19" x2="50" y2="19" stroke="${C2}" stroke-width="2"/>`;
      break;
  }
  return `<svg viewBox="0 0 64 46" width="64" height="46" aria-hidden="true">${body}</svg>`;
}

export const CHART_FAMILIES: Array<{ title: string; types: Array<[ChartType, string]> }> = [
  {
    title: "Column & Bar",
    types: [
      ["column", "Clustered Column"],
      ["columnStacked", "Stacked Column"],
      ["bar", "Clustered Bar"],
      ["barStacked", "Stacked Bar"],
      ["columnStacked100", "100% Stacked Column"],
      ["barStacked100", "100% Stacked Bar"]
    ]
  },
  {
    title: "Line & Area",
    types: [
      ["line", "Line"],
      ["area", "Area"],
      ["areaStacked", "Stacked Area"],
      ["scatter", "Scatter (X, Y)"],
      ["bubble", "Bubble"],
      ["radar", "Radar"]
    ]
  },
  {
    title: "Pie & Doughnut",
    types: [
      ["pie", "Pie"],
      ["doughnut", "Doughnut"]
    ]
  },
  {
    title: "Statistical & Combo",
    types: [
      ["combo", "Combo (2 axes)"],
      ["waterfall", "Waterfall"],
      ["pareto", "Pareto"],
      ["histogram", "Histogram"],
      ["boxWhisker", "Box & Whisker"],
      ["funnel", "Funnel"]
    ]
  }
];

const ALL_CHARTS: Array<[ChartType, string]> = CHART_FAMILIES.flatMap((f) => f.types);

function chartName(t: ChartType): string {
  return ALL_CHARTS.find(([k]) => k === t)?.[1] ?? t;
}

// --- recommended charts dialog ---

interface ListEntry {
  key: string;
  thumb: () => Promise<string>;
  name: string;
  sub: string;
  select: () => Promise<void>;
}

/** Builds a two-pane picker: entries on the left, live preview on the right, "Insert" in the footer. */
function pickerDialog(
  title: string,
  sections: Array<{ title: string; entries: ListEntry[] }>,
  onInsert: (key: string) => void,
  extraFooter?: HTMLElement
): { preview: HTMLDivElement; info: HTMLDivElement; close: () => void } {
  const { body, footer, close, backdrop } = modalShell(title);
  backdrop.querySelector(".og-modal-card")?.classList.add("og-modal-picker");
  body.classList.add("og-picker");
  const list = document.createElement("div");
  list.className = "og-picker-list";
  const right = document.createElement("div");
  right.className = "og-picker-main";
  const info = document.createElement("div");
  info.className = "og-picker-info";
  const preview = document.createElement("div");
  preview.className = "og-picker-preview";
  right.append(info, preview);
  body.append(list, right);

  let current = "";
  const rows: HTMLButtonElement[] = [];
  let first: (() => void) | null = null;
  for (const sec of sections) {
    if (sec.entries.length === 0) continue;
    const h = document.createElement("div");
    h.className = "og-gallery-title";
    h.textContent = sec.title;
    list.appendChild(h);
    for (const en of sec.entries) {
      const row = document.createElement("button");
      row.type = "button";
      row.className = "og-picker-item";
      const th = document.createElement("span");
      th.className = "og-picker-thumb";
      const tx = document.createElement("span");
      tx.className = "og-picker-text";
      const nm = document.createElement("b");
      nm.textContent = en.name;
      const sb = document.createElement("small");
      sb.textContent = en.sub;
      tx.append(nm, sb);
      row.append(th, tx);
      void en
        .thumb()
        .then((html) => {
          th.innerHTML = html;
        })
        .catch(() => {
          th.textContent = "—";
        });
      const pick = (): void => {
        current = en.key;
        for (const r of rows) r.classList.toggle("active", r === row);
        preview.innerHTML = `<div class="og-picker-loading">Building preview…</div>`;
        en.select().catch((err: unknown) => {
          preview.innerHTML = "";
          const e = document.createElement("div");
          e.className = "og-picker-loading";
          e.textContent = String(err);
          preview.appendChild(e);
        });
      };
      row.addEventListener("click", pick);
      row.addEventListener("dblclick", () => {
        close();
        onInsert(en.key);
      });
      rows.push(row);
      first ??= pick;
      list.appendChild(row);
    }
  }
  if (extraFooter) {
    extraFooter.classList.add("og-picker-extra");
    footer.appendChild(extraFooter);
  }
  footer.append(
    button("Cancel", "og-btn", close),
    button("Insert", "og-btn og-btn-primary", () => {
      if (!current) return;
      close();
      onInsert(current);
    })
  );
  first?.();
  return { preview, info, close };
}

function setInfo(info: HTMLDivElement, title: string, text: string): void {
  info.innerHTML = "";
  const h = document.createElement("b");
  h.textContent = title;
  const p = document.createElement("span");
  p.textContent = text;
  info.append(h, p);
}

/** "Recommended Charts": the user's data drawn as each suggested chart, plus every other type. */
export function openRecommendedChartsDialog(opts: {
  suggestions: ChartSuggestion[];
  preview: (type: ChartType) => Promise<ChartData>;
  onInsert: (type: ChartType, title: string) => void;
}): void {
  const cache = new Map<ChartType, Promise<ChartData>>();
  const data = (t: ChartType): Promise<ChartData> => {
    let p = cache.get(t);
    if (!p) {
      p = opts.preview(t);
      cache.set(t, p);
    }
    return p;
  };
  const titles = new Map<string, string>();
  const reasons = new Map<string, string>();
  let ui: { preview: HTMLDivElement; info: HTMLDivElement } | null = null;
  const entry = (key: string, t: ChartType, name: string, sub: string): ListEntry => ({
    key,
    name,
    sub,
    thumb: async () => renderChartSVG(withTitle(await data(t), "")),
    select: async () => {
      const d = await data(t);
      if (!ui) return;
      setInfo(ui.info, titles.get(key) ?? chartName(t), reasons.get(key) ?? "");
      ui.preview.innerHTML = renderChartSVG(withTitle(d, titles.get(key) ?? ""));
    }
  });
  const rec = opts.suggestions.map((s, i) => {
    const key = `rec:${String(i)}:${s.type}`;
    titles.set(key, s.title);
    reasons.set(key, s.reason);
    return entry(key, s.type, chartName(s.type), s.title);
  });
  const all = ALL_CHARTS.map(([t, name]) => {
    const key = `all:${t}`;
    reasons.set(key, "Your data rendered in this style. Double-click to insert.");
    return entry(key, t, name, "");
  });
  ui = pickerDialog(
    "Recommended Charts",
    [
      { title: "Recommended for your data", entries: rec },
      { title: "All Charts", entries: all }
    ],
    (key) => {
      const t = key.split(":").pop() as ChartType;
      opts.onInsert(t, titles.get(key) ?? "");
    }
  );
}

function withTitle(d: ChartData, title: string): ChartData {
  return { ...d, spec: { ...d.spec, title } };
}

// --- recommended pivots dialog ---

function pivotTableHTML(pv: PivotPreview, maxRows: number, maxCols: number): string {
  const esc = (s: string): string => s.replace(/&/g, "&amp;").replace(/</g, "&lt;");
  const cols = pv.headers.slice(0, maxCols);
  const head = cols.map((h) => `<th>${esc(h)}</th>`).join("");
  const rows = pv.rows.slice(0, maxRows);
  const last = pv.rows.length - 1;
  const body = rows
    .map((r, i) => {
      const cls =
        i === last || (maxRows < pv.rows.length && i === rows.length - 1) ? ` class="total"` : "";
      return `<tr${cls}>${cols.map((_, c) => `<td>${esc(r[c] ?? "")}</td>`).join("")}</tr>`;
    })
    .join("");
  return `<table class="og-pv-table"><thead><tr>${head}</tr></thead><tbody>${body}</tbody></table>`;
}

/** "Recommended PivotTables" (and "PivotChart"): previews of ready pivots built from the selection. */
export function openRecommendedPivotsDialog(opts: {
  suggestions: PivotSuggestion[];
  withChart: boolean;
  preview: (p: PivotSuggestion) => Promise<PivotPreview>;
  chartTypeFor: (p: PivotSuggestion) => ChartType;
  onInsert: (p: PivotSuggestion) => void;
  onCustom: () => void;
}): void {
  const cache = new Map<number, Promise<PivotPreview>>();
  const data = (i: number): Promise<PivotPreview> => {
    let p = cache.get(i);
    if (!p) {
      const s = opts.suggestions[i];
      p = s ? opts.preview(s) : Promise.reject(new Error("no option"));
      cache.set(i, p);
    }
    return p;
  };
  const chartOf = (pv: PivotPreview, p: PivotSuggestion, title: string): ChartData => ({
    spec: {
      sheetId: "",
      title,
      type: opts.chartTypeFor(p),
      dataRange: { start: { r: 0, c: 0 }, end: { r: 0, c: 0 } },
      x: 0,
      y: 0,
      width: 0,
      height: 0
    },
    categories: pv.categories,
    series: pv.series
  });
  let ui: { preview: HTMLDivElement; info: HTMLDivElement; close: () => void } | null = null;
  const entries: ListEntry[] = opts.suggestions.map((s, i) => ({
    key: String(i),
    name: s.title,
    sub: s.agg === "COUNT" ? "row count" : s.dateGroup ? "sum by period" : "sum",
    thumb: async () => {
      const pv = await data(i);
      return opts.withChart ? renderChartSVG(chartOf(pv, s, "")) : pivotTableHTML(pv, 4, 3);
    },
    select: async () => {
      const pv = await data(i);
      if (!ui) return;
      const more =
        pv.totalRows > pv.rows.length ? ` Showing first rows of ${String(pv.totalRows)}.` : "";
      setInfo(ui.info, s.title, s.reason + more);
      ui.preview.innerHTML =
        (opts.withChart
          ? `<div class="og-pv-chart">${renderChartSVG(chartOf(pv, s, s.title))}</div>`
          : "") + pivotTableHTML(pv, 14, 8);
    }
  }));
  const custom = button("Blank PivotTable…", "og-btn", () => {
    ui?.close();
    opts.onCustom();
  });
  ui = pickerDialog(
    opts.withChart ? "PivotChart" : "Recommended PivotTables",
    [{ title: "Recommended for your data", entries }],
    (key) => {
      const s = opts.suggestions[Number(key)];
      if (s) opts.onInsert(s);
    },
    custom
  );
}

// --- WordArt-style presets ---

export type WordArtPreset =
  "title" | "subtitle" | "accent" | "stamp" | "approved" | "warning" | "note" | "draft";

export const WORDART: Record<WordArtPreset, { label: string; spec: Partial<ShapeSpec> }> = {
  title: {
    label: "Report Title",
    spec: {
      text: "Report Title",
      fontSize: 28,
      bold: true,
      color: "#1e3a8a",
      fill: "",
      line: "",
      width: 420,
      height: 64
    }
  },
  subtitle: {
    label: "Subtitle",
    spec: {
      text: "November 2026",
      fontSize: 16,
      italic: true,
      color: "#475569",
      fill: "",
      line: "",
      width: 300,
      height: 44
    }
  },
  accent: {
    label: "Accent",
    spec: {
      text: "Monthly Totals",
      fontSize: 22,
      bold: true,
      color: "#ffffff",
      fill: "#2563eb",
      line: "",
      width: 320,
      height: 56,
      align: "center"
    }
  },
  stamp: {
    label: "Stamp: Reviewed",
    spec: {
      text: "REVIEWED",
      fontSize: 20,
      bold: true,
      color: "#b91c1c",
      fill: "",
      line: "#b91c1c",
      width: 220,
      height: 54,
      align: "center"
    }
  },
  approved: {
    label: "Stamp: Approved",
    spec: {
      text: "APPROVED",
      fontSize: 18,
      bold: true,
      color: "#15803d",
      fill: "",
      line: "#15803d",
      width: 240,
      height: 50,
      align: "center"
    }
  },
  warning: {
    label: "Notice",
    spec: {
      text: "Notice: preliminary figures",
      fontSize: 13,
      bold: true,
      color: "#ffffff",
      fill: "#dc2626",
      line: "",
      width: 300,
      height: 44,
      align: "center"
    }
  },
  note: {
    label: "Sticky Note",
    spec: {
      text: "Follow up with vendor",
      fontSize: 12,
      color: "#713f12",
      fill: "#fef08a",
      line: "#eab308",
      width: 200,
      height: 90
    }
  },
  draft: {
    label: "Draft",
    spec: {
      text: "DRAFT",
      fontSize: 36,
      bold: true,
      color: "#cbd5e1",
      fill: "",
      line: "",
      width: 340,
      height: 70,
      align: "center"
    }
  }
};

/** Tile picture for a WordArt preset: the preset's own colours and weight on a sample word. */
const WORDART_SAMPLE: Record<WordArtPreset, string> = {
  title: "Report",
  subtitle: "November",
  accent: "Totals",
  stamp: "REVIEWED",
  approved: "APPROVED",
  warning: "Notice",
  note: "Note",
  draft: "DRAFT"
};

export function wordArtThumb(p: WordArtPreset): string {
  const s = WORDART[p].spec;
  const sample = WORDART_SAMPLE[p];
  // Fit the sample word into the ~80px tile: shrink long words instead of cutting them.
  const px = Math.max(9, Math.min(17, 92 / sample.length, (s.fontSize ?? 12) * 0.65));
  const style = [
    `color:${s.color ?? "#111"}`,
    s.fill ? `background:${s.fill}` : "",
    s.line ? `border:2px solid ${s.line}` : "",
    s.bold ? "font-weight:700" : "",
    s.italic ? "font-style:italic" : "",
    `font-size:${px.toFixed(1)}px`
  ]
    .filter(Boolean)
    .join(";");
  const span = document.createElement("span");
  span.className = "og-wa-thumb";
  span.setAttribute("style", style);
  span.textContent = sample;
  return span.outerHTML;
}
