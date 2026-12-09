// Classic Microsoft Excel 10x6 Theme Color Palette + Standard Colors + No Fill / Auto.

const THEME_PALETTE: string[][] = [
  ["#ffffff", "#000000", "#e7e6e6", "#44546a", "#4472c4", "#ed7d31", "#a5a5a5", "#ffc000", "#5b9bd5", "#70ad47"],
  ["#f2f2f2", "#7f7f7f", "#d0cece", "#d6dce4", "#d9e1f2", "#fce4d6", "#ededed", "#fff2cc", "#ddebf7", "#e2efda"],
  ["#d9d9d9", "#595959", "#aeaaaa", "#acb9ca", "#b4c6e7", "#f8cbad", "#dbdbdb", "#ffe699", "#bdd7ee", "#c6e0b4"],
  ["#bfbfbf", "#3f3f3f", "#757171", "#8497b0", "#8ea9db", "#f4b084", "#c9c9c9", "#ffd966", "#9bc2e6", "#a9d08e"],
  ["#a6a6a6", "#262626", "#3a3838", "#333f4f", "#305496", "#c65911", "#7b7b7b", "#bf8f00", "#2f75b5", "#548235"],
  ["#808080", "#0d0d0d", "#171717", "#222b35", "#203764", "#833c0c", "#525252", "#806000", "#1f4e78", "#375623"]
];

const STANDARD_COLORS: string[] = [
  "#c00000", "#ff0000", "#ffc000", "#ffff00", "#92d050", "#00b050", "#00b0f0", "#0070c0", "#002060", "#7030a0"
];

let activePopup: HTMLDivElement | null = null;

export function closeExcelPopups(): void {
  if (activePopup) {
    activePopup.remove();
    activePopup = null;
  }
}

export function openColorPalettePopup(
  anchor: HTMLElement,
  mode: "fill" | "text",
  onSelect: (hex: string) => void
): void {
  closeExcelPopups();
  const rect = anchor.getBoundingClientRect();
  const pop = document.createElement("div");
  pop.className = "og-excel-popup";
  pop.style.left = `${String(Math.min(window.innerWidth - 230, Math.max(8, rect.left)))}px`;
  pop.style.top = `${String(rect.bottom + 4)}px`;

  const clearBtn = document.createElement("button");
  clearBtn.type = "button";
  clearBtn.className = "og-ep-action";
  clearBtn.textContent = mode === "fill" ? "⊘ Нет заливки" : "Автоцвет (чёрный)";
  clearBtn.addEventListener("click", () => {
    closeExcelPopups();
    onSelect("");
  });
  pop.appendChild(clearBtn);

  const lbl1 = document.createElement("div");
  lbl1.className = "og-ep-caption";
  lbl1.textContent = "Цвета темы";
  pop.appendChild(lbl1);

  const grid = document.createElement("div");
  grid.className = "og-color-grid";
  for (const row of THEME_PALETTE) {
    for (const hex of row) {
      const cell = document.createElement("button");
      cell.type = "button";
      cell.className = "og-color-cell";
      cell.style.background = hex;
      cell.title = hex;
      cell.addEventListener("click", () => {
        closeExcelPopups();
        onSelect(hex);
      });
      grid.appendChild(cell);
    }
  }
  pop.appendChild(grid);

  const lbl2 = document.createElement("div");
  lbl2.className = "og-ep-caption";
  lbl2.textContent = "Стандартные цвета";
  pop.appendChild(lbl2);

  const stdRow = document.createElement("div");
  stdRow.className = "og-color-grid";
  for (const hex of STANDARD_COLORS) {
    const cell = document.createElement("button");
    cell.type = "button";
    cell.className = "og-color-cell";
    cell.style.background = hex;
    cell.title = hex;
    cell.addEventListener("click", () => {
      closeExcelPopups();
      onSelect(hex);
    });
    stdRow.appendChild(cell);
  }
  pop.appendChild(stdRow);

  document.body.appendChild(pop);
  activePopup = pop;
  window.setTimeout(() => {
    const onOutside = (e: MouseEvent): void => {
      if (!pop.contains(e.target as Node)) {
        closeExcelPopups();
        window.removeEventListener("mousedown", onOutside);
      }
    };
    window.addEventListener("mousedown", onOutside);
  }, 0);
}

export function openBordersPopup(
  anchor: HTMLElement,
  onSelect: (mode: string) => void
): void {
  closeExcelPopups();
  const rect = anchor.getBoundingClientRect();
  const pop = document.createElement("div");
  pop.className = "og-excel-popup og-borders-popup";
  pop.style.left = `${String(Math.min(window.innerWidth - 210, Math.max(8, rect.left)))}px`;
  pop.style.top = `${String(rect.bottom + 4)}px`;

  const items: Array<[string, string]> = [
    ["all", "⊞ Все границы"],
    ["outer", "□ Внешние границы"],
    ["outer_thick", "▢ Толстые внешние границы"],
    ["bottom", "▁ Нижняя граница"],
    ["bottom_double", "═ Нижняя двойная граница"],
    ["top", "▔ Верхняя граница"],
    ["left", "▏ Левая граница"],
    ["right", "▕ Правая граница"],
    ["dashed", "┄ Пунктирные границы"],
    ["none", "⊘ Нет границ"]
  ];
  for (const [mode, label] of items) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "og-ep-action";
    btn.textContent = label;
    btn.addEventListener("click", () => {
      closeExcelPopups();
      onSelect(mode);
    });
    pop.appendChild(btn);
  }

  document.body.appendChild(pop);
  activePopup = pop;
  window.setTimeout(() => {
    const onOutside = (e: MouseEvent): void => {
      if (!pop.contains(e.target as Node)) {
        closeExcelPopups();
        window.removeEventListener("mousedown", onOutside);
      }
    };
    window.addEventListener("mousedown", onOutside);
  }, 0);
}
