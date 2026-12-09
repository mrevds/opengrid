package funcs

import (
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"opengrid/internal/core/value"
)

func registerExcelPopular(r *Registry) {
	// Statistical aliases & missing Excel variants
	r.Register("VAR", fnVar(true))
	r.Register("VARP", fnVar(false))
	r.Register("STDEVP", fnStdev(false))
	r.Register("VARA", fnVarA(true))
	r.Register("VARPA", fnVarA(false))
	r.Register("STDEVA", fnStdevA(true))
	r.Register("STDEVPA", fnStdevA(false))
	r.Register("PERCENTILE.INC", fnPercentileInc)
	r.Register("PERCENTILE.EXC", fnPercentileExc)
	r.Register("QUARTILE.EXC", fnQuartileExc)
	r.Register("COVARIANCE.P", fnCovariance(false))
	r.Register("COVAR", fnCovariance(false))
	r.Register("COVARIANCE.S", fnCovariance(true))
	r.Register("DEVSQ", fnDevSq)
	r.Register("STANDARDIZE", fnStandardize)
	r.Register("TRIMMEAN", fnTrimMean)
	r.Register("FISHER", fnFisher)
	r.Register("FISHERINV", fnUnaryMath(math.Tanh))
	r.Register("SUMX2MY2", fnSumXYPair(func(x, y float64) float64 { return x*x - y*y }))
	r.Register("SUMX2PY2", fnSumXYPair(func(x, y float64) float64 { return x*x + y*y }))
	r.Register("SUMXMY2", fnSumXYPair(func(x, y float64) float64 { d := x - y; return d * d }))
	r.Register("COMBINA", fnCombinA)
	r.Register("PERMUTATIONA", fnPermutationA)

	// Math & Trig
	r.Register("QUOTIENT", fnQuotient)
	r.Register("CEILING.MATH", fnCeilingMath)
	r.Register("CEILING.PRECISE", fnCeilingPrecise)
	r.Register("ISO.CEILING", fnCeilingPrecise)
	r.Register("FLOOR.MATH", fnFloorMath)
	r.Register("FLOOR.PRECISE", fnFloorPrecise)
	r.Register("FACTDOUBLE", fnFactDouble)
	r.Register("BASE", fnBase)
	r.Register("DECIMAL", fnDecimal)
	r.Register("SINH", fnUnaryMath(math.Sinh))
	r.Register("COSH", fnUnaryMath(math.Cosh))
	r.Register("TANH", fnUnaryMath(math.Tanh))
	r.Register("ASINH", fnUnaryMath(math.Asinh))
	r.Register("ACOSH", fnAcosh)
	r.Register("ATANH", fnAtanh)
	r.Register("CSC", fnTrigRecip(math.Sin))
	r.Register("SEC", fnTrigRecip(math.Cos))
	r.Register("COT", fnTrigRecip(math.Tan))
	r.Register("SQRTPI", fnSqrtPi)
	r.Register("MULTINOMIAL", fnMultinomial)
	r.Register("DELTA", fnDelta)
	r.Register("GESTEP", fnGEStep)
	r.Register("BITAND", fnBitBin(func(a, b uint64) uint64 { return a & b }))
	r.Register("BITOR", fnBitBin(func(a, b uint64) uint64 { return a | b }))
	r.Register("BITXOR", fnBitBin(func(a, b uint64) uint64 { return a ^ b }))
	r.Register("BITLSHIFT", fnBitShift(false))
	r.Register("BITRSHIFT", fnBitShift(true))

	// Matrix & Array functions
	r.RegisterArray("MMULT", fnMMult)
	r.Register("MDETERM", fnMDeterm)
	r.RegisterArray("MINVERSE", fnMInverse)
	r.RegisterArray("MUNIT", fnMUnit)
	r.RegisterArray("FREQUENCY", fnFrequency)
	r.RegisterArray("TREND", fnTrend)
	r.RegisterArray("WRAPROWS", fnWrap(false))
	r.RegisterArray("WRAPCOLS", fnWrap(true))

	// Database functions (DSUM, DCOUNT, DCOUNTA, DAVERAGE, DMIN, DMAX, DGET, DPRODUCT, DSTDEV, DSTDEVP, DVAR, DVARP)
	r.Register("DSUM", fnDatabase("SUM"))
	r.Register("DCOUNT", fnDatabase("COUNT"))
	r.Register("DCOUNTA", fnDatabase("COUNTA"))
	r.Register("DAVERAGE", fnDatabase("AVERAGE"))
	r.Register("DMIN", fnDatabase("MIN"))
	r.Register("DMAX", fnDatabase("MAX"))
	r.Register("DGET", fnDatabase("GET"))
	r.Register("DPRODUCT", fnDatabase("PRODUCT"))
	r.Register("DSTDEV", fnDatabase("STDEV"))
	r.Register("DSTDEVP", fnDatabase("STDEVP"))
	r.Register("DVAR", fnDatabase("VAR"))
	r.Register("DVARP", fnDatabase("VARP"))

	// International Workday / Networkdays
	r.Register("WORKDAY.INTL", fnWorkdayIntl)
	r.Register("NETWORKDAYS.INTL", fnNetworkdaysIntl)

	// Text / Web helpers
	r.Register("VALUETOTEXT", fnValueToText)
	r.Register("ARRAYTOTEXT", fnArrayToText)
	r.Register("ENCODEURL", fnEncodeURL)
}

