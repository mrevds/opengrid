package app

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func TestWriteReadAndDismissCrashReport(t *testing.T) {
	home, _ := os.UserHomeDir()
	env := testEnv{dir: t.TempDir()}
	rawErr := "panic opening " + filepath.Join(home, "secret-folder", "budget.xlsx")
	rawStack := "goroutine 1 [running]:\nmain.main()\n\t" + filepath.Join(home, "src", "main.go") + ":42"

	if err := WriteCrashReport(env, rawErr, []byte(rawStack)); err != nil {
		t.Fatalf("WriteCrashReport: %v", err)
	}

	a := New(env, nil, "")
	rep, err := a.GetPendingCrashReport()
	if err != nil {
		t.Fatalf("GetPendingCrashReport: %v", err)
	}
	if rep == nil {
		t.Fatalf("expected non-nil pending crash report")
	}
	if rep.Kind != "crash" {
		t.Fatalf("kind = %q, want crash", rep.Kind)
	}
	if home != "" && strings.Contains(rep.Body, home) {
		t.Fatalf("crash report leaked user home dir %q in body:\n%s", home, rep.Body)
	}
	if !strings.Contains(rep.Body, "~") {
		t.Fatalf("expected redacted ~ path in crash report body:\n%s", rep.Body)
	}
	u, err := url.Parse(rep.IssueURL)
	if err != nil {
		t.Fatalf("parse IssueURL: %v", err)
	}
	if !strings.HasPrefix(rep.IssueURL, appRepoURL+"/issues/new") {
		t.Fatalf("unexpected IssueURL: %s", rep.IssueURL)
	}
	if gotLabels := u.Query().Get("labels"); gotLabels != "bug,crash" {
		t.Fatalf("labels = %q, want bug,crash", gotLabels)
	}

	if err := a.DismissCrashReport(); err != nil {
		t.Fatalf("DismissCrashReport: %v", err)
	}
	repAfter, err := a.GetPendingCrashReport()
	if err != nil {
		t.Fatalf("GetPendingCrashReport after dismiss: %v", err)
	}
	if repAfter != nil {
		t.Fatalf("expected nil pending crash report after dismiss, got %+v", repAfter)
	}
}

func TestBuildFileIssueReportPrivacyAndStats(t *testing.T) {
	env := testEnv{dir: t.TempDir()}
	a := New(env, nil, "")

	a.mu.Lock()
	a.wb.FilePath = "/Users/alice/Confidential/Q4_Payroll.xlsx"
	sh := a.wb.Sheets[0]
	sh.Name = "PayrollSecret"
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.Number(100))
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("TOP_SECRET_SALARY_999"))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.Number(200))
	rec := sh.Grid.GetRecord(coord.CellRef{Row: 2, Col: 0})
	rec.FormulaID = sh.InternFormula("=SUM(A1:A2)")
	sh.Grid.SetRecord(coord.CellRef{Row: 2, Col: 0}, rec)
	_ = sh.AddMerge(coord.RangeRef{Start: coord.CellRef{Row: 3, Col: 0}, End: coord.CellRef{Row: 3, Col: 2}})
	sh.DynamicArrays[coord.CellRef{Row: 4, Col: 0}] = true
	a.mu.Unlock()

	rep := a.BuildFileIssueReport("Columns shift when opening pivot sheet")
	if rep.Kind != "file-issue" {
		t.Fatalf("kind = %q, want file-issue", rep.Kind)
	}
	for _, forbidden := range []string{
		"TOP_SECRET_SALARY_999",
		"=SUM(A1:A2)",
		"PayrollSecret",
		"Q4_Payroll.xlsx",
		"/Users/alice/Confidential",
	} {
		if strings.Contains(rep.Body, forbidden) || strings.Contains(rep.IssueURL, forbidden) {
			t.Fatalf("report leaked sensitive string %q!\nBody:\n%s", forbidden, rep.Body)
		}
	}
	for _, want := range []string{
		"`.xlsx`",
		"**Sheets**: 1",
		"**Populated cells**: 4",
		"**Formula cells**: 1",
		"**Merges**: 1",
		"**Dynamic arrays**: 1",
		"Columns shift when opening pivot sheet",
	} {
		if !strings.Contains(rep.Body, want) {
			t.Fatalf("report body missing %q:\n%s", want, rep.Body)
		}
	}
}

func TestOpenIssueReportURLRejectsForeignURL(t *testing.T) {
	env := testEnv{dir: t.TempDir()}
	a := New(env, nil, "")
	if err := a.OpenIssueReportURL("https://evil.example.com/issues/new"); err == nil {
		t.Fatalf("expected error for foreign URL")
	}
}
