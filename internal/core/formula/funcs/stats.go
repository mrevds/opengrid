package funcs

import (
	"math"
	"slices"

	"opengrid/internal/core/value"
)

func registerStats(r *Registry) {
	r.Register("AVERAGE", fnAverage)
	r.Register("AVERAGEIF", fnAverageIf)
	r.Register("COUNT", fnCount)
	r.Register("COUNTA", fnCountA)
	r.Register("COUNTBLANK", fnCountBlank)
	r.Register("COUNTIF", fnCountIf)
	r.Register("MIN", fnMin)
	r.Register("MAX", fnMax)
	r.Register("MEDIAN", fnMedian)
	r.Register("LARGE", fnLarge)
	r.Register("SMALL", fnSmall)
	r.Register("STDEV.S", fnStdev(true))
	r.Register("STDEV", fnStdev(true))
	r.Register("STDEV.P", fnStdev(false))
	r.Register("VAR.S", fnVar(true))
	r.Register("VAR.P", fnVar(false))
}

func collectNumbers(args []Arg) ([]float64, value.ErrorCode) {
	var nums []float64
	for _, arg := range args {
		if arg.IsRange {
			for _, v := range arg.Matrix.Data {
				if v.Kind == value.KindError {
					return nil, v.Err
				}
				if v.Kind == value.KindNumber {
					nums = append(nums, v.Num)
				}
			}
		} else if !arg.Omitted {
			if arg.CellRef != nil {
				if arg.Scalar.Kind == value.KindError {
					return nil, arg.Scalar.Err
				}
				if arg.Scalar.Kind == value.KindNumber {
					nums = append(nums, arg.Scalar.Num)
				}
				continue
			}
			n, errCode := ToNumber(arg.Scalar)
			if errCode != value.ErrNone {
				return nil, errCode
			}
			nums = append(nums, n)
		}
	}
	return nums, value.ErrNone
}

func fnAverage(_ Context, args []Arg) value.Value {
	nums, errCode := collectNumbers(args)
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	if len(nums) == 0 {
		return value.Error(value.ErrDiv0)
	}
	var sum float64
	for _, n := range nums {
		sum += n
	}
	return value.Number(sum / float64(len(nums)))
}

func fnAverageIf(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 || !args[0].IsRange {
		return value.Error(value.ErrValue)
	}
	crit := args[1].AsScalar()
	if crit.IsError() {
		return crit
	}
	critMat := args[0].Matrix
	avgMat := critMat
	if len(args) == 3 && !args[2].Omitted {
		if !args[2].IsRange {
			return value.Error(value.ErrValue)
		}
		avgMat = args[2].Matrix
	}
	var sum float64
	var cnt int
	for r := 0; r < critMat.Rows; r++ {
		for c := 0; c < critMat.Cols; c++ {
			if MatchCriteria(critMat.At(r, c), crit) {
				v := avgMat.At(r, c)
				if v.Kind == value.KindNumber {
					sum += v.Num
					cnt++
				}
			}
		}
	}
	if cnt == 0 {
		return value.Error(value.ErrDiv0)
	}
	return value.Number(sum / float64(cnt))
}

func fnCount(_ Context, args []Arg) value.Value {
	var cnt float64
	for _, arg := range args {
		if arg.IsRange {
			for _, v := range arg.Matrix.Data {
				if v.Kind == value.KindNumber {
					cnt++
				}
			}
		} else if !arg.Omitted {
			if arg.CellRef != nil {
				if arg.Scalar.Kind == value.KindNumber {
					cnt++
				}
				continue
			}
			if _, errCode := ToNumber(arg.Scalar); errCode == value.ErrNone {
				cnt++
			}
		}
	}
	return value.Number(cnt)
}

func fnCountA(_ Context, args []Arg) value.Value {
	var cnt float64
	for _, arg := range args {
		arg.EachValue(func(v value.Value) bool {
			if v.Kind != value.KindEmpty {
				cnt++
			}
			return true
		})
	}
	return value.Number(cnt)
}

func fnCountBlank(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	var cnt float64
	args[0].EachValue(func(v value.Value) bool {
		if v.Kind == value.KindEmpty || (v.Kind == value.KindString && v.Str == "") {
			cnt++
		}
		return true
	})
	return value.Number(cnt)
}

func fnCountIf(_ Context, args []Arg) value.Value {
	if len(args) != 2 || !args[0].IsRange {
		return value.Error(value.ErrValue)
	}
	crit := args[1].AsScalar()
	var cnt float64
	for _, v := range args[0].Matrix.Data {
		if MatchCriteria(v, crit) {
			cnt++
		}
	}
	return value.Number(cnt)
}

func fnMin(_ Context, args []Arg) value.Value {
	nums, errCode := collectNumbers(args)
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	if len(nums) == 0 {
		return value.Number(0)
	}
	m := nums[0]
	for _, n := range nums[1:] {
		if n < m {
			m = n
		}
	}
	return value.Number(m)
}

func fnMax(_ Context, args []Arg) value.Value {
	nums, errCode := collectNumbers(args)
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	if len(nums) == 0 {
		return value.Number(0)
	}
	m := nums[0]
	for _, n := range nums[1:] {
		if n > m {
			m = n
		}
	}
	return value.Number(m)
}

func fnMedian(_ Context, args []Arg) value.Value {
	nums, errCode := collectNumbers(args)
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	if len(nums) == 0 {
		return value.Error(value.ErrNum)
	}
	slices.Sort(nums)
	mid := len(nums) / 2
	if len(nums)%2 == 1 {
		return value.Number(nums[mid])
	}
	return value.Number((nums[mid-1] + nums[mid]) / 2.0)
}

func fnLarge(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	nums, errCode := collectNumbers(args[:1])
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	kf, e := ToNumber(args[1].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	k := int(math.Trunc(kf))
	if k < 1 || k > len(nums) {
		return value.Error(value.ErrNum)
	}
	slices.Sort(nums)
	return value.Number(nums[len(nums)-k])
}

func fnSmall(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	nums, errCode := collectNumbers(args[:1])
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	kf, e := ToNumber(args[1].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	k := int(math.Trunc(kf))
	if k < 1 || k > len(nums) {
		return value.Error(value.ErrNum)
	}
	slices.Sort(nums)
	return value.Number(nums[k-1])
}

func variance(args []Arg, sample bool) (float64, value.ErrorCode) {
	nums, errCode := collectNumbers(args)
	if errCode != value.ErrNone {
		return 0, errCode
	}
	minLen := 1
	if sample {
		minLen = 2
	}
	if len(nums) < minLen {
		return 0, value.ErrDiv0
	}
	var mean float64
	for _, n := range nums {
		mean += n
	}
	mean /= float64(len(nums))

	var sumSq float64
	for _, n := range nums {
		d := n - mean
		sumSq += d * d
	}
	denom := float64(len(nums))
	if sample {
		denom--
	}
	return sumSq / denom, value.ErrNone
}

func fnVar(sample bool) Fn {
	return func(_ Context, args []Arg) value.Value {
		v, errCode := variance(args, sample)
		if errCode != value.ErrNone {
			return value.Error(errCode)
		}
		return value.Number(v)
	}
}

func fnStdev(sample bool) Fn {
	return func(_ Context, args []Arg) value.Value {
		v, errCode := variance(args, sample)
		if errCode != value.ErrNone {
			return value.Error(errCode)
		}
		return value.Number(math.Sqrt(v))
	}
}
