import { MAX_COLS, MAX_ROWS } from "./coords";

export interface ScrollCallbacks {
  onScrollRow(topRow: number): void;
  onScrollCol(leftCol: number): void;
}

/**
 * Custom virtual scrollbars that scale cleanly across 1,048,576 rows x 16,384 cols
 * without hitting browser DOM max-pixel-height limits (~16M px).
 */
export class VirtualScrollbars {
  private readonly vTrack: HTMLDivElement;
  private readonly vThumb: HTMLDivElement;
  private readonly hTrack: HTMLDivElement;
  private readonly hThumb: HTMLDivElement;
  private readonly cb: ScrollCallbacks;

  private maxRow = 200;
  private maxCol = 40;
  private topRow = 0;
  private leftCol = 0;
  private visRows = 30;
  private visCols = 12;

  private dragAxis: "none" | "v" | "h" = "none";
  private dragStartPos = 0;
  private dragStartIndex = 0;
  // Scroll extents are frozen while a thumb is dragged: otherwise they grow with topRow/leftCol
  // and the thumb drifts away from the pointer.
  private dragMax = 1;

  constructor(host: HTMLElement, cb: ScrollCallbacks) {
    this.cb = cb;

    this.vTrack = document.createElement("div");
    this.vTrack.className = "og-vscroll-track";
    this.vThumb = document.createElement("div");
    this.vThumb.className = "og-vscroll-thumb";
    this.vTrack.appendChild(this.vThumb);

    this.hTrack = document.createElement("div");
    this.hTrack.className = "og-hscroll-track";
    this.hThumb = document.createElement("div");
    this.hThumb.className = "og-hscroll-thumb";
    this.hTrack.appendChild(this.hThumb);

    host.append(this.vTrack, this.hTrack);
    this.bindEvents();
  }

  sync(
    topRow: number,
    leftCol: number,
    usedEndRow: number,
    usedEndCol: number,
    visRows: number,
    visCols: number
  ): void {
    this.topRow = topRow;
    this.leftCol = leftCol;
    this.visRows = Math.max(1, visRows);
    this.visCols = Math.max(1, visCols);
    // Smooth dynamic scroll extent: grows as you scroll or add data, up to MAX_ROWS / MAX_COLS.
    if (this.dragAxis !== "v") {
      this.maxRow = Math.min(MAX_ROWS - 1, Math.max(200, usedEndRow + 100, topRow + this.visRows * 2));
    }
    if (this.dragAxis !== "h") {
      this.maxCol = Math.min(MAX_COLS - 1, Math.max(40, usedEndCol + 20, leftCol + this.visCols * 2));
    }

    const vTrackH = Math.max(40, this.vTrack.clientHeight);
    const vThumbH = Math.max(28, Math.min(vTrackH, (this.visRows / this.maxRow) * vTrackH));
    const vRatio = this.maxRow > 0 ? topRow / this.maxRow : 0;
    const vTop = Math.min(vTrackH - vThumbH, Math.max(0, vRatio * (vTrackH - vThumbH)));
    this.vThumb.style.height = `${String(Math.round(vThumbH))}px`;
    this.vThumb.style.transform = `translateY(${String(Math.round(vTop))}px)`;

    const hTrackW = Math.max(40, this.hTrack.clientWidth);
    const hThumbW = Math.max(28, Math.min(hTrackW, (this.visCols / this.maxCol) * hTrackW));
    const hRatio = this.maxCol > 0 ? leftCol / this.maxCol : 0;
    const hLeft = Math.min(hTrackW - hThumbW, Math.max(0, hRatio * (hTrackW - hThumbW)));
    this.hThumb.style.width = `${String(Math.round(hThumbW))}px`;
    this.hThumb.style.transform = `translateX(${String(Math.round(hLeft))}px)`;
  }

  private bindEvents(): void {
    const startDrag = (axis: "v" | "h", e: PointerEvent, thumb: HTMLElement): void => {
      e.preventDefault();
      e.stopPropagation();
      this.dragAxis = axis;
      this.dragStartPos = axis === "v" ? e.clientY : e.clientX;
      this.dragStartIndex = axis === "v" ? this.topRow : this.leftCol;
      this.dragMax = axis === "v" ? this.maxRow : this.maxCol;
      thumb.setPointerCapture(e.pointerId);
      thumb.classList.add("og-dragging");
    };

    const moveDrag = (axis: "v" | "h", e: PointerEvent): void => {
      if (this.dragAxis !== axis) return;
      if (axis === "v") {
        const trackH = Math.max(1, this.vTrack.clientHeight - this.vThumb.offsetHeight);
        const delta = Math.round(((e.clientY - this.dragStartPos) / trackH) * this.dragMax);
        this.cb.onScrollRow(Math.max(0, Math.min(MAX_ROWS - 1, this.dragStartIndex + delta)));
      } else {
        const trackW = Math.max(1, this.hTrack.clientWidth - this.hThumb.offsetWidth);
        const delta = Math.round(((e.clientX - this.dragStartPos) / trackW) * this.dragMax);
        this.cb.onScrollCol(Math.max(0, Math.min(MAX_COLS - 1, this.dragStartIndex + delta)));
      }
    };

    const endDrag = (thumb: HTMLElement, e: PointerEvent): void => {
      this.dragAxis = "none";
      thumb.classList.remove("og-dragging");
      if (thumb.hasPointerCapture(e.pointerId)) thumb.releasePointerCapture(e.pointerId);
    };

    this.vThumb.addEventListener("pointerdown", (e) => { startDrag("v", e, this.vThumb); });
    this.hThumb.addEventListener("pointerdown", (e) => { startDrag("h", e, this.hThumb); });
    this.vThumb.addEventListener("pointermove", (e) => { moveDrag("v", e); });
    this.hThumb.addEventListener("pointermove", (e) => { moveDrag("h", e); });
    for (const t of [this.vThumb, this.hThumb]) {
      t.addEventListener("pointerup", (e) => { endDrag(t, e); });
      t.addEventListener("pointercancel", (e) => { endDrag(t, e); });
    }

    // Clicking the empty track pages toward the click (like a native scrollbar).
    this.vTrack.addEventListener("pointerdown", (e) => {
      if (e.target === this.vThumb) return;
      const above = e.clientY < this.vThumb.getBoundingClientRect().top;
      const page = Math.max(1, this.visRows - 1);
      this.cb.onScrollRow(Math.max(0, Math.min(MAX_ROWS - 1, this.topRow + (above ? -page : page))));
    });

    this.hTrack.addEventListener("pointerdown", (e) => {
      if (e.target === this.hThumb) return;
      const left = e.clientX < this.hThumb.getBoundingClientRect().left;
      const page = Math.max(1, this.visCols - 1);
      this.cb.onScrollCol(Math.max(0, Math.min(MAX_COLS - 1, this.leftCol + (left ? -page : page))));
    });
  }
}