func collectNumbersA(args []Arg) ([]float64, value.ErrorCode) {
	var nums []float64
	for _, arg := range args {
		if arg.IsRange {
			for _, v := range arg.Matrix.Data {
				switch v.Kind {
				case value.KindError:
					return nil, v.Err
				case value.KindNumber:
					nums = append(nums, v.Num)
				case value.KindBool:
					if v.Bool {
						nums = append(nums, 1)
					} else {
						nums = append(nums, 0)
					}
				case value.KindString:
					nums = append(nums, 0)
				}
			}
		} else if !arg.Omitted {
			n, ec := ToNumber(arg.Scalar)
			if ec != value.ErrNone {
				return nil, ec
			}
			nums = append(nums, n)
		}
	}
	return nums, value.ErrNone
}

func fnVarA(sample bool) Fn {
	return func(_ Context, args []Arg) value.Value {
		nums, ec := collectNumbersA(args)
		if ec != value.ErrNone {
			return value.Error(ec)
		}
		if (sample && len(nums) < 2) || (!sample && len(nums) < 1) {
			return value.Error(value.ErrDiv0)
		}
		mean := 0.0
		for _, x := range nums {
			mean += x
		}
		mean /= float64(len(nums))
		ss := 0.0
		for _, x := range nums {
			d := x - mean
			ss += d * d
		}
		den := float64(len(nums))
		if sample {
			den -= 1
		}
		return value.Number(ss / den)
	}
}

func fnStdevA(sample bool) Fn {
	vf := fnVarA(sample)
	return func(ctx Context, args []Arg) value.Value {
		v := vf(ctx, args)
		if v.Kind != value.KindNumber {
			return v
		}
		return value.Number(math.Sqrt(v.Num))
	}
}

func fnPercentileInc(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	nums, ec := collectNumbers(args[:1])
	if ec != value.ErrNone || len(nums) == 0 {
		return value.Error(value.ErrNum)
	}
	k, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone || k < 0 || k > 1 {
		return value.Error(value.ErrNum)
	}
	slices.Sort(nums)
	pos := k * float64(len(nums)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return value.Number(nums[lo])
	}
	frac := pos - float64(lo)
	return value.Number(nums[lo] + frac*(nums[hi]-nums[lo]))
}

func fnPercentileExc(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	nums, ec := collectNumbers(args[:1])
	if ec != value.ErrNone || len(nums) == 0 {
		return value.Error(value.ErrNum)
	}
	k, e2 := ToNumber(args[1].AsScalar())
	n := float64(len(nums))
	if e2 != value.ErrNone || k <= 0 || k >= 1 || k < 1/(n+1) || k > n/(n+1) {
		return value.Error(value.ErrNum)
	}
	slices.Sort(nums)
	pos := k*(n+1) - 1
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return value.Number(nums[lo])
	}
	frac := pos - float64(lo)
	return value.Number(nums[lo] + frac*(nums[hi]-nums[lo]))
}

func fnQuartileExc(ctx Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	q, e := ToNumber(args[1].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	qi := int(math.Trunc(q))
	if qi < 1 || qi > 3 {
		return value.Error(value.ErrNum)
	}
	return fnPercentileExc(ctx, []Arg{args[0], {Scalar: value.Number(float64(qi) / 4.0)}})
}

func collectPairedNumbers(a1, a2 Arg) ([]float64, []float64, value.ErrorCode) {
	m1, m2 := argToMatrix(a1), argToMatrix(a2)
	if len(m1.Data) != len(m2.Data) || len(m1.Data) == 0 {
		return nil, nil, value.ErrNA
	}
	xs := make([]float64, 0, len(m1.Data))
	ys := make([]float64, 0, len(m2.Data))
	for i := range m1.Data {
		v1, v2 := m1.Data[i], m2.Data[i]
		if v1.IsError() {
			return nil, nil, v1.Err
		}
		if v2.IsError() {
			return nil, nil, v2.Err
		}
		if v1.Kind == value.KindNumber && v2.Kind == value.KindNumber {
			xs = append(xs, v1.Num)
			ys = append(ys, v2.Num)
		}
	}
	return xs, ys, value.ErrNone
}

func fnCovariance(sample bool) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 2 {
			return value.Error(value.ErrValue)
		}
		xs, ys, ec := collectPairedNumbers(args[0], args[1])
		if ec != value.ErrNone {
			return value.Error(ec)
		}
		if (sample && len(xs) < 2) || (!sample && len(xs) < 1) {
			return value.Error(value.ErrDiv0)
		}
		mx, my := 0.0, 0.0
		for i := range xs {
			mx += xs[i]
			my += ys[i]
		}
		mx /= float64(len(xs))
		my /= float64(len(ys))
		sum := 0.0
		for i := range xs {
			sum += (xs[i] - mx) * (ys[i] - my)
		}
		den := float64(len(xs))
		if sample {
			den -= 1
		}
		return value.Number(sum / den)
	}
}

