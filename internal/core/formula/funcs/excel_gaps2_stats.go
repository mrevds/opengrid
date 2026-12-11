package funcs

import (
	"math"
	"slices"
	"sort"

	"opengrid/internal/core/value"
)

// registerExcelGaps2Stats registers Wave 2.2 statistical functions.
func registerExcelGaps2Stats(r *Registry) {
	// Text/boolean-aware aggregates
	r.Register("AVERAGEA", fnAverageA)
	r.Register("MAXA", fnMaxA)
	r.Register("MINA", fnMinA)

	// Percentile rank & regression error
	r.Register("PERCENTRANK", fnPercentRank(true))
	r.Register("PERCENTRANK.INC", fnPercentRank(true))
	r.Register("PERCENTRANK.EXC", fnPercentRank(false))
	r.Register("STEYX", fnSTEYX)

	// Hypothesis tests
	r.Register("Z.TEST", fnZTest)
	r.Register("ZTEST", fnZTest)

	// F distribution
	r.Register("F.DIST", fnFDist)
	r.Register("F.DIST.RT", fnFDistRT)
	r.Register("FDIST", fnFDistRT)
	r.Register("F.INV", fnFInv)
	r.Register("F.INV.RT", fnFInvRT)
	r.Register("FINV", fnFInvRT)

	// Chi-square distribution (CHISQ.DIST.RT and CHIDIST are already in excel_gaps.go)
	r.Register("CHISQ.DIST", fnChisqDist)
	r.Register("CHISQ.INV", fnChisqInv)
	r.Register("CHISQ.INV.RT", fnChisqInvRT)
	r.Register("CHIINV", fnChisqInvRT)

	// Poisson & Exponential
	r.Register("POISSON.DIST", fnPoissonDist)
	r.Register("POISSON", fnPoissonDist)
	r.Register("EXPON.DIST", fnExponDist)
	r.Register("EXPONDIST", fnExponDist)

	// Gamma family
	r.Register("GAMMA", fnGamma)
	r.Register("GAMMALN", fnGammaLn)
	r.Register("GAMMALN.PRECISE", fnGammaLn)
	r.Register("GAMMA.DIST", fnGammaDist)
	r.Register("GAMMADIST", fnGammaDist)
	r.Register("GAMMA.INV", fnGammaInv)
	r.Register("GAMMAINV", fnGammaInv)

	// Beta family
	r.Register("BETA.DIST", fnBetaDist)
	r.Register("BETADIST", fnBetaDistLegacy)
	r.Register("BETA.INV", fnBetaInv)
	r.Register("BETAINV", fnBetaInv)

	// Weibull & Lognormal
	r.Register("WEIBULL.DIST", fnWeibullDist)
	r.Register("WEIBULL", fnWeibullDist)
	r.Register("LOGNORM.DIST", fnLogNormDist)
	r.Register("LOGNORMDIST", fnLogNormDistLegacy)
	r.Register("LOGNORM.INV", fnLogNormInv)
	r.Register("LOGINV", fnLogNormInv)

	// Discrete distributions & inverse binomial
	r.Register("HYPGEOM.DIST", fnHypGeomDist)
	r.Register("HYPGEOMDIST", fnHypGeomDistLegacy)
	r.Register("NEGBINOM.DIST", fnNegBinomDist)
	r.Register("NEGBINOMDIST", fnNegBinomDistLegacy)
	r.Register("BINOM.INV", fnBinomInv)
	r.Register("CRITBINOM", fnBinomInv)

	// Exponential Triple Smoothing (ETS AAA) forecasting
	r.Register("FORECAST.ETS", fnForecastETS)
	r.Register("FORECAST.ETS.CONFINT", fnForecastETSConfInt)
	r.Register("FORECAST.ETS.SEASONALITY", fnForecastETSSeasonality)
	r.Register("FORECAST.ETS.STAT", fnForecastETSStat)
}

// --- AVERAGEA / MAXA / MINA ---

// collectValuesA collects numbers for *A functions following Excel rules:
//   - In ranges or single-cell references: empty cells are ignored, numbers keep their value,
//     TRUE = 1, FALSE = 0, text = 0, errors propagate.
//   - For direct scalar arguments: coerced via ToNumber (direct non-numeric text -> #VALUE!).
func collectValuesA(args []Arg) ([]float64, value.ErrorCode) {
	var out []float64
	appendRefVal := func(v value.Value) value.ErrorCode {
		switch v.Kind {
		case value.KindError:
			return v.Err
		case value.KindEmpty:
			return value.ErrNone
		case value.KindNumber:
			out = append(out, v.Num)
		case value.KindBool:
			if v.Bool {
				out = append(out, 1)
			} else {
				out = append(out, 0)
			}
		case value.KindString:
			out = append(out, 0)
		}
		return value.ErrNone
	}
	for _, arg := range args {
		if arg.IsRange {
			for _, v := range arg.Matrix.Data {
				if ec := appendRefVal(v); ec != value.ErrNone {
					return nil, ec
				}
			}
		} else if !arg.Omitted {
			if arg.CellRef != nil {
				if ec := appendRefVal(arg.Scalar); ec != value.ErrNone {
					return nil, ec
				}
				continue
			}
			n, ec := ToNumber(arg.Scalar)
			if ec != value.ErrNone {
				return nil, ec
			}
			out = append(out, n)
		}
	}
	return out, value.ErrNone
}

func fnAverageA(_ Context, args []Arg) value.Value {
	if len(args) == 0 {
		return value.Error(value.ErrValue)
	}
	vals, ec := collectValuesA(args)
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	if len(vals) == 0 {
		return value.Error(value.ErrDiv0)
	}
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	return value.Number(sum / float64(len(vals)))
}

func fnMaxA(_ Context, args []Arg) value.Value {
	if len(args) == 0 {
		return value.Error(value.ErrValue)
	}
	vals, ec := collectValuesA(args)
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	if len(vals) == 0 {
		return value.Number(0)
	}
	m := vals[0]
	for _, v := range vals[1:] {
		if v > m {
			m = v
		}
	}
	return value.Number(m)
}

func fnMinA(_ Context, args []Arg) value.Value {
	if len(args) == 0 {
		return value.Error(value.ErrValue)
	}
	vals, ec := collectValuesA(args)
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	if len(vals) == 0 {
		return value.Number(0)
	}
	m := vals[0]
	for _, v := range vals[1:] {
		if v < m {
			m = v
		}
	}
	return value.Number(m)
}

// --- PERCENTRANK / PERCENTRANK.INC / PERCENTRANK.EXC ---

func fnPercentRank(inclusive bool) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) < 2 || len(args) > 3 {
			return value.Error(value.ErrValue)
		}
		xs, ec := collectNumbers(args[:1])
		if ec != value.ErrNone {
			return value.Error(ec)
		}
		if len(xs) == 0 {
			return value.Error(value.ErrNum)
		}
		x, e1 := num(args[1])
		if e1 != value.ErrNone {
			return value.Error(e1)
		}
		sigF, e2 := optNum(args, 2, 3)
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
		sig := int(math.Trunc(sigF))
		if sig < 1 {
			return value.Error(value.ErrNum)
		}
		slices.Sort(xs)
		n := len(xs)
		if x < xs[0] || x > xs[n-1] {
			return value.Error(value.ErrNA)
		}
		var rank float64
		if n == 1 {
			if inclusive {
				rank = 1.0
			} else {
				rank = 0.5
			}
		} else {
			// Find last index lo with xs[lo] <= x.
			lo := sort.Search(n, func(i int) bool { return xs[i] > x }) - 1
			if xs[lo] == x {
				// Use first index where xs[i] == x (count of elements strictly < x).
				first := sort.Search(n, func(i int) bool { return xs[i] >= x })
				if inclusive {
					rank = float64(first) / float64(n-1)
				} else {
					rank = float64(first+1) / float64(n+1)
				}
			} else {
				hi := lo + 1
				frac := (x - xs[lo]) / (xs[hi] - xs[lo])
				if inclusive {
					rank = (float64(lo) + frac) / float64(n-1)
				} else {
					rank = (float64(lo+1) + frac) / float64(n+1)
				}
			}
		}
		// Excel truncates (does not round) the result to sig decimal places.
		pow := math.Pow(10, float64(sig))
		rank = math.Floor(rank*pow+1e-12) / pow
		return value.Number(rank)
	}
}

