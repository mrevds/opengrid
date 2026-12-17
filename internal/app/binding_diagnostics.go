package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/storage"
	"opengrid/internal/platform"
)

const (
	crashReportFileName = "last-crash.json"
	maxIssueBodyBytes   = 5500
)

type crashRecord struct {
	Timestamp string `json:"timestamp"`
	Version   string `json:"version"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	Message   string `json:"message"`
	Stack     string `json:"stack"`
}

func crashLogPath(env platform.Environment) (string, error) {
	dir, err := env.CacheDir()
	if err != nil {
		return "", fmt.Errorf("app: cache dir: %w", err)
	}
	return filepath.Join(dir, crashReportFileName), nil
}

func redactHomePaths(s string) (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return s, false
	}
	redacted := false
	if strings.Contains(s, home) {
		s = strings.ReplaceAll(s, home, "~")
		redacted = true
	}
	slashHome := filepath.ToSlash(home)
	if slashHome != home && strings.Contains(s, slashHome) {
		s = strings.ReplaceAll(s, slashHome, "~")
		redacted = true
	}
	return s, redacted
}

// WriteCrashReport persists a panic stack trace locally to the cache directory without
// making any network requests. Home directory prefixes are redacted to "~".
func WriteCrashReport(env platform.Environment, recovered any, stack []byte) error {
	if env == nil {
		env = platform.NewEnvironment()
	}
	if len(stack) == 0 {
		stack = debug.Stack()
	}
	msg, _ := redactHomePaths(fmt.Sprintf("%v", recovered))
	cleanStack, _ := redactHomePaths(string(stack))
	if len(cleanStack) > 4000 {
		cleanStack = strings.ToValidUTF8(cleanStack[:4000], "") + "\n... (truncated)"
	}

	rec := crashRecord{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Version:   appVersion,
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		Message:   msg,
		Stack:     cleanStack,
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return fmt.Errorf("app: marshal crash report: %w", err)
	}
	p, err := crashLogPath(env)
	if err != nil {
		return err
	}
	if err := platform.EnsureDir(filepath.Dir(p)); err != nil {
		return fmt.Errorf("app: create crash cache dir: %w", err)
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		return fmt.Errorf("app: write crash report: %w", err)
	}
	return nil
}

func buildGitHubIssueURL(title, body string, labels []string) string {
	uBody := body
	if len(uBody) > maxIssueBodyBytes {
		uBody = strings.ToValidUTF8(uBody[:maxIssueBodyBytes], "") + "\n\n... (truncated to fit URL length; use Copy report for full text)"
	}
	q := url.Values{}
	q.Set("title", title)
	q.Set("body", uBody)
	if len(labels) > 0 {
		q.Set("labels", strings.Join(labels, ","))
	}
	return appRepoURL + "/issues/new?" + q.Encode()
}

// GetPendingCrashReport returns a user-reviewable report if a crash log exists locally, or nil.
func (a *App) GetPendingCrashReport() (*dto.DiagnosticReport, error) {
	p, err := crashLogPath(a.env)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("app: read pending crash report: %w", err)
	}
	var rec crashRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, fmt.Errorf("app: parse pending crash report: %w", err)
	}
	msg, r1 := redactHomePaths(rec.Message)
	stack, r2 := redactHomePaths(rec.Stack)
	title := "Crash report: " + firstLineSummary(msg, 72)
	var b strings.Builder
	b.WriteString("## Crash Summary\n")
	fmt.Fprintf(&b, "- **OpenGrid**: %s\n", nonEmptyDiag(rec.Version, appVersion))
	fmt.Fprintf(&b, "- **Platform**: %s/%s\n", nonEmptyDiag(rec.OS, runtime.GOOS), nonEmptyDiag(rec.Arch, runtime.GOARCH))
	fmt.Fprintf(&b, "- **Timestamp**: %s\n", rec.Timestamp)
	fmt.Fprintf(&b, "- **Error**: `%s`\n\n", msg)
	b.WriteString("## Stack Trace\n```text\n")
	b.WriteString(stack)
	if !strings.HasSuffix(stack, "\n") {
		b.WriteByte('\n')
	}
	b.WriteString("```\n")
	body := b.String()
	return &dto.DiagnosticReport{
		Kind:        "crash",
		Title:       title,
		Body:        body,
		IssueURL:    buildGitHubIssueURL(title, body, []string{"bug", "crash"}),
		Timestamp:   rec.Timestamp,
		HasRedacted: r1 || r2,
	}, nil
}

// DismissCrashReport deletes any stored local crash report.
func (a *App) DismissCrashReport() error {
	p, err := crashLogPath(a.env)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("app: dismiss crash report: %w", err)
	}
	return nil
}

