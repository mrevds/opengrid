import type { EquationDTO, SmartArtDTO, SmartArtNodeDTO } from "../bridge/types";
import { button, modalShell } from "./InsertDialogs";

const SYMBOL_MAP: Record<string, string> = {
  "\\alpha": "α",
  "\\beta": "β",
  "\\gamma": "γ",
  "\\delta": "δ",
  "\\epsilon": "ε",
  "\\theta": "θ",
  "\\lambda": "λ",
  "\\mu": "μ",
  "\\pi": "π",
  "\\rho": "ρ",
  "\\sigma": "σ",
  "\\phi": "φ",
  "\\omega": "ω",
  "\\Delta": "Δ",
  "\\Sigma": "Σ",
  "\\Omega": "Ω",
  "\\sum": "∑",
  "\\int": "∫",
  "\\prod": "∏",
  "\\infty": "∞",
  "\\pm": "±",
  "\\times": "×",
  "\\div": "÷",
  "\\cdot": "·",
  "\\le": "≤",
  "\\ge": "≥",
  "\\ne": "≠",
  "\\approx": "≈",
  "\\to": "→",
  "\\partial": "∂"
};

function escapeHTML(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

function readBracedArg(src: string, start: number): { content: string; next: number } | null {
  if (src[start] !== "{") return null;
  let depth = 0;
  for (let i = start; i < src.length; i++) {
    const ch = src[i];
    if (ch === "{") depth++;
    else if (ch === "}") {
      depth--;
      if (depth === 0) {
        return { content: src.slice(start + 1, i), next: i + 1 };
      }
    }
  }
  return null;
}

function readScriptAtom(src: string, start: number): { content: string; next: number } {
  const braced = readBracedArg(src, start);
  if (braced) return braced;
  if (start >= src.length) return { content: "", next: start };
  if (src[start] === "\\") {
    let end = start + 1;
    while (end < src.length && /[A-Za-z]/.test(src[end] ?? "")) end++;
    return { content: src.slice(start, end), next: end };
  }
  return { content: src[start] ?? "", next: start + 1 };
}

function renderTokensHTML(src: string): string {
  let out = "";
  let i = 0;
  while (i < src.length) {
    const ch = src[i] ?? "";
    if (src.startsWith("\\frac", i)) {
      const num = readBracedArg(src, i + 5);
      const den = num ? readBracedArg(src, num.next) : null;
      if (num && den) {
        out += `<span class="og-math-frac"><span class="og-math-num">${renderTokensHTML(num.content)}</span><span class="og-math-den">${renderTokensHTML(den.content)}</span></span>`;
        i = den.next;
        continue;
      }
    }
    if (src.startsWith("\\sqrt", i)) {
      const arg = readBracedArg(src, i + 5);
      if (arg) {
        out += `<span class="og-math-sqrt"><span class="og-math-rad">&radic;</span><span class="og-math-radicand">${renderTokensHTML(arg.content)}</span></span>`;
        i = arg.next;
        continue;
      }
    }
    if (ch === "\\") {
      let end = i + 1;
      while (end < src.length && /[A-Za-z]/.test(src[end] ?? "")) end++;
      const cmd = src.slice(i, end);
      const sym = SYMBOL_MAP[cmd];
      if (sym) {
        if (cmd === "\\sum" || cmd === "\\int" || cmd === "\\prod") {
          out += `<span class="og-math-nary">${sym}</span>`;
        } else {
          out += sym;
        }
        i = end;
        continue;
      }
      if (cmd === "\\left" || cmd === "\\right") {
        i = end;
        continue;
      }
      out += escapeHTML(cmd.slice(1));
      i = end;
      continue;
    }
    if (ch === "^" || ch === "_") {
      const tag = ch === "^" ? "sup" : "sub";
      const atom = readScriptAtom(src, i + 1);
      out += `<${tag} class="og-math-${tag}">${renderTokensHTML(atom.content)}</${tag}>`;
      i = atom.next;
      continue;
    }
    if (ch === "{" || ch === "}") {
      i++;
      continue;
    }
    out += escapeHTML(ch);
    i++;
  }
  return out;
}

/** Converts LaTeX-style or linear math into XSS-safe formatted HTML for canvas cards and live previews. */
export function renderMathHTML(latex: string): string {
  const trimmed = latex.trim();
  if (!trimmed) return `<span class="og-math-empty">Empty equation</span>`;
  return `<span class="og-math-expr">${renderTokensHTML(trimmed)}</span>`;
}

export const EQUATION_GALLERY: ReadonlyArray<{ label: string; latex: string }> = [
  { label: "Quadratic Formula", latex: `x = \\frac{-b \\pm \\sqrt{b^2 - 4ac}}{2a}` },
  { label: "Pythagorean Theorem", latex: `a^2 + b^2 = c^2` },
  { label: "Area of Circle", latex: `A = \\pi r^2` },
  { label: "Mass–Energy", latex: `E = mc^2` },
  { label: "Gaussian Density", latex: `\\phi(x) = \\frac{1}{\\sqrt{2\\pi}} e^{-\\frac{x^2}{2}}` },
  { label: "Series Sum", latex: `S_n = \\sum_{i=1}^{n} x_i` }
];

const EQUATION_SYMBOLS: ReadonlyArray<[string, string]> = [
  ["a/b", "\\frac{}{}"],
  ["√x", "\\sqrt{}"],
  ["x²", "^2"],
  ["xᵢ", "_i"],
  ["∑", "\\sum_{i=1}^{n} "],
  ["∫", "\\int_{a}^{b} "],
  ["±", "\\pm "],
  ["π", "\\pi "],
  ["α", "\\alpha "],
  ["β", "\\beta "],
  ["≤", "\\le "],
  ["≥", "\\ge "]
];

export function openEquationModal(initial?: EquationDTO): Promise<{ latex: string; fontSize: number; color: string } | null> {
  return new Promise((resolve) => {
    const { body, footer, close } = modalShell(initial ? "Edit Equation" : "Insert Equation");
    let settled = false;
    const finish = (val: { latex: string; fontSize: number; color: string } | null): void => {
      if (settled) return;
      settled = true;
      close();
      resolve(val);
    };

    const galTitle = document.createElement("div");
    galTitle.className = "og-field-label";
    galTitle.textContent = "Common Equations";

    const galGrid = document.createElement("div");
    galGrid.className = "og-eq-gallery";

    const symBar = document.createElement("div");
    symBar.className = "og-eq-symbols";

    const ta = document.createElement("textarea");
    ta.className = "og-textarea og-eq-input";
    ta.rows = 3;
    ta.value = initial?.latex ?? EQUATION_GALLERY[0]?.latex ?? "a^2 + b^2 = c^2";
    ta.placeholder = "Type LaTeX or linear math, e.g. \\frac{-b \\pm \\sqrt{b^2-4ac}}{2a}";

    const controls = document.createElement("div");
    controls.className = "og-eq-controls";
    const sizeLbl = document.createElement("label");
    sizeLbl.textContent = "Size ";
    const sizeIn = document.createElement("input");
    sizeIn.type = "number";
    sizeIn.className = "og-input";
    sizeIn.min = "10";
    sizeIn.max = "48";
    sizeIn.value = String(initial?.fontSize ?? 18);
    sizeIn.style.width = "74px";
    sizeLbl.appendChild(sizeIn);

    const colorLbl = document.createElement("label");
    colorLbl.textContent = "Color ";
    const colorIn = document.createElement("input");
    colorIn.type = "color";
    colorIn.className = "og-shape-color";
    colorIn.value = initial?.color && /^#[0-9a-fA-F]{6}$/.test(initial.color) ? initial.color : "#111827";
    colorLbl.appendChild(colorIn);
    controls.append(sizeLbl, colorLbl);

    const prevLbl = document.createElement("div");
    prevLbl.className = "og-field-label";
    prevLbl.textContent = "Live Preview";
    const preview = document.createElement("div");
    preview.className = "og-eq-preview";

    const syncPreview = (): void => {
      preview.innerHTML = renderMathHTML(ta.value);
      const fs = Math.min(48, Math.max(10, Number.parseFloat(sizeIn.value) || 18));
      preview.style.fontSize = `${String(fs)}px`;
      preview.style.color = colorIn.value;
    };

    for (const item of EQUATION_GALLERY) {
      const card = document.createElement("button");
      card.type = "button";
      card.className = "og-eq-preset-card";
      card.innerHTML = `<span class="og-eq-preset-name">${escapeHTML(item.label)}</span><span class="og-eq-preset-math">${renderMathHTML(item.latex)}</span>`;
      card.addEventListener("click", () => {
        ta.value = item.latex;
        syncPreview();
        ta.focus();
      });
      galGrid.appendChild(card);
    }

    for (const [label, snippet] of EQUATION_SYMBOLS) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "og-btn og-btn-sm";
      b.textContent = label;
      b.addEventListener("click", () => {
        const start = ta.selectionStart;
        const end = ta.selectionEnd;
        ta.value = ta.value.slice(0, start) + snippet + ta.value.slice(end);
        const caret = start + snippet.length;
        ta.setSelectionRange(caret, caret);
        syncPreview();
        ta.focus();
      });
      symBar.appendChild(b);
    }

    ta.addEventListener("input", syncPreview);
    sizeIn.addEventListener("input", syncPreview);
    colorIn.addEventListener("input", syncPreview);
    syncPreview();

    body.append(galTitle, galGrid, symBar, ta, controls, prevLbl, preview);
    footer.append(
      button("Cancel", "og-btn", () => { finish(null); }),
      button(initial ? "Save Equation" : "Insert Equation", "og-btn og-btn-primary", () => {
        const latex = ta.value.trim();
        if (!latex) return;
        const fontSize = Math.min(48, Math.max(10, Number.parseFloat(sizeIn.value) || 18));
        finish({ latex, fontSize, color: colorIn.value });
      })
    );
    ta.focus();
    ta.select();
  });
}

