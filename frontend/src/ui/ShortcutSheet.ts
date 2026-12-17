/** Keyboard shortcut reference. Keys use "Mod" for Ctrl (Windows/Linux) or ⌘ (macOS). */
export const SHORTCUT_GROUPS: ReadonlyArray<{ title: string; items: ReadonlyArray<[string, string]> }> = [
  {
    title: "Navigation & Selection",
    items: [
      ["Mod+Arrow", "Jump to edge of data region"],
      ["Mod+Shift+Arrow", "Select to edge of data region"],
      ["End, then Arrow", "End mode: same as Mod+Arrow"],
      ["Home", "Beginning of row"],
      ["Mod+Home / Mod+End", "To A1 / last used cell"],
      ["Mod+Shift+Home / End", "Select to A1 / last used cell"],
      ["Mod+Space", "Select entire column"],
      ["Shift+Space", "Select entire row"],
      ["Mod+A", "Select current region"],
      ["Mod+Shift+Space", "Select entire sheet"],
      ["Mod+Shift+8", "Select current region"],
      ["Mod+PageDown / PageUp", "Next / previous sheet"],
      ["F5, Mod+G", "Go To cell"]
    ]
  },
  {
    title: "Entry & Editing",
    items: [
      ["F2", "Edit active cell"],
      ["Alt+Enter", "New line inside cell"],
      ["Mod+Enter", "Fill all selected cells"],
      ["Mod+D / Mod+R", "Fill down / right"],
      ["Mod+; / Mod+Shift+;", "Insert current date / time"],
      ["Mod+' / Mod+Shift+'", "Copy formula / value from cell above"],
      ["Alt+=", "AutoSum"],
      ["Alt+↓", "Open data validation dropdown"],
      ["Mod+E", "Flash Fill"],
      ["Mod+Z / Mod+Y", "Undo / Redo"],
      ["Mod+C / X / V", "Copy / Cut / Paste"],
      ["Mod+Shift+V", "Paste values"],
      ["Mod+- / Mod+Shift+=", "Delete / Insert cells, rows, columns"],
      ["Shift+F2", "Edit cell comment"],
      ["Shift+F11", "New sheet"]
    ]
  },
  {
    title: "Formatting",
    items: [
      ["Mod+B / I / U", "Bold / Italic / Underline"],
      ["Mod+5", "Strikethrough"],
      ["Mod+1", "Format Cells"],
      ["Mod+Shift+1", "Number 1,234.00"],
      ["Mod+Shift+2", "Time"],
      ["Mod+Shift+3", "Date"],
      ["Mod+Shift+4", "Currency"],
      ["Mod+Shift+5", "Percent"],
      ["Mod+Shift+6", "Scientific"],
      ["Mod+Shift+`", "General"],
      ["Mod+9 / Mod+0", "Hide rows / columns"],
      ["Mod+Shift+9 / 0", "Unhide rows / columns"]
    ]
  },
  {
    title: "Workbook & Search",
    items: [
      ["Mod+N / O / S", "New / Open / Save"],
      ["Mod+P", "Print"],
      ["Mod+F, Mod+H", "Find & Replace (workbook-wide, regex)"],
      ["Mod+Shift+P, Alt+Q", "Command Palette"],
      ["Mod+Shift+L", "Toggle AutoFilter"],
      ["Mod+K", "Insert Hyperlink"],
      ["Mod+`", "Show Formulas"],
      ["F7", "Spelling"],
      ["F9", "Calculate Now"],
      ["F1", "This shortcut reference"]
    ]
  }
];