// BuildFileIssueReport creates a privacy-safe report describing workbook structure and metadata
// (zero cell values, zero formulas, zero sheet names, and zero full file paths).
func (a *App) BuildFileIssueReport(description string) dto.DiagnosticReport {
	a.mu.RLock()
	defer a.mu.RUnlock()
	wb := a.wb
	info, _ := a.env.Info()

	ext := "unsaved"
	var sizeBytes int64
	if wb != nil && wb.FilePath != "" {
		if e := strings.ToLower(filepath.Ext(wb.FilePath)); e != "" {
			ext = e
		} else {
			ext = "(none)"
		}
		if st, err := os.Stat(wb.FilePath); err == nil {
			sizeBytes = st.Size()
		}
	}

	var sheets, cells, formulas, merges, charts, images, shapes int
	var tables, pivots, cfRules, validations, spills, preservedParts int
	var macroEnabled bool

	if wb != nil {
		sheets = len(wb.Sheets)
		macroEnabled = wb.IsMacroEnabled
		preservedParts = len(wb.PreservedParts)
		for _, sh := range wb.Sheets {
			cells += int(sh.Grid.Count())
			sh.Grid.ForEach(func(_ coord.CellRef, rec storage.CellRecord) bool {
				if rec.FormulaID != 0 {
					formulas++
				}
				return true
			})
			merges += len(sh.Merges)
			charts += len(sh.Charts)
			images += len(sh.Images)
			shapes += len(sh.Shapes)
			tables += len(sh.Tables)
			if sh.Pivot != nil {
				pivots++
			}
			cfRules += len(sh.CFRules)
			validations += len(sh.Validations)
			spills += len(sh.Spills) + len(sh.DynamicArrays)
		}
	}

	cleanDesc, redacted := redactHomePaths(strings.TrimSpace(description))
	title := fmt.Sprintf("File compatibility issue (%s)", ext)

	var b strings.Builder
	b.WriteString("## What Looks Wrong\n")
	if cleanDesc != "" {
		b.WriteString(cleanDesc)
		b.WriteString("\n\n")
	} else {
		b.WriteString("_Describe what opened or rendered differently than expected (e.g. missing formatting, wrong formula result, broken layout)._\n\n")
	}
	b.WriteString("## Workbook Structure (No Cell Data, Formulas, Sheet Names, or File Paths)\n")
	fmt.Fprintf(&b, "- **OpenGrid**: %s (%s)\n", appVersion, runtime.Version())
	fmt.Fprintf(&b, "- **Platform**: %s/%s (%s)\n", info.OS, info.Arch, nonEmptyDiag(info.DisplayServer, "native"))
	fmt.Fprintf(&b, "- **File extension**: `%s`\n", ext)
	if sizeBytes > 0 {
		fmt.Fprintf(&b, "- **File size**: %d bytes\n", sizeBytes)
	}
	fmt.Fprintf(&b, "- **Sheets**: %d\n", sheets)
	fmt.Fprintf(&b, "- **Populated cells**: %d\n", cells)
	fmt.Fprintf(&b, "- **Formula cells**: %d\n", formulas)
	fmt.Fprintf(&b, "- **Merges**: %d | **Tables**: %d | **Pivots**: %d\n", merges, tables, pivots)
	fmt.Fprintf(&b, "- **Charts**: %d | **Images**: %d | **Shapes**: %d\n", charts, images, shapes)
	fmt.Fprintf(&b, "- **Conditional formats**: %d | **Data validations**: %d | **Dynamic arrays**: %d\n", cfRules, validations, spills)
	fmt.Fprintf(&b, "- **Macro-enabled**: %t | **Preserved OOXML parts**: %d\n\n", macroEnabled, preservedParts)
	b.WriteString("_Optional: if you can share an anonymized minimal sample file reproducing the issue, please attach it to this GitHub issue._\n")

	body := b.String()
	return dto.DiagnosticReport{
		Kind:        "file-issue",
		Title:       title,
		Body:        body,
		IssueURL:    buildGitHubIssueURL(title, body, []string{"bug", "file-compat"}),
		Timestamp:   time.Now().UTC().Format(time.RFC3339),
		HasRedacted: redacted,
	}
}

// BuildFrontendCrashReport prepares a user-reviewable crash report for an unhandled UI error.
func (a *App) BuildFrontendCrashReport(message, stack string) dto.DiagnosticReport {
	info, _ := a.env.Info()
	cleanMsg, r1 := redactHomePaths(strings.TrimSpace(message))
	cleanStack, r2 := redactHomePaths(strings.TrimSpace(stack))
	if cleanMsg == "" {
		cleanMsg = "Unhandled UI error"
	}
	title := "UI error report: " + firstLineSummary(cleanMsg, 72)

	var b strings.Builder
	b.WriteString("## UI Error Summary\n")
	fmt.Fprintf(&b, "- **OpenGrid**: %s\n", appVersion)
	fmt.Fprintf(&b, "- **Platform**: %s/%s (%s)\n", info.OS, info.Arch, nonEmptyDiag(info.DisplayServer, "native"))
	fmt.Fprintf(&b, "- **Message**: `%s`\n\n", cleanMsg)
	if cleanStack != "" {
		b.WriteString("## Stack Trace\n```text\n")
		b.WriteString(cleanStack)
		if !strings.HasSuffix(cleanStack, "\n") {
			b.WriteByte('\n')
		}
		b.WriteString("```\n")
	}

	body := b.String()
	return dto.DiagnosticReport{
		Kind:        "crash",
		Title:       title,
		Body:        body,
		IssueURL:    buildGitHubIssueURL(title, body, []string{"bug", "crash"}),
		Timestamp:   time.Now().UTC().Format(time.RFC3339),
		HasRedacted: r1 || r2,
	}
}

// OpenIssueReportURL opens a pre-filled GitHub issue URL inside the repository's issues tracker.
func (a *App) OpenIssueReportURL(issueURL string) error {
	prefix := appRepoURL + "/issues/new"
	if !strings.HasPrefix(issueURL, prefix) {
		return fmt.Errorf("app: issue report URL must target %s", prefix)
	}
	return a.env.OpenURL(issueURL)
}

func firstLineSummary(s string, maxLen int) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "unexpected error"
	}
	if len(s) > maxLen {
		return s[:maxLen] + "..."
	}
	return s
}

func nonEmptyDiag(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
