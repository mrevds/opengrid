package analysis

import (
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func valTest(t *testing.T, rule ValidationRule, raw string) error {
	t.Helper()
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 5}, value.Number(10)) // F1 = 10
	rule.Range = coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 9, Col: 0}}
	rule.AllowBlank = true
	return ValidateInput(wb, sh.ID, []ValidationRule{rule}, coord.CellRef{Row: 0, Col: 0}, raw)
}

func TestValidationWholeAndDecimalOperators(t *testing.T) {
	cases := []struct {
		rule ValidationRule
		raw  string
		ok   bool
	}{
		{ValidationRule{Kind: ValWhole, Operator: "between", Formula1: "1", Formula2: "10"}, "5", true},
		{ValidationRule{Kind: ValWhole, Operator: "between", Formula1: "1", Formula2: "10"}, "5.5", false},
		{ValidationRule{Kind: ValWhole, Operator: "between", Formula1: "1", Formula2: "10"}, "11", false},
		{ValidationRule{Kind: ValWhole, Operator: "notBetween", Formula1: "1", Formula2: "10"}, "11", true},
		{ValidationRule{Kind: ValDecimal, Operator: "greaterThan", Formula1: "0"}, "0.1", true},
		{ValidationRule{Kind: ValDecimal, Operator: "greaterThan", Formula1: "0"}, "-1", false},
		{ValidationRule{Kind: ValDecimal, Operator: "lessThanOrEqual", Formula1: "F1"}, "10", true},
		{ValidationRule{Kind: ValDecimal, Operator: "lessThanOrEqual", Formula1: "F1"}, "10.5", false},
		{ValidationRule{Kind: ValDecimal, Operator: "equal", Formula1: "3"}, "abc", false},
		{ValidationRule{Kind: ValTextLength, Operator: "between", Formula1: "2", Formula2: "4"}, "abc", true},
		{ValidationRule{Kind: ValTextLength, Operator: "between", Formula1: "2", Formula2: "4"}, "abcde", false},
		{ValidationRule{Kind: ValTime, Operator: "between", Formula1: "0.25", Formula2: "0.75"}, "12:00", true},
		{ValidationRule{Kind: ValCustom, Formula1: "A1>5"}, "7", true},
		{ValidationRule{Kind: ValCustom, Formula1: "A1>5"}, "3", false},
	}
	for _, c := range cases {
		err := valTest(t, c.rule, c.raw)
		if (err == nil) != c.ok {
			t.Errorf("%s %s %q: err=%v, want ok=%v", c.rule.Kind, c.rule.Operator, c.raw, err, c.ok)
		}
	}
}

func TestValidationWarningStyleAsksUser(t *testing.T) {
	for _, style := range []string{"warning", "information"} {
		r := ValidationRule{Kind: ValWhole, Operator: "equal", Formula1: "1", AlertStyle: style}
		err := valTest(t, r, "5")
		if err == nil || !strings.HasPrefix(err.Error(), "validation-"+style+": ") {
			t.Fatalf("%s style must report a soft alert, got %v", style, err)
		}
	}
	r := ValidationRule{Kind: ValWhole, Operator: "equal", Formula1: "1", AlertStyle: "warning", NoErrorAlert: true}
	if err := valTest(t, r, "5"); err != nil {
		t.Fatalf("no alert: %v", err)
	}
}

func TestValidationDefaultMessage(t *testing.T) {
	err := valTest(t, ValidationRule{Kind: ValWhole, Operator: "equal", Formula1: "1"}, "5")
	if err == nil || err.Error() != "validation: "+DefaultValidationMessage {
		t.Fatalf("unexpected %v", err)
	}
}
