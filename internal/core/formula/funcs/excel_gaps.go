package funcs

import (
	"math"
	"slices"
	"time"

	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/value"
)

// Functions found missing when OpenGrid was checked against Excel's function library:
// depreciation (DB, VDB), money-market (DISC, INTRATE), DOLLAR, FVSCHEDULE, PERCENTOF,
// statistics and tests (PEARSON, SKEW, KURT, T.*, F.TEST, CHISQ.TEST, CONFIDENCE.*, BINOM.DIST,
// PROB, MODE.MULT) and regressions (LINEST, LOGEST, GROWTH).
func registerExcelGaps(r *Registry) {
	r.Register("DB", fnDB)
	r.Register("VDB", fnVDB)
	r.Register("DOLLAR", fnDollar)
	r.Register("FVSCHEDULE", fnFVSchedule)
	r.Register("DISC", fnDisc)
	r.Register("INTRATE", fnIntRate)
	r.Register("PERCENTOF", fnPercentOf)
	r.Register("PEARSON", fnCorrel)
	r.Register("SKEW", fnSkew(false))
	r.Register("SKEW.P", fnSkew(true))
	r.Register("KURT", fnKurt)
	r.Register("T.DIST", fnTDist)
	r.Register("T.DIST.2T", fnTDistTails(2))
	r.Register("T.DIST.RT", fnTDistTails(1))
	r.Register("TDIST", fnTDistLegacy)
	r.Register("T.INV", fnTInv)
	r.Register("T.INV.2T", fnTInv2T)
	r.Register("TINV", fnTInv2T)
	r.Register("T.TEST", fnTTest)
	r.Register("TTEST", fnTTest)
	r.Register("F.TEST", fnFTest)
	r.Register("FTEST", fnFTest)
	r.Register("CHISQ.TEST", fnChisqTest)
	r.Register("CHITEST", fnChisqTest)
	r.Register("CHISQ.DIST.RT", fnChisqDistRT)
	r.Register("CHIDIST", fnChisqDistRT)
	r.Register("CONFIDENCE.NORM", fnConfidenceNorm)
	r.Register("CONFIDENCE", fnConfidenceNorm)
	r.Register("CONFIDENCE.T", fnConfidenceT)
	r.Register("BINOM.DIST", fnBinomDist)
	r.Register("BINOMDIST", fnBinomDist)
	r.Register("PROB", fnProb)
	r.RegisterArray("MODE.MULT", fnModeMult)
	r.RegisterArray("LINEST", fnLinest(false))
	r.RegisterArray("LOGEST", fnLinest(true))
	r.RegisterArray("GROWTH", fnGrowth)
}

func num(a Arg) (float64, value.ErrorCode) { return ToNumber(a.AsScalar()) }

func nums(args []Arg, idx ...int) ([]float64, value.ErrorCode) {
	out := make([]float64, len(idx))
	for i, k := range idx {
		if k >= len(args) {
			return nil, value.ErrValue
		}
		v, e := num(args[k])
		if e != value.ErrNone {
			return nil, e
		}
		out[i] = v
	}
	return out, value.ErrNone
}

func optNum(args []Arg, k int, def float64) (float64, value.ErrorCode) {
	if k >= len(args) || args[k].Omitted {
		return def, value.ErrNone
	}
	return num(args[k])
}

func optBool(args []Arg, k int, def bool) bool {
	if k >= len(args) || args[k].Omitted {
		return def
	}
	v := args[k].AsScalar()
	switch v.Kind {
	case value.KindBool:
		return v.Bool
	case value.KindNumber:
		return v.Num != 0
	}
	return def
}

// --- depreciation ---

// fnDB is fixed-declining balance depreciation: DB(cost, salvage, life, period, [month]).
func fnDB(_ Context, args []Arg) value.Value {
	if len(args) < 4 || len(args) > 5 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2, 3)
	if e != value.ErrNone {
		return value.Error(e)
	}
	cost, salvage, life, period := v[0], v[1], v[2], math.Trunc(v[3])
	month, e := optNum(args, 4, 12)
	if e != value.ErrNone {
		return value.Error(e)
	}
	month = math.Trunc(month)
	if cost < 0 || salvage < 0 || life <= 0 || period <= 0 || month < 1 || month > 12 || period > life+1 || (period == life+1 && month == 12) {
		return value.Error(value.ErrNum)
	}
	if cost == 0 {
		return value.Number(0)
	}
	rate := math.Round((1-math.Pow(salvage/cost, 1/life))*1000) / 1000
	total := 0.0
	dep := cost * rate * month / 12
	if period == 1 {
		return value.Number(dep)
	}
	total = dep
	for p := 2.0; p <= period; p++ {
		if p == life+1 {
			dep = (cost - total) * rate * (12 - month) / 12
		} else {
			dep = (cost - total) * rate
		}
		total += dep
	}
	return value.Number(dep)
}

