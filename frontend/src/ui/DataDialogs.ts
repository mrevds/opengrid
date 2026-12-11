// Dialogs of the Data tab.

import type {
  CSVColumnType,
  CSVPreviewResponse,
  CSVWizardOptions,
  ForecastPreview,
  ForecastRequest,
  SolverConstraintDTO,
  SolverRequest,
  SolverResponse
} from "../bridge/types";
import { renderChartSVG } from "./ChartOverlay";
import { button, modalShell } from "./InsertDialogs";
import { openInputModal } from "./Modal";

export interface AdvancedFilterInput {
  listRange: string;
  criteriaRange: string;
  copyTo: string;
  unique: boolean;
}

/** Data → Advanced filter: list range, criteria range, in place or copy, unique records only. */
export function openAdvancedFilterModal(
  defaults: { listRange: string },
  onApply: (input: AdvancedFilterInput) => void
): void {
  const { body, footer, close } = modalShell("Расширенный фильтр");

  const radio = (labelText: string, checked: boolean): { wrap: HTMLLabelElement; input: HTMLInputElement } => {
    const wrap = document.createElement("label");
    wrap.className = "og-check-row";
    const input = document.createElement("input");
    input.type = "radio";
    input.name = "og-advfilter-mode";
    input.checked = checked;
    wrap.append(input, document.createTextNode(labelText));
    return { wrap, input };
  };
  const field = (labelText: string, value: string, placeholder: string): HTMLInputElement => {
    const label = document.createElement("div");
    label.className = "og-field-label";
    label.textContent = labelText;
    const input = document.createElement("input");
    input.className = "og-input";
    input.value = value;
    input.placeholder = placeholder;
    body.append(label, input);
    return input;
  };

  const inPlace = radio("Фильтровать список на месте", true);
  const copy = radio("Скопировать результат в другое место", false);
  body.append(inPlace.wrap, copy.wrap);
  const list = field("Исходный диапазон", defaults.listRange, "A1:D100");
  const crit = field("Диапазон условий", "", "F1:G3 — заголовки и условия под ними");
  const dest = field("Поместить результат в", "", "A110");
  dest.disabled = true;

  const uniqueWrap = document.createElement("label");
  uniqueWrap.className = "og-check-row";
  const unique = document.createElement("input");
  unique.type = "checkbox";
  uniqueWrap.append(unique, document.createTextNode("Только уникальные записи"));
  body.appendChild(uniqueWrap);

  const hint = document.createElement("div");
  hint.className = "og-field-hint";
  hint.textContent =
    "Условия в одной строке должны выполняться вместе (И), строки условий — варианты (ИЛИ). " +
    "Примеры: >1000, <>Альфа, =Бета (точно), Аль* (начинается с), = (пусто).";
  body.appendChild(hint);

  const syncMode = (): void => {
    dest.disabled = !copy.input.checked;
  };
  inPlace.input.addEventListener("change", syncMode);
  copy.input.addEventListener("change", syncMode);

  const submit = (): void => {
    if (copy.input.checked && dest.value.trim() === "") {
      dest.focus();
      return;
    }
    close();
    onApply({
      listRange: list.value.trim(),
      criteriaRange: crit.value.trim(),
      copyTo: copy.input.checked ? dest.value.trim() : "",
      unique: unique.checked
    });
  };
  for (const input of [list, crit, dest]) {
    input.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        submit();
      }
    });
  }
  footer.append(button("Отмена", "og-btn", close), button("ОК", "og-btn og-btn-primary", submit));
  crit.focus();
}

export interface ConsolidateInput {
  sources: string[];
  dest: string;
  func: string;
  topRow: boolean;
  leftCol: boolean;
  links: boolean;
}

const CONSOLIDATE_FUNCS: readonly [string, string][] = [
  ["SUM", "Сумма"],
  ["AVERAGE", "Среднее"],
  ["COUNT", "Количество чисел"],
  ["MAX", "Максимум"],
  ["MIN", "Минимум"]
];

