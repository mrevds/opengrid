package funcs

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"opengrid/internal/core/value"
)

func registerOfficeComplete(r *Registry) {
	// Conditional extrema & Math
	r.Register("MAXIFS", fnMinMaxIfs(true))
	r.Register("MINIFS", fnMinMaxIfs(false))
	r.Register("AGGREGATE", fnAggregate)
	r.Register("SUMSQ", fnSumSq)
	r.Register("TRUNC", fnTrunc)
	r.Register("EVEN", fnEven)
	r.Register("ODD", fnOdd)
	r.Register("FACT", fnFact)
	r.Register("COMBIN", fnCombin)
	r.Register("PERMUT", fnPermut)
	r.Register("GCD", fnGCD)
	r.Register("LCM", fnLCM)
	r.Register("ROMAN", fnRoman)
	r.Register("ARABIC", fnArabic)
	r.Register("DEGREES", fnUnaryMath(func(x float64) float64 { return x * 180 / math.Pi }))
	r.Register("RADIANS", fnUnaryMath(func(x float64) float64 { return x * math.Pi / 180 }))
	r.Register("ASIN", fnAsin)
	r.Register("ACOS", fnAcos)
	r.Register("ATAN", fnUnaryMath(math.Atan))
	r.Register("ATAN2", fnAtan2)

	// Lookup / Info / Array
	r.Register("LOOKUP", fnLookup)
	r.RegisterArray("TRANSPOSE", fnArrayTranspose)
	r.RegisterArray("EXPAND", fnArrayExpand)
	r.Register("TYPE", fnType)
	r.Register("ERROR.TYPE", fnErrorType)
	r.Register("ISERR", func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		v := args[0].AsScalar()
		return value.Bool(v.Kind == value.KindError && v.Err != value.ErrNA)
	})
	r.Register("ISNONTEXT", func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		return value.Bool(args[0].AsScalar().Kind != value.KindString)
	})
	r.Register("ISEVEN", fnIsEvenOdd(true))
	r.Register("ISODD", fnIsEvenOdd(false))
	r.Register("NA", func(_ Context, _ []Arg) value.Value { return value.Error(value.ErrNA) })
	r.Register("T", fnT)

	// Text
	r.Register("CLEAN", fnClean)
	r.Register("NUMBERVALUE", fnNumberValue)
	r.Register("FIXED", fnFixed)
	r.Register("UNICHAR", fnUniChar)
	r.Register("UNICODE", fnCode)

	// Date & Time
	r.Register("DATEVALUE", fnDateValue)
	r.Register("TIMEVALUE", fnTimeValue)
	r.Register("WEEKNUM", fnWeekNum)
	r.Register("ISOWEEKNUM", fnISOWeekNum)
	r.Register("YEARFRAC", fnYearFrac)
	r.Register("DAYS360", fnDays360)

	// Financial & Accounting
	r.Register("IPMT", fnIPMT)
	r.Register("PPMT", fnPPMT)
	r.Register("CUMIPMT", fnCumIPMT)
	r.Register("CUMPRINC", fnCumPrinc)
	r.Register("MIRR", fnMIRR)
	r.Register("EFFECT", fnEffect)
	r.Register("NOMINAL", fnNominal)
	r.Register("DDB", fnDDB)
	r.Register("SYD", fnSYD)

	// Statistics & Forecasting
	r.Register("FORECAST", fnForecastLinear)
	r.Register("FORECAST.LINEAR", fnForecastLinear)
	r.Register("SLOPE", fnSlope)
	r.Register("INTERCEPT", fnIntercept)
	r.Register("RSQ", fnRSQ)
	r.Register("RANK.EQ", fnRank)
	r.Register("RANK.AVG", fnRankAvg)
	r.Register("AVEDEV", fnAveDev)
	r.Register("GEOMEAN", fnGeoMean)
	r.Register("HARMEAN", fnHarMean)
	r.Register("NORM.S.DIST", fnNormSDist)
	r.Register("NORM.DIST", fnNormDist)
	r.Register("NORM.S.INV", fnNormSInv)
	r.Register("NORM.INV", fnNormInv)
	// Pre-2010 names, still accepted by Excel.
	r.Register("NORMDIST", fnNormDist)
	r.Register("NORMINV", fnNormInv)
	r.Register("NORMSINV", fnNormSInv)
	r.Register("NORMSDIST", func(ctx Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		return fnNormSDist(ctx, args)
	})

	// Engineering & Base Conversions
	r.Register("CONVERT", fnConvert)
	r.Register("DEC2HEX", fnDecToBase(16))
	r.Register("DEC2BIN", fnDecToBase(2))
	r.Register("DEC2OCT", fnDecToBase(8))
	r.Register("HEX2DEC", fnBaseToDec(16))
	r.Register("BIN2DEC", fnBaseToDec(2))
	r.Register("OCT2DEC", fnBaseToDec(8))
}

