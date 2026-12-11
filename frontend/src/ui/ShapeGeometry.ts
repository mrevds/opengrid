// Geometry of floating shapes in a 0..100 box (stretched to the shape's size), shared by the sheet
// overlay and the Insert → Shapes gallery. Kind names are DrawingML preset names, as stored in .xlsx.
import type { ShapeKind } from "../bridge/types";

export interface ShapeGeom {
  tag: "rect" | "ellipse" | "line" | "polygon" | "path";
  attrs: Record<string, string>;
  /** Text area as CSS inset (top right bottom left, %), when it differs from the whole box. */
  textInset?: string;
}

function star(points: number, outer: number, inner: number, cx: number, cy: number): string {
  const out: string[] = [];
  for (let i = 0; i < points * 2; i++) {
    const r = i % 2 === 0 ? outer : inner;
    const a = -Math.PI / 2 + (i * Math.PI) / points;
    out.push(`${(cx + r * Math.cos(a)).toFixed(1)},${(cy + r * Math.sin(a)).toFixed(1)}`);
  }
  return out.join(" ");
}

const poly = (points: string, textInset?: string): ShapeGeom => ({
  tag: "polygon",
  attrs: { points },
  textInset
});
const path = (d: string, textInset?: string, extra: Record<string, string> = {}): ShapeGeom => ({
  tag: "path",
  attrs: { d, ...extra },
  textInset
});

