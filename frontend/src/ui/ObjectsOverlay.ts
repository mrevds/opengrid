import { shapeGeometry } from "./ShapeGeometry";
import type { ArrangeAction, ShapeMove, ShapeSpec, SheetObjects, SlicerView } from "../bridge/types";
import {
  DEFAULT_OVERLAY_VIEWPORT,
  overlayClipInset,
  type OverlayViewport,
  type Rect,
  screenToSheet,
  sheetToScreen
} from "../grid/ViewportCache";

export interface ObjectsOverlayCallbacks {
  onShapeGeometry(id: string, x: number, y: number, w: number, h: number): void;
  onShapesMove?(moves: ShapeMove[]): void;
  onShapeEdit(spec: ShapeSpec): void;
  onShapeDelete(id: string): void;
  onShapesDelete?(ids: string[]): void;
  onShapeArrange?(ids: string[], action: ArrangeAction): void;
  onShapeGroup?(ids: string[], ungroup: boolean): void;
  onSlicerGeometry(id: string, x: number, y: number, w: number, h: number): void;
  onSlicerSelect(id: string, values: string[]): void;
  onTimelinePeriod(id: string, from: string, to: string, level: string): void;
  onSlicerDelete(id: string): void;
}

const MONTHS = ["янв", "фев", "мар", "апр", "май", "июн", "июл", "авг", "сен", "окт", "ноя", "дек"];

/**
 * Floating layer for shapes, text boxes, slicers and timelines. Cards are absolutely positioned
 * in grid-host pixels, like charts and pictures; geometry is saved on mouse-up.
 */
export class ObjectsOverlay {
  private readonly layer: HTMLDivElement;
  private readonly cb: ObjectsOverlayCallbacks;
  private listeners = new AbortController();
  private selectedShapes = new Set<string>();
  private shapesById = new Map<string, ShapeSpec>();
  private shapeMounted = new Map<string, { el: HTMLElement; sheet: Rect }>();
  private vp: OverlayViewport = DEFAULT_OVERLAY_VIEWPORT;
  private mounted: Array<{ el: HTMLElement; sheet: Rect }> = [];
  /** Timeline range anchor for shift-click, per timeline id. */
  private readonly timelineAnchor = new Map<string, string>();

  constructor(gridHost: HTMLElement, cb: ObjectsOverlayCallbacks) {
    this.cb = cb;
    this.layer = document.createElement("div");
    this.layer.className = "og-objects-layer";
    this.layer.style.clipPath = overlayClipInset(this.vp);
    gridHost.appendChild(this.layer);
    // Clicking on the grid canvas outside shapes drops selection; keep selection when clicking Ribbon/menus.
    window.addEventListener("mousedown", (e) => {
      if (!(e.target instanceof Element)) return;
      if (this.layer.contains(e.target)) return;
      if (e.target.closest(".og-ribbon, .og-context-menu")) return;
      this.clearShapeSelection();
    });
  }

  getSelectedShapeIds(): string[] {
    return Array.from(this.selectedShapes);
  }

  private clearShapeSelection(): void {
    if (this.selectedShapes.size === 0) return;
    this.selectedShapes.clear();
    this.syncShapeSelectionDOM();
  }

  private expandGroupIds(id: string): string[] {
    const sp = this.shapesById.get(id);
    if (!sp?.groupId) return [id];
    const out: string[] = [];
    for (const s of this.shapesById.values()) {
      if (s.groupId === sp.groupId) out.push(s.id);
    }
    return out.length > 0 ? out : [id];
  }

  private selectShape(id: string, additive = false): void {
    if (!id) {
      this.clearShapeSelection();
      return;
    }
    const members = this.expandGroupIds(id);
    if (additive) {
      const allSelected = members.every((m) => this.selectedShapes.has(m));
      for (const m of members) {
        if (allSelected) this.selectedShapes.delete(m);
        else this.selectedShapes.add(m);
      }
    } else if (!this.selectedShapes.has(id) || this.selectedShapes.size <= members.length) {
      this.selectedShapes.clear();
      for (const m of members) this.selectedShapes.add(m);
    }
    this.syncShapeSelectionDOM();
  }