func fnMinMaxIfs(isMax bool) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) < 3 || len(args)%2 == 0 || !args[0].IsRange {
			return value.Error(value.ErrValue)
		}
		target := args[0].Matrix
		pairs := (len(args) - 1) / 2
		for p := 0; p < pairs; p++ {
			if !args[1+p*2].IsRange || args[1+p*2].Matrix.Rows != target.Rows || args[1+p*2].Matrix.Cols != target.Cols {
				return value.Error(value.ErrValue)
			}
		}
		best := 0.0
		found := false
		for r := 0; r < target.Rows; r++ {
			for c := 0; c < target.Cols; c++ {
				ok := true
				for p := 0; p < pairs; p++ {
					if !MatchCriteria(args[1+p*2].Matrix.At(r, c), args[2+p*2].AsScalar()) {
						ok = false
						break
					}
				}
				if ok {
					v := target.At(r, c)
					if v.Kind == value.KindNumber {
						if !found || (isMax && v.Num > best) || (!isMax && v.Num < best) {
							best = v.Num
							found = true
						}
					}
				}
			}
		}
		return value.Number(best)
	}
}

func fnAggregate(ctx Context, args []Arg) value.Value {
	if len(args) < 3 {
		return value.Error(value.ErrValue)
	}
	fnNumF, e1 := ToNumber(args[0].AsScalar())
	optF, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	fnNum := int(math.Trunc(fnNumF))
	opt := int(math.Trunc(optF))
	ignoreErrors := opt == 2 || opt == 3 || opt == 6 || opt == 7

	// Functions 14..19 take one array and a k argument; 1..13 take any number of refs.
	data := args[2:]
	var kArg []Arg
	if fnNum >= 14 && fnNum <= 19 {
		if len(args) != 4 {
			return value.Error(value.ErrValue)
		}
		data, kArg = args[2:3], args[3:4]
	}
	var filtered []value.Value
	for _, a := range data {
		a.EachValue(func(v value.Value) bool {
			if v.IsError() {
				if !ignoreErrors {
					filtered = append(filtered, v)
				}
				return true
			}
			filtered = append(filtered, v)
			return true
		})
	}
	matArg := Arg{IsRange: true, Matrix: Matrix{Rows: len(filtered), Cols: 1, Data: filtered}}
	switch fnNum {
	case 1:
		return fnAverage(ctx, []Arg{matArg})
	case 2:
		return fnCount(ctx, []Arg{matArg})
	case 3:
		return fnCountA(ctx, []Arg{matArg})
	case 4:
		return fnMax(ctx, []Arg{matArg})
	case 5:
		return fnMin(ctx, []Arg{matArg})
	case 6:
		return fnProduct(ctx, []Arg{matArg})
	case 7:
		return fnStdev(true)(ctx, []Arg{matArg})
	case 9:
		return fnSum(ctx, []Arg{matArg})
	case 8:
		return fnStdev(false)(ctx, []Arg{matArg})
	case 10:
		return fnVar(true)(ctx, []Arg{matArg})
	case 11:
		return fnVar(false)(ctx, []Arg{matArg})
	case 12:
		return fnMedian(ctx, []Arg{matArg})
	case 13:
		return fnMode(ctx, []Arg{matArg})
	case 14:
		return fnLarge(ctx, append([]Arg{matArg}, kArg...))
	case 15:
		return fnSmall(ctx, append([]Arg{matArg}, kArg...))
	case 16:
		return fnPercentileInc(ctx, append([]Arg{matArg}, kArg...))
	case 17:
		return fnQuartile(ctx, append([]Arg{matArg}, kArg...))
	case 18:
		return fnPercentileExc(ctx, append([]Arg{matArg}, kArg...))
	case 19:
		return fnQuartileExc(ctx, append([]Arg{matArg}, kArg...))
	default:
		return value.Error(value.ErrValue)
	}
}

