package numfmt

import (
	"testing"

	"opengrid/internal/core/value"
)

// The formats that typing "5:30", "$5.50", "(5)", "1 1/2" or "Mar 15" gives a cell must display like Excel.
func TestFormatsAppliedByTypedEntry(t *testing.T) {
	cases := []struct {
		n    float64
		code string
		want string
	}{
		{5.5 / 24, "h:mm", "5:30"}, {12.5 / 24, "h:mm AM/PM", "12:30 PM"}, {3723.0 / 86400, "h:mm:ss", "1:02:03"}, {25.0 / 24, "[h]:mm:ss", "25:00:00"},
		{5.5, "$#,##0.00", "$5.50"}, {-5, "$#,##0", "-$5"}, {-5, "0_);(0)", "(5)"}, {-1234.5, "#,##0.00_);(#,##0.00)", "(1,234.50)"}, {1.5, "# ?/?", "1 1/2"},
		{45366, "d-mmm", "15-Mar"}, {45366, "d-mmm-yy", "15-Mar-24"}, {45366, "dd.mm.yyyy", "15.03.2024"}, {45366 + 10.5/24, "dd.mm.yyyy h:mm", "15.03.2024 10:30"},
	}
	for _, c := range cases {
		got := Format(value.Number(c.n), c.code)
		if got != c.want {
			t.Errorf("Format(%v, %q) = %q, want %q", c.n, c.code, got, c.want)
		}
	}
}
