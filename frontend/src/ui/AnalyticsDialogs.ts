import type { ColumnProfile } from "../bridge/types";

interface Shell {
  backdrop: HTMLDivElement;
  body: HTMLDivElement;
  footer: HTMLDivElement;
  close(): void;
}

function shell(title: string, onClose: () => void): Shell {
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";
  const card = document.createElement("div");
  card.className = "og-modal-card";
  card.setAttribute("role", "dialog");
  const head = document.createElement("div");
  head.className = "og-modal-head";
  const t = document.createElement("span");
  t.textContent = title;
  const x = document.createElement("button");
  x.type = "button";
  x.className = "og-btn og-btn-sm";
  x.textContent = "✕";
  x.title = "Закрыть";
  head.append(t, x);
  const body = document.createElement("div");
  body.className = "og-modal-body";
  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  card.append(head, body, footer);
  backdrop.appendChild(card);
  let closed = false;
  const onKey = (e: KeyboardEvent): void => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      close();
    }
  };
  function close(): void {
    if (closed) return;
    closed = true;
    window.removeEventListener("keydown", onKey, true);
    backdrop.remove();
    onClose();
  }
  x.addEventListener("click", close);
  backdrop.addEventListener("click", (e) => { if (e.target === backdrop) close(); });
  window.addEventListener("keydown", onKey, true);
  document.body.appendChild(backdrop);
  return { backdrop, body, footer, close };
}

function btn(label: string, primary: boolean, onClick: () => void): HTMLButtonElement {
  const b = document.createElement("button");
  b.type = "button";
  b.className = primary ? "og-btn og-btn-primary" : "og-btn";
  b.textContent = label;
  b.addEventListener("click", onClick);
  return b;
}

function row(label: string, control: HTMLElement): HTMLLabelElement {
  const l = document.createElement("label");
  l.className = "og-an-row";
  const s = document.createElement("span");
  s.textContent = label;
  l.append(s, control);
  return l;
}

/** Number shown in the profile: integers as is, otherwise up to 4 significant decimals. */
export function fmtStat(n: number, locale: "ru" | "en" = "ru"): string {
  if (!Number.isFinite(n)) return "—";
  const digits = Math.abs(n) >= 1000 || Number.isInteger(n) ? 2 : 4;
  return n.toLocaleString(locale === "ru" ? "ru-RU" : "en-US", { maximumFractionDigits: digits });
}

/** Rows of the profile table: [label, value]. */
export function profileRows(p: ColumnProfile, locale: "ru" | "en" = "ru"): [string, string][] {
  const s = p.stats;
  const filled = s.rows - s.empty;
  const pct = (k: number): string => (s.rows > 0 ? ` (${String(Math.round((k / s.rows) * 100))}%)` : "");
  const out: [string, string][] = [
    ["Тип данных", s.kind],
    ["Строк", String(s.rows)],
    ["Пустых", String(s.empty) + pct(s.empty)],
    ["Уникальных", String(s.unique)],
    ["Повторов", String(s.duplicates)]
  ];
  if (s.text > 0 && s.text !== filled) out.push(["Текст", String(s.text)]);
  if (s.numbersAsText > 0) out.push(["Числа, сохранённые как текст", String(s.numbersAsText)]);
  if (s.errors > 0) out.push(["Ошибки", String(s.errors)]);
  if (s.numbers > 0) {
    out.push(
      ["Чисел", String(s.numbers)],
      ["Минимум", fmtStat(s.min, locale)],
      ["Максимум", fmtStat(s.max, locale)],
      ["Среднее", fmtStat(s.mean, locale)],
      ["Медиана", fmtStat(s.median, locale)],
      ["Стандартное отклонение", fmtStat(s.stdDev, locale)],
      ["Квартили Q1 / Q3", `${fmtStat(s.q1, locale)} / ${fmtStat(s.q3, locale)}`],
      ["Выбросы", s.outliers > 0 ? `${String(s.outliers)}: ${s.outlierSample.map((x) => fmtStat(x, locale)).join("; ")}${s.outliers > s.outlierSample.length ? "…" : ""}` : "нет"]
    );
  }
  if (s.text > 0) out.push(["Длина текста", `${String(s.minLen)}–${String(s.maxLen)} симв.`]);
  return out;
}

