package parser

import (
	"testing"

	"opengrid/internal/core/formula/ast"
)

func TestExcelPrecedence(t *testing.T) {
	// In Excel, -2^2 is (-2)^2 = 4, NOT -(2^2) = -4.
	expr, err := Parse("=-2^2")
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	bin, ok := expr.(*ast.BinaryExpr)
	if !ok || bin.Op != "^" {
		t.Fatalf("expected top-level BinaryExpr(^), got %T %+v", expr, expr)
	}
	if _, ok := bin.Left.(*ast.UnaryExpr); !ok {
		t.Fatalf("expected left operand of ^ to be UnaryExpr(-2), got %T", bin.Left)
	}

	// Left-associative ^: 2^3^2 == (2^3)^2.
	expr2, err := Parse("=2^3^2")
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	b2 := expr2.(*ast.BinaryExpr)
	if _, ok := b2.Left.(*ast.BinaryExpr); !ok {
		t.Fatalf("expected left-associative ^, got %T on left", b2.Left)
	}
}

func TestShiftRefsAndFormat(t *testing.T) {
	expr, err := Parse("=SUM($A1:B$5) + Sheet2!C3")
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	shifted := ast.ShiftRefs(expr, 2, 1)
	got := shifted.Format()
	want := "SUM($A3:C$5)+Sheet2!D5"
	if got != want {
		t.Errorf("ShiftRefs format = %q, want %q", got, want)
	}
}

func TestTrimRangeParsingAndFormat(t *testing.T) {
	cases := []struct {
		formula  string
		wantMode uint8
		wantFmt  string
	}{
		{"=A1.:B10", 1, "A1.:B10"},
		{"=A1:.B10", 2, "A1:.B10"},
		{"=A1.:.B10", 3, "A1.:.B10"},
		{"=$A$1.:.$B$10", 3, "$A$1.:.$B$10"},
		{"=A.:A", 1, "A.:A"},
		{"=A:.A", 2, "A:.A"},
		{"=A.:.A", 3, "A.:.A"},
		{"=$A:.$C", 2, "$A:.$C"},
		{"=1.:5", 1, "1.:5"},
		{"=1:.5", 2, "1:.5"},
		{"=1.:.5", 3, "1.:.5"},
		{"=$1.:.$5", 3, "$1.:.$5"},
		{"=Sheet2!A1:.B10", 2, "Sheet2!A1:.B10"},
		{"='My Sheet'!A.:.C", 3, "'My Sheet'!A.:.C"},
	}

	for _, tc := range cases {
		expr, err := Parse(tc.formula)
		if err != nil {
			t.Fatalf("Parse(%q) error: %v", tc.formula, err)
		}
		rg, ok := expr.(*ast.RangeExpr)
		if !ok {
			t.Fatalf("Parse(%q) got %T, want *ast.RangeExpr", tc.formula, expr)
		}
		if rg.TrimMode != tc.wantMode {
			t.Errorf("Parse(%q) TrimMode = %d, want %d", tc.formula, rg.TrimMode, tc.wantMode)
		}
		if got := rg.Format(); got != tc.wantFmt {
			t.Errorf("Parse(%q).Format() = %q, want %q", tc.formula, got, tc.wantFmt)
		}
	}

	// Ensure dotted function names and decimals still parse properly.
	for _, f := range []string{"=T.DIST(1.5, 10, TRUE)", "=STDEV.S(A1:.A10)", "=0.5+.25"} {
		if _, err := Parse(f); err != nil {
			t.Fatalf("Parse(%q) unexpected error: %v", f, err)
		}
	}
}

func FuzzParse(f *testing.F) {
	seeds := []string{
		"=SUM(A1:B10)",
		"=-2^2+10%",
		`=IF(A1="test", 1, 2)`,
		"='My Sheet'!$A$1:Z99",
		"=((((((((1))))))))",
		"=1++--2",
		"=#DIV/0!",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(_ *testing.T, input string) {
		// Must never panic on any arbitrary input.
		_, _ = Parse(input)
	})
}
