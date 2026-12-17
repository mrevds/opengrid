package numfmt

import (
	"testing"

	"opengrid/internal/core/value"
)

func TestFormatDetailedAccounting(t *testing.T) {
	usd := `_($* #,##0.00_);_($* (#,##0.00);_($* "-"??_);_(@_)`
	eur := `_-[$€-2]* #,##0.00_-;_-[$€-2]* (#,##0.00);_-[$€-2]* "-"??_-;_-@_-`
	rub := `_-* #,##0.00\ [$₽-419]_-;_-* \-#,##0.00\ [$₽-419]_-;_-* "-"\ [$₽-419]_-;_-@_-`

	tests := []struct {
		name string
		val  value.Value
		code string
		want FormattedCell
	}{
		{
			name: "USD positive",
			val:  value.Number(1234.5),
			code: usd,
			want: FormattedCell{
				Text:     "$ 1,234.50",
				HasSplit: true,
				Left:     "$",
				Right:    "1,234.50",
				FillChar: " ",
				PadLeft:  "(",
				PadRight: ")",
			},
		},
		{
			name: "USD negative",
			val:  value.Number(-1234.5),
			code: usd,
			want: FormattedCell{
				Text:     "$ (1,234.50)",
				HasSplit: true,
				Left:     "$",
				Right:    "(1,234.50)",
				FillChar: " ",
				PadLeft:  "(",
				PadRight: "",
			},
		},
		{
			name: "USD zero dash",
			val:  value.Number(0),
			code: usd,
			want: FormattedCell{
				Text:     "$ -",
				HasSplit: true,
				Left:     "$",
				Right:    "-",
				FillChar: " ",
				PadLeft:  "(",
				PadRight: "00)",
			},
		},
		{
			name: "USD text section",
			val:  value.String("Total"),
			code: usd,
			want: FormattedCell{
				Text:     "Total",
				PadLeft:  "(",
				PadRight: ")",
			},
		},
		{
			name: "EUR positive",
			val:  value.Number(9876.54),
			code: eur,
			want: FormattedCell{
				Text:     "€ 9,876.54",
				HasSplit: true,
				Left:     "€",
				Right:    "9,876.54",
				FillChar: " ",
				PadLeft:  "-",
				PadRight: "-",
			},
		},
		{
			name: "RUB suffix positive",
			val:  value.Number(12345.67),
			code: rub,
			want: FormattedCell{
				Text:     "12 345,67 ₽",
				HasSplit: true,
				Left:     "",
				Right:    "12 345,67 ₽",
				FillChar: " ",
				PadLeft:  "-",
				PadRight: "-",
			},
		},
		{
			name: "RUB suffix zero dash",
			val:  value.Number(0),
			code: rub,
			want: FormattedCell{
				Text:     "- ₽",
				HasSplit: true,
				Left:     "",
				Right:    "- ₽",
				FillChar: " ",
				PadLeft:  "-",
				PadRight: "-",
			},
		},
		{
			name: "non-split trailing paren pad",
			val:  value.Number(42.5),
			code: `"$"#,##0.00_);("$"#,##0.00)`,
			want: FormattedCell{
				Text:     "$42.50",
				PadRight: ")",
			},
		},
		{
			name: "custom fill char",
			val:  value.Number(50),
			code: `"USD"*-#,##0.00`,
			want: FormattedCell{
				Text:     "USD 50.00",
				HasSplit: true,
				Left:     "USD",
				Right:    "50.00",
				FillChar: "-",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatDetailed(tc.val, tc.code)
			if got != tc.want {
				t.Fatalf("FormatDetailed(%v, %q) =\n  %+v\nwant\n  %+v", tc.val, tc.code, got, tc.want)
			}
		})
	}
}