export interface SmartArtLayoutDef {
  id: string;
  label: string;
  category: "List" | "Process" | "Cycle" | "Hierarchy" | "Relationship" | "Matrix" | "Pyramid";
  defaultNodes: ReadonlyArray<{ text: string; level: number }>;
}

export const SMARTART_LAYOUTS: ReadonlyArray<SmartArtLayoutDef> = [
  {
    id: "basic_list",
    label: "Vertical List",
    category: "List",
    defaultNodes: [
      { text: "Define Scope", level: 0 },
      { text: "Gather Data", level: 0 },
      { text: "Review & Publish", level: 0 }
    ]
  },
  {
    id: "basic_process",
    label: "Basic Process",
    category: "Process",
    defaultNodes: [
      { text: "Collect", level: 0 },
      { text: "Transform", level: 0 },
      { text: "Analyze", level: 0 }
    ]
  },
  {
    id: "chevron_process",
    label: "Chevron Process",
    category: "Process",
    defaultNodes: [
      { text: "Stage 1", level: 0 },
      { text: "Stage 2", level: 0 },
      { text: "Stage 3", level: 0 }
    ]
  },
  {
    id: "basic_cycle",
    label: "Cycle",
    category: "Cycle",
    defaultNodes: [
      { text: "Plan", level: 0 },
      { text: "Build", level: 0 },
      { text: "Measure", level: 0 },
      { text: "Improve", level: 0 }
    ]
  },
  {
    id: "org_chart",
    label: "Organization Chart",
    category: "Hierarchy",
    defaultNodes: [
      { text: "Director", level: 0 },
      { text: "Engineering", level: 1 },
      { text: "Operations", level: 1 },
      { text: "Platform", level: 2 }
    ]
  },
  {
    id: "venn",
    label: "Basic Venn",
    category: "Relationship",
    defaultNodes: [
      { text: "Product", level: 0 },
      { text: "Engineering", level: 0 },
      { text: "Customers", level: 0 }
    ]
  },
  {
    id: "basic_matrix",
    label: "2×2 Matrix",
    category: "Matrix",
    defaultNodes: [
      { text: "High Impact / Low Effort", level: 0 },
      { text: "Strategic Bets", level: 0 },
      { text: "Fill-ins", level: 0 },
      { text: "Defer", level: 0 }
    ]
  },
  {
    id: "basic_pyramid",
    label: "Basic Pyramid",
    category: "Pyramid",
    defaultNodes: [
      { text: "Vision", level: 0 },
      { text: "Strategy", level: 0 },
      { text: "Execution", level: 0 }
    ]
  },
  {
    id: "block_list",
    label: "Basic Block List",
    category: "List",
    defaultNodes: [{ text: "Plan", level: 0 }, { text: "Build", level: 0 }, { text: "Test", level: 0 }, { text: "Ship", level: 0 }, { text: "Learn", level: 0 }]
  },
  {
    id: "step_up_process",
    label: "Step Up Process",
    category: "Process",
    defaultNodes: [{ text: "Start", level: 0 }, { text: "Grow", level: 0 }, { text: "Scale", level: 0 }]
  },
  {
    id: "vertical_chevron",
    label: "Vertical Chevron List",
    category: "Process",
    defaultNodes: [{ text: "Discover", level: 0 }, { text: "Design", level: 0 }, { text: "Deliver", level: 0 }]
  },
  {
    id: "timeline",
    label: "Basic Timeline",
    category: "Process",
    defaultNodes: [{ text: "Q1", level: 0 }, { text: "Q2", level: 0 }, { text: "Q3", level: 0 }, { text: "Q4", level: 0 }]
  },
  {
    id: "radial_cycle",
    label: "Radial Cycle",
    category: "Cycle",
    defaultNodes: [{ text: "Core", level: 0 }, { text: "People", level: 0 }, { text: "Process", level: 0 }, { text: "Tools", level: 0 }]
  },
  {
    id: "target",
    label: "Target",
    category: "Relationship",
    defaultNodes: [{ text: "Vision", level: 0 }, { text: "Goals", level: 0 }, { text: "Tasks", level: 0 }]
  },
  {
    id: "funnel",
    label: "Funnel",
    category: "Pyramid",
    defaultNodes: [
      { text: "Leads", level: 0 },
      { text: "Qualified", level: 0 },
      { text: "Closed Won", level: 0 }
    ]
  }
];