/** Data → Consolidate: function, list of source ranges, label options, links, destination. */
export function openConsolidateModal(
  defaults: { reference: string; dest: string },
  onApply: (input: ConsolidateInput) => void
): void {
  const { body, footer, close } = modalShell("Консолидация");
  const label = (text: string): void => {
    const el = document.createElement("div");
    el.className = "og-field-label";
    el.textContent = text;
    body.appendChild(el);
  };
  const check = (text: string, checked: boolean): HTMLInputElement => {
    const wrap = document.createElement("label");
    wrap.className = "og-check-row";
    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.checked = checked;
    wrap.append(cb, document.createTextNode(text));
    body.appendChild(wrap);
    return cb;
  };

  label("Функция");
  const fn = document.createElement("select");
  fn.className = "og-select";
  for (const [code, title] of CONSOLIDATE_FUNCS) {
    const o = document.createElement("option");
    o.value = code;
    o.textContent = title;
    fn.appendChild(o);
  }
  body.appendChild(fn);

  label("Ссылка (например, Север!A1:D20)");
  const refRow = document.createElement("div");
  refRow.style.display = "flex";
  refRow.style.gap = "6px";
  const ref = document.createElement("input");
  ref.className = "og-input";
  ref.style.flex = "1";
  ref.value = defaults.reference;
  const sources: string[] = [];
  const list = document.createElement("select");
  list.className = "og-select";
  list.size = 5;
  list.style.width = "100%";
  const renderList = (): void => {
    list.replaceChildren(
      ...sources.map((s) => {
        const o = document.createElement("option");
        o.textContent = s;
        return o;
      })
    );
  };
  const add = (): void => {
    const v = ref.value.trim();
    if (v === "" || sources.some((s) => s.toLowerCase() === v.toLowerCase())) return;
    sources.push(v);
    renderList();
    ref.value = "";
    ref.focus();
  };
  const remove = (): void => {
    if (list.selectedIndex < 0) return;
    sources.splice(list.selectedIndex, 1);
    renderList();
  };
  ref.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      add();
    }
  });
  refRow.append(ref, button("Добавить", "og-btn", add), button("Удалить", "og-btn", remove));
  body.appendChild(refRow);
  label("Список диапазонов");
  body.appendChild(list);

  label("Использовать в качестве имён");
  const topRow = check("подписи верхней строки", true);
  const leftCol = check("значения левого столбца", true);
  const links = check("Создавать связи с исходными данными (формулы вместо значений)", false);

  label("Поместить результат в");
  const dest = document.createElement("input");
  dest.className = "og-input";
  dest.value = defaults.dest;
  body.appendChild(dest);

  const submit = (): void => {
    if (ref.value.trim() !== "") add();
    if (sources.length === 0) {
      ref.focus();
      return;
    }
    if (dest.value.trim() === "") {
      dest.focus();
      return;
    }
    close();
    onApply({
      sources: [...sources],
      dest: dest.value.trim(),
      func: fn.value,
      topRow: topRow.checked,
      leftCol: leftCol.checked,
      links: links.checked
    });
  };
  footer.append(button("Отмена", "og-btn", close), button("ОК", "og-btn og-btn-primary", submit));
  ref.focus();
}

/** Data → What-If → Data Table: row and/or column input cell for the selected table. */
export function openDataTableModal(
  tableRange: string,
  onApply: (rowInput: string, colInput: string) => void
): void {
  const { body, footer, close } = modalShell("Таблица данных");
  const hint = document.createElement("div");
  hint.className = "og-field-hint";
  hint.textContent =
    `Таблица: ${tableRange}. Значения для подстановки — в первой строке и/или первом столбце, ` +
    "формулы — рядом с ними (для двух переменных — в левом верхнем углу). Результаты пересчитываются сами.";
  body.appendChild(hint);
  const field = (labelText: string): HTMLInputElement => {
    const label = document.createElement("div");
    label.className = "og-field-label";
    label.textContent = labelText;
    const input = document.createElement("input");
    input.className = "og-input";
    input.placeholder = "например, B1";
    body.append(label, input);
    return input;
  };
  const rowIn = field("Подставлять значения по строке в ячейку");
  const colIn = field("Подставлять значения по столбцу в ячейку");
  const submit = (): void => {
    if (rowIn.value.trim() === "" && colIn.value.trim() === "") {
      colIn.focus();
      return;
    }
    close();
    onApply(rowIn.value.trim(), colIn.value.trim());
  };
  for (const input of [rowIn, colIn]) {
    input.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        submit();
      }
    });
  }
  footer.append(button("Отмена", "og-btn", close), button("ОК", "og-btn og-btn-primary", submit));
  rowIn.focus();
}

export interface ScenarioCell {
  ref: string;
  value: string;
}

export interface ScenarioItem {
  name: string;
  comment: string;
  cells: ScenarioCell[];
}

export interface ScenarioManagerApi {
  list(): Promise<ScenarioItem[]>;
  resolve(changing: string): Promise<ScenarioCell[]>;
  save(oldName: string, input: { name: string; comment: string; changingCells: string; values: string[] }): Promise<void>;
  remove(name: string): Promise<void>;
  show(name: string): Promise<void>;
  summary(resultCells: string): Promise<void>;
  onError(message: string): void;
}

