import type { UpdateInfo } from "../bridge/types";

/** Shows the update check result: up to date, or the new version with the terminal command. */
export function openUpdateDialog(info: UpdateInfo, h: { onCopy(text: string): void; onOpenRelease(url: string): void }): void {
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";
  const card = document.createElement("div");
  card.className = "og-modal-card";
  card.setAttribute("role", "dialog");
  const head = document.createElement("div");
  head.className = "og-modal-head";
  const title = document.createElement("span");
  title.textContent = "Обновления";
  head.appendChild(title);
  const body = document.createElement("div");
  body.className = "og-modal-body og-update";
  const status = document.createElement("p");
  status.className = "og-update-status";
  if (info.newer) {
    status.textContent = `Доступна версия ${info.latest}. У вас ${info.current}.`;
  } else {
    status.textContent = `У вас последняя версия: ${info.current}.`;
  }
  body.appendChild(status);
  if (info.newer) {
    const how = document.createElement("p");
    how.className = "og-an-note";
    how.textContent = "Закройте OpenGrid и выполните в терминале — ставит новую версию поверх, настройки и файлы сохраняются:";
    const cmd = document.createElement("div");
    cmd.className = "og-update-cmd";
    const code = document.createElement("code");
    code.textContent = info.command;
    const copy = document.createElement("button");
    copy.type = "button";
    copy.className = "og-btn og-btn-sm";
    copy.textContent = "Копировать";
    copy.addEventListener("click", () => { h.onCopy(info.command); });
    cmd.append(code, copy);
    body.append(how, cmd);
    if (info.notes.trim()) {
      const notes = document.createElement("pre");
      notes.className = "og-update-notes";
      notes.textContent = info.notes;
      body.appendChild(notes);
    }
  }
  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  const close = (): void => {
    window.removeEventListener("keydown", onKey, true);
    backdrop.remove();
  };
  const onKey = (e: KeyboardEvent): void => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      close();
    }
  };
  if (info.newer && info.url) {
    const page = document.createElement("button");
    page.type = "button";
    page.className = "og-btn";
    page.textContent = "Что нового";
    page.addEventListener("click", () => { h.onOpenRelease(info.url); });
    footer.appendChild(page);
  }
  const ok = document.createElement("button");
  ok.type = "button";
  ok.className = "og-btn og-btn-primary";
  ok.textContent = "Закрыть";
  ok.addEventListener("click", close);
  footer.appendChild(ok);
  backdrop.addEventListener("click", (e) => { if (e.target === backdrop) close(); });
  window.addEventListener("keydown", onKey, true);
  card.append(head, body, footer);
  backdrop.appendChild(card);
  document.body.appendChild(backdrop);
  ok.focus();
}
