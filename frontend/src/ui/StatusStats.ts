import type { SelectionStats } from "../bridge/types";

export interface StatItem {
  label: string;
  /** Text shown in the status bar. */
  shown: string;
  /** Exact value copied on click (no grouping, full precision). */
  copy: string;
}

/** Status bar aggregates of the selection, like Excel: average, count, min, max, sum. */
export function statItems(s: SelectionStats): StatItem[] {
  if (s.count === 0) return [];
  const show = (n: number): string => n.toLocaleString("en-US", { minimumFractionDigits: 0, maximumFractionDigits: 2 });
  const exact = (n: number): string => String(Number(n.toPrecision(15)));
  if (s.numCount === 0) {
    return [{ label: "Count", shown: String(s.count), copy: String(s.count) }];
  }
  return [
    { label: "Average", shown: show(s.average), copy: exact(s.average) },
    { label: "Count", shown: String(s.count), copy: String(s.count) },
    { label: "Min", shown: show(s.min), copy: exact(s.min) },
    { label: "Max", shown: show(s.max), copy: exact(s.max) },
    { label: "Sum", shown: show(s.sum), copy: exact(s.sum) }
  ];
}

/** Renders clickable aggregates into host; a click copies the exact value. */
export function renderStatItems(host: HTMLElement, items: StatItem[], onCopy: (text: string, label: string) => void): void {
  host.replaceChildren();
  for (const it of items) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "og-stat";
    b.title = `Copy: ${it.copy}`;
    const l = document.createElement("span");
    l.className = "og-stat-label";
    l.textContent = `${it.label}: `;
    const v = document.createElement("span");
    v.textContent = it.shown;
    b.append(l, v);
    b.addEventListener("click", () => { onCopy(it.copy, it.label); });
    host.appendChild(b);
  }
}