/** Data → What-If → Scenario Manager: list, add, edit, delete, show and summary report. */
export function openScenarioManagerModal(api: ScenarioManagerApi, defaultChanging: string): void {
  const { body, footer, close } = modalShell("Диспетчер сценариев");
  const fail = (err: unknown): void => { api.onError(String(err)); };

  const listLabel = document.createElement("div");
  listLabel.className = "og-field-label";
  listLabel.textContent = "Сценарии";
  const list = document.createElement("select");
  list.className = "og-select";
  list.size = 6;
  list.style.width = "100%";
  const details = document.createElement("div");
  details.className = "og-field-hint";
  body.append(listLabel, list, details);

  let items: ScenarioItem[] = [];
  const selected = (): ScenarioItem | undefined => items[list.selectedIndex];
  const renderDetails = (): void => {
    const s = selected();
    details.textContent = s
      ? `Изменяемые ячейки: ${s.cells.map((c) => `${c.ref} = ${c.value}`).join("; ")}${s.comment ? `. ${s.comment}` : ""}`
      : items.length === 0
        ? "Сценариев нет. Нажмите «Добавить»."
        : "";
  };
  const reload = async (keep?: string): Promise<void> => {
    items = await api.list();
    list.replaceChildren(
      ...items.map((s) => {
        const o = document.createElement("option");
        o.textContent = s.name;
        return o;
      })
    );
    const idx = keep ? items.findIndex((s) => s.name === keep) : 0;
    list.selectedIndex = items.length > 0 ? Math.max(0, idx) : -1;
    renderDetails();
  };
  list.addEventListener("change", renderDetails);

  // Inline editor for add / edit.
  const editor = document.createElement("div");
  editor.style.display = "none";
  body.appendChild(editor);
  const openEditor = (existing?: ScenarioItem): void => {
    editor.replaceChildren();
    editor.style.display = "";
    const field = (text: string, value: string): HTMLInputElement => {
      const l = document.createElement("div");
      l.className = "og-field-label";
      l.textContent = text;
      const i = document.createElement("input");
      i.className = "og-input";
      i.value = value;
      editor.append(l, i);
      return i;
    };
    const name = field("Название сценария", existing?.name ?? "");
    const changing = field(
      "Изменяемые ячейки (через ;)",
      existing ? existing.cells.map((c) => c.ref).join(";") : defaultChanging
    );
    const comment = field("Примечание", existing?.comment ?? "");
    const valuesBox = document.createElement("div");
    editor.appendChild(valuesBox);
    let valueInputs: { ref: string; input: HTMLInputElement }[] = [];
    const renderValues = async (): Promise<void> => {
      const cells = await api.resolve(changing.value);
      const known = new Map((existing?.cells ?? []).map((c) => [c.ref, c.value]));
      valuesBox.replaceChildren();
      valueInputs = cells.map((c) => {
        const row = document.createElement("div");
        row.style.display = "flex";
        row.style.gap = "6px";
        row.style.alignItems = "center";
        const lbl = document.createElement("span");
        lbl.style.minWidth = "48px";
        lbl.textContent = c.ref;
        const input = document.createElement("input");
        input.className = "og-input";
        input.value = known.get(c.ref) ?? c.value;
        row.append(lbl, input);
        valuesBox.appendChild(row);
        return { ref: c.ref, input };
      });
    };
    changing.addEventListener("change", () => { renderValues().catch(fail); });
    renderValues().catch(fail);
    const save = button(existing ? "Сохранить" : "Добавить сценарий", "og-btn og-btn-primary", () => {
      void (async () => {
        try {
          await api.save(existing?.name ?? "", {
            name: name.value.trim(),
            comment: comment.value.trim(),
            changingCells: changing.value,
            values: valueInputs.map((v) => v.input.value)
          });
          editor.style.display = "none";
          await reload(name.value.trim());
        } catch (err) {
          fail(err);
        }
      })();
    });
    const cancel = button("Отмена", "og-btn", () => { editor.style.display = "none"; });
    const btns = document.createElement("div");
    btns.style.display = "flex";
    btns.style.gap = "6px";
    btns.style.marginTop = "6px";
    btns.append(save, cancel);
    editor.appendChild(btns);
    name.focus();
  };

  const withSelected = (fn: (s: ScenarioItem) => Promise<void>): (() => void) => () => {
    const s = selected();
    if (!s) return;
    fn(s).catch(fail);
  };
  footer.append(
    button("Добавить…", "og-btn", () => { openEditor(); }),
    button("Изменить…", "og-btn", withSelected((s) => { openEditor(s); return Promise.resolve(); })),
    button("Удалить", "og-btn", withSelected(async (s) => { await api.remove(s.name); await reload(); })),
    button("Отчёт…", "og-btn", () => {
      if (items.length === 0) return;
      close();
      openInputModal({
        title: "Отчёт по сценариям",
        label: "Ячейки результата (через ;), например C1;C5",
        placeholder: "C1",
        confirmLabel: "Создать отчёт",
        onConfirm: (cells) => { api.summary(cells).catch(fail); }
      });
    }),
    button("Показать", "og-btn og-btn-primary", withSelected(async (s) => { await api.show(s.name); })),
    button("Закрыть", "og-btn", close)
  );
  reload().catch(fail);
}

export interface ForecastDialogApi {
  preview(req: ForecastRequest): Promise<ForecastPreview>;
  create(req: ForecastRequest): Promise<void>;
  onError(message: string): void;
}

const FORECAST_AGGREGATIONS: readonly [number, string][] = [
  [1, "Среднее (по умолчанию)"],
  [7, "Сумма"],
  [5, "Медиана"],
  [4, "Максимум"],
  [6, "Минимум"],
  [2, "Количество чисел"],
  [3, "Количество непустых"]
];