  private syncShapeSelectionDOM(): void {
    for (const el of this.layer.querySelectorAll<HTMLElement>(".og-shape")) {
      const id = el.dataset.id ?? "";
      el.classList.toggle("selected", this.selectedShapes.has(id));
    }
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

  render(objs: SheetObjects): void {
    this.listeners.abort();
    this.listeners = new AbortController();
    this.layer.innerHTML = "";
    this.mounted = [];
    this.shapesById.clear();
    this.shapeMounted.clear();
    for (const sp of objs.shapes) {
      this.shapesById.set(sp.id, sp);
      this.layer.appendChild(this.buildShape(sp));
    }
    for (const sv of objs.slicers) {
      this.layer.appendChild(sv.spec.kind === "timeline" ? this.buildTimeline(sv) : this.buildSlicer(sv));
    }
    for (const id of Array.from(this.selectedShapes)) {
      if (!this.shapesById.has(id)) this.selectedShapes.delete(id);
    }
    this.syncShapeSelectionDOM();
  }

  /** Makes card movable by `handle` and resizable by a corner grip; reports sheet-space geometry on release. */
  private makeMovable(
    card: HTMLElement,
    handle: HTMLElement,
    geom: { x: number; y: number; w: number; h: number },
    minW: number,
    minH: number,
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
      if (e.button !== 0 || (e.target instanceof HTMLElement && e.target.closest("button, select, input, [contenteditable='plaintext-only']"))) return;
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
        card.style.width = `${String(Math.max(minW * z, origScreen.w + dx))}px`;
        card.style.height = `${String(Math.max(minH * z, origScreen.h + dy))}px`;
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
      geom.x = next.x;
      geom.y = next.y;
      geom.w = Math.max(minW, next.w);
      geom.h = Math.max(minH, next.h);
      const s = sheetToScreen(this.vp, geom);
      card.style.left = `${String(s.x)}px`;
      card.style.top = `${String(s.y)}px`;
      card.style.width = `${String(s.w)}px`;
      card.style.height = `${String(s.h)}px`;
      onDone(geom.x, geom.y, geom.w, geom.h);
    }, { signal });
  }

  private place(el: HTMLElement, sheet: Rect): void {
    this.mounted.push({ el, sheet });
    const s = sheetToScreen(this.vp, sheet);
    el.style.left = `${String(s.x)}px`;
    el.style.top = `${String(s.y)}px`;
    el.style.width = `${String(s.w)}px`;
    el.style.height = `${String(s.h)}px`;
  }

  // --- shapes ---

  private buildShape(sp: ShapeSpec): HTMLDivElement {
    const el = document.createElement("div");
    el.className = `og-shape og-shape-${sp.kind}${sp.groupId ? " grouped" : ""}`;
    el.dataset.id = sp.id;
    if (sp.groupId) el.dataset.groupId = sp.groupId;
    el.tabIndex = 0;
    const sheetGeom: Rect = { x: sp.x, y: sp.y, w: sp.width, h: sp.height };
    this.place(el, sheetGeom);
    this.shapeMounted.set(sp.id, { el, sheet: sheetGeom });

    const fill = sp.fill ?? "";
    const line = sp.line ?? "";
    const svgNS = "http://www.w3.org/2000/svg";
    const svg = document.createElementNS(svgNS, "svg");
    svg.setAttribute("class", "og-shape-geom");
    svg.setAttribute("viewBox", "0 0 100 100");
    svg.setAttribute("preserveAspectRatio", "none");
    const g = shapeGeometry(sp.kind);
    const geom = document.createElementNS(svgNS, g.tag);
    for (const [k, v] of Object.entries(g.attrs)) geom.setAttribute(k, v);
    geom.setAttribute("fill", sp.kind === "line" ? "none" : fill || "none");
    geom.setAttribute("stroke", line || (sp.kind === "line" ? "#334155" : "none"));
    geom.setAttribute("stroke-width", sp.kind === "line" ? "2" : "1.2");
    geom.setAttribute("vector-effect", "non-scaling-stroke");
    svg.appendChild(geom);
    el.appendChild(svg);

    if (sp.kind !== "line") {
      const text = document.createElement("div");
      text.className = "og-shape-text";
      text.textContent = sp.text ?? "";
      text.style.fontSize = `${String(sp.fontSize ?? 11)}pt`;
      text.style.fontWeight = sp.bold ? "700" : "400";
      text.style.fontStyle = sp.italic ? "italic" : "normal";
      text.style.color = sp.color || "#111827";
      text.style.textAlign = sp.align || (sp.kind === "textbox" ? "left" : "center");
      if (sp.kind !== "textbox") text.classList.add("centered");
      if (g.textInset) text.style.inset = g.textInset;
      el.appendChild(text);
      el.addEventListener("dblclick", () => { this.editShapeText(sp, text); });
    }

    el.appendChild(this.shapeToolbar(sp));
    el.addEventListener("mousedown", (e) => {
      if (e.button !== 0) return;
      this.selectShape(sp.id, e.ctrlKey || e.metaKey || e.shiftKey);
      el.focus({ preventScroll: true });
    });
    el.addEventListener("keydown", (e) => {
      // Keep keys away from the grid while a shape has focus.
      e.stopPropagation();
      if (e.target !== el) return;
      if (e.key === "Delete" || e.key === "Backspace") {
        e.preventDefault();
        const ids = this.getSelectedShapeIds();
        if (ids.length > 1 && this.cb.onShapesDelete) {
          this.cb.onShapesDelete(ids);
        } else {
          this.cb.onShapeDelete(sp.id);
        }
      } else if (e.key === "Enter" && sp.kind !== "line") {
        e.preventDefault();
        const text = el.querySelector<HTMLElement>(".og-shape-text");
        if (text) this.editShapeText(sp, text);
      }
    });
    this.makeShapeMovable(el, sp.id, sheetGeom);
    return el;
  }

  /** Moves either one shape or all selected/grouped shapes together, and resizes the target shape. */
  private makeShapeMovable(card: HTMLElement, shapeId: string, geom: Rect): void {
    const grip = document.createElement("div");
    grip.className = "og-obj-resize";
    card.appendChild(grip);
    let mode: "none" | "drag" | "resize" = "none";
    let sx = 0;
    let sy = 0;
    let moved = false;
    let origScreen: Rect = sheetToScreen(this.vp, geom);
    let dragPeers: Array<{ id: string; el: HTMLElement; sheet: Rect; orig: Rect }> = [];

    card.addEventListener("mousedown", (e) => {
      if (e.button !== 0 || (e.target instanceof HTMLElement && e.target.closest("button, select, input, [contenteditable='plaintext-only']"))) return;
      mode = "drag";
      moved = false;
      sx = e.clientX;
      sy = e.clientY;
      origScreen = sheetToScreen(this.vp, geom);
      const ids = this.selectedShapes.has(shapeId) ? Array.from(this.selectedShapes) : [shapeId];
      dragPeers = [];
      for (const id of ids) {
        const entry = this.shapeMounted.get(id);
        if (entry) {
          dragPeers.push({ id, el: entry.el, sheet: entry.sheet, orig: sheetToScreen(this.vp, entry.sheet) });
        }
      }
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
        for (const p of dragPeers) {
          p.el.style.left = `${String(p.orig.x + dx)}px`;
          p.el.style.top = `${String(p.orig.y + dy)}px`;
        }
      } else {
        const z = this.vp.zoom || 1;
        card.style.width = `${String(Math.max(16 * z, origScreen.w + dx))}px`;
        card.style.height = `${String(Math.max(2 * z, origScreen.h + dy))}px`;
      }
    }, { signal });

    window.addEventListener("mouseup", () => {
      if (mode === "none") return;
      const curMode = mode;
      mode = "none";
      if (!moved) return;
      if (curMode === "drag" && dragPeers.length > 1 && this.cb.onShapesMove) {
        const moves: ShapeMove[] = [];
        for (const p of dragPeers) {
          const next = screenToSheet(this.vp, {
            x: Number.parseFloat(p.el.style.left) || p.orig.x,
            y: Number.parseFloat(p.el.style.top) || p.orig.y,
            w: p.orig.w,
            h: p.orig.h
          });
          p.sheet.x = Math.max(0, next.x);
          p.sheet.y = Math.max(0, next.y);
          const s = sheetToScreen(this.vp, p.sheet);
          p.el.style.left = `${String(s.x)}px`;
          p.el.style.top = `${String(s.y)}px`;
          moves.push({ id: p.id, x: p.sheet.x, y: p.sheet.y, width: p.sheet.w, height: p.sheet.h });
        }
        this.cb.onShapesMove(moves);
        return;
      }
      const next = screenToSheet(this.vp, {
        x: Number.parseFloat(card.style.left) || origScreen.x,
        y: Number.parseFloat(card.style.top) || origScreen.y,
        w: Number.parseFloat(card.style.width) || origScreen.w,
        h: Number.parseFloat(card.style.height) || origScreen.h
      });
      geom.x = Math.max(0, next.x);
      geom.y = Math.max(0, next.y);
      geom.w = Math.max(16, next.w);
      geom.h = Math.max(2, next.h);
      const s = sheetToScreen(this.vp, geom);
      card.style.left = `${String(s.x)}px`;
      card.style.top = `${String(s.y)}px`;
      card.style.width = `${String(s.w)}px`;
      card.style.height = `${String(s.h)}px`;
      this.cb.onShapeGeometry(shapeId, geom.x, geom.y, geom.w, geom.h);
    }, { signal });
  }

  private editShapeText(sp: ShapeSpec, text: HTMLElement): void {
    if (text.isContentEditable) return;
    text.contentEditable = "plaintext-only";
    text.classList.add("editing");
    text.focus();
    const sel = window.getSelection();
    if (sel) {
      sel.selectAllChildren(text);
      sel.collapseToEnd();
    }
    let cancelled = false;
    const onKey = (e: KeyboardEvent): void => {
      e.stopPropagation(); // typing must not reach the grid
      if (e.key === "Escape") {
        e.preventDefault();
        cancelled = true;
        text.blur();
      }
    };
    text.addEventListener("keydown", onKey);
    text.addEventListener("blur", () => {
      text.removeEventListener("keydown", onKey);
      text.contentEditable = "false";
      text.classList.remove("editing");
      const next = text.innerText.replace(/\n$/, "");
      if (!cancelled && next !== (sp.text ?? "")) this.cb.onShapeEdit({ ...sp, text: next });
      else text.textContent = sp.text ?? "";
    }, { once: true });
  }

  private shapeToolbar(sp: ShapeSpec): HTMLDivElement {
    const bar = document.createElement("div");
    bar.className = "og-shape-toolbar";
    const btn = (label: string, title: string, fn: () => void): HTMLButtonElement => {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "og-btn og-btn-sm";
      b.textContent = label;
      b.title = title;
      b.addEventListener("mousedown", (e) => { e.stopPropagation(); });
      b.addEventListener("click", (e) => {
        e.stopPropagation();
        fn();
      });
      return b;
    };
    const color = (title: string, value: string, apply: (v: string) => ShapeSpec): HTMLInputElement => {
      const inp = document.createElement("input");
      inp.type = "color";
      inp.className = "og-shape-color";
      inp.title = title;
      inp.value = /^#[0-9a-f]{6}$/i.test(value) ? value : "#ffffff";
      inp.addEventListener("mousedown", (e) => { e.stopPropagation(); });
      inp.addEventListener("change", () => { this.cb.onShapeEdit(apply(inp.value)); });
      return inp;
    };
    if (sp.kind !== "line") {
      bar.append(
        btn("Ж", "Полужирный", () => { this.cb.onShapeEdit({ ...sp, bold: !sp.bold }); }),
        btn("A+", "Крупнее", () => { this.cb.onShapeEdit({ ...sp, fontSize: Math.min(96, (sp.fontSize ?? 11) + 2) }); }),
        btn("A−", "Мельче", () => { this.cb.onShapeEdit({ ...sp, fontSize: Math.max(6, (sp.fontSize ?? 11) - 2) }); }),
        color("Цвет текста", sp.color ?? "#111827", (v) => ({ ...sp, color: v })),
        color("Заливка", sp.fill ?? "#ffffff", (v) => ({ ...sp, fill: v })),
        btn("∅", "Без заливки", () => { this.cb.onShapeEdit({ ...sp, fill: "" }); })
      );
    }
    bar.append(
      color("Контур", sp.line ?? "#334155", (v) => ({ ...sp, line: v })),
      btn("▲", "На передний план", () => {
        this.cb.onShapeArrange?.(this.getSelectedShapeIds().length ? this.getSelectedShapeIds() : [sp.id], "front");
      }),
      btn("▼", "На задний план", () => {
        this.cb.onShapeArrange?.(this.getSelectedShapeIds().length ? this.getSelectedShapeIds() : [sp.id], "back");
      }),
      btn(sp.groupId ? "⊟" : "⊞", sp.groupId ? "Разгруппировать" : "Группировать выделенные (Ctrl+клик)", () => {
        const ids = this.getSelectedShapeIds().length ? this.getSelectedShapeIds() : [sp.id];
        this.cb.onShapeGroup?.(ids, Boolean(sp.groupId));
      }),
      btn("✕", "Удалить (Delete)", () => {
        const ids = this.getSelectedShapeIds();
        if (ids.length > 1 && this.cb.onShapesDelete) this.cb.onShapesDelete(ids);
        else this.cb.onShapeDelete(sp.id);
      })
    );
    return bar;
  }

  // --- slicers ---

  private cardShell(sv: SlicerView, extra: HTMLElement[], onClear: () => void): { card: HTMLDivElement; body: HTMLDivElement } {
    const sp = sv.spec;
    const card = document.createElement("div");
    card.className = `og-slicer og-slicer-${sp.kind}`;
    const sheetGeom: Rect = { x: sp.x, y: sp.y, w: sp.width, h: sp.height };
    this.place(card, sheetGeom);
    const head = document.createElement("div");
    head.className = "og-slicer-head";
    const title = document.createElement("span");
    title.className = "og-slicer-title";
    title.textContent = sp.caption || sp.field;
    title.title = `${sp.tableName}[${sp.field}]`;
    const mk = (label: string, tip: string, fn: () => void, disabled = false): HTMLButtonElement => {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "og-btn og-btn-sm";
      b.textContent = label;
      b.title = tip;
      b.disabled = disabled;
      b.addEventListener("click", fn);
      return b;
    };
    const filtered = sp.kind === "timeline" ? Boolean(sp.from) : sv.filtered;
    head.append(
      title,
      ...extra,
      mk("⨯", "Снять фильтр", onClear, !filtered),
      mk("✕", sp.kind === "timeline" ? "Удалить временную шкалу" : "Удалить срез", () => { this.cb.onSlicerDelete(sp.id); })
    );
    const body = document.createElement("div");
    body.className = "og-slicer-body";
    card.append(head, body);
    if (sv.error) {
      const err = document.createElement("div");
      err.className = "og-slicer-error";
      err.textContent = sv.error;
      body.appendChild(err);
    }
    this.makeMovable(card, head, sheetGeom, 140, 90, (x, y, w, h) => {
      this.cb.onSlicerGeometry(sp.id, x, y, w, h);
    });
    return { card, body };
  }

  private buildSlicer(sv: SlicerView): HTMLDivElement {
    const id = sv.spec.id;
    const { card, body } = this.cardShell(sv, [], () => { this.cb.onSlicerSelect(id, []); });
    const all = sv.items.map((it) => it.value);
    const current = sv.filtered ? sv.items.filter((it) => it.selected).map((it) => it.value) : all;
    for (const it of sv.items) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "og-slicer-item";
      b.classList.toggle("selected", sv.filtered && it.selected);
      b.classList.toggle("nodata", !it.hasData);
      b.textContent = it.value === "" ? "(пусто)" : it.value;
      b.title = it.value === "" ? "Пустые ячейки" : it.value;
      b.addEventListener("click", (e) => {
        let next: string[];
        if (e.metaKey || e.ctrlKey) {
          // Cmd/Ctrl-click adds or removes one value, as in Excel's multi-select.
          next = current.includes(it.value) ? current.filter((v) => v !== it.value) : [...current, it.value];
        } else {
          next = sv.filtered && current.length === 1 && current[0] === it.value ? [] : [it.value];
        }
        if (next.length === 0 || next.length === all.length) next = [];
        this.cb.onSlicerSelect(id, next);
      });
      body.appendChild(b);
    }
    if (!sv.error && sv.items.length === 0) {
      const empty = document.createElement("div");
      empty.className = "og-slicer-error";
      empty.textContent = "В столбце нет значений";
      body.appendChild(empty);
    }
    return card;
  }

  private buildTimeline(sv: SlicerView): HTMLDivElement {
    const sp = sv.spec;
    const level = sp.level ?? "month";
    const levelSel = document.createElement("select");
    levelSel.className = "og-select og-select-sm";
    for (const [v, label] of [["month", "Месяцы"], ["quarter", "Кварталы"], ["year", "Годы"]] as const) {
      const o = document.createElement("option");
      o.value = v;
      o.textContent = label;
      o.selected = v === level;
      levelSel.appendChild(o);
    }
    levelSel.addEventListener("change", () => {
      this.cb.onTimelinePeriod(sp.id, sp.from ?? "", sp.to ?? "", levelSel.value);
    });
    const { card, body } = this.cardShell(sv, [levelSel], () => {
      this.timelineAnchor.delete(sp.id);
      this.cb.onTimelinePeriod(sp.id, "", "", level);
    });
    const summary = document.createElement("div");
    summary.className = "og-timeline-summary";
    summary.textContent = sp.from ? periodLabel(sp.from, sp.to ?? sp.from) : "Все периоды";
    body.appendChild(summary);

    const strip = document.createElement("div");
    strip.className = "og-timeline-strip";
    const periods = timelinePeriods(sv.periods, level);
    const withData = new Set(sv.periods);
    for (const p of periods) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "og-timeline-cell";
      b.textContent = p.label;
      b.title = periodLabel(p.from, p.to);
      const on = Boolean(sp.from) && p.from <= (sp.to ?? "") && p.to >= (sp.from ?? "");
      b.classList.toggle("selected", on);
      const hasData = sv.periods.some((m) => m >= p.from && m <= p.to) || withData.has(p.from);
      b.classList.toggle("nodata", !hasData);
      b.addEventListener("click", (e) => {
        const anchor = this.timelineAnchor.get(sp.id);
        if (e.shiftKey && anchor) {
          const from = anchor < p.from ? anchor : p.from;
          const toEnd = periods.find((q) => q.from === anchor)?.to ?? anchor;
          const to = toEnd > p.to ? toEnd : p.to;
          this.cb.onTimelinePeriod(sp.id, from, to, level);
          return;
        }
        this.timelineAnchor.set(sp.id, p.from);
        this.cb.onTimelinePeriod(sp.id, p.from, p.to, level);
      });
      strip.appendChild(b);
    }
    body.appendChild(strip);
    requestAnimationFrame(() => {
      strip.querySelector(".selected")?.scrollIntoView({ inline: "center", block: "nearest" });
    });
    return card;
  }
}

