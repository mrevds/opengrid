package funcs

import (
	"math"
	"math/rand/v2"

	"opengrid/internal/core/value"
)

func registerMath(r *Registry) {
	r.Register("SUM", fnSum)
	r.Register("SUMIF", fnSumIf)
	r.Register("PRODUCT", fnProduct)
	r.Register("ABS", fnUnaryMath(math.Abs))
	r.Register("SQRT", fnSqrt)
	r.Register("SIGN", fnSign)
	r.Register("INT", fnUnaryMath(math.Floor))
	r.Register("ROUND", fnRound)
	r.Register("ROUNDUP", fnRoundUp)
	r.Register("ROUNDDOWN", fnRoundDown)
	r.Register("MOD", fnMod)
	r.Register("POWER", fnPower)
	r.Register("PI", func(_ Context, _ []Arg) value.Value { return value.Number(math.Pi) })
	r.Register("SIN", fnUnaryMath(math.Sin))
	r.Register("COS", fnUnaryMath(math.Cos))
	r.Register("TAN", fnUnaryMath(math.Tan))
	r.Register("LN", fnLn)
	r.Register("LOG10", fnLog10)
	r.Register("LOG", fnLog)
	r.Register("EXP", fnUnaryMath(math.Exp))
	r.Register("CEILING", fnCeiling)
	r.Register("FLOOR", fnFloor)
	r.Register("RAND", func(_ Context, _ []Arg) value.Value { return value.Number(rand.Float64()) })
	r.Register("RANDBETWEEN", fnRandBetween)
}

func fnSum(_ Context, args []Arg) value.Value {
	var sum float64
	for _, arg := range args {
		if arg.IsRange {
			for _, v := range arg.Matrix.Data {
				if v.Kind == value.KindError {
					return v
				}
				if v.Kind == value.KindNumber {
					sum += v.Num
				}
			}
		} else if !arg.Omitted {
			if arg.CellRef != nil {
				if arg.Scalar.Kind == value.KindError {
					return arg.Scalar
				}
				if arg.Scalar.Kind == value.KindNumber {
					sum += arg.Scalar.Num
				}
				continue
			}
			n, errCode := ToNumber(arg.Scalar)
			if errCode != value.ErrNone {
				return value.Error(errCode)
			}
			sum += n
		}
	}
	return value.Number(sum)
}

func fnSumIf(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	if !args[0].IsRange {
		return value.Error(value.ErrValue)
	}
	crit := args[1].AsScalar()
	if crit.IsError() {
		return crit
	}
	critMat := args[0].Matrix
	sumMat := critMat
	if len(args) == 3 && !args[2].Omitted {
		if !args[2].IsRange {
			return value.Error(value.ErrValue)
		}
		sumMat = args[2].Matrix
	}

	var total float64
	for r := 0; r < critMat.Rows; r++ {
		for c := 0; c < critMat.Cols; c++ {
			if MatchCriteria(critMat.At(r, c), crit) {
				sv := sumMat.At(r, c)
				if sv.Kind == value.KindNumber {
					total += sv.Num
				}
			}
		}
	}
	return value.Number(total)
}

func fnProduct(_ Context, args []Arg) value.Value {
	prod := 1.0
	hasAny := false
	for _, arg := range args {
		if arg.IsRange {
			for _, v := range arg.Matrix.Data {
				if v.Kind == value.KindError {
					return v
				}
				if v.Kind == value.KindNumber {
					prod *= v.Num
					hasAny = true
				}
			}
		} else if !arg.Omitted {
			if arg.CellRef != nil {
				if arg.Scalar.Kind == value.KindError {
					return arg.Scalar
				}
				if arg.Scalar.Kind == value.KindNumber {
					prod *= arg.Scalar.Num
					hasAny = true
				}
				continue
			}
			n, errCode := ToNumber(arg.Scalar)
			if errCode != value.ErrNone {
				return value.Error(errCode)
			}
			prod *= n
			hasAny = true
		}
	}
	if !hasAny {
		return value.Number(0)
	}
	return value.Number(prod)
}

func fnUnaryMath(op func(float64) float64) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		n, errCode := ToNumber(args[0].AsScalar())
		if errCode != value.ErrNone {
			return value.Error(errCode)
		}
		return value.Number(op(n))
	}
}

func fnSqrt(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	n, errCode := ToNumber(args[0].AsScalar())
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	if n < 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Sqrt(n))
}

func fnSign(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	n, errCode := ToNumber(args[0].AsScalar())
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	if n > 0 {
		return value.Number(1)
	}
	if n < 0 {
		return value.Number(-1)
	}
	return value.Number(0)
}

func fnRound(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	n, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	digits, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	return value.Number(value.ExcelRound(n, int(math.Trunc(digits))))
}

func fnRoundUp(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	n, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	digits, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	factor := math.Pow(10, math.Trunc(digits))
	scaled := n * factor
	if n >= 0 {
		return value.Number(math.Ceil(scaled) / factor)
	}
	return value.Number(math.Floor(scaled) / factor)
}

func fnRoundDown(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	n, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	digits, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	factor := math.Pow(10, math.Trunc(digits))
	return value.Number(math.Trunc(n*factor) / factor)
}

func fnMod(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	n, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	d, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	if d == 0 {
		return value.Error(value.ErrDiv0)
	}
	// Excel MOD has the same sign as the divisor: n - d*floor(n/d).
	return value.Number(n - d*math.Floor(n/d))
}

func fnPower(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	base, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	exp, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	if base == 0 && exp == 0 {
		return value.Error(value.ErrNum)
	}
	if base == 0 && exp < 0 {
		return value.Error(value.ErrDiv0)
	}
	r := math.Pow(base, exp)
	if math.IsNaN(r) || math.IsInf(r, 0) {
		return value.Error(value.ErrNum)
	}
	return value.Number(r)
}

func fnLn(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	n, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	if n <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Log(n))
}

func fnLog10(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	n, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	if n <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Log10(n))
}

func fnLog(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	n, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	base := 10.0
	if len(args) == 2 && !args[1].Omitted {
		var e2 value.ErrorCode
		base, e2 = ToNumber(args[1].AsScalar())
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
	}
	if n <= 0 || base <= 0 || base == 1 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Log(n) / math.Log(base))
}

func fnCeiling(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	n, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	sig, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	if sig == 0 {
		return value.Number(0)
	}
	return value.Number(math.Ceil(n/sig) * sig)
}

func fnFloor(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	n, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	sig, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	if sig == 0 {
		return value.Error(value.ErrDiv0)
	}
	return value.Number(math.Floor(n/sig) * sig)
}

func fnRandBetween(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	lo, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	hi, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	low := int(math.Ceil(lo))
	high := int(math.Floor(hi))
	if low > high {
		return value.Error(value.ErrNum)
	}
	return value.Number(float64(low + rand.IntN(high-low+1)))
}