const PALETTE_COLORS: Record<string, readonly string[]> = {
  copper: ["#b45309", "#d97706", "#0f766e", "#1d4ed8", "#475569"],
  emerald: ["#047857", "#059669", "#0d9488", "#0284c7", "#334155"],
  cobalt: ["#1d4ed8", "#2563eb", "#0284c7", "#4f46e5", "#475569"],
  slate: ["#334155", "#475569", "#64748b", "#0f766e", "#1e293b"]
};

const SVG_NS = "http://www.w3.org/2000/svg";

function svgEl<K extends keyof SVGElementTagNameMap>(tag: K, attrs: Record<string, string | number>): SVGElementTagNameMap[K] {
  const el = document.createElementNS(SVG_NS, tag);
  for (const [k, v] of Object.entries(attrs)) {
    el.setAttribute(k, String(v));
  }
  return el;
}

function addSvgText(svg: SVGSVGElement, x: number, y: number, text: string, color = "#ffffff", size = 12, maxWidth = 0): void {
  const clipped = text.length > 60 ? `${text.slice(0, 58)}…` : text;
  let fontSize = size;
  let lines = [clipped];
  if (maxWidth > 0) {
    const widthOf = (str: string, fs: number): number => str.length * fs * 0.58;
    const split = (str: string): string[] => {
      const words = str.split(" ");
      if (words.length < 2) return [str];
      let best: string[] = [str];
      let bestMax = Infinity;
      for (let i = 1; i < words.length; i++) {
        const l1 = words.slice(0, i).join(" ");
        const l2 = words.slice(i).join(" ");
        const m = Math.max(l1.length, l2.length);
        if (m < bestMax) {
          bestMax = m;
          best = [l1, l2];
        }
      }
      return best;
    };
    while (fontSize > 8 && Math.max(...lines.map((l) => widthOf(l, fontSize))) > maxWidth) {
      if (lines.length === 1 && fontSize <= size - 1) lines = split(clipped);
      fontSize -= 1;
    }
    const maxChars = Math.max(3, Math.floor(maxWidth / (fontSize * 0.58)));
    lines = lines.map((l) => (l.length > maxChars ? `${l.slice(0, maxChars - 1)}…` : l));
  } else if (clipped.length > 26) {
    lines = [`${clipped.slice(0, 24)}…`];
  }
  const t = svgEl("text", {
    x: x.toFixed(1),
    fill: color,
    "font-size": String(fontSize),
    "font-weight": "600",
    "text-anchor": "middle",
    "dominant-baseline": "central"
  });
  const lineH = fontSize * 1.15;
  lines.forEach((line, i) => {
    const span = svgEl("tspan", { x: x.toFixed(1), y: (y + (i - (lines.length - 1) / 2) * lineH).toFixed(1) });
    span.textContent = line;
    t.appendChild(span);
  });
  svg.appendChild(t);
}