interface Period {
  from: string; // YYYY-MM
  to: string;
  label: string;
}

/** Continuous months/quarters/years from the first to the last month with data. */
export function timelinePeriods(months: string[], level: string): Period[] {
  if (months.length === 0) return [];
  const sorted = [...months].sort();
  const [y0, m0] = (sorted[0] ?? "").split("-").map(Number);
  const [y1, m1] = (sorted[sorted.length - 1] ?? "").split("-").map(Number);
  if (!y0 || !m0 || !y1 || !m1) return [];
  const out: Period[] = [];
  const ym = (y: number, m: number): string => `${String(y)}-${String(m).padStart(2, "0")}`;
  if (level === "year") {
    for (let y = y0; y <= y1; y++) out.push({ from: ym(y, 1), to: ym(y, 12), label: String(y) });
    return out;
  }
  if (level === "quarter") {
    for (let y = y0, q = Math.floor((m0 - 1) / 3); y < y1 || (y === y1 && q <= Math.floor((m1 - 1) / 3)); ) {
      out.push({ from: ym(y, q * 3 + 1), to: ym(y, q * 3 + 3), label: `${String(q + 1)} кв ${String(y)}` });
      q++;
      if (q === 4) {
        q = 0;
        y++;
      }
    }
    return out;
  }
  for (let y = y0, m = m0; y < y1 || (y === y1 && m <= m1); ) {
    out.push({ from: ym(y, m), to: ym(y, m), label: `${MONTHS[m - 1] ?? ""} ${String(y)}` });
    m++;
    if (m === 13) {
      m = 1;
      y++;
    }
  }
  return out;
}

function periodLabel(from: string, to: string): string {
  const fmt = (s: string): string => {
    const [y, m] = s.split("-").map(Number);
    return `${MONTHS[(m ?? 1) - 1] ?? ""} ${String(y)}`;
  };
  return from === to ? fmt(from) : `${fmt(from)} – ${fmt(to)}`;
}