// fnVDB is variable declining balance: VDB(cost, salvage, life, start, end, [factor], [no_switch]).
func fnVDB(_ Context, args []Arg) value.Value {
	if len(args) < 5 || len(args) > 7 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2, 3, 4)
	if e != value.ErrNone {
		return value.Error(e)
	}
	cost, salvage, life, start, end := v[0], v[1], v[2], v[3], v[4]
	factor, e := optNum(args, 5, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	noSwitch := optBool(args, 6, false)
	if cost < 0 || salvage < 0 || life <= 0 || start < 0 || end < start || end > life || factor <= 0 {
		return value.Error(value.ErrNum)
	}
	// Walk whole periods, depreciating each by DDB or (when it is larger and switching is allowed)
	// straight line over the remaining life; fractional start/end take the matching share.
	book := cost
	total := 0.0
	switched := false
	slPerPeriod := 0.0
	for p := 0.0; p < math.Ceil(end); p++ {
		ddb := book * factor / life
		if ddb > book-salvage {
			ddb = math.Max(book-salvage, 0)
		}
		dep := ddb
		if !noSwitch {
			if !switched {
				remaining := life - p
				if remaining > 0 {
					sl := (book - salvage) / remaining
					if sl > ddb {
						switched = true
						slPerPeriod = sl
					}
				}
			}
			if switched {
				dep = math.Min(slPerPeriod, math.Max(book-salvage, 0))
			}
		}
		lo, hi := math.Max(start, p), math.Min(end, p+1)
		if hi > lo {
			total += dep * (hi - lo)
		}
		book -= dep
	}
	return value.Number(total)
}

// --- money ---

// fnDollar formats a number as currency text: Russian Excel's РУБЛЬ, "1 234,57 ₽".
func fnDollar(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	n, e := num(args[0])
	if e != value.ErrNone {
		return value.Error(e)
	}
	dec, e := optNum(args, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	d := int(math.Trunc(dec))
	if d < 0 {
		p := math.Pow(10, float64(-d))
		n = math.Round(n/p) * p
		d = 0
	}
	code := "#,##0"
	if d > 0 {
		code += "." + string(slices.Repeat([]byte{'0'}, min(d, 30)))
	}
	code += ` "₽"`
	return value.String(numfmt.Format(value.Number(n), code+";-"+code))
}

func fnFVSchedule(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	p, e := num(args[0])
	if e != value.ErrNone {
		return value.Error(e)
	}
	bad := value.ErrNone
	args[1].EachValue(func(v value.Value) bool {
		if v.IsEmpty() {
			return true
		}
		r, e := ToNumber(v)
		if e != value.ErrNone {
			bad = e
			return false
		}
		p *= 1 + r
		return true
	})
	if bad != value.ErrNone {
		return value.Error(bad)
	}
	return value.Number(p)
}

// dayCount returns the days between two serial dates and the year length for an Excel basis.
func dayCount(s, m float64, basis int) (days, year float64, ok bool) {
	d1, d2 := SerialToDate(math.Trunc(s)), SerialToDate(math.Trunc(m))
	actual := math.Trunc(m) - math.Trunc(s)
	thirty := func(euro bool) float64 {
		y1, m1, dd1 := d1.Date()
		y2, m2, dd2 := d2.Date()
		a, b := dd1, dd2
		if euro {
			a, b = min(a, 30), min(b, 30)
		} else {
			lastFeb := func(t time.Time) bool { return t.Month() == time.February && t.AddDate(0, 0, 1).Month() == time.March }
			if lastFeb(d1) && lastFeb(d2) {
				b = 30
			}
			if lastFeb(d1) {
				a = 30
			}
			if b == 31 && a >= 30 {
				b = 30
			}
			if a == 31 {
				a = 30
			}
		}
		return float64((y2-y1)*360 + (int(m2)-int(m1))*30 + (b - a))
	}
	switch basis {
	case 0:
		return thirty(false), 360, true
	case 1:
		y1, y2 := d1.Year(), d2.Year()
		total := 0.0
		for y := y1; y <= y2; y++ {
			total += float64(time.Date(y+1, 1, 1, 0, 0, 0, 0, time.UTC).Sub(time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)).Hours() / 24)
		}
		return actual, total / float64(y2-y1+1), true
	case 2:
		return actual, 360, true
	case 3:
		return actual, 365, true
	case 4:
		return thirty(true), 360, true
	}
	return 0, 0, false
}

