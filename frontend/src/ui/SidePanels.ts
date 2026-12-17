import type { BackendAPI } from "../bridge/api";
import type {
  BigDataSheetInfo,
  CFRule,
  DBConnectionSpec,
  DBDriver,
  MutationResponse,
  PivotCalcField,
  PivotRequest,
  PivotValueField,
  PowerQuery,
  QueryStep,
  SheetTab,
  TableSpec
} from "../bridge/types";
import type { CellRange } from "../grid/coords";

export type SidePanelKind =
  | "pivot"
  | "queries"
  | "db"
  | "bigdata"
  | "cf"
  | "names"
  | "sql"
  | "macro"
  | "etl"
  | "errors"
  | "watch"
  | "comments";

export interface SidePanelHostCallbacks {
  getActiveSheetId(): string;
  getSheets(): SheetTab[];
  getTables?(): TableSpec[];
  isIterativeCalc(): boolean;
  getSelection(): CellRange;
  jumpToCell(r: number, c: number): void;
  switchSheetAndJump(sheetId: string, r: number, c: number): void;
  onMutation(resp: MutationResponse): void;
  onMetaAndReload(): void;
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
  private pivotSource: CellRange | null = null;
  private pivotPlacement: { sheetId: string; row: number; col: number } | null = null;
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

  open(kind: SidePanelKind, pivotSource?: CellRange, pivotPlacement?: { sheetId: string; row: number; col: number }): void {
    this.pivotSource = pivotSource ?? null;
    this.pivotPlacement = pivotPlacement ?? null;
    if (this.current === kind && this.drawer.style.display !== "none" && !pivotSource) {
      this.close();
      return;
    }
    this.current = kind;
    this.drawer.style.display = "flex";
    this.bodyEl.innerHTML = "";

    switch (kind) {
      case "pivot":
        this.titleEl.textContent = "PivotTable Fields";
        void this.renderPivot();
        break;
      case "queries":
        this.titleEl.textContent = "Power Queries";
        void this.renderQueries();
        break;
      case "db":
        this.titleEl.textContent = "Database Connections";
        void this.renderDBConnections();
        break;
      case "bigdata":
        this.titleEl.textContent = "Big Data (10M+ Rows)";
        void this.renderBigData();
        break;
      case "cf":
        this.titleEl.textContent = "Conditional Formatting Rules Manager";
        void this.renderCF();
        break;
      case "names":
        this.titleEl.textContent = "Name Manager";
        void this.renderNames();
        break;
      case "sql":
        this.titleEl.textContent = "SQL Console";
        this.renderSQL();
        break;
      case "macro":
        this.titleEl.textContent = "Macro Console";
        this.renderMacro();
        break;
      case "etl":
        this.titleEl.textContent = "ETL, Compare & Protect";
        this.renderETLAndDiff();
        break;
      case "errors":
        this.titleEl.textContent = "Error Checking";
        void this.renderErrorCheck();
        break;
      case "watch":
        this.titleEl.textContent = "Watch Window";
        void this.renderWatchWindow();
        break;
      case "comments":
        this.titleEl.textContent = "Threaded Comments";
        void this.renderComments();
        break;
    }
  }

  isOpen(kind?: SidePanelKind): boolean {
    if (this.drawer.style.display === "none") return false;
    return kind !== undefined ? this.current === kind : this.current !== null;
  }

  refreshIfOpen(): void {
    if (this.drawer.style.display === "none") return;
    if (this.current === "watch") void this.renderWatchWindow();
    else if (this.current === "errors") void this.renderErrorCheck();
    else if (this.current === "comments") void this.renderComments();
    else if (this.current === "bigdata") void this.renderBigData();
  }

  close(): void {
    this.current = null;
    this.drawer.style.display = "none";
  }

