package value

import "testing"

func TestParseUserInputLongNumbersLeadingZerosAndThousands(t *testing.T) {
	tests := []struct {
		name         string
		raw          string
		commaDecimal bool
		want         Value
	}{
		{"bank account 20 digits", "40817810099910004312", true, String("40817810099910004312")},
		{"card 16 digits", "4276123456789012", true, String("4276123456789012")},
		{"leading zeros code", "00123", true, String("00123")},
		{"leading zero two digits", "07", true, String("07")},
		{"plain zero", "0", true, Number(0)},
		{"15-digit integer fits float64", "123456789012345", true, Number(123456789012345)},
		// RU / semicolon-CSV locale: single comma with 3 digits is decimal (weight/FX rates)!
		{"ru decimal 1,250", "1,250", true, Number(1.25)},
		{"ru decimal 92,500", "92,500", true, Number(92.5)},
		{"ru decimal comma 12,50", "12,50", true, Number(12.5)},
		{"ru decimal comma 0,123", "0,123", true, Number(0.123)},
		{"ru space thousands with comma", "1 234,56", true, Number(1234.56)},
		// Unambiguous English thousands work in both locales.
		{"english thousands millions", "1,234,567", true, Number(1234567)},
		{"english thousands with decimals", "1,234.56", true, Number(1234.56)},
		// EN / comma-CSV locale: single comma with 3 digits is thousands.
		{"en csv thousands 1,234", "1,234", false, Number(1234)},
		{"en csv negative thousands", "-12,345", false, Number(-12345)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseUserInputWithLocale(tc.raw, tc.commaDecimal)
			if got.Value != tc.want {
				t.Errorf("ParseUserInputWithLocale(%q, %v) = %+v, want %+v", tc.raw, tc.commaDecimal, got.Value, tc.want)
			}
		})
	}
}
