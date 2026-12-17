// Package funcs implements the built-in Excel-compatible formula function registry.
package funcs

import (
	"math"
	"strconv"
	"strings"
	"time"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

// Matrix represents a 2D slice of cell values produced by a range reference (e.g. A1:C10).
type Matrix struct {
	Sheet string
	Range coord.RangeRef
	Rows  int
	Cols  int
	Data  []value.Value // row-major: Data[r*Cols + c]
}

// At returns the value at zero-based (r, c) within the matrix.
func (m Matrix) At(r, c int) value.Value {
	if r < 0 || r >= m.Rows || c < 0 || c >= m.Cols {
		return value.Empty()
	}
	return m.Data[r*m.Cols+c]
}

// Arg is an evaluated function argument — either a scalar Value, a Range Matrix, or omitted.
type Arg struct {
	Omitted bool
	IsRange bool
	Scalar  value.Value
	Matrix  Matrix
	CellRef *coord.CellRef // set when argument originated from a single cell reference
}

// AsScalar extracts a scalar value from arg (top-left cell if range, Empty if omitted).
func (a Arg) AsScalar() value.Value {
	if a.Omitted {
		return value.Empty()
	}
	if a.IsRange {
		return a.Matrix.At(0, 0)
	}
	return a.Scalar
}

// EachValue visits every scalar value in arg (iterating across all cells if it is a range).
func (a Arg) EachValue(fn func(v value.Value) bool) {
	if a.Omitted {
		return
	}
	if a.IsRange {
		for _, v := range a.Matrix.Data {
			if !fn(v) {
				return
			}
		}
		return
	}
	fn(a.Scalar)
}

// Context provides sheet and clock context to formula functions.
type Context struct {
	SheetID    string
	CurrentRef coord.CellRef
	Now        func() time.Time
}

// Fn is the signature of a built-in spreadsheet function.
type Fn func(ctx Context, args []Arg) value.Value

// Registry maps uppercase function names to implementations.
type Registry struct {
	funcs      map[string]Fn
	arrayFuncs map[string]ArrayFn
	volatile   map[string]bool
}

// NewDefaultRegistry creates a Registry populated with all built-in Excel functions.
func NewDefaultRegistry() *Registry {
	r := &Registry{
		funcs:      make(map[string]Fn, 128),
		arrayFuncs: make(map[string]ArrayFn, 16),
		volatile:   map[string]bool{"NOW": true, "TODAY": true, "RAND": true, "RANDBETWEEN": true, "OFFSET": true, "INDIRECT": true},
	}
	registerMath(r)
	registerStats(r)
	registerText(r)
	registerLookupDateInfo(r)
	registerAdvanced(r)
	registerMore(r)
	registerOfficeComplete(r)
	registerExcel365Wave5(r)
	registerExcelPopular(r)
	registerExcelGaps(r)
	registerExcelGaps2(r)
	registerExcelGaps2Stats(r)
	registerExcelGaps2Info(r)
	registerAllocate(r)
	registerPython(r)
	registerParityMissing(r)
	registerEngineeringMore(r)
	registerEuroXML(r)
	return r
}

// Register binds name (case-insensitive) to fn.
func (r *Registry) Register(name string, fn Fn) {
	r.funcs[strings.ToUpper(name)] = fn
}

// RegisterArray binds name (case-insensitive) to a dynamic array function.
func (r *Registry) RegisterArray(name string, fn ArrayFn) {
	r.arrayFuncs[strings.ToUpper(name)] = fn
}

// Lookup finds a scalar function by name (case-insensitive, resolves _xlfn. prefixes).
func (r *Registry) Lookup(name string) (Fn, bool) {
	fn, ok := r.funcs[ResolveAlias(name)]
	return fn, ok
}

// LookupArray finds a dynamic array function by name (case-insensitive, resolves _xlfn. prefixes).
func (r *Registry) LookupArray(name string) (ArrayFn, bool) {
	fn, ok := r.arrayFuncs[ResolveAlias(name)]
	return fn, ok
}

// IsVolatile reports whether name is a volatile function (recalculated on every change).
func (r *Registry) IsVolatile(name string) bool {
	return r.volatile[ResolveAlias(name)]
}

// Names returns all registered function names (useful for UI autocomplete).
func (r *Registry) Names() []string {
	out := make([]string, 0, len(r.funcs)+len(r.arrayFuncs))
	for k := range r.funcs {
		out = append(out, k)
	}
	for k := range r.arrayFuncs {
		out = append(out, k)
	}
	return out
}

// ToNumber coerces a scalar Value to float64 using Excel rules.
func ToNumber(v value.Value) (float64, value.ErrorCode) {
	switch v.Kind {
	case value.KindEmpty:
		return 0, value.ErrNone
	case value.KindNumber:
		return v.Num, value.ErrNone
	case value.KindBool:
		if v.Bool {
			return 1, value.ErrNone
		}
		return 0, value.ErrNone
	case value.KindString:
		s := strings.TrimSpace(v.Str)
		if s == "" {
			return 0, value.ErrValue
		}
		f, err := strconv.ParseFloat(s, 64)
		if err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f, value.ErrNone
		}
		if serial, ok := parseExcelDateTimeString(s); ok {
			return serial, value.ErrNone
		}
		return 0, value.ErrValue
	case value.KindError:
		return 0, v.Err
	default:
		return 0, value.ErrValue
	}
}

