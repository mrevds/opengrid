// Dialogs of the Insert tab: header & footer editor and the symbol picker.

export function modalShell(titleText: string): {
  backdrop: HTMLDivElement;
  body: HTMLDivElement;
  footer: HTMLDivElement;
  close: () => void;
} {
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";
  const card = document.createElement("div");
  card.className = "og-modal-card og-modal-wide";
  const head = document.createElement("div");
  head.className = "og-modal-head";
  const title = document.createElement("span");
  title.textContent = titleText;
  const x = document.createElement("button");
  x.type = "button";
  x.className = "og-btn og-btn-sm";
  x.textContent = "✕";
  head.append(title, x);
  const body = document.createElement("div");
  body.className = "og-modal-body";
  const footer = document.createElement("div");
  footer.className = "og-modal-footer";
  card.append(head, body, footer);
  backdrop.appendChild(card);
  const close = (): void => {
    backdrop.remove();
    document.removeEventListener("keydown", onKey, true);
  };
  const onKey = (e: KeyboardEvent): void => {
    if (e.key === "Escape") {
      e.stopPropagation();
      close();
    }
  };
  document.addEventListener("keydown", onKey, true);
  x.addEventListener("click", close);
  backdrop.addEventListener("mousedown", (e) => {
    if (e.target === backdrop) close();
  });
  document.body.appendChild(backdrop);
  return { backdrop, body, footer, close };
}

export function button(label: string, cls: string, onClick: () => void): HTMLButtonElement {
  const b = document.createElement("button");
  b.type = "button";
  b.className = cls;
  b.textContent = label;
  b.addEventListener("click", onClick);
  return b;
}

/** Splits an Excel header/footer code into left, centre and right sections (codes kept as typed). */
export function splitHeaderFooter(code: string): [string, string, string] {
  const out = ["", "", ""];
  let sec = 1;
  let buf = "";
  const flush = (): void => {
    out[sec] = (out[sec] ?? "") + buf;
    buf = "";
  };
  for (let i = 0; i < code.length; i++) {
    const ch = code.charAt(i);
    if (ch === "&" && i + 1 < code.length) {
      const nx = code.charAt(i + 1);
      const up = nx.toUpperCase();
      if (up === "L" || up === "C" || up === "R") {
        flush();
        sec = up === "L" ? 0 : up === "C" ? 1 : 2;
      } else {
        buf += ch + nx;
      }
      i++;
      continue;
    }
    buf += ch;
  }
  flush();
  return [out[0] ?? "", out[1] ?? "", out[2] ?? ""];
}

export function joinHeaderFooter(parts: [string, string, string]): string {
  return (parts[0] ? `&L${parts[0]}` : "") + (parts[1] ? `&C${parts[1]}` : "") + (parts[2] ? `&R${parts[2]}` : "");
}

/** Edits the print header and footer as three sections each, with buttons for page/date/sheet fields. */
export function openHeaderFooterModal(
  header: string,
  footer: string,
  onConfirm: (header: string, footer: string) => void
): void {
  const { body, footer: foot, close } = modalShell("Колонтитулы");
  const hint = document.createElement("div");
  hint.className = "og-field-hint";
  hint.textContent =
    "Печатаются сверху и снизу каждой страницы и сохраняются в .xlsx. Номера страниц выводит Excel; в печати OpenGrid они пока пустые.";
  body.appendChild(hint);

  let lastFocused: HTMLInputElement | null = null;
  const section = (title: string, code: string): HTMLInputElement[] => {
    const lbl = document.createElement("div");
    lbl.className = "og-field-label";
    lbl.textContent = title;
    const row = document.createElement("div");
    row.className = "og-hf-row";
    const parts = splitHeaderFooter(code);
    const inputs = (["Слева", "В центре", "Справа"] as const).map((ph, i) => {
      const inp = document.createElement("input");
      inp.className = "og-input";
      inp.placeholder = ph;
      inp.value = parts[i] ?? "";
      inp.addEventListener("focus", () => { lastFocused = inp; });
      row.appendChild(inp);
      return inp;
    });
    body.append(lbl, row);
    return inputs;
  };
  const headIn = section("Верхний колонтитул", header);
  const footIn = section("Нижний колонтитул", footer);
  lastFocused = headIn[1] ?? null;

  const fields = document.createElement("div");
  fields.className = "og-hf-fields";
  for (const [label, code] of [
    ["Страница", "&P"],
    ["Всего страниц", "&N"],
    ["Дата", "&D"],
    ["Время", "&T"],
    ["Лист", "&A"],
    ["Файл", "&F"]
  ] as const) {
    fields.appendChild(
      button(label, "og-btn og-btn-sm", () => {
        const inp = lastFocused;
        if (!inp) return;
        const at = inp.selectionStart ?? inp.value.length;
        inp.value = inp.value.slice(0, at) + code + inp.value.slice(inp.selectionEnd ?? at);
        inp.focus();
        inp.setSelectionRange(at + code.length, at + code.length);
      })
    );
  }
  const presets = document.createElement("select");
  presets.className = "og-select";
  for (const [label, h, f] of [
    ["Готовые варианты…", "", ""],
    ["Страница N из M внизу", "", "&CСтраница &P из &N"],
    ["Лист слева, дата справа", "&L&A&R&D", ""],
    ["Файл и дата внизу", "", "&L&F&R&D"],
    ["Убрать колонтитулы", "-", "-"]
  ] as const) {
    const o = document.createElement("option");
    o.textContent = label;
    o.value = `${h}\u0000${f}`;
    presets.appendChild(o);
  }
  presets.addEventListener("change", () => {
    const [h, f] = presets.value.split("\u0000");
    const set = (inputs: HTMLInputElement[], code: string): void => {
      const parts = code === "-" ? ["", "", ""] : splitHeaderFooter(code);
      inputs.forEach((inp, i) => { inp.value = parts[i] ?? ""; });
    };
    if (h) set(headIn, h);
    if (f) set(footIn, f);
    presets.selectedIndex = 0;
  });
  fields.appendChild(presets);
  body.appendChild(fields);

  const read = (inputs: HTMLInputElement[]): string =>
    joinHeaderFooter([inputs[0]?.value ?? "", inputs[1]?.value ?? "", inputs[2]?.value ?? ""]);
  foot.append(
    button("Отмена", "og-btn", close),
    button("Готово", "og-btn og-btn-primary", () => {
      close();
      onConfirm(read(headIn), read(footIn));
    })
  );
  headIn[1]?.focus();
}

