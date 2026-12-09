package numfmt

import (
	"testing"

	"opengrid/internal/core/value"
)

func TestFormatNumbersAndDates(t *testing.T) {
	tests := []struct {
		name string
		val  value.Value
		code string
		want string
	}{
		{"general", value.Number(12.5), "", "12.5"},
		{"percent", value.Number(0.425), "0.0%", "42.5%"},
		{"thousands", value.Number(1234567.89), "#,##0.00", "1 234 567.89"},
		{"currency rub", value.Number(9500.5), "#,##0.00 ₽", "9 500.50 ₽"},
		{"currency usd", value.Number(-42.1), "$#,##0.00", "-$42.10"},
		{"date dd.mm.yyyy", value.Number(46364), "dd.mm.yyyy", "08.12.2026"},
		{"datetime", value.Number(46364.5), "yyyy-mm-dd hh:mm", "2026-12-08 12:00"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Format(tc.val, tc.code)
			if got != tc.want {
				t.Errorf("Format(%v, %q) = %q, want %q", tc.val, tc.code, got, tc.want)
			}
		})
	}
}