func fnDevSq(_ Context, args []Arg) value.Value {
	nums, ec := collectNumbers(args)
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	if len(nums) == 0 {
		return value.Error(value.ErrNum)
	}
	mean := 0.0
	for _, x := range nums {
		mean += x
	}
	mean /= float64(len(nums))
	ss := 0.0
	for _, x := range nums {
		d := x - mean
		ss += d * d
	}
	return value.Number(ss)
}

func fnStandardize(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	x, e1 := ToNumber(args[0].AsScalar())
	mean, e2 := ToNumber(args[1].AsScalar())
	sd, e3 := ToNumber(args[2].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	if sd <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number((x - mean) / sd)
}

func fnTrimMean(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	nums, ec := collectNumbers(args[:1])
	if ec != value.ErrNone || len(nums) == 0 {
		return value.Error(value.ErrNum)
	}
	pct, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone || pct < 0 || pct >= 1 {
		return value.Error(value.ErrNum)
	}
	slices.Sort(nums)
	dropEach := int(math.Floor(float64(len(nums))*pct/2.0))
	trimmed := nums[dropEach : len(nums)-dropEach]
	if len(trimmed) == 0 {
		return value.Error(value.ErrNum)
	}
	sum := 0.0
	for _, v := range trimmed {
		sum += v
	}
	return value.Number(sum / float64(len(trimmed)))
}

func fnFisher(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	x, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	if x <= -1 || x >= 1 {
		return value.Error(value.ErrNum)
	}
	return value.Number(0.5 * math.Log((1+x)/(1-x)))
}

func fnSumXYPair(op func(x, y float64) float64) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 2 {
			return value.Error(value.ErrValue)
		}
		xs, ys, ec := collectPairedNumbers(args[0], args[1])
		if ec != value.ErrNone {
			return value.Error(ec)
		}
		sum := 0.0
		for i := range xs {
			sum += op(xs[i], ys[i])
		}
		return value.Number(sum)
	}
}

func fnCombinA(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	nf, e1 := ToNumber(args[0].AsScalar())
	kf, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	n, k := int(math.Trunc(nf)), int(math.Trunc(kf))
	if n < 0 || k < 0 || (n == 0 && k > 0) {
		return value.Error(value.ErrNum)
	}
	if k == 0 {
		return value.Number(1)
	}
	return value.Number(binomCoeff(n+k-1, k))
}

func binomCoeff(n, k int) float64 {
	if k < 0 || k > n {
		return 0
	}
	if k > n-k {
		k = n - k
	}
	res := 1.0
	for i := 1; i <= k; i++ {
		res = res * float64(n-k+i) / float64(i)
	}
	return math.Round(res)
}

func fnPermutationA(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	nf, e1 := ToNumber(args[0].AsScalar())
	kf, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	n, k := math.Trunc(nf), math.Trunc(kf)
	if n < 0 || k < 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Pow(n, k))
}

func fnQuotient(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	num, e1 := ToNumber(args[0].AsScalar())
	den, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	if den == 0 {
		return value.Error(value.ErrDiv0)
	}
	return value.Number(math.Trunc(num / den))
}

func fnCeilingMath(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	n, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	sig := 1.0
	if len(args) >= 2 && !args[1].Omitted {
		s, e2 := ToNumber(args[1].AsScalar())
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
		sig = math.Abs(s)
	}
	mode := 0.0
	if len(args) == 3 && !args[2].Omitted {
		m, e3 := ToNumber(args[2].AsScalar())
		if e3 != value.ErrNone {
			return value.Error(e3)
		}
		mode = m
	}
	if sig == 0 || n == 0 {
		return value.Number(0)
	}
	if n < 0 && mode != 0 {
		return value.Number(-math.Ceil(math.Abs(n)/sig) * sig)
	}
	return value.Number(math.Ceil(n/sig) * sig)
}

func fnCeilingPrecise(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	n, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	sig := 1.0
	if len(args) == 2 && !args[1].Omitted {
		s, e2 := ToNumber(args[1].AsScalar())
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
		sig = math.Abs(s)
	}
	if sig == 0 || n == 0 {
		return value.Number(0)
	}
	return value.Number(math.Ceil(n/sig) * sig)
}

func fnFloorMath(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	n, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	sig := 1.0
	if len(args) >= 2 && !args[1].Omitted {
		s, e2 := ToNumber(args[1].AsScalar())
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
		sig = math.Abs(s)
	}
	mode := 0.0
	if len(args) == 3 && !args[2].Omitted {
		m, e3 := ToNumber(args[2].AsScalar())
		if e3 != value.ErrNone {
			return value.Error(e3)
		}
		mode = m
	}
	if sig == 0 || n == 0 {
		return value.Number(0)
	}
	if n < 0 && mode != 0 {
		return value.Number(-math.Floor(math.Abs(n)/sig) * sig)
	}
	return value.Number(math.Floor(n/sig) * sig)
}

