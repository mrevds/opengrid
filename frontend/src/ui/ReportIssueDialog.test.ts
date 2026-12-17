// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from "vitest";
import type { DiagnosticReport } from "../bridge/types";
import { openReportIssueDialog } from "./ReportIssueDialog";

describe("ReportIssueDialog", () => {
  afterEach(() => {
    document.body.innerHTML = "";
  });

  const sampleFileReport: DiagnosticReport = {
    kind: "file-issue",
    title: "File compatibility issue (.xlsx)",
    body: "## Workbook Structure (No Cell Data, Formulas, Sheet Names, or File Paths)\n- **Sheets**: 2",
    issueUrl: "https://github.com/mrevds/opengrid/issues/new?title=test"
  };

  it("shows exact payload preview and consent notice before user acts", () => {
    const onOpenGitHub = vi.fn();
    const onCopy = vi.fn();
    const onDismiss = vi.fn();

    openReportIssueDialog(sampleFileReport, { onOpenGitHub, onCopy, onDismiss });

    expect(onOpenGitHub).not.toHaveBeenCalled();
    const text = document.body.textContent;
    expect(text).toContain("Nothing is sent automatically");
    expect(text).toContain("no cell values, formulas, sheet names, or file paths");

    const preview = document.querySelector<HTMLTextAreaElement>(".og-report-preview");
    expect(preview?.readOnly).toBe(true);
    expect(preview?.value).toBe(sampleFileReport.body);
  });

  it("copies exact text and opens GitHub only on explicit button click", () => {
    const onOpenGitHub = vi.fn();
    const onCopy = vi.fn();
    const onDismiss = vi.fn();

    openReportIssueDialog(sampleFileReport, { onOpenGitHub, onCopy, onDismiss });

    const buttons = Array.from(document.querySelectorAll<HTMLButtonElement>(".og-modal-footer button"));
    buttons.find((b) => b.textContent === "Copy report")?.click();
    expect(onCopy).toHaveBeenCalledWith(sampleFileReport.body);
    expect(onOpenGitHub).not.toHaveBeenCalled();

    buttons.find((b) => b.textContent === "Open on GitHub")?.click();
    expect(onOpenGitHub).toHaveBeenCalledWith(sampleFileReport.issueUrl);
    expect(document.querySelector(".og-modal-backdrop")).toBeNull();
  });

  it("updates preview and URL when user edits optional description", async () => {
    vi.useFakeTimers();
    const onOpenGitHub = vi.fn();
    const onCopy = vi.fn();
    const onDismiss = vi.fn();
    const onUpdateDescription = vi.fn((desc: string): Promise<DiagnosticReport> =>
      Promise.resolve({
        ...sampleFileReport,
        body: `## What Looks Wrong\n${desc}\n`,
        issueUrl: `https://github.com/mrevds/opengrid/issues/new?body=${encodeURIComponent(desc)}`
      })
    );

    openReportIssueDialog(sampleFileReport, { onOpenGitHub, onCopy, onDismiss, onUpdateDescription });

    const desc = document.querySelector<HTMLTextAreaElement>(".og-report-desc");
    expect(desc).not.toBeNull();
    if (desc) {
      desc.value = "Pivot totals look shifted";
      desc.dispatchEvent(new Event("input"));
    }

    await vi.runAllTimersAsync();
    expect(onUpdateDescription).toHaveBeenCalledWith("Pivot totals look shifted");
    const preview = document.querySelector<HTMLTextAreaElement>(".og-report-preview");
    expect(preview?.value).toContain("Pivot totals look shifted");

    document
      .querySelectorAll<HTMLButtonElement>(".og-modal-footer button")
      .forEach((b) => {
        if (b.textContent === "Open on GitHub") b.click();
      });
    expect(onOpenGitHub).toHaveBeenCalledWith(expect.stringContaining("Pivot%20totals%20look%20shifted"));
    vi.useRealTimers();
  });

  it("dismisses without opening GitHub when Cancel/Dismiss is clicked", () => {
    const onOpenGitHub = vi.fn();
    const onCopy = vi.fn();
    const onDismiss = vi.fn();

    openReportIssueDialog({ ...sampleFileReport, kind: "crash" }, { onOpenGitHub, onCopy, onDismiss });

    const dismiss = Array.from(document.querySelectorAll<HTMLButtonElement>(".og-modal-footer button")).find(
      (b) => b.textContent === "Dismiss"
    );
    dismiss?.click();
    expect(onDismiss).toHaveBeenCalledTimes(1);
    expect(onOpenGitHub).not.toHaveBeenCalled();
    expect(document.querySelector(".og-modal-backdrop")).toBeNull();
  });
});
