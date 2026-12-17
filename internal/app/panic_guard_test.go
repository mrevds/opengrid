package app

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"opengrid/internal/app/dto"
)

func TestRecoverBindingWritesCrashReportAndReturnsError(t *testing.T) {
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))
	a := New(testEnv{dir: t.TempDir()}, logger, "")

	callPanickingBinding := func() (resp dto.MutationResponse, err error) {
		defer a.recoverBinding("SetCellInput", &err)
		a.mu.Lock()
		defer a.mu.Unlock()
		panic("simulated cell panic")
	}

	_, err := callPanickingBinding()
	if err == nil {
		t.Fatal("expected error from recovered panic, got nil")
	}
	wantErr := "unexpected error in SetCellInput: simulated cell panic (crash report saved)"
	if err.Error() != wantErr {
		t.Fatalf("error = %q, want %q", err.Error(), wantErr)
	}
	if !a.mu.TryLock() {
		t.Fatal("mutex remained locked after recovered panic")
	}
	a.mu.Unlock()

	if !strings.Contains(logBuf.String(), "binding panic recovered") {
		t.Fatalf("expected structured panic log, got %q", logBuf.String())
	}

	rep, repErr := a.GetPendingCrashReport()
	if repErr != nil {
		t.Fatalf("GetPendingCrashReport: %v", repErr)
	}
	if rep == nil || !strings.Contains(rep.Body, "simulated cell panic") {
		t.Fatalf("expected saved crash report with panic details, got %+v", rep)
	}

	// Verify an actual Wails-bound method (GetViewport) recovers cleanly and unlocks RLock.
	_ = a.DismissCrashReport()
	a.mu.Lock()
	origWB := a.wb
	a.wb = nil
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.wb = origWB
		a.mu.Unlock()
	}()

	_, vpErr := a.GetViewport(dto.ViewportRequest{SheetID: "sheet-1"})
	if vpErr == nil || !strings.Contains(vpErr.Error(), "unexpected error in GetViewport:") {
		t.Fatalf("expected recovered GetViewport error, got %v", vpErr)
	}
	if !a.mu.TryLock() {
		t.Fatal("mutex remained read-locked after GetViewport panic")
	}
	a.mu.Unlock()
	rep2, repErr2 := a.GetPendingCrashReport()
	if repErr2 != nil || rep2 == nil {
		t.Fatalf("expected crash report after GetViewport panic, rep=%+v err=%v", rep2, repErr2)
	}
}

func TestRecoverVoidBindingWritesCrashReport(t *testing.T) {
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))
	a := New(testEnv{dir: t.TempDir()}, logger, "")

	callPanickingVoid := func() dto.MutationResponse {
		defer a.recoverVoidBinding("NewWorkbook")
		a.mu.Lock()
		defer a.mu.Unlock()
		panic("simulated void panic")
	}

	resp := callPanickingVoid()
	if resp.Meta.ActiveSheetID != "" {
		t.Fatalf("expected zero MutationResponse after panic, got %+v", resp)
	}
	if !a.mu.TryLock() {
		t.Fatal("mutex remained locked after recovered void panic")
	}
	a.mu.Unlock()
	if !strings.Contains(logBuf.String(), "binding panic recovered") {
		t.Fatalf("expected structured panic log, got %q", logBuf.String())
	}

	rep, err := a.GetPendingCrashReport()
	if err != nil {
		t.Fatalf("GetPendingCrashReport: %v", err)
	}
	if rep == nil || !strings.Contains(rep.Body, "simulated void panic") {
		t.Fatalf("expected saved crash report with void panic details, got %+v", rep)
	}
}

func TestUnsavedChangesMessageNamesWorkbook(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")

	// 1. Multi-tab untitled workbook ("Book 2").
	a.NewWorkbookTab()
	a.mu.RLock()
	titleBook2 := a.activeWorkbookTitleLocked()
	a.mu.RUnlock()
	if titleBook2 != "Book 2" {
		t.Fatalf("activeWorkbookTitleLocked() = %q, want %q", titleBook2, "Book 2")
	}
	if got, want := unsavedChangesMessage(titleBook2, "close"), `Save changes to "Book 2" before closing?`; got != want {
		t.Fatalf("close msg = %q, want %q", got, want)
	}
	if got, want := unsavedChangesMessage(titleBook2, "close the window"), `Save changes to "Book 2" before closing?`; got != want {
		t.Fatalf("close window msg = %q, want %q", got, want)
	}
	if got, want := unsavedChangesMessage(titleBook2, "open another file"), `Save changes to "Book 2" before open another file?`; got != want {
		t.Fatalf("open another file msg = %q, want %q", got, want)
	}

	// 2. Saved file path uses base filename.
	a.mu.Lock()
	a.wb.FilePath = filepath.Join(t.TempDir(), "Q4_Budget.xlsx")
	savedTitle := a.activeWorkbookTitleLocked()
	a.mu.Unlock()
	if savedTitle != "Q4_Budget.xlsx" {
		t.Fatalf("activeWorkbookTitleLocked() = %q, want %q", savedTitle, "Q4_Budget.xlsx")
	}
	if got, want := unsavedChangesMessage(savedTitle, "close"), `Save changes to "Q4_Budget.xlsx" before closing?`; got != want {
		t.Fatalf("saved close msg = %q, want %q", got, want)
	}
	if got, want := unsavedChangesMessage(savedTitle, "open another file"), `Save changes to "Q4_Budget.xlsx" before open another file?`; got != want {
		t.Fatalf("saved open msg = %q, want %q", got, want)
	}

	// 3. Fallback "Untitled" when neither FilePath nor active tab title exists.
	a.mu.Lock()
	a.wb.FilePath = ""
	a.tabs = nil
	fallbackTitle := a.activeWorkbookTitleLocked()
	a.mu.Unlock()
	if fallbackTitle != "Untitled" {
		t.Fatalf("fallback activeWorkbookTitleLocked() = %q, want %q", fallbackTitle, "Untitled")
	}
	if got, want := unsavedChangesMessage("", "close"), `Save changes to "Untitled" before closing?`; got != want {
		t.Fatalf("empty title close msg = %q, want %q", got, want)
	}
}