func fnFloorPrecise(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	n, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	sig := 1.0
	if len(args) == 2 && !args[1].Omitted {
		s, e2 := ToNumber(args[1].AsScalar())
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
		sig = math.Abs(s)
	}
	if sig == 0 || n == 0 {
		return value.Number(0)
	}
	return value.Number(math.Floor(n/sig) * sig)
}

func fnFactDouble(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	nf, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	n := int(math.Trunc(nf))
	if n < -1 {
		return value.Error(value.ErrNum)
	}
	res := 1.0
	for i := n; i > 1; i -= 2 {
		res *= float64(i)
	}
	return value.Number(res)
}

func fnBase(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	nf, e1 := ToNumber(args[0].AsScalar())
	rf, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	n := int64(math.Trunc(nf))
	radix := int(math.Trunc(rf))
	if n < 0 || radix < 2 || radix > 36 {
		return value.Error(value.ErrNum)
	}
	out := strings.ToUpper(strconv.FormatInt(n, radix))
	if len(args) == 3 && !args[2].Omitted {
		ml, e3 := ToNumber(args[2].AsScalar())
		if e3 != value.ErrNone || ml < 0 {
			return value.Error(value.ErrNum)
		}
		minLen := int(math.Trunc(ml))
		if len(out) < minLen {
			out = strings.Repeat("0", minLen-len(out)) + out
		}
	}
	return value.String(out)
}

func fnDecimal(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	text, e1 := ToString(args[0].AsScalar())
	rf, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	radix := int(math.Trunc(rf))
	if radix < 2 || radix > 36 {
		return value.Error(value.ErrNum)
	}
	v, err := strconv.ParseInt(strings.TrimSpace(text), radix, 64)
	if err != nil {
		return value.Error(value.ErrNum)
	}
	return value.Number(float64(v))
}

func fnAcosh(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	n, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	if n < 1 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Acosh(n))
}

func fnAtanh(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	n, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	if n <= -1 || n >= 1 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Atanh(n))
}

func fnTrigRecip(trig func(float64) float64) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		n, e := ToNumber(args[0].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		d := trig(n)
		if math.Abs(d) < 1e-15 {
			return value.Error(value.ErrDiv0)
		}
		return value.Number(1.0 / d)
	}
}

func fnSqrtPi(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	n, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	if n < 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Sqrt(n * math.Pi))
}

func fnMultinomial(_ Context, args []Arg) value.Value {
	nums, ec := collectNumbers(args)
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	sum := 0
	for _, x := range nums {
		ix := int(math.Trunc(x))
		if ix < 0 {
			return value.Error(value.ErrNum)
		}
		sum += ix
	}
	res := 1.0
	cur := 0
	for _, x := range nums {
		ix := int(math.Trunc(x))
		for i := 1; i <= ix; i++ {
			cur++
			res = res * float64(cur) / float64(i)
		}
	}
	return value.Number(math.Round(res))
}

func fnDelta(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	a, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	b := 0.0
	if len(args) == 2 && !args[1].Omitted {
		var e2 value.ErrorCode
		b, e2 = ToNumber(args[1].AsScalar())
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
	}
	if value.EqualNumbers(a, b) {
		return value.Number(1)
	}
	return value.Number(0)
}

func fnGEStep(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	a, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	step := 0.0
	if len(args) == 2 && !args[1].Omitted {
		var e2 value.ErrorCode
		step, e2 = ToNumber(args[1].AsScalar())
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
	}
	if a >= step || value.EqualNumbers(a, step) {
		return value.Number(1)
	}
	return value.Number(0)
}

func fnBitBin(op func(a, b uint64) uint64) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 2 {
			return value.Error(value.ErrValue)
		}
		af, e1 := ToNumber(args[0].AsScalar())
		bf, e2 := ToNumber(args[1].AsScalar())
		if e1 != value.ErrNone || e2 != value.ErrNone {
			return value.Error(value.ErrValue)
		}
		if af < 0 || bf < 0 || af >= 281474976710656 || bf >= 281474976710656 {
			return value.Error(value.ErrNum)
		}
		return value.Number(float64(op(uint64(math.Trunc(af)), uint64(math.Trunc(bf)))))
	}
}

func fnBitShift(right bool) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 2 {
			return value.Error(value.ErrValue)
		}
		nf, e1 := ToNumber(args[0].AsScalar())
		sf, e2 := ToNumber(args[1].AsScalar())
		if e1 != value.ErrNone || e2 != value.ErrNone {
			return value.Error(value.ErrValue)
		}
		if nf < 0 || nf >= 281474976710656 {
			return value.Error(value.ErrNum)
		}
		shift := int(math.Trunc(sf))
		if shift < -53 || shift > 53 {
			return value.Error(value.ErrNum)
		}
		u := uint64(math.Trunc(nf))
		if right {
			if shift >= 0 {
				return value.Number(float64(u >> uint(shift)))
			}
			return value.Number(float64(u << uint(-shift)))
		}
		if shift >= 0 {
			return value.Number(float64(u << uint(shift)))
		}
		return value.Number(float64(u >> uint(-shift)))
	}
}