func fnSumSq(_ Context, args []Arg) value.Value {
	nums, e := collectNumbers(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	var s float64
	for _, n := range nums {
		s += n * n
	}
	return value.Number(s)
}

func fnTrunc(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	n, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	digits := 0.0
	if len(args) == 2 && !args[1].Omitted {
		digits, _ = ToNumber(args[1].AsScalar())
	}
	factor := math.Pow(10, math.Trunc(digits))
	return value.Number(math.Trunc(n*factor) / factor)
}

func fnEven(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	n, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	if n >= 0 {
		return value.Number(math.Ceil(n/2) * 2)
	}
	return value.Number(math.Floor(n/2) * 2)
}

func fnOdd(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	n, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	if n == 0 {
		return value.Number(1)
	}
	sign := 1.0
	if n < 0 {
		sign = -1.0
		n = -n
	}
	c := math.Ceil(n)
	if int64(c)%2 == 0 {
		c++
	}
	return value.Number(sign * c)
}

func fnFact(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	nf, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	n := int(math.Trunc(nf))
	if n < 0 || n > 170 {
		return value.Error(value.ErrNum)
	}
	res := 1.0
	for i := 2; i <= n; i++ {
		res *= float64(i)
	}
	return value.Number(res)
}

func fnCombin(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	nf, e1 := ToNumber(args[0].AsScalar())
	kf, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	n, k := int(math.Trunc(nf)), int(math.Trunc(kf))
	if n < 0 || k < 0 || k > n {
		return value.Error(value.ErrNum)
	}
	if k > n-k {
		k = n - k
	}
	res := 1.0
	for i := 1; i <= k; i++ {
		res = res * float64(n-k+i) / float64(i)
	}
	return value.Number(math.Round(res))
}

func fnPermut(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	nf, e1 := ToNumber(args[0].AsScalar())
	kf, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	n, k := int(math.Trunc(nf)), int(math.Trunc(kf))
	if n < 0 || k < 0 || k > n {
		return value.Error(value.ErrNum)
	}
	res := 1.0
	for i := 0; i < k; i++ {
		res *= float64(n - i)
	}
	return value.Number(res)
}

func gcdInt(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func fnGCD(_ Context, args []Arg) value.Value {
	nums, e := collectNumbers(args)
	if e != value.ErrNone || len(nums) == 0 {
		return value.Error(value.ErrNum)
	}
	var g int64
	for _, n := range nums {
		if n < 0 {
			return value.Error(value.ErrNum)
		}
		g = gcdInt(g, int64(math.Trunc(n)))
	}
	return value.Number(float64(g))
}

func fnLCM(_ Context, args []Arg) value.Value {
	nums, e := collectNumbers(args)
	if e != value.ErrNone || len(nums) == 0 {
		return value.Error(value.ErrNum)
	}
	res := int64(1)
	for _, n := range nums {
		if n < 0 {
			return value.Error(value.ErrNum)
		}
		v := int64(math.Trunc(n))
		if v == 0 {
			return value.Number(0)
		}
		res = res / gcdInt(res, v) * v
	}
	return value.Number(float64(res))
}

func fnRoman(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	nf, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	n := int(math.Trunc(nf))
	if n < 0 || n > 3999 {
		return value.Error(value.ErrValue)
	}
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	var b strings.Builder
	for i, v := range vals {
		for n >= v {
			b.WriteString(syms[i])
			n -= v
		}
	}
	return value.String(b.String())
}

func fnArabic(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	s = strings.ToUpper(strings.TrimSpace(s))
	rom := map[byte]int{'I': 1, 'V': 5, 'X': 10, 'L': 50, 'C': 100, 'D': 500, 'M': 1000}
	total := 0
	for i := 0; i < len(s); i++ {
		v, ok := rom[s[i]]
		if !ok {
			return value.Error(value.ErrValue)
		}
		if i+1 < len(s) && rom[s[i+1]] > v {
			total -= v
		} else {
			total += v
		}
	}
	return value.Number(float64(total))
}

func fnAsin(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	n, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone || n < -1 || n > 1 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Asin(n))
}

func fnAcos(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	n, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone || n < -1 || n > 1 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Acos(n))
}

func fnAtan2(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	x, e1 := ToNumber(args[0].AsScalar())
	y, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || (x == 0 && y == 0) {
		return value.Error(value.ErrDiv0)
	}
	return value.Number(math.Atan2(y, x))
}

func fnLookup(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 || !args[1].IsRange {
		return value.Error(value.ErrValue)
	}
	needle := args[0].AsScalar()
	if needle.IsError() {
		return needle
	}
	mat := args[1].Matrix
	// Vector form: 3rd argument provided and not omitted.
	if len(args) == 3 && !args[2].Omitted {
		if !args[2].IsRange {
			return value.Error(value.ErrValue)
		}
		resMat := args[2].Matrix
		if (mat.Rows > 1 && mat.Cols > 1) || (resMat.Rows > 1 && resMat.Cols > 1) {
			return value.Error(value.ErrNA)
		}
		lv := mat.Data
		rv := resMat.Data
		best := excelBinarySearch(len(lv), func(i int) (int, bool) {
			return lookupComparable(lv[i], needle)
		}, true)
		if best < 0 || best >= len(rv) {
			return value.Error(value.ErrNA)
		}
		return rv[best]
	}
	// Array form: 2 arguments (or 3rd omitted).
	if mat.Cols > mat.Rows {
		best := excelBinarySearch(mat.Cols, func(i int) (int, bool) {
			return lookupComparable(mat.At(0, i), needle)
		}, true)
		if best < 0 {
			return value.Error(value.ErrNA)
		}
		return mat.At(mat.Rows-1, best)
	}
	best := excelBinarySearch(mat.Rows, func(i int) (int, bool) {
		return lookupComparable(mat.At(i, 0), needle)
	}, true)
	if best < 0 {
		return value.Error(value.ErrNA)
	}
	return mat.At(best, mat.Cols-1)
}