export function shapeGeometry(kind: ShapeKind): ShapeGeom {
  switch (kind) {
    case "ellipse":
      return {
        tag: "ellipse",
        attrs: { cx: "50", cy: "50", rx: "49", ry: "49" },
        textInset: "15% 15% 15% 15%"
      };
    case "line":
      return { tag: "line", attrs: { x1: "0", y1: "0", x2: "100", y2: "100" } };
    case "rect":
    case "textbox":
      return { tag: "rect", attrs: { x: "0.5", y: "0.5", width: "99", height: "99" } };
    case "roundRect":
      return {
        tag: "rect",
        attrs: { x: "0.5", y: "0.5", width: "99", height: "99", rx: "12", ry: "12" }
      };
    case "triangle":
      return poly("50,1 99,99 1,99", "45% 22% 4% 22%");
    case "rtTriangle":
      return poly("1,1 1,99 99,99", "45% 45% 4% 4%");
    case "diamond":
      return poly("50,1 99,50 50,99 1,50", "25% 25% 25% 25%");
    case "pentagon":
      return poly("50,1 99,38 80,99 20,99 1,38", "25% 15% 5% 15%");
    case "hexagon":
      return poly("25,1 75,1 99,50 75,99 25,99 1,50", "5% 18% 5% 18%");
    case "octagon":
      return poly("30,1 70,1 99,30 99,70 70,99 30,99 1,70 1,30", "12% 12% 12% 12%");
    case "parallelogram":
      return poly("25,1 99,1 75,99 1,99", "5% 22% 5% 22%");
    case "trapezoid":
      return poly("25,1 75,1 99,99 1,99", "5% 18% 5% 18%");
    case "star4":
      return poly(star(4, 49, 19, 50, 50), "32% 32% 32% 32%");
    case "star5":
      return poly(star(5, 49, 20, 50, 53), "38% 30% 22% 30%");
    case "star6":
      return poly(star(6, 49, 26, 50, 50), "30% 26% 30% 26%");
    case "star8":
      return poly(star(8, 49, 28, 50, 50), "28% 26% 28% 26%");
    case "plus":
      return poly(
        "35,1 65,1 65,35 99,35 99,65 65,65 65,99 35,99 35,65 1,65 1,35 35,35",
        "35% 5% 35% 5%"
      );
    case "can":
      return path(
        "M1,12 A49,11 0 0 1 99,12 L99,88 A49,11 0 0 1 1,88 Z M1,12 A49,11 0 0 0 99,12",
        "25% 5% 12% 5%"
      );
    case "frame":
      return path("M1,1 H99 V99 H1 Z M13,13 V87 H87 V13 Z", "15% 15% 15% 15%", {
        "fill-rule": "evenodd"
      });
    case "cloud":
      return path(
        "M24,78 C11,78 2,70 2,58 C2,48 9,41 18,39 C19,24 31,14 45,14 C56,14 66,20 70,30 C74,28 78,28 82,29 C92,32 98,42 98,53 C98,67 88,78 74,78 Z",
        "26% 14% 24% 14%"
      );
    case "heart":
      return path(
        "M50,96 C46,92 4,62 4,32 C4,15 17,4 32,4 C41,4 47,9 50,16 C53,9 59,4 68,4 C83,4 96,15 96,32 C96,62 54,92 50,96 Z",
        "22% 20% 34% 20%"
      );
    case "lightningBolt":
      return poly("40,1 85,1 55,40 82,40 24,99 42,54 18,54", "20% 25% 25% 25%");
    case "sun":
      return poly(star(12, 49, 34, 50, 50), "26% 26% 26% 26%");
    case "moon":
      return path(
        "M68,6 C34,6 10,26 10,50 C10,74 34,94 68,94 C48,84 40,68 40,50 C40,32 48,16 68,6 Z",
        "25% 48% 25% 14%"
      );
    case "donut":
      return path(
        "M50,1 A49,49 0 1 0 50,99 A49,49 0 1 0 50,1 Z M50,24 A26,26 0 1 1 50,76 A26,26 0 1 1 50,24 Z",
        "26% 26% 26% 26%",
        { "fill-rule": "evenodd" }
      );
    case "cube":
      return path(
        "M1,22 L22,1 H99 V78 L78,99 H1 Z M1,22 H78 V99 M78,22 L99,1",
        "24% 24% 4% 4%"
      );
    case "foldedCorner":
      return path(
        "M1,1 H99 V78 L78,99 H1 Z M78,99 V78 H99",
        "6% 8% 22% 6%"
      );
    case "bevel":
      return path(
        "M1,1 H99 V99 H1 Z M14,14 H86 V86 H14 Z M1,1 L14,14 M99,1 L86,14 M99,99 L86,86 M1,99 L14,86",
        "16% 16% 16% 16%"
      );
    case "rightArrow":
      return poly("0,28 64,28 64,2 99,50 64,98 64,72 0,72", "28% 30% 28% 2%");
    case "leftArrow":
      return poly("99,28 36,28 36,2 1,50 36,98 36,72 99,72", "28% 2% 28% 30%");
    case "upArrow":
      return poly("28,99 28,36 2,36 50,1 98,36 72,36 72,99", "36% 28% 2% 28%");
    case "downArrow":
      return poly("28,1 72,1 72,64 98,64 50,99 2,64 28,64", "2% 28% 36% 28%");
    case "leftRightArrow":
      return poly("1,50 22,2 22,28 78,28 78,2 99,50 78,98 78,72 22,72 22,98", "28% 22% 28% 22%");
    case "upDownArrow":
      return poly("50,1 98,22 72,22 72,78 98,78 50,99 2,78 28,78 28,22 2,22", "22% 28% 22% 28%");
    case "quadArrow":
      return poly(
        "50,1 66,18 57,18 57,43 82,43 82,34 99,50 82,66 82,57 57,57 57,82 66,82 50,99 34,82 43,82 43,57 18,57 18,66 1,50 18,34 18,43 43,43 43,18 34,18",
        "28% 28% 28% 28%"
      );
    case "chevron":
      return poly("1,1 75,1 99,50 75,99 1,99 25,50", "5% 25% 5% 25%");
    case "homePlate":
      return poly("1,1 75,1 99,50 75,99 1,99", "5% 25% 5% 4%");
    case "wedgeRectCallout":
      return path("M1,1 H99 V70 H45 L22,99 L28,70 H1 Z", "3% 4% 32% 4%");
    case "wedgeRoundRectCallout":
      return path(
        "M9,1 H91 Q99,1 99,9 V62 Q99,70 91,70 H45 L22,99 L28,70 H9 Q1,70 1,62 V9 Q1,1 9,1 Z",
        "4% 6% 32% 6%"
      );
    case "wedgeEllipseCallout":
      return path("M25.5,64.4 A49,34 0 1 1 37.3,67.8 L18,99 Z", "12% 14% 38% 14%");
    case "cloudCallout":
      return path(
        "M24,68 C11,68 2,61 2,50 C2,41 9,35 18,33 C19,19 31,10 45,10 C56,10 66,16 70,25 C74,23 78,23 82,24 C92,27 98,36 98,46 C98,58 88,68 74,68 Z M30,78 A5,5 0 1 0 30,88 A5,5 0 1 0 30,78 Z M20,90 A3.5,3.5 0 1 0 20,97 A3.5,3.5 0 1 0 20,90 Z",
        "18% 14% 34% 14%"
      );
    case "flowChartProcess":
      return { tag: "rect", attrs: { x: "0.5", y: "0.5", width: "99", height: "99" } };
    case "flowChartAlternateProcess":
      return { tag: "rect", attrs: { x: "0.5", y: "0.5", width: "99", height: "99", rx: "16", ry: "16" } };
    case "flowChartDecision":
      return poly("50,1 99,50 50,99 1,50", "25% 25% 25% 25%");
    case "flowChartInputOutput":
      return poly("20,1 99,1 80,99 1,99", "6% 20% 6% 20%");
    case "flowChartTerminator":
      return path(
        "M24,1 H76 A24,49 0 0 1 76,99 H24 A24,49 0 0 1 24,1 Z",
        "10% 18% 10% 18%"
      );
    case "flowChartDocument":
      return path(
        "M1,1 H99 V80 Q75,65 50,82 Q25,99 1,84 Z",
        "6% 6% 22% 6%"
      );
    case "flowChartPredefinedProcess":
      return path("M1,1 H99 V99 H1 Z M14,1 V99 M86,1 V99", "6% 16% 6% 16%");
    case "flowChartPreparation":
      return poly("20,1 80,1 99,50 80,99 20,99 1,50", "6% 20% 6% 20%");
    case "flowChartConnector":
      return {
        tag: "ellipse",
        attrs: { cx: "50", cy: "50", rx: "49", ry: "49" },
        textInset: "18% 18% 18% 18%"
      };
    case "flowChartDelay":
      return path("M1,1 H58 A41,49 0 0 1 58,99 H1 Z", "8% 22% 8% 6%");
    case "flowChartDisplay":
      return path("M20,1 H72 A27,49 0 0 1 72,99 H20 L1,50 Z", "8% 20% 8% 20%");
    case "flowChartExtract":
      return poly("50,1 99,99 1,99", "45% 22% 4% 22%");
    case "flowChartOr":
      return path("M50,1 A49,49 0 1 0 50,99 A49,49 0 1 0 50,1 Z M1,50 H99 M50,1 V99", "20% 20% 20% 20%");
    case "flowChartSummingJunction":
      return path("M50,1 A49,49 0 1 0 50,99 A49,49 0 1 0 50,1 Z M15,15 L85,85 M85,15 L15,85", "20% 20% 20% 20%");
    case "flowChartSort":
      return path("M50,1 L99,50 L50,99 L1,50 Z M1,50 H99", "25% 25% 25% 25%");
  }
}