const SYMBOL_GROUPS: [string, string][] = [
  ["Валюты", "₽ $ € £ ¥ ₸ ₴ ₼ ₾ ₺ ¢ ₹ ₩ ₪ ₫ ₱ ₿"],
  ["Бухгалтерия и текст", "№ § ¶ © ® ™ ° ‰ ‱ † ‡ • · … « » „ “ ” ‘ ’ – — ‐ ¦"],
  ["Математика", "± × ÷ ≈ ≠ ≡ ≤ ≥ ≪ ≫ √ ∛ ∞ ∑ ∏ ∫ ∂ ∆ ∇ π µ Ω α β γ λ σ ¹ ² ³ ½ ⅓ ⅔ ¼ ¾ ⅛"],
  ["Стрелки", "← → ↑ ↓ ↔ ↕ ⇐ ⇒ ⇑ ⇓ ⇔ ↗ ↘ ↙ ↖ ⟶ ⟵ ↻ ↺"],
  ["Отметки", "✓ ✔ ✗ ✘ ☐ ☑ ☒ ★ ☆ ● ○ ◆ ◇ ■ □ ▲ △ ▼ ▽ ► ◄ ⚠ ⛔"]
];

const RECENT_KEY = "opengrid-recent-symbols";

/** Grid of symbols; picking one calls onPick (the dialog stays open so several can be inserted). */
export function openSymbolModal(onPick: (sym: string) => void): void {
  const { body, footer, close } = modalShell("Символ");
  const recent: string[] = (() => {
    try {
      const raw: unknown = JSON.parse(localStorage.getItem(RECENT_KEY) ?? "[]");
      return Array.isArray(raw) ? raw.filter((x): x is string => typeof x === "string").slice(0, 16) : [];
    } catch {
      return [];
    }
  })();
  const preview = document.createElement("div");
  preview.className = "og-symbol-preview";
  preview.textContent = "Наведите на символ, щёлкните, чтобы вставить в ячейку";

  const groups: [string, string[]][] = [];
  if (recent.length > 0) groups.push(["Недавние", recent]);
  for (const [name, chars] of SYMBOL_GROUPS) groups.push([name, chars.split(" ")]);
  for (const [name, chars] of groups) {
    const lbl = document.createElement("div");
    lbl.className = "og-field-label";
    lbl.textContent = name;
    const grid = document.createElement("div");
    grid.className = "og-symbol-grid";
    for (const ch of chars) {
      const b = button(ch, "og-symbol-btn", () => {
        const next = [ch, ...recent.filter((r) => r !== ch)].slice(0, 16);
        localStorage.setItem(RECENT_KEY, JSON.stringify(next));
        onPick(ch);
      });
      const code = ch.codePointAt(0) ?? 0;
      b.title = `U+${code.toString(16).toUpperCase().padStart(4, "0")}`;
      b.addEventListener("mouseenter", () => { preview.textContent = `${ch}   U+${code.toString(16).toUpperCase().padStart(4, "0")}`; });
      grid.appendChild(b);
    }
    body.append(lbl, grid);
  }
  body.appendChild(preview);
  footer.append(button("Закрыть", "og-btn og-btn-primary", close));
}

/** Field picker for Insert → Slicer / Timeline on a Pivot Table sheet. */
export function openPivotSlicerModal(
  fields: string[],
  kind: "slicer" | "timeline",
  onConfirm: (selectedFields: string[]) => void
): void {
  const { body, footer, close } = modalShell(
    kind === "timeline" ? "Вставить временную шкалу для сводной" : "Вставить срезы для сводной таблицы"
  );
  const hint = document.createElement("div");
  hint.className = "og-field-label";
  hint.textContent =
    kind === "timeline"
      ? "Выберите поле с датами из источника сводной таблицы:"
      : "Отметьте одно или несколько полей источника сводной таблицы:";
  body.appendChild(hint);

  const list = document.createElement("div");
  list.style.cssText = "display:flex;flex-direction:column;gap:6px;max-height:260px;overflow:auto;padding:4px 0;";
  const boxes: Array<{ field: string; input: HTMLInputElement }> = [];
  for (let i = 0; i < fields.length; i++) {
    const f = fields[i] ?? "";
    const lbl = document.createElement("label");
    lbl.style.cssText = "display:flex;align-items:center;gap:8px;cursor:pointer;font-size:13px;";
    const inp = document.createElement("input");
    inp.type = kind === "timeline" ? "radio" : "checkbox";
    inp.name = "og-pivot-slicer-field";
    inp.checked = i === 0;
    const span = document.createElement("span");
    span.textContent = f;
    lbl.append(inp, span);
    list.appendChild(lbl);
    boxes.push({ field: f, input: inp });
  }
  body.appendChild(list);

  footer.append(
    button("Отмена", "og-btn", close),
    button("Вставить", "og-btn og-btn-primary", () => {
      const picked = boxes.filter((b) => b.input.checked).map((b) => b.field);
      close();
      if (picked.length > 0) onConfirm(picked);
    })
  );
}
