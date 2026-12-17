import type { DiagnosticReport } from "../bridge/types";

export interface ReportIssueHandlers {
  onOpenGitHub(issueUrl: string): void;
  onCopy(text: string): void;
  onDismiss(): void;
  onUpdateDescription?(description: string): Promise<DiagnosticReport>;
}

/**
 * Displays a transparent consent modal showing the exact crash or file-compatibility payload
 * before the user chooses to copy it or open a pre-filled GitHub issue in their browser.
 */
export function openReportIssueDialog(initial: DiagnosticReport, h: ReportIssueHandlers): void {
  let current = initial;

  const backdrop = document.createElement("div");
  backdrop.className = "og-modal-backdrop";

  const card = document.createElement("div");
  card.className = "og-modal-card og-report";
  card.setAttribute("role", "dialog");
  card.setAttribute("aria-modal", "true");

  const head = document.createElement("div");
  head.className = "og-modal-head";
  const title = document.createElement("span");
  title.textContent = current.kind === "crash" ? "Crash Report" : "Report File Issue";
  head.appendChild(title);

  const body = document.createElement("div");
  body.className = "og-modal-body";

  const consent = document.createElement("p");
  consent.className = "og-report-note";
  consent.textContent =
    current.kind === "crash"
      ? "OpenGrid closed unexpectedly last time. Nothing is sent automatically — review the exact report below before choosing whether to open a pre-filled GitHub issue."
      : "Nothing is sent automatically. Review the exact metadata below — no cell values, formulas, sheet names, or file paths are included.";
  body.appendChild(consent);

  let descTimer: number | undefined;
  if (current.kind === "file-issue" && h.onUpdateDescription) {
    const descLabel = document.createElement("label");
    descLabel.className = "og-report-label";
    descLabel.textContent = "What opened or rendered incorrectly? (optional)";
    const descInput = document.createElement("textarea");
    descInput.className = "og-report-desc";
    descInput.rows = 3;
    descInput.placeholder = "e.g., Totals column shows #VALUE! or merged headers look shifted...";
    descInput.addEventListener("input", () => {
      if (descTimer !== undefined) window.clearTimeout(descTimer);
      descTimer = window.setTimeout(() => {
        void h.onUpdateDescription?.(descInput.value).then((updated) => {
          current = updated;
          preview.value = updated.body;
        });
      }, 120);
    });
    body.append(descLabel, descInput);
  }

  const previewLabel = document.createElement("label");
  previewLabel.className = "og-report-label";
  previewLabel.textContent = "Exact text included in the GitHub issue:";
  const preview = document.createElement("textarea");
  preview.className = "og-report-preview";
  preview.readOnly = true;
  preview.rows = 11;
  preview.value = current.body;
  body.append(previewLabel, preview);

  const footer = document.createElement("div");
  footer.className = "og-modal-footer";

  const close = (): void => {
    if (descTimer !== undefined) window.clearTimeout(descTimer);
    window.removeEventListener("keydown", onKey, true);
    backdrop.remove();
  };
  const onKey = (e: KeyboardEvent): void => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      close();
      h.onDismiss();
    }
  };

  const copyBtn = document.createElement("button");
  copyBtn.type = "button";
  copyBtn.className = "og-btn";
  copyBtn.textContent = "Copy report";
  copyBtn.addEventListener("click", () => {
    h.onCopy(preview.value);
  });

  const dismissBtn = document.createElement("button");
  dismissBtn.type = "button";
  dismissBtn.className = "og-btn";
  dismissBtn.textContent = current.kind === "crash" ? "Dismiss" : "Cancel";
  dismissBtn.addEventListener("click", () => {
    close();
    h.onDismiss();
  });

  const openBtn = document.createElement("button");
  openBtn.type = "button";
  openBtn.className = "og-btn og-btn-primary";
  openBtn.textContent = "Open on GitHub";
  openBtn.addEventListener("click", () => {
    const url = current.issueUrl;
    close();
    h.onOpenGitHub(url);
  });

  footer.append(copyBtn, dismissBtn, openBtn);
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) {
      close();
      h.onDismiss();
    }
  });
  window.addEventListener("keydown", onKey, true);

  card.append(head, body, footer);
  backdrop.appendChild(card);
  document.body.appendChild(backdrop);
  openBtn.focus();
}
