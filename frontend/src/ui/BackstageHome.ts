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

/** Short local date: "today 14:05", "yesterday 09:30" or "2026-12-11 09:30". */
export function formatWhen(iso: string, now = new Date()): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const time = `${pad(d.getHours())}:${pad(d.getMinutes())}`;
  const day = (x: Date): number => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const diff = Math.round((day(now) - day(d)) / 86_400_000);
  if (diff === 0) return `today ${time}`;
  if (diff === 1) return `yesterday ${time}`;
  return `${String(d.getFullYear())}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${time}`;
}

export function formatSize(bytes: number): string {
  if (bytes < 1024) return `${String(bytes)} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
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

  host.appendChild(section("Workbook Info"));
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
  row("File", info.name || "New workbook (unsaved)");
  row("Folder", info.path ? info.path.slice(0, info.path.length - info.name.length).replace(/[\\/]$/, "") : "");
  row("Size", info.sizeBytes > 0 ? formatSize(info.sizeBytes) : "");
  row("Modified", info.modifiedAt ? formatWhen(info.modifiedAt) : "");
  row("Sheets", String(info.sheets));
  row("Populated cells", String(info.cells));
  row("Author", info.creator);
  row("Last modified by", info.lastModifiedBy);
  if (info.dirty) row("Status", "Unsaved changes");
  host.appendChild(dl);

  const head = document.createElement("div");
  head.className = "og-bs-recent-head";
  head.appendChild(section("Recent Files"));
  if (recent.length > 0) {
    const clear = document.createElement("button");
    clear.type = "button";
    clear.className = "og-bs-link";
    clear.textContent = "Clear list";
    clear.addEventListener("click", () => { h.onClearRecent(); });
    head.appendChild(clear);
  }
  host.appendChild(head);

  if (recent.length === 0) {
    const empty = document.createElement("p");
    empty.className = "og-bs-empty";
    empty.textContent = "Files you open or save will appear here.";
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
    open.title = f.missing ? "File not found" : f.path;
    open.disabled = f.missing;
    const name = document.createElement("span");
    name.className = "og-bs-recent-name";
    name.textContent = f.name;
    const meta = document.createElement("span");
    meta.className = "og-bs-recent-meta";
    meta.textContent = f.missing ? `${f.folder} · file not found` : `${f.folder} · ${formatWhen(f.openedAt)}`;
    open.append(name, meta);
    open.addEventListener("click", () => { h.onOpenRecent(f.path); });
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "og-bs-recent-remove";
    remove.title = "Remove from list";
    remove.textContent = "×";
    remove.addEventListener("click", () => { h.onRemoveRecent(f.path); });
    const pin = document.createElement("button");
    pin.type = "button";
    pin.className = "og-bs-recent-pin" + (f.pinned ? " pinned" : "");
    pin.title = f.pinned ? "Unpin" : "Pin to top of list";
    pin.setAttribute("aria-pressed", String(f.pinned));
    pin.innerHTML = Icons.pin;
    pin.addEventListener("click", () => { h.onPinRecent(f.path, !f.pinned); });
    const win = document.createElement("button");
    win.type = "button";
    win.className = "og-bs-recent-remove og-bs-recent-win";
    win.title = "Open in new window";
    win.textContent = "⧉";
    win.disabled = f.missing;
    win.addEventListener("click", () => { h.onOpenInNewWindow(f.path); });
    li.append(pin, open, win, remove);
    list.appendChild(li);
  }
  host.appendChild(list);
}
