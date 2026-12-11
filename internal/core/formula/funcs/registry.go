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
	registerExcelGaps2RU(r)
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

// Lookup finds a scalar function by name (case-insensitive, supports Russian Excel aliases).
func (r *Registry) Lookup(name string) (Fn, bool) {
	fn, ok := r.funcs[ResolveAlias(name)]
	return fn, ok
}

// LookupArray finds a dynamic array function by name (case-insensitive, supports Russian Excel aliases).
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
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, value.ErrValue
		}
		return f, value.ErrNone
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
