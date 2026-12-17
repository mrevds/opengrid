package funcs

import (
	"math"
	"strconv"
	"strings"

	"opengrid/internal/core/value"
)

// registerEngineeringMore adds Excel's Bessel functions, the full BIN/OCT/DEC/HEX conversion family
// with Excel's two's-complement rules, BINOM.DIST.RANGE and the remaining hyperbolic reciprocals.
func registerEngineeringMore(r *Registry) {
	bases := map[string]struct{ base, bits int }{"BIN": {2, 10}, "OCT": {8, 30}, "DEC": {10, 0}, "HEX": {16, 40}}
	for from, f := range bases {
		for to, t := range bases {
			if from == to {
				continue
			}
			r.Register(from+"2"+to, fnBaseConvert(f.base, f.bits, t.base, t.bits))
		}
	}
	r.Register("BESSELJ", fnBessel(func(x float64, n int) float64 { return math.Jn(n, x) }, false))
	r.Register("BESSELY", fnBessel(func(x float64, n int) float64 { return math.Yn(n, x) }, true))
	r.Register("BESSELI", fnBessel(besselI, false))
	r.Register("BESSELK", fnBessel(besselK, true))
	r.Register("BINOM.DIST.RANGE", fnBinomDistRange)
	r.Register("SECH", fnTrigRecip(math.Cosh))
	r.Register("CSCH", fnTrigRecip(math.Sinh))
	r.Register("COTH", fnTrigRecip(math.Tanh))
}

// parseBaseSigned reads a number written in base with Excel's two's-complement rule for bits-wide values.
func parseBaseSigned(s string, base, bits int) (int64, bool) {
	s = strings.TrimSpace(s)
	if base == 10 {
		v, err := strconv.ParseInt(s, 10, 64)
		return v, err == nil
	}
	if s == "" || len(s) > 10 {
		return 0, false
	}
	u, err := strconv.ParseUint(s, base, 64)
	if err != nil {
		return 0, false
	}
	if u >= 1<<(uint(bits)-1) { // sign bit set
		return int64(u) - 1<<uint(bits), true
	}
	return int64(u), true
}

// formatBaseSigned writes n in base; negatives become 10-digit two's complement, places pads positives.
func formatBaseSigned(n int64, base, bits, places int, hasPlaces bool) (string, value.ErrorCode) {
	if base == 10 {
		return strconv.FormatInt(n, 10), value.ErrNone
	}
	lim := int64(1) << (uint(bits) - 1)
	if n < -lim || n >= lim {
		return "", value.ErrNum
	}
	if n < 0 {
		return strings.ToUpper(strconv.FormatUint(uint64(n+1<<uint(bits)), base)), value.ErrNone
	}
	s := strings.ToUpper(strconv.FormatInt(n, base))
	if hasPlaces {
		if places < len(s) || places > 10 {
			return "", value.ErrNum
		}
		s = strings.Repeat("0", places-len(s)) + s
	}
	return s, value.ErrNone
}

func fnBaseConvert(fromBase, fromBits, toBase, toBits int) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) < 1 || len(args) > 2 {
			return value.Error(value.ErrValue)
		}
		sv := args[0].AsScalar()
		var text string
		if sv.Kind == value.KindNumber {
			text = strconv.FormatFloat(math.Trunc(sv.Num), 'f', -1, 64)
		} else {
			s, e := ToString(sv)
			if e != value.ErrNone {
				return value.Error(e)
			}
			text = s
		}
		n, ok := parseBaseSigned(text, fromBase, fromBits)
		if !ok {
			return value.Error(value.ErrNum)
		}
		places, hasPlaces := 0, false
		if len(args) == 2 && !args[1].Omitted {
			if toBase == 10 {
				return value.Error(value.ErrValue)
			}
			pf, e := ToNumber(args[1].AsScalar())
			if e != value.ErrNone {
				return value.Error(e)
			}
			places, hasPlaces = int(math.Trunc(pf)), true
			if places <= 0 {
				return value.Error(value.ErrNum)
			}
		}
		out, e := formatBaseSigned(n, toBase, toBits, places, hasPlaces)
		if e != value.ErrNone {
			return value.Error(e)
		}
		if toBase == 10 {
			return value.Number(float64(n))
		}
		return value.String(out)
	}
}

func fnBessel(f func(x float64, n int) float64, needPositiveX bool) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 2 {
			return value.Error(value.ErrValue)
		}
		v, e := nums(args, 0, 1)
		if e != value.ErrNone {
			return value.Error(e)
		}
		n := int(math.Trunc(v[1]))
		if n < 0 || (needPositiveX && v[0] <= 0) {
			return value.Error(value.ErrNum)
		}
		return value.Number(f(v[0], n))
	}
}

// besselI is the modified Bessel function of the first kind I_n(x) via its power series.
func besselI(x float64, n int) float64 {
	h := x / 2
	term := math.Pow(h, float64(n))
	for k := 2; k <= n; k++ {
		term /= float64(k)
	}
	sum := term
	for k := 1; k < 500; k++ {
		term *= h * h / (float64(k) * float64(k+n))
		sum += term
		if math.Abs(term) < 1e-17*math.Abs(sum) {
			break
		}
	}
	return sum
}

// besselK is K_n(x) = ∫0^∞ exp(-x cosh t) cosh(n t) dt, integrated with the (exponentially convergent) trapezoid rule.
func besselK(x float64, n int) float64 {
	const h = 0.02
	sum := 0.5 * math.Exp(-x)
	for i := 1; ; i++ {
		t := float64(i) * h
		arg := x*math.Cosh(t) - float64(n)*t
		if arg > 745 {
			break
		}
		sum += math.Exp(-x*math.Cosh(t)) * math.Cosh(float64(n)*t)
	}
	return sum * h
}

func fnBinomDistRange(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 4 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	n, p, s1 := math.Trunc(v[0]), v[1], math.Trunc(v[2])
	s2 := s1
	if len(args) == 4 && !args[3].Omitted {
		f, e2 := ToNumber(args[3].AsScalar())
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
		s2 = math.Trunc(f)
	}
	if n < 0 || p < 0 || p > 1 || s1 < 0 || s1 > n || s2 < s1 || s2 > n {
		return value.Error(value.ErrNum)
	}
	sum := 0.0
	lc, _ := math.Lgamma(n + 1)
	for i := s1; i <= s2; i++ {
		la, _ := math.Lgamma(i + 1)
		lb, _ := math.Lgamma(n - i + 1)
		switch p {
		case 0:
			if i == 0 {
				sum++
			}
		case 1:
			if i == n {
				sum++
			}
		default:
			sum += math.Exp(lc - la - lb + i*math.Log(p) + (n-i)*math.Log(1-p))
		}
	}
	return value.Number(sum)
}