// --- Matrix & Array Functions ---

func matrixToFloat(m Matrix) ([][]float64, value.ErrorCode) {
	out := make([][]float64, m.Rows)
	for r := 0; r < m.Rows; r++ {
		out[r] = make([]float64, m.Cols)
		for c := 0; c < m.Cols; c++ {
			v := m.At(r, c)
			if v.IsError() {
				return nil, v.Err
			}
			if v.Kind != value.KindNumber {
				return nil, value.ErrValue
			}
			out[r][c] = v.Num
		}
	}
	return out, value.ErrNone
}

func fnMMult(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) != 2 {
		return Matrix{}, value.ErrValue
	}
	m1, m2 := argToMatrix(args[0]), argToMatrix(args[1])
	if m1.Cols != m2.Rows {
		return Matrix{}, value.ErrValue
	}
	a, e1 := matrixToFloat(m1)
	if e1 != value.ErrNone {
		return Matrix{}, e1
	}
	b, e2 := matrixToFloat(m2)
	if e2 != value.ErrNone {
		return Matrix{}, e2
	}
	out := make([]value.Value, m1.Rows*m2.Cols)
	for r := 0; r < m1.Rows; r++ {
		for c := 0; c < m2.Cols; c++ {
			sum := 0.0
			for k := 0; k < m1.Cols; k++ {
				sum += a[r][k] * b[k][c]
			}
			out[r*m2.Cols+c] = value.Number(sum)
		}
	}
	return Matrix{Rows: m1.Rows, Cols: m2.Cols, Data: out}, value.ErrNone
}

func fnMDeterm(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	m := argToMatrix(args[0])
	if m.Rows != m.Cols || m.Rows == 0 {
		return value.Error(value.ErrValue)
	}
	a, ec := matrixToFloat(m)
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	n := m.Rows
	det := 1.0
	for i := 0; i < n; i++ {
		pivot := i
		for r := i + 1; r < n; r++ {
			if math.Abs(a[r][i]) > math.Abs(a[pivot][i]) {
				pivot = r
			}
		}
		if math.Abs(a[pivot][i]) < 1e-15 {
			return value.Number(0)
		}
		if pivot != i {
			a[i], a[pivot] = a[pivot], a[i]
			det = -det
		}
		det *= a[i][i]
		for r := i + 1; r < n; r++ {
			f := a[r][i] / a[i][i]
			for c := i; c < n; c++ {
				a[r][c] -= f * a[i][c]
			}
		}
	}
	return value.Number(det)
}

func fnMInverse(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) != 1 {
		return Matrix{}, value.ErrValue
	}
	m := argToMatrix(args[0])
	if m.Rows != m.Cols || m.Rows == 0 {
		return Matrix{}, value.ErrValue
	}
	a, ec := matrixToFloat(m)
	if ec != value.ErrNone {
		return Matrix{}, ec
	}
	n := m.Rows
	inv := make([][]float64, n)
	for i := 0; i < n; i++ {
		inv[i] = make([]float64, n)
		inv[i][i] = 1
	}
	for i := 0; i < n; i++ {
		pivot := i
		for r := i + 1; r < n; r++ {
			if math.Abs(a[r][i]) > math.Abs(a[pivot][i]) {
				pivot = r
			}
		}
		if math.Abs(a[pivot][i]) < 1e-15 {
			return Matrix{}, value.ErrNum
		}
		if pivot != i {
			a[i], a[pivot] = a[pivot], a[i]
			inv[i], inv[pivot] = inv[pivot], inv[i]
		}
		div := a[i][i]
		for c := 0; c < n; c++ {
			a[i][c] /= div
			inv[i][c] /= div
		}
		for r := 0; r < n; r++ {
			if r == i {
				continue
			}
			f := a[r][i]
			for c := 0; c < n; c++ {
				a[r][c] -= f * a[i][c]
				inv[r][c] -= f * inv[i][c]
			}
		}
	}
	out := make([]value.Value, n*n)
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			out[r*n+c] = value.Number(inv[r][c])
		}
	}
	return Matrix{Rows: n, Cols: n, Data: out}, value.ErrNone
}

func fnMUnit(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) != 1 {
		return Matrix{}, value.ErrValue
	}
	nf, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return Matrix{}, e
	}
	n := int(math.Trunc(nf))
	if n < 1 || n > 200 {
		return Matrix{}, value.ErrValue
	}
	out := make([]value.Value, n*n)
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			if r == c {
				out[r*n+c] = value.Number(1)
			} else {
				out[r*n+c] = value.Number(0)
			}
		}
	}
	return Matrix{Rows: n, Cols: n, Data: out}, value.ErrNone
}