/** Renders a SmartArt diagram (or read-only cached Excel diagram shapes) as crisp inline SVG. */
export function renderSmartArtSVG(spec: SmartArtDTO): SVGSVGElement {
  const w = Math.max(240, spec.width || 420);
  const h = Math.max(150, spec.height || 240);
  const svg = svgEl("svg", { class: "og-smartart-svg", viewBox: `0 0 ${String(w)} ${String(h)}`, preserveAspectRatio: "xMidYMid meet" });
  const colors = PALETTE_COLORS[spec.palette ?? "copper"] ?? PALETTE_COLORS.copper ?? ["#2563eb"];
  const pick = (i: number): string => colors[i % colors.length] ?? "#2563eb";

  if (spec.readOnly && spec.cachedShapes && spec.cachedShapes.length > 0) {
    let maxX = 100;
    let maxY = 100;
    for (const sp of spec.cachedShapes) {
      maxX = Math.max(maxX, sp.x + Math.max(sp.width, 60));
      maxY = Math.max(maxY, sp.y + Math.max(sp.height, 28));
    }
    const sx = (w - 16) / maxX;
    const sy = (h - 16) / maxY;
    for (let i = 0; i < spec.cachedShapes.length; i++) {
      const sp = spec.cachedShapes[i];
      if (!sp) continue;
      const rx = 8 + sp.x * sx;
      const ry = 8 + sp.y * sy;
      const rw = Math.max(24, sp.width * sx);
      const rh = Math.max(18, sp.height * sy);
      const fill = sp.fill || pick(i);
      svg.appendChild(svgEl("rect", { x: rx, y: ry, width: rw, height: rh, rx: sp.kind === "roundRect" ? 8 : 3, fill, stroke: sp.line || "rgba(15,23,42,0.2)" }));
      if (sp.text) addSvgText(svg, rx + rw / 2, ry + rh / 2, sp.text, sp.color || "#ffffff", 11);
    }
    return svg;
  }

  const nodes = spec.nodes.length > 0 ? spec.nodes : [{ id: "n1", text: "Item 1", level: 0 }];
  const pad = 16;

  switch (spec.layout) {
    case "basic_process": {
      const gap = 18;
      const bw = Math.max(48, (w - pad * 2 - gap * Math.max(0, nodes.length - 1)) / nodes.length);
      const bh = Math.min(72, h * 0.44);
      const y = (h - bh) / 2;
      nodes.forEach((n, i) => {
        const x = pad + i * (bw + gap);
        svg.appendChild(svgEl("rect", { x, y, width: bw, height: bh, rx: 8, fill: pick(i) }));
        addSvgText(svg, x + bw / 2, y + bh / 2, n.text, "#ffffff", 12, bw - 10);
        if (i < nodes.length - 1) {
          const ax = x + bw + 3;
          const ay = h / 2;
          svg.appendChild(svgEl("polygon", { points: `${String(ax)},${String(ay - 5)} ${String(ax + 11)},${String(ay)} ${String(ax)},${String(ay + 5)}`, fill: "#64748b" }));
        }
      });
      break;
    }
    case "chevron_process": {
      const gap = 6;
      const bw = Math.max(54, (w - pad * 2 - gap * Math.max(0, nodes.length - 1)) / nodes.length);
      const bh = Math.min(68, h * 0.42);
      const y = (h - bh) / 2;
      const tip = 14;
      nodes.forEach((n, i) => {
        const x = pad + i * (bw + gap);
        const pts = i === 0
          ? `${String(x)},${String(y)} ${String(x + bw - tip)},${String(y)} ${String(x + bw)},${String(y + bh / 2)} ${String(x + bw - tip)},${String(y + bh)} ${String(x)},${String(y + bh)}`
          : `${String(x)},${String(y)} ${String(x + bw - tip)},${String(y)} ${String(x + bw)},${String(y + bh / 2)} ${String(x + bw - tip)},${String(y + bh)} ${String(x)},${String(y + bh)} ${String(x + tip)},${String(y + bh / 2)}`;
        svg.appendChild(svgEl("polygon", { points: pts, fill: pick(i) }));
        addSvgText(svg, x + bw / 2 - 2, y + bh / 2, n.text, "#ffffff", 11, bw - tip - 10);
      });
      break;
    }
    case "basic_cycle": {
      const cx = w / 2;
      const cy = h / 2;
      const rad = Math.min(w, h) * 0.32;
      const nw = Math.min(104, w * 0.25);
      const nh = 34;
      svg.appendChild(svgEl("circle", { cx, cy, r: rad, fill: "none", stroke: "#94a3b8", "stroke-width": 2, "stroke-dasharray": "5 4" }));
      nodes.forEach((n, i) => {
        const ang = -Math.PI / 2 + (i / nodes.length) * Math.PI * 2;
        const x = cx + Math.cos(ang) * rad - nw / 2;
        const y = cy + Math.sin(ang) * rad - nh / 2;
        svg.appendChild(svgEl("rect", { x, y, width: nw, height: nh, rx: 10, fill: pick(i) }));
        addSvgText(svg, x + nw / 2, y + nh / 2, n.text, "#ffffff", 11);
      });
      break;
    }
    case "org_chart": {
      const byLevel = new Map<number, SmartArtNodeDTO[]>();
      let maxLvl = 0;
      for (const n of nodes) {
        const lvl = Math.max(0, Math.min(4, n.level));
        maxLvl = Math.max(maxLvl, lvl);
        const list = byLevel.get(lvl) ?? [];
        list.push(n);
        byLevel.set(lvl, list);
      }
      const rowH = (h - pad * 2) / Math.max(1, maxLvl + 1);
      const nh = Math.min(36, rowH * 0.56);
      const coords = new Map<SmartArtNodeDTO, { cx: number; cy: number; level: number }>();
      for (let lvl = 0; lvl <= maxLvl; lvl++) {
        const row = byLevel.get(lvl) ?? [];
        if (row.length === 0) continue;
        const slot = (w - pad * 2) / row.length;
        const nw = Math.min(116, slot - 12);
        const y = pad + lvl * rowH + (rowH - nh) / 2;
        row.forEach((n, idx) => {
          const cx = pad + idx * slot + slot / 2;
          coords.set(n, { cx, cy: y + nh / 2, level: lvl });
          svg.appendChild(svgEl("rect", { x: cx - nw / 2, y, width: nw, height: nh, rx: 6, fill: pick(lvl) }));
          addSvgText(svg, cx, y + nh / 2, n.text, "#ffffff", 11);
        });
      }
      for (let i = 0; i < nodes.length; i++) {
        const cur = nodes[i];
        if (!cur || cur.level <= 0) continue;
        for (let p = i - 1; p >= 0; p--) {
          const cand = nodes[p];
          if (cand && cand.level === cur.level - 1) {
            const a = coords.get(cand);
            const b = coords.get(cur);
            if (a && b) {
              const midY = (a.cy + b.cy) / 2;
              svg.appendChild(svgEl("path", {
                d: `M ${String(a.cx)} ${String(a.cy + nh / 2)} L ${String(a.cx)} ${String(midY)} L ${String(b.cx)} ${String(midY)} L ${String(b.cx)} ${String(b.cy - nh / 2)}`,
                fill: "none",
                stroke: "#64748b",
                "stroke-width": 1.6
              }));
            }
            break;
          }
        }
      }
      break;
    }
    case "venn": {
      const cx = w / 2;
      const cy = h / 2;
      const r = Math.min(w, h) * 0.27;
      const spread = r * 0.62;
      nodes.slice(0, 5).forEach((n, i) => {
        const ang = -Math.PI / 2 + (i / Math.max(1, Math.min(5, nodes.length))) * Math.PI * 2;
        const x = cx + Math.cos(ang) * spread;
        const y = cy + Math.sin(ang) * spread;
        svg.appendChild(svgEl("circle", { cx: x, cy: y, r, fill: pick(i), "fill-opacity": 0.62, stroke: pick(i), "stroke-width": 1.5 }));
        // Labels sit in the outer, non-overlapping part of each circle.
        const lx = x + Math.cos(ang) * r * 0.42;
        const ly = y + Math.sin(ang) * r * 0.42;
        addSvgText(svg, lx, ly, n.text, "#ffffff", 11, r * 1.1);
      });
      break;
    }
    case "basic_matrix": {
      const cols = 2;
      const rows = Math.max(2, Math.ceil(nodes.length / 2));
      const gap = 8;
      const cw = (w - pad * 2 - gap) / cols;
      const ch = (h - pad * 2 - gap * (rows - 1)) / rows;
      nodes.forEach((n, i) => {
        const r = Math.floor(i / 2);
        const c = i % 2;
        const x = pad + c * (cw + gap);
        const y = pad + r * (ch + gap);
        svg.appendChild(svgEl("rect", { x, y, width: cw, height: ch, rx: 6, fill: pick(i) }));
        addSvgText(svg, x + cw / 2, y + ch / 2, n.text, "#ffffff", 11, cw - 14);
      });
      break;
    }
    case "block_list": {
      const cols = Math.min(3, Math.max(1, Math.ceil(Math.sqrt(nodes.length))));
      const rows = Math.ceil(nodes.length / cols);
      const gap = 10;
      const cw = (w - pad * 2 - gap * (cols - 1)) / cols;
      const ch = Math.min(70, (h - pad * 2 - gap * (rows - 1)) / rows);
      nodes.forEach((n, i) => {
        const x = pad + (i % cols) * (cw + gap);
        const y = pad + Math.floor(i / cols) * (ch + gap);
        svg.appendChild(svgEl("rect", { x, y, width: cw, height: ch, rx: 6, fill: pick(i) }));
        addSvgText(svg, x + cw / 2, y + ch / 2, n.text, "#ffffff", 12, cw - 12);
      });
      break;
    }
    case "step_up_process": {
      const gap = 8;
      const bw = (w - pad * 2 - gap * Math.max(0, nodes.length - 1)) / nodes.length;
      const unit = (h - pad * 2) / (nodes.length + 1);
      nodes.forEach((n, i) => {
        const bh = unit * (i + 1.4);
        const x = pad + i * (bw + gap);
        const y = h - pad - bh;
        svg.appendChild(svgEl("rect", { x, y, width: bw, height: bh, rx: 6, fill: pick(i) }));
        addSvgText(svg, x + bw / 2, y + Math.min(bh / 2, 22), n.text, "#ffffff", 12, bw - 10);
      });
      break;
    }
    case "vertical_chevron": {
      const gap = 6;
      const bh = Math.min(54, (h - pad * 2 - gap * Math.max(0, nodes.length - 1)) / nodes.length);
      const bw = w - pad * 2;
      const tip = 16;
      nodes.forEach((n, i) => {
        const y = pad + i * (bh + gap);
        const pts = `${String(pad)},${String(y)} ${String(pad + bw - tip)},${String(y)} ${String(pad + bw)},${String(y + bh / 2)} ${String(pad + bw - tip)},${String(y + bh)} ${String(pad)},${String(y + bh)} ${String(pad + tip)},${String(y + bh / 2)}`;
        svg.appendChild(svgEl("polygon", { points: pts, fill: pick(i) }));
        addSvgText(svg, pad + bw / 2, y + bh / 2, n.text, "#ffffff", 12, bw - tip * 2 - 8);
      });
      break;
    }
    case "timeline": {
      const y = h / 2;
      svg.appendChild(svgEl("line", { x1: pad, y1: y, x2: w - pad, y2: y, stroke: "#64748b", "stroke-width": 3 }));
      const step = (w - pad * 2) / nodes.length;
      nodes.forEach((n, i) => {
        const cx = pad + step * (i + 0.5);
        svg.appendChild(svgEl("circle", { cx, cy: y, r: 8, fill: pick(i) }));
        const up = i % 2 === 0;
        const bw = Math.min(step * 1.6, 110);
        const by = up ? y - 62 : y + 22;
        svg.appendChild(svgEl("rect", { x: cx - bw / 2, y: by, width: bw, height: 40, rx: 6, fill: pick(i) }));
        addSvgText(svg, cx, by + 20, n.text, "#ffffff", 11, bw - 10);
      });
      break;
    }
    case "radial_cycle": {
      const cx = w / 2;
      const cy = h / 2;
      const rad = Math.min(w, h) * 0.34;
      const outer = nodes.slice(1);
      const nw = Math.min(90, w * 0.22);
      const nh = 30;
      outer.forEach((n, i) => {
        const ang = -Math.PI / 2 + (i / Math.max(1, outer.length)) * Math.PI * 2;
        const x = cx + Math.cos(ang) * rad;
        const y = cy + Math.sin(ang) * rad;
        svg.appendChild(svgEl("line", { x1: cx, y1: cy, x2: x, y2: y, stroke: "#94a3b8", "stroke-width": 2 }));
        svg.appendChild(svgEl("rect", { x: x - nw / 2, y: y - nh / 2, width: nw, height: nh, rx: 10, fill: pick(i + 1) }));
        addSvgText(svg, x, y, n.text, "#ffffff", 11, nw - 8);
      });
      const hub = nodes[0];
      if (hub) {
        svg.appendChild(svgEl("circle", { cx, cy, r: 30, fill: pick(0) }));
        addSvgText(svg, cx, cy, hub.text, "#ffffff", 12, 52);
      }
      break;
    }
    case "target": {
      const cx = w / 2;
      const cy = h / 2;
      const maxR = Math.min(w, h) / 2 - pad;
      const count = nodes.length;
      for (let i = 0; i < count; i++) {
        const r = maxR * (1 - i / count);
        svg.appendChild(svgEl("circle", { cx, cy, r, fill: pick(i), stroke: "#ffffff", "stroke-width": 2 }));
      }
      nodes.forEach((n, i) => {
        const r = maxR * (1 - i / count);
        const next = maxR * (1 - (i + 1) / count);
        addSvgText(svg, cx, cy - (r + next) / 2 + (i === count - 1 ? r / 2 : 0), n.text, "#ffffff", 11, Math.max(40, r));
      });
      break;
    }
    case "basic_pyramid":
    case "funnel": {
      const isFunnel = spec.layout === "funnel";
      const count = nodes.length;
      const gap = 6;
      const rowH = (h - pad * 2 - gap * Math.max(0, count - 1)) / count;
      const maxW = w - pad * 2;
      const minFrac = 0.34;
      nodes.forEach((n, i) => {
        const fracTop = isFunnel ? 1 - (i / count) * (1 - minFrac) : minFrac + (i / count) * (1 - minFrac);
        const fracBot = isFunnel ? 1 - ((i + 1) / count) * (1 - minFrac) : minFrac + ((i + 1) / count) * (1 - minFrac);
        const wTop = maxW * fracTop;
        const wBot = maxW * fracBot;
        const y = pad + i * (rowH + gap);
        const cx = w / 2;
        const pts = `${String(cx - wTop / 2)},${String(y)} ${String(cx + wTop / 2)},${String(y)} ${String(cx + wBot / 2)},${String(y + rowH)} ${String(cx - wBot / 2)},${String(y + rowH)}`;
        svg.appendChild(svgEl("polygon", { points: pts, fill: pick(i) }));
        addSvgText(svg, cx, y + rowH / 2, n.text, "#ffffff", 11, Math.min(wTop, wBot) - 16);
      });
      break;
    }
    default: {
      const gap = 8;
      const rh = Math.min(44, (h - pad * 2 - gap * Math.max(0, nodes.length - 1)) / nodes.length);
      nodes.forEach((n, i) => {
        const indent = Math.min(4, Math.max(0, n.level)) * 18;
        const x = pad + indent;
        const bw = Math.max(80, w - pad * 2 - indent);
        const y = pad + i * (rh + gap);
        svg.appendChild(svgEl("rect", { x, y, width: bw, height: rh, rx: 6, fill: pick(i) }));
        addSvgText(svg, x + bw / 2, y + rh / 2, n.text, "#ffffff", 11);
      });
      break;
    }
  }
  return svg;
}

