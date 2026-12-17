// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { dedupeCloseButtons, installModalChrome } from "./ModalChrome";

function card(headBtn: string | null, footerBtns: string[]): HTMLElement {
  const c = document.createElement("div");
  c.className = "og-modal-card";
  const head = document.createElement("div");
  head.className = "og-modal-head";
  if (headBtn !== null) {
    const b = document.createElement("button");
    b.textContent = headBtn;
    head.appendChild(b);
  }
  const foot = document.createElement("div");
  foot.className = "og-modal-footer";
  footerBtns.forEach((t) => {
    const b = document.createElement("button");
    b.textContent = t;
    foot.appendChild(b);
  });
  c.append(head, foot);
  return c;
}

describe("ModalChrome", () => {
  it("removes the title-bar ✕ when the footer has Cancel", () => {
    const c = card("✕", ["Cancel", "OK"]);
    expect(dedupeCloseButtons(c)).toBe(true);
    expect(c.querySelector(".og-modal-head button")).toBeNull();
    expect(c.querySelectorAll(".og-modal-footer button")).toHaveLength(2);
  });

  it("keeps the ✕ when there is no Cancel/Close/Done button", () => {
    const c = card("✕", ["Apply"]);
    expect(dedupeCloseButtons(c)).toBe(false);
    expect(c.querySelector(".og-modal-head button")).not.toBeNull();
  });

  it("leaves non-close header buttons alone", () => {
    const c = card("Help", ["Close"]);
    dedupeCloseButtons(c);
    expect(c.querySelector(".og-modal-head button")?.textContent).toBe("Help");
  });

  it("fixes dialogs added later", async () => {
    const root = document.createElement("div");
    document.body.appendChild(root);
    const obs = installModalChrome(root);
    const c = card("×", ["Close"]);
    root.appendChild(c);
    await Promise.resolve();
    expect(c.querySelector(".og-modal-head button")).toBeNull();
    obs.disconnect();
    root.remove();
  });
});