func fnDisc(_ Context, args []Arg) value.Value {
	return moneyMarket(args, func(price, redemption, days, year float64) float64 {
		return (redemption - price) / redemption * year / days
	})
}

func fnIntRate(_ Context, args []Arg) value.Value {
	return moneyMarket(args, func(investment, redemption, days, year float64) float64 {
		return (redemption - investment) / investment * year / days
	})
}

func moneyMarket(args []Arg, f func(a, redemption, days, year float64) float64) value.Value {
	if len(args) < 4 || len(args) > 5 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2, 3)
	if e != value.ErrNone {
		return value.Error(e)
	}
	basis, e := optNum(args, 4, 0)
	if e != value.ErrNone {
		return value.Error(e)
	}
	if v[2] <= 0 || v[3] <= 0 || math.Trunc(v[0]) >= math.Trunc(v[1]) {
		return value.Error(value.ErrNum)
	}
	days, year, ok := dayCount(v[0], v[1], int(math.Trunc(basis)))
	if !ok || days <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number(f(v[2], v[3], days, year))
}

// fnPercentOf is PERCENTOF(subset, total) = SUM(subset) / SUM(total).
func fnPercentOf(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	a, e1 := collectNumbers(args[:1])
	b, e2 := collectNumbers(args[1:])
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	sa, sb := 0.0, 0.0
	for _, x := range a {
		sa += x
	}
	for _, x := range b {
		sb += x
	}
	if sb == 0 {
		return value.Error(value.ErrDiv0)
	}
	return value.Number(sa / sb)
}

// --- descriptive statistics ---

func meanSD(xs []float64, sample bool) (mean, sd float64) {
	for _, x := range xs {
		mean += x
	}
	mean /= float64(len(xs))
	ss := 0.0
	for _, x := range xs {
		ss += (x - mean) * (x - mean)
	}
	n := float64(len(xs))
	if sample {
		n--
	}
	return mean, math.Sqrt(ss / n)
}

func fnSkew(population bool) Fn {
	return func(_ Context, args []Arg) value.Value {
		xs, e := collectNumbers(args)
		if e != value.ErrNone {
			return value.Error(e)
		}
		n := float64(len(xs))
		if n < 3 && !population || n < 1 {
			return value.Error(value.ErrDiv0)
		}
		mean, sd := meanSD(xs, !population)
		if sd == 0 {
			return value.Error(value.ErrDiv0)
		}
		s := 0.0
		for _, x := range xs {
			z := (x - mean) / sd
			s += z * z * z
		}
		if population {
			return value.Number(s / n)
		}
		return value.Number(n / ((n - 1) * (n - 2)) * s)
	}
}

