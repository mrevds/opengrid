package funcs_test

import (
	"math"
	"testing"
	"time"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/eval"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func evalWave17Formula(t *testing.T, formula string) value.Value {
	t.Helper()
	wb := workbook.New()
	sh := wb.ActiveSheet()
	expr, err := parser.Parse(formula)
	if err != nil {
		t.Fatalf("parser.Parse(%q) failed: %v", formula, err)
	}
	ev := eval.New(funcs.NewDefaultRegistry())
	return ev.Eval(wb, sh.ID, coord.CellRef{Row: 0, Col: 0}, expr)
}

func curYearSerial(month time.Month, day int) float64 {
	y := time.Now().Year()
	if y == 1900 && month == time.February && day == 29 {
		return 60
	}
	s := funcs.DateToSerial(time.Date(y, month, day, 0, 0, 0, 0, time.UTC))
	if y == 1900 && month < time.March {
		s--
	}
	return s
}

func TestToNumberDateTimeCoercion(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  float64
		eps   float64
	}{
		// Existing numeric & scientific parsing preserved
		{"negative float", " -3.5 ", -3.5, 1e-12},
		{"scientific", "1e5", 100000, 1e-12},
		{"integer", "42", 42, 1e-12},

		// ISO dates and date+time
		{"ISO date", "2024-03-05", 45356, 1e-12},
		{"ISO slash date", "2024/03/05", 45356, 1e-12},
		{"ISO trimmed", "  2024-03-05  ", 45356, 1e-12},
		{"ISO date+time 24h", "2024-03-05 14:30", 45356 + 14.5/24.0, 1e-12},
		{"ISO date+time with seconds", "2024-03-05 14:30:15", 45356 + (14*3600+30*60+15)/86400.0, 1e-12},
		{"ISO date+time AM/PM", "2024/03/05 6:30 PM", 45356 + 18.5/24.0, 1e-12},
		{"ISO T separator", "2024-03-05T06:00:00", 45356.25, 1e-12},

		// 1900 leap bug boundary
		{"1900-01-01 serial 1", "1900-01-01", 1, 1e-12},
		{"1900-02-28 serial 59", "1900-02-28", 59, 1e-12},
		{"1900-02-29 leap bug serial 60", "1900-02-29", 60, 1e-12},
		{"1900-03-01 serial 61", "1900-03-01", 61, 1e-12},
		{"2024-02-29 leap year", "2024-02-29", 45351, 1e-12},

		// US slash/dash dates
		{"US M/D/YYYY", "3/5/2024", 45356, 1e-12},
		{"US M/D/YY 2024", "3/5/24", 45356, 1e-12},
		{"US M/D/YY 1999", "12/31/99", 36525, 1e-12},
		{"US M-D-YYYY", "3-5-2024", 45356, 1e-12},
		{"US M/D/YYYY with time AM/PM", "3/5/2024 6:30 PM", 45356 + 18.5/24.0, 1e-12},
		{"US M/D current year", "1/2", curYearSerial(time.January, 2), 1e-12},
		{"US M-D current year", "3-5", curYearSerial(time.March, 5), 1e-12},

		// Month-name dates
		{"D-Mon-YYYY", "5-Mar-2024", 45356, 1e-12},
		{"Mon D, YYYY", "Mar 5, 2024", 45356, 1e-12},
		{"D Mon YYYY", "5 Mar 2024", 45356, 1e-12},
		{"March D, YYYY", "March 5, 2024", 45356, 1e-12},
		{"lowercase month", "march 5, 2024", 45356, 1e-12},
		{"Mon-D current year", "Mar-5", curYearSerial(time.March, 5), 1e-12},
		{"D-Mon current year", "5-Mar", curYearSerial(time.March, 5), 1e-12},

		// Time-only strings
		{"H:MM", "1:30", 0.0625, 1e-12},
		{"H:MM:SS", "1:30:30", (1*3600 + 30*60 + 30) / 86400.0, 1e-12},
		{"H:MM:SS.fff", "0:00:01.5", 1.5 / 86400.0, 1e-12},
		{"H:MM PM", "6:30 PM", 0.7708333333333334, 1e-12},
		{"H:MM:SS AM", "12:00:00 AM", 0.0, 1e-12},
		{"H:MM PM noon", "12:00 PM", 0.5, 1e-12},
		{"H PM", "6 PM", 0.75, 1e-12},
		{"H:MM AM compact", "6:30AM", 6.5 / 24.0, 1e-12},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, errCode := funcs.ToNumber(value.String(tc.input))
			if errCode != value.ErrNone {
				t.Fatalf("ToNumber(%q) returned error %v, want ErrNone", tc.input, errCode)
			}
			if math.Abs(got-tc.want) > tc.eps {
				t.Fatalf("ToNumber(%q) = %.15f, want %.15f", tc.input, got, tc.want)
			}
		})
	}
}

