// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { BackendAPI } from "../bridge/api";
import type { MutationResponse, PlatformInfo, UserSettings, WorkbookMeta } from "../bridge/types";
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

function makeMeta(overrides: Partial<WorkbookMeta> = {}): WorkbookMeta {
  return {
    filePath: "/tmp/untrusted.xlsx",
    fileName: "untrusted.xlsx",
    activeSheetId: "s1",
    sheets: [{ id: "s1", name: "Sheet1" }],
    dirty: false,
    canUndo: false,
    canRedo: false,
    undoLabel: "",
    redoLabel: "",
    autoRecalc: true,
    pythonBlocked: false,
    ...overrides
  };
}

function createMockApi(meta: WorkbookMeta) {
  const approvePython = vi.fn<() => Promise<MutationResponse>>(() =>
    Promise.resolve({
      meta: { ...meta, pythonBlocked: false },
      revision: 1,
      fullViewport: false
    })
  );

  const overrides: Record<string, unknown> = {
    GetPlatformInfo: vi.fn(() => Promise.resolve(basePlatform)),
    GetWorkbookMeta: vi.fn(() => Promise.resolve(meta)),
    GetFunctionNames: vi.fn(() => Promise.resolve(["SUM", "IF", "PY"])),
    GetFontFamilies: vi.fn(() => Promise.resolve(["Calibri", "Arial"])),
    ListRecoverySnapshots: vi.fn(() => Promise.resolve([])),
    GetSettings: vi.fn(() => Promise.resolve(baseSettings)),
    GetAbout: vi.fn(() =>
      Promise.resolve({
        appName: "OpenGrid",
        version: "0.0.0",
        commit: "test",
        buildDate: "",
        goVersion: "",
        repoUrl: "https://github.com/opengrid/opengrid",
        developer: "OpenGrid",
        license: "MIT",
        description: ""
      })
    ),
    GetViewport: vi.fn(() =>
      Promise.resolve({
        sheetId: "s1",
        cells: [],
        styles: [],
        colWidths: {},
        rowHeights: {},
        merges: [],
        frozenRows: 0,
        frozenCols: 0,
        maxRow: 0,
        maxCol: 0
      })
    ),
    GetCharts: vi.fn(() => Promise.resolve([])),
    GetImages: vi.fn(() => Promise.resolve([])),
    GetShapes: vi.fn(() => Promise.resolve([])),
    GetSparklines: vi.fn(() => Promise.resolve([])),
    GetComments: vi.fn(() => Promise.resolve([])),
    GetConditionalFormats: vi.fn(() => Promise.resolve([])),
    GetDataValidations: vi.fn(() => Promise.resolve([])),
    GetHyperlinks: vi.fn(() => Promise.resolve([])),
    GetTables: vi.fn(() => Promise.resolve([])),
    GetDefinedNames: vi.fn(() => Promise.resolve([])),
    GetSelectionStats: vi.fn(() => Promise.resolve({ count: 0, numCount: 0, sum: 0, avg: 0, min: 0, max: 0 })),
    GetCellStyle: vi.fn(() => Promise.resolve({})),
    GetCellRaw: vi.fn(() => Promise.resolve("")),
    ListWorkbookTabs: vi.fn(() => Promise.resolve([{ id: "wb1", fileName: meta.fileName, filePath: meta.filePath, active: true, dirty: false }])),
    GetPendingCrashReport: vi.fn(() => Promise.resolve(null)),
    ApprovePythonForWorkbook: approvePython
  };

  const api = new Proxy(overrides, {
    get(target, prop) {
      if (typeof prop === "string" && prop in target) {
        return target[prop];
      }
      return vi.fn(() => Promise.resolve({}));
    }
  }) as unknown as BackendAPI;

  return { api, approvePython };
}

async function flushPromises(): Promise<void> {
  for (let i = 0; i < 8; i++) {
    await Promise.resolve();
  }
}

beforeEach(() => {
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

  // jsdom lacks matchMedia, ResizeObserver, and canvas 2D context.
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
  document.body.replaceChildren();
  vi.restoreAllMocks();
});

describe("PY() workbook trust prompt in AppShell", () => {
  it("does not show the trust prompt when pythonBlocked is false", async () => {
    const root = document.createElement("div");
    document.body.appendChild(root);
    const { api, approvePython } = createMockApi(makeMeta({ pythonBlocked: false }));
    const shell = new AppShell(root, api);
    await shell.mount();
    await flushPromises();

    expect(document.querySelector(".og-modal-backdrop")).toBeNull();
    expect(approvePython).not.toHaveBeenCalled();
  });

  it("shows the trust prompt when pythonBlocked is true and leaves it unapproved on Cancel", async () => {
    const root = document.createElement("div");
    document.body.appendChild(root);
    const { api, approvePython } = createMockApi(makeMeta({ pythonBlocked: true, fileName: "analysis.xlsx" }));
    const shell = new AppShell(root, api);
    await shell.mount();
    await flushPromises();

    const modal = document.querySelector(".og-modal-card");
    expect(modal).not.toBeNull();
    expect(modal?.querySelector(".og-modal-head")?.textContent).toContain("Run Python in this file?");
    expect(modal?.querySelector(".og-modal-body")?.textContent).toContain("analysis.xlsx");
    expect(modal?.querySelector(".og-modal-body")?.textContent).toContain("PY()");

    const buttons = Array.from(modal?.querySelectorAll<HTMLButtonElement>(".og-modal-footer button") ?? []);
    const cancelBtn = buttons.find((b) => b.textContent === "Keep blocked");
    expect(cancelBtn).toBeDefined();
    cancelBtn?.click();
    await flushPromises();

    expect(document.querySelector(".og-modal-backdrop")).toBeNull();
    expect(approvePython).not.toHaveBeenCalled();
  });

  it("invokes ApprovePythonForWorkbook() when clicking Run Python", async () => {
    const root = document.createElement("div");
    document.body.appendChild(root);
    const { api, approvePython } = createMockApi(makeMeta({ pythonBlocked: true, fileName: "py_sheet.xlsx" }));
    const shell = new AppShell(root, api);
    await shell.mount();
    await flushPromises();

    const modal = document.querySelector(".og-modal-card");
    expect(modal).not.toBeNull();

    const buttons = Array.from(modal?.querySelectorAll<HTMLButtonElement>(".og-modal-footer button") ?? []);
    const confirmBtn = buttons.find((b) => b.textContent === "Run Python");
    expect(confirmBtn).toBeDefined();
    confirmBtn?.click();
    await flushPromises();

    expect(approvePython).toHaveBeenCalledTimes(1);
    expect(document.querySelector(".og-modal-backdrop")).toBeNull();
  });
});