export function openColumnProfileModal(p: ColumnProfile, actions: { onFixTypes?: () => void; locale?: "ru" | "en" }, onClose: () => void = () => undefined): void {
  const title = `Профиль столбца ${p.column}${p.header ? ` «${p.header}»` : ""}`;
  const sh = shell(title, onClose);
  sh.body.classList.add("og-profile");
  const range = document.createElement("p");
  range.className = "og-an-note";
  range.textContent = `Строки ${String(p.firstRow)}–${String(p.lastRow)}`;
  const table = document.createElement("table");
  table.className = "og-profile-table";
  for (const [k, v] of profileRows(p, actions.locale)) {
    const tr = table.insertRow();
    tr.insertCell().textContent = k;
    tr.insertCell().textContent = v;
  }
  sh.body.append(range, table);

  const s = p.stats;
  if (s.histogram.length > 1) {
    const h = document.createElement("div");
    h.className = "og-profile-hist";
    h.setAttribute("aria-label", "Распределение");
    const peak = Math.max(...s.histogram.map((b) => b.count), 1);
    for (const b of s.histogram) {
      const bar = document.createElement("div");
      bar.className = "og-profile-bar";
      bar.style.height = `${String(Math.max(2, Math.round((b.count / peak) * 100)))}%`;
      bar.title = `${fmtStat(b.from, actions.locale)} – ${fmtStat(b.to, actions.locale)}: ${String(b.count)}`;
      h.appendChild(bar);
    }
    const cap = document.createElement("p");
    cap.className = "og-an-note";
    cap.textContent = "Распределение значений";
    sh.body.append(h, cap);
  }
  if (s.top.length > 0) {
    const cap = document.createElement("p");
    cap.className = "og-an-note";
    cap.textContent = "Частые значения";
    const list = document.createElement("table");
    list.className = "og-profile-table";
    for (const t of s.top) {
      const tr = list.insertRow();
      tr.insertCell().textContent = t.value;
      tr.insertCell().textContent = String(t.count);
    }
    sh.body.append(cap, list);
  }
  if (s.numbersAsText > 0 && actions.onFixTypes) {
    const fix = actions.onFixTypes;
    sh.footer.appendChild(btn("Исправить типы", false, () => { sh.close(); fix(); }));
  }
  const ok = btn("Закрыть", true, () => { sh.close(); });
  sh.footer.appendChild(ok);
  ok.focus();
}

export interface RegexSplitInput {
  pattern: string;
  mode: "split" | "extract";
}

export const REGEX_PRESETS: readonly { label: string; pattern: string; mode: "split" | "extract" }[] = [
  { label: "Запятая или точка с запятой", pattern: "\\s*[,;]\\s*", mode: "split" },
  { label: "Пробелы", pattern: "\\s+", mode: "split" },
  { label: "Числа из текста", pattern: "-?\\d+(?:[.,]\\d+)?", mode: "extract" },
  { label: "ИНН и КПП", pattern: "(\\d{10}|\\d{12})\\D+(\\d{9})", mode: "extract" },
  { label: "E-mail: имя и домен", pattern: "([\\w.+-]+)@([\\w.-]+)", mode: "extract" },
  { label: "Дата дд.мм.гггг", pattern: "(\\d{2}\\.\\d{2}\\.\\d{4})", mode: "extract" }
];

