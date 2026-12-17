package funcs

import (
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"opengrid/internal/core/value"
)

// ArrayFn is a formula function that produces a 2D dynamic array (spilling onto neighboring cells).
type ArrayFn func(ctx Context, args []Arg) (Matrix, value.ErrorCode)

func registerAdvanced(r *Registry) {
	// Multi-criteria aggregates
	r.Register("SUMIFS", fnSumIfs)
	r.Register("COUNTIFS", fnCountIfs)
	r.Register("AVERAGEIFS", fnAverageIfs)

	// Financial
	r.Register("PMT", fnPMT)
	r.Register("FV", fnFV)
	r.Register("PV", fnPV)
	r.Register("NPV", fnNPV)
	r.Register("IRR", fnIRR)

	// Dates
	r.Register("DATEDIF", fnDateDif)
	r.Register("NETWORKDAYS", fnNetworkDays)

	// Stats
	r.Register("RANK", fnRank)
	r.Register("PERCENTILE", fnPercentile)
	r.Register("CORREL", fnCorrel)

	// Dynamic Array functions
	r.RegisterArray("FILTER", fnArrayFilter)
	r.RegisterArray("UNIQUE", fnArrayUnique)
	r.RegisterArray("SORT", fnArraySort)
	r.RegisterArray("SEQUENCE", fnArraySequence)
	r.RegisterArray("VSTACK", fnArrayVStack)
	r.RegisterArray("HSTACK", fnArrayHStack)
	r.RegisterArray("TAKE", fnArrayTake)
	r.RegisterArray("DROP", fnArrayDrop)
	r.RegisterArray("TEXTSPLIT", fnArrayTextSplit)
}

func fnSumIfs(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args)%2 == 0 || !args[0].IsRange {
		return value.Error(value.ErrValue)
	}
	sumMat := args[0].Matrix
	pairs := (len(args) - 1) / 2
	for p := 0; p < pairs; p++ {
		if !args[1+p*2].IsRange {
			return value.Error(value.ErrValue)
		}
		m := args[1+p*2].Matrix
		if m.Rows != sumMat.Rows || m.Cols != sumMat.Cols {
			return value.Error(value.ErrValue)
		}
	}
	var total float64
	for r := 0; r < sumMat.Rows; r++ {
		for c := 0; c < sumMat.Cols; c++ {
			ok := true
			for p := 0; p < pairs; p++ {
				if !MatchCriteria(args[1+p*2].Matrix.At(r, c), args[2+p*2].AsScalar()) {
					ok = false
					break
				}
			}
			if ok {
				if v := sumMat.At(r, c); v.Kind == value.KindNumber {
					total += v.Num
				}
			}
		}
	}
	return value.Number(total)
}

func fnCountIfs(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args)%2 != 0 || !args[0].IsRange {
		return value.Error(value.ErrValue)
	}
	base := args[0].Matrix
	pairs := len(args) / 2
	for p := 1; p < pairs; p++ {
		if !args[p*2].IsRange || args[p*2].Matrix.Rows != base.Rows || args[p*2].Matrix.Cols != base.Cols {
			return value.Error(value.ErrValue)
		}
	}
	var count float64
	for r := 0; r < base.Rows; r++ {
		for c := 0; c < base.Cols; c++ {
			ok := true
			for p := 0; p < pairs; p++ {
				if !MatchCriteria(args[p*2].Matrix.At(r, c), args[p*2+1].AsScalar()) {
					ok = false
					break
				}
			}
			if ok {
				count++
			}
		}
	}
	return value.Number(count)
}

