import type { ImageSpec } from "../bridge/types";

export interface ImageOverlayCallbacks {
  onDelete(imageId: string): void;
  onGeometryChange(imageId: string, x: number, y: number, w: number, h: number): void;
}

export class ImageOverlay {
  private readonly host: HTMLElement;
  private readonly cb: ImageOverlayCallbacks;
  private readonly layer: HTMLDivElement;

  constructor(host: HTMLElement, cb: ImageOverlayCallbacks) {
    this.host = host;
    this.cb = cb;
    this.layer = document.createElement("div");
    this.layer.className = "og-image-layer";
    this.host.appendChild(this.layer);
  }

  renderImages(images: ImageSpec[]): void {
    this.layer.innerHTML = "";
    for (const imgSpec of images) {
      const card = document.createElement("div");
      card.className = "og-image-card";
      card.style.left = `${String(imgSpec.x)}px`;
      card.style.top = `${String(imgSpec.y)}px`;
      card.style.width = `${String(imgSpec.width)}px`;
      card.style.height = `${String(imgSpec.height)}px`;

      const bar = document.createElement("div");
      bar.className = "og-image-bar";
      const label = document.createElement("span");
      label.textContent = imgSpec.id;
      const del = document.createElement("button");
      del.type = "button";
      del.className = "og-btn og-btn-sm";
      del.textContent = "✕";
      del.title = "Remove image";
      del.addEventListener("click", (e) => {
        e.stopPropagation();
        this.cb.onDelete(imgSpec.id);
      });
      bar.append(label, del);

      const img = document.createElement("img");
      img.src = imgSpec.dataUrl;
      img.alt = imgSpec.id;
      img.draggable = false;
      img.className = "og-image-img";

      const resizeHandle = document.createElement("div");
      resizeHandle.className = "og-chart-resize";

      // Drag image card by header bar or image body
      const startDrag = (e: MouseEvent): void => {
        if (e.button !== 0 || e.target === del || e.target === resizeHandle) return;
        e.preventDefault();
        const startX = e.clientX;
        const startY = e.clientY;
        const origLeft = parseFloat(card.style.left) || imgSpec.x;
        const origTop = parseFloat(card.style.top) || imgSpec.y;
        const onMove = (ev: MouseEvent): void => {
          card.style.left = `${String(Math.max(56, origLeft + (ev.clientX - startX)))}px`;
          card.style.top = `${String(Math.max(28, origTop + (ev.clientY - startY)))}px`;
        };
        const onUp = (): void => {
          window.removeEventListener("mousemove", onMove);
          window.removeEventListener("mouseup", onUp);
          this.cb.onGeometryChange(
            imgSpec.id,
            parseFloat(card.style.left) || origLeft,
            parseFloat(card.style.top) || origTop,
            parseFloat(card.style.width) || imgSpec.width,
            parseFloat(card.style.height) || imgSpec.height
          );
        };
        window.addEventListener("mousemove", onMove);
        window.addEventListener("mouseup", onUp);
      };
      bar.addEventListener("mousedown", startDrag);
      img.addEventListener("mousedown", startDrag);

      resizeHandle.addEventListener("mousedown", (e) => {
        e.preventDefault();
        e.stopPropagation();
        const startX = e.clientX;
        const startY = e.clientY;
        const origW = parseFloat(card.style.width) || imgSpec.width;
        const origH = parseFloat(card.style.height) || imgSpec.height;
        const onMove = (ev: MouseEvent): void => {
          card.style.width = `${String(Math.max(60, origW + (ev.clientX - startX)))}px`;
          card.style.height = `${String(Math.max(48, origH + (ev.clientY - startY)))}px`;
        };
        const onUp = (): void => {
          window.removeEventListener("mousemove", onMove);
          window.removeEventListener("mouseup", onUp);
          this.cb.onGeometryChange(
            imgSpec.id,
            parseFloat(card.style.left) || imgSpec.x,
            parseFloat(card.style.top) || imgSpec.y,
            parseFloat(card.style.width) || origW,
            parseFloat(card.style.height) || origH
          );
        };
        window.addEventListener("mousemove", onMove);
        window.addEventListener("mouseup", onUp);
      });

      card.append(bar, img, resizeHandle);
      this.layer.appendChild(card);
    }
  }
}
