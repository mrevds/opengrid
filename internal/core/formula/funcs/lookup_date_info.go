package funcs

import (
	"math"
	"time"

	"opengrid/internal/core/value"
)

// excelEpoch is 1899-12-30 UTC (accounts for Excel's infamous 1900 leap-year bug).
var excelEpoch = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)

// DateToSerial converts a time.Time to an Excel serial date number.
func DateToSerial(t time.Time) float64 {
	d := t.UTC().Sub(excelEpoch)
	return float64(d) / float64(24*time.Hour)
}

// SerialToDate converts an Excel serial number back to UTC time.Time.
func SerialToDate(serial float64) time.Time {
	ns := time.Duration(math.Round(serial * float64(24*time.Hour)))
	return excelEpoch.Add(ns).UTC()
}

func registerLookupDateInfo(r *Registry) {
	// Logic (non-lazy; IF/IFS/IFERROR/IFNA/SWITCH are evaluated lazily in eval package)
	r.Register("AND", fnAnd)
	r.Register("OR", fnOr)
	r.Register("NOT", fnNot)
	r.Register("XOR", fnXor)
	r.Register("TRUE", func(_ Context, _ []Arg) value.Value { return value.Bool(true) })
	r.Register("FALSE", func(_ Context, _ []Arg) value.Value { return value.Bool(false) })

	// Lookup & Reference
	r.Register("VLOOKUP", fnVLookup)
	r.Register("HLOOKUP", fnHLookup)
	r.Register("INDEX", fnIndex)
	r.Register("MATCH", fnMatch)
	r.Register("XLOOKUP", fnXLookup)
	r.Register("CHOOSE", fnChoose)
	r.Register("ROW", fnRow)
	r.Register("COLUMN", fnColumn)
	r.Register("ROWS", fnRows)
	r.Register("COLUMNS", fnColumns)

	// Date & Time
	r.Register("DATE", fnDate)
	r.Register("TIME", fnTime)
	r.Register("NOW", fnNow)
	r.Register("TODAY", fnToday)
	r.Register("YEAR", fnDatePart(func(t time.Time) int { return t.Year() }))
	r.Register("MONTH", fnDatePart(func(t time.Time) int { return int(t.Month()) }))
	r.Register("DAY", fnDatePart(func(t time.Time) int { return t.Day() }))
	r.Register("HOUR", fnTimePart(func(s int64) int { return int(s / 3600) }))
	r.Register("MINUTE", fnTimePart(func(s int64) int { return int((s % 3600) / 60) }))
	r.Register("SECOND", fnTimePart(func(s int64) int { return int(s % 60) }))
	r.Register("WEEKDAY", fnWeekday)
	r.Register("EDATE", fnEDate)
	r.Register("EOMONTH", fnEOMonth)

	// Info
	r.Register("ISBLANK", func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		return value.Bool(args[0].AsScalar().Kind == value.KindEmpty)
	})
	r.Register("ISNUMBER", func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		return value.Bool(args[0].AsScalar().Kind == value.KindNumber)
	})
	r.Register("ISTEXT", func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		return value.Bool(args[0].AsScalar().Kind == value.KindString)
	})
	r.Register("ISLOGICAL", func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		return value.Bool(args[0].AsScalar().Kind == value.KindBool)
	})
	r.Register("ISERROR", func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		return value.Bool(args[0].AsScalar().Kind == value.KindError)
	})
	r.Register("ISNA", func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		v := args[0].AsScalar()
		return value.Bool(v.Kind == value.KindError && v.Err == value.ErrNA)
	})
	r.Register("N", func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		v := args[0].AsScalar()
		switch v.Kind {
		case value.KindNumber:
			return v
		case value.KindBool:
			if v.Bool {
				return value.Number(1)
			}
			return value.Number(0)
		case value.KindError:
			return v
		default:
			return value.Number(0)
		}
	})
}

