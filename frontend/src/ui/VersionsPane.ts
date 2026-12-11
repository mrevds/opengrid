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

/** File → История версий: every save is kept; open an older one or compare it with the current book. */
export function renderVersionsPane(host: HTMLElement, list: VersionDTO[], h: VersionsHandlers): void {
  host.replaceChildren();
  host.appendChild(el("h2", "og-bs-title", "История версий"));
  if (!h.hasFile) {
    host.appendChild(el("p", "og-bs-empty", "Сохраните книгу — после этого каждое сохранение будет попадать в историю."));
    return;
  }
  if (list.length === 0) {
    host.appendChild(el("p", "og-bs-empty", "Пока нет сохранённых версий этого файла."));
    return;
  }
  host.appendChild(el("p", "og-bs-empty", "Копии хранятся на этом компьютере. Сколько версий держать — в «Параметры → Сохранение»."));
  const ul = el("ul", "og-bs-recent og-versions");
  const diffBox = el("div", "og-version-diff");
  list.forEach((v, i) => {
    const li = el("li", "");
    const main = el("div", "og-version-main");
    main.append(
      el("span", "og-bs-recent-name", formatWhen(v.savedAt) + (i === 0 ? " · последняя" : "")),
      el("span", "og-bs-recent-meta", formatSize(v.size))
    );
    const cmp = el("button", "og-btn og-btn-sm", "Сравнить с текущей");
    cmp.type = "button";
    cmp.addEventListener("click", () => {
      diffBox.replaceChildren(el("p", "og-bs-sub", "Сравниваю..."));
      h.compare(v.id).then((d) => { renderDiff(diffBox, d, formatWhen(v.savedAt)); }, (e: unknown) => {
        diffBox.replaceChildren();
        h.onError(String(e));
      });
    });
    const restore = el("button", "og-btn og-btn-sm", "Открыть эту версию");
    restore.type = "button";
    restore.title = "Книга заменится этой версией; файл на диске изменится, только когда вы сохраните";
    restore.addEventListener("click", () => { h.onRestore(v.id); });
    li.append(main, cmp, restore);
    ul.appendChild(li);
  });
  host.append(ul, diffBox);
}

function renderDiff(box: HTMLElement, diffs: VersionDiffDTO[], when: string): void {
  box.replaceChildren();
  if (diffs.length === 0) {
    box.appendChild(el("p", "og-bs-sub", `Версия от ${when} совпадает с текущей книгой.`));
    return;
  }
  box.appendChild(el("h3", "", `Отличия от версии ${when}: ${String(diffs.length)}`));
  const table = el("table", "og-diff-table");
  const head = el("tr", "");
  for (const t of ["Лист", "Ячейка", "Было", "Стало"]) head.appendChild(el("th", "", t));
  table.appendChild(head);
  for (const d of diffs) {
    const tr = el("tr", "");
    tr.append(el("td", "", d.sheet), el("td", "", d.addr), el("td", "og-diff-old", d.old), el("td", "og-diff-new", d.new));
    table.appendChild(tr);
  }
  box.appendChild(table);
}
