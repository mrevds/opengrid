package analysis

import (
	"slices"
	"testing"
)

func TestSpellChecker_EnglishAndUserDict(t *testing.T) {
	sc := NewSpellChecker()

	// Valid English business text + acronyms + URLs should produce zero issues.
	if issues := sc.CheckText("Quarterly revenue report balance KPI USD https://example.com test@example.com", nil); len(issues) != 0 {
		t.Fatalf("unexpected issues on valid English text: %+v", issues)
	}

	// English typos: "recieve" -> "receive", "seperate" -> "separate" (preserving leading capital).
	enIssues := sc.CheckText("Recieve seperate invoice", nil)
	if len(enIssues) != 2 {
		t.Fatalf("expected 2 English typos, got %+v", enIssues)
	}
	if !slices.Contains(enIssues[0].Suggestions, "Receive") {
		t.Errorf("expected Receive in suggestions for %q, got %v", enIssues[0].Word, enIssues[0].Suggestions)
	}
	if !slices.Contains(enIssues[1].Suggestions, "separate") {
		t.Errorf("expected separate in suggestions for %q, got %v", enIssues[1].Word, enIssues[1].Suggestions)
	}

	// User dictionary silences custom words.
	extra := map[string]struct{}{"opengridcustom": {}}
	if issues := sc.CheckText("Workbook OpenGridCustom", extra); len(issues) != 0 {
		t.Fatalf("expected user dict word to be accepted, got %+v", issues)
	}

	// Whole-word replacement preserves surrounding punctuation.
	if got := ReplaceWordInText("New recieve, 2025", "recieve", "receive"); got != "New receive, 2025" {
		t.Errorf("ReplaceWordInText = %q", got)
	}
}
