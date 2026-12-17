package funcs

import (
	"fmt"
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/value"
)

func registerMore(r *Registry) {
	// High-impact daily Excel functions
	r.Register("SUMPRODUCT", fnSumProduct)
	r.Register("TEXT", fnText)
	r.Register("XMATCH", fnXMatch)
	r.Register("ADDRESS", fnAddress)
	r.Register("HYPERLINK", fnHyperlink)

	// Math / Stats / Dates
	r.Register("MROUND", fnMRound)
	r.Register("QUARTILE", fnQuartile)
	r.Register("QUARTILE.INC", fnQuartile)
	r.Register("MODE", fnMode)
	r.Register("MODE.SNGL", fnMode)
	r.Register("DAYS", fnDays)
	r.Register("WORKDAY", fnWorkday)

	// Financial
	r.Register("XNPV", fnXNPV)
	r.Register("XIRR", fnXIRR)
	r.Register("RATE", fnRate)
	r.Register("NPER", fnNPer)
	r.Register("SLN", fnSLN)

	// Modern Text & Regex
	r.Register("TEXTBEFORE", fnTextBefore)
	r.Register("TEXTAFTER", fnTextAfter)
	r.Register("REGEXMATCH", fnRegexMatch)
	r.Register("REGEXEXTRACT", fnRegexExtract)
	r.Register("REGEXREPLACE", fnRegexReplace)

	// Dynamic Array wave 2
	r.RegisterArray("SORTBY", fnArraySortBy)
	r.RegisterArray("CHOOSEROWS", fnArrayChooseRows)
	r.RegisterArray("CHOOSECOLS", fnArrayChooseCols)
	r.RegisterArray("TOCOL", fnArrayToCol)
	r.RegisterArray("TOROW", fnArrayToRow)
	r.RegisterArray("RANDARRAY", fnArrayRandArray)
}

func fnSumProduct(_ Context, args []Arg) value.Value {
	if len(args) == 0 {
		return value.Error(value.ErrValue)
	}
	mats := make([]Matrix, len(args))
	for i, a := range args {
		if a.IsRange {
			mats[i] = a.Matrix
		} else {
			mats[i] = Matrix{Rows: 1, Cols: 1, Data: []value.Value{a.AsScalar()}}
		}
		if i > 0 && (mats[i].Rows != mats[0].Rows || mats[i].Cols != mats[0].Cols) {
			return value.Error(value.ErrValue)
		}
	}
	rows, cols := mats[0].Rows, mats[0].Cols
	var total float64
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			prod := 1.0
			for _, m := range mats {
				v := m.At(r, c)
				if v.IsError() {
					return v
				}
				switch v.Kind {
				case value.KindNumber:
					prod *= v.Num
				case value.KindBool:
					if v.Bool {
						prod *= 1
					} else {
						prod = 0
					}
				default:
					// Excel SUMPRODUCT treats text and empty cells as 0.
					prod = 0
				}
			}
			total += prod
		}
	}
	return value.Number(total)
}

