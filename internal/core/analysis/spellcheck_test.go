package analysis

import (
	"slices"
	"testing"
)

func TestSpellChecker_RussianAndEnglish(t *testing.T) {
	sc := NewSpellChecker()

	// Valid Russian/English business text + acronyms + URLs should produce zero issues.
	if issues := sc.CheckText("Бухгалтерия ООО НДС договор оплаты 2025 https://example.com test@example.com", nil); len(issues) != 0 {
		t.Fatalf("unexpected issues on valid Russian text: %+v", issues)
	}
	if issues := sc.CheckText("Quarterly revenue report balance KPI USD", nil); len(issues) != 0 {
		t.Fatalf("unexpected issues on valid English text: %+v", issues)
	}

	// Russian typo: "Бухгалтирия" -> suggests "Бухгалтерия" (preserving leading capital).
	ruIssues := sc.CheckText("Бухгалтирия и догавор", nil)
	if len(ruIssues) != 2 {
		t.Fatalf("expected 2 Russian typos, got %+v", ruIssues)
	}
	if !slices.Contains(ruIssues[0].Suggestions, "Бухгалтерия") {
		t.Errorf("expected Бухгалтерия in suggestions for %q, got %v", ruIssues[0].Word, ruIssues[0].Suggestions)
	}
	if !slices.Contains(ruIssues[1].Suggestions, "договор") {
		t.Errorf("expected договор in suggestions for %q, got %v", ruIssues[1].Word, ruIssues[1].Suggestions)
	}

	// English typo: "recieve" -> suggests "receive".
	enIssues := sc.CheckText("Please recieve invoice", nil)
	if len(enIssues) != 1 || enIssues[0].Word != "recieve" {
		t.Fatalf("expected recieve typo, got %+v", enIssues)
	}
	if !slices.Contains(enIssues[0].Suggestions, "receive") {
		t.Errorf("expected receive in suggestions, got %v", enIssues[0].Suggestions)
	}

	// User dictionary silences custom words.
	extra := map[string]struct{}{"опенгрид": {}}
	if issues := sc.CheckText("Таблица ОпенГрид", extra); len(issues) != 0 {
		t.Fatalf("expected user dict word to be accepted, got %+v", issues)
	}

	// Whole-word replacement preserves surrounding punctuation.
	if got := ReplaceWordInText("Новый догавор, 2025", "догавор", "договор"); got != "Новый договор, 2025" {
		t.Errorf("ReplaceWordInText = %q", got)
	}
}
