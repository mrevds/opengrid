// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import type { NamedCellStyle } from "../bridge/types";
import { CellStylesGallery } from "./CellStylesGallery";

const flushPromises = (): Promise<void> => new Promise((resolve) => { setTimeout(resolve, 0); });

describe("CellStylesGallery", () => {
  afterEach(() => {
    document.body.innerHTML = "";
  });

  it("renders live preview tiles grouped by category and invokes onApply", () => {
    const gallery = new CellStylesGallery();
    const anchor = document.createElement("button");
    document.body.appendChild(anchor);

    const onApply = vi.fn();
    const styles: NamedCellStyle[] = [
      {
        id: "good",
        name: "Good",
        category: "Good, Bad and Neutral",
        builtIn: true,
        style: { fill: "#C6EFCE", font: { color: "#006100", bold: true } }
      },
      {
        id: "custom-1",
        name: "KPI Accent",
        category: "Custom",
        builtIn: false,
        style: { fill: "#DBEAFE", font: { color: "#1E3A8A", bold: true } }
      }
    ];

    gallery.open(anchor, styles, {
      onApply,
      onSaveFromActiveCell: vi.fn().mockResolvedValue(undefined),
      onSaveCustom: vi.fn().mockResolvedValue(undefined),
      onDeleteCustom: vi.fn().mockResolvedValue(undefined),
      onReload: vi.fn().mockResolvedValue(styles)
    });

    const tiles = document.querySelectorAll(".og-cs-tile");
    expect(tiles.length).toBe(2);
    const btn = tiles[1]?.querySelector(".og-cs-tile-btn") as HTMLButtonElement | undefined;
    expect(btn?.textContent).toBe("KPI Accent");
    btn?.click();
    expect(onApply).toHaveBeenCalledWith("custom-1");
  });

  it("preserves existing style attributes when editing a custom style without renaming", async () => {
    const gallery = new CellStylesGallery();
    const anchor = document.createElement("button");
    document.body.appendChild(anchor);

    const onSaveCustom = vi.fn().mockResolvedValue(undefined);
    const onDeleteCustom = vi.fn().mockResolvedValue(undefined);
    const styles: NamedCellStyle[] = [
      {
        id: "custom-1",
        name: "KPI Accent",
        category: "Custom",
        builtIn: false,
        style: {
          fill: "#DBEAFE",
          font: {
            family: "Georgia",
            size: 14,
            bold: true,
            italic: true,
            underline: true,
            strikethrough: true,
            color: "#1E3A8A"
          },
          borders: {
            bottom: { line: 2, color: "#0F172A" }
          },
          align: {
            h: 2,
            v: 0,
            wrap: true
          },
          numFmt: "$#,##0.00"
        }
      }
    ];

    gallery.open(anchor, styles, {
      onApply: vi.fn(),
      onSaveFromActiveCell: vi.fn().mockResolvedValue(undefined),
      onSaveCustom,
      onDeleteCustom,
      onReload: vi.fn().mockResolvedValue(styles)
    });

    const editBtn = document.querySelector<HTMLButtonElement>(".og-cs-op-btn[title='Modify custom style']");
    expect(editBtn).not.toBeNull();
    editBtn?.click();

    const editor = document.querySelector<HTMLElement>(".og-cs-editor");
    expect(editor).not.toBeNull();
    const fillInput = editor?.querySelector<HTMLInputElement>("input[title='Fill color']");
    const colorInput = editor?.querySelector<HTMLInputElement>("input[title='Font color']");
    const boldCb = editor?.querySelector<HTMLInputElement>("input[type='checkbox']");
    const fmtInput = editor?.querySelector<HTMLInputElement>("input[placeholder*='NumFmt']");
    const saveBtn = editor?.querySelector<HTMLButtonElement>("button");

    if (!fillInput || !colorInput || !boldCb || !fmtInput || !saveBtn) {
      throw new Error("editor inputs not found");
    }

    fillInput.value = "#fef3c7";
    colorInput.value = "#92400e";
    boldCb.checked = false;
    fmtInput.value = "0.0%";
    saveBtn.click();
    await flushPromises();

    expect(onSaveCustom).toHaveBeenCalledTimes(1);
    expect(onSaveCustom).toHaveBeenCalledWith("KPI Accent", "Custom", {
      fill: "#fef3c7",
      font: {
        family: "Georgia",
        size: 14,
        bold: false,
        italic: true,
        underline: true,
        strikethrough: true,
        color: "#92400e"
      },
      borders: {
        bottom: { line: 2, color: "#0F172A" }
      },
      align: {
        h: 2,
        v: 0,
        wrap: true
      },
      numFmt: "0.0%"
    });
    expect(onDeleteCustom).not.toHaveBeenCalled();
  });

  it("deletes the previous custom style when renamed during edit", async () => {
    const gallery = new CellStylesGallery();
    const anchor = document.createElement("button");
    document.body.appendChild(anchor);

    const onSaveCustom = vi.fn().mockResolvedValue(undefined);
    const onDeleteCustom = vi.fn().mockResolvedValue(undefined);
    const styles: NamedCellStyle[] = [
      {
        id: "custom-1",
        name: "KPI Accent",
        category: "Custom",
        builtIn: false,
        style: {
          fill: "#DBEAFE",
          font: { color: "#1E3A8A", bold: true, italic: true }
        }
      }
    ];

    gallery.open(anchor, styles, {
      onApply: vi.fn(),
      onSaveFromActiveCell: vi.fn().mockResolvedValue(undefined),
      onSaveCustom,
      onDeleteCustom,
      onReload: vi.fn().mockResolvedValue(styles)
    });

    const editBtn = document.querySelector<HTMLButtonElement>(".og-cs-op-btn[title='Modify custom style']");
    editBtn?.click();

    const editor = document.querySelector<HTMLElement>(".og-cs-editor");
    const nameInput = editor?.querySelector<HTMLInputElement>("input[placeholder='Style name']");
    const saveBtn = editor?.querySelector<HTMLButtonElement>("button");

    if (!nameInput || !saveBtn) {
      throw new Error("editor controls not found");
    }

    nameInput.value = "KPI Highlight";
    saveBtn.click();
    await flushPromises();

    expect(onSaveCustom).toHaveBeenCalledWith("KPI Highlight", "Custom", {
      fill: "#dbeafe",
      font: {
        color: "#1e3a8a",
        bold: true,
        italic: true
      },
      numFmt: undefined
    });
    expect(onDeleteCustom).toHaveBeenCalledTimes(1);
    expect(onDeleteCustom).toHaveBeenCalledWith("KPI Accent");
  });
});