func fnText(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	v := args[0].AsScalar()
	if v.IsError() {
		return v
	}
	fmtStr, e := ToString(args[1].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	if v.Kind == value.KindString && !strings.Contains(fmtStr, "@") {
		// Text that looks like a number or date is converted first: TEXT("2024-03-15","dd/mm/yyyy").
		if parsed := value.ParseUserInput(strings.TrimSpace(v.Str)); !parsed.IsFormula && parsed.Value.Kind == value.KindNumber {
			v = parsed.Value
		}
	}
	return value.String(numfmt.Format(v, fmtStr))
}

func fnXMatch(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 4 || !args[1].IsRange {
		return value.Error(value.ErrValue)
	}
	needle := args[0].AsScalar()
	if needle.IsError() {
		return needle
	}
	data := args[1].Matrix.Data
	matchMode := 0
	if len(args) >= 3 && !args[2].Omitted {
		mf, e := ToNumber(args[2].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		matchMode = int(math.Trunc(mf))
	}
	searchMode := 1
	if len(args) == 4 && !args[3].Omitted {
		sf, e := ToNumber(args[3].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		searchMode = int(math.Trunc(sf))
	}

	if matchMode == 0 {
		if searchMode == -1 {
			for i := len(data) - 1; i >= 0; i-- {
				if Compare(data[i], needle) == 0 {
					return value.Number(float64(i + 1))
				}
			}
		} else {
			for i, v := range data {
				if Compare(v, needle) == 0 {
					return value.Number(float64(i + 1))
				}
			}
		}
		return value.Error(value.ErrNA)
	}
	if matchMode == -1 {
		best := -1
		for i, v := range data {
			if Compare(v, needle) <= 0 && (best < 0 || Compare(v, data[best]) > 0) {
				best = i
			}
		}
		if best < 0 {
			return value.Error(value.ErrNA)
		}
		return value.Number(float64(best + 1))
	}
	if matchMode == 1 {
		best := -1
		for i, v := range data {
			if Compare(v, needle) >= 0 && (best < 0 || Compare(v, data[best]) < 0) {
				best = i
			}
		}
		if best < 0 {
			return value.Error(value.ErrNA)
		}
		return value.Number(float64(best + 1))
	}
	return value.Error(value.ErrValue)
}

func fnAddress(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 5 {
		return value.Error(value.ErrValue)
	}
	rf, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	cf, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	rowTrunc := math.Trunc(rf)
	colTrunc := math.Trunc(cf)
	if math.IsNaN(rowTrunc) || math.IsInf(rowTrunc, 0) || rowTrunc < 1 || rowTrunc > float64(coord.MaxRows) ||
		math.IsNaN(colTrunc) || math.IsInf(colTrunc, 0) || colTrunc < 1 || colTrunc > float64(coord.MaxCols) {
		return value.Error(value.ErrValue)
	}
	row := int32(rowTrunc)
	col := int32(colTrunc)
	ref := coord.CellRef{Row: row - 1, Col: col - 1}

	absNum := 1
	if len(args) >= 3 && !args[2].Omitted {
		af, e3 := ToNumber(args[2].AsScalar())
		if e3 != value.ErrNone {
			return value.Error(e3)
		}
		absNum = int(math.Trunc(af))
		if absNum < 1 || absNum > 4 {
			return value.Error(value.ErrValue)
		}
	}

	a1 := true
	if len(args) >= 4 && !args[3].Omitted {
		b, e4 := ToBool(args[3].AsScalar())
		if e4 != value.ErrNone {
			return value.Error(e4)
		}
		a1 = b
	}

	sheetName := ""
	if len(args) == 5 && !args[4].Omitted {
		var e5 value.ErrorCode
		sheetName, e5 = ToString(args[4].AsScalar())
		if e5 != value.ErrNone {
			return value.Error(e5)
		}
	}

	absRow := absNum == 1 || absNum == 2
	absCol := absNum == 1 || absNum == 3
	if a1 {
		absRef := coord.AbsCellRef{
			Sheet:  sheetName,
			Ref:    ref,
			AbsRow: absRow,
			AbsCol: absCol,
		}
		return value.String(absRef.String())
	}

	var b strings.Builder
	if sheetName != "" {
		b.WriteString(coord.QuoteSheetName(sheetName))
		b.WriteByte('!')
	}
	if absRow {
		fmt.Fprintf(&b, "R%d", row)
	} else {
		fmt.Fprintf(&b, "R[%d]", row)
	}
	if absCol {
		fmt.Fprintf(&b, "C%d", col)
	} else {
		fmt.Fprintf(&b, "C[%d]", col)
	}
	return value.String(b.String())
}

func fnHyperlink(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	if len(args) == 2 && !args[1].Omitted {
		s, e := ToString(args[1].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		return value.String(s)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	return value.String(s)
}

func fnMRound(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	n, e1 := ToNumber(args[0].AsScalar())
	m, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	if m == 0 {
		return value.Number(0)
	}
	if (n > 0 && m < 0) || (n < 0 && m > 0) {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Round(n/m) * m)
}

func fnQuartile(ctx Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	qf, e := ToNumber(args[1].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	q := int(math.Trunc(qf))
	if q < 0 || q > 4 {
		return value.Error(value.ErrNum)
	}
	return fnPercentile(ctx, []Arg{args[0], {Scalar: value.Number(float64(q) * 0.25)}})
}

func fnMode(_ Context, args []Arg) value.Value {
	nums, e := collectNumbers(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	if len(nums) == 0 {
		return value.Error(value.ErrNA)
	}
	counts := make(map[float64]int, len(nums))
	order := make([]float64, 0, len(nums))
	bestCnt := 0
	for _, n := range nums {
		if n == 0 {
			n = 0
		}
		if counts[n] == 0 {
			order = append(order, n)
		}
		counts[n]++
		if counts[n] > bestCnt {
			bestCnt = counts[n]
		}
	}
	if bestCnt < 2 {
		return value.Error(value.ErrNA)
	}
	for _, n := range order {
		if counts[n] == bestCnt {
			return value.Number(n)
		}
	}
	return value.Error(value.ErrNA)
}

func fnDays(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	endD, e1 := ToNumber(args[0].AsScalar())
	startD, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	return value.Number(math.Floor(endD) - math.Floor(startD))
}

func fnWorkday(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	startF, e1 := ToNumber(args[0].AsScalar())
	daysF, e2 := ToNumber(args[1].AsScalar())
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
	cur := int(math.Floor(startF))
	rem := int(math.Trunc(daysF))
	step := 1
	if rem < 0 {
		step = -1
		rem = -rem
	}
	for rem > 0 {
		cur += step
		wd := SerialToDate(float64(cur)).Weekday()
		if wd == time.Saturday || wd == time.Sunday {
			continue
		}
		if _, isHol := holidays[cur]; isHol {
			continue
		}
		rem--
	}
	return value.Number(float64(cur))
}

func fnXNPV(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	rate, e1 := ToNumber(args[0].AsScalar())
	vals, e2 := collectNumbers(args[1:2])
	dates, e3 := collectNumbers(args[2:3])
	if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone || len(vals) == 0 || len(vals) != len(dates) {
		return value.Error(value.ErrNum)
	}
	d0 := dates[0]
	var total float64
	for i := range vals {
		exp := (dates[i] - d0) / 365.0
		total += vals[i] / math.Pow(1+rate, exp)
	}
	return value.Number(total)
}

func fnXIRR(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	vals, e1 := collectNumbers(args[0:1])
	dates, e2 := collectNumbers(args[1:2])
	if e1 != value.ErrNone || e2 != value.ErrNone || len(vals) < 2 || len(vals) != len(dates) {
		return value.Error(value.ErrNum)
	}
	rate := 0.1
	if len(args) == 3 && !args[2].Omitted {
		rate, _ = ToNumber(args[2].AsScalar())
	}
	d0 := dates[0]
	for iter := 0; iter < 100; iter++ {
		var f, df float64
		for i := range vals {
			t := (dates[i] - d0) / 365.0
			denom := math.Pow(1+rate, t)
			f += vals[i] / denom
			if t != 0 {
				df -= t * vals[i] / (denom * (1 + rate))
			}
		}
		if math.Abs(f) < 1e-8 {
			return value.Number(rate)
		}
		if math.Abs(df) < 1e-12 {
			break
		}
		rate -= f / df
	}
	return value.Error(value.ErrNum)
}

func fnRate(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 6 {
		return value.Error(value.ErrValue)
	}
	nper, e1 := ToNumber(args[0].AsScalar())
	pmt, e2 := ToNumber(args[1].AsScalar())
	pv, e3 := ToNumber(args[2].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone || nper <= 0 {
		return value.Error(value.ErrNum)
	}
	fv := 0.0
	if len(args) >= 4 && !args[3].Omitted {
		fv, _ = ToNumber(args[3].AsScalar())
	}
	guess := 0.1
	if len(args) == 6 && !args[5].Omitted {
		guess, _ = ToNumber(args[5].AsScalar())
	}
	r := guess
	for iter := 0; iter < 100; iter++ {
		if math.Abs(r) < 1e-9 {
			r = 1e-6
		}
		f1 := math.Pow(1+r, nper)
		y := pv*f1 + pmt*(f1-1)/r + fv
		dy := nper*pv*math.Pow(1+r, nper-1) + pmt*(nper*r*math.Pow(1+r, nper-1)-(f1-1))/(r*r)
		if math.Abs(y) < 1e-9 {
			return value.Number(r)
		}
		if math.Abs(dy) < 1e-12 {
			break
		}
		r -= y / dy
	}
	return value.Error(value.ErrNum)
}

func fnNPer(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 5 {
		return value.Error(value.ErrValue)
	}
	rate, e1 := ToNumber(args[0].AsScalar())
	pmt, e2 := ToNumber(args[1].AsScalar())
	pv, e3 := ToNumber(args[2].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	fv := 0.0
	if len(args) >= 4 && !args[3].Omitted {
		fv, _ = ToNumber(args[3].AsScalar())
	}
	typ := 0.0
	if len(args) == 5 && !args[4].Omitted {
		if t, e := ToNumber(args[4].AsScalar()); e == value.ErrNone && t != 0 {
			typ = 1
		}
	}
	if rate == 0 {
		if pmt == 0 {
			return value.Error(value.ErrDiv0)
		}
		return value.Number(-(pv + fv) / pmt)
	}
	// Payments at the start of a period (type 1) earn one more period of interest.
	adj := pmt * (1 + rate*typ)
	num := adj - fv*rate
	den := adj + pv*rate
	if num/den <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Log(num/den) / math.Log(1+rate))
}

func fnSLN(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	cost, e1 := ToNumber(args[0].AsScalar())
	salvage, e2 := ToNumber(args[1].AsScalar())
	life, e3 := ToNumber(args[2].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	if life == 0 {
		return value.Error(value.ErrDiv0)
	}
	return value.Number((cost - salvage) / life)
}

func findDelimInstance(text, delim string, instance int, caseInsensitive bool) int {
	if delim == "" {
		if instance > 0 {
			return 0
		}
		return len(text)
	}
	hay := text
	ndl := delim
	if caseInsensitive {
		hay = strings.ToLower(text)
		ndl = strings.ToLower(delim)
	}
	var positions []int
	from := 0
	for {
		idx := strings.Index(hay[from:], ndl)
		if idx < 0 {
			break
		}
		pos := from + idx
		positions = append(positions, pos)
		from = pos + len(ndl)
	}
	if instance > 0 {
		if instance > len(positions) {
			return -1
		}
		return positions[instance-1]
	}
	idx := len(positions) + instance
	if idx < 0 || idx >= len(positions) {
		return -1
	}
	return positions[idx]
}

func fnTextBefore(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 6 {
		return value.Error(value.ErrValue)
	}
	text, e1 := ToString(args[0].AsScalar())
	delim, e2 := ToString(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	inst := 1
	if len(args) >= 3 && !args[2].Omitted {
		nf, e := ToNumber(args[2].AsScalar())
		if e != value.ErrNone || int(math.Trunc(nf)) == 0 {
			return value.Error(value.ErrValue)
		}
		inst = int(math.Trunc(nf))
	}
	caseInsens := false
	if len(args) >= 4 && !args[3].Omitted {
		mf, e := ToNumber(args[3].AsScalar())
		if e == value.ErrNone && int(math.Trunc(mf)) == 1 {
			caseInsens = true
		}
	}
	pos := findDelimInstance(text, delim, inst, caseInsens)
	if pos < 0 {
		if len(args) >= 6 && !args[5].Omitted {
			return args[5].AsScalar()
		}
		return value.Error(value.ErrNA)
	}
	return value.String(text[:pos])
}

func fnTextAfter(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 6 {
		return value.Error(value.ErrValue)
	}
	text, e1 := ToString(args[0].AsScalar())
	delim, e2 := ToString(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	inst := 1
	if len(args) >= 3 && !args[2].Omitted {
		nf, e := ToNumber(args[2].AsScalar())
		if e != value.ErrNone || int(math.Trunc(nf)) == 0 {
			return value.Error(value.ErrValue)
		}
		inst = int(math.Trunc(nf))
	}
	caseInsens := false
	if len(args) >= 4 && !args[3].Omitted {
		mf, e := ToNumber(args[3].AsScalar())
		if e == value.ErrNone && int(math.Trunc(mf)) == 1 {
			caseInsens = true
		}
	}
	pos := findDelimInstance(text, delim, inst, caseInsens)
	if pos < 0 {
		if len(args) >= 6 && !args[5].Omitted {
			return args[5].AsScalar()
		}
		return value.Error(value.ErrNA)
	}
	return value.String(text[pos+len(delim):])
}

func fnRegexMatch(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	text, e1 := ToString(args[0].AsScalar())
	pat, e2 := ToString(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return value.Error(value.ErrValue)
	}
	return value.Bool(re.MatchString(text))
}

func fnRegexExtract(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	text, e1 := ToString(args[0].AsScalar())
	pat, e2 := ToString(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return value.Error(value.ErrValue)
	}
	found := re.FindString(text)
	if found == "" && !re.MatchString(text) {
		return value.Error(value.ErrNA)
	}
	return value.String(found)
}

func fnRegexReplace(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	text, e1 := ToString(args[0].AsScalar())
	pat, e2 := ToString(args[1].AsScalar())
	repl, e3 := ToString(args[2].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return value.Error(value.ErrValue)
	}
	return value.String(re.ReplaceAllString(text, repl))
}

// --- Dynamic Array Wave 2 ---

func fnArraySortBy(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 2 || !args[0].IsRange || !args[1].IsRange {
		return Matrix{}, value.ErrValue
	}
	src := args[0].Matrix
	by := args[1].Matrix
	if by.Rows != src.Rows {
		return Matrix{}, value.ErrValue
	}
	desc := false
	if len(args) >= 3 && !args[2].Omitted {
		of, _ := ToNumber(args[2].AsScalar())
		desc = of < 0
	}
	indices := make([]int, src.Rows)
	for i := range indices {
		indices[i] = i
	}
	sort.SliceStable(indices, func(i, j int) bool {
		cmp := Compare(by.At(indices[i], 0), by.At(indices[j], 0))
		if desc {
			return cmp > 0
		}
		return cmp < 0
	})
	data := make([]value.Value, 0, src.Rows*src.Cols)
	for _, rIdx := range indices {
		for c := 0; c < src.Cols; c++ {
			data = append(data, src.At(rIdx, c))
		}
	}
	return Matrix{Rows: src.Rows, Cols: src.Cols, Data: data}, value.ErrNone
}

func fnArrayChooseRows(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 2 || !args[0].IsRange {
		return Matrix{}, value.ErrValue
	}
	src := args[0].Matrix
	var out []value.Value
	for _, a := range args[1:] {
		idxF, e := ToNumber(a.AsScalar())
		if e != value.ErrNone {
			return Matrix{}, e
		}
		idx := int(math.Trunc(idxF))
		if idx < 0 {
			idx = src.Rows + idx + 1
		}
		if idx < 1 || idx > src.Rows {
			return Matrix{}, value.ErrValue
		}
		for c := 0; c < src.Cols; c++ {
			out = append(out, src.At(idx-1, c))
		}
	}
	return Matrix{Rows: len(args) - 1, Cols: src.Cols, Data: out}, value.ErrNone
}

func fnArrayChooseCols(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 2 || !args[0].IsRange {
		return Matrix{}, value.ErrValue
	}
	src := args[0].Matrix
	colIdxs := make([]int, 0, len(args)-1)
	for _, a := range args[1:] {
		idxF, e := ToNumber(a.AsScalar())
		if e != value.ErrNone {
			return Matrix{}, e
		}
		idx := int(math.Trunc(idxF))
		if idx < 0 {
			idx = src.Cols + idx + 1
		}
		if idx < 1 || idx > src.Cols {
			return Matrix{}, value.ErrValue
		}
		colIdxs = append(colIdxs, idx-1)
	}
	out := make([]value.Value, 0, src.Rows*len(colIdxs))
	for r := 0; r < src.Rows; r++ {
		for _, c := range colIdxs {
			out = append(out, src.At(r, c))
		}
	}
	return Matrix{Rows: src.Rows, Cols: len(colIdxs), Data: out}, value.ErrNone
}

func fnArrayToCol(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 1 || !args[0].IsRange {
		return Matrix{}, value.ErrValue
	}
	ignore := 0
	if len(args) >= 2 && !args[1].Omitted {
		ig, _ := ToNumber(args[1].AsScalar())
		ignore = int(math.Trunc(ig))
	}
	data := make([]value.Value, 0, len(args[0].Matrix.Data))
	for _, v := range args[0].Matrix.Data {
		if (ignore == 1 || ignore == 3) && v.IsEmpty() {
			continue
		}
		if (ignore == 2 || ignore == 3) && v.IsError() {
			continue
		}
		data = append(data, v)
	}
	return Matrix{Rows: len(data), Cols: 1, Data: data}, value.ErrNone
}

func fnArrayToRow(ctx Context, args []Arg) (Matrix, value.ErrorCode) {
	m, e := fnArrayToCol(ctx, args)
	if e != value.ErrNone {
		return Matrix{}, e
	}
	return Matrix{Rows: 1, Cols: len(m.Data), Data: m.Data}, value.ErrNone
}

func fnArrayRandArray(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	rows, cols := 1, 1
	minV, maxV := 0.0, 1.0
	whole := false
	if len(args) >= 1 && !args[0].Omitted {
		rf, _ := ToNumber(args[0].AsScalar())
		rows = int(math.Trunc(rf))
	}
	if len(args) >= 2 && !args[1].Omitted {
		cf, _ := ToNumber(args[1].AsScalar())
		cols = int(math.Trunc(cf))
	}
	if len(args) >= 3 && !args[2].Omitted {
		minV, _ = ToNumber(args[2].AsScalar())
	}
	if len(args) >= 4 && !args[3].Omitted {
		maxV, _ = ToNumber(args[3].AsScalar())
	}
	if len(args) >= 5 && !args[4].Omitted {
		whole, _ = ToBool(args[4].AsScalar())
	}
	if rows < 1 || cols < 1 || rows*cols > 50_000 || minV > maxV {
		return Matrix{}, value.ErrNum
	}
	data := make([]value.Value, rows*cols)
	for i := range data {
		if whole {
			lo := int(math.Ceil(minV))
			hi := int(math.Floor(maxV))
			if lo > hi {
				return Matrix{}, value.ErrValue
			}
			data[i] = value.Number(float64(lo + rand.IntN(hi-lo+1)))
		} else {
			data[i] = value.Number(minV + rand.Float64()*(maxV-minV))
		}
	}
	return Matrix{Rows: rows, Cols: cols, Data: data}, value.ErrNone
}

var _ = fmt.Sprintf
var _ = slices.Sort[[]int]
