export interface PaletteCommand {
  label: string;
  where: string;
  shortcut?: string;
  run(): void;
}

/** Scores label against query: all words must be present; word starts rank higher. -1 = no match. */
export function scoreCommand(cmd: PaletteCommand, query: string): number {
  const q = query.trim().toLowerCase();
  if (!q) return 0;
  const hay = `${cmd.label} ${cmd.where}`.toLowerCase();
  let score = 0;
  for (const word of q.split(/\s+/)) {
    const i = hay.indexOf(word);
    if (i < 0) return -1;
    score += i === 0 ? 30 : /[\s›—(«"-]/.test(hay[i - 1] ?? "") ? 20 : 5;
    if (cmd.label.toLowerCase().includes(word)) score += 10;
  }
  return score - Math.min(cmd.label.length, 60) / 10;
}

export function filterCommands(cmds: PaletteCommand[], query: string, limit = 50): PaletteCommand[] {
  if (!query.trim()) return cmds.slice(0, limit);
  return cmds
    .map((c) => ({ c, s: scoreCommand(c, query) }))
    .filter((x) => x.s >= 0)
    .sort((a, b) => b.s - a.s)
    .slice(0, limit)
    .map((x) => x.c);
}

/** Opens the command palette over the window; returns a close function. */
export function openCommandPalette(cmds: PaletteCommand[], onClose?: () => void): () => void {
  const backdrop = document.createElement("div");
  backdrop.className = "og-palette-backdrop";
  const box = document.createElement("div");
  box.className = "og-palette";
  box.setAttribute("role", "dialog");
  box.setAttribute("aria-label", "Command Palette");
  const input = document.createElement("input");
  input.className = "og-palette-input";
  input.placeholder = "Search commands: \"merge\", \"filter\", \"freeze\"...";
  input.setAttribute("aria-label", "Command");
  const list = document.createElement("div");
  list.className = "og-palette-list";
  list.setAttribute("role", "listbox");
  box.append(input, list);
  backdrop.appendChild(box);
  document.body.appendChild(backdrop);

  let shown: PaletteCommand[] = [];
  let sel = 0;
  const close = (): void => {
    backdrop.remove();
    onClose?.();
  };
  const run = (c: PaletteCommand | undefined): void => {
    if (!c) return;
    close();
    c.run();
  };
  const render = (): void => {
    shown = filterCommands(cmds, input.value);
    sel = Math.min(sel, Math.max(0, shown.length - 1));
    list.innerHTML = "";
    if (shown.length === 0) {
      const empty = document.createElement("div");
      empty.className = "og-palette-empty";
      empty.textContent = "No matching commands";
      list.appendChild(empty);
      return;
    }
    shown.forEach((c, i) => {
      const row = document.createElement("div");
      row.className = "og-palette-item" + (i === sel ? " active" : "");
      row.setAttribute("role", "option");
      row.setAttribute("aria-selected", String(i === sel));
      const name = document.createElement("span");
      name.className = "og-palette-label";
      name.textContent = c.label;
      const where = document.createElement("span");
      where.className = "og-palette-where";
      where.textContent = c.shortcut ? `${c.where} · ${c.shortcut}` : c.where;
      row.append(name, where);
      row.addEventListener("mousedown", (e) => {
        e.preventDefault();
        run(c);
      });
      list.appendChild(row);
    });
    list.children[sel]?.scrollIntoView({ block: "nearest" });
  };
  input.addEventListener("input", () => {
    sel = 0;
    render();
  });
  input.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      sel = Math.min(sel + 1, shown.length - 1);
      render();
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      sel = Math.max(sel - 1, 0);
      render();
    } else if (e.key === "Enter") {
      e.preventDefault();
      run(shown[sel]);
    } else if (e.key === "Escape") {
      e.preventDefault();
      close();
    }
  });
  backdrop.addEventListener("mousedown", (e) => {
    if (e.target === backdrop) close();
  });
  render();
  input.focus();
  return close;
}
