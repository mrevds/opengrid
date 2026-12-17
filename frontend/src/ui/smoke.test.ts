// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { BackendAPI } from "../bridge/api";
import type {
  AboutInfo,
  CellDTO,
  FormulaSuggestion,
  KPICardDTO,
  MutationResponse,
  PageSetup,
  PlatformInfo,
  SelectionStats,
  SheetObjects,
  SheetTab,
  UserSettings,
  ViewportRequest,
  ViewportResponse,
  WorkbookMeta,
  WorkbookTabInfo
} from "../bridge/types";
import { AppShell } from "./AppShell";

const basePlatform: PlatformInfo = {
  os: "darwin",
  arch: "arm64",
  displayServer: "cocoa",
  primaryModifier: "Meta",
  configDir: "/tmp/cfg",
  cacheDir: "/tmp/cache",
  dataDir: "/tmp/data",
  autoSaveDir: "/tmp/autosave"
};

const baseSettings: UserSettings = {
  userName: "",
  theme: "light",
  palette: "copper",
  fontFamily: "Calibri",
  fontSize: 11,
  newSheetCount: 1,
  manualCalc: false,
  iterative: false,
  maxIterations: 100,
  maxChange: 0.001,
  formulaAutocomplete: true,
  r1c1: false,
  allowLocalPython: true,
  enterMove: "down",
  tourDone: true,
  keepVersions: 30,
  showFormulaBar: true,
  showStatusBar: true,
  showGridlines: true,
  defaultZoom: 100,
  autoSave: false,
  autoSaveMinutes: 1,
  defaultFolder: "",
  recentLimit: 20,
  excelLikeMode: false,
  keymapPreset: "default"
};

const defaultPageSetup: PageSetup = {
  custom: false,
  landscape: false,
  paper: "letter",
  margins: { top: 0.75, right: 0.7, bottom: 0.75, left: 0.7, header: 0.3, footer: 0.3 },
  scale: 100,
  fitToPage: false,
  fitWidth: 1,
  fitHeight: 1,
  printGridlines: false,
  printHeadings: false,
  centerH: false,
  centerV: false,
  rowBreaks: [],
  colBreaks: []
};

const defaultAbout: AboutInfo = {
  name: "OpenGrid",
  version: "0.0.0",
  developer: "OpenGrid",
  repoUrl: "https://github.com/opengrid/opengrid"
};

interface UndoEntry {
  sheetId: string;
  r: number;
  c: number;
  prevRaw: string;
  nextRaw: string;
  prevDirty: boolean;
}

interface TabState {
  id: string;
  title: string;
  filePath: string;
  dirty: boolean;
  activeSheetId: string;
  sheets: SheetTab[];
  cells: Map<string, Map<string, string>>;
  kpiCards: Map<string, KPICardDTO[]>;
  undoStack: UndoEntry[];
  redoStack: UndoEntry[];
}

function cellKey(r: number, c: number): string {
  return `${String(r)},${String(c)}`;
}

