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
		{"half away from zero 2.5 -> 3", value.Number(2.5), "0", "3"},
		{"half away from zero -2.5 -> -3", value.Number(-2.5), "0", "-3"},
		{"half away from zero 1.005 -> 1.01", value.Number(1.005), "0.00", "1.01"},
		{"zero padding 00", value.Number(5), "00", "05"},
		{"zero padding 000", value.Number(7), "000", "007"},
		{"thousands consistent EN", value.Number(1234567.89), "#,##0.00", "1,234,567.89"},
		{"thousands RU locale [$-419]", value.Number(1234.5), "[$-419]#,##0.00", "1 234,50"},
		{"currency rub", value.Number(9500.5), "#,##0.00 ₽", "9,500.50 ₽"},
		{"currency usd", value.Number(-42.1), "$#,##0.00", "-$42.10"},
		{"scale millions", value.Number(2500000), `#,##0.0,,"M"`, "2.5M"},
		{"scale thousands", value.Number(15000), `#,##0,"K"`, "15K"},
		{"fraction mixed", value.Number(1.5), "# ?/?", "1 1/2"},
		{"fraction simple", value.Number(0.25), "# ?/?", "1/4"},
		{"date dd.mm.yyyy", value.Number(46364), "dd.mm.yyyy", "08.12.2026"},
		{"date single d mmmm yyyy", value.Number(45731), "d mmmm yyyy", "15 March 2025"},
		{"date RU [$-419] d mmmm yyyy", value.Number(45731), "[$-419]d mmmm yyyy", "15 марта 2025"},
		{"date dddd weekday", value.Number(45731), "dddd", "Saturday"},
		{"date RU dddd weekday", value.Number(45731), "[$-419]dddd", "суббота"},
		{"datetime", value.Number(46364.5), "yyyy-mm-dd hh:mm", "2026-12-08 12:00"},
		{"time 12h AM/PM", value.Number(0.75), "h:mm AM/PM", "6:00 PM"},
		{"time mm:ss rounding 1/1440", value.Number(1.0 / 1440.0), "mm:ss", "01:00"},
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

func TestFormatTextAtPlaceholders(t *testing.T) {
	tests := []struct {
		name string
		val  value.Value
		code string
		want string
	}{
		{"single placeholder", value.String("abc"), "@", "abc"},
		{"repeated @@", value.String("abc"), "@@", "abcabc"},
		{"repeated triple @@@", value.String("x"), "@@@", "xxx"},
		{"wrapped (@)-(@)", value.String("x"), "(@)-(@)", "(x)-(x)"},
		{"quoted literal @ and placeholder", value.String("x"), `"@"@`, "@x"},
		{"escaped literal @ and placeholder", value.String("x"), `\@ @`, "@ x"},
		{"escaped backslash before placeholder", value.String("x"), `"@"-@-\\@-@`, `@-x-\x-x`},
		{"mixed quoted escaped single backslash", value.String("x"), `"@"-\@-@-@`, "@-@-x-x"},
		{"value containing @ not double-replaced", value.String("a@b"), `\@ @@`, "@ a@ba@b"},
		{"four-section text with repeated @", value.String("hi"), `0;-0;"-";(@)-(@)`, "(hi)-(hi)"},
		{"four-section literal @ only quoted", value.String("hi"), `0;0;0;"@"`, "@"},
		{"four-section literal @ only escaped", value.String("hi"), `0;0;0;\@`, "@"},
		{"numeric format ignores string", value.String("abc"), "0.00", "abc"},
		{"number with @@ stays general", value.Number(42), "@@", "42"},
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