// --- STEYX ---

func fnSTEYX(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	ys, xs, ec := collectPairedNumbers(args[0], args[1])
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	n := len(xs)
	if n < 3 {
		return value.Error(value.ErrDiv0)
	}
	var mx, my float64
	for i := range n {
		mx += xs[i]
		my += ys[i]
	}
	mx /= float64(n)
	my /= float64(n)
	var sxx, syy, sxy float64
	for i := range n {
		dx := xs[i] - mx
		dy := ys[i] - my
		sxx += dx * dx
		syy += dy * dy
		sxy += dx * dy
	}
	if sxx == 0 {
		return value.Error(value.ErrDiv0)
	}
	ssres := syy - sxy*sxy/sxx
	if ssres < 0 {
		ssres = 0
	}
	return value.Number(math.Sqrt(ssres / float64(n-2)))
}

// --- Z.TEST / ZTEST ---

func fnZTest(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	xs, ec := collectNumbers(args[:1])
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	if len(xs) == 0 {
		return value.Error(value.ErrNA)
	}
	x0, e1 := num(args[1])
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	var mean, sigma float64
	if len(args) == 3 && !args[2].Omitted {
		s, e2 := num(args[2])
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
		if s == 0 {
			return value.Error(value.ErrDiv0)
		}
		if s < 0 {
			return value.Error(value.ErrNum)
		}
		sigma = s
		for _, v := range xs {
			mean += v
		}
		mean /= float64(len(xs))
	} else {
		if len(xs) < 2 {
			return value.Error(value.ErrDiv0)
		}
		mean, sigma = meanSD(xs, true)
		if sigma == 0 {
			return value.Error(value.ErrDiv0)
		}
	}
	z := (mean - x0) / (sigma / math.Sqrt(float64(len(xs))))
	return value.Number(normCDF(-z))
}

// --- Special mathematical helpers (regularized incomplete gamma P & inverses, inverse beta) ---

// gammaIncP returns the regularized lower incomplete gamma function P(a, x) = 1 - Q(a, x).
// Computes the series directly for x < a+1 to avoid cancellation near 0.
func gammaIncP(a, x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= a+1 {
		return 1 - gammaIncQ(a, x)
	}
	lg, _ := math.Lgamma(a)
	sum, del, ap := 1/a, 1/a, a
	for range 1000 {
		ap++
		del *= x / ap
		sum += del
		if math.Abs(del) < math.Abs(sum)*1e-15 {
			break
		}
	}
	p := sum * math.Exp(-x+a*math.Log(x)-lg)
	if p > 1 {
		return 1
	}
	if p < 0 {
		return 0
	}
	return p
}

// gammaIncPInv solves P(a, x) = p for x >= 0 (a > 0, 0 <= p < 1).
func gammaIncPInv(a, p float64) float64 {
	if p <= 0 {
		return 0
	}
	if p > 0.5 {
		return gammaIncQInv(a, 1-p)
	}
	lg, _ := math.Lgamma(a)
	// Initial guess via Wilson-Hilferty for a >= 1, or small-x power law.
	var x float64
	if a >= 1 {
		z := invNormCDF(p)
		t := 1 - 1/(9*a) + z/(3*math.Sqrt(a))
		if t > 0 {
			x = a * t * t * t
		}
	}
	if x <= 0 {
		// P(a, x) ≈ x^a / Gamma(a+1)
		lga1, _ := math.Lgamma(a + 1)
		x = math.Exp((math.Log(p) + lga1) / a)
	}
	if x <= 0 || math.IsNaN(x) || math.IsInf(x, 0) {
		x = a
	}

	// Bracket [lo, hi] such that P(a, lo) <= p <= P(a, hi).
	lo, hi := 0.0, x
	for gammaIncP(a, hi) < p {
		lo = hi
		hi *= 2
		if hi == 0 {
			hi = 1e-100
		}
		if math.IsInf(hi, 0) {
			break
		}
	}
	if lo == 0 {
		lo = hi
		for lo > 0 && gammaIncP(a, lo) > p {
			hi = lo
			lo *= 0.5
			if lo < 1e-300 {
				lo = 0
				break
			}
		}
	}

	// Safeguarded Newton-Bisection.
	if x <= lo || x >= hi {
		x = 0.5 * (lo + hi)
	}
	for range 200 {
		fx := gammaIncP(a, x) - p
		if fx < 0 {
			lo = x
		} else {
			hi = x
		}
		if math.Abs(hi-lo) <= 1e-14*math.Max(x, 1e-300) || math.Abs(fx) <= 1e-15*p {
			break
		}
		var next float64
		if x > 0 {
			pdf := math.Exp(-x + (a-1)*math.Log(x) - lg)
			if pdf > 0 && !math.IsInf(pdf, 0) {
				next = x - fx/pdf
			}
		}
		if next <= lo || next >= hi || math.IsNaN(next) {
			next = 0.5 * (lo + hi)
		}
		x = next
	}
	return x
}

// gammaIncQInv solves Q(a, x) = q for x >= 0 (a > 0, 0 < q <= 1).
func gammaIncQInv(a, q float64) float64 {
	if q >= 1 {
		return 0
	}
	if q > 0.5 {
		return gammaIncPInv(a, 1-q)
	}
	lg, _ := math.Lgamma(a)
	var x float64
	z := -invNormCDF(q)
	if a >= 1 {
		t := 1 - 1/(9*a) + z/(3*math.Sqrt(a))
		if t > 0 {
			x = a * t * t * t
		}
	}
	if x <= 0 || math.IsNaN(x) || math.IsInf(x, 0) {
		x = math.Max(a, -math.Log(q))
	}

	// Bracket [lo, hi] such that Q(a, lo) >= q >= Q(a, hi).
	lo, hi := 0.0, x
	for gammaIncQ(a, hi) > q {
		lo = hi
		hi *= 2
		if math.IsInf(hi, 0) {
			break
		}
	}
	if lo == 0 {
		lo = hi
		for lo > 0 && gammaIncQ(a, lo) < q {
			hi = lo
			lo *= 0.5
			if lo < 1e-300 {
				lo = 0
				break
			}
		}
	}

	if x <= lo || x >= hi {
		x = 0.5 * (lo + hi)
	}
	for range 200 {
		fx := gammaIncQ(a, x) - q // decreasing in x
		if fx > 0 {
			lo = x
		} else {
			hi = x
		}
		if math.Abs(hi-lo) <= 1e-14*math.Max(x, 1e-300) || math.Abs(fx) <= 1e-15*q {
			break
		}
		var next float64
		if x > 0 {
			pdf := math.Exp(-x + (a-1)*math.Log(x) - lg)
			if pdf > 0 && !math.IsInf(pdf, 0) {
				next = x + fx/pdf // dQ/dx = -pdf
			}
		}
		if next <= lo || next >= hi || math.IsNaN(next) {
			next = 0.5 * (lo + hi)
		}
		x = next
	}
	return x
}