/** Default size of a new shape in grid pixels. */
export function shapeDefaultSize(kind: ShapeKind): { width: number; height: number } {
  switch (kind) {
    case "line":
      return { width: 160, height: 60 };
    case "textbox":
      return { width: 220, height: 70 };
    case "upArrow":
    case "downArrow":
    case "upDownArrow":
      return { width: 70, height: 130 };
    case "triangle":
    case "rtTriangle":
    case "diamond":
    case "pentagon":
    case "hexagon":
    case "octagon":
    case "star4":
    case "star5":
    case "star6":
    case "star8":
    case "plus":
    case "frame":
    case "ellipse":
    case "heart":
    case "sun":
    case "moon":
    case "donut":
    case "cube":
    case "lightningBolt":
    case "quadArrow":
    case "flowChartDecision":
    case "flowChartConnector":
    case "flowChartOr":
    case "flowChartSummingJunction":
    case "flowChartSort":
    case "flowChartExtract":
      return { width: 110, height: 100 };
    case "can":
      return { width: 90, height: 120 };
    case "cloud":
    case "wedgeRectCallout":
    case "wedgeRoundRectCallout":
    case "wedgeEllipseCallout":
    case "cloudCallout":
      return { width: 190, height: 110 };
    default:
      return { width: 160, height: 90 };
  }
}