/** Data → Forecast Sheet: configure timeline/values, horizon, confidence interval, ETS parameters and live preview. */
export function openForecastSheetModal(
  defaults: { timelineRange: string; valuesRange: string },
  api: ForecastDialogApi
): void {
  const { body, footer, close } = modalShell("Лист прогноза");

  const previewBox = document.createElement("div");
  previewBox.className = "og-forecast-preview";
  const previewChart = document.createElement("div");
  previewChart.className = "og-pv-chart";
  const previewMeta = document.createElement("div");
  previewMeta.className = "og-forecast-meta";
  previewBox.append(previewChart, previewMeta);
  body.appendChild(previewBox);

  const grid2 = (): HTMLDivElement => {
    const g = document.createElement("div");
    g.className = "og-forecast-grid";
    body.appendChild(g);
    return g;
  };
  const cell = (parent: HTMLElement, labelText: string, control: HTMLElement): void => {
    const wrap = document.createElement("div");
    const lbl = document.createElement("div");
    lbl.className = "og-field-label";
    lbl.textContent = labelText;
    wrap.append(lbl, control);
    parent.appendChild(wrap);
  };

  const rangeRow = grid2();
  const timelineIn = document.createElement("input");
  timelineIn.className = "og-input";
  timelineIn.value = defaults.timelineRange;
  timelineIn.placeholder = "A1:A13";
  const valuesIn = document.createElement("input");
  valuesIn.className = "og-input";
  valuesIn.value = defaults.valuesRange;
  valuesIn.placeholder = "B1:B13";
  cell(rangeRow, "Диапазон шкалы времени (даты)", timelineIn);
  cell(rangeRow, "Диапазон значений", valuesIn);

  const mainRow = grid2();
  const horizonIn = document.createElement("input");
  horizonIn.className = "og-input";
  horizonIn.type = "number";
  horizonIn.min = "1";
  horizonIn.max = "500";
  horizonIn.value = "6";
  const chartSel = document.createElement("select");
  chartSel.className = "og-select";
  for (const [val, title] of [
    ["line", "График"],
    ["column", "Гистограмма"]
  ] as const) {
    const o = document.createElement("option");
    o.value = val;
    o.textContent = title;
    chartSel.appendChild(o);
  }
  cell(mainRow, "Периодов прогноза", horizonIn);
  cell(mainRow, "Тип диаграммы", chartSel);

  const confRow = document.createElement("div");
  confRow.className = "og-forecast-inline";
  const confCheckWrap = document.createElement("label");
  confCheckWrap.className = "og-check-row";
  const confCheck = document.createElement("input");
  confCheck.type = "checkbox";
  confCheck.checked = true;
  confCheckWrap.append(confCheck, document.createTextNode("Доверительный интервал (%)"));
  const confPctIn = document.createElement("input");
  confPctIn.className = "og-input og-forecast-num";
  confPctIn.type = "number";
  confPctIn.min = "1";
  confPctIn.max = "99";
  confPctIn.step = "1";
  confPctIn.value = "95";
  confRow.append(confCheckWrap, confPctIn);
  body.appendChild(confRow);

  const details = document.createElement("details");
  details.className = "og-forecast-details";
  const summary = document.createElement("summary");
  summary.textContent = "Дополнительные параметры прогноза";
  details.appendChild(summary);

  const optGrid = document.createElement("div");
  optGrid.className = "og-forecast-grid";
  details.appendChild(optGrid);

  const seasonWrap = document.createElement("div");
  seasonWrap.className = "og-forecast-inline";
  const seasonSel = document.createElement("select");
  seasonSel.className = "og-select";
  for (const [val, title] of [
    ["auto", "Определить автоматически"],
    ["none", "Без сезонности"],
    ["manual", "Задать вручную"]
  ] as const) {
    const o = document.createElement("option");
    o.value = val;
    o.textContent = title;
    seasonSel.appendChild(o);
  }
  const seasonManualIn = document.createElement("input");
  seasonManualIn.className = "og-input og-forecast-num";
  seasonManualIn.type = "number";
  seasonManualIn.min = "2";
  seasonManualIn.max = "366";
  seasonManualIn.value = "12";
  seasonManualIn.style.display = "none";
  seasonWrap.append(seasonSel, seasonManualIn);
  cell(optGrid, "Сезонность", seasonWrap);

  const compSel = document.createElement("select");
  compSel.className = "og-select";
  for (const [val, title] of [
    ["1", "Интерполяция"],
    ["0", "Нули"]
  ] as const) {
    const o = document.createElement("option");
    o.value = val;
    o.textContent = title;
    compSel.appendChild(o);
  }
  cell(optGrid, "Пропущенные точки", compSel);

  const aggSel = document.createElement("select");
  aggSel.className = "og-select";
  for (const [val, title] of FORECAST_AGGREGATIONS) {
    const o = document.createElement("option");
    o.value = String(val);
    o.textContent = title;
    aggSel.appendChild(o);
  }
  cell(optGrid, "Дубликаты дат (агрегация)", aggSel);

  const statsWrap = document.createElement("label");
  statsWrap.className = "og-check-row";
  const statsCheck = document.createElement("input");
  statsCheck.type = "checkbox";
  statsCheck.checked = false;
  statsWrap.append(statsCheck, document.createTextNode("Включить таблицу статистики прогноза (FORECAST.ETS.STAT)"));
  details.appendChild(statsWrap);
  body.appendChild(details);

  const readRequest = (): ForecastRequest | null => {
    const timelineRange = timelineIn.value.trim();
    const valuesRange = valuesIn.value.trim();
    if (timelineRange === "" || valuesRange === "") return null;
    const horizon = Number.parseInt(horizonIn.value, 10);
    const confPct = Number.parseFloat(confPctIn.value);
    const seasonality =
      seasonSel.value === "none"
        ? 0
        : seasonSel.value === "manual"
          ? Number.parseInt(seasonManualIn.value, 10) || 2
          : 1;
    return {
      timelineRange,
      valuesRange,
      horizon: Number.isFinite(horizon) ? horizon : 6,
      includeConfInt: confCheck.checked,
      confidenceLevel: Number.isFinite(confPct) ? confPct / 100 : 0.95,
      seasonality,
      dataCompletion: Number.parseInt(compSel.value, 10) || 0,
      aggregation: Number.parseInt(aggSel.value, 10) || 1,
      chartType: chartSel.value === "column" ? "column" : "line",
      includeStats: statsCheck.checked
    };
  };

  let previewSeq = 0;
  let timer: ReturnType<typeof setTimeout> | null = null;
  const runPreview = (): void => {
    if (!previewBox.isConnected) return;
    const req = readRequest();
    if (!req) {
      previewChart.innerHTML = "";
      previewMeta.className = "og-forecast-meta";
      previewMeta.textContent = "Укажите диапазоны дат и значений для предпросмотра.";
      return;
    }
    const seq = ++previewSeq;
    api
      .preview(req)
      .then((res) => {
        if (seq !== previewSeq || !previewBox.isConnected) return;
        previewChart.innerHTML = renderChartSVG(res.chart);
        previewMeta.className = "og-forecast-meta";
        const seasonText = res.seasonality >= 2 ? `сезонность: ${String(res.seasonality)}` : "без сезонности";
        previewMeta.textContent = `Точек: ${String(res.historyCount)} · шаг: ${res.stepLabel} · до: ${res.endLabel} · ${seasonText}`;
      })
      .catch((err: unknown) => {
        if (seq !== previewSeq || !previewBox.isConnected) return;
        previewChart.innerHTML = "";
        previewMeta.className = "og-forecast-meta og-forecast-error";
        previewMeta.textContent = String(err instanceof Error ? err.message : err);
      });
  };
  const schedulePreview = (): void => {
    if (timer !== null) clearTimeout(timer);
    timer = setTimeout(runPreview, 120);
  };

  confCheck.addEventListener("change", () => {
    confPctIn.disabled = !confCheck.checked;
    schedulePreview();
  });
  seasonSel.addEventListener("change", () => {
    seasonManualIn.style.display = seasonSel.value === "manual" ? "" : "none";
    schedulePreview();
  });
  for (const el of [timelineIn, valuesIn, horizonIn, confPctIn, seasonManualIn]) {
    el.addEventListener("input", schedulePreview);
  }
  for (const el of [chartSel, compSel, aggSel, statsCheck]) {
    el.addEventListener("change", schedulePreview);
  }

  const createBtn = button("Создать", "og-btn og-btn-primary", () => {
    const req = readRequest();
    if (!req) {
      (timelineIn.value.trim() === "" ? timelineIn : valuesIn).focus();
      return;
    }
    createBtn.disabled = true;
    api
      .create(req)
      .then(() => {
        close();
      })
      .catch((err: unknown) => {
        createBtn.disabled = false;
        api.onError(String(err instanceof Error ? err.message : err));
      });
  });

  for (const input of [timelineIn, valuesIn, horizonIn, confPctIn, seasonManualIn]) {
    input.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        createBtn.click();
      }
    });
  }

  footer.append(button("Отмена", "og-btn", close), createBtn);
  runPreview();
  horizonIn.focus();
}