func fnKurt(_ Context, args []Arg) value.Value {
	xs, e := collectNumbers(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	n := float64(len(xs))
	if n < 4 {
		return value.Error(value.ErrDiv0)
	}
	mean, sd := meanSD(xs, true)
	if sd == 0 {
		return value.Error(value.ErrDiv0)
	}
	s := 0.0
	for _, x := range xs {
		s += math.Pow((x-mean)/sd, 4)
	}
	return value.Number(n*(n+1)/((n-1)*(n-2)*(n-3))*s - 3*(n-1)*(n-1)/((n-2)*(n-3)))
}

// --- distributions ---

// betaInc is the regularized incomplete beta function I_x(a, b) (Numerical Recipes, Lentz).
func betaInc(x, a, b float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	la, _ := math.Lgamma(a + b)
	lb, _ := math.Lgamma(a)
	lc, _ := math.Lgamma(b)
	front := math.Exp(la - lb - lc + a*math.Log(x) + b*math.Log(1-x))
	if x > (a+1)/(a+b+2) {
		return 1 - betaInc(1-x, b, a)
	}
	const tiny = 1e-300
	f, c, d := 1.0, 1.0, 0.0
	for i := 0; i <= 400; i++ {
		m := float64(i / 2)
		var num float64
		switch {
		case i == 0:
			num = 1
		case i%2 == 0:
			num = m * (b - m) * x / ((a + 2*m - 1) * (a + 2*m))
		default:
			num = -(a + m) * (a + b + m) * x / ((a + 2*m) * (a + 2*m + 1))
		}
		d = 1 + num*d
		if math.Abs(d) < tiny {
			d = tiny
		}
		d = 1 / d
		c = 1 + num/c
		if math.Abs(c) < tiny {
			c = tiny
		}
		cd := c * d
		f *= cd
		if math.Abs(1-cd) < 1e-14 {
			break
		}
	}
	return front * (f - 1) / a
}

// gammaIncQ is the regularized upper incomplete gamma Q(a, x).
func gammaIncQ(a, x float64) float64 {
	if x <= 0 {
		return 1
	}
	lg, _ := math.Lgamma(a)
	if x < a+1 {
		sum, del, ap := 1/a, 1/a, a
		for range 1000 {
			ap++
			del *= x / ap
			sum += del
			if math.Abs(del) < math.Abs(sum)*1e-15 {
				break
			}
		}
		return 1 - sum*math.Exp(-x+a*math.Log(x)-lg)
	}
	const tiny = 1e-300
	b := x + 1 - a
	c := 1 / tiny
	d := 1 / b
	h := d
	for i := 1; i < 1000; i++ {
		an := -float64(i) * (float64(i) - a)
		b += 2
		d = an*d + b
		if math.Abs(d) < tiny {
			d = tiny
		}
		c = b + an/c
		if math.Abs(c) < tiny {
			c = tiny
		}
		d = 1 / d
		del := d * c
		h *= del
		if math.Abs(del-1) < 1e-15 {
			break
		}
	}
	return math.Exp(-x+a*math.Log(x)-lg) * h
}

// tCDF is Student's t cumulative distribution.
func tCDF(t, df float64) float64 {
	x := df / (df + t*t)
	tail := 0.5 * betaInc(x, df/2, 0.5)
	if t >= 0 {
		return 1 - tail
	}
	return tail
}

func tPDF(t, df float64) float64 {
	l1, _ := math.Lgamma((df + 1) / 2)
	l2, _ := math.Lgamma(df / 2)
	return math.Exp(l1-l2) / math.Sqrt(df*math.Pi) * math.Pow(1+t*t/df, -(df+1)/2)
}

func fCDF(f, d1, d2 float64) float64 {
	if f <= 0 {
		return 0
	}
	return betaInc(d1*f/(d1*f+d2), d1/2, d2/2)
}

func fnTDist(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1)
	if e != value.ErrNone {
		return value.Error(e)
	}
	df := math.Trunc(v[1])
	if df < 1 {
		return value.Error(value.ErrNum)
	}
	if optBool(args, 2, true) {
		return value.Number(tCDF(v[0], df))
	}
	return value.Number(tPDF(v[0], df))
}

func fnTDistTails(tails int) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 2 {
			return value.Error(value.ErrValue)
		}
		v, e := nums(args, 0, 1)
		if e != value.ErrNone {
			return value.Error(e)
		}
		df := math.Trunc(v[1])
		if df < 1 || (tails == 2 && v[0] < 0) {
			return value.Error(value.ErrNum)
		}
		rt := 1 - tCDF(v[0], df)
		if tails == 2 {
			return value.Number(2 * rt)
		}
		return value.Number(rt)
	}
}

func fnTDistLegacy(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	df, tails := math.Trunc(v[1]), math.Trunc(v[2])
	if v[0] < 0 || df < 1 || (tails != 1 && tails != 2) {
		return value.Error(value.ErrNum)
	}
	return value.Number(tails * (1 - tCDF(v[0], df)))
}

// tQuantile inverts tCDF by bisection.
func tQuantile(p, df float64) float64 {
	lo, hi := -1e3, 1e3
	for range 200 {
		mid := (lo + hi) / 2
		if tCDF(mid, df) < p {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

func fnTInv(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1)
	if e != value.ErrNone {
		return value.Error(e)
	}
	if v[0] <= 0 || v[0] >= 1 || v[1] < 1 {
		return value.Error(value.ErrNum)
	}
	return value.Number(tQuantile(v[0], math.Trunc(v[1])))
}

func fnTInv2T(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1)
	if e != value.ErrNone {
		return value.Error(e)
	}
	if v[0] <= 0 || v[0] > 1 || v[1] < 1 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Abs(tQuantile(v[0]/2, math.Trunc(v[1]))))
}

