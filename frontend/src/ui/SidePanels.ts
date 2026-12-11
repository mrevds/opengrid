import type { BackendAPI } from "../bridge/api";
import type { CFRule, MutationResponse, SheetTab } from "../bridge/types";
import type { CellRange } from "../grid/coords";

export type SidePanelKind = "pivot" | "cf" | "validation" | "names" | "sql" | "macro" | "tools" | "etl" | "errors" | "watch";

export interface SidePanelHostCallbacks {
  getActiveSheetId(): string;
  getSheets(): SheetTab[];
  isIterativeCalc(): boolean;
  getSelection(): CellRange;
  jumpToCell(r: number, c: number): void;
  switchSheetAndJump(sheetId: string, r: number, c: number): void;
  onMutation(resp: MutationResponse): void;
  onMetaAndReload(): void;
  onPrintWithOptions(opts: { landscape: boolean; fitToPageWidth: boolean; showGridlines: boolean; repeatHeaderRow: boolean }): void;
  onError(msg: string): void;
  onInfo(msg: string): void;
}

export class SidePanels {
  private readonly drawer: HTMLElement;
  private readonly titleEl: HTMLSpanElement;
  private readonly bodyEl: HTMLDivElement;
  private readonly api: BackendAPI;
  private readonly cb: SidePanelHostCallbacks;
  private current: SidePanelKind | null = null;
  private readonly ignoredIssues = new Set<string>();

  constructor(parent: HTMLElement, api: BackendAPI, cb: SidePanelHostCallbacks) {
    this.api = api;
    this.cb = cb;

    this.drawer = document.createElement("aside");
    this.drawer.className = "og-side-drawer";
    this.drawer.style.display = "none";

    const header = document.createElement("div");
    header.className = "og-drawer-header";
    this.titleEl = document.createElement("span");
    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.className = "og-btn og-btn-sm";
    closeBtn.textContent = "✕";
    closeBtn.addEventListener("click", () => { this.close(); });
    header.append(this.titleEl, closeBtn);

    this.bodyEl = document.createElement("div");
    this.bodyEl.className = "og-drawer-body";
    this.drawer.append(header, this.bodyEl);
    parent.appendChild(this.drawer);
  }

  open(kind: SidePanelKind): void {
    if (this.current === kind && this.drawer.style.display !== "none") {
      this.close();
      return;
    }
    this.current = kind;
    this.drawer.style.display = "flex";
    this.bodyEl.innerHTML = "";

    switch (kind) {
      case "pivot":
        this.titleEl.textContent = "Конструктор сводной таблицы";
        void this.renderPivot();
        break;
      case "cf":
        this.titleEl.textContent = "Условное форматирование";
        void this.renderCF();
        break;
      case "validation":
        this.titleEl.textContent = "Проверка данных";
        this.renderValidation();
        break;
      case "names":
        this.titleEl.textContent = "Диспетчер имён";
        void this.renderNames();
        break;
      case "sql":
        this.titleEl.textContent = "SQL-консоль по листам";
        this.renderSQL();
        break;
      case "macro":
        this.titleEl.textContent = "Консоль макросов";
        this.renderMacro();
        break;
      case "tools":
        this.titleEl.textContent = "Анализ данных и печать";
        this.renderOfficeTools();
        break;
      case "etl":
        this.titleEl.textContent = "ETL, сравнение и защита";
        this.renderETLAndDiff();
        break;
      case "errors":
        this.titleEl.textContent = "Проверка ошибок";
        void this.renderErrorCheck();
        break;
      case "watch":
        this.titleEl.textContent = "Окно контрольного значения";
        void this.renderWatchWindow();
        break;
    }
  }

  refreshIfOpen(): void {
    if (this.drawer.style.display === "none") return;
    if (this.current === "watch") void this.renderWatchWindow();
    else if (this.current === "errors") void this.renderErrorCheck();
  }

  close(): void {
    this.current = null;
    this.drawer.style.display = "none";
  }