export function openRegexSplitModal(column: string, sample: string, onSubmit: (v: RegexSplitInput) => Promise<void>, onClose: () => void = () => undefined): void {
  const sh = shell(`Разбить столбец ${column} по шаблону`, onClose);
  const preset = document.createElement("select");
  preset.className = "og-input";
  const custom = document.createElement("option");
  custom.value = "";
  custom.textContent = "Свой шаблон";
  preset.appendChild(custom);
  REGEX_PRESETS.forEach((p, i) => {
    const o = document.createElement("option");
    o.value = String(i);
    o.textContent = p.label;
    preset.appendChild(o);
  });
  const pattern = document.createElement("input");
  pattern.className = "og-input og-mono";
  pattern.placeholder = "регулярное выражение, например [,;]\\s*";
  pattern.spellcheck = false;
  const mode = document.createElement("select");
  mode.className = "og-input";
  for (const [v, t] of [["split", "Шаблон — разделитель"], ["extract", "Взять найденное (группы в скобках — отдельные столбцы)"]] as const) {
    const o = document.createElement("option");
    o.value = v;
    o.textContent = t;
    mode.appendChild(o);
  }
  preset.addEventListener("change", () => {
    const p = REGEX_PRESETS[Number(preset.value)];
    if (preset.value !== "" && p) {
      pattern.value = p.pattern;
      mode.value = p.mode;
      update();
    }
  });
  const preview = document.createElement("p");
  preview.className = "og-an-note og-mono";
  const error = document.createElement("p");
  error.className = "og-an-error";
  function update(): void {
    error.textContent = "";
    if (!sample || !pattern.value) {
      preview.textContent = sample ? `Пример: ${sample}` : "";
      return;
    }
    try {
      const re = new RegExp(pattern.value, mode.value === "extract" ? "g" : "");
      let parts: string[];
      if (mode.value === "extract") {
        const m = new RegExp(pattern.value).exec(sample);
        parts = m && m.length > 1 ? m.slice(1).map((x) => x) : (sample.match(re) ?? []);
      } else {
        parts = sample.split(re);
      }
      preview.textContent = `${sample}  →  ${parts.map((x) => `[${x.trim()}]`).join(" ")}`;
    } catch {
      error.textContent = "Неверное регулярное выражение";
    }
  }
  pattern.addEventListener("input", update);
  mode.addEventListener("change", update);
  const note = document.createElement("p");
  note.className = "og-an-note";
  note.textContent = "Результат — в новых столбцах справа, исходный столбец не меняется. Отменяется одним Cmd/Ctrl+Z.";
  sh.body.append(row("Готовый шаблон", preset), row("Шаблон", pattern), row("Режим", mode), preview, error, note);
  update();
  const run = btn("Разбить", true, () => {
    if (!pattern.value) {
      error.textContent = "Введите шаблон";
      return;
    }
    run.disabled = true;
    onSubmit({ pattern: pattern.value, mode: mode.value === "extract" ? "extract" : "split" }).then(
      () => { sh.close(); },
      (e: unknown) => {
        run.disabled = false;
        error.textContent = String(e);
      }
    );
  });
  sh.footer.append(btn("Отмена", false, () => { sh.close(); }), run);
  pattern.focus();
}

export interface RegressionInput {
  yRange: string;
  xRange: string;
  hasHeader: boolean;
}

export function openRegressionModal(defaults: RegressionInput, onSubmit: (v: RegressionInput) => Promise<void>, onClose: () => void = () => undefined): void {
  const sh = shell("Регрессия", onClose);
  const y = document.createElement("input");
  y.className = "og-input og-mono";
  y.value = defaults.yRange;
  const x = document.createElement("input");
  x.className = "og-input og-mono";
  x.value = defaults.xRange;
  const hdr = document.createElement("input");
  hdr.type = "checkbox";
  hdr.checked = defaults.hasHeader;
  const hdrLabel = document.createElement("label");
  hdrLabel.className = "og-options-check";
  const hdrText = document.createElement("span");
  hdrText.textContent = "Первая строка — подписи";
  hdrLabel.append(hdr, hdrText);
  const note = document.createElement("p");
  note.className = "og-an-note";
  note.textContent = "Линейная регрессия методом наименьших квадратов, как «Пакет анализа» Excel: R², дисперсионный анализ, коэффициенты, P-значения и 95% границы — на новом листе.";
  const error = document.createElement("p");
  error.className = "og-an-error";
  sh.body.append(row("Входной интервал Y", y), row("Входной интервал X", x), hdrLabel, note, error);
  const run = btn("Рассчитать", true, () => {
    run.disabled = true;
    onSubmit({ yRange: y.value.trim(), xRange: x.value.trim(), hasHeader: hdr.checked }).then(
      () => { sh.close(); },
      (e: unknown) => {
        run.disabled = false;
        error.textContent = String(e);
      }
    );
  });
  sh.footer.append(btn("Отмена", false, () => { sh.close(); }), run);
  y.focus();
  y.select();
}
