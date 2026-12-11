package analysis

import (
	"math"
	"testing"

	"opengrid/internal/core/value"
)

func nums(xs ...float64) []value.Value {
	out := make([]value.Value, len(xs))
	for i, x := range xs {
		out[i] = value.Number(x)
	}
	return out
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestProfileColumn(t *testing.T) {
	vals := append(nums(1, 2, 3, 4, 100), value.String("5"), value.String(" "), value.Empty(), value.String("Альфа"), value.String("Альфа"))
	p := ProfileColumnStats(vals)
	if p.Rows != 10 || p.Empty != 2 || p.Numbers != 5 || p.Text != 3 || p.NumbersAsText != 1 || p.Kind != "Смешанный" {
		t.Fatalf("counts %+v", p)
	}
	if p.Unique != 7 || p.Duplicates != 1 || p.Top[0].Value != "Альфа" || p.Top[0].Count != 2 {
		t.Fatalf("unique %+v", p)
	}
	// Quartiles of 1,2,3,4,100 by QUARTILE.INC: Q1 = 2, Q3 = 4 → fence 7, so 100 is an outlier.
	if p.Q1 != 2 || p.Q3 != 4 || p.Median != 3 || p.Outliers != 1 || p.OutlierSample[0] != 100 || p.Min != 1 || p.Max != 100 {
		t.Fatalf("numbers %+v", p)
	}
	total := 0
	for _, b := range p.Histogram {
		total += b.Count
	}
	if total != 5 {
		t.Fatalf("histogram %+v", p.Histogram)
	}
}

func TestRegexSplit(t *testing.T) {
	parts, w, err := RegexSplit([]string{"Альфа, 12 кг", "", "Бета;7"}, `[,;]\s*`, RegexSplitDelimiter)
	if err != nil || w != 2 || parts[0][1] != "12 кг" || parts[1] != nil || parts[2][0] != "Бета" {
		t.Fatalf("split %v %d %v", parts, w, err)
	}
	parts, w, err = RegexSplit([]string{"ИНН 7701234567 КПП 770101001"}, `ИНН (\d+) КПП (\d+)`, RegexSplitExtract)
	if err != nil || w != 2 || parts[0][0] != "7701234567" || parts[0][1] != "770101001" {
		t.Fatalf("extract %v %v", parts, err)
	}
	if _, _, err := RegexSplit([]string{"x"}, "(", RegexSplitDelimiter); err == nil {
		t.Fatal("bad pattern must fail")
	}
}

func TestLinearRegressionMatchesTextbookFormulas(t *testing.T) {
	x := []float64{1, 2, 3, 4, 5}
	y := []float64{2, 4, 5, 4, 5}
	xs := make([][]value.Value, len(x))
	for i := range x {
		xs[i] = nums(x[i])
	}
	r, err := LinearRegression(append(nums(y...), value.String("нет")), append(xs, nums(6)))
	if err != nil {
		t.Fatal(err)
	}
	// Simple regression by definition: slope = Sxy / Sxx, intercept = ȳ − slope·x̄.
	mx, my := 0.0, 0.0
	for i := range x {
		mx += x[i] / 5
		my += y[i] / 5
	}
	sxy, sxx, sst := 0.0, 0.0, 0.0
	for i := range x {
		sxy += (x[i] - mx) * (y[i] - my)
		sxx += (x[i] - mx) * (x[i] - mx)
		sst += (y[i] - my) * (y[i] - my)
	}
	slope := sxy / sxx
	icpt := my - slope*mx
	ssres := 0.0
	for i := range x {
		e := y[i] - (icpt + slope*x[i])
		ssres += e * e
	}
	if r.N != 5 || r.Skipped != 1 || !near(r.Coef[1], slope) || !near(r.Coef[0], icpt) {
		t.Fatalf("coef %+v", r)
	}
	if !near(r.R2, 1-ssres/sst) || !near(r.StdErr[1], math.Sqrt(ssres/3/sxx)) || !near(r.SSRes, ssres) {
		t.Fatalf("stats %+v", r)
	}
}

func TestLinearRegressionMultipleAndCollinear(t *testing.T) {
	var y []value.Value
	var xs [][]value.Value
	for i := range 8 {
		a, b := float64(i), float64((i*i)%5)
		y = append(y, value.Number(1+2*a-3*b))
		xs = append(xs, nums(a, b))
	}
	r, err := LinearRegression(y, xs)
	if err != nil {
		t.Fatal(err)
	}
	if !near(r.Coef[0], 1) || !near(r.Coef[1], 2) || !near(r.Coef[2], -3) || !near(r.R2, 1) {
		t.Fatalf("exact fit %+v", r)
	}
	for i := range xs {
		xs[i] = nums(xs[i][0].Num, 2*xs[i][0].Num)
	}
	if _, err := LinearRegression(y, xs); err == nil {
		t.Fatal("collinear X must fail")
	}
}