func fnFrequency(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) != 2 {
		return Matrix{}, value.ErrValue
	}
	data, e1 := collectNumbers(args[:1])
	if e1 != value.ErrNone {
		return Matrix{}, e1
	}
	bins, e2 := collectNumbers(args[1:2])
	if e2 != value.ErrNone {
		return Matrix{}, e2
	}
	counts := make([]int, len(bins)+1)
	for _, x := range data {
		placed := false
		for i, b := range bins {
			if x <= b {
				counts[i]++
				placed = true
				break
			}
		}
		if !placed {
			counts[len(bins)]++
		}
	}
	out := make([]value.Value, len(counts))
	for i, c := range counts {
		out[i] = value.Number(float64(c))
	}
	return Matrix{Rows: len(out), Cols: 1, Data: out}, value.ErrNone
}

// TREND(known_y's, [known_x's], [new_x's], [const])
func fnTrend(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 1 || len(args) > 4 {
		return Matrix{}, value.ErrValue
	}
	ys, e1 := collectNumbers(args[:1])
	if e1 != value.ErrNone || len(ys) == 0 {
		return Matrix{}, value.ErrValue
	}
	var xs []float64
	if len(args) >= 2 && !args[1].Omitted {
		var e2 value.ErrorCode
		xs, e2 = collectNumbers(args[1:2])
		if e2 != value.ErrNone || len(xs) != len(ys) {
			return Matrix{}, value.ErrRef
		}
	} else {
		xs = make([]float64, len(ys))
		for i := range xs {
			xs[i] = float64(i + 1)
		}
	}
	newXs := xs
	if len(args) >= 3 && !args[2].Omitted {
		var e3 value.ErrorCode
		newXs, e3 = collectNumbers(args[2:3])
		if e3 != value.ErrNone {
			return Matrix{}, e3
		}
	}
	useConst := true
	if len(args) == 4 && !args[3].Omitted {
		b, e4 := ToBool(args[3].AsScalar())
		if e4 != value.ErrNone {
			return Matrix{}, e4
		}
		useConst = b
	}

	var slope, intercept float64
	if !useConst {
		sxy, sxx := 0.0, 0.0
		for i := range xs {
			sxy += xs[i] * ys[i]
			sxx += xs[i] * xs[i]
		}
		if sxx == 0 {
			return Matrix{}, value.ErrDiv0
		}
		slope = sxy / sxx
	} else {
		mx, my := 0.0, 0.0
		for i := range xs {
			mx += xs[i]
			my += ys[i]
		}
		mx /= float64(len(xs))
		my /= float64(len(ys))
		num, den := 0.0, 0.0
		for i := range xs {
			num += (xs[i] - mx) * (ys[i] - my)
			den += (xs[i] - mx) * (xs[i] - mx)
		}
		if den == 0 {
			return Matrix{}, value.ErrDiv0
		}
		slope = num / den
		intercept = my - slope*mx
	}

	out := make([]value.Value, len(newXs))
	for i, nx := range newXs {
		out[i] = value.Number(intercept + slope*nx)
	}
	return Matrix{Rows: len(out), Cols: 1, Data: out}, value.ErrNone
}

func fnWrap(byCols bool) ArrayFn {
	return func(_ Context, args []Arg) (Matrix, value.ErrorCode) {
		if len(args) < 2 || len(args) > 3 {
			return Matrix{}, value.ErrValue
		}
		m := argToMatrix(args[0])
		wf, e := ToNumber(args[1].AsScalar())
		if e != value.ErrNone {
			return Matrix{}, e
		}
		wrapCount := int(math.Trunc(wf))
		if wrapCount < 1 {
			return Matrix{}, value.ErrNum
		}
		pad := value.Error(value.ErrNA)
		if len(args) == 3 && !args[2].Omitted {
			pad = args[2].AsScalar()
		}
		n := len(m.Data)
		groups := (n + wrapCount - 1) / wrapCount
		if !byCols {
			rows, cols := groups, wrapCount
			out := make([]value.Value, rows*cols)
			for i := range out {
				if i < n {
					out[i] = m.Data[i]
				} else {
					out[i] = pad
				}
			}
			return Matrix{Rows: rows, Cols: cols, Data: out}, value.ErrNone
		}
		rows, cols := wrapCount, groups
		out := make([]value.Value, rows*cols)
		for idx := 0; idx < rows*cols; idx++ {
			c := idx / rows
			r := idx % rows
			if idx < n {
				out[r*cols+c] = m.Data[idx]
			} else {
				out[r*cols+c] = pad
			}
		}
		return Matrix{Rows: rows, Cols: cols, Data: out}, value.ErrNone
	}
}

// --- Database functions: D*(database, field, criteria) ---