function createFakeBackend(options?: {
  platform?: PlatformInfo;
  initialSheets?: SheetTab[];
  kpiCards?: Record<string, KPICardDTO[]>;
}) {
  const platform = options?.platform ?? basePlatform;
  let revision = 1;
  let nextTabNum = 2;

  const makeTab = (id: string, title: string, sheets?: SheetTab[]): TabState => {
    const resolvedSheets = sheets ?? [{ id: "s1", name: "Sheet1" }];
    const firstSheet = resolvedSheets[0]?.id ?? "s1";
    const cells = new Map<string, Map<string, string>>();
    for (const s of resolvedSheets) {
      cells.set(s.id, new Map<string, string>());
    }
    const kpiCards = new Map<string, KPICardDTO[]>();
    if (options?.kpiCards) {
      for (const [sid, cards] of Object.entries(options.kpiCards)) {
        kpiCards.set(sid, cards);
      }
    }
    return {
      id,
      title,
      filePath: "",
      dirty: false,
      activeSheetId: firstSheet,
      sheets: resolvedSheets,
      cells,
      kpiCards,
      undoStack: [],
      redoStack: []
    };
  };

  const tabs: TabState[] = [makeTab("wb1", "Book 1", options?.initialSheets)];
  let activeTabId = "wb1";

  const getActiveTab = (): TabState => {
    const found = tabs.find((t) => t.id === activeTabId) ?? tabs[0];
    if (!found) throw new Error("no active workbook tab");
    return found;
  };

  const buildMeta = (tab: TabState = getActiveTab()): WorkbookMeta => {
    const topUndo = tab.undoStack[tab.undoStack.length - 1];
    const topRedo = tab.redoStack[tab.redoStack.length - 1];
    return {
      filePath: tab.filePath,
      fileName: tab.title,
      activeSheetId: tab.activeSheetId,
      sheets: tab.sheets.map((s) => ({ ...s })),
      dirty: tab.dirty,
      canUndo: tab.undoStack.length > 0,
      canRedo: tab.redoStack.length > 0,
      undoLabel: topUndo ? `Edit (${topUndo.nextRaw})` : "",
      redoLabel: topRedo ? `Edit (${topRedo.nextRaw})` : "",
      autoRecalc: true,
      pythonBlocked: false
    };
  };

  const buildMutation = (fullViewport: boolean): MutationResponse => {
    revision += 1;
    return {
      meta: buildMeta(),
      revision,
      fullViewport
    };
  };

  const getSheetCells = (tab: TabState, sheetId: string): Map<string, string> => {
    let sheetMap = tab.cells.get(sheetId);
    if (!sheetMap) {
      sheetMap = new Map<string, string>();
      tab.cells.set(sheetId, sheetMap);
    }
    return sheetMap;
  };

  const setCellRaw = (tab: TabState, sheetId: string, r: number, c: number, raw: string): void => {
    const sheetMap = getSheetCells(tab, sheetId);
    const k = cellKey(r, c);
    if (raw === "") {
      sheetMap.delete(k);
    } else {
      sheetMap.set(k, raw);
    }
  };

  const SetCellInput = vi.fn((sheetId: string, row: number, col: number, raw: string): Promise<MutationResponse> => {
    const tab = getActiveTab();
    const prevRaw = getSheetCells(tab, sheetId).get(cellKey(row, col)) ?? "";
    tab.undoStack.push({
      sheetId,
      r: row,
      c: col,
      prevRaw,
      nextRaw: raw,
      prevDirty: tab.dirty
    });
    tab.redoStack = [];
    setCellRaw(tab, sheetId, row, col, raw);
    tab.dirty = true;
    return Promise.resolve(buildMutation(true));
  });

  const Undo = vi.fn((): Promise<MutationResponse> => {
    const tab = getActiveTab();
    const entry = tab.undoStack.pop();
    if (entry) {
      tab.redoStack.push(entry);
      setCellRaw(tab, entry.sheetId, entry.r, entry.c, entry.prevRaw);
      tab.dirty = entry.prevDirty;
    }
    return Promise.resolve(buildMutation(true));
  });

  const Redo = vi.fn((): Promise<MutationResponse> => {
    const tab = getActiveTab();
    const entry = tab.redoStack.pop();
    if (entry) {
      tab.undoStack.push(entry);
      setCellRaw(tab, entry.sheetId, entry.r, entry.c, entry.nextRaw);
      tab.dirty = true;
    }
    return Promise.resolve(buildMutation(true));
  });

  const NewWorkbookTab = vi.fn((): Promise<MutationResponse> => {
    const id = `wb${String(nextTabNum)}`;
    const title = `Book ${String(nextTabNum)}`;
    nextTabNum += 1;
    tabs.push(makeTab(id, title));
    activeTabId = id;
    return Promise.resolve(buildMutation(true));
  });

  const SwitchWorkbookTab = vi.fn((tabID: string): Promise<MutationResponse> => {
    if (tabs.some((t) => t.id === tabID)) {
      activeTabId = tabID;
    }
    return Promise.resolve(buildMutation(true));
  });

  const CloseWorkbookTab = vi.fn((tabID: string): Promise<MutationResponse> => {
    const idx = tabs.findIndex((t) => t.id === tabID);
    if (idx !== -1 && tabs.length > 1) {
      tabs.splice(idx, 1);
      if (activeTabId === tabID) {
        activeTabId = tabs[Math.max(0, idx - 1)]?.id ?? tabs[0]?.id ?? "";
      }
    }
    return Promise.resolve(buildMutation(true));
  });

  const SwitchSheet = vi.fn((sheetId: string): Promise<MutationResponse> => {
    const tab = getActiveTab();
    if (tab.sheets.some((s) => s.id === sheetId)) {
      tab.activeSheetId = sheetId;
    }
    return Promise.resolve(buildMutation(true));
  });

  const ListKPICards = vi.fn((sheetId: string): Promise<KPICardDTO[]> => {
    const tab = getActiveTab();
    return Promise.resolve([...(tab.kpiCards.get(sheetId) ?? [])]);
  });

  const ListWorkbookTabs = vi.fn((): Promise<WorkbookTabInfo[]> =>
    Promise.resolve(
      tabs.map((t) => ({
        id: t.id,
        title: t.title,
        filePath: t.filePath,
        dirty: t.dirty,
        active: t.id === activeTabId
      }))
    )
  );

  const GetViewport = vi.fn((req: ViewportRequest): Promise<ViewportResponse> => {
    const tab = getActiveTab();
    const sheetMap = getSheetCells(tab, req.sheetId);
    const cells: CellDTO[] = [];
    for (const [key, raw] of sheetMap.entries()) {
      const [rs, cs] = key.split(",");
      const r = Number(rs);
      const c = Number(cs);
      if (r >= req.startRow && r <= req.endRow && c >= req.startCol && c <= req.endCol) {
        cells.push({ r, c, d: raw, raw, k: 2 });
      }
    }
    return Promise.resolve({
      sheetId: req.sheetId,
      revision,
      cells,
      styles: {},
      colWidths: {},
      rowHeights: {},
      merges: [],
      freezeRows: 0,
      freezeCols: 0,
      usedEndRow: 10,
      usedEndCol: 10
    });
  });

  const GetCellRaw = vi.fn((sheetId: string, row: number, col: number): Promise<string> => {
    const tab = getActiveTab();
    return Promise.resolve(getSheetCells(tab, sheetId).get(cellKey(row, col)) ?? "");
  });

  const overrides: Record<string, unknown> = {
    GetPlatformInfo: vi.fn((): Promise<PlatformInfo> => Promise.resolve(platform)),
    GetWorkbookMeta: vi.fn((): Promise<WorkbookMeta> => Promise.resolve(buildMeta())),
    GetFunctionNames: vi.fn((): Promise<string[]> => Promise.resolve(["SUM", "SUMIF", "AVERAGE", "IF", "COUNT", "MIN", "MAX"])),
    GetFontFamilies: vi.fn((): Promise<string[]> => Promise.resolve(["Calibri", "Arial"])),
    ListRecoverySnapshots: vi.fn((): Promise<string[]> => Promise.resolve([])),
    GetSettings: vi.fn((): Promise<UserSettings> => Promise.resolve({ ...baseSettings })),
    SaveSettings: vi.fn((s: UserSettings): Promise<UserSettings> => Promise.resolve(s)),
    GetAbout: vi.fn((): Promise<AboutInfo> => Promise.resolve(defaultAbout)),
    GetPendingCrashReport: vi.fn(() => Promise.resolve(null)),
    GetViewport,
    GetCellRaw,
    GetCellStyle: vi.fn(() => Promise.resolve({})),
    GetSelectionStats: vi.fn((): Promise<SelectionStats> => Promise.resolve({ count: 1, numCount: 0, sum: 0, average: 0, min: 0, max: 0 })),
    CheckFormulaSuggestion: vi.fn((): Promise<FormulaSuggestion> => Promise.resolve({ hasSuggestion: false, suggested: "", reason: "" })),
    GetCharts: vi.fn(() => Promise.resolve([])),
    GetSheetObjects: vi.fn((): Promise<SheetObjects> => Promise.resolve({ shapes: [], slicers: [] })),
    GetPageSetup: vi.fn((): Promise<PageSetup> => Promise.resolve(defaultPageSetup)),
    ListKPICards,
    IsDashboardSheet: vi.fn((sheetId: string): Promise<boolean> => Promise.resolve((getActiveTab().kpiCards.get(sheetId)?.length ?? 0) > 0)),
    ListNames: vi.fn(() => Promise.resolve([])),
    ListWorkbookTabs,
    NewWorkbookTab,
    SwitchWorkbookTab,
    CloseWorkbookTab,
    SwitchSheet,
    SetCellInput,
    Undo,
    Redo
  };

  const api = new Proxy(overrides, {
    get(target, prop) {
      if (typeof prop === "string" && prop in target) {
        return target[prop];
      }
      return vi.fn(() => Promise.resolve([]));
    }
  }) as unknown as BackendAPI;

  return {
    api,
    getActiveTab,
    spies: {
      SetCellInput,
      Undo,
      Redo,
      NewWorkbookTab,
      SwitchWorkbookTab,
      CloseWorkbookTab,
      SwitchSheet,
      ListKPICards
    }
  };
}

