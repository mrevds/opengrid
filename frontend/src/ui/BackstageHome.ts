import { Icons } from "./Icons";
import type { RecentFile, WorkbookInfo } from "../bridge/types";

export interface BackstageHomeHandlers {
  onOpenRecent(path: string): void;
  onRemoveRecent(path: string): void;
  onClearRecent(): void;
  onPinRecent(path: string, pinned: boolean): void;
  onOpenInNewWindow(path: string): void;
}

const pad = (n: number): string => String(n).padStart(2, "0");

/** Short local date: "сегодня 14:05", "вчера 09:30" or "11.12.2026 09:30". */
export function formatWhen(iso: string, now = new Date()): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const time = `${pad(d.getHours())}:${pad(d.getMinutes())}`;
  const day = (x: Date): number => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const diff = Math.round((day(now) - day(d)) / 86_400_000);
  if (diff === 0) return `сегодня ${time}`;
  if (diff === 1) return `вчера ${time}`;
  return `${pad(d.getDate())}.${pad(d.getMonth() + 1)}.${String(d.getFullYear())} ${time}`;
}

export function formatSize(bytes: number): string {
  if (bytes < 1024) return `${String(bytes)} Б`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1).replace(".", ",")} КБ`;
  return `${(bytes / 1024 / 1024).toFixed(1).replace(".", ",")} МБ`;
}

function section(title: string): HTMLElement {
  const h = document.createElement("h3");
  h.className = "og-bs-h";
  h.textContent = title;
  return h;
}

/** Fills the File page with the open workbook's details and the recent files list. */
export function renderBackstageHome(
  host: HTMLElement,
  info: WorkbookInfo,
  recent: readonly RecentFile[],
  h: BackstageHomeHandlers
): void {
  host.replaceChildren();

  host.appendChild(section("Сведения"));
  const dl = document.createElement("dl");
  dl.className = "og-bs-info";
  const row = (k: string, v: string): void => {
    if (!v) return;
    const dt = document.createElement("dt");
    dt.textContent = k;
    const dd = document.createElement("dd");
    dd.textContent = v;
    dl.append(dt, dd);
  };
  row("Файл", info.name || "Новая книга (не сохранена)");
  row("Папка", info.path ? info.path.slice(0, info.path.length - info.name.length).replace(/[\\/]$/, "") : "");
  row("Размер", info.sizeBytes > 0 ? formatSize(info.sizeBytes) : "");
  row("Изменён", info.modifiedAt ? formatWhen(info.modifiedAt) : "");
  row("Листов", String(info.sheets));
  row("Заполнено ячеек", String(info.cells));
  row("Автор", info.creator);
  row("Последним сохранил", info.lastModifiedBy);
  if (info.dirty) row("Состояние", "Есть несохранённые изменения");
  host.appendChild(dl);

  const head = document.createElement("div");
  head.className = "og-bs-recent-head";
  head.appendChild(section("Последние файлы"));
  if (recent.length > 0) {
    const clear = document.createElement("button");
    clear.type = "button";
    clear.className = "og-bs-link";
    clear.textContent = "Очистить список";
    clear.addEventListener("click", () => { h.onClearRecent(); });
    head.appendChild(clear);
  }
  host.appendChild(head);

  if (recent.length === 0) {
    const empty = document.createElement("p");
    empty.className = "og-bs-empty";
    empty.textContent = "Здесь появятся файлы, которые вы открывали или сохраняли.";
    host.appendChild(empty);
    return;
  }

  const list = document.createElement("ul");
  list.className = "og-bs-recent";
  for (const f of recent) {
    const li = document.createElement("li");
    li.className = f.missing ? "missing" : "";
    const open = document.createElement("button");
    open.type = "button";
    open.className = "og-bs-recent-open";
    open.title = f.missing ? "Файл не найден" : f.path;
    open.disabled = f.missing;
    const name = document.createElement("span");
    name.className = "og-bs-recent-name";
    name.textContent = f.name;
    const meta = document.createElement("span");
    meta.className = "og-bs-recent-meta";
    meta.textContent = f.missing ? `${f.folder} · файл не найден` : `${f.folder} · ${formatWhen(f.openedAt)}`;
    open.append(name, meta);
    open.addEventListener("click", () => { h.onOpenRecent(f.path); });
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "og-bs-recent-remove";
    remove.title = "Убрать из списка";
    remove.textContent = "×";
    remove.addEventListener("click", () => { h.onRemoveRecent(f.path); });
    const pin = document.createElement("button");
    pin.type = "button";
    pin.className = "og-bs-recent-pin" + (f.pinned ? " pinned" : "");
    pin.title = f.pinned ? "Открепить" : "Закрепить вверху списка";
    pin.setAttribute("aria-pressed", String(f.pinned));
    pin.innerHTML = Icons.pin;
    pin.addEventListener("click", () => { h.onPinRecent(f.path, !f.pinned); });
    const win = document.createElement("button");
    win.type = "button";
    win.className = "og-bs-recent-remove og-bs-recent-win";
    win.title = "Открыть в новом окне";
    win.textContent = "⧉";
    win.disabled = f.missing;
    win.addEventListener("click", () => { h.onOpenInNewWindow(f.path); });
    li.append(pin, open, win, remove);
    list.appendChild(li);
  }
  host.appendChild(list);
}