// rangeNumbers returns the numbers of a range argument in order (non-numbers dropped).
func rangeNumbers(a Arg) []float64 {
	var out []float64
	a.EachValue(func(v value.Value) bool {
		if v.Kind == value.KindNumber {
			out = append(out, v.Num)
		}
		return true
	})
	return out
}

// fnTTest is T.TEST(array1, array2, tails, type): 1 paired, 2 equal variance, 3 unequal variance.
func fnTTest(_ Context, args []Arg) value.Value {
	if len(args) != 4 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 2, 3)
	if e != value.ErrNone {
		return value.Error(e)
	}
	tails, typ := math.Trunc(v[0]), math.Trunc(v[1])
	if (tails != 1 && tails != 2) || typ < 1 || typ > 3 {
		return value.Error(value.ErrNum)
	}
	var t, df float64
	if typ == 1 {
		if !args[0].IsRange || !args[1].IsRange || len(args[0].Matrix.Data) != len(args[1].Matrix.Data) {
			return value.Error(value.ErrNA)
		}
		var d []float64
		for i, a := range args[0].Matrix.Data {
			b := args[1].Matrix.Data[i]
			if a.Kind == value.KindNumber && b.Kind == value.KindNumber {
				d = append(d, a.Num-b.Num)
			}
		}
		if len(d) < 2 {
			return value.Error(value.ErrDiv0)
		}
		m, sd := meanSD(d, true)
		if sd == 0 {
			return value.Error(value.ErrDiv0)
		}
		t, df = m/(sd/math.Sqrt(float64(len(d)))), float64(len(d)-1)
	} else {
		x, y := rangeNumbers(args[0]), rangeNumbers(args[1])
		if len(x) < 2 || len(y) < 2 {
			return value.Error(value.ErrDiv0)
		}
		mx, sx := meanSD(x, true)
		my, sy := meanSD(y, true)
		nx, ny := float64(len(x)), float64(len(y))
		if typ == 2 {
			sp := ((nx-1)*sx*sx + (ny-1)*sy*sy) / (nx + ny - 2)
			t, df = (mx-my)/math.Sqrt(sp*(1/nx+1/ny)), nx+ny-2
		} else {
			vx, vy := sx*sx/nx, sy*sy/ny
			t = (mx - my) / math.Sqrt(vx+vy)
			df = (vx + vy) * (vx + vy) / (vx*vx/(nx-1) + vy*vy/(ny-1))
		}
	}
	p := 1 - tCDF(math.Abs(t), df)
	return value.Number(p * tails)
}

func fnFTest(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	x, y := rangeNumbers(args[0]), rangeNumbers(args[1])
	if len(x) < 2 || len(y) < 2 {
		return value.Error(value.ErrDiv0)
	}
	_, sx := meanSD(x, true)
	_, sy := meanSD(y, true)
	if sx == 0 || sy == 0 {
		return value.Error(value.ErrDiv0)
	}
	f := sx * sx / (sy * sy)
	d1, d2 := float64(len(x)-1), float64(len(y)-1)
	p := fCDF(f, d1, d2)
	return value.Number(2 * math.Min(p, 1-p))
}

func fnChisqDistRT(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1)
	if e != value.ErrNone {
		return value.Error(e)
	}
	df := math.Trunc(v[1])
	if v[0] < 0 || df < 1 {
		return value.Error(value.ErrNum)
	}
	return value.Number(gammaIncQ(df/2, v[0]/2))
}

func fnChisqTest(_ Context, args []Arg) value.Value {
	if len(args) != 2 || !args[0].IsRange || !args[1].IsRange {
		return value.Error(value.ErrValue)
	}
	a, b := args[0].Matrix, args[1].Matrix
	if a.Rows != b.Rows || a.Cols != b.Cols {
		return value.Error(value.ErrNA)
	}
	chi := 0.0
	for i := range a.Data {
		if a.Data[i].Kind != value.KindNumber || b.Data[i].Kind != value.KindNumber {
			continue
		}
		if b.Data[i].Num == 0 {
			return value.Error(value.ErrDiv0)
		}
		d := a.Data[i].Num - b.Data[i].Num
		chi += d * d / b.Data[i].Num
	}
	var df float64
	switch {
	case a.Rows > 1 && a.Cols > 1:
		df = float64((a.Rows - 1) * (a.Cols - 1))
	case a.Rows*a.Cols > 1:
		df = float64(a.Rows*a.Cols - 1)
	default:
		return value.Error(value.ErrNA)
	}
	return value.Number(gammaIncQ(df/2, chi/2))
}