function mustQuery(parent: ParentNode, selector: string): HTMLElement {
  const el = parent.querySelector<HTMLElement>(selector);
  if (!el) throw new Error(`Expected element matching "${selector}"`);
  return el;
}

function mustInput(parent: ParentNode, selector: string): HTMLInputElement {
  const el = mustQuery(parent, selector);
  if (!(el instanceof HTMLInputElement)) {
    throw new Error(`Expected HTMLInputElement matching "${selector}"`);
  }
  return el;
}

async function flushPromises(): Promise<void> {
  for (let i = 0; i < 10; i++) {
    await Promise.resolve();
  }
}

let trackedWindowListeners: Array<{
  type: string;
  listener: EventListenerOrEventListenerObject;
  options: boolean | AddEventListenerOptions | undefined;
}> = [];
let unhandledRejections: unknown[] = [];
let consoleErrorSpy: ReturnType<typeof vi.spyOn> | null = null;
const onUnhandledRejection = (ev: PromiseRejectionEvent): void => {
  unhandledRejections.push(ev.reason);
};

beforeEach(() => {
  trackedWindowListeners = [];
  unhandledRejections = [];
  window.addEventListener("unhandledrejection", onUnhandledRejection);

  const origAdd = window.addEventListener.bind(window);
  vi.spyOn(window, "addEventListener").mockImplementation(
    (
      type: string,
      listener: EventListenerOrEventListenerObject,
      options?: boolean | AddEventListenerOptions
    ) => {
      trackedWindowListeners.push({ type, listener, options });
      origAdd(type, listener, options);
    }
  );

  consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => { /* captured */ });

  const store = new Map<string, string>();
  const memoryStorage: Storage = {
    get length() { return store.size; },
    clear() { store.clear(); },
    getItem(key: string) { return store.get(key) ?? null; },
    key(index: number) { return Array.from(store.keys())[index] ?? null; },
    removeItem(key: string) { store.delete(key); },
    setItem(key: string, value: string) { store.set(key, value); }
  };
  Object.defineProperty(globalThis, "localStorage", { value: memoryStorage, configurable: true });
  Object.defineProperty(window, "localStorage", { value: memoryStorage, configurable: true });

  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: vi.fn(),
    removeListener: vi.fn(),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    dispatchEvent: vi.fn()
  }));

  globalThis.ResizeObserver = class ResizeObserver {
    observe(): void { /* no-op */ }
    unobserve(): void { /* no-op */ }
    disconnect(): void { /* no-op */ }
  };

  Element.prototype.scrollIntoView = function scrollIntoView(): void { /* no-op */ };

  const ctxStub = new Proxy(
    {
      measureText: (t: string) => ({ width: t.length * 7 }),
      createLinearGradient: () => ({ addColorStop: vi.fn() }),
      getImageData: () => ({ data: new Uint8ClampedArray(4) })
    },
    {
      get(target, prop) {
        if (prop in target) return (target as Record<string | symbol, unknown>)[prop];
        return vi.fn();
      }
    }
  );
  HTMLCanvasElement.prototype.getContext = vi.fn(() => ctxStub) as unknown as typeof HTMLCanvasElement.prototype.getContext;
});