const SOLVER_OPS: readonly [SolverConstraintDTO["op"], string][] = [
  ["<=", "<="],
  [">=", ">="],
  ["=", "="],
  ["int", "цел"],
  ["bin", "бин"]
];

/** Data → Solver: optimize an objective cell by varying decision cells under linear/nonlinear constraints. */
export function openSolverModal(
  defaults: { objectiveCell: string; changingCells?: string },
  onSolve: (req: SolverRequest) => Promise<SolverResponse>
): void {
  const { body, footer, close } = modalShell("Поиск решения");

  const label = (text: string): void => {
    const el = document.createElement("div");
    el.className = "og-field-label";
    el.textContent = text;
    body.appendChild(el);
  };

  label("Оптимизировать целевую ячейку (с формулой)");
  const objIn = document.createElement("input");
  objIn.className = "og-input";
  objIn.value = defaults.objectiveCell;
  objIn.placeholder = "например, D10";
  body.appendChild(objIn);

  label("До");
  const goalRow = document.createElement("div");
  goalRow.className = "og-solver-goal-row";
  const makeRadio = (text: string, value: SolverRequest["goal"], checked: boolean): HTMLInputElement => {
    const wrap = document.createElement("label");
    wrap.className = "og-check-row";
    const r = document.createElement("input");
    r.type = "radio";
    r.name = "og-solver-goal";
    r.value = value;
    r.checked = checked;
    wrap.append(r, document.createTextNode(text));
    goalRow.appendChild(wrap);
    return r;
  };
  const rMax = makeRadio("Максимума", "max", true);
  const rMin = makeRadio("Минимума", "min", false);
  const rVal = makeRadio("Значения:", "value", false);
  const targetValIn = document.createElement("input");
  targetValIn.className = "og-input og-forecast-num";
  targetValIn.type = "number";
  targetValIn.step = "any";
  targetValIn.value = "0";
  targetValIn.disabled = true;
  goalRow.appendChild(targetValIn);
  body.appendChild(goalRow);

  const syncGoal = (): void => {
    targetValIn.disabled = !rVal.checked;
  };
  for (const r of [rMax, rMin, rVal]) r.addEventListener("change", syncGoal);

  label("Изменяя ячейки переменных (через ; для нескольких диапазонов)");
  const changingIn = document.createElement("input");
  changingIn.className = "og-input";
  changingIn.value = defaults.changingCells ?? "";
  changingIn.placeholder = "например, B2:B4";
  body.appendChild(changingIn);

  label("Ограничения");
  const cAddRow = document.createElement("div");
  cAddRow.className = "og-solver-c-row";
  const cLhs = document.createElement("input");
  cLhs.className = "og-input";
  cLhs.placeholder = "Ячейка / диапазон";
  const cOp = document.createElement("select");
  cOp.className = "og-select";
  for (const [val, title] of SOLVER_OPS) {
    const o = document.createElement("option");
    o.value = val;
    o.textContent = title;
    cOp.appendChild(o);
  }
  const cRhs = document.createElement("input");
  cRhs.className = "og-input";
  cRhs.placeholder = "Число или ячейка";

  const constraints: SolverConstraintDTO[] = [];
  const cList = document.createElement("select");
  cList.className = "og-select";
  cList.size = 4;
  cList.style.width = "100%";
  const renderConstraints = (): void => {
    cList.replaceChildren(
      ...constraints.map((c) => {
        const o = document.createElement("option");
        o.textContent = c.op === "int" ? `${c.cellRef} — целое` : c.op === "bin" ? `${c.cellRef} — бинарное (0/1)` : `${c.cellRef} ${c.op} ${c.rhs}`;
        return o;
      })
    );
  };
  const syncOp = (): void => {
    const discrete = cOp.value === "int" || cOp.value === "bin";
    cRhs.disabled = discrete;
    if (discrete) cRhs.value = "";
  };
  cOp.addEventListener("change", syncOp);

  const addConstraint = (): void => {
    const cellRef = cLhs.value.trim();
    const op = cOp.value as SolverConstraintDTO["op"];
    const rhs = cRhs.value.trim();
    if (cellRef === "") {
      cLhs.focus();
      return;
    }
    if (op !== "int" && op !== "bin" && rhs === "") {
      cRhs.focus();
      return;
    }
    constraints.push({ cellRef, op, rhs });
    renderConstraints();
    cLhs.value = "";
    cRhs.value = "";
    cLhs.focus();
  };
  const removeConstraint = (): void => {
    if (cList.selectedIndex < 0) return;
    constraints.splice(cList.selectedIndex, 1);
    renderConstraints();
  };

  cAddRow.append(cLhs, cOp, cRhs, button("Добавить", "og-btn", addConstraint));
  body.appendChild(cAddRow);

  const cListRow = document.createElement("div");
  cListRow.style.display = "flex";
  cListRow.style.gap = "6px";
  cListRow.style.alignItems = "flex-start";
  cListRow.style.marginBottom = "8px";
  cListRow.append(cList, button("Удалить", "og-btn", removeConstraint));
  body.appendChild(cListRow);

  const nonNegWrap = document.createElement("label");
  nonNegWrap.className = "og-check-row";
  const nonNegCheck = document.createElement("input");
  nonNegCheck.type = "checkbox";
  nonNegCheck.checked = true;
  nonNegWrap.append(nonNegCheck, document.createTextNode("Сделать переменные без ограничений неотрицательными"));
  body.appendChild(nonNegWrap);

  label("Метод решения");
  const methodSel = document.createElement("select");
  methodSel.className = "og-select";
  for (const [val, title] of [
    ["auto", "Автоматически (Симплекс / Нелинейный)"],
    ["simplex", "Симплекс-метод (линейные задачи)"],
    ["nonlinear", "Нелинейный (Нелдер — Мид)"]
  ] as const) {
    const o = document.createElement("option");
    o.value = val;
    o.textContent = title;
    methodSel.appendChild(o);
  }
  body.appendChild(methodSel);

  const reportWrap = document.createElement("label");
  reportWrap.className = "og-check-row";
  const reportCheck = document.createElement("input");
  reportCheck.type = "checkbox";
  reportCheck.checked = false;
  reportWrap.append(reportCheck, document.createTextNode("Создать лист «Отчёт по результатам»"));
  body.appendChild(reportWrap);

  const statusBox = document.createElement("div");
  statusBox.className = "og-solver-status";
  body.appendChild(statusBox);

  const solveBtn = button("Найти решение", "og-btn og-btn-primary", () => {
    if (cLhs.value.trim() !== "" && (cOp.value === "int" || cOp.value === "bin" || cRhs.value.trim() !== "")) {
      addConstraint();
    }
    const objectiveCell = objIn.value.trim();
    const changingCells = changingIn.value.trim();
    if (objectiveCell === "") {
      objIn.focus();
      return;
    }
    if (changingCells === "") {
      changingIn.focus();
      return;
    }
    const goal: SolverRequest["goal"] = rMin.checked ? "min" : rVal.checked ? "value" : "max";
    const req: SolverRequest = {
      objectiveCell,
      goal,
      targetValue: Number.parseFloat(targetValIn.value) || 0,
      changingCells,
      constraints: [...constraints],
      nonNegative: nonNegCheck.checked,
      method: methodSel.value as SolverRequest["method"],
      createReport: reportCheck.checked
    };
    solveBtn.disabled = true;
    statusBox.className = "og-solver-status";
    statusBox.textContent = "Идёт поиск решения…";
    onSolve(req)
      .then((res) => {
        solveBtn.disabled = false;
        if (res.status === "optimal" || res.status === "feasible") {
          close();
          return;
        }
        statusBox.className = "og-solver-status og-forecast-error";
        statusBox.textContent = res.message || "Решение не найдено.";
      })
      .catch((err: unknown) => {
        solveBtn.disabled = false;
        statusBox.className = "og-solver-status og-forecast-error";
        statusBox.textContent = String(err instanceof Error ? err.message : err);
      });
  });

  for (const inp of [cLhs, cRhs]) {
    inp.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        addConstraint();
      }
    });
  }

  footer.append(button("Закрыть", "og-btn", close), solveBtn);
  (defaults.changingCells ? objIn : changingIn).focus();
}