func fnDatabase(op string) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 3 || !args[0].IsRange || !args[2].IsRange {
			return value.Error(value.ErrValue)
		}
		db := args[0].Matrix
		crit := args[2].Matrix
		if db.Rows < 2 || crit.Rows < 2 {
			return value.Error(value.ErrValue)
		}

		// Resolve target field column in db (header string or 1-based column index).
		fieldCol := -1
		fv := args[1].AsScalar()
		if fv.Kind == value.KindNumber {
			idx := int(math.Trunc(fv.Num)) - 1
			if idx >= 0 && idx < db.Cols {
				fieldCol = idx
			}
		} else if fv.Kind == value.KindString {
			for c := 0; c < db.Cols; c++ {
				if strings.EqualFold(strings.TrimSpace(db.At(0, c).DisplayString()), strings.TrimSpace(fv.Str)) {
					fieldCol = c
					break
				}
			}
		}
		if fieldCol < 0 {
			return value.Error(value.ErrValue)
		}

		// Map criteria columns to db columns by header name.
		critMap := make([]int, crit.Cols)
		for cc := 0; cc < crit.Cols; cc++ {
			critMap[cc] = -1
			hdr := strings.TrimSpace(crit.At(0, cc).DisplayString())
			for dc := 0; dc < db.Cols; dc++ {
				if strings.EqualFold(strings.TrimSpace(db.At(0, dc).DisplayString()), hdr) {
					critMap[cc] = dc
					break
				}
			}
		}

		var matched []value.Value
		for r := 1; r < db.Rows; r++ {
			// A row matches if it matches ANY criteria row (OR across rows, AND across columns).
			rowMatches := false
			for cr := 1; cr < crit.Rows; cr++ {
				andOK := true
				for cc := 0; cc < crit.Cols; cc++ {
					cv := crit.At(cr, cc)
					if cv.IsEmpty() || (cv.Kind == value.KindString && cv.Str == "") {
						continue
					}
					dc := critMap[cc]
					if dc < 0 || !MatchCriteria(db.At(r, dc), cv) {
						andOK = false
						break
					}
				}
				if andOK {
					rowMatches = true
					break
				}
			}
			if rowMatches {
				matched = append(matched, db.At(r, fieldCol))
			}
		}

		var nums []float64
		nonEmpty := 0
		for _, v := range matched {
			if !v.IsEmpty() {
				nonEmpty++
			}
			if v.Kind == value.KindNumber {
				nums = append(nums, v.Num)
			}
		}

		switch op {
		case "SUM":
			s := 0.0
			for _, x := range nums {
				s += x
			}
			return value.Number(s)
		case "COUNT":
			return value.Number(float64(len(nums)))
		case "COUNTA":
			return value.Number(float64(nonEmpty))
		case "AVERAGE":
			if len(nums) == 0 {
				return value.Error(value.ErrDiv0)
			}
			s := 0.0
			for _, x := range nums {
				s += x
			}
			return value.Number(s / float64(len(nums)))
		case "MIN":
			if len(nums) == 0 {
				return value.Number(0)
			}
			m := nums[0]
			for _, x := range nums[1:] {
				if x < m {
					m = x
				}
			}
			return value.Number(m)
		case "MAX":
			if len(nums) == 0 {
				return value.Number(0)
			}
			m := nums[0]
			for _, x := range nums[1:] {
				if x > m {
					m = x
				}
			}
			return value.Number(m)
		case "PRODUCT":
			if len(nums) == 0 {
				return value.Number(0)
			}
			p := 1.0
			for _, x := range nums {
				p *= x
			}
			return value.Number(p)
		case "GET":
			if len(matched) == 0 {
				return value.Error(value.ErrValue)
			}
			if len(matched) > 1 {
				return value.Error(value.ErrNum)
			}
			return matched[0]
		case "VAR", "VARP", "STDEV", "STDEVP":
			sample := op == "VAR" || op == "STDEV"
			if (sample && len(nums) < 2) || (!sample && len(nums) < 1) {
				return value.Error(value.ErrDiv0)
			}
			mean := 0.0
			for _, x := range nums {
				mean += x
			}
			mean /= float64(len(nums))
			ss := 0.0
			for _, x := range nums {
				d := x - mean
				ss += d * d
			}
			den := float64(len(nums))
			if sample {
				den -= 1
			}
			res := ss / den
			if op == "STDEV" || op == "STDEVP" {
				res = math.Sqrt(res)
			}
			return value.Number(res)
		default:
			return value.Error(value.ErrValue)
		}
	}
}

// --- WORKDAY.INTL & NETWORKDAYS.INTL ---