export const SHAPE_GALLERY: Array<{ title: string; items: Array<[ShapeKind, string]> }> = [
  {
    title: "Линии и надписи",
    items: [
      ["line", "Линия"],
      ["textbox", "Надпись"]
    ]
  },
  {
    title: "Прямоугольники",
    items: [
      ["rect", "Прямоугольник"],
      ["roundRect", "Скруглённый прямоугольник"],
      ["frame", "Рамка"]
    ]
  },
  {
    title: "Основные фигуры",
    items: [
      ["ellipse", "Овал"],
      ["triangle", "Треугольник"],
      ["rtTriangle", "Прямоугольный треугольник"],
      ["diamond", "Ромб"],
      ["parallelogram", "Параллелограмм"],
      ["trapezoid", "Трапеция"],
      ["pentagon", "Пятиугольник"],
      ["hexagon", "Шестиугольник"],
      ["octagon", "Восьмиугольник"],
      ["plus", "Плюс"],
      ["star4", "Звезда 4"],
      ["star5", "Звезда 5"],
      ["star6", "Звезда 6"],
      ["star8", "Звезда 8"],
      ["can", "Цилиндр"],
      ["cube", "Куб"],
      ["donut", "Кольцо"],
      ["foldedCorner", "Загнутый уголок"],
      ["bevel", "Рельефный прямоугольник"],
      ["cloud", "Облако"],
      ["heart", "Сердце"],
      ["lightningBolt", "Молния"],
      ["sun", "Солнце"],
      ["moon", "Полумесяц"]
    ]
  },
  {
    title: "Фигурные стрелки",
    items: [
      ["rightArrow", "Стрелка вправо"],
      ["leftArrow", "Стрелка влево"],
      ["upArrow", "Стрелка вверх"],
      ["downArrow", "Стрелка вниз"],
      ["leftRightArrow", "Двойная стрелка"],
      ["upDownArrow", "Стрелка вверх-вниз"],
      ["quadArrow", "Четырёхсторонняя стрелка"],
      ["homePlate", "Указатель"],
      ["chevron", "Шеврон"]
    ]
  },
  {
    title: "Блок-схема",
    items: [
      ["flowChartProcess", "Процесс"],
      ["flowChartAlternateProcess", "Альтернативный процесс"],
      ["flowChartDecision", "Решение"],
      ["flowChartInputOutput", "Данные"],
      ["flowChartTerminator", "Начало / конец"],
      ["flowChartDocument", "Документ"],
      ["flowChartPredefinedProcess", "Подпрограмма"],
      ["flowChartPreparation", "Подготовка"],
      ["flowChartConnector", "Соединитель"],
      ["flowChartDelay", "Задержка"],
      ["flowChartDisplay", "Дисплей"],
      ["flowChartExtract", "Извлечение"],
      ["flowChartOr", "ИЛИ"],
      ["flowChartSummingJunction", "Суммирующий переход"],
      ["flowChartSort", "Сортировка"]
    ]
  },
  {
    title: "Выноски",
    items: [
      ["wedgeRectCallout", "Прямоугольная выноска"],
      ["wedgeRoundRectCallout", "Скруглённая выноска"],
      ["wedgeEllipseCallout", "Овальная выноска"],
      ["cloudCallout", "Выноска-облако"]
    ]
  }
];

/** Small SVG preview of a shape kind for the gallery. */
export function shapeThumbSVG(kind: ShapeKind): string {
  const g = shapeGeometry(kind);
  const attrs = Object.entries(g.attrs)
    .map(([k, v]) => `${k}="${v}"`)
    .join(" ");
  const paint =
    kind === "line"
      ? `fill="none" stroke="currentColor" stroke-width="2"`
      : kind === "textbox"
        ? `fill="#fff" stroke="currentColor" stroke-width="1.4"`
        : `fill="var(--og-accent-soft, #dbeafe)" stroke="var(--og-accent, #2563eb)" stroke-width="1.4"`;
  const extra =
    kind === "textbox"
      ? `<path d="M22 35h56M22 52h56M22 69h34" stroke="currentColor" stroke-width="5"/>`
      : "";
  return `<svg viewBox="-3 -3 106 106" width="26" height="26" aria-hidden="true"><${g.tag} ${attrs} ${paint} vector-effect="non-scaling-stroke"/>${extra}</svg>`;
}