function nodesToOutlineText(nodes: ReadonlyArray<{ text: string; level: number }>): string {
  return nodes.map((n) => `${"  ".repeat(Math.max(0, n.level))}${n.text}`).join("\n");
}

function outlineTextToNodes(raw: string): SmartArtNodeDTO[] {
  const lines = raw.split(/\r?\n/);
  const out: SmartArtNodeDTO[] = [];
  let seq = 0;
  for (const line of lines) {
    if (!line.trim()) continue;
    const match = /^([ \t]*)(.*)$/.exec(line);
    const spaces = (match?.[1] ?? "").replace(/\t/g, "  ").length;
    const level = Math.min(4, Math.floor(spaces / 2));
    const text = (match?.[2] ?? "").trim();
    if (!text) continue;
    seq++;
    out.push({ id: `n-${String(seq)}`, text, level });
  }
  return out;
}

export function openSmartArtModal(initial?: SmartArtDTO): Promise<SmartArtDTO | null> {
  return new Promise((resolve) => {
    const { body, footer, close } = modalShell(initial ? "Edit SmartArt Diagram" : "Choose a SmartArt Graphic");
    let settled = false;
    const finish = (val: SmartArtDTO | null): void => {
      if (settled) return;
      settled = true;
      close();
      resolve(val);
    };

    const categories: Array<"All" | SmartArtLayoutDef["category"]> = [
      "All",
      "List",
      "Process",
      "Cycle",
      "Hierarchy",
      "Relationship",
      "Matrix",
      "Pyramid"
    ];
    let activeCategory: (typeof categories)[number] = "All";
    let selectedLayout = initial?.layout || SMARTART_LAYOUTS[0]?.id || "basic_list";
    let palette = initial?.palette || "copper";

    const catRow = document.createElement("div");
    catRow.className = "og-smartart-cats";
    const galGrid = document.createElement("div");
    galGrid.className = "og-smartart-gallery";

    const editorSplit = document.createElement("div");
    editorSplit.className = "og-smartart-split";

    const textCol = document.createElement("div");
    textCol.className = "og-smartart-text-col";
    const textLbl = document.createElement("div");
    textLbl.className = "og-field-label";
    textLbl.textContent = "Diagram Nodes (Tab / Shift+Tab indents level)";
    const ta = document.createElement("textarea");
    ta.className = "og-textarea";
    ta.rows = 6;
    const seedNodes = initial?.nodes && initial.nodes.length > 0
      ? initial.nodes
      : (SMARTART_LAYOUTS.find((l) => l.id === selectedLayout)?.defaultNodes ?? [{ text: "Item 1", level: 0 }]);
    ta.value = nodesToOutlineText(seedNodes);

    const palLbl = document.createElement("div");
    palLbl.className = "og-field-label";
    palLbl.textContent = "Color Palette";
    const palSelect = document.createElement("select");
    palSelect.className = "og-input";
    for (const p of ["copper", "emerald", "cobalt", "slate"]) {
      const opt = document.createElement("option");
      opt.value = p;
      opt.textContent = p[0] ? p[0].toUpperCase() + p.slice(1) : p;
      palSelect.appendChild(opt);
    }
    palSelect.value = palette;
    textCol.append(textLbl, ta, palLbl, palSelect);

    const prevCol = document.createElement("div");
    prevCol.className = "og-smartart-preview-col";
    const prevLbl = document.createElement("div");
    prevLbl.className = "og-field-label";
    prevLbl.textContent = "Preview";
    const prevBox = document.createElement("div");
    prevBox.className = "og-smartart-preview-box";
    prevCol.append(prevLbl, prevBox);
    editorSplit.append(textCol, prevCol);

    const currentLayoutDef = (): SmartArtLayoutDef =>
      SMARTART_LAYOUTS.find((l) => l.id === selectedLayout) ??
      SMARTART_LAYOUTS[0] ?? { id: "basic_list", label: "Vertical List", category: "List", defaultNodes: [{ text: "Item 1", level: 0 }] };

    const buildDraft = (): SmartArtDTO => {
      const def = currentLayoutDef();
      const parsed = outlineTextToNodes(ta.value);
      return {
        id: initial?.id ?? "",
        layout: def.id,
        category: def.category,
        palette,
        nodes: parsed.length > 0 ? parsed : [{ id: "n-1", text: "Node 1", level: 0 }],
        x: initial?.x ?? 120,
        y: initial?.y ?? 120,
        width: initial?.width ?? 420,
        height: initial?.height ?? 240
      };
    };

    const syncPreview = (): void => {
      prevBox.replaceChildren(renderSmartArtSVG(buildDraft()));
    };

    const renderGallery = (): void => {
      galGrid.replaceChildren();
      const visible = activeCategory === "All"
        ? SMARTART_LAYOUTS
        : SMARTART_LAYOUTS.filter((l) => l.category === activeCategory);
      for (const l of visible) {
        const card = document.createElement("button");
        card.type = "button";
        card.className = l.id === selectedLayout ? "og-smartart-tile active" : "og-smartart-tile";
        card.title = `${l.category}: ${l.label}`;
        card.appendChild(renderSmartArtSVG({
          id: "",
          layout: l.id,
          category: l.category,
          palette,
          nodes: l.defaultNodes.map((n, i) => ({ id: String(i), text: n.text, level: n.level })),
          x: 0,
          y: 0,
          width: 240,
          height: 120
        }));
        const cap = document.createElement("span");
        cap.className = "og-smartart-tile-label";
        cap.textContent = l.label;
        card.appendChild(cap);
        card.addEventListener("click", () => {
          selectedLayout = l.id;
          if (!initial) {
            ta.value = nodesToOutlineText(l.defaultNodes);
          }
          renderGallery();
          syncPreview();
        });
        galGrid.appendChild(card);
      }
    };

    const renderCats = (): void => {
      catRow.replaceChildren();
      for (const c of categories) {
        const b = document.createElement("button");
        b.type = "button";
        b.className = c === activeCategory ? "og-btn og-btn-sm og-btn-primary" : "og-btn og-btn-sm";
        b.textContent = c;
        b.addEventListener("click", () => {
          activeCategory = c;
          renderCats();
          renderGallery();
        });
        catRow.appendChild(b);
      }
    };

    // Tab / Shift+Tab indents or outdents the current line cleanly inside the node pane.
    ta.addEventListener("keydown", (e) => {
      if (e.key !== "Tab") return;
      e.preventDefault();
      const pos = ta.selectionStart;
      const lineStart = ta.value.lastIndexOf("\n", Math.max(0, pos - 1)) + 1;
      if (e.shiftKey) {
        if (ta.value.slice(lineStart, lineStart + 2) === "  ") {
          ta.value = ta.value.slice(0, lineStart) + ta.value.slice(lineStart + 2);
          const next = Math.max(lineStart, pos - 2);
          ta.setSelectionRange(next, next);
        }
      } else {
        ta.value = `${ta.value.slice(0, lineStart)}  ${ta.value.slice(lineStart)}`;
        const next = pos + 2;
        ta.setSelectionRange(next, next);
      }
      syncPreview();
    });

    ta.addEventListener("input", syncPreview);
    palSelect.addEventListener("change", () => {
      palette = palSelect.value;
      renderGallery();
      syncPreview();
    });

    renderCats();
    renderGallery();
    syncPreview();

    body.append(catRow, galGrid, editorSplit);
    footer.append(
      button("Cancel", "og-btn", () => { finish(null); }),
      button(initial ? "Save SmartArt" : "Insert SmartArt", "og-btn og-btn-primary", () => { finish(buildDraft()); })
    );
  });
}