  private async renderPivot(): Promise<void> {
    let sel = this.cb.getSelection();
    if (sel.r1 === sel.r2 && sel.c1 === sel.c2) {
      const reg = await this.api.GetCurrentRegion(this.cb.getActiveSheetId(), sel.r1, sel.c1);
      if (reg.r2 > reg.r1 || reg.c2 > reg.c1) {
        sel = { r1: reg.r1, c1: reg.c1, r2: reg.r2, c2: reg.c2 };
      }
    }
    const rawHeaders = await this.api.GetRangeHeaders(this.cb.getActiveSheetId(), sel.r1, sel.c1, sel.r2, sel.c2);
    const headers = Array.isArray(rawHeaders) && rawHeaders.length > 0 ? rawHeaders : ["Столбец A"];
    const recs = await this.api
      .RecommendPivots(this.cb.getActiveSheetId(), sel.r1, sel.c1, sel.r2, sel.c2)
      .catch(() => []);
    const firstRec = Array.isArray(recs) && recs.length > 0 ? recs[0] : undefined;
    const defRowIdx = firstRec && firstRec.rowFieldCol >= 0 && firstRec.rowFieldCol < headers.length ? firstRec.rowFieldCol : 0;
    const defColIdx = firstRec && firstRec.colFieldCol >= -1 && firstRec.colFieldCol < headers.length ? firstRec.colFieldCol : -1;
    const defValIdx = firstRec && firstRec.valueFieldCol >= 0 && firstRec.valueFieldCol < headers.length ? firstRec.valueFieldCol : headers.length - 1;

    const mkColSelect = (label: string, includeNone: boolean, defaultIdx: number): { wrap: HTMLDivElement; sel: HTMLSelectElement } => {
      const wrap = document.createElement("div");
      const lbl = document.createElement("label");
      lbl.className = "og-field-label";
      lbl.textContent = label;
      const selEl = document.createElement("select");
      selEl.className = "og-select";
      if (includeNone) {
        const noneOpt = document.createElement("option");
        noneOpt.value = "-1";
        noneOpt.textContent = "— Нет —";
        if (defaultIdx === -1) noneOpt.selected = true;
        selEl.appendChild(noneOpt);
      }
      headers.forEach((h, i) => {
        const o = document.createElement("option");
        o.value = String(i);
        o.textContent = `${h} (${String(i + 1)})`;
        if (i === defaultIdx) o.selected = true;
        selEl.appendChild(o);
      });
      wrap.append(lbl, selEl);
      return { wrap, sel: selEl };
    };

    const rowCol = mkColSelect("Строки (основная группа):", false, defRowIdx);
    const subRowCol = mkColSelect("Подстроки (добавляет подытоги):", true, -1);
    const colCol = mkColSelect("Столбцы (разбивка):", true, defColIdx);
    const valCol = mkColSelect("Значения (агрегация):", false, defValIdx);
    const filtCol = mkColSelect("Фильтр отчёта (поле):", true, -1);

    const filtVal = document.createElement("input");
    filtVal.className = "og-input";
    filtVal.placeholder = "Значение фильтра (например: Онлайн)";

    const aggLabel = document.createElement("label");
    aggLabel.className = "og-field-label";
    aggLabel.textContent = "Операция:";
    const aggSel = document.createElement("select");
    aggSel.className = "og-select";
    const aggOpts: Array<[string, string]> = [
      ["SUM", "Сумма (SUM)"],
      ["COUNT", "Количество (COUNT)"],
      ["AVERAGE", "Среднее (AVERAGE)"],
      ["MIN", "Минимум (MIN)"],
      ["MAX", "Максимум (MAX)"]
    ];
    for (const [v, l] of aggOpts) {
      const o = document.createElement("option");
      o.value = v;
      o.textContent = l;
      aggSel.appendChild(o);
    }

    const showLabel = document.createElement("label");
    showLabel.className = "og-field-label";
    showLabel.textContent = "Дополнительные вычисления:";
    const showSel = document.createElement("select");
    showSel.className = "og-select";
    const showOpts: Array<[string, string]> = [
      ["", "Обычные значения"],
      ["pct_grand", "% от общей суммы"],
      ["pct_row", "% от суммы по строке"],
      ["pct_col", "% от суммы по столбцу"]
    ];
    for (const [val, lbl] of showOpts) {
      const o = document.createElement("option");
      o.value = val;
      o.textContent = lbl;
      showSel.appendChild(o);
    }

    const dgLabel = document.createElement("label");
    dgLabel.className = "og-field-label";
    dgLabel.textContent = "Группировка дат (в строках):";
    const dgSel = document.createElement("select");
    dgSel.className = "og-select";
    const dgOpts: Array<[string, string]> = [
      ["", "Без группировки"],
      ["year", "По годам (ГГГГ)"],
      ["quarter", "По кварталам (ГГГГ-Q1)"],
      ["month", "По месяцам (ГГГГ-ММ)"]
    ];
    for (const [val, lbl] of dgOpts) {
      const o = document.createElement("option");
      o.value = val;
      o.textContent = lbl;
      dgSel.appendChild(o);
    }

    const runBtn = this.primaryBtn("Создать сводную таблицу", () => {
      const cur = this.cb.getSelection();
      const s = cur.r1 === cur.r2 && cur.c1 === cur.c2 ? sel : cur;
      void this.api
        .CreatePivot({
          sourceSheetId: this.cb.getActiveSheetId(),
          r1: s.r1,
          c1: s.c1,
          r2: s.r2,
          c2: s.c2,
          rowFieldCol: Number(rowCol.sel.value),
          subRowFieldCol: Number(subRowCol.sel.value),
          colFieldCol: Number(colCol.sel.value),
          valueFieldCol: Number(valCol.sel.value),
          filterFieldCol: Number(filtCol.sel.value),
          filterValue: filtVal.value,
          agg: aggSel.value,
          showAs: showSel.value,
          dateGroup: dgSel.value
        })
        .then((r) => { this.cb.onMutation(r); })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    this.bodyEl.append(
      rowCol.wrap,
      subRowCol.wrap,
      colCol.wrap,
      valCol.wrap,
      filtCol.wrap,
      filtVal,
      aggLabel,
      aggSel,
      showLabel,
      showSel,
      dgLabel,
      dgSel,
      runBtn
    );
  }

  private async renderCF(): Promise<void> {
    const kindSel = document.createElement("select");
    kindSel.className = "og-select";
    const opts: Array<[CFRule["kind"], string]> = [
      ["color_scale", "Цветовая шкала (Красный → Жёлтый → Зелёный)"],
      ["data_bar", "Гистограмма внутри ячеек (Data Bars)"],
      ["icon_set", "Набор значков (Стрелки ↑ / → / ↓)"],
      ["formula", "По пользовательской формуле (=A1>100)"],
      ["duplicates", "Повторяющиеся значения"],
      ["greater", "Больше чем..."],
      ["less", "Меньше чем..."]
    ];
    for (const [val, lbl] of opts) {
      const o = document.createElement("option");
      o.value = val;
      o.textContent = lbl;
      kindSel.appendChild(o);
    }

    const thresh = this.numField("Порог (для Больше / Меньше):", 100);
    const formulaIn = document.createElement("input");
    formulaIn.className = "og-input";
    formulaIn.placeholder = "Формула правила, напр. =B2>1000";

    const listTitle = document.createElement("div");
    listTitle.className = "og-section-title";
    listTitle.textContent = "Активные правила на листе";
    const rulesList = document.createElement("div");
    rulesList.className = "og-name-list";

    const reloadRules = async (): Promise<void> => {
      const rules = await this.api.ListCFRules(this.cb.getActiveSheetId());
      rulesList.innerHTML = "";
      if (!Array.isArray(rules) || rules.length === 0) {
        rulesList.textContent = "Нет активных правил.";
        return;
      }
      for (const r of rules) {
        const row = document.createElement("div");
        row.className = "og-name-row";
        const span = document.createElement("span");
        span.textContent = `${r.kind}${r.text ? ` (${r.text})` : ""}`;
        const del = document.createElement("button");
        del.type = "button";
        del.className = "og-btn og-btn-sm";
        del.textContent = "✕";
        del.title = "Удалить правило";
        del.addEventListener("click", () => {
          if (!r.id) return;
          void this.api.RemoveCFRule(this.cb.getActiveSheetId(), r.id).then((m) => {
            this.cb.onMutation(m);
            void reloadRules();
          });
        });
        row.append(span, del);
        rulesList.appendChild(row);
      }
    };

    const addBtn = this.primaryBtn("Применить правило к выделению", () => {
      const s = this.cb.getSelection();
      const k = kindSel.value as CFRule["kind"];
      void this.api
        .AddCFRule(this.cb.getActiveSheetId(), {
          range: { start: { r: s.r1, c: s.c1 }, end: { r: s.r2, c: s.c2 } },
          kind: k,
          val1: Number(thresh.input.value),
          text: formulaIn.value,
          bgColor: "#DCFCE7",
          textColor: "#166534",
          barColor: "#217346"
        })
        .then((r) => {
          this.cb.onMutation(r);
          void reloadRules();
        });
    });

    const clearBtn = document.createElement("button");
    clearBtn.type = "button";
    clearBtn.className = "og-btn";
    clearBtn.textContent = "Удалить все правила на листе";
    clearBtn.addEventListener("click", () => {
      void this.api.ClearCFRules(this.cb.getActiveSheetId()).then((r) => {
        this.cb.onMutation(r);
        void reloadRules();
      });
    });

    this.bodyEl.append(kindSel, thresh.wrap, formulaIn, addBtn, clearBtn, listTitle, rulesList);
    await reloadRules();
  }

  private renderValidation(): void {
    const listInput = document.createElement("input");
    listInput.className = "og-input";
    listInput.placeholder = "Элементы списка через запятую";
    listInput.value = "Черновик, На проверке, Утверждено";

    const strictLabel = document.createElement("label");
    strictLabel.className = "og-fp-item";
    const strictCb = document.createElement("input");
    strictCb.type = "checkbox";
    strictCb.checked = true;
    strictLabel.append(strictCb, document.createTextNode(" Запретить ввод значений вне списка"));

    const applyBtn = this.primaryBtn("Применить выпадающий список", () => {
      const s = this.cb.getSelection();
      const items = listInput.value
        .split(",")
        .map((x) => x.trim())
        .filter((x) => x.length > 0);
      void this.api
        .AddValidationRule(this.cb.getActiveSheetId(), {
          range: { start: { r: s.r1, c: s.c1 }, end: { r: s.r2, c: s.c2 } },
          kind: "list",
          options: items,
          allowBlank: true,
          strict: strictCb.checked
        })
        .then((r) => { this.cb.onMutation(r); });
    });

    this.bodyEl.append(listInput, strictLabel, applyBtn);
  }

  private async renderNames(): Promise<void> {
    const nameIn = document.createElement("input");
    nameIn.className = "og-input";
    nameIn.placeholder = "Имя (например: СтавкаНДС)";
    const refIn = document.createElement("input");
    refIn.className = "og-input";
    refIn.placeholder = "Значение или ссылка (напр. 0.2 или Sheet1!$A$1:$A$10)";

    const listEl = document.createElement("div");
    listEl.className = "og-name-list";

    const reload = async (): Promise<void> => {
      const names = await this.api.ListNames();
      listEl.innerHTML = "";
      for (const n of Array.isArray(names) ? names : []) {
        const row = document.createElement("div");
        row.className = "og-name-row";
        const span = document.createElement("span");
        span.textContent = `${n.name} = ${n.refersTo}`;
        const del = document.createElement("button");
        del.type = "button";
        del.className = "og-btn og-btn-sm";
        del.textContent = "✕";
        del.addEventListener("click", () => {
          void this.api.DeleteName(n.name).then((r) => {
            this.cb.onMutation(r);
            void reload();
          });
        });
        row.append(span, del);
        listEl.appendChild(row);
      }
    };

    const addBtn = this.primaryBtn("Добавить / обновить имя", () => {
      void this.api
        .DefineName(nameIn.value, refIn.value)
        .then((r) => {
          nameIn.value = "";
          refIn.value = "";
          this.cb.onMutation(r);
          void reload();
        })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    this.bodyEl.append(nameIn, refIn, addBtn, listEl);
    await reload();
  }

  private renderSQL(): void {
    const ta = document.createElement("textarea");
    ta.className = "og-textarea";
    ta.rows = 6;
    ta.value = "SELECT * FROM Sheet1 LIMIT 20";

    const out = document.createElement("pre");
    out.className = "og-output-pre";

    const runBtn = this.primaryBtn("Выполнить SQL", () => {
      void this.api
        .RunSQL(ta.value, false)
        .then((res) => {
          out.textContent = [res.columns.join(" | "), ...res.rows.map((r) => r.join(" | "))].join("\n");
        })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    const matBtn = document.createElement("button");
    matBtn.type = "button";
    matBtn.className = "og-btn";
    matBtn.textContent = "Выгрузить результат на новый лист";
    matBtn.addEventListener("click", () => {
      void this.api
        .RunSQL(ta.value, true)
        .then((res) => {
          this.cb.onMutation({ meta: res.meta, revision: 0, fullViewport: true });
        })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    this.bodyEl.append(ta, runBtn, matBtn, out);
  }

  private renderMacro(): void {
    const ta = document.createElement("textarea");
    ta.className = "og-textarea";
    ta.rows = 8;
    ta.value = [
      "// Безопасный макрос (отменяется одним Cmd/Ctrl+Z)",
      "SET A1 Итог",
      "SET B1 =SUM(B2:B10)",
      "BOLD A1:B1",
      "FILL A1:B1 #DCFCE7",
      "LOG Форматирование применено"
    ].join("\n");

    const out = document.createElement("pre");
    out.className = "og-output-pre";

    const runBtn = this.primaryBtn("Запустить макрос", () => {
      void this.api
        .RunMacro(this.cb.getActiveSheetId(), ta.value)
        .then((res) => {
          out.textContent = `Выполнено команд: ${String(res.commandsApplied)}\n${res.logs.join("\n")}`;
          this.cb.onMutation({ meta: res.meta, revision: 0, fullViewport: true });
        })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    this.bodyEl.append(ta, runBtn, out);
  }

  private renderOfficeTools(): void {
    const sid = (): string => this.cb.getActiveSheetId();

    const gsTitle = document.createElement("div");
    gsTitle.className = "og-section-title";
    gsTitle.textContent = "Подбор параметра (Goal Seek)";
    const gsTarget = document.createElement("input");
    gsTarget.className = "og-input";
    gsTarget.placeholder = "Установить в ячейке (напр. B3)";
    gsTarget.value = "B3";
    const gsGoal = document.createElement("input");
    gsGoal.type = "number";
    gsGoal.className = "og-input";
    gsGoal.placeholder = "Значение (напр. 10000)";
    gsGoal.value = "10000";
    const gsChange = document.createElement("input");
    gsChange.className = "og-input";
    gsChange.placeholder = "Изменяя значение ячейки (напр. B1)";
    gsChange.value = "B1";
    const gsBtn = this.primaryBtn("Подобрать значение", () => {
      void this.api
        .GoalSeek(sid(), gsTarget.value, gsChange.value, Number(gsGoal.value))
        .then((res) => {
          this.cb.onMetaAndReload();
          this.cb.onInfo(
            res.converged
              ? `Найдено: ${gsChange.value} = ${res.foundValue.toFixed(4)} (${String(res.iterations)} итер.)`
              : `Приближение: ${res.foundValue.toFixed(4)}`
          );
        })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    const dataTitle = document.createElement("div");
    dataTitle.className = "og-section-title";
    dataTitle.textContent = "Очистка и разбиение текста";
    const dupHasHdrLabel = document.createElement("label");
    dupHasHdrLabel.className = "og-fp-item";
    const dupHasHdrCb = document.createElement("input");
    dupHasHdrCb.type = "checkbox";
    dupHasHdrCb.checked = true;
    dupHasHdrLabel.append(dupHasHdrCb, document.createTextNode(" Первая строка — заголовки"));

    const dupFuzzyLabel = document.createElement("label");
    dupFuzzyLabel.className = "og-fp-item";
    const dupFuzzyCb = document.createElement("input");
    dupFuzzyCb.type = "checkbox";
    dupFuzzyCb.checked = false;
    dupFuzzyLabel.append(dupFuzzyCb, document.createTextNode(" Нечёткое совпадение (ООО, кавычки, опечатки)"));
    const dupThreshField = this.numField("Порог совпадения, %:", 85);
    dupThreshField.input.min = "50";
    dupThreshField.input.max = "100";
    dupThreshField.input.disabled = true;
    dupFuzzyCb.addEventListener("change", () => {
      dupThreshField.input.disabled = !dupFuzzyCb.checked;
    });

    const dupBtn = document.createElement("button");
    dupBtn.type = "button";
    dupBtn.className = "og-btn";
    dupBtn.textContent = "Удалить дубликаты в выделении";
    dupBtn.addEventListener("click", () => {
      const s = this.cb.getSelection();
      if (dupFuzzyCb.checked) {
        const pct = Number.parseFloat(dupThreshField.input.value);
        const threshold = Number.isFinite(pct) ? pct / 100 : 0.85;
        void this.api
          .RemoveDuplicatesFuzzy(sid(), {
            r1: s.r1,
            c1: s.c1,
            r2: s.r2,
            c2: s.c2,
            hasHeader: dupHasHdrCb.checked,
            threshold,
            normalizeOrg: true
          })
          .then((res) => {
            this.cb.onMutation(res.mutation);
            this.cb.onInfo(`Нечётких дубликатов удалено: ${String(res.removed)}`);
          })
          .catch((e: unknown) => { this.cb.onError(String(e)); });
        return;
      }
      void this.api
        .RemoveDuplicates(sid(), s.r1, s.c1, s.r2, s.c2, dupHasHdrCb.checked)
        .then((removed) => {
          this.cb.onMetaAndReload();
          this.cb.onInfo(`Удалено дубликатов: ${String(removed)}`);
        })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    const delimIn = document.createElement("input");
    delimIn.className = "og-input";
    delimIn.placeholder = "Разделитель (, ; | или пробел)";
    delimIn.value = ",";
    const ttcBtn = document.createElement("button");
    ttcBtn.type = "button";
    ttcBtn.className = "og-btn";
    ttcBtn.textContent = "Текст по столбцам";
    ttcBtn.addEventListener("click", () => {
      const s = this.cb.getSelection();
      void this.api
        .TextToColumns(sid(), s.r1, s.c1, s.r2, s.c2, delimIn.value || ",")
        .then((rows) => {
          this.cb.onMetaAndReload();
          this.cb.onInfo(`Разбито строк: ${String(rows)}`);
        })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    const prTitle = document.createElement("div");
    prTitle.className = "og-section-title";
    prTitle.textContent = "Параметры печати и PDF";
    const mkCb = (label: string, checked: boolean): { el: HTMLLabelElement; cb: HTMLInputElement } => {
      const el = document.createElement("label");
      el.className = "og-fp-item";
      const cb = document.createElement("input");
      cb.type = "checkbox";
      cb.checked = checked;
      el.append(cb, document.createTextNode(` ${label}`));
      return { el, cb };
    };
    const pLand = mkCb("Альбомная ориентация", true);
    const pFit = mkCb("Вписать все столбцы на 1 страницу", true);
    const pGrid = mkCb("Печатать сетку", true);
    const pHdr = mkCb("Повторять верхнюю строку заголовка", true);
    const pBtn = this.primaryBtn("Печать / Сохранить PDF", () => {
      this.cb.onPrintWithOptions({
        landscape: pLand.cb.checked,
        fitToPageWidth: pFit.cb.checked,
        showGridlines: pGrid.cb.checked,
        repeatHeaderRow: pHdr.cb.checked
      });
    });

    this.bodyEl.append(
      gsTitle, gsTarget, gsGoal, gsChange, gsBtn,
      dataTitle, dupHasHdrLabel, dupFuzzyLabel, dupThreshField.wrap, dupBtn, delimIn, ttcBtn,
      prTitle, pLand.el, pFit.el, pGrid.el, pHdr.el, pBtn
    );
  }

  private renderETLAndDiff(): void {
    const sid = (): string => this.cb.getActiveSheetId();
    const sheets = this.cb.getSheets();

    const upTitle = document.createElement("div");
    upTitle.className = "og-section-title";
    upTitle.textContent = "Отмена свёртывания (Unpivot)";
    const idColsField = this.numField("Ключевые столбцы слева:", 1);
    const unpivotBtn = this.primaryBtn("Unpivot выделения → Новый лист", () => {
      const s = this.cb.getSelection();
      void this.api
        .UnpivotToNewSheet(sid(), s.r1, s.c1, s.r2, s.c2, Number(idColsField.input.value))
        .then((r) => { this.cb.onMutation(r); })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    const joinTitle = document.createElement("div");
    joinTitle.className = "og-section-title";
    joinTitle.textContent = "Объединить два листа (JOIN)";
    const rightSheetSel = document.createElement("select");
    rightSheetSel.className = "og-select";
    for (const sh of sheets) {
      const o = document.createElement("option");
      o.value = sh.id;
      o.textContent = sh.name;
      if (sh.id !== sid()) o.selected = true;
      rightSheetSel.appendChild(o);
    }
    const leftKeyIn = document.createElement("input");
    leftKeyIn.className = "og-input";
    leftKeyIn.placeholder = "Ключевой столбец текущего листа";
    const rightKeyIn = document.createElement("input");
    rightKeyIn.className = "og-input";
    rightKeyIn.placeholder = "Ключевой столбец второго листа";
    const joinTypeSel = document.createElement("select");
    joinTypeSel.className = "og-select";
    for (const [jt, lbl] of [["inner", "Внутреннее (INNER JOIN)"], ["left", "Левое (LEFT JOIN)"]] as Array<[string, string]>) {
      const o = document.createElement("option");
      o.value = jt;
      o.textContent = lbl;
      joinTypeSel.appendChild(o);
    }
    const joinFuzzyLabel = document.createElement("label");
    joinFuzzyLabel.className = "og-fp-item";
    const joinFuzzyCb = document.createElement("input");
    joinFuzzyCb.type = "checkbox";
    joinFuzzyCb.checked = false;
    joinFuzzyLabel.append(joinFuzzyCb, document.createTextNode(" Нечёткое совпадение (ООО, кавычки, опечатки)"));
    const joinThreshField = this.numField("Порог совпадения, %:", 85);
    joinThreshField.input.min = "50";
    joinThreshField.input.max = "100";
    joinThreshField.input.disabled = true;
    joinFuzzyCb.addEventListener("change", () => {
      joinThreshField.input.disabled = !joinFuzzyCb.checked;
    });

    const joinBtn = this.primaryBtn("Объединить → Новый лист", () => {
      if (joinFuzzyCb.checked) {
        const pct = Number.parseFloat(joinThreshField.input.value);
        const threshold = Number.isFinite(pct) ? pct / 100 : 0.85;
        void this.api
          .JoinSheetsFuzzyToNew(sid(), {
            rightSheetId: rightSheetSel.value,
            leftKey: leftKeyIn.value,
            rightKey: rightKeyIn.value,
            joinType: joinTypeSel.value,
            threshold,
            normalizeOrg: true
          })
          .then((r) => { this.cb.onMutation(r); })
          .catch((e: unknown) => { this.cb.onError(String(e)); });
        return;
      }
      void this.api
        .JoinSheetsToNew(sid(), rightSheetSel.value, leftKeyIn.value, rightKeyIn.value, joinTypeSel.value)
        .then((r) => { this.cb.onMutation(r); })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    const diffTitle = document.createElement("div");
    diffTitle.className = "og-section-title";
    diffTitle.textContent = "Сравнение двух листов (Diff)";
    const diffSheetSel = document.createElement("select");
    diffSheetSel.className = "og-select";
    for (const sh of sheets) {
      const o = document.createElement("option");
      o.value = sh.id;
      o.textContent = sh.name;
      if (sh.id !== sid()) o.selected = true;
      diffSheetSel.appendChild(o);
    }
    const diffList = document.createElement("div");
    diffList.className = "og-name-list";
    const diffBtn = document.createElement("button");
    diffBtn.type = "button";
    diffBtn.className = "og-btn";
    diffBtn.textContent = "Найти различия";
    diffBtn.addEventListener("click", () => {
      void this.api
        .DiffWithSheet(sid(), diffSheetSel.value)
        .then((diffs) => {
          diffList.innerHTML = "";
          if (!Array.isArray(diffs) || diffs.length === 0) {
            diffList.textContent = "Листы полностью идентичны.";
            return;
          }
          for (const d of diffs.slice(0, 80)) {
            const row = document.createElement("div");
            row.className = "og-name-row og-diff-row";
            row.title = "Нажмите для перехода к ячейке";
            row.textContent = `${d.addr}: «${d.leftVal}» → «${d.rightVal}»`;
            row.addEventListener("click", () => { this.cb.jumpToCell(d.r, d.c); });
            diffList.appendChild(row);
          }
          this.cb.onInfo(`Найдено отличий: ${String(diffs.length)}`);
        })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    const advTitle = document.createElement("div");
    advTitle.className = "og-section-title";
    advTitle.textContent = "Итеративные вычисления";
    const iterLabel = document.createElement("label");
    iterLabel.className = "og-fp-item";
    const iterCb = document.createElement("input");
    iterCb.type = "checkbox";
    iterCb.checked = this.cb.isIterativeCalc();
    iterLabel.append(iterCb, document.createTextNode(" Разрешить круговые ссылки (100 итер.)"));
    iterCb.addEventListener("change", () => {
      void this.api.SetIterativeCalc(iterCb.checked, 100, 0.00001).then((r) => {
        this.cb.onMutation(r);
        this.cb.onInfo(iterCb.checked ? "Итеративные вычисления включены." : "Итеративные вычисления выключены.");
      });
    });

    const secTitle = document.createElement("div");
    secTitle.className = "og-section-title";
    secTitle.textContent = "Зашифрованный файл .xlsx";
    const pwdIn = document.createElement("input");
    pwdIn.type = "password";
    pwdIn.className = "og-input";
    pwdIn.placeholder = "Пароль книги...";
    const saveEncBtn = document.createElement("button");
    saveEncBtn.type = "button";
    saveEncBtn.className = "og-btn";
    saveEncBtn.textContent = "Сохранить с паролем...";
    saveEncBtn.addEventListener("click", () => {
      void this.api
        .SaveEncryptedDialog(pwdIn.value)
        .then((r) => {
          this.cb.onMutation(r);
          this.cb.onInfo("Книга сохранена с паролем.");
        })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });
    const openEncBtn = document.createElement("button");
    openEncBtn.type = "button";
    openEncBtn.className = "og-btn";
    openEncBtn.textContent = "Открыть с паролем...";
    openEncBtn.addEventListener("click", () => {
      void this.api
        .OpenEncryptedDialog(pwdIn.value)
        .then((r) => { this.cb.onMutation(r); })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    this.bodyEl.append(
      upTitle, idColsField.wrap, unpivotBtn,
      joinTitle, rightSheetSel, leftKeyIn, rightKeyIn, joinTypeSel, joinFuzzyLabel, joinThreshField.wrap, joinBtn,
      diffTitle, diffSheetSel, diffBtn, diffList,
      advTitle, iterLabel,
      secTitle, pwdIn, saveEncBtn, openEncBtn
    );
  }

  private async renderErrorCheck(): Promise<void> {
    this.bodyEl.innerHTML = "";
    const sid = this.cb.getActiveSheetId();
    const topBar = document.createElement("div");
    topBar.className = "og-drawer-actions";
    const refreshBtn = this.primaryBtn("Проверить лист", () => { void this.renderErrorCheck(); });
    const resetIgnored = document.createElement("button");
    resetIgnored.type = "button";
    resetIgnored.className = "og-btn og-btn-sm";
    resetIgnored.textContent = "Показать пропущенные";
    resetIgnored.addEventListener("click", () => {
      this.ignoredIssues.clear();
      void this.renderErrorCheck();
    });
    topBar.append(refreshBtn, resetIgnored);
    this.bodyEl.appendChild(topBar);

    const issues = await this.api.CheckSheetErrors(sid).catch((e: unknown) => {
      this.cb.onError(String(e));
      return [];
    });
    const visible = issues.filter((is) => !this.ignoredIssues.has(`${is.sheetId}:${is.addr}:${is.kind}`));
    if (visible.length === 0) {
      const ok = document.createElement("div");
      ok.className = "og-muted";
      ok.textContent = "Ошибок и замечаний на текущем листе не найдено.";
      this.bodyEl.appendChild(ok);
      return;
    }

    const list = document.createElement("div");
    list.className = "og-issue-list";
    for (const is of visible) {
      const card = document.createElement("div");
      card.className = `og-issue-card og-issue-${is.kind}`;

      const head = document.createElement("div");
      head.className = "og-issue-head";
      const addrBtn = document.createElement("button");
      addrBtn.type = "button";
      addrBtn.className = "og-link-btn";
      addrBtn.textContent = is.addr;
      addrBtn.addEventListener("click", () => { this.cb.jumpToCell(is.row, is.col); });
      const title = document.createElement("strong");
      title.textContent = is.title;
      head.append(addrBtn, title);

      const desc = document.createElement("div");
      desc.className = "og-issue-detail";
      desc.textContent = is.detail;

      const actions = document.createElement("div");
      actions.className = "og-issue-actions";
      if (is.kind === "number_as_text") {
        const convBtn = document.createElement("button");
        convBtn.type = "button";
        convBtn.className = "og-btn og-btn-sm og-btn-primary";
        convBtn.textContent = "Преобразовать в число";
        convBtn.addEventListener("click", () => {
          void this.api
            .ConvertTextToNumber(is.sheetId, is.row, is.col)
            .then((r) => {
              this.cb.onMutation(r);
              this.cb.onInfo(`Ячейка ${is.addr} преобразована в число.`);
            })
            .catch((e: unknown) => { this.cb.onError(String(e)); });
        });
        actions.appendChild(convBtn);
      }
      const skipBtn = document.createElement("button");
      skipBtn.type = "button";
      skipBtn.className = "og-btn og-btn-sm";
      skipBtn.textContent = "Пропустить";
      skipBtn.addEventListener("click", () => {
        this.ignoredIssues.add(`${is.sheetId}:${is.addr}:${is.kind}`);
        void this.renderErrorCheck();
      });
      actions.appendChild(skipBtn);

      card.append(head, desc);
      if (is.formula) {
        const fEl = document.createElement("code");
        fEl.className = "og-issue-formula";
        fEl.textContent = is.formula;
        card.appendChild(fEl);
      }
      card.appendChild(actions);
      list.appendChild(card);
    }
    this.bodyEl.appendChild(list);
  }

  private async renderWatchWindow(): Promise<void> {
    this.bodyEl.innerHTML = "";
    const addBtn = this.primaryBtn("+ Добавить текущую ячейку", () => {
      const sel = this.cb.getSelection();
      void this.api
        .AddWatch(this.cb.getActiveSheetId(), sel.r1, sel.c1)
        .then(() => { void this.renderWatchWindow(); })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });
    this.bodyEl.appendChild(addBtn);

    const items = await this.api.ListWatches().catch(() => []);
    if (!Array.isArray(items) || items.length === 0) {
      const empty = document.createElement("div");
      empty.className = "og-muted";
      empty.textContent = "Добавьте ячейки, чтобы отслеживать их значения при редактировании других листов.";
      this.bodyEl.appendChild(empty);
      return;
    }

    const list = document.createElement("div");
    list.className = "og-watch-list";
    for (const w of items) {
      const row = document.createElement("div");
      row.className = "og-watch-item";

      const top = document.createElement("div");
      top.className = "og-watch-top";
      const nav = document.createElement("button");
      nav.type = "button";
      nav.className = "og-link-btn";
      nav.textContent = `${w.sheetName}!${w.addr}${w.name ? ` (${w.name})` : ""}`;
      nav.addEventListener("click", () => { this.cb.switchSheetAndJump(w.sheetId, w.row, w.col); });

      const del = document.createElement("button");
      del.type = "button";
      del.className = "og-btn og-btn-sm";
      del.textContent = "✕";
      del.title = "Удалить из наблюдения";
      del.addEventListener("click", () => {
        void this.api.RemoveWatch(w.id).then(() => { void this.renderWatchWindow(); });
      });
      top.append(nav, del);

      const valEl = document.createElement("div");
      valEl.className = "og-watch-val";
      valEl.textContent = w.value || "—";

      row.append(top, valEl);
      if (w.formula) {
        const fEl = document.createElement("code");
        fEl.className = "og-issue-formula";
        fEl.textContent = w.formula;
        row.appendChild(fEl);
      }
      list.appendChild(row);
    }
    this.bodyEl.appendChild(list);
  }

  private numField(labelText: string, initial: number): { wrap: HTMLDivElement; input: HTMLInputElement } {
    const wrap = document.createElement("div");
    const lbl = document.createElement("label");
    lbl.className = "og-field-label";
    lbl.textContent = labelText;
    const input = document.createElement("input");
    input.type = "number";
    input.className = "og-input";
    input.value = String(initial);
    wrap.append(lbl, input);
    return { wrap, input };
  }

  private primaryBtn(label: string, onClick: () => void): HTMLButtonElement {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "og-btn og-btn-primary";
    b.textContent = label;
    b.addEventListener("click", onClick);
    return b;
  }
}