const CUSTOM_ACTION_LABELS: Record<string, string> = {
  autosum: "AutoSum",
  newSheet: "New sheet",
  autoFilter: "Toggle AutoFilter",
  formatCells: "Format Cells",
  toggleRef: "Toggle absolute reference / Repeat",
  calcNow: "Calculate Now",
  bold: "Bold",
  italic: "Italic",
  underline: "Underline",
  strike: "Strikethrough",
  nextSheet: "Next sheet",
  prevSheet: "Previous sheet",
  newWorkbook: "New workbook",
  comment: "Edit cell comment",
  commandPalette: "Command Palette",
  findReplace: "Find & Replace",
  save: "Save",
  open: "Open file",
  print: "Print",
  goTo: "Go To cell",
  spellcheck: "Spelling",
  flashFill: "Flash Fill",
  fillDown: "Fill down",
  fillRight: "Fill right",
  undo: "Undo",
  redo: "Redo",
  showFormulas: "Show Formulas"
};

export function formatShortcut(keys: string, mod: string): string {
  return keys.replace(/Mod\+/g, mod === "Meta" ? "⌘" : "Ctrl+");
}

/** Opens the shortcut reference. Keys are matched by physical position across keyboard layouts. */
export function openShortcutSheet(mod: string, preset?: string, customShortcuts?: Record<string, string>): void {
  if (document.querySelector(".og-shortcuts")) return;
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop og-shortcuts";
  const card = document.createElement("div");
  card.className = "og-modal-card og-modal-wide";
  card.setAttribute("role", "dialog");
  card.setAttribute("aria-label", "Keyboard Shortcuts");
  const head = document.createElement("div");
  head.className = "og-modal-head";
  const titleWrap = document.createElement("div");
  titleWrap.className = "og-shortcut-title-wrap";
  const title = document.createElement("span");
  title.textContent = "Keyboard Shortcuts";
  const badge = document.createElement("span");
  badge.className = "og-shortcut-badge";
  badge.textContent = preset === "excel" ? "Preset: Excel-like" : "Preset: OpenGrid Default";
  titleWrap.append(title, badge);
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "og-btn og-btn-sm";
  closeBtn.textContent = "✕";
  closeBtn.title = "Close (Esc)";
  head.append(titleWrap, closeBtn);
  const body = document.createElement("div");
  body.className = "og-modal-body og-shortcut-grid";
  for (const g of SHORTCUT_GROUPS) {
    const sec = document.createElement("section");
    const h = document.createElement("h3");
    h.textContent = g.title;
    sec.appendChild(h);
    for (const [keys, what] of g.items) {
      const row = document.createElement("div");
      row.className = "og-shortcut-row";
      const k = document.createElement("kbd");
      k.textContent = formatShortcut(keys, mod);
      const d = document.createElement("span");
      d.textContent = what;
      row.append(k, d);
      sec.appendChild(row);
    }
    body.appendChild(sec);
  }
  const customEntries = customShortcuts ? Object.entries(customShortcuts).filter(([a, k]) => a.trim() !== "" && k.trim() !== "") : [];
  if (customEntries.length > 0) {
    const sec = document.createElement("section");
    sec.className = "og-shortcut-custom";
    const h = document.createElement("h3");
    h.textContent = "Custom Shortcuts";
    sec.appendChild(h);
    for (const [action, keys] of customEntries) {
      const row = document.createElement("div");
      row.className = "og-shortcut-row";
      const k = document.createElement("kbd");
      k.textContent = formatShortcut(keys, mod);
      const d = document.createElement("span");
      d.textContent = CUSTOM_ACTION_LABELS[action] ?? action;
      row.append(k, d);
      sec.appendChild(row);
    }
    body.appendChild(sec);
  }
  const note = document.createElement("p");
  note.className = "og-shortcut-note";
  note.textContent = "Shortcuts work by physical key position across keyboard layouts. Find any ribbon command via the Command Palette.";
  body.appendChild(note);
  card.append(head, body);
  backdrop.appendChild(card);
  document.body.appendChild(backdrop);
  const close = (): void => {
    backdrop.remove();
    window.removeEventListener("keydown", onKey, true);
  };
  const onKey = (e: KeyboardEvent): void => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      close();
    }
  };
  window.addEventListener("keydown", onKey, true);
  closeBtn.addEventListener("click", close);
  backdrop.addEventListener("mousedown", (e) => { if (e.target === backdrop) close(); });
}