func fnArrayTranspose(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) != 1 {
		return Matrix{}, value.ErrValue
	}
	if !args[0].IsRange {
		return Matrix{Rows: 1, Cols: 1, Data: []value.Value{args[0].AsScalar()}}, value.ErrNone
	}
	src := args[0].Matrix
	out := make([]value.Value, src.Rows*src.Cols)
	for r := 0; r < src.Rows; r++ {
		for c := 0; c < src.Cols; c++ {
			out[c*src.Rows+r] = src.At(r, c)
		}
	}
	return Matrix{Rows: src.Cols, Cols: src.Rows, Data: out}, value.ErrNone
}

func fnArrayExpand(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 2 || len(args) > 4 || !args[0].IsRange {
		return Matrix{}, value.ErrValue
	}
	src := args[0].Matrix
	rows := src.Rows
	if !args[1].Omitted {
		rf, _ := ToNumber(args[1].AsScalar())
		rows = int(math.Trunc(rf))
	}
	cols := src.Cols
	if len(args) >= 3 && !args[2].Omitted {
		cf, _ := ToNumber(args[2].AsScalar())
		cols = int(math.Trunc(cf))
	}
	pad := value.Error(value.ErrNA)
	if len(args) == 4 && !args[3].Omitted {
		pad = args[3].AsScalar()
	}
	if rows < src.Rows || cols < src.Cols {
		return Matrix{}, value.ErrValue
	}
	data := make([]value.Value, rows*cols)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			if r < src.Rows && c < src.Cols {
				data[r*cols+c] = src.At(r, c)
			} else {
				data[r*cols+c] = pad
			}
		}
	}
	return Matrix{Rows: rows, Cols: cols, Data: data}, value.ErrNone
}

func fnType(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	if args[0].IsRange {
		return value.Number(64)
	}
	switch args[0].AsScalar().Kind {
	case value.KindNumber, value.KindEmpty:
		return value.Number(1)
	case value.KindString:
		return value.Number(2)
	case value.KindBool:
		return value.Number(4)
	case value.KindError:
		return value.Number(16)
	default:
		return value.Number(1)
	}
}

func fnErrorType(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	v := args[0].AsScalar()
	if !v.IsError() {
		return value.Error(value.ErrNA)
	}
	switch v.Err {
	case value.ErrNull:
		return value.Number(1)
	case value.ErrDiv0:
		return value.Number(2)
	case value.ErrValue:
		return value.Number(3)
	case value.ErrRef:
		return value.Number(4)
	case value.ErrName:
		return value.Number(5)
	case value.ErrNum:
		return value.Number(6)
	case value.ErrNA:
		return value.Number(7)
	default:
		return value.Number(8)
	}
}

func fnIsEvenOdd(even bool) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		n, e := ToNumber(args[0].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		isEven := int64(math.Trunc(n))%2 == 0
		if even {
			return value.Bool(isEven)
		}
		return value.Bool(!isEven)
	}
}

func fnT(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	v := args[0].AsScalar()
	if v.Kind == value.KindString {
		return v
	}
	if v.IsError() {
		return v
	}
	return value.String("")
}

func fnClean(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r != 127 {
			b.WriteRune(r)
		}
	}
	return value.String(b.String())
}

func fnNumberValue(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	decSep := "."
	grpSep := ","
	if len(args) >= 2 && !args[1].Omitted {
		decSep, _ = ToString(args[1].AsScalar())
	}
	if len(args) == 3 && !args[2].Omitted {
		grpSep, _ = ToString(args[2].AsScalar())
	}
	cleaned := strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	if grpSep != "" {
		cleaned = strings.ReplaceAll(cleaned, grpSep, "")
	}
	if decSep != "" && decSep != "." {
		cleaned = strings.Replace(cleaned, decSep, ".", 1)
	}
	n, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return value.Error(value.ErrValue)
	}
	return value.Number(n)
}

func fnFixed(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	n, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	dec := 2
	if len(args) >= 2 && !args[1].Omitted {
		df, de := ToNumber(args[1].AsScalar())
		if de != value.ErrNone {
			return value.Error(de)
		}
		dec = int(math.Trunc(df))
	}
	noCommas := false
	if len(args) == 3 && !args[2].Omitted {
		b, be := ToBool(args[2].AsScalar())
		if be != value.ErrNone {
			return value.Error(be)
		}
		noCommas = b
	}
	rounded := value.ExcelRound(math.Abs(n), dec)
	digits := max(dec, 0)
	text := strconv.FormatFloat(rounded, 'f', digits, 64)
	if !noCommas {
		whole, frac, hasFrac := strings.Cut(text, ".")
		var b strings.Builder
		for i, c := range whole {
			if i > 0 && (len(whole)-i)%3 == 0 {
				b.WriteByte(',')
			}
			b.WriteRune(c)
		}
		text = b.String()
		if hasFrac {
			text += "." + frac
		}
	}
	if n < 0 && rounded != 0 {
		text = "-" + text
	}
	return value.String(text)
}

