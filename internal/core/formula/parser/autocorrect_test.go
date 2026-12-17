package parser

import "testing"

func TestSuggestFormulaFix(t *testing.T) {
	known := []string{"SUM", "AVERAGE", "VLOOKUP", "IF", "COUNTIF"}

	tests := []struct {
		raw     string
		want    string
		wantHit bool
	}{
		{"=SUM(A1;B1)", "=SUM(A1,B1)", true},
		{"=SUM(A1:A5", "=SUM(A1:A5)", true},
		{"=SUM(A1:A5))", "=SUM(A1:A5)", true},
		{"=SMU(A1:A5)", "=SUM(A1:A5)", true},
		{"=VLOKUP(A1;B1:C5;2;FALSE)", "=VLOOKUP(A1,B1:C5,2,FALSE)", true},
		{`=SUM("a;b",A1:A5)`, "", false},
		{`=SUM('Q1;Q2'!A1:A5)`, "", false},
		{`=SUM('SMU (1'!A1:A5)`, "", false},
		{`=SUM("a'b";A1:A5)`, `=SUM("a'b",A1:A5)`, true},
		{"=SUM(A1:A5)", "", false},
		{"plain text", "", false},
	}

	for _, tc := range tests {
		got, reason, ok := SuggestFormulaFix(tc.raw, known)
		if ok != tc.wantHit || got != tc.want {
			t.Errorf("SuggestFormulaFix(%q) = (%q, %q, %v), want (%q, %v)", tc.raw, got, reason, ok, tc.want, tc.wantHit)
		}
	}
}