export interface CSVImportDialogApi {
  chooseFile(): Promise<string>;
  preview(opts: CSVWizardOptions): Promise<CSVPreviewResponse>;
  importFile(opts: CSVWizardOptions): Promise<void>;
  onError(message: string): void;
}

const CSV_COL_TYPES: readonly [CSVColumnType, string][] = [
  ["auto", "Общий"],
  ["text", "Текст"],
  ["number", "Число"],
  ["date", "Дата"],
  ["skip", "Пропустить"]
];

/** Data → Import CSV Wizard: encoding, delimiter, skip rows, per-column types (text for INN/accounts) and live preview. */
export function openCSVImportModal(
  defaults: { path: string; activeCellA1: string; startRow: number; startCol: number },
  api: CSVImportDialogApi
): void {
  const { backdrop, body, footer, close } = modalShell("Мастер импорта CSV");
  backdrop.querySelector(".og-modal-card")?.classList.add("og-modal-csv");

  let currentPath = defaults.path;
  let colTypes: CSVColumnType[] = [];
  let userCustomizedTypes = false;

  const fileRow = document.createElement("div");
  fileRow.className = "og-csv-file-row";
  const fileLabel = document.createElement("div");
  fileLabel.className = "og-csv-file-name";
  fileLabel.textContent = currentPath ? currentPath.split(/[\\/]/).pop() ?? currentPath : "Файл не выбран";
  fileLabel.title = currentPath;
  const pickBtn = button("Выбрать файл…", "og-btn", () => {
    void api
      .chooseFile()
      .then((next) => {
        if (!next) return;
        currentPath = next;
        fileLabel.textContent = next.split(/[\\/]/).pop() ?? next;
        fileLabel.title = next;
        colTypes = [];
        userCustomizedTypes = false;
        runPreview();
      })
      .catch((err: unknown) => { api.onError(String(err instanceof Error ? err.message : err)); });
  });
  fileRow.append(fileLabel, pickBtn);
  body.appendChild(fileRow);

  const controls = document.createElement("div");
  controls.className = "og-csv-controls";
  const fieldWrap = (lblText: string, el: HTMLElement): void => {
    const w = document.createElement("div");
    const l = document.createElement("div");
    l.className = "og-field-label";
    l.textContent = lblText;
    w.append(l, el);
    controls.appendChild(w);
  };

  const encSel = document.createElement("select");
  encSel.className = "og-select";
  for (const [val, title] of [
    ["auto", "Автоопределение"],
    ["utf-8", "UTF-8"],
    ["windows-1251", "Windows-1251"],
    ["cp866", "CP866 (DOS)"]
  ] as const) {
    const o = document.createElement("option");
    o.value = val;
    o.textContent = title;
    encSel.appendChild(o);
  }
  fieldWrap("Кодировка", encSel);

  const delimSel = document.createElement("select");
  delimSel.className = "og-select";
  for (const [val, title] of [
    ["auto", "Автоопределение"],
    [";", "Точка с запятой (;)"],
    [",", "Запятая (,)"],
    ["\t", "Табуляция (Tab)"],
    ["|", "Вертикальная черта (|)"]
  ] as const) {
    const o = document.createElement("option");
    o.value = val;
    o.textContent = title;
    delimSel.appendChild(o);
  }
  fieldWrap("Разделитель", delimSel);

  const skipIn = document.createElement("input");
  skipIn.className = "og-input";
  skipIn.type = "number";
  skipIn.min = "0";
  skipIn.max = "100000";
  skipIn.value = "0";
  fieldWrap("Пропустить строк", skipIn);

  const decSel = document.createElement("select");
  decSel.className = "og-select";
  for (const [val, title] of [
    ["auto", "Авто"],
    [",", "Запятая (,)"],
    [".", "Точка (.)"]
  ] as const) {
    const o = document.createElement("option");
    o.value = val;
    o.textContent = title;
    decSel.appendChild(o);
  }
  fieldWrap("Дробная часть", decSel);
  body.appendChild(controls);

  const headerWrap = document.createElement("label");
  headerWrap.className = "og-check-row";
  const headerCheck = document.createElement("input");
  headerCheck.type = "checkbox";
  headerCheck.checked = true;
  headerWrap.append(headerCheck, document.createTextNode("Первая строка содержит заголовки столбцов"));
  body.appendChild(headerWrap);

  const metaLine = document.createElement("div");
  metaLine.className = "og-forecast-meta";
  body.appendChild(metaLine);

  const tableWrap = document.createElement("div");
  tableWrap.className = "og-csv-preview-wrap";
  body.appendChild(tableWrap);

  const destRow = document.createElement("div");
  destRow.className = "og-solver-goal-row";
  const makeDest = (text: string, checked: boolean): HTMLInputElement => {
    const wrap = document.createElement("label");
    wrap.className = "og-check-row";
    const r = document.createElement("input");
    r.type = "radio";
    r.name = "og-csv-dest";
    r.checked = checked;
    wrap.append(r, document.createTextNode(text));
    destRow.appendChild(wrap);
    return r;
  };
  const destNew = makeDest("На новый лист", true);
  makeDest(`В текущую ячейку (${defaults.activeCellA1})`, false);
  body.appendChild(destRow);

  const readOptions = (): CSVWizardOptions => ({
    path: currentPath,
    encoding: encSel.value as CSVWizardOptions["encoding"],
    delimiter: delimSel.value,
    skipRows: Math.max(0, Number.parseInt(skipIn.value, 10) || 0),
    decimalSep: decSel.value as CSVWizardOptions["decimalSep"],
    hasHeader: headerCheck.checked,
    columnTypes: [...colTypes],
    destination: destNew.checked ? "newSheet" : "activeCell",
    startRow: defaults.startRow,
    startCol: defaults.startCol
  });

  const delimLabel = (d: string): string => {
    if (d === "\t") return "Tab";
    return `«${d}»`;
  };

  const renderTable = (res: CSVPreviewResponse): void => {
    tableWrap.innerHTML = "";
    if (res.numCols === 0 || res.rows.length === 0) {
      const empty = document.createElement("div");
      empty.className = "og-field-hint";
      empty.textContent = "Нет строк для предпросмотра.";
      tableWrap.appendChild(empty);
      return;
    }
    const table = document.createElement("table");
    table.className = "og-pv-table og-csv-table";

    const thead = document.createElement("thead");
    const typeRow = document.createElement("tr");
    for (let c = 0; c < res.numCols; c++) {
      const th = document.createElement("th");
      const sel = document.createElement("select");
      sel.className = "og-select og-csv-col-sel";
      const curType = colTypes[c] ?? res.suggestedTypes[c] ?? "auto";
      for (const [val, title] of CSV_COL_TYPES) {
        const o = document.createElement("option");
        o.value = val;
        o.textContent = title;
        if (val === curType) o.selected = true;
        sel.appendChild(o);
      }
      if (curType === "skip") th.classList.add("og-csv-col-skip");
      else if (curType === "text") th.classList.add("og-csv-col-text");
      sel.addEventListener("change", () => {
        colTypes[c] = sel.value as CSVColumnType;
        userCustomizedTypes = true;
        runPreview();
      });
      th.appendChild(sel);
      typeRow.appendChild(th);
    }
    thead.appendChild(typeRow);
    table.appendChild(thead);

    const tbody = document.createElement("tbody");
    res.rows.forEach((row, ri) => {
      const tr = document.createElement("tr");
      if (headerCheck.checked && ri === 0) tr.className = "og-csv-hdr-row";
      for (let c = 0; c < res.numCols; c++) {
        const td = document.createElement("td");
        const ct = colTypes[c] ?? "auto";
        if (ct === "skip") {
          td.className = "og-csv-col-skip";
          td.textContent = "—";
        } else {
          td.textContent = row[c] ?? "";
        }
        tr.appendChild(td);
      }
      tbody.appendChild(tr);
    });
    table.appendChild(tbody);
    tableWrap.appendChild(table);
  };

  let previewSeq = 0;
  const runPreview = (): void => {
    if (!backdrop.isConnected) return;
    if (!currentPath) {
      metaLine.className = "og-forecast-meta";
      metaLine.textContent = "Выберите CSV-файл для предпросмотра.";
      tableWrap.innerHTML = "";
      return;
    }
    const seq = ++previewSeq;
    api
      .preview(readOptions())
      .then((res) => {
        if (seq !== previewSeq || !backdrop.isConnected) return;
        if (!userCustomizedTypes || colTypes.length !== res.numCols) {
          colTypes = [...res.suggestedTypes];
        }
        metaLine.className = "og-forecast-meta";
        const textCols = colTypes.filter((t) => t === "text").length;
        const textHint = textCols > 0 ? ` · текст (ведущие нули сохранены): ${String(textCols)}` : "";
        metaLine.textContent =
          `Кодировка: ${res.detectedEncoding} · разделитель: ${delimLabel(res.detectedDelimiter)} · ` +
          `строк: ${String(res.totalRows)} · столбцов: ${String(res.numCols)}${textHint}`;
        renderTable(res);
      })
      .catch((err: unknown) => {
        if (seq !== previewSeq || !backdrop.isConnected) return;
        tableWrap.innerHTML = "";
        metaLine.className = "og-forecast-meta og-forecast-error";
        metaLine.textContent = String(err instanceof Error ? err.message : err);
      });
  };

  for (const el of [encSel, delimSel, decSel, headerCheck]) {
    el.addEventListener("change", () => {
      if (el === delimSel) userCustomizedTypes = false;
      runPreview();
    });
  }
  skipIn.addEventListener("input", () => {
    userCustomizedTypes = false;
    runPreview();
  });

  const importBtn = button("Импортировать", "og-btn og-btn-primary", () => {
    if (!currentPath) {
      pickBtn.focus();
      return;
    }
    importBtn.disabled = true;
    api
      .importFile(readOptions())
      .then(() => {
        close();
      })
      .catch((err: unknown) => {
        importBtn.disabled = false;
        api.onError(String(err instanceof Error ? err.message : err));
      });
  });

  footer.append(button("Отмена", "og-btn", close), importBtn);
  runPreview();
}