func fnConfidenceNorm(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	alpha, sd, n := v[0], v[1], math.Trunc(v[2])
	if alpha <= 0 || alpha >= 1 || sd <= 0 || n < 1 {
		return value.Error(value.ErrNum)
	}
	return value.Number(invNormCDF(1-alpha/2) * sd / math.Sqrt(n))
}

func fnConfidenceT(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	alpha, sd, n := v[0], v[1], math.Trunc(v[2])
	if alpha <= 0 || alpha >= 1 || sd <= 0 || n < 2 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Abs(tQuantile(alpha/2, n-1)) * sd / math.Sqrt(n))
}

func fnBinomDist(_ Context, args []Arg) value.Value {
	if len(args) != 4 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	k, n, p := math.Trunc(v[0]), math.Trunc(v[1]), v[2]
	if k < 0 || k > n || p < 0 || p > 1 {
		return value.Error(value.ErrNum)
	}
	pmf := func(i float64) float64 {
		lc, _ := math.Lgamma(n + 1)
		la, _ := math.Lgamma(i + 1)
		lb, _ := math.Lgamma(n - i + 1)
		return math.Exp(lc-la-lb) * math.Pow(p, i) * math.Pow(1-p, n-i)
	}
	if !optBool(args, 3, false) {
		return value.Number(pmf(k))
	}
	s := 0.0
	for i := 0.0; i <= k; i++ {
		s += pmf(i)
	}
	return value.Number(math.Min(s, 1))
}

func fnProb(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 4 {
		return value.Error(value.ErrValue)
	}
	if !args[0].IsRange || !args[1].IsRange || len(args[0].Matrix.Data) != len(args[1].Matrix.Data) {
		return value.Error(value.ErrNA)
	}
	lo, e := num(args[2])
	if e != value.ErrNone {
		return value.Error(e)
	}
	hi, e := optNum(args, 3, lo)
	if e != value.ErrNone {
		return value.Error(e)
	}
	total, s := 0.0, 0.0
	for i, xv := range args[0].Matrix.Data {
		pv := args[1].Matrix.Data[i]
		if pv.Kind != value.KindNumber {
			continue
		}
		if pv.Num < 0 || pv.Num > 1 {
			return value.Error(value.ErrNum)
		}
		total += pv.Num
		if xv.Kind == value.KindNumber && xv.Num >= lo && xv.Num <= hi {
			s += pv.Num
		}
	}
	if math.Abs(total-1) > 1e-6 {
		return value.Error(value.ErrNum)
	}
	return value.Number(s)
}

// fnModeMult returns every most frequent value (in first-seen order) as a vertical array.
func fnModeMult(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	xs, e := collectNumbers(args)
	if e != value.ErrNone {
		return Matrix{}, e
	}
	count := map[float64]int{}
	var order []float64
	best := 0
	for _, x := range xs {
		if count[x] == 0 {
			order = append(order, x)
		}
		count[x]++
		best = max(best, count[x])
	}
	if best < 2 {
		return Matrix{}, value.ErrNA
	}
	var out []value.Value
	for _, x := range order {
		if count[x] == best {
			out = append(out, value.Number(x))
		}
	}
	return Matrix{Rows: len(out), Cols: 1, Data: out}, value.ErrNone
}

// --- regression ---

