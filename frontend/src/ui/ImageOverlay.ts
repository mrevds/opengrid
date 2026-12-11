import type { ImageSpec } from "../bridge/types";
import {
  DEFAULT_OVERLAY_VIEWPORT,
  overlayClipInset,
  type OverlayViewport,
  type Rect,
  screenToSheet,
  sheetToScreen
} from "../grid/ViewportCache";

export interface ImageOverlayCallbacks {
  onDelete(imageId: string): void;
  onGeometryChange(imageId: string, x: number, y: number, w: number, h: number): void;
}

export class ImageOverlay {
  private readonly host: HTMLElement;
  private readonly cb: ImageOverlayCallbacks;
  private readonly layer: HTMLDivElement;
  private vp: OverlayViewport = DEFAULT_OVERLAY_VIEWPORT;
  private mounted: Array<{ el: HTMLDivElement; sheet: Rect }> = [];

  constructor(host: HTMLElement, cb: ImageOverlayCallbacks) {
    this.host = host;
    this.cb = cb;
    this.layer = document.createElement("div");
    this.layer.className = "og-image-layer";
    this.layer.style.clipPath = overlayClipInset(this.vp);
    this.host.appendChild(this.layer);
  }

  setViewport(vp: OverlayViewport): void {
    this.vp = vp;
    this.layer.style.clipPath = overlayClipInset(vp);
    for (const item of this.mounted) {
      const s = sheetToScreen(vp, item.sheet);
      item.el.style.left = `${String(s.x)}px`;
      item.el.style.top = `${String(s.y)}px`;
      item.el.style.width = `${String(s.w)}px`;
      item.el.style.height = `${String(s.h)}px`;
    }
  }

  renderImages(images: ImageSpec[]): void {
    this.layer.innerHTML = "";
    this.mounted = [];
    for (const imgSpec of images) {
      const card = document.createElement("div");
      card.className = "og-image-card";
      const sheet: Rect = { x: imgSpec.x, y: imgSpec.y, w: imgSpec.width, h: imgSpec.height };
      this.mounted.push({ el: card, sheet });

      const applyScreen = (): void => {
        const s = sheetToScreen(this.vp, sheet);
        card.style.left = `${String(s.x)}px`;
        card.style.top = `${String(s.y)}px`;
        card.style.width = `${String(s.w)}px`;
        card.style.height = `${String(s.h)}px`;
      };
      applyScreen();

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
        const orig = sheetToScreen(this.vp, sheet);
        const onMove = (ev: MouseEvent): void => {
          card.style.left = `${String(orig.x + (ev.clientX - startX))}px`;
          card.style.top = `${String(orig.y + (ev.clientY - startY))}px`;
        };
        const onUp = (): void => {
          window.removeEventListener("mousemove", onMove);
          window.removeEventListener("mouseup", onUp);
          const next = screenToSheet(this.vp, {
            x: parseFloat(card.style.left) || orig.x,
            y: parseFloat(card.style.top) || orig.y,
            w: parseFloat(card.style.width) || orig.w,
            h: parseFloat(card.style.height) || orig.h
          });
          sheet.x = next.x;
          sheet.y = next.y;
          sheet.w = Math.max(48, next.w);
          sheet.h = Math.max(48, next.h);
          applyScreen();
          this.cb.onGeometryChange(imgSpec.id, sheet.x, sheet.y, sheet.w, sheet.h);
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
        const orig = sheetToScreen(this.vp, sheet);
        const minW = 60 * (this.vp.zoom || 1);
        const minH = 48 * (this.vp.zoom || 1);
        const onMove = (ev: MouseEvent): void => {
          card.style.width = `${String(Math.max(minW, orig.w + (ev.clientX - startX)))}px`;
          card.style.height = `${String(Math.max(minH, orig.h + (ev.clientY - startY)))}px`;
        };
        const onUp = (): void => {
          window.removeEventListener("mousemove", onMove);
          window.removeEventListener("mouseup", onUp);
          const next = screenToSheet(this.vp, {
            x: parseFloat(card.style.left) || orig.x,
            y: parseFloat(card.style.top) || orig.y,
            w: parseFloat(card.style.width) || orig.w,
            h: parseFloat(card.style.height) || orig.h
          });
          sheet.x = next.x;
          sheet.y = next.y;
          sheet.w = Math.max(48, next.w);
          sheet.h = Math.max(48, next.h);
          applyScreen();
          this.cb.onGeometryChange(imgSpec.id, sheet.x, sheet.y, sheet.w, sheet.h);
        };
        window.addEventListener("mousemove", onMove);
        window.addEventListener("mouseup", onUp);
      });

      card.append(bar, img, resizeHandle);
      this.layer.appendChild(card);
    }
  }
}