// betaIncInv solves I_x(a, b) = p for x in [0, 1] (a > 0, b > 0, 0 <= p <= 1).
func betaIncInv(p, a, b float64) float64 {
	if p <= 0 {
		return 0
	}
	if p >= 1 {
		return 1
	}
	if p > 0.5 {
		return 1 - betaIncInv(1-p, b, a)
	}
	lab, _ := math.Lgamma(a + b)
	la, _ := math.Lgamma(a)
	lb, _ := math.Lgamma(b)
	lbeta := la + lb - lab

	// Initial guess.
	var x float64
	if a >= 1 && b >= 1 {
		// Normal approximation on logit scale (Abramowitz & Stegun 26.5.22).
		pp := p
		t := math.Sqrt(-2 * math.Log(pp))
		y := t - (2.30753+0.27061*t)/(1+(0.99229+0.04481*t)*t)
		al := (y*y - 3) / 6
		h := 2 / (1/(2*a-1) + 1/(2*b-1))
		w := y*math.Sqrt(h+al)/h - (1/(2*b-1)-1/(2*a-1))*(al+5.0/6.0-2/(3*h))
		x = a / (a + b*math.Exp(2*w))
	} else {
		lna := math.Log(a / (a + b))
		lnb := math.Log(b / (a + b))
		t := math.Exp(a*lna) / a
		u := math.Exp(b*lnb) / b
		w := t + u
		if p < t/w {
			x = math.Pow(a*w*p, 1/a)
		} else {
			x = 1 - math.Pow(b*w*(1-p), 1/b)
		}
	}
	if x <= 0 || x >= 1 || math.IsNaN(x) {
		x = a / (a + b)
	}

	lo, hi := 0.0, 1.0
	for range 200 {
		fx := betaInc(x, a, b) - p
		if fx < 0 {
			lo = x
		} else {
			hi = x
		}
		if math.Abs(hi-lo) <= 1e-14*math.Max(x, 1e-300) || math.Abs(fx) <= 1e-15*p {
			break
		}
		var next float64
		if x > 0 && x < 1 {
			pdf := math.Exp((a-1)*math.Log(x) + (b-1)*math.Log(1-x) - lbeta)
			if pdf > 0 && !math.IsInf(pdf, 0) {
				next = x - fx/pdf
			}
		}
		if next <= lo || next >= hi || math.IsNaN(next) {
			if lo == 0 && hi < 1e-6 {
				next = math.Sqrt(hi * 1e-300)
				if next <= lo || next >= hi {
					next = 0.5 * (lo + hi)
				}
			} else {
				next = 0.5 * (lo + hi)
			}
		}
		x = next
	}
	return x
}

func logChoose(n, k float64) float64 {
	ln, _ := math.Lgamma(n + 1)
	lk, _ := math.Lgamma(k + 1)
	lnk, _ := math.Lgamma(n - k + 1)
	return ln - lk - lnk
}

// --- F distribution ---

func fPDF(x, d1, d2 float64) (float64, value.ErrorCode) {
	if x == 0 {
		switch {
		case d1 < 2:
			return 0, value.ErrDiv0
		case d1 == 2:
			return 1, value.ErrNone
		default:
			return 0, value.ErrNone
		}
	}
	l12, _ := math.Lgamma((d1 + d2) / 2)
	l1, _ := math.Lgamma(d1 / 2)
	l2, _ := math.Lgamma(d2 / 2)
	lp := l12 - l1 - l2 + (d1/2)*math.Log(d1/d2) + (d1/2-1)*math.Log(x) - ((d1+d2)/2)*math.Log(1+d1*x/d2)
	return math.Exp(lp), value.ErrNone
}

func fnFDist(_ Context, args []Arg) value.Value {
	if len(args) != 4 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	cum, ec := ToBool(args[3].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	x, d1, d2 := v[0], math.Trunc(v[1]), math.Trunc(v[2])
	if x < 0 || d1 < 1 || d2 < 1 {
		return value.Error(value.ErrNum)
	}
	if cum {
		return value.Number(fCDF(x, d1, d2))
	}
	p, errCode := fPDF(x, d1, d2)
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	return value.Number(p)
}

func fnFDistRT(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	x, d1, d2 := v[0], math.Trunc(v[1]), math.Trunc(v[2])
	if x < 0 || d1 < 1 || d2 < 1 {
		return value.Error(value.ErrNum)
	}
	if x == 0 {
		return value.Number(1)
	}
	return value.Number(betaInc(d2/(d1*x+d2), d2/2, d1/2))
}

func fnFInv(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	p, d1, d2 := v[0], math.Trunc(v[1]), math.Trunc(v[2])
	if p < 0 || p >= 1 || d1 < 1 || d2 < 1 {
		return value.Error(value.ErrNum)
	}
	if p == 0 {
		return value.Number(0)
	}
	u := betaIncInv(p, d1/2, d2/2)
	if u >= 1 {
		return value.Error(value.ErrNum)
	}
	return value.Number((d2 / d1) * u / (1 - u))
}

func fnFInvRT(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	p, d1, d2 := v[0], math.Trunc(v[1]), math.Trunc(v[2])
	if p <= 0 || p > 1 || d1 < 1 || d2 < 1 {
		return value.Error(value.ErrNum)
	}
	if p == 1 {
		return value.Number(0)
	}
	u := betaIncInv(p, d2/2, d1/2)
	if u <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number((d2 / d1) * (1 - u) / u)
}

// --- Chi-square distribution ---

func fnChisqDist(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1)
	if e != value.ErrNone {
		return value.Error(e)
	}
	cum, ec := ToBool(args[2].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	x, df := v[0], math.Trunc(v[1])
	if x < 0 || df < 1 {
		return value.Error(value.ErrNum)
	}
	if cum {
		return value.Number(gammaIncP(df/2, x/2))
	}
	if x == 0 {
		switch df {
		case 1:
			return value.Error(value.ErrNum)
		case 2:
			return value.Number(0.5)
		default:
			return value.Number(0)
		}
	}
	k := df / 2
	lg, _ := math.Lgamma(k)
	return value.Number(math.Exp((k-1)*math.Log(x) - x/2 - k*math.Ln2 - lg))
}

func fnChisqInv(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1)
	if e != value.ErrNone {
		return value.Error(e)
	}
	p, df := v[0], math.Trunc(v[1])
	if p < 0 || p >= 1 || df < 1 {
		return value.Error(value.ErrNum)
	}
	if p == 0 {
		return value.Number(0)
	}
	return value.Number(2 * gammaIncPInv(df/2, p))
}

func fnChisqInvRT(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1)
	if e != value.ErrNone {
		return value.Error(e)
	}
	p, df := v[0], math.Trunc(v[1])
	if p <= 0 || p > 1 || df < 1 {
		return value.Error(value.ErrNum)
	}
	if p == 1 {
		return value.Number(0)
	}
	return value.Number(2 * gammaIncQInv(df/2, p))
}

// --- Poisson & Exponential ---

func fnPoissonDist(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1)
	if e != value.ErrNone {
		return value.Error(e)
	}
	cum, ec := ToBool(args[2].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	x, mean := math.Trunc(v[0]), v[1]
	if x < 0 || mean < 0 {
		return value.Error(value.ErrNum)
	}
	if mean == 0 {
		if cum || x == 0 {
			return value.Number(1)
		}
		return value.Number(0)
	}
	if cum {
		// P(X <= x) = Q(x + 1, mean)
		return value.Number(gammaIncQ(x+1, mean))
	}
	lg, _ := math.Lgamma(x + 1)
	return value.Number(math.Exp(x*math.Log(mean) - mean - lg))
}

