import type { VersionDTO, VersionDiffDTO } from "../bridge/types";
import { formatSize, formatWhen } from "./BackstageHome";

export interface VersionsHandlers {
  hasFile: boolean;
  onRestore(id: string): void;
  compare(id: string): Promise<VersionDiffDTO[]>;
  onError(message: string): void;
}

function el<K extends keyof HTMLElementTagNameMap>(tag: K, cls: string, text = ""): HTMLElementTagNameMap[K] {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text) e.textContent = text;
  return e;
}

/** File → Version History: every save is kept; open an older one or compare it with the current book. */
export function renderVersionsPane(host: HTMLElement, list: VersionDTO[], h: VersionsHandlers): void {
  host.replaceChildren();
  host.appendChild(el("h2", "og-bs-title", "Version History"));
  if (!h.hasFile) {
    host.appendChild(el("p", "og-bs-empty", "Save the workbook first — each subsequent save will be recorded in history."));
    return;
  }
  if (list.length === 0) {
    host.appendChild(el("p", "og-bs-empty", "No saved versions of this file yet."));
    return;
  }
  host.appendChild(el("p", "og-bs-empty", "Snapshots are stored locally on this computer. Configure how many versions to keep in Settings → Saving."));
  const ul = el("ul", "og-bs-recent og-versions");
  const diffBox = el("div", "og-version-diff");
  list.forEach((v, i) => {
    const li = el("li", "");
    const main = el("div", "og-version-main");
    main.append(
      el("span", "og-bs-recent-name", formatWhen(v.savedAt) + (i === 0 ? " · latest" : "")),
      el("span", "og-bs-recent-meta", formatSize(v.size))
    );
    const cmp = el("button", "og-btn og-btn-sm", "Compare with current");
    cmp.type = "button";
    cmp.addEventListener("click", () => {
      diffBox.replaceChildren(el("p", "og-bs-sub", "Comparing..."));
      h.compare(v.id).then((d) => { renderDiff(diffBox, d, formatWhen(v.savedAt)); }, (e: unknown) => {
        diffBox.replaceChildren();
        h.onError(String(e));
      });
    });
    const restore = el("button", "og-btn og-btn-sm", "Open this version");
    restore.type = "button";
    restore.title = "Replaces the open workbook with this version; the file on disk changes only when you save";
    restore.addEventListener("click", () => { h.onRestore(v.id); });
    li.append(main, cmp, restore);
    ul.appendChild(li);
  });
  host.append(ul, diffBox);
}

function renderDiff(box: HTMLElement, diffs: VersionDiffDTO[], when: string): void {
  box.replaceChildren();
  if (diffs.length === 0) {
    box.appendChild(el("p", "og-bs-sub", `Version from ${when} matches the current workbook.`));
    return;
  }
  box.appendChild(el("h3", "", `Differences from ${when}: ${String(diffs.length)}`));
  const table = el("table", "og-diff-table");
  const head = el("tr", "");
  for (const t of ["Sheet", "Cell", "Was", "Now"]) head.appendChild(el("th", "", t));
  table.appendChild(head);
  for (const d of diffs) {
    const tr = el("tr", "");
    tr.append(el("td", "", d.sheet), el("td", "", d.addr), el("td", "og-diff-old", d.old), el("td", "og-diff-new", d.new));
    table.appendChild(tr);
  }
  box.appendChild(table);
}
