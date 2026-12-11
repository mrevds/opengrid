import type { SelectionStats } from "../bridge/types";

export interface StatItem {
  label: string;
  /** Text shown in the status bar. */
  shown: string;
  /** Exact value copied on click (no grouping, full precision). */
  copy: string;
}

/** Status bar aggregates of the selection, like Excel: average, count, min, max, sum. */
export function statItems(s: SelectionStats, locale: "en" | "ru"): StatItem[] {
  if (s.count === 0) return [];
  const loc = locale === "ru" ? "ru-RU" : "en-US";
  const show = (n: number): string => n.toLocaleString(loc, { minimumFractionDigits: 0, maximumFractionDigits: 2 });
  const exact = (n: number): string => {
    const t = String(Number(n.toPrecision(15)));
    return locale === "ru" ? t.replace(".", ",") : t;
  };
  if (s.numCount === 0) {
    return [{ label: "Количество", shown: String(s.count), copy: String(s.count) }];
  }
  return [
    { label: "Среднее", shown: show(s.average), copy: exact(s.average) },
    { label: "Количество", shown: String(s.count), copy: String(s.count) },
    { label: "Минимум", shown: show(s.min), copy: exact(s.min) },
    { label: "Максимум", shown: show(s.max), copy: exact(s.max) },
    { label: "Сумма", shown: show(s.sum), copy: exact(s.sum) }
  ];
}

/** Renders clickable aggregates into host; a click copies the exact value. */
export function renderStatItems(host: HTMLElement, items: StatItem[], onCopy: (text: string, label: string) => void): void {
  host.replaceChildren();
  for (const it of items) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "og-stat";
    b.title = `Скопировать: ${it.copy}`;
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
