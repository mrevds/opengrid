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
    this.maxRow = Math.min(MAX_ROWS - 1, Math.max(200, usedEndRow + 100, topRow + this.visRows * 2));
    this.maxCol = Math.min(MAX_COLS - 1, Math.max(40, usedEndCol + 20, leftCol + this.visCols * 2));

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
    this.vThumb.addEventListener("mousedown", (e) => {
      e.preventDefault();
      e.stopPropagation();
      this.dragAxis = "v";
      this.dragStartPos = e.clientY;
      this.dragStartIndex = this.topRow;
    });

    this.hThumb.addEventListener("mousedown", (e) => {
      e.preventDefault();
      e.stopPropagation();
      this.dragAxis = "h";
      this.dragStartPos = e.clientX;
      this.dragStartIndex = this.leftCol;
    });

    this.vTrack.addEventListener("mousedown", (e) => {
      if (e.target === this.vThumb) return;
      const rect = this.vTrack.getBoundingClientRect();
      const ratio = Math.max(0, Math.min(1, (e.clientY - rect.top) / Math.max(1, rect.height)));
      this.cb.onScrollRow(Math.floor(ratio * this.maxRow));
    });

    this.hTrack.addEventListener("mousedown", (e) => {
      if (e.target === this.hThumb) return;
      const rect = this.hTrack.getBoundingClientRect();
      const ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / Math.max(1, rect.width)));
      this.cb.onScrollCol(Math.floor(ratio * this.maxCol));
    });

    window.addEventListener("mousemove", (e) => {
      if (this.dragAxis === "v") {
        const trackH = Math.max(1, this.vTrack.clientHeight - this.vThumb.clientHeight);
        const deltaRows = Math.round(((e.clientY - this.dragStartPos) / trackH) * this.maxRow);
        this.cb.onScrollRow(Math.max(0, Math.min(MAX_ROWS - 1, this.dragStartIndex + deltaRows)));
      } else if (this.dragAxis === "h") {
        const trackW = Math.max(1, this.hTrack.clientWidth - this.hThumb.clientWidth);
        const deltaCols = Math.round(((e.clientX - this.dragStartPos) / trackW) * this.maxCol);
        this.cb.onScrollCol(Math.max(0, Math.min(MAX_COLS - 1, this.dragStartIndex + deltaCols)));
      }
    });

    window.addEventListener("mouseup", () => {
      this.dragAxis = "none";
    });
  }
}