func fnUniChar(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	n, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	r := rune(math.Trunc(n))
	if r <= 0 || !utf8.ValidRune(r) {
		return value.Error(value.ErrValue)
	}
	return value.String(string(r))
}

func fnDateValue(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	if serial, ok := parseDateWords(s); ok {
		return value.Number(serial)
	}
	parsed := value.ParseUserInput(s)
	if parsed.IsDate {
		return value.Number(math.Floor(parsed.Value.Num))
	}
	return value.Error(value.ErrValue)
}

// parseDateWords reads dates written with month names ("March 15, 2024", "15-Mar-2024", "Mar 15").
func parseDateWords(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	layouts := []string{
		"2006/1/2", "2006-1-2",
		"January 2, 2006", "Jan 2, 2006", "January 2 2006", "Jan 2 2006", "2 January 2006", "2 Jan 2006",
		"2-Jan-2006", "2-Jan-06", "2-January-2006", "Monday, January 2, 2006", "January 2006", "Jan 2006",
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return math.Floor(DateToSerial(t)), true
		}
	}
	for _, l := range []string{"January 2", "Jan 2", "2 January", "2 Jan", "2-Jan"} { // current year
		if t, err := time.Parse(l, s); err == nil {
			return math.Floor(DateToSerial(time.Date(time.Now().Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC))), true
		}
	}
	return 0, false
}

func fnTimeValue(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	for _, layout := range []string{"15:04:05", "15:04", "3:04 PM", "3:04:05 PM"} {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			sec := float64(t.Hour()*3600 + t.Minute()*60 + t.Second())
			return value.Number(sec / 86400.0)
		}
	}
	return value.Error(value.ErrValue)
}