afterEach(() => {
  const errCalls = consoleErrorSpy?.mock.calls ?? [];
  for (const item of trackedWindowListeners) {
    window.removeEventListener(item.type, item.listener, item.options);
  }
  window.removeEventListener("unhandledrejection", onUnhandledRejection);
  document.body.replaceChildren();
  vi.restoreAllMocks();
  expect(unhandledRejections).toEqual([]);
  expect(errCalls).toEqual([]);
});

describe("OpenGrid End-to-End UI Smoke Tests", () => {
  it("1. Formula + Autocomplete: types =SU, accepts SUM( with Tab, and commits =SUM(A1:A2) on Enter", async () => {
    const root = document.createElement("div");
    document.body.appendChild(root);
    const { api, spies, getActiveTab } = createFakeBackend();
    const shell = new AppShell(root, api);
    await shell.mount();
    await flushPromises();

    const formulaInput = mustInput(root, ".og-formula-input");
    formulaInput.focus();
    formulaInput.value = "=SU";
    formulaInput.selectionStart = 3;
    formulaInput.selectionEnd = 3;
    formulaInput.dispatchEvent(new Event("input", { bubbles: true }));

    const acPopup = mustQuery(document.body, ".og-autocomplete");
    expect(acPopup.style.display).not.toBe("none");
    expect(acPopup.textContent).toContain("SUM");

    formulaInput.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab", code: "Tab", bubbles: true, cancelable: true }));
    expect(formulaInput.value).toBe("=SUM(");

    formulaInput.value = "=SUM(A1:A2)";
    formulaInput.selectionStart = 11;
    formulaInput.selectionEnd = 11;
    formulaInput.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", code: "Enter", bubbles: true, cancelable: true }));
    await flushPromises();

    expect(spies.SetCellInput).toHaveBeenCalledTimes(1);
    expect(spies.SetCellInput).toHaveBeenCalledWith("s1", 0, 0, "=SUM(A1:A2)");
    expect(getActiveTab().cells.get("s1")?.get("0,0")).toBe("=SUM(A1:A2)");
  });

  it("2. Undo / Redo: reverts and restores cell state via primaryModifier+KeyZ and primaryModifier+KeyY", async () => {
    const root = document.createElement("div");
    document.body.appendChild(root);
    const { api, spies, getActiveTab } = createFakeBackend();
    const shell = new AppShell(root, api);
    await shell.mount();
    await flushPromises();

    const formulaInput = mustInput(root, ".og-formula-input");
    formulaInput.focus();
    formulaInput.value = "42000";
    formulaInput.selectionStart = 5;
    formulaInput.selectionEnd = 5;
    formulaInput.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", code: "Enter", bubbles: true, cancelable: true }));
    await flushPromises();

    expect(getActiveTab().cells.get("s1")?.get("0,0")).toBe("42000");

    // Move selection back to A1 (Enter moved down to A2) so formula bar reflects A1 across Undo/Redo.
    const canvas = mustQuery(root, ".og-grid-canvas");
    canvas.focus();
    canvas.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowUp", code: "ArrowUp", bubbles: true, cancelable: true }));
    await flushPromises();
    expect(formulaInput.value).toBe("42000");

    const modInit = basePlatform.primaryModifier === "Meta" ? { metaKey: true } : { ctrlKey: true };

    canvas.dispatchEvent(new KeyboardEvent("keydown", { key: "z", code: "KeyZ", ...modInit, bubbles: true, cancelable: true }));
    await flushPromises();

    expect(spies.Undo).toHaveBeenCalledTimes(1);
    expect(getActiveTab().cells.get("s1")?.get("0,0")).toBeUndefined();
    expect(formulaInput.value).toBe("");

    canvas.dispatchEvent(new KeyboardEvent("keydown", { key: "y", code: "KeyY", ...modInit, bubbles: true, cancelable: true }));
    await flushPromises();

    expect(spies.Redo).toHaveBeenCalledTimes(1);
    expect(getActiveTab().cells.get("s1")?.get("0,0")).toBe("42000");
    expect(formulaInput.value).toBe("42000");
  });

  it("3. Two Workbook Tabs: adds Book 2 via + button and switches back to Book 1", async () => {
    const root = document.createElement("div");
    document.body.appendChild(root);
    const { api, spies } = createFakeBackend();
    const shell = new AppShell(root, api);
    await shell.mount();
    await flushPromises();

    const addBtn = mustQuery(root, ".og-wb-tab-add");
    addBtn.click();
    await flushPromises();

    expect(spies.NewWorkbookTab).toHaveBeenCalledTimes(1);
    let wbTabs = Array.from(root.querySelectorAll<HTMLElement>(".og-wb-tab"));
    expect(wbTabs).toHaveLength(2);
    expect(wbTabs[0]?.querySelector(".og-wb-tab-title")?.textContent).toBe("Book 1");
    expect(wbTabs[1]?.querySelector(".og-wb-tab-title")?.textContent).toBe("Book 2");
    expect(wbTabs[0]?.classList.contains("active")).toBe(false);
    expect(wbTabs[1]?.classList.contains("active")).toBe(true);

    const book1Tab = wbTabs[0];
    if (!book1Tab) throw new Error("Expected Book 1 tab element");
    const book1Btn = mustQuery(book1Tab, ".og-wb-tab-btn");
    book1Btn.click();
    await flushPromises();

    expect(spies.SwitchWorkbookTab).toHaveBeenCalledTimes(1);
    expect(spies.SwitchWorkbookTab).toHaveBeenCalledWith("wb1");

    wbTabs = Array.from(root.querySelectorAll<HTMLElement>(".og-wb-tab"));
    expect(wbTabs[0]?.classList.contains("active")).toBe(true);
    expect(wbTabs[1]?.classList.contains("active")).toBe(false);
  });

  it("4. Dirty Tab Close Prompt: Cancel keeps tab open, Don't Save calls CloseWorkbookTab", async () => {
    const root = document.createElement("div");
    document.body.appendChild(root);
    const { api, spies } = createFakeBackend();
    const shell = new AppShell(root, api);
    await shell.mount();
    await flushPromises();

    // Open a second workbook tab, then switch back to Book 1 and dirty it.
    mustQuery(root, ".og-wb-tab-add").click();
    await flushPromises();
    const firstTabSwitch = mustQuery(
      mustQuery(root, ".og-wb-tab"),
      ".og-wb-tab-btn"
    );
    firstTabSwitch.click();
    await flushPromises();

    const formulaInput = mustInput(root, ".og-formula-input");
    formulaInput.value = "unsaved";
    formulaInput.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", code: "Enter", bubbles: true, cancelable: true }));
    await flushPromises();

    const activeTab = mustQuery(root, ".og-wb-tab.active");
    expect(activeTab.querySelector(".og-wb-tab-dirty")).not.toBeNull();
    mustQuery(activeTab, ".og-wb-tab-close").click();
    await flushPromises();

    let modal = mustQuery(document.body, ".og-modal-card");
    expect(modal.querySelector(".og-modal-body")?.textContent).toContain('Save changes to "Book 1" before closing?');

    const cancelBtn = Array.from(modal.querySelectorAll<HTMLButtonElement>(".og-modal-footer button")).find(
      (b) => b.textContent === "Cancel"
    );
    if (!cancelBtn) throw new Error("Cancel button not found");
    cancelBtn.click();
    await flushPromises();

    expect(spies.CloseWorkbookTab).not.toHaveBeenCalled();
    expect(document.querySelector(".og-modal-card")).toBeNull();
    expect(root.querySelectorAll(".og-wb-tab")).toHaveLength(2);

    // Re-open close prompt and choose Don't Save.
    mustQuery(mustQuery(root, ".og-wb-tab.active"), ".og-wb-tab-close").click();
    await flushPromises();

    modal = mustQuery(document.body, ".og-modal-card");
    const discardBtn = Array.from(modal.querySelectorAll<HTMLButtonElement>(".og-modal-footer button")).find(
      (b) => b.textContent === "Don't Save"
    );
    if (!discardBtn) throw new Error("Don't Save button not found");
    discardBtn.click();
    await flushPromises();

    expect(spies.CloseWorkbookTab).toHaveBeenCalledTimes(1);
    expect(spies.CloseWorkbookTab).toHaveBeenCalledWith("wb1");
    expect(document.querySelector(".og-modal-card")).toBeNull();
    expect(root.querySelectorAll(".og-wb-tab")).toHaveLength(1);
  });

  it("5. Dashboard + KPI Card: switching to dashboard sheet renders .og-dashboard-layer and .og-kpi-card", async () => {
    const root = document.createElement("div");
    document.body.appendChild(root);
    const { api, spies } = createFakeBackend({
      initialSheets: [
        { id: "s1", name: "Sheet1" },
        { id: "s_dash", name: "Dashboard" }
      ],
      kpiCards: {
        s_dash: [
          {
            id: "kpi-1",
            title: "MRR",
            valueRef: "Sheet1!B2",
            x: 40,
            y: 40,
            width: 220,
            height: 120,
            displayValue: "$42k",
            deltaText: "+12%",
            deltaPositive: true
          }
        ]
      }
    });
    const shell = new AppShell(root, api);
    await shell.mount();
    await flushPromises();

    const sheetTabs = Array.from(root.querySelectorAll<HTMLButtonElement>(".og-tab"));
    const dashTab = sheetTabs.find((b) => b.textContent === "Dashboard");
    if (!dashTab) throw new Error("Dashboard sheet tab not found");
    dashTab.click();
    await flushPromises();

    expect(spies.SwitchSheet).toHaveBeenCalledWith("s_dash");
    expect(spies.ListKPICards).toHaveBeenCalledWith("s_dash");

    const layer = mustQuery(root, ".og-dashboard-layer");
    const card = mustQuery(layer, ".og-kpi-card");
    expect(card.querySelector(".og-kpi-title")?.textContent).toBe("MRR");
    expect(card.querySelector(".og-kpi-value")?.textContent).toBe("$42k");
    const delta = mustQuery(card, ".og-kpi-delta");
    expect(delta.textContent).toBe("+12%");
    expect(delta.classList.contains("positive")).toBe(true);
  });
});
