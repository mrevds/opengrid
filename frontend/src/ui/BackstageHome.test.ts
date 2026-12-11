// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from "vitest";
import type { RecentFile, WorkbookInfo } from "../bridge/types";
import { formatSize, formatWhen, renderBackstageHome } from "./BackstageHome";

afterEach(() => {
  document.body.replaceChildren();
});

const info: WorkbookInfo = {
  name: "Альфа.xlsx",
  path: "/zz/Отчёты/Альфа.xlsx",
  sheets: 2,
  cells: 15,
  sizeBytes: 2048,
  modifiedAt: "2026-12-11T10:05:00",
  creator: "Альфа",
  lastModifiedBy: "Бета",
  dirty: true
};

const recent: RecentFile[] = [
  { path: "/zz/Отчёты/Альфа.xlsx", name: "Альфа.xlsx", folder: "/zz/Отчёты", openedAt: "2026-12-11T10:05:00", missing: false, pinned: true },
  { path: "/zz/Бета.csv", name: "Бета.csv", folder: "/zz", openedAt: "2026-12-01T08:00:00", missing: true, pinned: false }
];

describe("File page", () => {
  it("formats dates and sizes", () => {
    const now = new Date(2026, 11, 11, 18, 0);
    expect(formatWhen("2026-12-11T10:05:00", now)).toBe("сегодня 10:05");
    expect(formatWhen("2026-12-10T23:59:00", now)).toBe("вчера 23:59");
    expect(formatWhen("2026-01-02T03:04:00", now)).toBe("02.01.2026 03:04");
    expect(formatWhen("не дата", now)).toBe("");
    expect(formatSize(512)).toBe("512 Б");
    expect(formatSize(2048)).toBe("2,0 КБ");
    expect(formatSize(3 * 1024 * 1024)).toBe("3,0 МБ");
  });

  it("shows workbook details and opens, removes and clears recent files", () => {
    const host = document.createElement("div");
    document.body.appendChild(host);
    const h = {
      onOpenRecent: vi.fn(), onRemoveRecent: vi.fn(), onClearRecent: vi.fn(),
      onPinRecent: vi.fn(), onOpenInNewWindow: vi.fn()
    };
    renderBackstageHome(host, info, recent, h);

    const text = host.textContent;
    expect(text).toContain("/zz/Отчёты");
    expect(text).toContain("2,0 КБ");
    expect(text).toContain("Последним сохранил");
    expect(text).toContain("Есть несохранённые изменения");

    const opens = host.querySelectorAll<HTMLButtonElement>(".og-bs-recent-open");
    expect(opens).toHaveLength(2);
    opens[0]?.click();
    expect(h.onOpenRecent).toHaveBeenCalledWith("/zz/Отчёты/Альфа.xlsx");
    expect(opens[1]?.disabled).toBe(true);
    expect(opens[1]?.textContent).toContain("файл не найден");

    host.querySelectorAll<HTMLButtonElement>(".og-bs-recent-remove:not(.og-bs-recent-win)")[1]?.click();
    expect(h.onRemoveRecent).toHaveBeenCalledWith("/zz/Бета.csv");
    Array.from(host.querySelectorAll("button")).find((b) => b.textContent === "Очистить список")?.click();
    expect(h.onClearRecent).toHaveBeenCalledTimes(1);

    const pins = host.querySelectorAll<HTMLButtonElement>(".og-bs-recent-pin");
    expect(pins[0]?.classList.contains("pinned")).toBe(true);
    pins[0]?.click();
    expect(h.onPinRecent).toHaveBeenCalledWith("/zz/Отчёты/Альфа.xlsx", false);
    pins[1]?.click();
    expect(h.onPinRecent).toHaveBeenLastCalledWith("/zz/Бета.csv", true);
    const wins = host.querySelectorAll<HTMLButtonElement>(".og-bs-recent-win");
    wins[0]?.click();
    expect(h.onOpenInNewWindow).toHaveBeenCalledWith("/zz/Отчёты/Альфа.xlsx");
    expect(wins[1]?.disabled).toBe(true);
  });

  it("describes an unsaved new workbook and an empty list", () => {
    const host = document.createElement("div");
    renderBackstageHome(host, { ...info, name: "", path: "", sizeBytes: 0, modifiedAt: "", creator: "", lastModifiedBy: "", dirty: false }, [], {
      onOpenRecent: vi.fn(),
      onRemoveRecent: vi.fn(),
      onClearRecent: vi.fn(),
      onPinRecent: vi.fn(),
      onOpenInNewWindow: vi.fn()
    });
    expect(host.textContent).toContain("Новая книга (не сохранена)");
    expect(host.textContent).not.toContain("Папка");
    expect(host.textContent).toContain("Здесь появятся файлы");
  });
});