func fnWeekNum(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	serial, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	t := SerialToDate(serial)
	// return_type -> first day of the week (Excel: 1/17 Sunday, 2/11 Monday, 12..16 Tue..Sat, 21 ISO).
	start := time.Sunday
	if len(args) == 2 && !args[1].Omitted {
		rt, e := ToNumber(args[1].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		switch int(rt) {
		case 1, 17:
			start = time.Sunday
		case 2, 11:
			start = time.Monday
		case 12, 13, 14, 15, 16:
			start = time.Weekday(int(rt) - 10)
		case 21:
			_, week := t.ISOWeek()
			return value.Number(float64(week))
		default:
			return value.Error(value.ErrNum)
		}
	}
	jan1 := time.Date(t.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	offset := (int(jan1.Weekday()) - int(start) + 7) % 7
	return value.Number(float64((t.YearDay()+offset-1)/7 + 1))
}

func fnISOWeekNum(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	serial, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	_, week := SerialToDate(serial).ISOWeek()
	return value.Number(float64(week))
}

func fnYearFrac(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	s1, e1 := ToNumber(args[0].AsScalar())
	s2, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	basis := 0
	if len(args) == 3 && !args[2].Omitted {
		bf, e3 := ToNumber(args[2].AsScalar())
		if e3 != value.ErrNone {
			return value.Error(e3)
		}
		basis = int(math.Trunc(bf))
	}
	if basis < 0 || basis > 4 {
		return value.Error(value.ErrNum)
	}
	start := math.Floor(s1)
	end := math.Floor(s2)
	if start > end {
		start, end = end, start
	}
	t1, t2 := SerialToDate(start), SerialToDate(end)

	switch basis {
	case 0: // US (NASD) 30/360
		d1, m1, y1 := t1.Day(), int(t1.Month()), t1.Year()
		d2, m2, y2 := t2.Day(), int(t2.Month()), t2.Year()
		isEndFeb := func(t time.Time) bool {
			return t.Month() == time.February && t.AddDate(0, 0, 1).Month() == time.March
		}
		if isEndFeb(t1) && isEndFeb(t2) {
			d2 = 30
		}
		if isEndFeb(t1) || d1 == 31 {
			d1 = 30
		}
		if d2 == 31 && d1 == 30 {
			d2 = 30
		}
		days := float64((y2-y1)*360 + (m2-m1)*30 + (d2 - d1))
		return value.Number(days / 360.0)
	case 1: // Actual/actual
		actualDays := end - start
		if t1.Year() == t2.Year() {
			den := 365.0
			if isLeapYear(t1.Year()) {
				den = 366.0
			}
			return value.Number(actualDays / den)
		}
		if t2.Year() == t1.Year()+1 && (t2.Month() < t1.Month() || (t2.Month() == t1.Month() && t2.Day() <= t1.Day())) {
			den := 365.0
			if (isLeapYear(t1.Year()) && (t1.Month() <= 2)) || (isLeapYear(t2.Year()) && (t2.Month() > 2 || (t2.Month() == 2 && t2.Day() == 29))) {
				den = 366.0
			}
			return value.Number(actualDays / den)
		}
		years := t2.Year() - t1.Year() + 1
		totalDays := 0.0
		for y := t1.Year(); y <= t2.Year(); y++ {
			if isLeapYear(y) {
				totalDays += 366
			} else {
				totalDays += 365
			}
		}
		avgYear := totalDays / float64(years)
		return value.Number(actualDays / avgYear)
	case 2: // Actual/360
		return value.Number((end - start) / 360.0)
	case 3: // Actual/365
		return value.Number((end - start) / 365.0)
	case 4: // European 30/360
		d1, m1, y1 := min(30, t1.Day()), int(t1.Month()), t1.Year()
		d2, m2, y2 := min(30, t2.Day()), int(t2.Month()), t2.Year()
		days := float64((y2-y1)*360 + (m2-m1)*30 + (d2 - d1))
		return value.Number(days / 360.0)
	default:
		return value.Error(value.ErrNum)
	}
}

func isLeapYear(y int) bool {
	return (y%4 == 0 && y%100 != 0) || y%400 == 0
}

func fnDays360(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	s1, e1 := ToNumber(args[0].AsScalar())
	s2, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	t1, t2 := SerialToDate(s1), SerialToDate(s2)
	d1, d2 := min(30, t1.Day()), min(30, t2.Day())
	return value.Number(float64((t2.Year()-t1.Year())*360 + int(t2.Month()-t1.Month())*30 + (d2 - d1)))
}

func fnIPMT(ctx Context, args []Arg) value.Value {
	if len(args) < 4 || len(args) > 6 {
		return value.Error(value.ErrValue)
	}
	rate, e1 := ToNumber(args[0].AsScalar())
	per, e2 := ToNumber(args[1].AsScalar())
	nper, e3 := ToNumber(args[2].AsScalar())
	pv, e4 := ToNumber(args[3].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone || e4 != value.ErrNone || per < 1 || per > nper {
		return value.Error(value.ErrNum)
	}
	pmtVal := fnPMT(ctx, []Arg{args[0], args[2], args[3]})
	if pmtVal.IsError() {
		return pmtVal
	}
	bal := pv
	for p := 1; p < int(math.Trunc(per)); p++ {
		bal = bal*(1+rate) + pmtVal.Num
	}
	return value.Number(-bal * rate)
}

func fnPPMT(ctx Context, args []Arg) value.Value {
	if len(args) < 4 || len(args) > 6 {
		return value.Error(value.ErrValue)
	}
	pmt := fnPMT(ctx, []Arg{args[0], args[2], args[3]})
	ipmt := fnIPMT(ctx, args)
	if pmt.IsError() {
		return pmt
	}
	if ipmt.IsError() {
		return ipmt
	}
	return value.Number(pmt.Num - ipmt.Num)
}

func fnCumIPMT(ctx Context, args []Arg) value.Value {
	if len(args) != 6 {
		return value.Error(value.ErrValue)
	}
	startP, _ := ToNumber(args[3].AsScalar())
	endP, _ := ToNumber(args[4].AsScalar())
	var sum float64
	for p := int(math.Trunc(startP)); p <= int(math.Trunc(endP)); p++ {
		v := fnIPMT(ctx, []Arg{args[0], {Scalar: value.Number(float64(p))}, args[1], args[2]})
		if v.IsError() {
			return v
		}
		sum += v.Num
	}
	return value.Number(sum)
}

func fnCumPrinc(ctx Context, args []Arg) value.Value {
	if len(args) != 6 {
		return value.Error(value.ErrValue)
	}
	startP, _ := ToNumber(args[3].AsScalar())
	endP, _ := ToNumber(args[4].AsScalar())
	var sum float64
	for p := int(math.Trunc(startP)); p <= int(math.Trunc(endP)); p++ {
		v := fnPPMT(ctx, []Arg{args[0], {Scalar: value.Number(float64(p))}, args[1], args[2]})
		if v.IsError() {
			return v
		}
		sum += v.Num
	}
	return value.Number(sum)
}

func fnMIRR(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	flows, e1 := collectNumbers(args[:1])
	finRate, e2 := ToNumber(args[1].AsScalar())
	reinvRate, e3 := ToNumber(args[2].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone || len(flows) < 2 {
		return value.Error(value.ErrDiv0)
	}
	n := float64(len(flows) - 1)
	var fvPos, pvNeg float64
	for i, cf := range flows {
		if cf >= 0 {
			fvPos += cf * math.Pow(1+reinvRate, n-float64(i))
		} else {
			pvNeg += cf / math.Pow(1+finRate, float64(i))
		}
	}
	if pvNeg == 0 || fvPos == 0 {
		return value.Error(value.ErrDiv0)
	}
	return value.Number(math.Pow(-fvPos/pvNeg, 1/n) - 1)
}

func fnEffect(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	nom, e1 := ToNumber(args[0].AsScalar())
	npery, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || nom <= 0 || npery < 1 {
		return value.Error(value.ErrNum)
	}
	n := math.Trunc(npery)
	return value.Number(math.Pow(1+nom/n, n) - 1)
}

func fnNominal(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	eff, e1 := ToNumber(args[0].AsScalar())
	npery, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || eff <= 0 || npery < 1 {
		return value.Error(value.ErrNum)
	}
	n := math.Trunc(npery)
	return value.Number(n * (math.Pow(1+eff, 1/n) - 1))
}

func fnDDB(_ Context, args []Arg) value.Value {
	if len(args) < 4 || len(args) > 5 {
		return value.Error(value.ErrValue)
	}
	cost, _ := ToNumber(args[0].AsScalar())
	salvage, _ := ToNumber(args[1].AsScalar())
	life, _ := ToNumber(args[2].AsScalar())
	period, _ := ToNumber(args[3].AsScalar())
	factor := 2.0
	if len(args) == 5 && !args[4].Omitted {
		factor, _ = ToNumber(args[4].AsScalar())
	}
	if life <= 0 || period < 1 || period > life {
		return value.Error(value.ErrNum)
	}
	book := cost
	var dep float64
	for p := 1; p <= int(math.Trunc(period)); p++ {
		dep = math.Min(book*factor/life, book-salvage)
		if dep < 0 {
			dep = 0
		}
		book -= dep
	}
	return value.Number(dep)
}

func fnSYD(_ Context, args []Arg) value.Value {
	if len(args) != 4 {
		return value.Error(value.ErrValue)
	}
	cost, _ := ToNumber(args[0].AsScalar())
	salvage, _ := ToNumber(args[1].AsScalar())
	life, _ := ToNumber(args[2].AsScalar())
	per, _ := ToNumber(args[3].AsScalar())
	if life <= 0 || per < 1 || per > life {
		return value.Error(value.ErrNum)
	}
	return value.Number((cost - salvage) * (life - per + 1) * 2 / (life * (life + 1)))
}

func linearRegression(ysArg, xsArg Arg) (slope, intercept, rsq float64, errCode value.ErrorCode) {
	if !ysArg.IsRange || !xsArg.IsRange {
		return 0, 0, 0, value.ErrValue
	}
	yd, xd := ysArg.Matrix.Data, xsArg.Matrix.Data
	if len(yd) != len(xd) {
		return 0, 0, 0, value.ErrNA
	}
	var xs, ys []float64
	for i := range xd {
		if xd[i].Kind == value.KindNumber && yd[i].Kind == value.KindNumber {
			xs = append(xs, xd[i].Num)
			ys = append(ys, yd[i].Num)
		}
	}
	if len(xs) < 2 {
		return 0, 0, 0, value.ErrDiv0
	}
	var mx, my float64
	for i := range xs {
		mx += xs[i]
		my += ys[i]
	}
	mx /= float64(len(xs))
	my /= float64(len(ys))
	var sxy, sxx, syy float64
	for i := range xs {
		dx, dy := xs[i]-mx, ys[i]-my
		sxy += dx * dy
		sxx += dx * dx
		syy += dy * dy
	}
	if sxx == 0 {
		return 0, 0, 0, value.ErrDiv0
	}
	slope = sxy / sxx
	intercept = my - slope*mx
	if syy > 0 {
		r := sxy / math.Sqrt(sxx*syy)
		rsq = r * r
	}
	return slope, intercept, rsq, value.ErrNone
}

func fnSlope(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	s, _, _, e := linearRegression(args[0], args[1])
	if e != value.ErrNone {
		return value.Error(e)
	}
	return value.Number(s)
}

func fnIntercept(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	_, b, _, e := linearRegression(args[0], args[1])
	if e != value.ErrNone {
		return value.Error(e)
	}
	return value.Number(b)
}

func fnRSQ(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	_, _, rsq, e := linearRegression(args[0], args[1])
	if e != value.ErrNone {
		return value.Error(e)
	}
	return value.Number(rsq)
}

func fnForecastLinear(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	x, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	s, b, _, e2 := linearRegression(args[1], args[2])
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	return value.Number(b + s*x)
}

func fnRankAvg(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	target, e1 := ToNumber(args[0].AsScalar())
	nums, e2 := collectNumbers(args[1:2])
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	asc := false
	if len(args) == 3 && !args[2].Omitted {
		o, _ := ToNumber(args[2].AsScalar())
		asc = o != 0
	}
	better, equal := 0, 0
	for _, n := range nums {
		if n == target {
			equal++
		} else if (!asc && n > target) || (asc && n < target) {
			better++
		}
	}
	if equal == 0 {
		return value.Error(value.ErrNA)
	}
	return value.Number(float64(better) + float64(equal+1)/2.0)
}

func fnAveDev(_ Context, args []Arg) value.Value {
	nums, e := collectNumbers(args)
	if e != value.ErrNone || len(nums) == 0 {
		return value.Error(value.ErrNum)
	}
	var mean float64
	for _, n := range nums {
		mean += n
	}
	mean /= float64(len(nums))
	var dev float64
	for _, n := range nums {
		dev += math.Abs(n - mean)
	}
	return value.Number(dev / float64(len(nums)))
}

func fnGeoMean(_ Context, args []Arg) value.Value {
	nums, e := collectNumbers(args)
	if e != value.ErrNone || len(nums) == 0 {
		return value.Error(value.ErrNum)
	}
	var logSum float64
	for _, n := range nums {
		if n <= 0 {
			return value.Error(value.ErrNum)
		}
		logSum += math.Log(n)
	}
	return value.Number(math.Exp(logSum / float64(len(nums))))
}

func fnHarMean(_ Context, args []Arg) value.Value {
	nums, e := collectNumbers(args)
	if e != value.ErrNone || len(nums) == 0 {
		return value.Error(value.ErrNum)
	}
	var invSum float64
	for _, n := range nums {
		if n <= 0 {
			return value.Error(value.ErrNum)
		}
		invSum += 1 / n
	}
	return value.Number(float64(len(nums)) / invSum)
}

func normCDF(z float64) float64 {
	return 0.5 * math.Erfc(-z/math.Sqrt2)
}

func normPDF(z float64) float64 {
	return math.Exp(-0.5*z*z) / math.Sqrt(2*math.Pi)
}

func fnNormSDist(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	z, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	cum := true
	if len(args) == 2 && !args[1].Omitted {
		cum, _ = ToBool(args[1].AsScalar())
	}
	if cum {
		return value.Number(normCDF(z))
	}
	return value.Number(normPDF(z))
}

func fnNormDist(_ Context, args []Arg) value.Value {
	if len(args) != 4 {
		return value.Error(value.ErrValue)
	}
	x, _ := ToNumber(args[0].AsScalar())
	mean, _ := ToNumber(args[1].AsScalar())
	sd, _ := ToNumber(args[2].AsScalar())
	cum, _ := ToBool(args[3].AsScalar())
	if sd <= 0 {
		return value.Error(value.ErrNum)
	}
	z := (x - mean) / sd
	if cum {
		return value.Number(normCDF(z))
	}
	return value.Number(normPDF(z) / sd)
}

func invNormCDF(p float64) float64 {
	// Acklam's rational approximation (accurate to ~1e-9).
	lo, hi := -10.0, 10.0
	for i := 0; i < 64; i++ {
		mid := (lo + hi) / 2
		if normCDF(mid) < p {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

func fnNormSInv(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	p, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone || p <= 0 || p >= 1 {
		return value.Error(value.ErrNum)
	}
	return value.Number(invNormCDF(p))
}

func fnNormInv(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	p, _ := ToNumber(args[0].AsScalar())
	mean, _ := ToNumber(args[1].AsScalar())
	sd, _ := ToNumber(args[2].AsScalar())
	if p <= 0 || p >= 1 || sd <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number(mean + sd*invNormCDF(p))
}

func fnConvert(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	n, e1 := ToNumber(args[0].AsScalar())
	fromU, e2 := ToString(args[1].AsScalar())
	toU, e3 := ToString(args[2].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	// Temperature special cases
	if (fromU == "C" || fromU == "F" || fromU == "K") && (toU == "C" || toU == "F" || toU == "K") {
		var c float64
		switch fromU {
		case "C":
			c = n
		case "F":
			c = (n - 32) * 5 / 9
		case "K":
			c = n - 273.15
		}
		switch toU {
		case "C":
			return value.Number(c)
		case "F":
			return value.Number(c*9/5 + 32)
		case "K":
			return value.Number(c + 273.15)
		}
	}
	groups := []map[string]float64{
		{"m": 1, "km": 1000, "cm": 0.01, "mm": 0.001, "in": 0.0254, "ft": 0.3048, "mi": 1609.344},
		{"g": 1, "kg": 1000, "mg": 0.001, "lbm": 453.59237, "ozm": 28.349523125},
		{"sec": 1, "mn": 60, "hr": 3600, "day": 86400},
		{"l": 1, "ml": 0.001, "gal": 3.785411784},
	}
	for _, g := range groups {
		f1, ok1 := g[fromU]
		f2, ok2 := g[toU]
		if ok1 && ok2 {
			return value.Number(n * f1 / f2)
		}
	}
	return value.Error(value.ErrNA)
}

func fnDecToBase(base int) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) < 1 || len(args) > 2 {
			return value.Error(value.ErrValue)
		}
		nf, e := ToNumber(args[0].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		s := strings.ToUpper(strconv.FormatInt(int64(math.Trunc(nf)), base))
		if len(args) == 2 && !args[1].Omitted {
			pf, _ := ToNumber(args[1].AsScalar())
			places := int(math.Trunc(pf))
			if places > len(s) {
				s = strings.Repeat("0", places-len(s)) + s
			}
		}
		return value.String(s)
	}
}

func fnBaseToDec(base int) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		s, e := ToString(args[0].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		v, err := strconv.ParseInt(strings.TrimSpace(s), base, 64)
		if err != nil {
			return value.Error(value.ErrNum)
		}
		return value.Number(float64(v))
	}
}

var _ = fmt.Sprintf
var _ = unicode.IsLetter