// ToBool coerces a scalar Value to bool using Excel rules.
func ToBool(v value.Value) (bool, value.ErrorCode) {
	switch v.Kind {
	case value.KindEmpty:
		return false, value.ErrNone
	case value.KindBool:
		return v.Bool, value.ErrNone
	case value.KindNumber:
		return v.Num != 0, value.ErrNone
	case value.KindString:
		switch strings.ToUpper(strings.TrimSpace(v.Str)) {
		case "TRUE":
			return true, value.ErrNone
		case "FALSE":
			return false, value.ErrNone
		default:
			return false, value.ErrValue
		}
	case value.KindError:
		return false, v.Err
	default:
		return false, value.ErrValue
	}
}

// ToString converts a scalar Value to string for concatenation and text functions.
func ToString(v value.Value) (string, value.ErrorCode) {
	if v.Kind == value.KindError {
		return "", v.Err
	}
	return v.DisplayString(), value.ErrNone
}

// Compare compares two non-error Values using Excel ordering:
// Number < String (case-insensitive) < Bool. Empty matches 0 / "" / FALSE depending on partner.
func Compare(a, b value.Value) int {
	if a.Kind == value.KindEmpty && b.Kind == value.KindEmpty {
		return 0
	}
	if a.Kind == value.KindEmpty {
		switch b.Kind {
		case value.KindNumber:
			a = value.Number(0)
		case value.KindString:
			a = value.String("")
		case value.KindBool:
			a = value.Bool(false)
		}
	} else if b.Kind == value.KindEmpty {
		switch a.Kind {
		case value.KindNumber:
			b = value.Number(0)
		case value.KindString:
			b = value.String("")
		case value.KindBool:
			b = value.Bool(false)
		}
	}

	if a.Kind != b.Kind {
		return typeRank(a.Kind) - typeRank(b.Kind)
	}
	switch a.Kind {
	case value.KindNumber:
		if value.EqualNumbers(a.Num, b.Num) {
			return 0
		}
		if a.Num < b.Num {
			return -1
		}
		return 1
	case value.KindString:
		return strings.Compare(strings.ToLower(a.Str), strings.ToLower(b.Str))
	case value.KindBool:
		if a.Bool == b.Bool {
			return 0
		}
		if !a.Bool {
			return -1
		}
		return 1
	default:
		return 0
	}
}

func typeRank(k value.Kind) int {
	switch k {
	case value.KindNumber:
		return 1
	case value.KindString:
		return 2
	case value.KindBool:
		return 3
	default:
		return 0
	}
}