// regressionInput returns y and the x columns (one per regressor) of LINEST/LOGEST/GROWTH.
func regressionInput(args []Arg, logY bool) (y []float64, xcols [][]float64, errCode value.ErrorCode) {
	if len(args) < 1 {
		return nil, nil, value.ErrValue
	}
	y = rangeNumbers(args[0])
	if len(y) == 0 {
		return nil, nil, value.ErrValue
	}
	if logY {
		for i, v := range y {
			if v <= 0 {
				return nil, nil, value.ErrNum
			}
			y[i] = math.Log(v)
		}
	}
	if len(args) < 2 || args[1].Omitted {
		x := make([]float64, len(y))
		for i := range x {
			x[i] = float64(i + 1)
		}
		return y, [][]float64{x}, value.ErrNone
	}
	m := args[1].Matrix
	if !args[1].IsRange {
		return nil, nil, value.ErrValue
	}
	switch {
	case m.Rows*m.Cols == len(y):
		x := make([]float64, 0, len(y))
		for _, v := range m.Data {
			if v.Kind != value.KindNumber {
				return nil, nil, value.ErrValue
			}
			x = append(x, v.Num)
		}
		return y, [][]float64{x}, value.ErrNone
	case m.Rows == len(y):
		for c := range m.Cols {
			col := make([]float64, m.Rows)
			for r := range m.Rows {
				v := m.At(r, c)
				if v.Kind != value.KindNumber {
					return nil, nil, value.ErrValue
				}
				col[r] = v.Num
			}
			xcols = append(xcols, col)
		}
		return y, xcols, value.ErrNone
	case m.Cols == len(y):
		for r := range m.Rows {
			row := make([]float64, m.Cols)
			for c := range m.Cols {
				v := m.At(r, c)
				if v.Kind != value.KindNumber {
					return nil, nil, value.ErrValue
				}
				row[c] = v.Num
			}
			xcols = append(xcols, row)
		}
		return y, xcols, value.ErrNone
	}
	return nil, nil, value.ErrRef
}

// olsFit solves least squares y ≈ b + Σ m_j x_j (or without b when constant is false).
// It returns coefficients [m_1..m_k, b] (b = 0 without a constant).
func olsFit(y []float64, xcols [][]float64, constant bool) (coef []float64, ok bool) {
	coef, _, ok = olsFitCov(y, xcols, constant)
	return coef, ok
}

// olsFitCov solves least squares y ≈ b + Σ m_j x_j (or without b when constant is false)
// using Gauss-Jordan elimination on [XᵀX | Xᵀy | I], returning coefficients [m_1..m_k, b]
// and the diagonal of (XᵀX)⁻¹ [d_1..d_k, d_b] (with d_b = NaN when constant is false).
func olsFitCov(y []float64, xcols [][]float64, constant bool) (coef, invDiag []float64, ok bool) {
	k := len(xcols)
	p := k
	if constant {
		p++
	}
	n := len(y)
	if n < p {
		return nil, nil, false
	}
	row := func(i int) []float64 {
		r := make([]float64, p)
		for j := range k {
			r[j] = xcols[j][i]
		}
		if constant {
			r[k] = 1
		}
		return r
	}
	// Augmented normal equations [XᵀX | Xᵀy | I_p], solved by Gauss-Jordan with partial pivoting.
	cols := 2*p + 1
	a := make([][]float64, p)
	for i := range a {
		a[i] = make([]float64, cols)
		a[i][p+1+i] = 1
	}
	for i := range n {
		r := row(i)
		for u := range p {
			for v := range p {
				a[u][v] += r[u] * r[v]
			}
			a[u][p] += r[u] * y[i]
		}
	}
	for col := range p {
		piv := col
		for r := col + 1; r < p; r++ {
			if math.Abs(a[r][col]) > math.Abs(a[piv][col]) {
				piv = r
			}
		}
		if math.Abs(a[piv][col]) < 1e-12 {
			return nil, nil, false
		}
		a[col], a[piv] = a[piv], a[col]
		pv := a[col][col]
		for c := col; c < cols; c++ {
			a[col][c] /= pv
		}
		for r := range p {
			if r == col {
				continue
			}
			f := a[r][col]
			if f == 0 {
				continue
			}
			for c := col; c < cols; c++ {
				a[r][c] -= f * a[col][c]
			}
		}
	}
	coef = make([]float64, k+1)
	invDiag = make([]float64, k+1)
	for j := range k {
		coef[j] = a[j][p]
		invDiag[j] = a[j][p+1+j]
	}
	if constant {
		coef[k] = a[k][p]
		invDiag[k] = a[k][p+1+k]
	} else {
		invDiag[k] = math.NaN()
	}
	return coef, invDiag, true
}

