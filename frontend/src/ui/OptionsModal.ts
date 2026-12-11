export interface OptionCheck {
  key: string;
  label: string;
  checked: boolean;
  hint?: string;
}

/** A small dialog with checkboxes; resolves with their state, or null when cancelled. */
export function openOptionsModal(opts: {
  title: string;
  intro?: string;
  checks: readonly OptionCheck[];
  okLabel: string;
}): Promise<Record<string, boolean> | null> {
  return new Promise((resolve) => {
    const backdrop = document.createElement("div");
    backdrop.className = "og-modal-backdrop";
    const card = document.createElement("div");
    card.className = "og-modal-card";
    card.setAttribute("role", "dialog");
    const head = document.createElement("div");
    head.className = "og-modal-head";
    const title = document.createElement("span");
    title.textContent = opts.title;
    head.appendChild(title);

    const body = document.createElement("div");
    body.className = "og-modal-body og-options";
    if (opts.intro) {
      const p = document.createElement("p");
      p.className = "og-options-intro";
      p.textContent = opts.intro;
      body.appendChild(p);
    }
    const boxes = new Map<string, HTMLInputElement>();
    for (const c of opts.checks) {
      const label = document.createElement("label");
      label.className = "og-options-check";
      const box = document.createElement("input");
      box.type = "checkbox";
      box.checked = c.checked;
      boxes.set(c.key, box);
      const text = document.createElement("span");
      text.textContent = c.label;
      label.append(box, text);
      if (c.hint) {
        const hint = document.createElement("small");
        hint.textContent = c.hint;
        label.appendChild(hint);
      }
      body.appendChild(label);
    }

    const footer = document.createElement("div");
    footer.className = "og-modal-footer";
    const cancel = document.createElement("button");
    cancel.type = "button";
    cancel.className = "og-btn";
    cancel.textContent = "Отмена";
    const ok = document.createElement("button");
    ok.type = "button";
    ok.className = "og-btn og-btn-primary";
    ok.textContent = opts.okLabel;
    footer.append(cancel, ok);

    const finish = (result: Record<string, boolean> | null): void => {
      window.removeEventListener("keydown", onKey, true);
      backdrop.remove();
      resolve(result);
    };
    const onKey = (e: KeyboardEvent): void => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        finish(null);
      }
    };
    cancel.addEventListener("click", () => { finish(null); });
    ok.addEventListener("click", () => {
      const out: Record<string, boolean> = {};
      boxes.forEach((b, k) => { out[k] = b.checked; });
      finish(out);
    });
    backdrop.addEventListener("click", (e) => { if (e.target === backdrop) finish(null); });
    window.addEventListener("keydown", onKey, true);
    card.append(head, body, footer);
    backdrop.appendChild(card);
    document.body.appendChild(backdrop);
    ok.focus();
  });
}