func fnAnd(_ Context, args []Arg) value.Value {
	if len(args) == 0 {
		return value.Error(value.ErrValue)
	}
	res := true
	hasBool := false
	for _, arg := range args {
		if arg.IsRange {
			for _, v := range arg.Matrix.Data {
				if v.IsError() {
					return v
				}
				switch v.Kind {
				case value.KindBool:
					hasBool = true
					res = res && v.Bool
				case value.KindNumber:
					hasBool = true
					res = res && (v.Num != 0)
				}
			}
		} else if !arg.Omitted {
			b, e := ToBool(arg.Scalar)
			if e != value.ErrNone {
				return value.Error(e)
			}
			hasBool = true
			res = res && b
		}
	}
	if !hasBool {
		return value.Error(value.ErrValue)
	}
	return value.Bool(res)
}

func fnOr(_ Context, args []Arg) value.Value {
	if len(args) == 0 {
		return value.Error(value.ErrValue)
	}
	res := false
	hasBool := false
	for _, arg := range args {
		if arg.IsRange {
			for _, v := range arg.Matrix.Data {
				if v.IsError() {
					return v
				}
				switch v.Kind {
				case value.KindBool:
					hasBool = true
					res = res || v.Bool
				case value.KindNumber:
					hasBool = true
					res = res || (v.Num != 0)
				}
			}
		} else if !arg.Omitted {
			b, e := ToBool(arg.Scalar)
			if e != value.ErrNone {
				return value.Error(e)
			}
			hasBool = true
			res = res || b
		}
	}
	if !hasBool {
		return value.Error(value.ErrValue)
	}
	return value.Bool(res)
}

