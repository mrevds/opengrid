/**
 * Keeps every dialog down to ONE way to close it, like Excel: a dialog that already has a
 * Cancel / Close / Done button in its footer does not also get a ✕ in the title bar.
 * (Esc and clicking the backdrop keep working.) Dialogs without such a button keep their ✕.
 */

const CLOSE_GLYPHS = new Set(["✕", "×", "✖", "x", "X"]);
const FOOTER_CLOSE_LABELS = /^(cancel|close|done)$/i;

/** Removes the redundant title-bar ✕ from one dialog card. Returns true when something was removed. */
export function dedupeCloseButtons(card: Element): boolean {
  const footerHasClose = Array.from(card.querySelectorAll(".og-modal-footer button")).some((b) =>
    FOOTER_CLOSE_LABELS.test(b.textContent.trim())
  );
  if (!footerHasClose) return false;
  let removed = false;
  card.querySelectorAll(".og-modal-head button").forEach((b) => {
    if (CLOSE_GLYPHS.has(b.textContent.trim())) {
      b.remove();
      removed = true;
    }
  });
  return removed;
}

/** Applies dedupeCloseButtons to every dialog now and to every dialog added or changed later. */
export function installModalChrome(root: HTMLElement = document.body): MutationObserver {
  const run = (): void => {
    root.querySelectorAll(".og-modal-card").forEach((c) => dedupeCloseButtons(c));
  };
  const obs = new MutationObserver(() => {
    if (root.querySelector(".og-modal-card")) run();
  });
  obs.observe(root, { childList: true, subtree: true });
  run();
  return obs;
}