// MatchCriteria evaluates an Excel SUMIF/COUNTIF criterion (e.g. ">10", "<>0", "foo*", 42) against v.
func MatchCriteria(v, criteria value.Value) bool {
	if v.Kind == value.KindError {
		return criteria.Kind == value.KindError && v.Err == criteria.Err
	}
	if criteria.Kind == value.KindString {
		s := criteria.Str
		op := "="
		rhs := s
		for _, prefix := range []string{"<>", "<=", ">=", "<", ">", "="} {
			if strings.HasPrefix(s, prefix) {
				op = prefix
				rhs = s[len(prefix):]
				break
			}
		}
		parsed := value.ParseUserInput(rhs).Value
		if op == "=" && parsed.Kind == value.KindString && (strings.ContainsAny(rhs, "*?")) {
			if v.Kind != value.KindString {
				return false
			}
			return wildcardMatch(strings.ToLower(rhs), strings.ToLower(v.Str))
		}
		if (op == "=" || op == "<>") && parsed.Kind == value.KindNumber && v.Kind == value.KindString {
			// COUNTIF(range,1) also counts numbers stored as text.
			if pv := value.ParseUserInput(strings.TrimSpace(v.Str)).Value; pv.Kind == value.KindNumber {
				v = pv
			}
		}
		cmp := Compare(v, parsed)
		switch op {
		case "=":
			return cmp == 0
		case "<>":
			return cmp != 0
		case "<":
			return cmp < 0
		case "<=":
			return cmp <= 0
		case ">":
			return cmp > 0
		case ">=":
			return cmp >= 0
		}
	}
	if criteria.Kind == value.KindNumber && v.Kind == value.KindString {
		if pv := value.ParseUserInput(strings.TrimSpace(v.Str)).Value; pv.Kind == value.KindNumber {
			v = pv
		}
	}
	return Compare(v, criteria) == 0
}