func fnNot(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	b, e := ToBool(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	return value.Bool(!b)
}

func fnXor(_ Context, args []Arg) value.Value {
	if len(args) == 0 {
		return value.Error(value.ErrValue)
	}
	trueCount := 0
	for _, arg := range args {
		if arg.IsRange {
			for _, v := range arg.Matrix.Data {
				if v.IsError() {
					return v
				}
				if v.Kind == value.KindBool && v.Bool {
					trueCount++
				} else if v.Kind == value.KindNumber && v.Num != 0 {
					trueCount++
				}
			}
		} else if !arg.Omitted {
			b, e := ToBool(arg.Scalar)
			if e != value.ErrNone {
				return value.Error(e)
			}
			if b {
				trueCount++
			}
		}
	}
	return value.Bool(trueCount%2 == 1)
}

// lookupComparable compares a lookup cell against needle, rejecting empty cells, errors, and type mismatches.
func lookupComparable(cell, needle value.Value) (int, bool) {
	if cell.Kind == value.KindEmpty || needle.Kind == value.KindEmpty || cell.Kind != needle.Kind || cell.IsError() {
		return 0, false
	}
	return Compare(cell, needle), true
}

// excelBinarySearch mirrors Excel's binary search (including its unsorted-range behavior
// and skipping non-comparable elements by probing outward within [lo, hi]).
func excelBinarySearch(n int, cmpAt func(i int) (cmp int, comparable bool), ascending bool) int {
	lo, hi := 0, n-1
	best := -1
	for lo <= hi {
		mid := lo + (hi-lo)/2
		idx := -1
		cmp := 0
		if c, ok := cmpAt(mid); ok {
			idx, cmp = mid, c
		} else {
			for d := 1; mid-d >= lo || mid+d <= hi; d++ {
				if mid-d >= lo {
					if c, ok := cmpAt(mid - d); ok {
						idx, cmp = mid-d, c
						break
					}
				}
				if mid+d <= hi {
					if c, ok := cmpAt(mid + d); ok {
						idx, cmp = mid+d, c
						break
					}
				}
			}
		}
		if idx < 0 {
			break
		}
		if cmp == 0 {
			for idx+1 < n {
				c, ok := cmpAt(idx + 1)
				if !ok || c != 0 {
					break
				}
				idx++
			}
			return idx
		}
		if ascending {
			if cmp < 0 {
				best = idx
				lo = idx + 1
			} else {
				hi = idx - 1
			}
		} else {
			if cmp > 0 {
				best = idx
				lo = idx + 1
			} else {
				hi = idx - 1
			}
		}
	}
	return best
}

func fnVLookup(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 4 || !args[1].IsRange {
		return value.Error(value.ErrValue)
	}
	needle := args[0].AsScalar()
	if needle.IsError() {
		return needle
	}
	mat := args[1].Matrix
	colIdxF, e := ToNumber(args[2].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	colIdx := int(math.Trunc(colIdxF))
	if colIdx < 1 {
		return value.Error(value.ErrValue)
	}
	if colIdx > mat.Cols {
		return value.Error(value.ErrRef)
	}
	approx := true
	if len(args) == 4 && !args[3].Omitted {
		var eb value.ErrorCode
		approx, eb = ToBool(args[3].AsScalar())
		if eb != value.ErrNone {
			return value.Error(eb)
		}
	}

	if !approx {
		useWild := needle.Kind == value.KindString && HasWildcards(needle.Str)
		for r := 0; r < mat.Rows; r++ {
			cell := mat.At(r, 0)
			if useWild {
				if cell.Kind == value.KindString && WildcardMatch(cell.Str, needle.Str) {
					return mat.At(r, colIdx-1)
				}
			} else if Compare(cell, needle) == 0 {
				return mat.At(r, colIdx-1)
			}
		}
		return value.Error(value.ErrNA)
	}

	bestRow := excelBinarySearch(mat.Rows, func(i int) (int, bool) {
		return lookupComparable(mat.At(i, 0), needle)
	}, true)
	if bestRow < 0 {
		return value.Error(value.ErrNA)
	}
	return mat.At(bestRow, colIdx-1)
}

func fnHLookup(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 4 || !args[1].IsRange {
		return value.Error(value.ErrValue)
	}
	needle := args[0].AsScalar()
	if needle.IsError() {
		return needle
	}
	mat := args[1].Matrix
	rowIdxF, e := ToNumber(args[2].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	rowIdx := int(math.Trunc(rowIdxF))
	if rowIdx < 1 {
		return value.Error(value.ErrValue)
	}
	if rowIdx > mat.Rows {
		return value.Error(value.ErrRef)
	}
	approx := true
	if len(args) == 4 && !args[3].Omitted {
		var eb value.ErrorCode
		approx, eb = ToBool(args[3].AsScalar())
		if eb != value.ErrNone {
			return value.Error(eb)
		}
	}
	if !approx {
		useWild := needle.Kind == value.KindString && HasWildcards(needle.Str)
		for c := 0; c < mat.Cols; c++ {
			cell := mat.At(0, c)
			if useWild {
				if cell.Kind == value.KindString && WildcardMatch(cell.Str, needle.Str) {
					return mat.At(rowIdx-1, c)
				}
			} else if Compare(cell, needle) == 0 {
				return mat.At(rowIdx-1, c)
			}
		}
		return value.Error(value.ErrNA)
	}
	bestCol := excelBinarySearch(mat.Cols, func(i int) (int, bool) {
		return lookupComparable(mat.At(0, i), needle)
	}, true)
	if bestCol < 0 {
		return value.Error(value.ErrNA)
	}
	return mat.At(rowIdx-1, bestCol)
}

// IndexSlice answers INDEX(array, 0, c) / INDEX(array, r, 0): the whole column or row as an array.
// ok=false means the call is an ordinary single-cell INDEX.
func IndexSlice(args []Arg) (Matrix, bool) {
	if len(args) < 2 || len(args) > 3 || !args[0].IsRange || args[1].Omitted {
		return Matrix{}, false
	}
	mat := args[0].Matrix
	rf, e := ToNumber(args[1].AsScalar())
	if e != value.ErrNone {
		return Matrix{}, false
	}
	row := int(math.Trunc(rf))
	col := 1
	if len(args) == 3 && !args[2].Omitted {
		cf, e2 := ToNumber(args[2].AsScalar())
		if e2 != value.ErrNone {
			return Matrix{}, false
		}
		col = int(math.Trunc(cf))
	} else if mat.Rows == 1 {
		return Matrix{}, false
	}
	switch {
	case row == 0 && col >= 1 && col <= mat.Cols:
		out := Matrix{Rows: mat.Rows, Cols: 1, Data: make([]value.Value, mat.Rows)}
		for r := 0; r < mat.Rows; r++ {
			out.Data[r] = mat.At(r, col-1)
		}
		return out, mat.Rows > 1
	case col == 0 && row >= 1 && row <= mat.Rows && len(args) == 3:
		out := Matrix{Rows: 1, Cols: mat.Cols, Data: make([]value.Value, mat.Cols)}
		for c := 0; c < mat.Cols; c++ {
			out.Data[c] = mat.At(row-1, c)
		}
		return out, mat.Cols > 1
	}
	return Matrix{}, false
}

func fnIndex(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	if !args[0].IsRange {
		return args[0].AsScalar()
	}
	mat := args[0].Matrix
	rowNum := 1
	if !args[1].Omitted {
		rf, e := ToNumber(args[1].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		rowNum = int(math.Trunc(rf))
	}
	colNum := 1
	if len(args) == 3 && !args[2].Omitted {
		cf, e := ToNumber(args[2].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		colNum = int(math.Trunc(cf))
	}
	// If single-row range and only 2 args, rowNum indexes into columns (Excel quirk).
	if mat.Rows == 1 && len(args) == 2 {
		colNum = rowNum
		rowNum = 1
	}
	if rowNum < 1 || rowNum > mat.Rows || colNum < 1 || colNum > mat.Cols {
		return value.Error(value.ErrRef)
	}
	return mat.At(rowNum-1, colNum-1)
}

func fnMatch(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 || !args[1].IsRange {
		return value.Error(value.ErrValue)
	}
	needle := args[0].AsScalar()
	if needle.IsError() {
		return needle
	}
	mat := args[1].Matrix
	if mat.Rows > 1 && mat.Cols > 1 {
		return value.Error(value.ErrNA)
	}
	matchType := 1
	if len(args) == 3 && !args[2].Omitted {
		mf, e := ToNumber(args[2].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		matchType = int(math.Trunc(mf))
	}

	switch matchType {
	case 0:
		useWild := needle.Kind == value.KindString && HasWildcards(needle.Str)
		for i, v := range mat.Data {
			if useWild {
				if v.Kind == value.KindString && WildcardMatch(v.Str, needle.Str) {
					return value.Number(float64(i + 1))
				}
			} else if Compare(v, needle) == 0 {
				return value.Number(float64(i + 1))
			}
		}
		return value.Error(value.ErrNA)
	case 1:
		best := excelBinarySearch(len(mat.Data), func(i int) (int, bool) {
			return lookupComparable(mat.Data[i], needle)
		}, true)
		if best < 0 {
			return value.Error(value.ErrNA)
		}
		return value.Number(float64(best + 1))
	case -1:
		best := excelBinarySearch(len(mat.Data), func(i int) (int, bool) {
			return lookupComparable(mat.Data[i], needle)
		}, false)
		if best < 0 {
			return value.Error(value.ErrNA)
		}
		return value.Number(float64(best + 1))
	default:
		return value.Error(value.ErrValue)
	}
}

func fnXLookup(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 6 || !args[1].IsRange || !args[2].IsRange {
		return value.Error(value.ErrValue)
	}
	needle := args[0].AsScalar()
	if needle.IsError() {
		return needle
	}
	lookup := args[1].Matrix
	ret := args[2].Matrix
	if len(lookup.Data) != len(ret.Data) {
		return value.Error(value.ErrValue)
	}

	matchMode := 0
	if len(args) >= 5 && !args[4].Omitted {
		mm, e := ToNumber(args[4].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		matchMode = int(math.Trunc(mm))
	}
	searchMode := 1
	if len(args) >= 6 && !args[5].Omitted {
		sm, e := ToNumber(args[5].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		searchMode = int(math.Trunc(sm))
	}

	order := make([]int, len(lookup.Data))
	if searchMode == -1 {
		for i := range lookup.Data {
			order[i] = len(lookup.Data) - 1 - i
		}
	} else {
		for i := range lookup.Data {
			order[i] = i
		}
	}

	switch matchMode {
	case 0:
		for _, i := range order {
			if Compare(lookup.Data[i], needle) == 0 {
				return ret.Data[i]
			}
		}
	case 2: // wildcard match
		for _, i := range order {
			v := lookup.Data[i]
			if needle.Kind == value.KindString {
				if v.Kind == value.KindString && WildcardMatch(v.Str, needle.Str) {
					return ret.Data[i]
				}
			} else if Compare(v, needle) == 0 {
				return ret.Data[i]
			}
		}
	case -1: // exact match, or next smaller item
		bestIdx := -1
		for _, i := range order {
			v := lookup.Data[i]
			if v.Kind != needle.Kind {
				continue
			}
			cmp := Compare(v, needle)
			if cmp == 0 {
				return ret.Data[i]
			}
			if cmp < 0 && (bestIdx < 0 || Compare(v, lookup.Data[bestIdx]) > 0) {
				bestIdx = i
			}
		}
		if bestIdx >= 0 {
			return ret.Data[bestIdx]
		}
	case 1: // exact match, or next larger item
		bestIdx := -1
		for _, i := range order {
			v := lookup.Data[i]
			if v.Kind != needle.Kind {
				continue
			}
			cmp := Compare(v, needle)
			if cmp == 0 {
				return ret.Data[i]
			}
			if cmp > 0 && (bestIdx < 0 || Compare(v, lookup.Data[bestIdx]) < 0) {
				bestIdx = i
			}
		}
		if bestIdx >= 0 {
			return ret.Data[bestIdx]
		}
	default:
		return value.Error(value.ErrValue)
	}

	if len(args) >= 4 && !args[3].Omitted {
		return args[3].AsScalar()
	}
	return value.Error(value.ErrNA)
}

func fnChoose(_ Context, args []Arg) value.Value {
	if len(args) < 2 {
		return value.Error(value.ErrValue)
	}
	idxF, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	idx := int(math.Trunc(idxF))
	if idx < 1 || idx >= len(args) {
		return value.Error(value.ErrValue)
	}
	return args[idx].AsScalar()
}

func fnRow(ctx Context, args []Arg) value.Value {
	if len(args) == 0 {
		return value.Number(float64(ctx.CurrentRef.Row + 1))
	}
	if args[0].IsRange {
		return value.Number(float64(args[0].Matrix.Range.Normalize().Start.Row + 1))
	}
	if args[0].CellRef != nil {
		return value.Number(float64(args[0].CellRef.Row + 1))
	}
	return value.Error(value.ErrValue)
}

func fnColumn(ctx Context, args []Arg) value.Value {
	if len(args) == 0 {
		return value.Number(float64(ctx.CurrentRef.Col + 1))
	}
	if args[0].IsRange {
		return value.Number(float64(args[0].Matrix.Range.Normalize().Start.Col + 1))
	}
	if args[0].CellRef != nil {
		return value.Number(float64(args[0].CellRef.Col + 1))
	}
	return value.Error(value.ErrValue)
}

func fnRows(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	if args[0].IsRange {
		return value.Number(float64(args[0].Matrix.Rows))
	}
	return value.Number(1)
}

func fnColumns(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	if args[0].IsRange {
		return value.Number(float64(args[0].Matrix.Cols))
	}
	return value.Number(1)
}

func fnDate(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	yf, e1 := ToNumber(args[0].AsScalar())
	mf, e2 := ToNumber(args[1].AsScalar())
	df, e3 := ToNumber(args[2].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	if e3 != value.ErrNone {
		return value.Error(e3)
	}
	y := int(math.Trunc(yf))
	if y >= 0 && y < 1900 {
		y += 1900
	}
	if y < 0 || y > 9999 {
		return value.Error(value.ErrNum)
	}
	if y == 1900 && int(math.Trunc(mf)) == 2 && int(math.Trunc(df)) == 29 {
		return value.Number(60) // Excel's historical "February 29, 1900"
	}
	t := time.Date(y, time.Month(int(math.Trunc(mf))), int(math.Trunc(df)), 0, 0, 0, 0, time.UTC)
	serial := math.Floor(DateToSerial(t))
	if serial < 0 || t.Year() > 9999 {
		return value.Error(value.ErrNum)
	}
	return value.Number(serial)
}

func fnTime(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	hf, e1 := ToNumber(args[0].AsScalar())
	mf, e2 := ToNumber(args[1].AsScalar())
	sf, e3 := ToNumber(args[2].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	totalSec := math.Trunc(hf)*3600 + math.Trunc(mf)*60 + math.Trunc(sf)
	if totalSec < 0 {
		return value.Error(value.ErrNum)
	}
	frac := math.Mod(totalSec, 86400) / 86400.0
	return value.Number(frac)
}

func fnNow(ctx Context, _ []Arg) value.Value {
	now := time.Now()
	if ctx.Now != nil {
		now = ctx.Now()
	}
	return value.Number(DateToSerial(now))
}

func fnToday(ctx Context, _ []Arg) value.Value {
	now := time.Now()
	if ctx.Now != nil {
		now = ctx.Now()
	}
	return value.Number(math.Floor(DateToSerial(now)))
}

func fnDatePart(extract func(time.Time) int) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		serial, e := ToNumber(args[0].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		if serial < 0 {
			return value.Error(value.ErrNum)
		}
		return value.Number(float64(extract(SerialToDate(serial))))
	}
}

func fnTimePart(extract func(totalSecs int64) int) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		serial, e := ToNumber(args[0].AsScalar())
		if e != value.ErrNone {
			return value.Error(e)
		}
		if serial < 0 {
			return value.Error(value.ErrNum)
		}
		totalSecs := int64(math.Round((serial-math.Floor(serial))*86400)) % 86400
		return value.Number(float64(extract(totalSecs)))
	}
}

func fnWeekday(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	serial, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	rt := 1
	if len(args) == 2 && !args[1].Omitted {
		rf, e2 := ToNumber(args[1].AsScalar())
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
		rt = int(math.Trunc(rf))
	}
	wd := int(SerialToDate(serial).Weekday()) // Sunday=0..Saturday=6
	switch rt {
	case 1:
		return value.Number(float64(wd + 1)) // Sun=1..Sat=7
	case 2:
		if wd == 0 {
			return value.Number(7)
		}
		return value.Number(float64(wd)) // Mon=1..Sun=7
	case 3:
		if wd == 0 {
			return value.Number(6)
		}
		return value.Number(float64(wd - 1)) // Mon=0..Sun=6
	default:
		return value.Error(value.ErrNum)
	}
}

func fnEDate(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	serial, e1 := ToNumber(args[0].AsScalar())
	monthsF, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	base := SerialToDate(math.Floor(serial))
	months := int(math.Trunc(monthsF))
	totalMonths := base.Year()*12 + int(base.Month()-1) + months
	y := totalMonths / 12
	mIdx := totalMonths % 12
	if mIdx < 0 {
		mIdx += 12
		y--
	}
	m := time.Month(mIdx + 1)
	maxDay := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := min(base.Day(), maxDay)
	t := time.Date(y, m, day, 0, 0, 0, 0, time.UTC)
	return value.Number(math.Floor(DateToSerial(t)))
}

func fnEOMonth(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	serial, e1 := ToNumber(args[0].AsScalar())
	monthsF, e2 := ToNumber(args[1].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	base := SerialToDate(math.Floor(serial))
	firstNext := time.Date(base.Year(), base.Month()+time.Month(int(math.Trunc(monthsF)))+1, 1, 0, 0, 0, 0, time.UTC)
	lastDay := firstNext.AddDate(0, 0, -1)
	return value.Number(math.Floor(DateToSerial(lastDay)))
}
