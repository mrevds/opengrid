// @vitest-environment jsdom
// Smoke tests of the Data tab dialogs: each opens, collects what the user typed and hands it on.

import { afterEach, describe, expect, it, vi } from "vitest";
import {
  openAdvancedFilterModal,
  openCSVImportModal,
  openConsolidateModal,
  openDataTableModal,
  openFillSeriesModal,
  openForecastSheetModal,
  openScenarioManagerModal,
  openSolverModal,
  openSpellcheckModal,
  openWorkbookStatsModal,
  type CSVImportDialogApi,
  type ForecastDialogApi,
  type ScenarioItem,
  type ScenarioManagerApi,
  type SpellcheckDialogApi
} from "./DataDialogs";

const modal = (): HTMLElement => {
  const m = document.querySelector<HTMLElement>(".og-modal-card");
  if (!m) throw new Error("modal is not open");
  return m;
};
const btn = (text: string): HTMLButtonElement => {
  const all = Array.from(document.querySelectorAll<HTMLButtonElement>("button"));
  const b = all.reverse().find((x) => x.textContent === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b;
};
const inputs = (): HTMLInputElement[] => Array.from(modal().querySelectorAll<HTMLInputElement>("input.og-input"));
const field = (i: number): HTMLInputElement => {
  const f = inputs()[i];
  if (!f) throw new Error(`no input #${String(i)}`);
  return f;
};
const one = (selector: string, i = 0): Element => {
  const el = modal().querySelectorAll(selector)[i];
  if (!el) throw new Error(`no ${selector} #${String(i)}`);
  return el;
};
const type = (el: HTMLInputElement, value: string): void => {
  el.value = value;
  el.dispatchEvent(new Event("input", { bubbles: true }));
  el.dispatchEvent(new Event("change", { bubbles: true }));
};
const flush = async (): Promise<void> => {
  for (let i = 0; i < 5; i++) await Promise.resolve();
};

afterEach(() => {
  document.body.replaceChildren();
});

describe("advanced filter dialog", () => {
  it("filters in place with the typed ranges", () => {
    const onApply = vi.fn();
    openAdvancedFilterModal({ listRange: "A1:C9" }, onApply);
    const list = field(0);
    const crit = field(1);
    const dest = field(2);
    expect(list.value).toBe("A1:C9");
    expect(dest.disabled).toBe(true);
    type(crit, " F1:F2 ");
    btn("OK").click();
    expect(onApply).toHaveBeenCalledWith({ listRange: "A1:C9", criteriaRange: "F1:F2", copyTo: "", unique: false });
    expect(document.querySelector(".og-modal-card")).toBeNull();
  });

  it("does not close in copy mode until a destination is given", () => {
    const onApply = vi.fn();
    openAdvancedFilterModal({ listRange: "A1:C9" }, onApply);
    const copyMode = one("input[type=radio]", 1) as HTMLInputElement;
    copyMode.checked = true;
    copyMode.dispatchEvent(new Event("change"));
    const dest = field(2);
    expect(dest.disabled).toBe(false);
    btn("OK").click();
    expect(onApply).not.toHaveBeenCalled();
    type(dest, "H1");
    (one("input[type=checkbox]") as HTMLInputElement).checked = true;
    btn("OK").click();
    expect(onApply).toHaveBeenCalledWith(expect.objectContaining({ copyTo: "H1", unique: true }));
  });

  it("closes on Escape without applying", () => {
    const onApply = vi.fn();
    openAdvancedFilterModal({ listRange: "A1:C9" }, onApply);
    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    expect(document.querySelector(".og-modal-card")).toBeNull();
    expect(onApply).not.toHaveBeenCalled();
  });
});

describe("consolidate dialog", () => {
  it("collects unique sources, the function and the options", () => {
    const onApply = vi.fn();
    openConsolidateModal({ reference: "North!A1:B5", dest: "D1" }, onApply);
    const ref = field(0);
    btn("Add").click();
    type(ref, "north!a1:b5"); // same range, other case: ignored
    btn("Add").click();
    type(ref, "South!A1:B5"); // left in the field: added on OK
    (one("select.og-select") as HTMLSelectElement).value = "MAX";
    btn("OK").click();
    expect(onApply).toHaveBeenCalledWith({
      sources: ["North!A1:B5", "South!A1:B5"],
      dest: "D1",
      func: "MAX",
      topRow: true,
      leftCol: true,
      links: false
    });
  });

  it("requires at least one source", () => {
    const onApply = vi.fn();
    openConsolidateModal({ reference: "", dest: "D1" }, onApply);
    btn("OK").click();
    expect(onApply).not.toHaveBeenCalled();
    expect(document.querySelector(".og-modal-card")).not.toBeNull();
  });
});

describe("data table dialog", () => {
  it("needs a row or a column input cell", () => {
    const onApply = vi.fn();
    openDataTableModal("A2:B5", onApply);
    expect(modal().textContent).toContain("A2:B5");
    btn("OK").click();
    expect(onApply).not.toHaveBeenCalled();
    type(field(1), " A1 ");
    btn("OK").click();
    expect(onApply).toHaveBeenCalledWith("", "A1");
  });
});

describe("scenario manager", () => {
  // Spies live outside the API object so assertions do not touch unbound methods.
  const fakeApi = () => {
    const store: ScenarioItem[] = [];
    const save = vi.fn(
      (oldName: string, input: { name: string; comment: string; changingCells: string; values: string[] }) => {
        const cells = input.changingCells.split(";").map((ref, i) => ({ ref: ref.trim(), value: input.values[i] ?? "" }));
        const at = store.findIndex((s) => s.name === oldName);
        const item = { name: input.name, comment: input.comment, cells };
        if (at >= 0) store[at] = item;
        else store.push(item);
        return Promise.resolve();
      }
    );
    const remove = vi.fn((name: string) => {
      store.splice(store.findIndex((s) => s.name === name), 1);
      return Promise.resolve();
    });
    const show = vi.fn(() => Promise.resolve());
    const summary = vi.fn(() => Promise.resolve());
    const onError = vi.fn();
    const api: ScenarioManagerApi = {
      list: () => Promise.resolve(store.map((s) => ({ ...s }))),
      resolve: (changing) => Promise.resolve(changing.split(";").map((ref) => ({ ref: ref.trim(), value: "10" }))),
      save,
      remove,
      show,
      summary,
      onError
    };
    return { api, store, save, remove, show, summary, onError };
  };

  it("adds, shows and deletes a scenario", async () => {
    const f = fakeApi();
    openScenarioManagerModal(f.api, "A1");
    await flush();
    expect(modal().textContent).toContain("No scenarios");

    btn("Add…").click();
    await flush();
    const name = field(0);
    const changing = field(1);
    expect(changing.value).toBe("A1");
    type(name, "Growth");
    const value = field(3);
    expect(value.value).toBe("10"); // current value offered
    type(value, "15");
    btn("Add Scenario").click();
    await flush();
    expect(f.save).toHaveBeenCalledWith("", { name: "Growth", comment: "", changingCells: "A1", values: ["15"] });
    expect(modal().querySelector("option")?.textContent).toBe("Growth");
    expect(modal().textContent).toContain("A1 = 15");

    btn("Show").click();
    await flush();
    expect(f.show).toHaveBeenCalledWith("Growth");

    btn("Delete").click();
    await flush();
    expect(f.remove).toHaveBeenCalledWith("Growth");
    expect(f.store).toHaveLength(0);
    expect(f.onError).not.toHaveBeenCalled();
  });

  it("reports backend errors instead of failing silently", async () => {
    const f = fakeApi();
    f.api.save = () => Promise.reject(new Error("name already exists"));
    openScenarioManagerModal(f.api, "A1");
    await flush();
    btn("Add…").click();
    await flush();
    type(field(0), "Growth");
    btn("Add Scenario").click();
    await flush();
    expect(f.onError).toHaveBeenCalledWith(expect.stringContaining("name already exists"));
  });

  it("asks for result cells and builds the report", async () => {
    const f = fakeApi();
    f.store.push({ name: "Growth", comment: "", cells: [{ ref: "A1", value: "15" }] });
    openScenarioManagerModal(f.api, "A1");
    await flush();
    btn("Summary…").click();
    const field = document.querySelector<HTMLInputElement>(".og-modal-card input");
    if (!field) throw new Error("report prompt is not open");
    field.value = "B1";
    btn("Create Report").click();
    await flush();
    expect(f.summary).toHaveBeenCalledWith("B1");
  });
});

describe("forecast sheet dialog", () => {
  const samplePreview = () => ({
    chart: {
      spec: {
        sheetId: "s",
        title: "Forecast",
        type: "line" as const,
        dataRange: { start: { r: 0, c: 0 }, end: { r: 3, c: 2 } },
        x: 0,
        y: 0,
        width: 400,
        height: 240
      },
      categories: ["01.01.2025", "01.02.2025", "01.03.2025"],
      series: [
        { name: "Actual", values: [10, 20, 0], missing: [false, false, true] },
        { name: "Forecast", values: [0, 20, 30], missing: [true, false, false] }
      ]
    },
    historyCount: 2,
    stepLabel: "1 mo",
    endLabel: "01.03.2025",
    seasonality: 0
  });

  it("renders initial live preview and submits configured forecast options", async () => {
    const preview = vi.fn(() => Promise.resolve(samplePreview()));
    const create = vi.fn(() => Promise.resolve());
    const onError = vi.fn();
    const api: ForecastDialogApi = { preview, create, onError };

    openForecastSheetModal({ timelineRange: "A1:A13", valuesRange: "B1:B13" }, api);
    await flush();

    expect(preview).toHaveBeenCalledWith(
      expect.objectContaining({
        timelineRange: "A1:A13",
        valuesRange: "B1:B13",
        horizon: 6,
        includeConfInt: true,
        confidenceLevel: 0.95,
        seasonality: 1,
        dataCompletion: 1,
        aggregation: 1,
        chartType: "line",
        includeStats: false
      })
    );
    expect(modal().querySelector(".og-pv-chart svg")).not.toBeNull();
    expect(modal().textContent).toContain("step: 1 mo");

    // Change horizon, chart type, confidence level, manual seasonality and stats checkbox.
    type(field(2), "4");
    type(field(3), "90");
    (one("select.og-select", 0) as HTMLSelectElement).value = "column";
    const seasonSel = one("select.og-select", 1) as HTMLSelectElement;
    seasonSel.value = "manual";
    seasonSel.dispatchEvent(new Event("change"));
    type(field(4), "4");
    (one("input[type=checkbox]", 1) as HTMLInputElement).checked = true;

    btn("Create").click();
    await flush();

    expect(create).toHaveBeenCalledWith({
      timelineRange: "A1:A13",
      valuesRange: "B1:B13",
      horizon: 4,
      includeConfInt: true,
      confidenceLevel: 0.9,
      seasonality: 4,
      dataCompletion: 1,
      aggregation: 1,
      chartType: "column",
      includeStats: true
    });
    expect(document.querySelector(".og-modal-card")).toBeNull();
  });

  it("keeps dialog open and reports error if create rejects", async () => {
    const preview = vi.fn(() => Promise.resolve(samplePreview()));
    const create = vi.fn(() => Promise.reject(new Error("date intervals are not uniform")));
    const onError = vi.fn();
    openForecastSheetModal({ timelineRange: "A1:A5", valuesRange: "B1:B5" }, { preview, create, onError });
    await flush();

    btn("Create").click();
    await flush();

    expect(onError).toHaveBeenCalledWith("date intervals are not uniform");
    expect(document.querySelector(".og-modal-card")).not.toBeNull();
  });
});

describe("solver dialog", () => {
  const okMutation = {
    meta: {
      filePath: "",
      fileName: "",
      activeSheetId: "s1",
      sheets: [],
      dirty: true,
      canUndo: true,
      canRedo: false,
      undoLabel: "Solver",
      redoLabel: "",
      autoRecalc: true,
      iterativeCalc: false,
      defaultFontFamily: "",
      defaultFontSize: 11
    },
    revision: 1,
    fullViewport: true
  };

  it("collects objective, changing cells, constraints, options and closes on optimal", async () => {
    const onSolve = vi.fn(() =>
      Promise.resolve({
        mutation: okMutation,
        status: "optimal" as const,
        message: "Solver found a solution",
        methodUsed: "simplex",
        iterations: 3,
        originalObj: 0,
        finalObj: 2600,
        variables: [],
        constraints: []
      })
    );
    openSolverModal({ objectiveCell: "B5", changingCells: "B2:B3" }, onSolve);

    // Add two constraints: C2:C3 <= D2:D3 and B2:B3 int (auto-disables RHS).
    type(field(3), "C2:C3");
    type(field(4), "D2:D3");
    btn("Add").click();

    type(field(3), "B2:B3");
    const opSel = one("select.og-select", 0) as HTMLSelectElement;
    opSel.value = "int";
    opSel.dispatchEvent(new Event("change"));
    expect(field(4).disabled).toBe(true);
    btn("Add").click();

    // Choose Min goal, Simplex method, create Answer Report.
    const minRadio = one("input[type=radio]", 1) as HTMLInputElement;
    minRadio.checked = true;
    minRadio.dispatchEvent(new Event("change"));
    (one("select.og-select", 2) as HTMLSelectElement).value = "simplex";
    (one("input[type=checkbox]", 1) as HTMLInputElement).checked = true;

    btn("Solve").click();
    await flush();

    expect(onSolve).toHaveBeenCalledWith({
      objectiveCell: "B5",
      goal: "min",
      targetValue: 0,
      changingCells: "B2:B3",
      constraints: [
        { cellRef: "C2:C3", op: "<=", rhs: "D2:D3" },
        { cellRef: "B2:B3", op: "int", rhs: "" }
      ],
      nonNegative: true,
      method: "simplex",
      createReport: true
    });
    expect(document.querySelector(".og-modal-card")).toBeNull();
  });

  it("stays open and shows message when solver returns infeasible", async () => {
    const onSolve = vi.fn(() =>
      Promise.resolve({
        mutation: okMutation,
        status: "infeasible" as const,
        message: "Solver could not find a feasible solution",
        methodUsed: "simplex",
        iterations: 2,
        originalObj: 0,
        finalObj: 0,
        variables: [],
        constraints: []
      })
    );
    openSolverModal({ objectiveCell: "B5", changingCells: "B2:B3" }, onSolve);
    btn("Solve").click();
    await flush();

    expect(modal().textContent).toContain("Solver could not find a feasible solution");
    expect(document.querySelector(".og-modal-card")).not.toBeNull();
  });
});

describe("csv import wizard dialog", () => {
  const samplePreview = () => ({
    path: "/tmp/bank.csv",
    fileName: "bank.csv",
    detectedEncoding: "windows-1251",
    detectedDelimiter: ";",
    totalRows: 3,
    numCols: 3,
    suggestedTypes: ["auto", "text", "number"] as ("auto" | "text" | "number")[],
    rows: [
      ["Company", "TaxID", "Amount"],
      ["Acme Corp", "0077012345", "12345.67"]
    ],
    rawRows: [
      ["Company", "TaxID", "Amount"],
      ["Acme Corp", "0077012345", "12 345,67"]
    ]
  });

  it("loads preview with suggested text type, allows changing options and imports", async () => {
    const preview = vi.fn(() => Promise.resolve(samplePreview()));
    const importFile = vi.fn(() => Promise.resolve());
    const onError = vi.fn();
    const api: CSVImportDialogApi = {
      chooseFile: () => Promise.resolve("/tmp/other.csv"),
      preview,
      importFile,
      onError
    };

    openCSVImportModal({ path: "/tmp/bank.csv", activeCellA1: "B2", startRow: 1, startCol: 1 }, api);
    await flush();

    expect(modal().textContent).toContain("windows-1251");
    expect(modal().textContent).toContain("0077012345");
    // Column 1 (TaxID) must default to suggested "text" in its header select.
    const colSels = Array.from(modal().querySelectorAll<HTMLSelectElement>("select.og-csv-col-sel"));
    expect(colSels).toHaveLength(3);
    expect(colSels[1]?.value).toBe("text");

    // Change skipRows to 1, switch column 0 to "skip", and choose activeCell destination.
    type(field(0), "1");
    await flush();
    const colSelsAfter = Array.from(modal().querySelectorAll<HTMLSelectElement>("select.og-csv-col-sel"));
    const firstColSel = colSelsAfter[0];
    if (!firstColSel) throw new Error("missing col select");
    firstColSel.value = "skip";
    firstColSel.dispatchEvent(new Event("change"));
    await flush();

    const activeCellRadio = one("input[type=radio]", 1) as HTMLInputElement;
    activeCellRadio.checked = true;
    activeCellRadio.dispatchEvent(new Event("change"));

    btn("Import").click();
    await flush();

    expect(importFile).toHaveBeenCalledWith(
      expect.objectContaining({
        path: "/tmp/bank.csv",
        skipRows: 1,
        columnTypes: ["skip", "text", "number"],
        destination: "activeCell",
        startRow: 1,
        startCol: 1
      })
    );
    expect(document.querySelector(".og-modal-card")).toBeNull();
  });
});

describe("fill series dialog", () => {
  it("enables date units only for date series and submits configured step/stop", () => {
    const onApply = vi.fn();
    openFillSeriesModal("cols", onApply);

    const dateRadio = modal().querySelector<HTMLInputElement>('input[name="og-fs-type"][value="date"]');
    const weekdayRadio = modal().querySelector<HTMLInputElement>('input[name="og-fs-unit"][value="weekday"]');
    if (!dateRadio || !weekdayRadio) throw new Error("missing radios");
    expect(weekdayRadio.disabled).toBe(true);

    dateRadio.checked = true;
    dateRadio.dispatchEvent(new Event("change"));
    expect(weekdayRadio.disabled).toBe(false);
    weekdayRadio.checked = true;

    type(field(0), "2");
    type(field(1), "46000");
    btn("OK").click();

    expect(onApply).toHaveBeenCalledWith({
      direction: "cols",
      seriesType: "date",
      dateUnit: "weekday",
      step: 2,
      hasStop: true,
      stopValue: 46000,
      trend: false
    });
  });
});

describe("review dialogs (workbook stats and spellcheck)", () => {
  it("renders workbook statistics table", () => {
    openWorkbookStatsModal({
      currentSheet: { name: "Sheet1", dataCells: 12, formulaCells: 4, tables: 1, pivots: 0, charts: 2, images: 0, shapes: 1, comments: 3, merges: 2 },
      workbook: { sheets: 3, dataCells: 40, formulaCells: 10, tables: 2, pivots: 1, charts: 3, images: 1, shapes: 1, comments: 5, merges: 4 }
    });
    expect(modal().textContent).toContain('Sheet "Sheet1"');
    expect(modal().textContent).toContain("40");
    btn("OK").click();
    expect(document.querySelector(".og-modal-card")).toBeNull();
  });

  it("steps through spellcheck issues, replaces and adds to user dictionary", async () => {
    const replace = vi.fn(() => Promise.resolve());
    const addToDictionary = vi.fn(() => Promise.resolve());
    const jumpTo = vi.fn();
    const api: SpellcheckDialogApi = {
      check: () =>
        Promise.resolve([
          { sheetId: "s1", row: 0, col: 0, addr: "A1", word: "Accouting", cellText: "Accouting", suggestions: ["Accounting"] },
          { sheetId: "s1", row: 1, col: 0, addr: "A2", word: "OpenGrid", cellText: "OpenGrid", suggestions: [] }
        ]),
      replace,
      addToDictionary,
      jumpTo,
      onError: vi.fn()
    };
    openSpellcheckModal(api);
    await flush();

    expect(jumpTo).toHaveBeenCalledWith(0, 0);
    expect(field(0).value).toBe("Accouting");
    expect(field(1).value).toBe("Accounting");

    btn("Replace").click();
    await flush();
    expect(replace).toHaveBeenCalledWith("s1", 0, 0, "Accouting", "Accounting");

    expect(field(0).value).toBe("OpenGrid");
    btn("Add to dictionary").click();
    await flush();
    expect(addToDictionary).toHaveBeenCalledWith("OpenGrid");
    expect(modal().textContent).toContain("Spelling check complete");
  });
});