func fnExponDist(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1)
	if e != value.ErrNone {
		return value.Error(e)
	}
	cum, ec := ToBool(args[2].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	x, lambda := v[0], v[1]
	if x < 0 || lambda <= 0 {
		return value.Error(value.ErrNum)
	}
	if cum {
		return value.Number(-math.Expm1(-lambda * x))
	}
	return value.Number(lambda * math.Exp(-lambda*x))
}

// --- Gamma family ---

func fnGamma(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	x, e := num(args[0])
	if e != value.ErrNone {
		return value.Error(e)
	}
	if x <= 0 && x == math.Trunc(x) {
		return value.Error(value.ErrNum)
	}
	res := math.Gamma(x)
	if math.IsNaN(res) || math.IsInf(res, 0) {
		return value.Error(value.ErrNum)
	}
	return value.Number(res)
}

func fnGammaLn(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	x, e := num(args[0])
	if e != value.ErrNone {
		return value.Error(e)
	}
	if x <= 0 {
		return value.Error(value.ErrNum)
	}
	res, _ := math.Lgamma(x)
	if math.IsNaN(res) || math.IsInf(res, 0) {
		return value.Error(value.ErrNum)
	}
	return value.Number(res)
}

func fnGammaDist(_ Context, args []Arg) value.Value {
	if len(args) != 4 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	cum, ec := ToBool(args[3].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	x, alpha, beta := v[0], v[1], v[2]
	if x < 0 || alpha <= 0 || beta <= 0 {
		return value.Error(value.ErrNum)
	}
	if cum {
		return value.Number(gammaIncP(alpha, x/beta))
	}
	if x == 0 {
		switch {
		case alpha < 1:
			return value.Error(value.ErrNum)
		case alpha == 1:
			return value.Number(1 / beta)
		default:
			return value.Number(0)
		}
	}
	lg, _ := math.Lgamma(alpha)
	return value.Number(math.Exp((alpha-1)*math.Log(x) - x/beta - alpha*math.Log(beta) - lg))
}

func fnGammaInv(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	p, alpha, beta := v[0], v[1], v[2]
	if p < 0 || p >= 1 || alpha <= 0 || beta <= 0 {
		return value.Error(value.ErrNum)
	}
	if p == 0 {
		return value.Number(0)
	}
	return value.Number(beta * gammaIncPInv(alpha, p))
}

// --- Beta family ---

func fnBetaDist(_ Context, args []Arg) value.Value {
	if len(args) < 4 || len(args) > 6 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	cum, ec := ToBool(args[3].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	aBound, e4 := optNum(args, 4, 0)
	if e4 != value.ErrNone {
		return value.Error(e4)
	}
	bBound, e5 := optNum(args, 5, 1)
	if e5 != value.ErrNone {
		return value.Error(e5)
	}
	x, alpha, beta := v[0], v[1], v[2]
	if alpha <= 0 || beta <= 0 || aBound >= bBound || x < aBound || x > bBound {
		return value.Error(value.ErrNum)
	}
	span := bBound - aBound
	u := (x - aBound) / span
	if cum {
		return value.Number(betaInc(u, alpha, beta))
	}
	if u == 0 {
		switch {
		case alpha < 1:
			return value.Error(value.ErrNum)
		case alpha == 1:
			return value.Number(beta / span)
		default:
			return value.Number(0)
		}
	}
	if u == 1 {
		switch {
		case beta < 1:
			return value.Error(value.ErrNum)
		case beta == 1:
			return value.Number(alpha / span)
		default:
			return value.Number(0)
		}
	}
	lab, _ := math.Lgamma(alpha + beta)
	la, _ := math.Lgamma(alpha)
	lb, _ := math.Lgamma(beta)
	return value.Number(math.Exp(lab-la-lb+(alpha-1)*math.Log(u)+(beta-1)*math.Log(1-u)) / span)
}

func fnBetaDistLegacy(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 5 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	aBound, e3 := optNum(args, 3, 0)
	if e3 != value.ErrNone {
		return value.Error(e3)
	}
	bBound, e4 := optNum(args, 4, 1)
	if e4 != value.ErrNone {
		return value.Error(e4)
	}
	x, alpha, beta := v[0], v[1], v[2]
	if alpha <= 0 || beta <= 0 || aBound >= bBound || x < aBound || x > bBound {
		return value.Error(value.ErrNum)
	}
	return value.Number(betaInc((x-aBound)/(bBound-aBound), alpha, beta))
}

func fnBetaInv(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 5 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	aBound, e3 := optNum(args, 3, 0)
	if e3 != value.ErrNone {
		return value.Error(e3)
	}
	bBound, e4 := optNum(args, 4, 1)
	if e4 != value.ErrNone {
		return value.Error(e4)
	}
	p, alpha, beta := v[0], v[1], v[2]
	if p <= 0 || p > 1 || alpha <= 0 || beta <= 0 || aBound >= bBound {
		return value.Error(value.ErrNum)
	}
	if p == 1 {
		return value.Number(bBound)
	}
	return value.Number(aBound + (bBound-aBound)*betaIncInv(p, alpha, beta))
}

// --- Weibull & Lognormal ---

func fnWeibullDist(_ Context, args []Arg) value.Value {
	if len(args) != 4 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	cum, ec := ToBool(args[3].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	x, alpha, beta := v[0], v[1], v[2]
	if x < 0 || alpha <= 0 || beta <= 0 {
		return value.Error(value.ErrNum)
	}
	if cum {
		return value.Number(-math.Expm1(-math.Pow(x/beta, alpha)))
	}
	if x == 0 {
		switch {
		case alpha < 1:
			return value.Error(value.ErrNum)
		case alpha == 1:
			return value.Number(1 / beta)
		default:
			return value.Number(0)
		}
	}
	r := x / beta
	return value.Number(math.Exp(math.Log(alpha/beta) + (alpha-1)*math.Log(r) - math.Pow(r, alpha)))
}

func fnLogNormDist(_ Context, args []Arg) value.Value {
	if len(args) != 4 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	cum, ec := ToBool(args[3].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	x, mean, sd := v[0], v[1], v[2]
	if x <= 0 || sd <= 0 {
		return value.Error(value.ErrNum)
	}
	z := (math.Log(x) - mean) / sd
	if cum {
		return value.Number(normCDF(z))
	}
	return value.Number(normPDF(z) / (x * sd))
}

func fnLogNormDistLegacy(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	x, mean, sd := v[0], v[1], v[2]
	if x <= 0 || sd <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number(normCDF((math.Log(x) - mean) / sd))
}

func fnLogNormInv(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	p, mean, sd := v[0], v[1], v[2]
	if p <= 0 || p >= 1 || sd <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Exp(mean + sd*invNormCDF(p)))
}

// --- Hypergeometric, Negative Binomial & Inverse Binomial ---

func evalHypGeom(x, n, popS, popN float64, cum bool) value.Value {
	if popN <= 0 || n <= 0 || n > popN || popS <= 0 || popS > popN {
		return value.Error(value.ErrNum)
	}
	lo := math.Max(0, n-popN+popS)
	hi := math.Min(n, popS)
	if x < lo || x > hi {
		return value.Error(value.ErrNum)
	}
	denom := logChoose(popN, n)
	pmf := func(k float64) float64 {
		return math.Exp(logChoose(popS, k) + logChoose(popN-popS, n-k) - denom)
	}
	if !cum {
		return value.Number(pmf(x))
	}
	sum := 0.0
	for k := lo; k <= x; k++ {
		sum += pmf(k)
	}
	return value.Number(math.Min(sum, 1))
}

func fnHypGeomDist(_ Context, args []Arg) value.Value {
	if len(args) != 5 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2, 3)
	if e != value.ErrNone {
		return value.Error(e)
	}
	cum, ec := ToBool(args[4].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	return evalHypGeom(math.Trunc(v[0]), math.Trunc(v[1]), math.Trunc(v[2]), math.Trunc(v[3]), cum)
}

func fnHypGeomDistLegacy(_ Context, args []Arg) value.Value {
	if len(args) != 4 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2, 3)
	if e != value.ErrNone {
		return value.Error(e)
	}
	return evalHypGeom(math.Trunc(v[0]), math.Trunc(v[1]), math.Trunc(v[2]), math.Trunc(v[3]), false)
}

func evalNegBinom(f, s, p float64, cum bool) value.Value {
	if f < 0 || s < 1 || p < 0 || p > 1 {
		return value.Error(value.ErrNum)
	}
	if p == 0 {
		return value.Number(0)
	}
	if p == 1 {
		if cum || f == 0 {
			return value.Number(1)
		}
		return value.Number(0)
	}
	if cum {
		// P(X <= f) = I_p(s, f + 1)
		return value.Number(betaInc(p, s, f+1))
	}
	return value.Number(math.Exp(logChoose(f+s-1, s-1) + s*math.Log(p) + f*math.Log(1-p)))
}

func fnNegBinomDist(_ Context, args []Arg) value.Value {
	if len(args) != 4 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	cum, ec := ToBool(args[3].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	return evalNegBinom(math.Trunc(v[0]), math.Trunc(v[1]), v[2], cum)
}

func fnNegBinomDistLegacy(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	return evalNegBinom(math.Trunc(v[0]), math.Trunc(v[1]), v[2], false)
}

func fnBinomInv(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	n := int(math.Trunc(v[0]))
	p, alpha := v[1], v[2]
	if n < 0 || p < 0 || p > 1 || alpha <= 0 || alpha >= 1 {
		return value.Error(value.ErrNum)
	}
	if n == 0 || p == 0 {
		return value.Number(0)
	}
	if p == 1 {
		return value.Number(float64(n))
	}
	// CDF(k) = I_{1-p}(n - k, k + 1) for 0 <= k < n, and 1 for k == n.
	lo, hi := 0, n
	for lo < hi {
		mid := lo + (hi-lo)/2
		cdf := betaInc(1-p, float64(n-mid), float64(mid+1))
		if cdf >= alpha {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return value.Number(float64(lo))
}

// --- FORECAST.ETS.* (Holt-Winters Additive ETS AAA) ---

type etsSeries struct {
	y       []float64
	tStart  float64
	tEnd    float64
	step    float64
	monthly bool
	mStep   int // months per step when monthly == true
}

type etsModel struct {
	series  etsSeries
	season  int // 0 = non-seasonal, >= 2 = seasonal period
	alpha   float64
	beta    float64
	gamma   float64
	level   float64
	trend   float64
	seasons []float64 // last `season` seasonal factors in chronological order
	fitted  []float64
	errors  []float64
	rmse    float64
	mae     float64
	smape   float64
	mase    float64
}

func parseETSSeries(valArg, timeArg Arg, completion, agg int) (etsSeries, value.ErrorCode) {
	if completion != 0 && completion != 1 {
		return etsSeries{}, value.ErrNum
	}
	if agg < 1 || agg > 7 {
		return etsSeries{}, value.ErrNum
	}
	vm := argToMatrix(valArg)
	tm := argToMatrix(timeArg)
	if len(vm.Data) != len(tm.Data) {
		return etsSeries{}, value.ErrNA
	}
	if len(vm.Data) < 2 {
		return etsSeries{}, value.ErrNum
	}
	type rawPt struct {
		t   float64
		v   value.Value
		ord int
	}
	pts := make([]rawPt, 0, len(tm.Data))
	for i := range tm.Data {
		tv := tm.Data[i]
		yv := vm.Data[i]
		if tv.IsError() {
			return etsSeries{}, tv.Err
		}
		if yv.IsError() {
			return etsSeries{}, yv.Err
		}
		if tv.Kind != value.KindNumber {
			return etsSeries{}, value.ErrValue
		}
		if yv.Kind != value.KindEmpty && yv.Kind != value.KindNumber {
			return etsSeries{}, value.ErrValue
		}
		pts = append(pts, rawPt{t: tv.Num, v: yv, ord: i})
	}
	sort.Slice(pts, func(i, j int) bool {
		if pts[i].t != pts[j].t {
			return pts[i].t < pts[j].t
		}
		return pts[i].ord < pts[j].ord
	})

	// Group by identical timestamps and aggregate duplicates.
	type aggPt struct {
		t       float64
		val     float64
		present bool
	}
	var uniq []aggPt
	for i := 0; i < len(pts); {
		j := i + 1
		for j < len(pts) && math.Abs(pts[j].t-pts[i].t) <= 1e-9 {
			j++
		}
		var numsHere []float64
		nonEmpty := 0
		for k := i; k < j; k++ {
			if pts[k].v.Kind == value.KindNumber {
				numsHere = append(numsHere, pts[k].v.Num)
				nonEmpty++
			} else if pts[k].v.Kind != value.KindEmpty {
				nonEmpty++
			}
		}
		var ap aggPt
		ap.t = pts[i].t
		switch agg {
		case 1: // AVERAGE
			if len(numsHere) > 0 {
				s := 0.0
				for _, x := range numsHere {
					s += x
				}
				ap.val = s / float64(len(numsHere))
				ap.present = true
			}
		case 2: // COUNT
			ap.val = float64(len(numsHere))
			ap.present = true
		case 3: // COUNTA
			ap.val = float64(nonEmpty)
			ap.present = true
		case 4: // MAX
			if len(numsHere) > 0 {
				ap.val = slices.Max(numsHere)
				ap.present = true
			}
		case 5: // MEDIAN
			if len(numsHere) > 0 {
				slices.Sort(numsHere)
				mid := len(numsHere) / 2
				if len(numsHere)%2 == 1 {
					ap.val = numsHere[mid]
				} else {
					ap.val = 0.5 * (numsHere[mid-1] + numsHere[mid])
				}
				ap.present = true
			}
		case 6: // MIN
			if len(numsHere) > 0 {
				ap.val = slices.Min(numsHere)
				ap.present = true
			}
		case 7: // SUM
			if len(numsHere) > 0 {
				s := 0.0
				for _, x := range numsHere {
					s += x
				}
				ap.val = s
				ap.present = true
			}
		}
		uniq = append(uniq, ap)
		i = j
	}
	if len(uniq) < 2 {
		return etsSeries{}, value.ErrNum
	}

	// Detect timeline step: try fixed numeric step first, then monthly calendar dates.
	minDiff := math.Inf(1)
	for i := 1; i < len(uniq); i++ {
		d := uniq[i].t - uniq[i-1].t
		if d > 0 && d < minDiff {
			minDiff = d
		}
	}
	if math.IsInf(minDiff, 1) || minDiff <= 0 {
		return etsSeries{}, value.ErrNum
	}

	isUniformNumeric := true
	for i := 1; i < len(uniq); i++ {
		d := uniq[i].t - uniq[i-1].t
		k := math.Round(d / minDiff)
		if k < 1 || math.Abs(d-k*minDiff) > 1e-6*math.Max(1, minDiff) {
			isUniformNumeric = false
			break
		}
	}

	var gridY []float64
	var present []bool
	var step float64
	monthly := false
	mStep := 0

	if isUniformNumeric {
		step = minDiff
		total := int(math.Round((uniq[len(uniq)-1].t-uniq[0].t)/step)) + 1
		if total < 2 || total > 100000 {
			return etsSeries{}, value.ErrNum
		}
		gridY = make([]float64, total)
		present = make([]bool, total)
		for _, u := range uniq {
			idx := int(math.Round((u.t - uniq[0].t) / step))
			if idx >= 0 && idx < total && u.present {
				gridY[idx] = u.val
				present[idx] = true
			}
		}
	} else {
		// Check monthly date progression (Excel serial dates on consistent day-of-month or month-end).
		dates := make([]int, len(uniq))
		allInt := true
		for i, u := range uniq {
			if math.Abs(u.t-math.Round(u.t)) > 1e-6 || u.t < 1 {
				allInt = false
				break
			}
			d := SerialToDate(math.Round(u.t))
			dates[i] = d.Year()*12 + int(d.Month()) - 1
		}
		if !allInt {
			return etsSeries{}, value.ErrNum
		}
		minM := 1 << 30
		for i := 1; i < len(dates); i++ {
			dm := dates[i] - dates[i-1]
			if dm <= 0 {
				return etsSeries{}, value.ErrNum
			}
			if dm < minM {
				minM = dm
			}
		}
		for i := 1; i < len(dates); i++ {
			if (dates[i]-dates[i-1])%minM != 0 {
				return etsSeries{}, value.ErrNum
			}
		}
		total := (dates[len(dates)-1]-dates[0])/minM + 1
		if total < 2 || total > 100000 {
			return etsSeries{}, value.ErrNum
		}
		monthly = true
		mStep = minM
		step = (uniq[len(uniq)-1].t - uniq[0].t) / float64(total-1)
		gridY = make([]float64, total)
		present = make([]bool, total)
		for i, u := range uniq {
			idx := (dates[i] - dates[0]) / minM
			if idx >= 0 && idx < total && u.present {
				gridY[idx] = u.val
				present[idx] = true
			}
		}
	}

	missing := 0
	for _, ok := range present {
		if !ok {
			missing++
		}
	}
	// Excel allows at most 30% missing data points.
	if missing == len(gridY) || float64(missing) > 0.30*float64(len(gridY))+1e-12 {
		return etsSeries{}, value.ErrNum
	}

	// Fill missing values according to data_completion (1 = linear interpolation, 0 = zeros).
	if missing > 0 && completion == 1 {
		for i := range gridY {
			if present[i] {
				continue
			}
			prev := -1
			for p := i - 1; p >= 0; p-- {
				if present[p] {
					prev = p
					break
				}
			}
			next := -1
			for q := i + 1; q < len(gridY); q++ {
				if present[q] {
					next = q
					break
				}
			}
			switch {
			case prev >= 0 && next >= 0:
				frac := float64(i-prev) / float64(next-prev)
				gridY[i] = gridY[prev] + frac*(gridY[next]-gridY[prev])
			case prev >= 0:
				gridY[i] = gridY[prev]
			case next >= 0:
				gridY[i] = gridY[next]
			}
		}
	}

	return etsSeries{
		y:       gridY,
		tStart:  uniq[0].t,
		tEnd:    uniq[len(uniq)-1].t,
		step:    step,
		monthly: monthly,
		mStep:   mStep,
	}, value.ErrNone
}

// detectSeasonality detects the dominant seasonal period m >= 2 via autocorrelation of the
// linearly detrended series. Returns 0 when no clear seasonality is detected.
func detectSeasonality(y []float64) int {
	n := len(y)
	if n < 4 {
		return 0
	}
	// Remove linear trend y_t ≈ a + b*t.
	var mt, my float64
	for i, v := range y {
		mt += float64(i)
		my += v
	}
	mt /= float64(n)
	my /= float64(n)
	var stt, sty float64
	for i, v := range y {
		dt := float64(i) - mt
		stt += dt * dt
		sty += dt * (v - my)
	}
	slope := 0.0
	if stt > 0 {
		slope = sty / stt
	}
	intercept := my - slope*mt
	det := make([]float64, n)
	var energy float64
	for i, v := range y {
		det[i] = v - (intercept + slope*float64(i))
		energy += det[i] * det[i]
	}
	if energy <= 1e-18 {
		return 0
	}

	maxLag := min(n/2, 8760)
	if maxLag < 2 {
		return 0
	}
	acf := make([]float64, maxLag+1)
	maxR := -1.0
	for k := 2; k <= maxLag; k++ {
		cnt := n - k
		if cnt < 2 {
			continue
		}
		var m1, m2 float64
		for i := range cnt {
			m1 += det[i]
			m2 += det[i+k]
		}
		m1 /= float64(cnt)
		m2 /= float64(cnt)
		var num, d1, d2 float64
		for i := range cnt {
			a := det[i] - m1
			b := det[i+k] - m2
			num += a * b
			d1 += a * a
			d2 += b * b
		}
		if d1 > 1e-18 && d2 > 1e-18 {
			r := num / math.Sqrt(d1*d2)
			acf[k] = r
			if r > maxR {
				maxR = r
			}
		}
	}
	// Require a meaningful positive autocorrelation peak.
	if maxR < 0.45 {
		return 0
	}
	// Prefer the smallest period k >= 2 that is a local peak near maxR (avoids picking 2*m harmonic).
	thresh := math.Max(0.45, 0.9*maxR)
	for k := 2; k <= maxLag; k++ {
		r := acf[k]
		if r < thresh {
			continue
		}
		leftOK := k == 2 || r >= acf[k-1]
		rightOK := k == maxLag || r >= acf[k+1]
		if leftOK && rightOK {
			return k
		}
	}
	bestK := 0
	for k := 2; k <= maxLag; k++ {
		if acf[k] == maxR {
			bestK = k
			break
		}
	}
	return bestK
}

// etsInitialState computes initial level L_{-1}, trend T_{-1}, and seasonal factors S_{-m..-1}
// for Holt-Winters additive ETS(A,A,A) (or ETS(A,A,N) when m == 0).
func etsInitialState(y []float64, m int) (l0, t0 float64, s0 []float64) {
	n := len(y)
	if m < 2 {
		// Fit OLS on initial window (up to first 10 points) so exact linear trends have zero error.
		w := min(n, 10)
		var mt, my float64
		for i := range w {
			mt += float64(i)
			my += y[i]
		}
		mt /= float64(w)
		my /= float64(w)
		var stt, sty float64
		for i := range w {
			dt := float64(i) - mt
			stt += dt * dt
			sty += dt * (y[i] - my)
		}
		slope := 0.0
		if stt > 0 {
			slope = sty / stt
		}
		intercept := my - slope*mt
		return intercept - slope, slope, nil
	}

	// Seasonal additive initialization across first two seasons (or 1 season + OLS slope).
	var m1 float64
	for i := range m {
		m1 += y[i]
	}
	m1 /= float64(m)
	var slope float64
	if n >= 2*m {
		var m2 float64
		for i := m; i < 2*m; i++ {
			m2 += y[i]
		}
		m2 /= float64(m)
		slope = (m2 - m1) / float64(m)
	} else {
		var mt, my float64
		for i, v := range y {
			mt += float64(i)
			my += v
		}
		mt /= float64(n)
		my /= float64(n)
		var stt, sty float64
		for i, v := range y {
			dt := float64(i) - mt
			stt += dt * dt
			sty += dt * (v - my)
		}
		if stt > 0 {
			slope = sty / stt
		}
	}
	// Intercept at t = 0: a = m1 - slope*(m-1)/2; L_{-1} = a - slope.
	a := m1 - slope*float64(m-1)/2.0
	l0 = a - slope
	t0 = slope
	s0 = make([]float64, m)
	// Average seasonal deviations over complete seasons (or first season) and zero-center.
	seasons := max(1, n/m)
	if seasons > 2 {
		seasons = 2
	}
	for j := range m {
		sum := 0.0
		for k := range seasons {
			idx := k*m + j
			sum += y[idx] - (a + slope*float64(idx))
		}
		s0[j] = sum / float64(seasons)
	}
	meanS := 0.0
	for _, sv := range s0 {
		meanS += sv
	}
	meanS /= float64(m)
	for j := range s0 {
		s0[j] -= meanS
	}
	return l0, t0, s0
}

// etsEval runs Holt-Winters additive recursion for given (alpha, beta, gamma) and returns SSE and final state.
func etsEval(y []float64, m int, lInit, tInit float64, sInit []float64, alpha, beta, gamma float64) (
	sse, level, trend float64, seasons, fitted, errs []float64,
) {
	n := len(y)
	level = lInit
	trend = tInit
	fitted = make([]float64, n)
	errs = make([]float64, n)
	var sBuf []float64
	if m >= 2 {
		sBuf = make([]float64, n+m)
		copy(sBuf[:m], sInit)
	}
	for t := range n {
		var sPrev float64
		if m >= 2 {
			sPrev = sBuf[t]
		}
		yHat := level + trend + sPrev
		e := y[t] - yHat
		fitted[t] = yHat
		errs[t] = e
		sse += e * e
		nextLevel := level + trend + alpha*e
		nextTrend := trend + alpha*beta*e
		if m >= 2 {
			sBuf[t+m] = sPrev + gamma*(1-alpha)*e
		}
		level = nextLevel
		trend = nextTrend
	}
	if m >= 2 {
		seasons = make([]float64, m)
		copy(seasons, sBuf[n:n+m])
	}
	return sse, level, trend, seasons, fitted, errs
}

func clampETSParam(x float64) float64 {
	if x < 0.001 {
		return 0.001
	}
	if x > 0.999 {
		return 0.999
	}
	return x
}

// nelderMead minimizes f over a d-dimensional box [0.001, 0.999]^d.
func nelderMead(start []float64, f func([]float64) float64) []float64 {
	d := len(start)
	simplex := make([][]float64, d+1)
	vals := make([]float64, d+1)
	simplex[0] = append([]float64(nil), start...)
	vals[0] = f(simplex[0])
	for i := range d {
		pt := append([]float64(nil), start...)
		if pt[i] < 0.5 {
			pt[i] = clampETSParam(pt[i] + 0.1)
		} else {
			pt[i] = clampETSParam(pt[i] - 0.1)
		}
		simplex[i+1] = pt
		vals[i+1] = f(pt)
	}
	centroid := make([]float64, d)
	cand := make([]float64, d)

	for range 150 {
		// Sort simplex vertices by objective value ascending.
		order := make([]int, d+1)
		for i := range order {
			order[i] = i
		}
		sort.Slice(order, func(i, j int) bool { return vals[order[i]] < vals[order[j]] })
		sortedS := make([][]float64, d+1)
		sortedV := make([]float64, d+1)
		for i, idx := range order {
			sortedS[i] = simplex[idx]
			sortedV[i] = vals[idx]
		}
		simplex, vals = sortedS, sortedV

		if vals[d]-vals[0] < 1e-12*(1+math.Abs(vals[0])) {
			break
		}
		for j := range d {
			s := 0.0
			for i := range d {
				s += simplex[i][j]
			}
			centroid[j] = s / float64(d)
		}
		// Reflection
		for j := range d {
			cand[j] = clampETSParam(centroid[j] + (centroid[j] - simplex[d][j]))
		}
		fr := f(cand)
		if fr < vals[0] {
			// Expansion
			expPt := make([]float64, d)
			for j := range d {
				expPt[j] = clampETSParam(centroid[j] + 2*(cand[j]-centroid[j]))
			}
			fe := f(expPt)
			if fe < fr {
				simplex[d] = expPt
				vals[d] = fe
			} else {
				simplex[d] = append([]float64(nil), cand...)
				vals[d] = fr
			}
			continue
		}
		if fr < vals[d-1] {
			simplex[d] = append([]float64(nil), cand...)
			vals[d] = fr
			continue
		}
		// Contraction
		conPt := make([]float64, d)
		for j := range d {
			conPt[j] = clampETSParam(centroid[j] + 0.5*(simplex[d][j]-centroid[j]))
		}
		fc := f(conPt)
		if fc < vals[d] {
			simplex[d] = conPt
			vals[d] = fc
			continue
		}
		// Shrink
		for i := 1; i <= d; i++ {
			for j := range d {
				simplex[i][j] = clampETSParam(simplex[0][j] + 0.5*(simplex[i][j]-simplex[0][j]))
			}
			vals[i] = f(simplex[i])
		}
	}
	return simplex[0]
}

func fitETS(ser etsSeries, seasonalityArg int) (etsModel, value.ErrorCode) {
	if seasonalityArg < 0 || seasonalityArg > 8760 {
		return etsModel{}, value.ErrNum
	}
	m := seasonalityArg
	if seasonalityArg == 1 {
		m = detectSeasonality(ser.y)
	}
	if m >= 2 && len(ser.y) < m {
		return etsModel{}, value.ErrNum
	}

	lInit, tInit, sInit := etsInitialState(ser.y, m)
	grid := []float64{0.01, 0.1, 0.25, 0.5, 0.75, 0.9}
	bestSSE := math.Inf(1)
	bestA, bestB, bestG := 0.2, 0.1, 0.0

	if m < 2 {
		for _, a := range grid {
			for _, b := range grid {
				sse, _, _, _, _, _ := etsEval(ser.y, 0, lInit, tInit, nil, a, b, 0)
				if sse < bestSSE {
					bestSSE, bestA, bestB = sse, a, b
				}
			}
		}
		opt := nelderMead([]float64{bestA, bestB}, func(p []float64) float64 {
			sse, _, _, _, _, _ := etsEval(ser.y, 0, lInit, tInit, nil, p[0], p[1], 0)
			return sse
		})
		bestA, bestB, bestG = opt[0], opt[1], 0
	} else {
		bestG = 0.2
		for _, a := range grid {
			for _, b := range grid {
				for _, g := range grid {
					sse, _, _, _, _, _ := etsEval(ser.y, m, lInit, tInit, sInit, a, b, g)
					if sse < bestSSE {
						bestSSE, bestA, bestB, bestG = sse, a, b, g
					}
				}
			}
		}
		opt := nelderMead([]float64{bestA, bestB, bestG}, func(p []float64) float64 {
			sse, _, _, _, _, _ := etsEval(ser.y, m, lInit, tInit, sInit, p[0], p[1], p[2])
			return sse
		})
		bestA, bestB, bestG = opt[0], opt[1], opt[2]
	}

	sse, level, trend, seasons, fitted, errs := etsEval(ser.y, m, lInit, tInit, sInit, bestA, bestB, bestG)
	n := float64(len(ser.y))
	rmse := math.Sqrt(sse / n)
	var maeSum, smapeSum float64
	for i, e := range errs {
		ae := math.Abs(e)
		maeSum += ae
		denom := 0.5 * (math.Abs(ser.y[i]) + math.Abs(fitted[i]))
		if denom > 0 {
			smapeSum += ae / denom
		}
	}
	mae := maeSum / n
	smape := smapeSum / n

	lag := max(1, m)
	mase := 0.0
	if len(ser.y) > lag {
		naiveSum := 0.0
		for i := lag; i < len(ser.y); i++ {
			naiveSum += math.Abs(ser.y[i] - ser.y[i-lag])
		}
		naiveAvg := naiveSum / float64(len(ser.y)-lag)
		if naiveAvg > 0 {
			mase = mae / naiveAvg
		} else if mae > 0 {
			mase = math.NaN()
		}
	}

	return etsModel{
		series:  ser,
		season:  m,
		alpha:   bestA,
		beta:    bestB,
		gamma:   bestG,
		level:   level,
		trend:   trend,
		seasons: seasons,
		fitted:  fitted,
		errors:  errs,
		rmse:    rmse,
		mae:     mae,
		smape:   smape,
		mase:    mase,
	}, value.ErrNone
}

func etsHorizon(ser etsSeries, targetDate float64) (float64, bool) {
	if targetDate < ser.tEnd-1e-9 {
		return 0, false
	}
	if math.Abs(targetDate-ser.tEnd) <= 1e-9 {
		return 0, true
	}
	if ser.monthly {
		dEnd := SerialToDate(math.Round(ser.tEnd))
		dTgt := SerialToDate(math.Round(targetDate))
		dm := (dTgt.Year()-dEnd.Year())*12 + int(dTgt.Month()-dEnd.Month())
		dayFrac := float64(dTgt.Day()-dEnd.Day()) / 30.4375
		return (float64(dm) + dayFrac) / float64(ser.mStep), true
	}
	return (targetDate - ser.tEnd) / ser.step, true
}

func (m etsModel) predict(h float64) float64 {
	if h <= 0 {
		return m.series.y[len(m.series.y)-1]
	}
	base := m.level + h*m.trend
	if m.season < 2 {
		return base
	}
	// seasons[0..m-1] holds S_{n-m} .. S_{n-1}; step h=1 uses S_{n-m} (index 0).
	seasonAt := func(step int) float64 {
		idx := (step - 1) % m.season
		if idx < 0 {
			idx += m.season
		}
		return m.seasons[idx]
	}
	lo := int(math.Floor(h))
	hi := int(math.Ceil(h))
	if lo < 1 {
		// Interpolate between last observation's seasonal factor S_{n-1} and S_{n-m}.
		s0 := m.seasons[m.season-1]
		s1 := m.seasons[0]
		return base + s0 + h*(s1-s0)
	}
	if lo == hi {
		return base + seasonAt(lo)
	}
	frac := h - float64(lo)
	return base + seasonAt(lo) + frac*(seasonAt(hi)-seasonAt(lo))
}

func (m etsModel) confInt(h, confLevel float64) float64 {
	if h <= 0 {
		return 0
	}
	z := invNormCDF(0.5 + confLevel/2)
	k := max(1, int(math.Ceil(h)))
	betaStar := m.alpha * m.beta
	gammaStar := m.gamma * (1 - m.alpha)
	varScale := 1.0
	for j := 1; j < k; j++ {
		cj := m.alpha + float64(j)*betaStar
		if m.season >= 2 && j%m.season == 0 {
			cj += gammaStar
		}
		varScale += cj * cj
	}
	return z * m.rmse * math.Sqrt(varScale)
}

func fnForecastETS(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 6 {
		return value.Error(value.ErrValue)
	}
	targetDate, e0 := num(args[0])
	if e0 != value.ErrNone {
		return value.Error(e0)
	}
	seasonF, e3 := optNum(args, 3, 1)
	if e3 != value.ErrNone {
		return value.Error(e3)
	}
	compF, e4 := optNum(args, 4, 1)
	if e4 != value.ErrNone {
		return value.Error(e4)
	}
	aggF, e5 := optNum(args, 5, 1)
	if e5 != value.ErrNone {
		return value.Error(e5)
	}
	ser, ec := parseETSSeries(args[1], args[2], int(math.Trunc(compF)), int(math.Trunc(aggF)))
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	h, ok := etsHorizon(ser, targetDate)
	if !ok {
		return value.Error(value.ErrNum)
	}
	model, ec := fitETS(ser, int(math.Trunc(seasonF)))
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	return value.Number(model.predict(h))
}

func fnForecastETSConfInt(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 7 {
		return value.Error(value.ErrValue)
	}
	targetDate, e0 := num(args[0])
	if e0 != value.ErrNone {
		return value.Error(e0)
	}
	conf, e3 := optNum(args, 3, 0.95)
	if e3 != value.ErrNone {
		return value.Error(e3)
	}
	if conf <= 0 || conf >= 1 {
		return value.Error(value.ErrNum)
	}
	seasonF, e4 := optNum(args, 4, 1)
	if e4 != value.ErrNone {
		return value.Error(e4)
	}
	compF, e5 := optNum(args, 5, 1)
	if e5 != value.ErrNone {
		return value.Error(e5)
	}
	aggF, e6 := optNum(args, 6, 1)
	if e6 != value.ErrNone {
		return value.Error(e6)
	}
	ser, ec := parseETSSeries(args[1], args[2], int(math.Trunc(compF)), int(math.Trunc(aggF)))
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	h, ok := etsHorizon(ser, targetDate)
	if !ok {
		return value.Error(value.ErrNum)
	}
	model, ec := fitETS(ser, int(math.Trunc(seasonF)))
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	return value.Number(model.confInt(h, conf))
}

func fnForecastETSSeasonality(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 4 {
		return value.Error(value.ErrValue)
	}
	compF, e2 := optNum(args, 2, 1)
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	aggF, e3 := optNum(args, 3, 1)
	if e3 != value.ErrNone {
		return value.Error(e3)
	}
	ser, ec := parseETSSeries(args[0], args[1], int(math.Trunc(compF)), int(math.Trunc(aggF)))
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	return value.Number(float64(detectSeasonality(ser.y)))
}

func fnForecastETSStat(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 6 {
		return value.Error(value.ErrValue)
	}
	statF, e2 := num(args[2])
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	statType := int(math.Trunc(statF))
	if statType < 1 || statType > 8 {
		return value.Error(value.ErrNum)
	}
	seasonF, e3 := optNum(args, 3, 1)
	if e3 != value.ErrNone {
		return value.Error(e3)
	}
	compF, e4 := optNum(args, 4, 1)
	if e4 != value.ErrNone {
		return value.Error(e4)
	}
	aggF, e5 := optNum(args, 5, 1)
	if e5 != value.ErrNone {
		return value.Error(e5)
	}
	ser, ec := parseETSSeries(args[0], args[1], int(math.Trunc(compF)), int(math.Trunc(aggF)))
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	model, ec := fitETS(ser, int(math.Trunc(seasonF)))
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	switch statType {
	case 1:
		return value.Number(model.alpha)
	case 2:
		return value.Number(model.beta)
	case 3:
		return value.Number(model.gamma)
	case 4:
		if math.IsNaN(model.mase) {
			return value.Error(value.ErrDiv0)
		}
		return value.Number(model.mase)
	case 5:
		return value.Number(model.smape)
	case 6:
		return value.Number(model.mae)
	case 7:
		return value.Number(model.rmse)
	case 8:
		return value.Number(model.series.step)
	default:
		return value.Error(value.ErrNum)
	}
}
