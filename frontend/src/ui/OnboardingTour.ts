export interface TourStep {
  /** CSS selector of the highlighted part of the window; missing elements are skipped. */
  target: string;
  title: string;
  text: string;
}

export const TOUR_STEPS: readonly TourStep[] = [
  {
    target: ".og-ribbon-tabs",
    title: "Лента",
    text: "Команды разложены по вкладкам: Главная, Вставка, Разметка страницы, Формулы, Данные, Рецензирование, Вид."
  },
  {
    target: ".og-ribbon-file-btn",
    title: "Файл",
    text: "Открыть, сохранить, история версий и параметры. Последние файлы можно закрепить."
  },
  {
    target: ".og-formula-bar",
    title: "Строка формул",
    text: "Формулы пишутся по-русски или по-английски: =СУММ(A1:A10) и =SUM(A1:A10) работают одинаково."
  },
  {
    target: ".og-workspace",
    title: "Таблица",
    text: "Привычные сочетания клавиш. Вставка таблиц из других программ и Google Таблиц сохраняет оформление."
  },
  {
    target: ".og-status-bar",
    title: "Строка состояния",
    text: "Сумма, среднее, минимум и максимум выделения. Щелчок по числу копирует его."
  },
  {
    target: ".og-ribbon-tabs",
    title: "Не можете найти команду?",
    text: "Ctrl+Shift+P (на Mac ⌘⇧P) или Alt+Q открывает поиск по всем командам. F1 — шпаргалка по клавишам."
  }
];

/** Shows the first-run tour; onDone runs when it is finished or skipped. */
export function startTour(steps: readonly TourStep[], onDone: () => void): () => void {
  const layer = document.createElement("div");
  layer.className = "og-tour";
  const spot = document.createElement("div");
  spot.className = "og-tour-spot";
  const card = document.createElement("div");
  card.className = "og-tour-card";
  card.setAttribute("role", "dialog");
  const title = document.createElement("h3");
  const text = document.createElement("p");
  const foot = document.createElement("div");
  foot.className = "og-tour-foot";
  const counter = document.createElement("span");
  counter.className = "og-tour-count";
  const skip = document.createElement("button");
  skip.type = "button";
  skip.className = "og-btn og-btn-sm";
  skip.textContent = "Пропустить";
  const next = document.createElement("button");
  next.type = "button";
  next.className = "og-btn og-btn-sm og-btn-primary";
  foot.append(counter, skip, next);
  card.append(title, text, foot);
  layer.append(spot, card);
  document.body.appendChild(layer);

  const visible = steps.filter((s) => document.querySelector(s.target));
  let i = 0;
  let closed = false;
  const close = (): void => {
    if (closed) return;
    closed = true;
    layer.remove();
    window.removeEventListener("keydown", onKey, true);
    window.removeEventListener("resize", show);
    onDone();
  };
  function show(): void {
    const step = visible[i];
    if (!step) {
      close();
      return;
    }
    const target = document.querySelector(step.target);
    const r = target?.getBoundingClientRect() ?? new DOMRect(0, 0, 0, 0);
    const pad = 4;
    spot.style.left = `${String(r.left - pad)}px`;
    spot.style.top = `${String(r.top - pad)}px`;
    spot.style.width = `${String(r.width + pad * 2)}px`;
    spot.style.height = `${String(r.height + pad * 2)}px`;
    // Card under the target, or above it when there is no room below.
    const below = r.bottom + 12;
    const cardH = 150;
    card.style.top = `${String(below + cardH < window.innerHeight ? below : Math.max(12, r.top - cardH - 12))}px`;
    card.style.left = `${String(Math.max(12, Math.min(r.left, window.innerWidth - 360)))}px`;
    title.textContent = step.title;
    text.textContent = step.text;
    counter.textContent = `${String(i + 1)} из ${String(visible.length)}`;
    next.textContent = i === visible.length - 1 ? "Готово" : "Далее";
  }
  const onKey = (e: KeyboardEvent): void => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      close();
    } else if (e.key === "Enter" || e.key === "ArrowRight") {
      e.preventDefault();
      e.stopPropagation();
      i++;
      show();
    }
  };
  next.addEventListener("click", () => {
    i++;
    show();
  });
  skip.addEventListener("click", close);
  window.addEventListener("keydown", onKey, true);
  window.addEventListener("resize", show);
  show();
  next.focus();
  return close;
}
