package value

import (
	"math"
	"testing"
)

func TestTypedEntryRecognition(t *testing.T) {
	cases := []struct {
		in   string
		num  float64
		code string
	}{
		{"5:30", 5.5 / 24, "h:mm"}, {"12:30 PM", 12.5 / 24, "h:mm AM/PM"}, {"12:00 AM", 0, "h:mm AM/PM"}, {"1:02:03", 3723.0 / 86400, "h:mm:ss"},
		{"25:00", 25.0 / 24, "[h]:mm:ss"}, {"$5.50", 5.5, "$#,##0.00"}, {"$1,000", 1000, "$#,##0"}, {"-$5", -5, "$#,##0"}, {"(5)", -5, "0_);(0)"},
		{"(1,234.50)", -1234.5, "#,##0.00_);(#,##0.00)"}, {"1 1/2", 1.5, "# ?/?"}, {"3/5/2024", 45415, "dd.mm.yyyy"}, {"15/3/2024", 45366, "dd.mm.yyyy"},
		{"3/15/2024", 45366, "dd.mm.yyyy"}, {"15-Mar-2024", 45366, "d-mmm-yy"}, {"Mar 15, 2024", 45366, "d-mmm-yy"}, {"March 15 2024", 45366, "d-mmm-yy"},
		{"15.03.24", 45366, "dd.mm.yyyy"}, {"15.3.2024 10:30", 45366 + 10.5/24, "dd.mm.yyyy h:mm"},
	}
	for _, c := range cases {
		p := ParseUserInput(c.in)
		code := p.NumFmt
		if p.IsDate {
			code = p.DateFormat
		}
		if p.Value.Kind != KindNumber || math.Abs(p.Value.Num-c.num) > 1e-9 || code != c.code {
			t.Errorf("%q = kind %v %v fmt %q, want %v fmt %q", c.in, p.Value.Kind, p.Value.Num, code, c.num, c.code)
		}
	}
	for _, in := range []string{"hello", "1.5", "12:75", "13:00 PM", "31/2/2024", "00123", "5:", "abc 15", "1/2/3/4", "$", "1 2/0", "Foo 15"} {
		if p := ParseUserInput(in); p.IsDate || p.NumFmt != "" {
			t.Errorf("%q must not be recognised, got date=%v fmt=%q", in, p.IsDate, p.NumFmt)
		}
	}
}
