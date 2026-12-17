package workbook

import "testing"

func TestLegacyPasswordHash(t *testing.T) {
	// Known Excel values: "password" -> 83AF, "test" -> CBEB.
	if got := LegacyPasswordHash("password"); got != "83AF" {
		t.Errorf("password: %s", got)
	}
	if got := LegacyPasswordHash("test"); got != "CBEB" {
		t.Errorf("test: %s", got)
	}
	var p SheetProtection
	p.SetPassword("secret")
	if !p.CheckPassword("secret") || p.CheckPassword("wrong") {
		t.Error("password check")
	}
	if !(SheetProtection{}).CheckPassword("anything") {
		t.Error("no password must accept")
	}
}