func fnAverageIfs(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args)%2 == 0 || !args[0].IsRange {
		return value.Error(value.ErrValue)
	}
	avgMat := args[0].Matrix
	pairs := (len(args) - 1) / 2
	for p := 0; p < pairs; p++ {
		if !args[1+p*2].IsRange || args[1+p*2].Matrix.Rows != avgMat.Rows || args[1+p*2].Matrix.Cols != avgMat.Cols {
			return value.Error(value.ErrValue)
		}
	}
	var sum float64
	var cnt int
	for r := 0; r < avgMat.Rows; r++ {
		for c := 0; c < avgMat.Cols; c++ {
			ok := true
			for p := 0; p < pairs; p++ {
				if !MatchCriteria(args[1+p*2].Matrix.At(r, c), args[2+p*2].AsScalar()) {
					ok = false
					break
				}
			}
			if ok {
				if v := avgMat.At(r, c); v.Kind == value.KindNumber {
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

func fnPMT(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 5 {
		return value.Error(value.ErrValue)
	}
	rate, e1 := ToNumber(args[0].AsScalar())
	nper, e2 := ToNumber(args[1].AsScalar())
	pv, e3 := ToNumber(args[2].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	fv := 0.0
	if len(args) >= 4 && !args[3].Omitted {
		fv, _ = ToNumber(args[3].AsScalar())
	}
	payType := 0.0
	if len(args) == 5 && !args[4].Omitted {
		payType, _ = ToNumber(args[4].AsScalar())
	}
	if nper == 0 {
		return value.Error(value.ErrNum)
	}
	if rate == 0 {
		return value.Number(-(pv + fv) / nper)
	}
	pvif := math.Pow(1+rate, nper)
	pmt := rate / (pvif - 1) * -(pv*pvif + fv)
	if payType != 0 {
		pmt /= 1 + rate
	}
	return value.Number(pmt)
}

func fnFV(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 5 {
		return value.Error(value.ErrValue)
	}
	rate, e1 := ToNumber(args[0].AsScalar())
	nper, e2 := ToNumber(args[1].AsScalar())
	pmt, e3 := ToNumber(args[2].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	pv := 0.0
	if len(args) >= 4 && !args[3].Omitted {
		pv, _ = ToNumber(args[3].AsScalar())
	}
	payType := 0.0
	if len(args) == 5 && !args[4].Omitted {
		payType, _ = ToNumber(args[4].AsScalar())
	}
	if rate == 0 {
		return value.Number(-(pv + pmt*nper))
	}
	factor := math.Pow(1+rate, nper)
	return value.Number(-(pv*factor + pmt*(1+rate*payType)*(factor-1)/rate))
}

func fnPV(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 5 {
		return value.Error(value.ErrValue)
	}
	rate, e1 := ToNumber(args[0].AsScalar())
	nper, e2 := ToNumber(args[1].AsScalar())
	pmt, e3 := ToNumber(args[2].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	fv := 0.0
	if len(args) >= 4 && !args[3].Omitted {
		fv, _ = ToNumber(args[3].AsScalar())
	}
	payType := 0.0
	if len(args) == 5 && !args[4].Omitted {
		payType, _ = ToNumber(args[4].AsScalar())
	}
	if rate == 0 {
		return value.Number(-(fv + pmt*nper))
	}
	factor := math.Pow(1+rate, nper)
	return value.Number(-(fv + pmt*(1+rate*payType)*(factor-1)/rate) / factor)
}

func fnNPV(_ Context, args []Arg) value.Value {
	if len(args) < 2 {
		return value.Error(value.ErrValue)
	}
	rate, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	flows, e2 := collectNumbers(args[1:])
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	var npv float64
	for i, cf := range flows {
		npv += cf / math.Pow(1+rate, float64(i+1))
	}
	return value.Number(npv)
}

func fnIRR(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	flows, e := collectNumbers(args[:1])
	if e != value.ErrNone || len(flows) < 2 {
		return value.Error(value.ErrNum)
	}
	guess := 0.1
	if len(args) == 2 && !args[1].Omitted {
		guess, _ = ToNumber(args[1].AsScalar())
	}
	rate := guess
	for iter := 0; iter < 100; iter++ {
		var f, df float64
		for i, cf := range flows {
			t := float64(i)
			denom := math.Pow(1+rate, t)
			f += cf / denom
			if i > 0 {
				df -= t * cf / (denom * (1 + rate))
			}
		}
		if math.Abs(f) < 1e-9 {
			return value.Number(rate)
		}
		if math.Abs(df) < 1e-12 {
			break
		}
		rate -= f / df
	}
	return value.Error(value.ErrNum)
}

func fnDateDif(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	s1, e1 := ToNumber(args[0].AsScalar())
	s2, e2 := ToNumber(args[1].AsScalar())
	unit, e3 := ToString(args[2].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	if s1 > s2 {
		return value.Error(value.ErrNum)
	}
	d1 := SerialToDate(math.Floor(s1))
	d2 := SerialToDate(math.Floor(s2))
	switch strings.ToUpper(strings.TrimSpace(unit)) {
	case "D":
		return value.Number(math.Floor(s2) - math.Floor(s1))
	case "Y":
		years := d2.Year() - d1.Year()
		if d2.Month() < d1.Month() || (d2.Month() == d1.Month() && d2.Day() < d1.Day()) {
			years--
		}
		return value.Number(float64(years))
	case "M":
		months := (d2.Year()-d1.Year())*12 + int(d2.Month()-d1.Month())
		if d2.Day() < d1.Day() {
			months--
		}
		return value.Number(float64(months))
	case "YM":
		months := int(d2.Month() - d1.Month())
		if d2.Day() < d1.Day() {
			months--
		}
		if months < 0 {
			months += 12
		}
		return value.Number(float64(months))
	case "YD":
		anniv := clampedDate(d2.Year(), d1.Month(), d1.Day())
		if anniv.After(d2) {
			anniv = clampedDate(d2.Year()-1, d1.Month(), d1.Day())
		}
		return value.Number(float64(int(d2.Sub(anniv) / (24 * time.Hour))))
	case "MD":
		if d2.Day() >= d1.Day() {
			return value.Number(float64(d2.Day() - d1.Day()))
		}
		prevDays := time.Date(d2.Year(), d2.Month(), 0, 0, 0, 0, 0, time.UTC).Day()
		startDay := min(d1.Day(), prevDays)
		return value.Number(float64(prevDays - startDay + d2.Day()))
	default:
		return value.Error(value.ErrNum)
	}
}

func clampedDate(year int, month time.Month, day int) time.Time {
	isLeap := (year%4 == 0 && year%100 != 0) || year%400 == 0
	if month == time.February && day == 29 && !isLeap {
		day = 28
	}
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func fnNetworkDays(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	s1, e1 := ToNumber(args[0].AsScalar())
	s2, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	holidays := make(map[int]struct{})
	if len(args) == 3 && !args[2].Omitted {
		args[2].EachValue(func(v value.Value) bool {
			if v.Kind == value.KindNumber {
				holidays[int(math.Floor(v.Num))] = struct{}{}
			}
			return true
		})
	}
	start, end := int(math.Floor(s1)), int(math.Floor(s2))
	sign := 1.0
	if start > end {
		start, end = end, start
		sign = -1.0
	}
	workdays := 0
	for day := start; day <= end; day++ {
		wd := SerialToDate(float64(day)).Weekday()
		if wd == time.Saturday || wd == time.Sunday {
			continue
		}
		if _, isHol := holidays[day]; isHol {
			continue
		}
		workdays++
	}
	return value.Number(sign * float64(workdays))
}

func fnRank(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	target, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	nums, e2 := collectNumbers(args[1:2])
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	asc := false
	if len(args) == 3 && !args[2].Omitted {
		o, _ := ToNumber(args[2].AsScalar())
		asc = o != 0
	}
	found := false
	rank := 1
	for _, n := range nums {
		if n == target {
			found = true
		} else if (!asc && n > target) || (asc && n < target) {
			rank++
		}
	}
	if !found {
		return value.Error(value.ErrNA)
	}
	return value.Number(float64(rank))
}

func fnPercentile(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	nums, e1 := collectNumbers(args[:1])
	if e1 != value.ErrNone || len(nums) == 0 {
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

func fnCorrel(_ Context, args []Arg) value.Value {
	if len(args) != 2 || !args[0].IsRange || !args[1].IsRange {
		return value.Error(value.ErrValue)
	}
	d1, d2 := args[0].Matrix.Data, args[1].Matrix.Data
	if len(d1) != len(d2) {
		return value.Error(value.ErrNA)
	}
	var xs, ys []float64
	for i := range d1 {
		if d1[i].Kind == value.KindNumber && d2[i].Kind == value.KindNumber {
			xs = append(xs, d1[i].Num)
			ys = append(ys, d2[i].Num)
		}
	}
	if len(xs) < 2 {
		return value.Error(value.ErrDiv0)
	}
	var mx, my float64
	for i := range xs {
		mx += xs[i]
		my += ys[i]
	}
	mx /= float64(len(xs))
	my /= float64(len(ys))
	var num, sx, sy float64
	for i := range xs {
		dx := xs[i] - mx
		dy := ys[i] - my
		num += dx * dy
		sx += dx * dx
		sy += dy * dy
	}
	denom := math.Sqrt(sx * sy)
	if denom == 0 {
		return value.Error(value.ErrDiv0)
	}
	return value.Number(num / denom)
}

// --- Dynamic Array Functions ---

func fnArrayFilter(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 2 || len(args) > 3 || !args[0].IsRange || !args[1].IsRange {
		return Matrix{}, value.ErrValue
	}
	src := args[0].Matrix
	inc := args[1].Matrix
	if inc.Rows != src.Rows && inc.Cols != src.Cols {
		return Matrix{}, value.ErrValue
	}

	var kept []value.Value
	keptRows := 0
	for r := 0; r < src.Rows; r++ {
		condVal := inc.At(r, 0)
		b, e := ToBool(condVal)
		if e == value.ErrNone && b {
			for c := 0; c < src.Cols; c++ {
				kept = append(kept, src.At(r, c))
			}
			keptRows++
		}
	}
	if keptRows == 0 {
		if len(args) == 3 && !args[2].Omitted {
			return Matrix{Rows: 1, Cols: 1, Data: []value.Value{args[2].AsScalar()}}, value.ErrNone
		}
		return Matrix{}, value.ErrCalc
	}
	return Matrix{Rows: keptRows, Cols: src.Cols, Data: kept}, value.ErrNone
}

func fnArrayUnique(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 1 || !args[0].IsRange {
		return Matrix{}, value.ErrValue
	}
	src := args[0].Matrix
	seen := make(map[string]struct{}, src.Rows)
	var out []value.Value
	rows := 0
	for r := 0; r < src.Rows; r++ {
		var keyB strings.Builder
		for c := 0; c < src.Cols; c++ {
			if c > 0 {
				keyB.WriteByte(0)
			}
			keyB.WriteString(strings.ToLower(src.At(r, c).DisplayString()))
		}
		k := keyB.String()
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		for c := 0; c < src.Cols; c++ {
			out = append(out, src.At(r, c))
		}
		rows++
	}
	return Matrix{Rows: rows, Cols: src.Cols, Data: out}, value.ErrNone
}

func fnArraySort(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 1 || len(args) > 3 || !args[0].IsRange {
		return Matrix{}, value.ErrValue
	}
	src := args[0].Matrix
	sortIdx := 1
	if len(args) >= 2 && !args[1].Omitted {
		sf, e := ToNumber(args[1].AsScalar())
		if e != value.ErrNone {
			return Matrix{}, e
		}
		sortIdx = int(math.Trunc(sf))
	}
	if sortIdx < 1 || sortIdx > src.Cols {
		return Matrix{}, value.ErrValue
	}
	desc := false
	if len(args) == 3 && !args[2].Omitted {
		of, e := ToNumber(args[2].AsScalar())
		if e != value.ErrNone {
			return Matrix{}, e
		}
		desc = of < 0
	}

	rows := make([][]value.Value, src.Rows)
	for r := 0; r < src.Rows; r++ {
		row := make([]value.Value, src.Cols)
		for c := 0; c < src.Cols; c++ {
			row[c] = src.At(r, c)
		}
		rows[r] = row
	}
	sort.SliceStable(rows, func(i, j int) bool {
		cmp := Compare(rows[i][sortIdx-1], rows[j][sortIdx-1])
		if desc {
			return cmp > 0
		}
		return cmp < 0
	})

	data := make([]value.Value, 0, src.Rows*src.Cols)
	for _, r := range rows {
		data = append(data, r...)
	}
	return Matrix{Rows: src.Rows, Cols: src.Cols, Data: data}, value.ErrNone
}

func fnArraySequence(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 1 || len(args) > 4 {
		return Matrix{}, value.ErrValue
	}
	rf, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return Matrix{}, e1
	}
	rows := int(math.Trunc(rf))
	cols := 1
	if len(args) >= 2 && !args[1].Omitted {
		cf, e := ToNumber(args[1].AsScalar())
		if e != value.ErrNone {
			return Matrix{}, e
		}
		cols = int(math.Trunc(cf))
	}
	start := 1.0
	if len(args) >= 3 && !args[2].Omitted {
		var e value.ErrorCode
		start, e = ToNumber(args[2].AsScalar())
		if e != value.ErrNone {
			return Matrix{}, e
		}
	}
	step := 1.0
	if len(args) == 4 && !args[3].Omitted {
		var e value.ErrorCode
		step, e = ToNumber(args[3].AsScalar())
		if e != value.ErrNone {
			return Matrix{}, e
		}
	}
	if rows < 1 || cols < 1 || rows*cols > 200_000 {
		return Matrix{}, value.ErrNum
	}
	data := make([]value.Value, rows*cols)
	cur := start
	for i := range data {
		data[i] = value.Number(cur)
		cur += step
	}
	return Matrix{Rows: rows, Cols: cols, Data: data}, value.ErrNone
}

func fnArrayVStack(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) == 0 {
		return Matrix{}, value.ErrValue
	}
	maxCols := 0
	totalRows := 0
	mats := make([]Matrix, len(args))
	for i, a := range args {
		if a.IsRange {
			mats[i] = a.Matrix
		} else {
			mats[i] = Matrix{Rows: 1, Cols: 1, Data: []value.Value{a.AsScalar()}}
		}
		if mats[i].Cols > maxCols {
			maxCols = mats[i].Cols
		}
		totalRows += mats[i].Rows
	}
	data := make([]value.Value, 0, totalRows*maxCols)
	for _, m := range mats {
		for r := 0; r < m.Rows; r++ {
			for c := 0; c < maxCols; c++ {
				if c < m.Cols {
					data = append(data, m.At(r, c))
				} else {
					data = append(data, value.Error(value.ErrNA))
				}
			}
		}
	}
	return Matrix{Rows: totalRows, Cols: maxCols, Data: data}, value.ErrNone
}

func fnArrayHStack(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) == 0 {
		return Matrix{}, value.ErrValue
	}
	maxRows := 0
	totalCols := 0
	mats := make([]Matrix, len(args))
	for i, a := range args {
		if a.IsRange {
			mats[i] = a.Matrix
		} else {
			mats[i] = Matrix{Rows: 1, Cols: 1, Data: []value.Value{a.AsScalar()}}
		}
		if mats[i].Rows > maxRows {
			maxRows = mats[i].Rows
		}
		totalCols += mats[i].Cols
	}
	data := make([]value.Value, 0, maxRows*totalCols)
	for r := 0; r < maxRows; r++ {
		for _, m := range mats {
			for c := 0; c < m.Cols; c++ {
				if r < m.Rows {
					data = append(data, m.At(r, c))
				} else {
					data = append(data, value.Error(value.ErrNA))
				}
			}
		}
	}
	return Matrix{Rows: maxRows, Cols: totalCols, Data: data}, value.ErrNone
}

func fnArrayTake(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 2 || len(args) > 3 || !args[0].IsRange {
		return Matrix{}, value.ErrValue
	}
	src := args[0].Matrix
	rTake := src.Rows
	if !args[1].Omitted {
		rf, e := ToNumber(args[1].AsScalar())
		if e != value.ErrNone {
			return Matrix{}, e
		}
		rTake = int(math.Trunc(rf))
	}
	cTake := src.Cols
	if len(args) == 3 && !args[2].Omitted {
		cf, e := ToNumber(args[2].AsScalar())
		if e != value.ErrNone {
			return Matrix{}, e
		}
		cTake = int(math.Trunc(cf))
	}
	rStart, rEnd := sliceBounds(src.Rows, rTake)
	cStart, cEnd := sliceBounds(src.Cols, cTake)
	outR, outC := rEnd-rStart, cEnd-cStart
	if outR <= 0 || outC <= 0 {
		return Matrix{}, value.ErrValue
	}
	data := make([]value.Value, 0, outR*outC)
	for r := rStart; r < rEnd; r++ {
		for c := cStart; c < cEnd; c++ {
			data = append(data, src.At(r, c))
		}
	}
	return Matrix{Rows: outR, Cols: outC, Data: data}, value.ErrNone
}

func fnArrayDrop(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 2 || len(args) > 3 || !args[0].IsRange {
		return Matrix{}, value.ErrValue
	}
	src := args[0].Matrix
	rDrop := 0
	if !args[1].Omitted {
		rf, _ := ToNumber(args[1].AsScalar())
		rDrop = int(math.Trunc(rf))
	}
	cDrop := 0
	if len(args) == 3 && !args[2].Omitted {
		cf, _ := ToNumber(args[2].AsScalar())
		cDrop = int(math.Trunc(cf))
	}
	rStart, rEnd := 0, src.Rows
	if rDrop > 0 {
		rStart = rDrop
	} else if rDrop < 0 {
		rEnd = src.Rows + rDrop
	}
	cStart, cEnd := 0, src.Cols
	if cDrop > 0 {
		cStart = cDrop
	} else if cDrop < 0 {
		cEnd = src.Cols + cDrop
	}
	outR, outC := rEnd-rStart, cEnd-cStart
	if outR <= 0 || outC <= 0 {
		return Matrix{}, value.ErrValue
	}
	data := make([]value.Value, 0, outR*outC)
	for r := rStart; r < rEnd; r++ {
		for c := cStart; c < cEnd; c++ {
			data = append(data, src.At(r, c))
		}
	}
	return Matrix{Rows: outR, Cols: outC, Data: data}, value.ErrNone
}

func fnArrayTextSplit(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 2 || len(args) > 3 {
		return Matrix{}, value.ErrValue
	}
	text, e1 := ToString(args[0].AsScalar())
	colDelim, e2 := ToString(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return Matrix{}, value.ErrValue
	}
	rowDelim := ""
	if len(args) == 3 && !args[2].Omitted {
		rowDelim, _ = ToString(args[2].AsScalar())
	}
	var rowStrs []string
	if rowDelim != "" {
		rowStrs = strings.Split(text, rowDelim)
	} else {
		rowStrs = []string{text}
	}
	splitRows := make([][]string, len(rowStrs))
	maxCols := 0
	for i, rs := range rowStrs {
		if colDelim != "" {
			splitRows[i] = strings.Split(rs, colDelim)
		} else {
			splitRows[i] = []string{rs}
		}
		if len(splitRows[i]) > maxCols {
			maxCols = len(splitRows[i])
		}
	}
	data := make([]value.Value, 0, len(splitRows)*maxCols)
	for _, sr := range splitRows {
		for c := 0; c < maxCols; c++ {
			if c < len(sr) {
				data = append(data, value.String(sr[c]))
			} else {
				data = append(data, value.Error(value.ErrNA))
			}
		}
	}
	return Matrix{Rows: len(splitRows), Cols: maxCols, Data: data}, value.ErrNone
}

func sliceBounds(total, take int) (int, int) {
	if take >= 0 {
		if take > total {
			take = total
		}
		return 0, take
	}
	start := total + take
	if start < 0 {
		start = 0
	}
	return start, total
}
