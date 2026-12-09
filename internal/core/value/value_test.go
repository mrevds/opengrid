package value

import (
	"math"
	"testing"
)

func TestParseUserInput(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		want      Value
		isFormula bool
		isPercent bool
	}{
		{"empty", "", Empty(), false, false},
		{"formula", "=SUM(A1:A5)", Empty(), true, false},
		{"forced text", "'00123", String("00123"), false, false},
		{"forced equals", "'=1+1", String("=1+1"), false, false},
		{"bool true", "true", Bool(true), false, false},
		{"bool false", "FALSE", Bool(false), false, false},
		{"integer", "42", Number(42), false, false},
		{"negative float", " -3.14 ", Number(-3.14), false, false},
		{"scientific", "1.5e3", Number(1500), false, false},
		{"percent", "25%", Number(0.25), false, true},
		{"error literal", "#DIV/0!", Error(ErrDiv0), false, false},
		{"plain text", "Hello OpenGrid", String("Hello OpenGrid"), false, false},
		{"spaces only preserved", "   ", String("   "), false, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseUserInput(tc.raw)
			if got.IsFormula != tc.isFormula {
				t.Errorf("IsFormula = %v, want %v", got.IsFormula, tc.isFormula)
			}
			if got.IsPercent != tc.isPercent {
				t.Errorf("IsPercent = %v, want %v", got.IsPercent, tc.isPercent)
			}
			if got.Value != tc.want {
				t.Errorf("Value = %+v, want %+v", got.Value, tc.want)
			}
		})
	}
}

func TestNumberNormalization(t *testing.T) {
	negZero := math.Copysign(0, -1)
	v := Number(negZero)
	if math.Signbit(v.Num) {
		t.Error("expected -0.0 to be normalized to +0.0")
	}
	if Number(math.NaN()).Err != ErrNum {
		t.Error("expected NaN to become #NUM!")
	}
	if Number(math.Inf(1)).Err != ErrNum {
		t.Error("expected +Inf to become #NUM!")
	}
}