// fnLinest returns LINEST / LOGEST: one row {m_k … m_1, b} (Excel lists slopes right-to-left);
// with stats=TRUE five rows: coefficients, their standard errors, r²/se(y), F/df, ssreg/ssresid.
func fnLinest(logY bool) ArrayFn {
	return func(_ Context, args []Arg) (Matrix, value.ErrorCode) {
		if len(args) > 4 {
			return Matrix{}, value.ErrValue
		}
		y, xcols, e := regressionInput(args, logY)
		if e != value.ErrNone {
			return Matrix{}, e
		}
		constant := optBool(args, 2, true)
		stats := optBool(args, 3, false)
		coef, invDiag, ok := olsFitCov(y, xcols, constant)
		if !ok {
			return Matrix{}, value.ErrNum
		}
		k := len(xcols)
		first := make([]value.Value, 0, k+1)
		for j := k - 1; j >= 0; j-- {
			c := coef[j]
			if logY {
				c = math.Exp(c)
			}
			first = append(first, value.Number(c))
		}
		b := coef[k]
		if logY {
			b = math.Exp(b)
		}
		first = append(first, value.Number(b))
		if !stats {
			return Matrix{Rows: 1, Cols: k + 1, Data: first}, value.ErrNone
		}
		n := float64(len(y))
		mean := 0.0
		for _, v := range y {
			mean += v
		}
		mean /= n
		ssres, sstot := 0.0, 0.0
		for i, v := range y {
			fit := coef[k]
			for j := range k {
				fit += coef[j] * xcols[j][i]
			}
			ssres += (v - fit) * (v - fit)
			if constant {
				sstot += (v - mean) * (v - mean)
			} else {
				sstot += v * v
			}
		}
		df := n - float64(k)
		if constant {
			df--
		}
		r2 := 0.0
		if sstot > 0 {
			r2 = 1 - ssres/sstot
		}
		sey := math.NaN()
		if df > 0 {
			sey = math.Sqrt(ssres / df)
		}
		f := math.NaN()
		if df > 0 && ssres > 0 {
			f = ((sstot - ssres) / float64(k)) / (ssres / df)
		}
		// Standard errors from the exact diagonal of (XᵀX)⁻¹ for any number of regressors k >= 1.
		na := value.Error(value.ErrNA)
		numOrNA := func(x float64) value.Value {
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return na
			}
			return value.Number(x)
		}
		seRow := make([]value.Value, k+1)
		for i := range seRow {
			seRow[i] = na
		}
		if df > 0 && !math.IsNaN(sey) {
			for j := k - 1; j >= 0; j-- {
				if invDiag[j] >= 0 {
					seRow[k-1-j] = numOrNA(sey * math.Sqrt(invDiag[j]))
				}
			}
			if constant && invDiag[k] >= 0 {
				seRow[k] = numOrNA(sey * math.Sqrt(invDiag[k]))
			}
		}
		pad := func(vals ...value.Value) []value.Value {
			out := append([]value.Value(nil), vals...)
			for len(out) < k+1 {
				out = append(out, na)
			}
			return out
		}
		data := append([]value.Value{}, first...)
		data = append(data, seRow...)
		data = append(data, pad(numOrNA(r2), numOrNA(sey))...)
		data = append(data, pad(numOrNA(f), value.Number(df))...)
		data = append(data, pad(value.Number(sstot-ssres), value.Number(ssres))...)
		return Matrix{Rows: 5, Cols: k + 1, Data: data}, value.ErrNone
	}
}

// fnGrowth predicts exponential growth: GROWTH(known_y, [known_x], [new_x], [const]).
func fnGrowth(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 1 || len(args) > 4 {
		return Matrix{}, value.ErrValue
	}
	y, xcols, e := regressionInput(args[:min(len(args), 2)], true)
	if e != value.ErrNone {
		return Matrix{}, e
	}
	if len(xcols) != 1 {
		return Matrix{}, value.ErrRef
	}
	coef, ok := olsFit(y, xcols, optBool(args, 3, true))
	if !ok {
		return Matrix{}, value.ErrNum
	}
	var newX []float64
	rows, cols := len(xcols[0]), 1
	if len(args) >= 3 && !args[2].Omitted {
		newX = rangeNumbers(args[2])
		if args[2].IsRange {
			rows, cols = args[2].Matrix.Rows, args[2].Matrix.Cols
		} else {
			rows, cols = 1, 1
		}
	} else {
		newX = xcols[0]
		if len(args) >= 2 && args[1].IsRange {
			rows, cols = args[1].Matrix.Rows, args[1].Matrix.Cols
		}
	}
	if len(newX) != rows*cols {
		return Matrix{}, value.ErrValue
	}
	out := make([]value.Value, len(newX))
	for i, x := range newX {
		out[i] = value.Number(math.Exp(coef[1] + coef[0]*x))
	}
	return Matrix{Rows: rows, Cols: cols, Data: out}, value.ErrNone
}
