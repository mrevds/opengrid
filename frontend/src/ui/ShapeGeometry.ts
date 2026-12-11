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
    case "star5":
      return poly(star(5, 49, 20, 50, 53), "38% 30% 22% 30%");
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
      return { width: 70, height: 130 };
    case "triangle":
    case "rtTriangle":
    case "diamond":
    case "pentagon":
    case "hexagon":
    case "octagon":
    case "star5":
    case "plus":
    case "frame":
    case "ellipse":
      return { width: 110, height: 100 };
    case "can":
      return { width: 90, height: 120 };
    case "wedgeRectCallout":
    case "wedgeRoundRectCallout":
    case "wedgeEllipseCallout":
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
      ["star5", "Звезда"],
      ["can", "Цилиндр"]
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
      ["homePlate", "Указатель"],
      ["chevron", "Шеврон"]
    ]
  },
  {
    title: "Выноски",
    items: [
      ["wedgeRectCallout", "Прямоугольная выноска"],
      ["wedgeRoundRectCallout", "Скруглённая выноска"],
      ["wedgeEllipseCallout", "Овальная выноска"]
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