  private async renderPivot(): Promise<void> {
    const sid = this.cb.getActiveSheetId();
    let sel = this.pivotSource ?? this.cb.getSelection();
    if (!this.pivotSource && sel.r1 === sel.r2 && sel.c1 === sel.c2) {
      const reg = await this.api.GetCurrentRegion(sid, sel.r1, sel.c1);
      if (reg.r2 > reg.r1 || reg.c2 > reg.c1) {
        sel = { r1: reg.r1, c1: reg.c1, r2: reg.r2, c2: reg.c2 };
      }
    }
    const tables = this.cb.getTables?.() ?? [];
    const loadHeadersForRange = async (r1: number, c1: number, r2: number, c2: number): Promise<string[]> => {
      const raw = await this.api.GetRangeHeaders(sid, r1, c1, r2, c2).catch(() => [] as string[]);
      return Array.isArray(raw) && raw.length > 0 ? raw : ["Column A"];
    };

    let headers = await loadHeadersForRange(sel.r1, sel.c1, sel.r2, sel.c2);
    const recs = await this.api
      .RecommendPivots(sid, sel.r1, sel.c1, sel.r2, sel.c2)
      .catch(() => []);
    const firstRec = Array.isArray(recs) && recs.length > 0 ? recs[0] : undefined;
    const defRowIdx = firstRec && firstRec.rowFieldCol >= 0 && firstRec.rowFieldCol < headers.length ? firstRec.rowFieldCol : 0;
    const defColIdx = firstRec && firstRec.colFieldCol >= -1 && firstRec.colFieldCol < headers.length ? firstRec.colFieldCol : -1;
    const defValIdx = firstRec && firstRec.valueFieldCol >= 0 && firstRec.valueFieldCol < headers.length ? firstRec.valueFieldCol : headers.length - 1;

    const tblLabel = document.createElement("label");
    tblLabel.className = "og-field-label";
    tblLabel.textContent = "Source Table (optional override):";
    const tblSel = document.createElement("select");
    tblSel.className = "og-select";
    const tblNone = document.createElement("option");
    tblNone.value = "";
    tblNone.textContent = "— Selection range —";
    tblSel.appendChild(tblNone);
    for (const t of tables) {
      const o = document.createElement("option");
      o.value = t.name;
      o.textContent = t.name;
      tblSel.appendChild(o);
    }

    const populateSelect = (selEl: HTMLSelectElement, includeNone: boolean, defaultIdx: number): void => {
      const prev = selEl.value;
      selEl.innerHTML = "";
      if (includeNone) {
        const noneOpt = document.createElement("option");
        noneOpt.value = "-1";
        noneOpt.textContent = "— None —";
        selEl.appendChild(noneOpt);
      }
      headers.forEach((h, i) => {
        const o = document.createElement("option");
        o.value = String(i);
        o.textContent = `${h} (${String(i + 1)})`;
        selEl.appendChild(o);
      });
      if (prev && Array.from(selEl.options).some((o) => o.value === prev)) {
        selEl.value = prev;
      } else {
        selEl.value = String(defaultIdx);
      }
    };

    const mkColSelect = (label: string, includeNone: boolean, defaultIdx: number): { wrap: HTMLDivElement; sel: HTMLSelectElement } => {
      const wrap = document.createElement("div");
      const lbl = document.createElement("label");
      lbl.className = "og-field-label";
      lbl.textContent = label;
      const selEl = document.createElement("select");
      selEl.className = "og-select";
      populateSelect(selEl, includeNone, defaultIdx);
      wrap.append(lbl, selEl);
      return { wrap, sel: selEl };
    };

    const rowCol = mkColSelect("Rows (primary group):", false, defRowIdx);
    const subRowCol = mkColSelect("Sub-rows (adds subtotals):", true, -1);
    const row3Col = mkColSelect("Row level 3 (optional):", true, -1);
    const colCol = mkColSelect("Columns (breakdown):", true, defColIdx);
    const col2Col = mkColSelect("Sub-columns (optional):", true, -1);
    const valCol = mkColSelect("Values (aggregation):", false, defValIdx);
    const filtCol = mkColSelect("Report filter (field):", true, -1);

    const filtVal = document.createElement("input");
    filtVal.className = "og-input";
    filtVal.placeholder = "Filter value (e.g., Online)";

    const aggOpts: Array<[string, string]> = [
      ["SUM", "Sum (SUM)"],
      ["COUNT", "Count (COUNT)"],
      ["AVERAGE", "Average (AVERAGE)"],
      ["MIN", "Min (MIN)"],
      ["MAX", "Max (MAX)"]
    ];

    const aggLabel = document.createElement("label");
    aggLabel.className = "og-field-label";
    aggLabel.textContent = "Function:";
    const aggSel = document.createElement("select");
    aggSel.className = "og-select";
    for (const [v, l] of aggOpts) {
      const o = document.createElement("option");
      o.value = v;
      o.textContent = l;
      aggSel.appendChild(o);
    }

    const showLabel = document.createElement("label");
    showLabel.className = "og-field-label";
    showLabel.textContent = "Show values as:";
    const showSel = document.createElement("select");
    showSel.className = "og-select";
    const showOpts: Array<[string, string]> = [
      ["", "No Calculation"],
      ["pct_grand", "% of Grand Total"],
      ["pct_row", "% of Row Total"],
      ["pct_col", "% of Column Total"]
    ];
    for (const [val, lbl] of showOpts) {
      const o = document.createElement("option");
      o.value = val;
      o.textContent = lbl;
      showSel.appendChild(o);
    }

    const extraValLabel = document.createElement("div");
    extraValLabel.className = "og-field-label";
    extraValLabel.textContent = "Additional value fields (optional):";
    const extraValBox = document.createElement("div");
    extraValBox.className = "og-pivot-multi-vals";
    const extraValRows: Array<{ col: number; cb: HTMLInputElement; agg: HTMLSelectElement }> = [];

    const renderExtraValues = (): void => {
      extraValBox.innerHTML = "";
      extraValRows.length = 0;
      headers.forEach((h, i) => {
        const row = document.createElement("div");
        row.className = "og-pivot-val-row";
        const lbl = document.createElement("label");
        lbl.className = "og-pivot-val-check";
        const cb = document.createElement("input");
        cb.type = "checkbox";
        const span = document.createElement("span");
        span.textContent = h;
        lbl.append(cb, span);

        const rAgg = document.createElement("select");
        rAgg.className = "og-select og-select-sm";
        for (const [v] of aggOpts) {
          const o = document.createElement("option");
          o.value = v;
          o.textContent = v;
          rAgg.appendChild(o);
        }
        row.append(lbl, rAgg);
        extraValBox.appendChild(row);
        extraValRows.push({ col: i, cb, agg: rAgg });
      });
    };
    renderExtraValues();

    tblSel.addEventListener("change", () => {
      const chosen = tables.find((t) => t.name === tblSel.value);
      const rg = chosen ? chosen.range : { start: { r: sel.r1, c: sel.c1 }, end: { r: sel.r2, c: sel.c2 } };
      void loadHeadersForRange(rg.start.r, rg.start.c, rg.end.r, rg.end.c).then((nextHeaders) => {
        headers = nextHeaders;
        populateSelect(rowCol.sel, false, 0);
        populateSelect(subRowCol.sel, true, -1);
        populateSelect(row3Col.sel, true, -1);
        populateSelect(colCol.sel, true, -1);
        populateSelect(col2Col.sel, true, -1);
        populateSelect(valCol.sel, false, Math.max(0, headers.length - 1));
        populateSelect(filtCol.sel, true, -1);
        renderExtraValues();
      });
    });

    const calcLabel = document.createElement("label");
    calcLabel.className = "og-field-label";
    calcLabel.textContent = "Calculated fields (Name = Expr):";
    const calcInputRow = document.createElement("div");
    calcInputRow.className = "og-pivot-calc-row";
    const calcInput = document.createElement("input");
    calcInput.className = "og-input";
    calcInput.placeholder = "e.g., Profit = Revenue - Cost";
    const calcList: PivotCalcField[] = [];
    const calcListEl = document.createElement("div");
    calcListEl.className = "og-name-list";

    const parseCalcEntry = (raw: string): PivotCalcField | null => {
      const eq = raw.indexOf("=");
      if (eq <= 0) return null;
      const name = raw.slice(0, eq).trim();
      const formula = raw.slice(eq + 1).trim();
      if (!name || !formula) return null;
      return { name, formula };
    };

    const renderCalcList = (): void => {
      calcListEl.innerHTML = "";
      calcList.forEach((cf, idx) => {
        const row = document.createElement("div");
        row.className = "og-name-row";
        const span = document.createElement("span");
        span.textContent = `${cf.name} = ${cf.formula}`;
        const del = document.createElement("button");
        del.type = "button";
        del.className = "og-btn og-btn-sm";
        del.textContent = "✕";
        del.addEventListener("click", () => {
          calcList.splice(idx, 1);
          renderCalcList();
        });
        row.append(span, del);
        calcListEl.appendChild(row);
      });
    };

    const addCalcBtn = document.createElement("button");
    addCalcBtn.type = "button";
    addCalcBtn.className = "og-btn og-btn-sm";
    addCalcBtn.textContent = "+ Add";
    addCalcBtn.addEventListener("click", () => {
      const parsed = parseCalcEntry(calcInput.value);
      if (!parsed) {
        this.cb.onError("Enter calculated field as: Name = Expr");
        return;
      }
      calcList.push(parsed);
      calcInput.value = "";
      renderCalcList();
    });
    calcInputRow.append(calcInput, addCalcBtn);

    const sortWrap = document.createElement("div");
    const sortLbl = document.createElement("label");
    sortLbl.className = "og-field-label";
    sortLbl.textContent = "Sort by output col (0 = key order):";
    const sortRow = document.createElement("div");
    sortRow.className = "og-pivot-sort-row";
    const sortByIn = document.createElement("input");
    sortByIn.type = "number";
    sortByIn.min = "0";
    sortByIn.value = "0";
    sortByIn.className = "og-input";
    const sortDescLabel = document.createElement("label");
    sortDescLabel.className = "og-fp-item";
    const sortDescCb = document.createElement("input");
    sortDescCb.type = "checkbox";
    sortDescLabel.append(sortDescCb, document.createTextNode(" Desc"));
    sortRow.append(sortByIn, sortDescLabel);
    sortWrap.append(sortLbl, sortRow);

    const dgLabel = document.createElement("label");
    dgLabel.className = "og-field-label";
    dgLabel.textContent = "Group dates (in rows):";
    const dgSel = document.createElement("select");
    dgSel.className = "og-select";
    const dgOpts: Array<[string, string]> = [
      ["", "No grouping"],
      ["year", "By years (YYYY)"],
      ["quarter", "By quarters (YYYY-Q1)"],
      ["month", "By months (YYYY-MM)"]
    ];
    for (const [val, lbl] of dgOpts) {
      const o = document.createElement("option");
      o.value = val;
      o.textContent = lbl;
      dgSel.appendChild(o);
    }

    const runBtn = this.primaryBtn("Create PivotTable", () => {
      const cur = this.cb.getSelection();
      const s = this.pivotSource ?? (cur.r1 === cur.r2 && cur.c1 === cur.c2 ? sel : cur);
      const primaryRow = Number(rowCol.sel.value);
      const subRow = Number(subRowCol.sel.value);
      const row3 = Number(row3Col.sel.value);
      const rowFieldCols: number[] = [];
      for (const c of [primaryRow, subRow, row3]) {
        if (c >= 0 && !rowFieldCols.includes(c)) rowFieldCols.push(c);
      }

      const primaryCol = Number(colCol.sel.value);
      const col2 = Number(col2Col.sel.value);
      const colFieldCols: number[] = [];
      for (const c of [primaryCol, col2]) {
        if (c >= 0 && !colFieldCols.includes(c)) colFieldCols.push(c);
      }

      const primaryValCol = Number(valCol.sel.value);
      const checkedExtras: PivotValueField[] = [];
      for (const item of extraValRows) {
        if (!item.cb.checked) continue;
        if (item.col === primaryValCol && item.agg.value === aggSel.value) continue;
        checkedExtras.push({
          col: item.col,
          agg: item.agg.value,
          showAs: showSel.value || undefined
        });
      }
      const valueFields: PivotValueField[] | undefined =
        checkedExtras.length > 0
          ? [{ col: primaryValCol, agg: aggSel.value, showAs: showSel.value || undefined }, ...checkedExtras]
          : undefined;

      const allCalcs = [...calcList];
      if (calcInput.value.trim()) {
        for (const part of calcInput.value.split(/[;\n]/)) {
          const parsed = parseCalcEntry(part);
          if (parsed) allCalcs.push(parsed);
        }
      }

      const sortByCol = Number.parseInt(sortByIn.value, 10);

      const place = this.pivotPlacement;
      const makePivot = (req: PivotRequest): Promise<MutationResponse> =>
        place ? this.api.CreatePivotAt(req, place.sheetId, place.row, place.col) : this.api.CreatePivot(req);
      void makePivot({
          sourceSheetId: sid,
          r1: s.r1,
          c1: s.c1,
          r2: s.r2,
          c2: s.c2,
          sourceTable: tblSel.value || undefined,
          rowFieldCol: primaryRow,
          subRowFieldCol: subRow,
          colFieldCol: primaryCol,
          valueFieldCol: primaryValCol,
          rowFieldCols: rowFieldCols.length > 1 ? rowFieldCols : undefined,
          colFieldCols: colFieldCols.length > 1 ? colFieldCols : undefined,
          valueFields,
          calcFields: allCalcs.length > 0 ? allCalcs : undefined,
          sortByCol: Number.isFinite(sortByCol) && sortByCol > 0 ? sortByCol : undefined,
          sortDesc: sortDescCb.checked || undefined,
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
      tblLabel,
      tblSel,
      rowCol.wrap,
      subRowCol.wrap,
      row3Col.wrap,
      colCol.wrap,
      col2Col.wrap,
      valCol.wrap,
      aggLabel,
      aggSel,
      showLabel,
      showSel,
      extraValLabel,
      extraValBox,
      calcLabel,
      calcInputRow,
      calcListEl,
      filtCol.wrap,
      filtVal,
      sortWrap,
      dgLabel,
      dgSel,
      runBtn
    );
  }

  private async renderQueries(): Promise<void> {
    this.bodyEl.innerHTML = "";
    const sheets = this.cb.getSheets();
    const tables = this.cb.getTables?.() ?? [];

    const topBar = document.createElement("div");
    topBar.className = "og-drawer-actions";
    const refreshAllBtn = this.primaryBtn("Refresh All", () => {
      void this.api
        .RefreshAllPowerQueries()
        .then((r) => {
          this.cb.onMutation(r);
          this.cb.onInfo("All Power Queries refreshed.");
          void reloadList();
        })
        .catch((err: unknown) => { this.cb.onError(String(err)); });
    });
    const newBtn = document.createElement("button");
    newBtn.type = "button";
    newBtn.className = "og-btn og-btn-sm";
    newBtn.textContent = "+ New Query";
    topBar.append(refreshAllBtn, newBtn);

    const listTitle = document.createElement("div");
    listTitle.className = "og-section-title";
    listTitle.textContent = "Saved Queries";
    const listEl = document.createElement("div");
    listEl.className = "og-name-list";

    const builderTitle = document.createElement("div");
    builderTitle.className = "og-section-title";
    builderTitle.textContent = "Query Builder";

    let editingId = "";
    let steps: QueryStep[] = [];

    const nameIn = document.createElement("input");
    nameIn.className = "og-input";
    nameIn.placeholder = "Query name (e.g., CleanSales)";
    nameIn.value = "Query 1";

    const srcSheetLabel = document.createElement("label");
    srcSheetLabel.className = "og-field-label";
    srcSheetLabel.textContent = "Source Sheet:";
    const srcSheetSel = document.createElement("select");
    srcSheetSel.className = "og-select";
    const noneSheetOpt = document.createElement("option");
    noneSheetOpt.value = "";
    noneSheetOpt.textContent = "— None (use Source Table) —";
    srcSheetSel.appendChild(noneSheetOpt);
    const activeSheetId = this.cb.getActiveSheetId();
    for (const sh of sheets) {
      const o = document.createElement("option");
      o.value = sh.name;
      o.textContent = sh.name;
      if (sh.id === activeSheetId) o.selected = true;
      srcSheetSel.appendChild(o);
    }

    const srcTableIn = document.createElement("input");
    srcTableIn.className = "og-input";
    srcTableIn.placeholder = "Source Table (optional, e.g., Table1)";
    if (tables.length > 0) {
      const dlId = "og-pq-tables-datalist";
      const dl = document.createElement("datalist");
      dl.id = dlId;
      for (const t of tables) {
        const o = document.createElement("option");
        o.value = t.name;
        dl.appendChild(o);
      }
      srcTableIn.setAttribute("list", dlId);
      this.bodyEl.appendChild(dl);
    }

    const srcRangeIn = document.createElement("input");
    srcRangeIn.className = "og-input";
    srcRangeIn.placeholder = "Source Range (optional, e.g., A1:D50)";

    const targetSheetIn = document.createElement("input");
    targetSheetIn.className = "og-input";
    targetSheetIn.placeholder = "Target Sheet (optional, e.g., QueryOut)";

    const stepsTitle = document.createElement("div");
    stepsTitle.className = "og-field-label";
    stepsTitle.textContent = "Transformation Steps:";
    const stepsListEl = document.createElement("div");
    stepsListEl.className = "og-name-list";

    const describeStep = (st: QueryStep): string => {
      switch (st.kind) {
        case "filter":
          return `filter ${st.column ?? ""} ${st.operator ?? "="} ${st.value ?? ""}`.trim();
        case "sort":
          return `sort ${st.column ?? ""} ${st.desc ? "DESC" : "ASC"}`.trim();
        case "dedup":
          return `dedup (${st.columns?.join(", ") || "all cols"})`;
        case "group":
          return `group ${st.groupCol ?? ""} → ${st.aggFunc ?? "SUM"}(${st.aggCol ?? ""})`;
        case "unpivot":
          return `unpivot (idCols=${String(st.idCols ?? 1)})`;
        case "join":
          return `${st.joinType ?? "left"} join ${st.rightSheet ?? ""} on ${st.leftKey ?? ""}=${st.rightKey ?? ""}`;
        case "column_types":
          return `type ${st.column ?? ""} → ${st.value ?? "text"}`;
        case "computed_col":
          return `calc ${st.newCol ?? ""} = ${st.expr ?? ""}`;
        case "select_cols":
          return `select [${st.columns?.join(", ") ?? ""}]`;
        default:
          return st.kind;
      }
    };

    const renderSteps = (): void => {
      stepsListEl.innerHTML = "";
      if (steps.length === 0) {
        const hint = document.createElement("div");
        hint.className = "og-muted";
        hint.textContent = "No steps yet. Add transformation steps below.";
        stepsListEl.appendChild(hint);
        return;
      }
      steps.forEach((st, idx) => {
        const row = document.createElement("div");
        row.className = "og-name-row";
        const span = document.createElement("span");
        span.textContent = `${String(idx + 1)}. ${describeStep(st)}`;
        const del = document.createElement("button");
        del.type = "button";
        del.className = "og-btn og-btn-sm";
        del.textContent = "✕";
        del.addEventListener("click", () => {
          steps.splice(idx, 1);
          renderSteps();
        });
        row.append(span, del);
        stepsListEl.appendChild(row);
      });
    };

    const stepKindSel = document.createElement("select");
    stepKindSel.className = "og-select";
    const stepKinds: Array<[string, string]> = [
      ["filter", "Filter rows (filter)"],
      ["sort", "Sort rows (sort)"],
      ["dedup", "Deduplicate (dedup)"],
      ["group", "Group & aggregate (group)"],
      ["unpivot", "Unpivot columns (unpivot)"],
      ["join", "Join sheet (join)"],
      ["column_types", "Column type (column_types)"],
      ["computed_col", "Computed column (computed_col)"],
      ["select_cols", "Select columns (select_cols)"]
    ];
    for (const [k, lbl] of stepKinds) {
      const o = document.createElement("option");
      o.value = k;
      o.textContent = lbl;
      stepKindSel.appendChild(o);
    }

    const stepParamsEl = document.createElement("div");
    stepParamsEl.className = "og-pq-step-params";
    let readStepParams: () => QueryStep = () => ({ kind: stepKindSel.value });

    const renderStepParams = (): void => {
      stepParamsEl.innerHTML = "";
      const kind = stepKindSel.value;
      const mkIn = (ph: string, val = "", type = "text"): HTMLInputElement => {
        const inp = document.createElement("input");
        inp.type = type;
        inp.className = "og-input";
        inp.placeholder = ph;
        inp.value = val;
        return inp;
      };
      const mkSel = (opts: Array<[string, string]>): HTMLSelectElement => {
        const s = document.createElement("select");
        s.className = "og-select";
        for (const [v, l] of opts) {
          const o = document.createElement("option");
          o.value = v;
          o.textContent = l;
          s.appendChild(o);
        }
        return s;
      };

      switch (kind) {
        case "filter": {
          const colIn = mkIn("Column header");
          const opSel = mkSel([
            ["=", "="],
            ["!=", "!="],
            [">", ">"],
            [">=", ">="],
            ["<", "<"],
            ["<=", "<="],
            ["contains", "contains"],
            ["not_contains", "not_contains"],
            ["is_empty", "is_empty"],
            ["not_empty", "not_empty"]
          ]);
          const valIn = mkIn("Value");
          stepParamsEl.append(colIn, opSel, valIn);
          readStepParams = () => ({
            kind: "filter",
            column: colIn.value.trim(),
            operator: opSel.value,
            value: valIn.value
          });
          break;
        }
        case "sort": {
          const colIn = mkIn("Column header");
          const descLbl = document.createElement("label");
          descLbl.className = "og-fp-item";
          const descCb = document.createElement("input");
          descCb.type = "checkbox";
          descLbl.append(descCb, document.createTextNode(" Descending"));
          stepParamsEl.append(colIn, descLbl);
          readStepParams = () => ({
            kind: "sort",
            column: colIn.value.trim(),
            desc: descCb.checked
          });
          break;
        }
        case "dedup": {
          const colsIn = mkIn("Key columns (comma-separated, blank = all)");
          stepParamsEl.append(colsIn);
          readStepParams = () => {
            const cols = colsIn.value.split(",").map((s) => s.trim()).filter(Boolean);
            return cols.length > 0 ? { kind: "dedup", columns: cols } : { kind: "dedup" };
          };
          break;
        }
        case "group": {
          const grpIn = mkIn("Group by column");
          const aggColIn = mkIn("Aggregate column");
          const aggFnSel = mkSel([
            ["SUM", "SUM"],
            ["COUNT", "COUNT"],
            ["AVERAGE", "AVERAGE"],
            ["MIN", "MIN"],
            ["MAX", "MAX"]
          ]);
          stepParamsEl.append(grpIn, aggColIn, aggFnSel);
          readStepParams = () => ({
            kind: "group",
            groupCol: grpIn.value.trim(),
            aggCol: aggColIn.value.trim(),
            aggFunc: aggFnSel.value
          });
          break;
        }
        case "unpivot": {
          const idIn = mkIn("Leading ID columns count", "1", "number");
          idIn.min = "1";
          stepParamsEl.append(idIn);
          readStepParams = () => ({
            kind: "unpivot",
            idCols: Math.max(1, Number.parseInt(idIn.value, 10) || 1)
          });
          break;
        }
        case "join": {
          const rightSel = mkSel(sheets.map((s) => [s.name, s.name]));
          const leftKeyIn = mkIn("Left key column");
          const rightKeyIn = mkIn("Right key column");
          const jTypeSel = mkSel([
            ["left", "Left Join (left)"],
            ["inner", "Inner Join (inner)"]
          ]);
          stepParamsEl.append(rightSel, leftKeyIn, rightKeyIn, jTypeSel);
          readStepParams = () => ({
            kind: "join",
            rightSheet: rightSel.value,
            leftKey: leftKeyIn.value.trim(),
            rightKey: rightKeyIn.value.trim(),
            joinType: jTypeSel.value
          });
          break;
        }
        case "column_types": {
          const colIn = mkIn("Column header");
          const typeSel = mkSel([
            ["number", "Number"],
            ["text", "Text"],
            ["date", "Date"],
            ["bool", "Boolean"]
          ]);
          stepParamsEl.append(colIn, typeSel);
          readStepParams = () => ({
            kind: "column_types",
            column: colIn.value.trim(),
            value: typeSel.value
          });
          break;
        }
        case "computed_col": {
          const newColIn = mkIn("New column name");
          const exprIn = mkIn("Expression (e.g., Revenue - Cost)");
          stepParamsEl.append(newColIn, exprIn);
          readStepParams = () => ({
            kind: "computed_col",
            newCol: newColIn.value.trim(),
            expr: exprIn.value.trim()
          });
          break;
        }
        case "select_cols": {
          const colsIn = mkIn("Columns (comma-separated)");
          stepParamsEl.append(colsIn);
          readStepParams = () => ({
            kind: "select_cols",
            columns: colsIn.value.split(",").map((s) => s.trim()).filter(Boolean)
          });
          break;
        }
      }
    };
    stepKindSel.addEventListener("change", renderStepParams);
    renderStepParams();

    const addStepBtn = document.createElement("button");
    addStepBtn.type = "button";
    addStepBtn.className = "og-btn";
    addStepBtn.textContent = "+ Add Step";
    addStepBtn.addEventListener("click", () => {
      steps.push(readStepParams());
      renderSteps();
    });

    const loadQueryIntoBuilder = (q: PowerQuery): void => {
      editingId = q.id;
      nameIn.value = q.name;
      srcSheetSel.value = q.sourceSheet ?? "";
      srcTableIn.value = q.sourceTable ?? "";
      srcRangeIn.value = q.sourceRange ?? "";
      targetSheetIn.value = q.targetSheet ?? "";
      steps = q.steps.map((s) => ({ ...s, columns: s.columns ? [...s.columns] : undefined }));
      renderSteps();
    };

    newBtn.addEventListener("click", () => {
      editingId = "";
      nameIn.value = `Query ${String(listEl.querySelectorAll(".og-pq-row").length + 1)}`;
      srcTableIn.value = "";
      srcRangeIn.value = "";
      targetSheetIn.value = "";
      steps = [];
      renderSteps();
    });

    const reloadList = async (): Promise<void> => {
      const queries = await this.api.ListPowerQueries().catch(() => [] as PowerQuery[]);
      listEl.innerHTML = "";
      if (!Array.isArray(queries) || queries.length === 0) {
        const empty = document.createElement("div");
        empty.className = "og-muted";
        empty.textContent = "No saved queries yet.";
        listEl.appendChild(empty);
        return;
      }
      for (const q of queries) {
        const row = document.createElement("div");
        row.className = "og-name-row og-pq-row";
        const info = document.createElement("span");
        info.className = "og-pq-info";
        const src = q.sourceTable || q.sourceSheet || "Active sheet";
        info.textContent = `${q.name} (${src}, ${String(q.steps.length)} steps)`;

        const btns = document.createElement("div");
        btns.className = "og-pq-actions";

        const runB = document.createElement("button");
        runB.type = "button";
        runB.className = "og-btn og-btn-sm og-btn-primary";
        runB.textContent = "Run";
        runB.addEventListener("click", () => {
          void this.api
            .RunPowerQuery(q.id)
            .then((r) => {
              this.cb.onMutation(r);
              this.cb.onInfo(`Query "${q.name}" executed.`);
            })
            .catch((err: unknown) => { this.cb.onError(String(err)); });
        });

        const editB = document.createElement("button");
        editB.type = "button";
        editB.className = "og-btn og-btn-sm";
        editB.textContent = "Edit";
        editB.addEventListener("click", () => { loadQueryIntoBuilder(q); });

        const delB = document.createElement("button");
        delB.type = "button";
        delB.className = "og-btn og-btn-sm";
        delB.textContent = "✕";
        delB.title = "Delete query";
        delB.addEventListener("click", () => {
          void this.api
            .DeletePowerQuery(q.id)
            .then((r) => {
              this.cb.onMutation(r);
              void reloadList();
            })
            .catch((err: unknown) => { this.cb.onError(String(err)); });
        });

        btns.append(runB, editB, delB);
        row.append(info, btns);
        listEl.appendChild(row);
      }
    };

    const saveAndMaybeRun = async (runAfter: boolean): Promise<void> => {
      const name = nameIn.value.trim();
      if (!name) {
        this.cb.onError("Enter a query name.");
        return;
      }
      const id = editingId || `pq-${String(Date.now())}`;
      const q: PowerQuery = {
        id,
        name,
        sourceSheet: srcSheetSel.value || undefined,
        sourceTable: srcTableIn.value.trim() || undefined,
        sourceRange: srcRangeIn.value.trim() || undefined,
        targetSheet: targetSheetIn.value.trim() || undefined,
        steps: [...steps]
      };
      try {
        const saved = await this.api.SavePowerQuery(q);
        editingId = id;
        if (runAfter) {
          const ran = await this.api.RunPowerQuery(id);
          this.cb.onMutation(ran);
          this.cb.onInfo(`Query "${name}" saved and executed.`);
        } else {
          this.cb.onMutation(saved);
          this.cb.onInfo(`Query "${name}" saved.`);
        }
        await reloadList();
      } catch (err: unknown) {
        this.cb.onError(String(err));
      }
    };

    const saveRunBtn = this.primaryBtn("Save & Run", () => {
      void saveAndMaybeRun(true);
    });
    const saveOnlyBtn = document.createElement("button");
    saveOnlyBtn.type = "button";
    saveOnlyBtn.className = "og-btn";
    saveOnlyBtn.textContent = "Save Only";
    saveOnlyBtn.addEventListener("click", () => {
      void saveAndMaybeRun(false);
    });
    const footerBtns = document.createElement("div");
    footerBtns.className = "og-drawer-actions";
    footerBtns.append(saveRunBtn, saveOnlyBtn);

    renderSteps();
    this.bodyEl.append(
      topBar,
      listTitle,
      listEl,
      builderTitle,
      nameIn,
      srcSheetLabel,
      srcSheetSel,
      srcTableIn,
      srcRangeIn,
      targetSheetIn,
      stepsTitle,
      stepsListEl,
      stepKindSel,
      stepParamsEl,
      addStepBtn,
      footerBtns
    );
    void this.api
      .ListImportedQueries()
      .then((qs) => {
        if (qs.length === 0) return;
        const title = document.createElement("div");
        title.className = "og-section-title";
        title.textContent = "Imported from Excel (Power Query M, read-only)";
        this.bodyEl.appendChild(title);
        for (const q of qs) {
          const det = document.createElement("details");
          const sum = document.createElement("summary");
          sum.textContent = q.name;
          const pre = document.createElement("pre");
          pre.className = "og-mcode";
          pre.textContent = q.m;
          det.append(sum, pre);
          this.bodyEl.appendChild(det);
        }
      })
      .catch(() => undefined);
    await reloadList();
  }

  private async renderCF(): Promise<void> {
    const listTitle = document.createElement("div");
    listTitle.className = "og-section-title";
    listTitle.textContent = "Rules for this sheet (highest priority first)";
    const rulesList = document.createElement("div");
    rulesList.className = "og-name-list";

    const describeRule = (r: CFRule): string => {
      switch (r.kind) {
        case "top_n":
          return `${r.bottom ? "Bottom" : "Top"} ${String(r.val1 ?? 10)}${r.percent ? "%" : ""}`;
        case "above_avg":
          return r.below ? "Below Avg" : "Above Avg";
        case "time_period":
          return `Date: ${r.timePeriod ?? "today"}`;
        default:
          return `${r.kind}${r.text ? ` (${r.text})` : ""}`;
      }
    };

    const reloadRules = async (): Promise<void> => {
      const rules = await this.api.ListCFRules(this.cb.getActiveSheetId());
      rulesList.innerHTML = "";
      if (!Array.isArray(rules) || rules.length === 0) {
        rulesList.textContent = "No active rules.";
        return;
      }
      rules.forEach((r, idx) => {
        const row = document.createElement("div");
        row.className = "og-name-row";
        row.style.flexWrap = "wrap";
        row.style.gap = "4px";
        const span = document.createElement("span");
        span.textContent = `${String(idx + 1)}. ${describeRule(r)}`;
        span.style.flex = "1 1 auto";

        const stopLabel = document.createElement("label");
        stopLabel.style.fontSize = "11px";
        stopLabel.style.display = "inline-flex";
        stopLabel.style.alignItems = "center";
        stopLabel.style.gap = "2px";
        const stopCb = document.createElement("input");
        stopCb.type = "checkbox";
        stopCb.checked = !!r.stopIfTrue;
        stopCb.title = "Stop If True";
        stopCb.addEventListener("change", () => {
          if (!r.id) return;
          void this.api
            .UpdateCFRuleOptions(this.cb.getActiveSheetId(), r.id, stopCb.checked)
            .then((m) => {
              this.cb.onMutation(m);
              return reloadRules();
            })
            .catch((err: unknown) => { this.cb.onError(String(err)); });
        });
        stopLabel.append(stopCb, document.createTextNode("Stop"));

        const upBtn = document.createElement("button");
        upBtn.type = "button";
        upBtn.className = "og-btn og-btn-sm";
        upBtn.textContent = "▲";
        upBtn.title = "Move rule higher priority";
        upBtn.disabled = idx === 0;
        upBtn.addEventListener("click", () => {
          if (!r.id) return;
          void this.api
            .MoveCFRule(this.cb.getActiveSheetId(), r.id, -1)
            .then((m) => {
              this.cb.onMutation(m);
              return reloadRules();
            })
            .catch((err: unknown) => { this.cb.onError(String(err)); });
        });

        const downBtn = document.createElement("button");
        downBtn.type = "button";
        downBtn.className = "og-btn og-btn-sm";
        downBtn.textContent = "▼";
        downBtn.title = "Move rule lower priority";
        downBtn.disabled = idx === rules.length - 1;
        downBtn.addEventListener("click", () => {
          if (!r.id) return;
          void this.api
            .MoveCFRule(this.cb.getActiveSheetId(), r.id, 1)
            .then((m) => {
              this.cb.onMutation(m);
              return reloadRules();
            })
            .catch((err: unknown) => { this.cb.onError(String(err)); });
        });

        const del = document.createElement("button");
        del.type = "button";
        del.className = "og-btn og-btn-sm";
        del.textContent = "✕";
        del.title = "Delete rule";
        del.addEventListener("click", () => {
          if (!r.id) return;
          void this.api
            .RemoveCFRule(this.cb.getActiveSheetId(), r.id)
            .then((m) => {
              this.cb.onMutation(m);
              return reloadRules();
            })
            .catch((err: unknown) => { this.cb.onError(String(err)); });
        });
        row.append(span, stopLabel, upBtn, downBtn, del);
        rulesList.appendChild(row);
      });
    };

    const clearBtn = document.createElement("button");
    clearBtn.type = "button";
    clearBtn.className = "og-btn";
    clearBtn.textContent = "Clear All Rules on Sheet";
    clearBtn.addEventListener("click", () => {
      void this.api
        .ClearCFRules(this.cb.getActiveSheetId())
        .then((r) => {
          this.cb.onMutation(r);
          return reloadRules();
        })
        .catch((err: unknown) => { this.cb.onError(String(err)); });
    });

    this.bodyEl.append(listTitle, rulesList, clearBtn);
    await reloadRules();
  }

  private async renderNames(): Promise<void> {
    const nameIn = document.createElement("input");
    nameIn.className = "og-input";
    nameIn.placeholder = "Name (e.g., TaxRate)";
    const refIn = document.createElement("input");
    refIn.className = "og-input";
    refIn.placeholder = "Value or reference (e.g., 0.2 or Sheet1!$A$1:$A$10)";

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

    const addBtn = this.primaryBtn("Add / Update Name", () => {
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

  private async renderDBConnections(): Promise<void> {
    this.bodyEl.innerHTML = "";

    const topBar = document.createElement("div");
    topBar.className = "og-drawer-actions";
    const newBtn = document.createElement("button");
    newBtn.type = "button";
    newBtn.className = "og-btn og-btn-sm";
    newBtn.textContent = "+ New Connection";
    topBar.appendChild(newBtn);

    const listEl = document.createElement("div");
    listEl.className = "og-name-list";

    const formTitle = document.createElement("div");
    formTitle.className = "og-section-title";
    formTitle.textContent = "Connection Details";

    let editingId = "";
    let editingSSLMode = "";

    const addLabeled = (labelText: string, control: HTMLElement): HTMLDivElement => {
      const wrap = document.createElement("div");
      const lbl = document.createElement("label");
      lbl.className = "og-field-label";
      lbl.textContent = labelText;
      wrap.append(lbl, control);
      return wrap;
    };

    const driverSel = document.createElement("select");
    driverSel.className = "og-select";
    const drivers: Array<[DBDriver, string]> = [
      ["postgres", "PostgreSQL"],
      ["mysql", "MySQL"],
      ["sqlite", "SQLite (file)"],
      ["clickhouse", "ClickHouse (HTTP)"],
      ["mssql", "SQL Server (MSSQL)"]
    ];
    for (const [val, label] of drivers) {
      const opt = document.createElement("option");
      opt.value = val;
      opt.textContent = label;
      driverSel.appendChild(opt);
    }

    const nameIn = document.createElement("input");
    nameIn.className = "og-input";
    nameIn.placeholder = "e.g. Prod Analytics";

    const filePathIn = document.createElement("input");
    filePathIn.className = "og-input";
    filePathIn.placeholder = "/path/to/database.db";
    const sqliteWrap = addLabeled("SQLite File Path:", filePathIn);

    const hostIn = document.createElement("input");
    hostIn.className = "og-input";
    hostIn.placeholder = "localhost";

    const portIn = document.createElement("input");
    portIn.type = "number";
    portIn.className = "og-input";
    portIn.placeholder = "5432";

    const hostPortGrid = document.createElement("div");
    hostPortGrid.className = "og-db-grid";
    hostPortGrid.append(addLabeled("Host:", hostIn), addLabeled("Port:", portIn));

    const dbIn = document.createElement("input");
    dbIn.className = "og-input";
    dbIn.placeholder = "analytics";

    const userIn = document.createElement("input");
    userIn.className = "og-input";
    userIn.placeholder = "readonly_user";

    const pwdIn = document.createElement("input");
    pwdIn.type = "password";
    pwdIn.className = "og-input";
    pwdIn.placeholder = "Enter session password...";
    const pwdNote = document.createElement("div");
    pwdNote.className = "og-muted";
    pwdNote.textContent = "Session-only: never saved to file";
    const pwdWrap = addLabeled("Session Password:", pwdIn);
    pwdWrap.appendChild(pwdNote);

    const serverWrap = document.createElement("div");
    serverWrap.className = "og-db-server-fields";
    serverWrap.append(
      hostPortGrid,
      addLabeled("Database:", dbIn),
      addLabeled("Username:", userIn),
      pwdWrap
    );

    const defaultPortForDriver = (d: DBDriver): string => {
      switch (d) {
        case "postgres": return "5432";
        case "mysql": return "3306";
        case "clickhouse": return "8123";
        case "mssql": return "1433";
        case "sqlite": return "";
      }
    };

    const syncDriverFields = (): void => {
      const drv = driverSel.value as DBDriver;
      const isSqlite = drv === "sqlite";
      sqliteWrap.style.display = isSqlite ? "" : "none";
      serverWrap.style.display = isSqlite ? "none" : "flex";
      portIn.placeholder = defaultPortForDriver(drv);
    };
    driverSel.addEventListener("change", syncDriverFields);

    const queryTa = document.createElement("textarea");
    queryTa.className = "og-textarea";
    queryTa.rows = 4;
    queryTa.placeholder = "SELECT * FROM orders LIMIT 1000";
    queryTa.value = "SELECT 1 AS ok";

    const targetSheetIn = document.createElement("input");
    targetSheetIn.className = "og-input";
    targetSheetIn.placeholder = "Optional (defaults to DB_<Name>)";

    const buildSpec = (): DBConnectionSpec => {
      const driver = driverSel.value as DBDriver;
      const parsedPort = Number.parseInt(portIn.value.trim(), 10);
      const spec: DBConnectionSpec = {
        id: editingId,
        name: nameIn.value.trim(),
        driver,
        savedQuery: queryTa.value.trim()
      };
      const target = targetSheetIn.value.trim();
      if (target) spec.targetSheet = target;
      if (driver === "sqlite") {
        const fp = filePathIn.value.trim();
        if (fp) spec.filePath = fp;
      } else {
        const host = hostIn.value.trim();
        if (host) spec.host = host;
        if (Number.isFinite(parsedPort) && parsedPort > 0) spec.port = parsedPort;
        const database = dbIn.value.trim();
        if (database) spec.database = database;
        const username = userIn.value.trim();
        if (username) spec.username = username;
        if (editingSSLMode) spec.sslMode = editingSSLMode;
      }
      return spec;
    };

    const resetForm = (): void => {
      editingId = "";
      editingSSLMode = "";
      driverSel.value = "postgres";
      nameIn.value = "";
      filePathIn.value = "";
      hostIn.value = "";
      portIn.value = "";
      dbIn.value = "";
      userIn.value = "";
      pwdIn.value = "";
      queryTa.value = "SELECT 1 AS ok";
      targetSheetIn.value = "";
      syncDriverFields();
    };

    const loadSpec = (c: DBConnectionSpec): void => {
      editingId = c.id;
      editingSSLMode = c.sslMode ?? "";
      driverSel.value = c.driver;
      nameIn.value = c.name;
      filePathIn.value = c.filePath ?? "";
      hostIn.value = c.host ?? "";
      portIn.value = c.port !== undefined && c.port > 0 ? String(c.port) : "";
      dbIn.value = c.database ?? "";
      userIn.value = c.username ?? "";
      pwdIn.value = "";
      queryTa.value = c.savedQuery;
      targetSheetIn.value = c.targetSheet ?? "";
      syncDriverFields();
    };

    newBtn.addEventListener("click", resetForm);

    const reloadList = async (): Promise<DBConnectionSpec[]> => {
      const conns = await this.api.ListDBConnections().catch(() => [] as DBConnectionSpec[]);
      listEl.innerHTML = "";
      if (!Array.isArray(conns) || conns.length === 0) {
        const empty = document.createElement("div");
        empty.className = "og-muted";
        empty.textContent = "No saved database connections yet.";
        listEl.appendChild(empty);
        return [];
      }
      for (const c of conns) {
        const row = document.createElement("div");
        row.className = "og-name-row og-pq-row";

        const info = document.createElement("span");
        info.className = "og-pq-info";
        const target = c.driver === "sqlite" ? (c.filePath ?? "sqlite") : (c.host ?? c.driver);
        info.textContent = `${c.name} (${c.driver} · ${target})`;
        info.title = `${c.name} [${c.driver}] ${c.savedQuery}`;

        const btns = document.createElement("div");
        btns.className = "og-pq-actions";

        const runB = document.createElement("button");
        runB.type = "button";
        runB.className = "og-btn og-btn-sm og-btn-primary";
        runB.textContent = "Run";
        runB.addEventListener("click", () => {
          const pw = editingId === c.id ? pwdIn.value : "";
          void this.api
            .RunDBConnection(c.id, pw)
            .then((r) => {
              this.cb.onMutation(r);
              this.cb.onInfo(`Connection "${c.name}" executed.`);
            })
            .catch((err: unknown) => { this.cb.onError(String(err)); });
        });

        const editB = document.createElement("button");
        editB.type = "button";
        editB.className = "og-btn og-btn-sm";
        editB.textContent = "Edit";
        editB.addEventListener("click", () => { loadSpec(c); });

        const delB = document.createElement("button");
        delB.type = "button";
        delB.className = "og-btn og-btn-sm";
        delB.textContent = "✕";
        delB.title = "Delete connection";
        delB.addEventListener("click", () => {
          void this.api
            .DeleteDBConnection(c.id)
            .then((r) => {
              if (editingId === c.id) resetForm();
              this.cb.onMutation(r);
              this.cb.onInfo(`Deleted connection "${c.name}".`);
              void reloadList();
            })
            .catch((err: unknown) => { this.cb.onError(String(err)); });
        });

        btns.append(runB, editB, delB);
        row.append(info, btns);
        listEl.appendChild(row);
      }
      return conns;
    };

    const actionRow = document.createElement("div");
    actionRow.className = "og-drawer-actions og-db-actions";

    const testBtn = document.createElement("button");
    testBtn.type = "button";
    testBtn.className = "og-btn";
    testBtn.textContent = "Test Connection";
    testBtn.addEventListener("click", () => {
      const spec = buildSpec();
      void this.api
        .TestDBConnection(spec, pwdIn.value)
        .then(() => {
          this.cb.onInfo("Database connection succeeded.");
        })
        .catch((err: unknown) => { this.cb.onError(String(err)); });
    });

    const saveAndMaybeRun = async (runAfter: boolean): Promise<void> => {
      const spec = buildSpec();
      if (!spec.name) {
        this.cb.onError("Connection name is required.");
        return;
      }
      if (!spec.savedQuery) {
        this.cb.onError("SQL query is required.");
        return;
      }
      const pwd = pwdIn.value;
      const saveResp = await this.api.SaveDBConnection(spec, pwd);
      this.cb.onMutation(saveResp);
      const conns = await reloadList();
      let connId = editingId;
      if (!connId) {
        const match = [...conns].reverse().find((c) => c.name === spec.name && c.driver === spec.driver);
        if (match) {
          connId = match.id;
          editingId = match.id;
        }
      }
      if (runAfter && connId) {
        const runResp = await this.api.RunDBConnection(connId, pwd);
        this.cb.onMutation(runResp);
        this.cb.onInfo(`Connection "${spec.name}" saved & executed.`);
      } else {
        this.cb.onInfo(`Connection "${spec.name}" saved.`);
      }
    };

    const saveRunBtn = this.primaryBtn("Save & Run", () => {
      void saveAndMaybeRun(true).catch((err: unknown) => { this.cb.onError(String(err)); });
    });

    const saveOnlyBtn = document.createElement("button");
    saveOnlyBtn.type = "button";
    saveOnlyBtn.className = "og-btn";
    saveOnlyBtn.textContent = "Save Only";
    saveOnlyBtn.addEventListener("click", () => {
      void saveAndMaybeRun(false).catch((err: unknown) => { this.cb.onError(String(err)); });
    });

    actionRow.append(testBtn, saveRunBtn, saveOnlyBtn);

    syncDriverFields();
    this.bodyEl.append(
      topBar,
      listEl,
      formTitle,
      addLabeled("Driver:", driverSel),
      addLabeled("Connection Name:", nameIn),
      sqliteWrap,
      serverWrap,
      addLabeled("Saved SQL Query:", queryTa),
      addLabeled("Target Sheet (optional):", targetSheetIn),
      actionRow
    );
    await reloadList();
  }

  private async renderBigData(): Promise<void> {
    this.bodyEl.innerHTML = "";
    const sid = this.cb.getActiveSheetId();
    const info: BigDataSheetInfo = await this.api.GetBigDataInfo(sid).catch((err: unknown): BigDataSheetInfo => {
      this.cb.onError(String(err));
      return { sheetId: sid, isBigData: false, rowCount: 0, visibleRows: 0, colCount: 0 };
    });

    if (!info.isBigData) {
      const empty = document.createElement("div");
      empty.className = "og-muted";
      empty.textContent = "The active sheet is not a Big Data (10M+) sheet. Open a large CSV or Parquet file to stream it outside the standard grid.";
      const openBtn = this.primaryBtn("Open Big Data File (CSV / Parquet)...", () => {
        void this.api
          .OpenBigDataDialog()
          .then(async (res) => {
            if (!res.isBigData) return;
            const mut = await this.api.RefreshWorkbookView();
            this.cb.onMutation(mut);
            this.cb.onInfo(`Loaded ${res.rowCount.toLocaleString()} rows.`);
            await this.renderBigData();
          })
          .catch((err: unknown) => { this.cb.onError(String(err)); });
      });
      this.bodyEl.append(empty, openBtn);
      return;
    }

    const summary = document.createElement("div");
    summary.className = "og-bd-summary";

    const addStat = (labelText: string, valText: string): HTMLSpanElement => {
      const row = document.createElement("div");
      row.className = "og-bd-stat";
      const lbl = document.createElement("span");
      lbl.className = "og-muted";
      lbl.textContent = labelText;
      const val = document.createElement("strong");
      val.textContent = valText;
      row.append(lbl, val);
      summary.appendChild(row);
      return val;
    };

    const srcLabel = info.sourcePath ? info.sourcePath : "(in-memory)";
    const fmtLabel = info.format ? ` (${info.format.toUpperCase()})` : "";
    addStat("Source:", `${srcLabel}${fmtLabel}`);
    addStat("Total Rows:", info.rowCount.toLocaleString());
    const visibleValEl = addStat("Visible Rows:", info.visibleRows.toLocaleString());
    addStat("Columns:", String(info.colCount));

    const headers = Array.isArray(info.headers) && info.headers.length > 0
      ? info.headers
      : Array.from({ length: Math.max(1, info.colCount) }, (_, idx) => `Column ${String(idx + 1)}`);

    const hdrBox = document.createElement("div");
    hdrBox.className = "og-bd-headers";
    for (const h of headers) {
      const tag = document.createElement("span");
      tag.className = "og-bd-header-pill";
      tag.textContent = h || "(unnamed)";
      hdrBox.appendChild(tag);
    }

    const populateColSelect = (sel: HTMLSelectElement, defaultIdx: number): void => {
      headers.forEach((h, idx) => {
        const opt = document.createElement("option");
        opt.value = String(idx);
        opt.textContent = h || `Column ${String(idx + 1)}`;
        if (idx === defaultIdx) opt.selected = true;
        sel.appendChild(opt);
      });
    };

    // Fast Filter
    const filterTitle = document.createElement("div");
    filterTitle.className = "og-section-title";
    filterTitle.textContent = "Fast Columnar Filter";

    const filterColSel = document.createElement("select");
    filterColSel.className = "og-select";
    populateColSelect(filterColSel, 0);

    const filterOpSel = document.createElement("select");
    filterOpSel.className = "og-select";
    for (const op of ["=", "!=", ">", ">=", "<", "<=", "contains"]) {
      const opt = document.createElement("option");
      opt.value = op;
      opt.textContent = op;
      filterOpSel.appendChild(opt);
    }

    const filterValIn = document.createElement("input");
    filterValIn.className = "og-input";
    filterValIn.placeholder = "Filter value...";

    const filterBtns = document.createElement("div");
    filterBtns.className = "og-drawer-actions";
    const applyFilterBtn = this.primaryBtn("Apply Filter", () => {
      void this.api
        .FilterBigDataSheet(sid, Number(filterColSel.value), filterOpSel.value, filterValIn.value)
        .then((updated) => {
          visibleValEl.textContent = updated.visibleRows.toLocaleString();
          this.cb.onMetaAndReload();
          this.cb.onInfo(`Showing ${updated.visibleRows.toLocaleString()} of ${updated.rowCount.toLocaleString()} rows.`);
        })
        .catch((err: unknown) => { this.cb.onError(String(err)); });
    });
    const clearFilterBtn = document.createElement("button");
    clearFilterBtn.type = "button";
    clearFilterBtn.className = "og-btn";
    clearFilterBtn.textContent = "Clear Filter";
    clearFilterBtn.addEventListener("click", () => {
      void this.api
        .FilterBigDataSheet(sid, -1, "", "")
        .then((updated) => {
          filterValIn.value = "";
          visibleValEl.textContent = updated.visibleRows.toLocaleString();
          this.cb.onMetaAndReload();
          this.cb.onInfo(`Filter cleared (${updated.visibleRows.toLocaleString()} rows).`);
        })
        .catch((err: unknown) => { this.cb.onError(String(err)); });
    });
    filterBtns.append(applyFilterBtn, clearFilterBtn);

    // Fast Pivot
    const pivotTitle = document.createElement("div");
    pivotTitle.className = "og-section-title";
    pivotTitle.textContent = "Fast Pivot Summary";

    const groupLbl = document.createElement("label");
    groupLbl.className = "og-field-label";
    groupLbl.textContent = "Group Column:";
    const groupSel = document.createElement("select");
    groupSel.className = "og-select";
    populateColSelect(groupSel, 0);

    const valLbl = document.createElement("label");
    valLbl.className = "og-field-label";
    valLbl.textContent = "Value Column:";
    const valSel = document.createElement("select");
    valSel.className = "og-select";
    populateColSelect(valSel, headers.length > 1 ? 1 : 0);

    const aggLbl = document.createElement("label");
    aggLbl.className = "og-field-label";
    aggLbl.textContent = "Aggregation:";
    const aggSel = document.createElement("select");
    aggSel.className = "og-select";
    for (const agg of ["SUM", "COUNT", "AVERAGE", "MIN", "MAX"]) {
      const opt = document.createElement("option");
      opt.value = agg;
      opt.textContent = agg;
      aggSel.appendChild(opt);
    }

    const pivotBtn = this.primaryBtn("Create Summary Sheet", () => {
      void this.api
        .PivotBigDataSheet(sid, Number(groupSel.value), Number(valSel.value), aggSel.value)
        .then((r) => {
          this.cb.onMutation(r);
          this.cb.onInfo("Big Data pivot summary sheet created.");
        })
        .catch((err: unknown) => { this.cb.onError(String(err)); });
    });

    this.bodyEl.append(
      summary,
      hdrBox,
      filterTitle,
      filterColSel,
      filterOpSel,
      filterValIn,
      filterBtns,
      pivotTitle,
      groupLbl,
      groupSel,
      valLbl,
      valSel,
      aggLbl,
      aggSel,
      pivotBtn
    );
  }

  private renderSQL(): void {
    const hint = document.createElement("div");
    hint.className = "og-muted";
    hint.textContent =
      "Full SQLite SQL over sheets (JOIN, BETWEEN, LIKE, GROUP BY, ORDER BY): SELECT a.Col, b.Val FROM Sheet1 a JOIN Sheet2 b ON a.ID = b.ID WHERE a.Amount BETWEEN 10 AND 100 AND a.Name LIKE '%Corp%' ORDER BY a.Amount DESC, a.Col ASC";

    const ta = document.createElement("textarea");
    ta.className = "og-textarea";
    ta.rows = 6;
    ta.placeholder =
      "SELECT a.Col, b.Val FROM Sheet1 a JOIN Sheet2 b ON a.ID = b.ID WHERE a.Amount BETWEEN 10 AND 100 AND a.Name LIKE '%Corp%' ORDER BY a.Amount DESC, a.Col ASC";
    ta.value = "SELECT * FROM Sheet1 LIMIT 20";

    const out = document.createElement("pre");
    out.className = "og-output-pre";

    const runBtn = this.primaryBtn("Run SQL", () => {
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
    matBtn.textContent = "Output Result to New Sheet";
    matBtn.addEventListener("click", () => {
      void this.api
        .RunSQL(ta.value, true)
        .then((res) => {
          this.cb.onMutation({ meta: res.meta, revision: 0, fullViewport: true });
        })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    this.bodyEl.append(hint, ta, runBtn, matBtn, out);
  }

  private renderMacro(): void {
    const ta = document.createElement("textarea");
    ta.className = "og-textarea";
    ta.rows = 8;
    ta.value = [
      "# Starlark macro (1 run = 1 Undo)",
      'sheet.set("A1", "Total")',
      'sheet.set("B1", "=SUM(B2:B10)")',
      'sheet.set_style("A1:B1", bold=True, fill="#DCFCE7")',
      'log("Formatting applied")'
    ].join("\n");

    const out = document.createElement("pre");
    out.className = "og-output-pre";

    const runBtn = this.primaryBtn("Run Macro", () => {
      void this.api
        .RunMacro(this.cb.getActiveSheetId(), ta.value)
        .then((res) => {
          out.textContent = `Commands executed: ${String(res.commandsApplied)}\n${res.logs.join("\n")}`;
          this.cb.onMutation({ meta: res.meta, revision: 0, fullViewport: true });
        })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    let recording = false;
    const recBtn = document.createElement("button");
    recBtn.type = "button";
    const syncRecBtn = (active: boolean): void => {
      recording = active;
      recBtn.textContent = active ? "Stop Recording" : "Record";
      recBtn.className = active ? "og-btn og-btn-danger" : "og-btn";
      recBtn.setAttribute("aria-pressed", String(active));
    };
    syncRecBtn(false);

    recBtn.addEventListener("click", () => {
      if (!recording) {
        void this.api
          .StartMacroRecording()
          .then(() => {
            syncRecBtn(true);
            out.textContent = "Recording actions...";
          })
          .catch((e: unknown) => { this.cb.onError(String(e)); });
      } else {
        void this.api
          .StopMacroRecording()
          .then((script) => {
            syncRecBtn(false);
            if (script.trim().length > 0) {
              ta.value = script;
              out.textContent = "Recording stopped. Macro script updated.";
            } else {
              out.textContent = "Recording stopped (no actions recorded).";
            }
          })
          .catch((e: unknown) => { this.cb.onError(String(e)); });
      }
    });

    void this.api
      .IsMacroRecording()
      .then((active) => {
        syncRecBtn(active);
        if (active) {
          out.textContent = "Recording actions...";
        }
      })
      .catch(() => {
        // Ignore errors when backend recording state is unavailable in tests or dev.
      });

    const actions = document.createElement("div");
    actions.className = "og-drawer-actions";
    actions.append(runBtn, recBtn);

    this.bodyEl.append(ta, actions, out);
  }

  private renderETLAndDiff(): void {
    const sid = (): string => this.cb.getActiveSheetId();
    const sheets = this.cb.getSheets();

    const upTitle = document.createElement("div");
    upTitle.className = "og-section-title";
    upTitle.textContent = "Unpivot Columns";
    const idColsField = this.numField("Key columns on the left:", 1);
    const unpivotBtn = this.primaryBtn("Unpivot Selection → New Sheet", () => {
      const s = this.cb.getSelection();
      void this.api
        .UnpivotToNewSheet(sid(), s.r1, s.c1, s.r2, s.c2, Number(idColsField.input.value))
        .then((r) => { this.cb.onMutation(r); })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    const joinTitle = document.createElement("div");
    joinTitle.className = "og-section-title";
    joinTitle.textContent = "Join Two Sheets (JOIN)";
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
    leftKeyIn.placeholder = "Key column on current sheet";
    const rightKeyIn = document.createElement("input");
    rightKeyIn.className = "og-input";
    rightKeyIn.placeholder = "Key column on second sheet";
    const joinTypeSel = document.createElement("select");
    joinTypeSel.className = "og-select";
    for (const [jt, lbl] of [["inner", "Inner (INNER JOIN)"], ["left", "Left (LEFT JOIN)"]] as Array<[string, string]>) {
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
    joinFuzzyLabel.append(joinFuzzyCb, document.createTextNode(" Fuzzy match (legal forms, quotes, typos)"));
    const joinThreshField = this.numField("Similarity threshold, %:", 85);
    joinThreshField.input.min = "50";
    joinThreshField.input.max = "100";
    joinThreshField.input.disabled = true;
    joinFuzzyCb.addEventListener("change", () => {
      joinThreshField.input.disabled = !joinFuzzyCb.checked;
    });

    const joinBtn = this.primaryBtn("Join → New Sheet", () => {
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
    diffTitle.textContent = "Compare Two Sheets (Diff)";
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
    diffBtn.textContent = "Find Differences";
    diffBtn.addEventListener("click", () => {
      void this.api
        .DiffWithSheet(sid(), diffSheetSel.value)
        .then((diffs) => {
          diffList.innerHTML = "";
          if (!Array.isArray(diffs) || diffs.length === 0) {
            diffList.textContent = "Sheets are identical.";
            return;
          }
          for (const d of diffs.slice(0, 80)) {
            const row = document.createElement("div");
            row.className = "og-name-row og-diff-row";
            row.title = "Click to jump to cell";
            row.textContent = `${d.addr}: «${d.leftVal}» → «${d.rightVal}»`;
            row.addEventListener("click", () => { this.cb.jumpToCell(d.r, d.c); });
            diffList.appendChild(row);
          }
          this.cb.onInfo(`Differences found: ${String(diffs.length)}`);
        })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });

    const advTitle = document.createElement("div");
    advTitle.className = "og-section-title";
    advTitle.textContent = "Iterative Calculation";
    const iterLabel = document.createElement("label");
    iterLabel.className = "og-fp-item";
    const iterCb = document.createElement("input");
    iterCb.type = "checkbox";
    iterCb.checked = this.cb.isIterativeCalc();
    iterLabel.append(iterCb, document.createTextNode(" Enable iterative calculation (100 iter.)"));
    iterCb.addEventListener("change", () => {
      void this.api.SetIterativeCalc(iterCb.checked, 100, 0.00001).then((r) => {
        this.cb.onMutation(r);
        this.cb.onInfo(iterCb.checked ? "Iterative calculation enabled." : "Iterative calculation disabled.");
      });
    });

    const secTitle = document.createElement("div");
    secTitle.className = "og-section-title";
    secTitle.textContent = "Encrypted .xlsx Workbook";
    const pwdIn = document.createElement("input");
    pwdIn.type = "password";
    pwdIn.className = "og-input";
    pwdIn.placeholder = "Workbook password...";
    const saveEncBtn = document.createElement("button");
    saveEncBtn.type = "button";
    saveEncBtn.className = "og-btn";
    saveEncBtn.textContent = "Save with Password...";
    saveEncBtn.addEventListener("click", () => {
      void this.api
        .SaveEncryptedDialog(pwdIn.value)
        .then((r) => {
          this.cb.onMutation(r);
          this.cb.onInfo("Workbook saved with password.");
        })
        .catch((e: unknown) => { this.cb.onError(String(e)); });
    });
    const openEncBtn = document.createElement("button");
    openEncBtn.type = "button";
    openEncBtn.className = "og-btn";
    openEncBtn.textContent = "Open with Password...";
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
    const refreshBtn = this.primaryBtn("Check Sheet", () => { void this.renderErrorCheck(); });
    const resetIgnored = document.createElement("button");
    resetIgnored.type = "button";
    resetIgnored.className = "og-btn og-btn-sm";
    resetIgnored.textContent = "Show Ignored";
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
      ok.textContent = "No errors or issues found on the active sheet.";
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
        convBtn.textContent = "Convert to Number";
        convBtn.addEventListener("click", () => {
          void this.api
            .ConvertTextToNumber(is.sheetId, is.row, is.col)
            .then((r) => {
              this.cb.onMutation(r);
              this.cb.onInfo(`Cell ${is.addr} converted to number.`);
            })
            .catch((e: unknown) => { this.cb.onError(String(e)); });
        });
        actions.appendChild(convBtn);
      }
      const skipBtn = document.createElement("button");
      skipBtn.type = "button";
      skipBtn.className = "og-btn og-btn-sm";
      skipBtn.textContent = "Ignore";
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
    const addBtn = this.primaryBtn("+ Add Active Cell", () => {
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
      empty.textContent = "Add cells to monitor their values while editing other sheets.";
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
      del.title = "Remove from watch";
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

  private async renderComments(): Promise<void> {
    this.bodyEl.innerHTML = "";
    const newIn = document.createElement("input");
    newIn.className = "og-input";
    newIn.placeholder = "Start a comment thread on selected cell...";

    const listEl = document.createElement("div");
    listEl.className = "og-name-list";

    const reload = async (): Promise<void> => {
      const threads = await this.api.ListThreadComments(this.cb.getActiveSheetId());
      listEl.innerHTML = "";
      if (!Array.isArray(threads) || threads.length === 0) {
        listEl.textContent = "No threaded comments on this sheet.";
        return;
      }
      for (const tc of threads) {
        const card = document.createElement("div");
        card.className = "og-thread-card";
        card.style.border = "1px solid #e2e8f0";
        card.style.borderRadius = "6px";
        card.style.padding = "8px";
        card.style.marginBottom = "8px";
        card.style.opacity = tc.resolved ? "0.7" : "1";

        const hdr = document.createElement("div");
        hdr.style.display = "flex";
        hdr.style.justifyContent = "space-between";
        hdr.style.alignItems = "center";
        hdr.style.marginBottom = "4px";
        const addrBtn = document.createElement("button");
        addrBtn.type = "button";
        addrBtn.className = "og-btn og-btn-sm";
        addrBtn.textContent = `${tc.addr} · ${tc.author}`;
        addrBtn.addEventListener("click", () => {
          this.cb.jumpToCell(tc.row, tc.col);
        });

        const actions = document.createElement("div");
        actions.style.display = "flex";
        actions.style.gap = "4px";

        const resBtn = document.createElement("button");
        resBtn.type = "button";
        resBtn.className = "og-btn og-btn-sm";
        resBtn.textContent = tc.resolved ? "Reopen" : "Resolve";
        resBtn.addEventListener("click", () => {
          void this.api
            .ResolveThreadComment(this.cb.getActiveSheetId(), tc.row, tc.col, !tc.resolved)
            .then((m) => {
              this.cb.onMutation(m);
              return reload();
            })
            .catch((err: unknown) => { this.cb.onError(String(err)); });
        });

        const delBtn = document.createElement("button");
        delBtn.type = "button";
        delBtn.className = "og-btn og-btn-sm";
        delBtn.textContent = "✕";
        delBtn.title = "Delete thread";
        delBtn.addEventListener("click", () => {
          void this.api
            .DeleteThreadComment(this.cb.getActiveSheetId(), tc.row, tc.col)
            .then((m) => {
              this.cb.onMutation(m);
              return reload();
            })
            .catch((err: unknown) => { this.cb.onError(String(err)); });
        });

        actions.append(resBtn, delBtn);
        hdr.append(addrBtn, actions);

        const body = document.createElement("div");
        body.style.fontSize = "12px";
        body.style.marginBottom = "6px";
        body.textContent = tc.resolved ? `[Resolved] ${tc.text}` : tc.text;

        card.append(hdr, body);

        for (const rp of Array.isArray(tc.replies) ? tc.replies : []) {
          const rDiv = document.createElement("div");
          rDiv.style.fontSize = "11px";
          rDiv.style.paddingLeft = "8px";
          rDiv.style.borderLeft = "2px solid #7c3aed";
          rDiv.style.marginBottom = "4px";
          rDiv.textContent = `${rp.author}: ${rp.text}`;
          card.appendChild(rDiv);
        }

        const replyRow = document.createElement("div");
        replyRow.style.display = "flex";
        replyRow.style.gap = "4px";
        const replyIn = document.createElement("input");
        replyIn.className = "og-input";
        replyIn.placeholder = "Reply...";
        const replyBtn = document.createElement("button");
        replyBtn.type = "button";
        replyBtn.className = "og-btn og-btn-sm";
        replyBtn.textContent = "Reply";
        replyBtn.addEventListener("click", () => {
          const txt = replyIn.value.trim();
          if (!txt) return;
          void this.api
            .ReplyThreadComment(this.cb.getActiveSheetId(), tc.row, tc.col, txt)
            .then((m) => {
              this.cb.onMutation(m);
              return reload();
            })
            .catch((err: unknown) => { this.cb.onError(String(err)); });
        });
        replyRow.append(replyIn, replyBtn);
        card.appendChild(replyRow);
        listEl.appendChild(card);
      }
    };

    const addBtn = this.primaryBtn("Add Thread on Active Cell", () => {
      const txt = newIn.value.trim();
      if (!txt) return;
      const sel = this.cb.getSelection();
      void this.api
        .AddThreadComment(this.cb.getActiveSheetId(), sel.r1, sel.c1, txt)
        .then((m) => {
          newIn.value = "";
          this.cb.onMutation(m);
          return reload();
        })
        .catch((err: unknown) => { this.cb.onError(String(err)); });
    });

    this.bodyEl.append(newIn, addBtn, listEl);
    await reload();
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