func TestToNumberRejectsInvalidStrings(t *testing.T) {
	bad := []string{
		"",
		"   ",
		"abc",
		"1/2/3/4",
		"13/1/2024",
		"0/5/2024",
		"2024-02-30",
		"2023-02-29",
		"2024-04-31",
		"1899-12-31",
		"24:00",
		"25:00",
		"12:60",
		"12:00:60",
		"0:30 AM",
		"13:00 PM",
		"1:5",
		"1:30.",
		"-1-2",
		"1/-2",
		"5-Mar-2024 25:00",
		"Mar 32, 2024",
	}
	for _, s := range bad {
		t.Run(s, func(t *testing.T) {
			if n, errCode := funcs.ToNumber(value.String(s)); errCode != value.ErrValue {
				t.Fatalf("ToNumber(%q) = (%v, %v), want ErrValue", s, n, errCode)
			}
		})
	}
}

func TestWave17FormulaCoercionAndText(t *testing.T) {
	numCases := []struct {
		formula string
		want    float64
		eps     float64
	}{
		{`=--"2024-03-05"`, 45356, 1e-12},
		{`="2024-03-05"+7`, 45363, 1e-12},
		{`="1:30"+"0:45"`, 0.09375, 1e-12},
		{`=VALUE("1/2")`, curYearSerial(time.January, 2), 1e-12},
		{`=VALUE("1:30")`, 0.0625, 1e-12},
		{`=VALUE("6:30 PM")`, 0.7708333333333334, 1e-12},
		{`=VALUE("5-Mar-2024")`, 45356, 1e-12},
		{`=VALUE("50%")`, 0.5, 1e-12},
		{`=VALUE("1,234.5")`, 1234.5, 1e-12},
		{`=VALUE("-3.5")`, -3.5, 1e-12},
		{`=VALUE("1e5")`, 100000, 1e-12},
		{`=MONTH("Mar 5, 2024")`, 3, 1e-12},
		{`=HOUR("6:30 PM")`, 18, 1e-12},
	}

	for _, tc := range numCases {
		got := evalWave17Formula(t, tc.formula)
		if got.Kind != value.KindNumber || math.Abs(got.Num-tc.want) > tc.eps {
			t.Fatalf("%s = %#v, want %v", tc.formula, got, tc.want)
		}
	}

	errCases := []string{
		`=VALUE("abc")`,
		`=VALUE("1/2/3/4")`,
		`=VALUE("2023-02-29")`,
		`=--"abc"`,
		`="1/2/3/4"+1`,
	}
	for _, f := range errCases {
		got := evalWave17Formula(t, f)
		if got != value.Error(value.ErrValue) {
			t.Fatalf("%s = %#v, want #VALUE!", f, got)
		}
	}

	textCases := []struct {
		formula string
		want    string
	}{
		{`=TEXT("abc","@@")`, "abcabc"},
		{`=TEXT("x","(@)-(@)")`, "(x)-(x)"},
		{`=TEXT("x","""@""-@")`, "@-x"},
		{`=TEXT("x","\@ @")`, "@ x"},
		{`=TEXT("hi","0;0;0;""@""-@")`, "@-hi"},
	}
	for _, tc := range textCases {
		got := evalWave17Formula(t, tc.formula)
		if got != value.String(tc.want) {
			t.Fatalf("%s = %#v, want %q", tc.formula, got, tc.want)
		}
	}
}