// parseWeekendMask returns a [7]bool indexed by time.Weekday (0=Sun..6=Sat).
func parseWeekendMask(arg Arg) ([7]bool, value.ErrorCode) {
	mask := [7]bool{true, false, false, false, false, false, true} // default Sat+Sun
	if arg.Omitted {
		return mask, value.ErrNone
	}
	v := arg.AsScalar()
	if v.Kind == value.KindString {
		s := v.Str
		if len(s) != 7 {
			return mask, value.ErrValue
		}
		// Excel string is Mon..Sun (index 0=Mon..5=Sat, 6=Sun)
		allOne := true
		for i := 0; i < 7; i++ {
			if s[i] != '0' && s[i] != '1' {
				return mask, value.ErrValue
			}
			if s[i] == '0' {
				allOne = false
			}
		}
		if allOne {
			return mask, value.ErrValue
		}
		// Map Mon..Sat -> 1..6, Sun -> 0
		mask[1] = s[0] == '1'
		mask[2] = s[1] == '1'
		mask[3] = s[2] == '1'
		mask[4] = s[3] == '1'
		mask[5] = s[4] == '1'
		mask[6] = s[5] == '1'
		mask[0] = s[6] == '1'
		return mask, value.ErrNone
	}
	nf, e := ToNumber(v)
	if e != value.ErrNone {
		return mask, e
	}
	code := int(math.Trunc(nf))
	mask = [7]bool{}
	switch code {
	case 1:
		mask[time.Saturday], mask[time.Sunday] = true, true
	case 2:
		mask[time.Sunday], mask[time.Monday] = true, true
	case 3:
		mask[time.Monday], mask[time.Tuesday] = true, true
	case 4:
		mask[time.Tuesday], mask[time.Wednesday] = true, true
	case 5:
		mask[time.Wednesday], mask[time.Thursday] = true, true
	case 6:
		mask[time.Thursday], mask[time.Friday] = true, true
	case 7:
		mask[time.Friday], mask[time.Saturday] = true, true
	case 11:
		mask[time.Sunday] = true
	case 12:
		mask[time.Monday] = true
	case 13:
		mask[time.Tuesday] = true
	case 14:
		mask[time.Wednesday] = true
	case 15:
		mask[time.Thursday] = true
	case 16:
		mask[time.Friday] = true
	case 17:
		mask[time.Saturday] = true
	default:
		return mask, value.ErrNum
	}
	return mask, value.ErrNone
}

func collectHolidays(args []Arg) map[int64]bool {
	out := make(map[int64]bool)
	for _, a := range args {
		if a.Omitted {
			continue
		}
		a.EachValue(func(v value.Value) bool {
			if n, ec := ToNumber(v); ec == value.ErrNone {
				out[int64(math.Floor(n))] = true
			}
			return true
		})
	}
	return out
}

func fnWorkdayIntl(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 4 {
		return value.Error(value.ErrValue)
	}
	startF, e1 := ToNumber(args[0].AsScalar())
	daysF, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	wkArg := Arg{Omitted: true}
	if len(args) >= 3 {
		wkArg = args[2]
	}
	wkMask, ec := parseWeekendMask(wkArg)
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	var hols map[int64]bool
	if len(args) == 4 {
		hols = collectHolidays(args[3:4])
	}
	cur := int64(math.Floor(startF))
	rem := int(math.Trunc(daysF))
	step := int64(1)
	if rem < 0 {
		step = -1
		rem = -rem
	}
	for rem > 0 {
		cur += step
		wd := SerialToDate(float64(cur)).Weekday()
		if !wkMask[wd] && !hols[cur] {
			rem--
		}
	}
	return value.Number(float64(cur))
}

func fnNetworkdaysIntl(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 4 {
		return value.Error(value.ErrValue)
	}
	s1, e1 := ToNumber(args[0].AsScalar())
	s2, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	wkArg := Arg{Omitted: true}
	if len(args) >= 3 {
		wkArg = args[2]
	}
	wkMask, ec := parseWeekendMask(wkArg)
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	var hols map[int64]bool
	if len(args) == 4 {
		hols = collectHolidays(args[3:4])
	}
	d1, d2 := int64(math.Floor(s1)), int64(math.Floor(s2))
	sign := 1
	if d1 > d2 {
		d1, d2 = d2, d1
		sign = -1
	}
	cnt := 0
	for d := d1; d <= d2; d++ {
		wd := SerialToDate(float64(d)).Weekday()
		if !wkMask[wd] && !hols[d] {
			cnt++
		}
	}
	return value.Number(float64(cnt * sign))
}

func fnValueToText(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	v := args[0].AsScalar()
	strict := false
	if len(args) == 2 && !args[1].Omitted {
		f, e := ToNumber(args[1].AsScalar())
		if e == value.ErrNone && int(math.Trunc(f)) == 1 {
			strict = true
		}
	}
	if strict && v.Kind == value.KindString {
		return value.String(fmt.Sprintf("%q", v.Str))
	}
	return value.String(v.DisplayString())
}

func fnArrayToText(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	m := argToMatrix(args[0])
	strict := false
	if len(args) == 2 && !args[1].Omitted {
		f, e := ToNumber(args[1].AsScalar())
		if e == value.ErrNone && int(math.Trunc(f)) == 1 {
			strict = true
		}
	}
	if !strict {
		parts := make([]string, len(m.Data))
		for i, v := range m.Data {
			parts[i] = v.DisplayString()
		}
		return value.String(strings.Join(parts, ", "))
	}
	rows := make([]string, m.Rows)
	for r := 0; r < m.Rows; r++ {
		cols := make([]string, m.Cols)
		for c := 0; c < m.Cols; c++ {
			v := m.At(r, c)
			if v.Kind == value.KindString {
				cols[c] = `"` + strings.ReplaceAll(v.Str, `"`, `""`) + `"`
			} else {
				cols[c] = v.DisplayString()
			}
		}
		rows[r] = strings.Join(cols, ",")
	}
	return value.String("{" + strings.Join(rows, ";") + "}")
}

func fnEncodeURL(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	return value.String(strings.ReplaceAll(url.QueryEscape(s), "+", "%20"))
}