func wildcardMatch(pattern, s string) bool {
	p, t := 0, 0
	starIdx, matchIdx := -1, 0
	for t < len(s) {
		switch {
		case p < len(pattern) && (pattern[p] == '?' || pattern[p] == s[t]):
			p++
			t++
		case p < len(pattern) && pattern[p] == '*':
			starIdx = p
			matchIdx = t
			p++
		case starIdx != -1:
			p = starIdx + 1
			matchIdx++
			t = matchIdx
		default:
			return false
		}
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}

var excelMonthNames = map[string]int{
	"jan": 1, "january": 1,
	"feb": 2, "february": 2,
	"mar": 3, "march": 3,
	"apr": 4, "april": 4,
	"may": 5,
	"jun": 6, "june": 6,
	"jul": 7, "july": 7,
	"aug": 8, "august": 8,
	"sep": 9, "sept": 9, "september": 9,
	"oct": 10, "october": 10,
	"nov": 11, "november": 11,
	"dec": 12, "december": 12,
}

// parseExcelDateTimeString parses Excel-compatible date, time, and combined date-time
// text into an Excel 1900-system serial number.
func parseExcelDateTimeString(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if t, ok := parseExcelTime(s); ok {
		return t, true
	}

	fields := strings.Fields(s)
	if len(fields) == 1 {
		if idx := strings.IndexAny(s, "Tt"); idx > 0 && idx < len(s)-1 {
			d, okD := parseExcelDate(s[:idx])
			t, okT := parseExcelTime(s[idx+1:])
			if okD && okT {
				return d + t, true
			}
			return 0, false
		}
	}

	if datePart, timePart, hasTime := splitTrailingTime(fields); hasTime {
		d, okD := parseExcelDate(datePart)
		t, okT := parseExcelTime(timePart)
		if okD && okT {
			return d + t, true
		}
		return 0, false
	}

	return parseExcelDate(strings.Join(fields, " "))
}

func splitTrailingTime(fields []string) (string, string, bool) {
	if len(fields) < 2 {
		return "", "", false
	}
	last := fields[len(fields)-1]
	upper := strings.ToUpper(last)
	if upper == "AM" || upper == "PM" {
		if len(fields) < 3 {
			return "", "", false
		}
		return strings.Join(fields[:len(fields)-2], " "), fields[len(fields)-2] + " " + last, true
	}
	if strings.HasSuffix(upper, "AM") || strings.HasSuffix(upper, "PM") || strings.Contains(last, ":") {
		return strings.Join(fields[:len(fields)-1], " "), last, true
	}
	return "", "", false
}

func parseExcelTime(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	upper := strings.ToUpper(s)
	ampm := ""
	if strings.HasSuffix(upper, "AM") {
		ampm = "AM"
		s = strings.TrimSpace(s[:len(s)-2])
	} else if strings.HasSuffix(upper, "PM") {
		ampm = "PM"
		s = strings.TrimSpace(s[:len(s)-2])
	}
	if s == "" {
		return 0, false
	}

	parts := strings.Split(s, ":")
	if (ampm == "" && len(parts) < 2) || len(parts) > 3 {
		return 0, false
	}
	if len(parts[0]) == 0 || len(parts[0]) > 2 {
		return 0, false
	}
	hour, ok := parseASCIIUint(parts[0])
	if !ok {
		return 0, false
	}

	min := 0
	if len(parts) >= 2 {
		if len(parts[1]) != 2 {
			return 0, false
		}
		min, ok = parseASCIIUint(parts[1])
		if !ok || min >= 60 {
			return 0, false
		}
	}

	sec := 0.0
	if len(parts) == 3 {
		secIntStr, fracStr, hasDot := strings.Cut(parts[2], ".")
		if len(secIntStr) != 2 {
			return 0, false
		}
		secInt, ok := parseASCIIUint(secIntStr)
		if !ok || secInt >= 60 {
			return 0, false
		}
		sec = float64(secInt)
		if hasDot {
			if len(fracStr) == 0 {
				return 0, false
			}
			for i := 0; i < len(fracStr); i++ {
				if fracStr[i] < '0' || fracStr[i] > '9' {
					return 0, false
				}
			}
			frac, err := strconv.ParseFloat("0."+fracStr, 64)
			if err != nil {
				return 0, false
			}
			sec += frac
		}
	}

	if ampm != "" {
		if hour < 1 || hour > 12 {
			return 0, false
		}
		if ampm == "AM" && hour == 12 {
			hour = 0
		} else if ampm == "PM" && hour != 12 {
			hour += 12
		}
	} else if hour >= 24 {
		return 0, false
	}

	return (float64(hour)*3600.0 + float64(min)*60.0 + sec) / 86400.0, true
}

func parseExcelDate(s string) (float64, bool) {
	var year, month, day int
	var ok bool
	switch {
	case strings.Contains(s, "/"):
		if strings.ContainsAny(s, " \t\n\r,-") {
			return 0, false
		}
		year, month, day, ok = parseNumericDateParts(strings.Split(s, "/"))
	case strings.Contains(s, "-"):
		if strings.ContainsAny(s, " \t\n\r,/") {
			return 0, false
		}
		year, month, day, ok = parseDashDate(s)
	default:
		year, month, day, ok = parseSpaceMonthDate(s)
	}
	if !ok {
		return 0, false
	}
	return excelDateSerial(year, month, day)
}

func parseNumericDateParts(parts []string) (int, int, int, bool) {
	switch len(parts) {
	case 3:
		if len(parts[0]) == 4 {
			year, okY := parseExcelYear4(parts[0])
			month, okM := parseMonthNum(parts[1])
			day, okD := parseDay(parts[2])
			return year, month, day, okY && okM && okD
		}
		month, okM := parseMonthNum(parts[0])
		day, okD := parseDay(parts[1])
		year, okY := parseExcelYear(parts[2])
		return year, month, day, okM && okD && okY
	case 2:
		month, okM := parseMonthNum(parts[0])
		day, okD := parseDay(parts[1])
		return time.Now().Year(), month, day, okM && okD
	default:
		return 0, 0, 0, false
	}
}

func parseDashDate(s string) (int, int, int, bool) {
	parts := strings.Split(s, "-")
	switch len(parts) {
	case 3:
		m0, isM0 := parseMonthName(parts[0])
		m1, isM1 := parseMonthName(parts[1])
		if isM1 {
			if len(parts[0]) == 4 {
				year, okY := parseExcelYear4(parts[0])
				day, okD := parseDay(parts[2])
				return year, m1, day, okY && okD
			}
			day, okD := parseDay(parts[0])
			year, okY := parseExcelYear(parts[2])
			return year, m1, day, okD && okY
		}
		if isM0 {
			day, okD := parseDay(parts[1])
			year, okY := parseExcelYear(parts[2])
			return year, m0, day, okD && okY
		}
		return parseNumericDateParts(parts)
	case 2:
		m0, isM0 := parseMonthName(parts[0])
		m1, isM1 := parseMonthName(parts[1])
		if isM0 && !isM1 {
			day, okD := parseDay(parts[1])
			return time.Now().Year(), m0, day, okD
		}
		if isM1 && !isM0 {
			day, okD := parseDay(parts[0])
			return time.Now().Year(), m1, day, okD
		}
		if isM0 || isM1 {
			return 0, 0, 0, false
		}
		return parseNumericDateParts(parts)
	default:
		return 0, 0, 0, false
	}
}

func parseSpaceMonthDate(s string) (int, int, int, bool) {
	fields := strings.Fields(strings.ReplaceAll(s, ",", ", "))
	switch len(fields) {
	case 3:
		if mon, okM := parseMonthName(fields[0]); okM {
			day, okD := parseDay(strings.TrimSuffix(fields[1], ","))
			year, okY := parseExcelYear(fields[2])
			return year, mon, day, okD && okY
		}
		if mon, okM := parseMonthName(strings.TrimSuffix(fields[1], ",")); okM {
			day, okD := parseDay(fields[0])
			year, okY := parseExcelYear(fields[2])
			return year, mon, day, okD && okY
		}
		return 0, 0, 0, false
	case 2:
		if mon, okM := parseMonthName(fields[0]); okM {
			day, okD := parseDay(fields[1])
			return time.Now().Year(), mon, day, okD
		}
		if mon, okM := parseMonthName(fields[1]); okM {
			day, okD := parseDay(fields[0])
			return time.Now().Year(), mon, day, okD
		}
		return 0, 0, 0, false
	default:
		return 0, 0, 0, false
	}
}

func parseASCIIUint(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, true
}

func parseMonthNum(s string) (int, bool) {
	if len(s) == 0 || len(s) > 2 {
		return 0, false
	}
	m, ok := parseASCIIUint(s)
	return m, ok && m >= 1 && m <= 12
}

func parseDay(s string) (int, bool) {
	if len(s) == 0 || len(s) > 2 {
		return 0, false
	}
	d, ok := parseASCIIUint(s)
	return d, ok && d >= 1 && d <= 31
}

func parseExcelYear(s string) (int, bool) {
	y, ok := parseASCIIUint(s)
	if !ok {
		return 0, false
	}
	switch len(s) {
	case 2:
		if y <= 29 {
			return 2000 + y, true
		}
		return 1900 + y, true
	case 4:
		return y, y >= 1900 && y <= 9999
	default:
		return 0, false
	}
}

func parseExcelYear4(s string) (int, bool) {
	if len(s) != 4 {
		return 0, false
	}
	y, ok := parseASCIIUint(s)
	return y, ok && y >= 1900 && y <= 9999
}

func parseMonthName(s string) (int, bool) {
	m, ok := excelMonthNames[strings.ToLower(s)]
	return m, ok
}

func excelDateSerial(year, month, day int) (float64, bool) {
	if year < 1900 || year > 9999 || month < 1 || month > 12 || day < 1 || day > 31 {
		return 0, false
	}
	if year == 1900 && month == 2 && day == 29 {
		return 60, true
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || int(t.Month()) != month || t.Day() != day {
		return 0, false
	}
	serial := DateToSerial(t)
	if year == 1900 && month < 3 {
		serial--
	}
	return serial, true
}
