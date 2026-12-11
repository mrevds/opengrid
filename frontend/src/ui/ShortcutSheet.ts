/** Keyboard shortcut reference ("шпаргалка"). Keys use "Mod" for Ctrl (Windows/Linux) or ⌘ (macOS). */
export const SHORTCUT_GROUPS: ReadonlyArray<{ title: string; items: ReadonlyArray<[string, string]> }> = [
  {
    title: "Перемещение и выделение",
    items: [
      ["Mod+стрелка", "К краю блока данных"],
      ["Mod+Shift+стрелка", "Выделить до края блока"],
      ["End, затем стрелка", "Режим End: как Mod+стрелка"],
      ["Home", "В начало строки"],
      ["Mod+Home / Mod+End", "В A1 / в последнюю заполненную ячейку"],
      ["Mod+Shift+Home / End", "Выделить до A1 / до последней ячейки"],
      ["Mod+Пробел", "Выделить столбец целиком"],
      ["Shift+Пробел", "Выделить строку целиком"],
      ["Mod+A", "Выделить текущую область"],
      ["Mod+Shift+Пробел", "Выделить весь лист"],
      ["Mod+Shift+8", "Выделить текущую область"],
      ["Mod+PageDown / PageUp", "Следующий / предыдущий лист"],
      ["F5, Mod+G", "Перейти к ячейке"]
    ]
  },
  {
    title: "Ввод и правка",
    items: [
      ["F2", "Править ячейку"],
      ["Alt+Enter", "Новая строка в ячейке"],
      ["Mod+Enter", "Ввести во все выделенные ячейки"],
      ["Mod+D / Mod+R", "Заполнить вниз / вправо"],
      ["Mod+; / Mod+Shift+;", "Текущая дата / время"],
      ["Mod+' / Mod+Shift+'", "Формула / значение из ячейки выше"],
      ["Alt+=", "Автосумма"],
      ["Alt+↓", "Открыть список проверки данных"],
      ["Mod+E", "Мгновенное заполнение"],
      ["Mod+Z / Mod+Y", "Отменить / вернуть"],
      ["Mod+C / X / V", "Копировать / вырезать / вставить"],
      ["Mod+Shift+V", "Вставить значения"],
      ["Mod+- / Mod+Shift+=", "Удалить / вставить ячейки, строки, столбцы"],
      ["Shift+F2", "Примечание к ячейке"],
      ["Shift+F11", "Новый лист"]
    ]
  },
  {
    title: "Формат",
    items: [
      ["Mod+B / I / U", "Полужирный / курсив / подчёркнутый"],
      ["Mod+5", "Зачёркнутый"],
      ["Mod+1", "Формат ячеек"],
      ["Mod+Shift+1", "Числовой 1 234,00"],
      ["Mod+Shift+2", "Время"],
      ["Mod+Shift+3", "Дата"],
      ["Mod+Shift+4", "Денежный"],
      ["Mod+Shift+5", "Процент"],
      ["Mod+Shift+6", "Экспоненциальный"],
      ["Mod+Shift+`", "Общий"],
      ["Mod+9 / Mod+0", "Скрыть строки / столбцы"],
      ["Mod+Shift+9 / 0", "Показать строки / столбцы"]
    ]
  },
  {
    title: "Книга и поиск",
    items: [
      ["Mod+N / O / S", "Создать / открыть / сохранить"],
      ["Mod+P", "Печать"],
      ["Mod+F, Mod+H", "Найти и заменить (по книге, регулярные выражения)"],
      ["Mod+Shift+P, Alt+Q", "Палитра команд"],
      ["Mod+Shift+L", "Фильтр"],
      ["Mod+K", "Гиперссылка"],
      ["Mod+`", "Показать формулы"],
      ["F7", "Орфография"],
      ["F9", "Пересчитать"],
      ["F1", "Эта шпаргалка"]
    ]
  }
];

export function formatShortcut(keys: string, mod: string): string {
  return keys.replace(/Mod\+/g, mod === "Meta" ? "⌘" : "Ctrl+");
}

/** Opens the shortcut reference. Russian keyboard layout works too: keys are matched by position. */
export function openShortcutSheet(mod: string): void {
  if (document.querySelector(".og-shortcuts")) return;
  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop og-shortcuts";
  const card = document.createElement("div");
  card.className = "og-modal-card og-modal-wide";
  card.setAttribute("role", "dialog");
  card.setAttribute("aria-label", "Сочетания клавиш");
  const head = document.createElement("div");
  head.className = "og-modal-head";
  const title = document.createElement("span");
  title.textContent = "Сочетания клавиш";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "og-btn og-btn-sm";
  closeBtn.textContent = "✕";
  closeBtn.title = "Закрыть (Esc)";
  head.append(title, closeBtn);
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
  const note = document.createElement("p");
  note.className = "og-shortcut-note";
  note.textContent = "Сочетания работают и в русской раскладке. Любую команду ленты можно найти через палитру команд.";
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
