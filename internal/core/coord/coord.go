// Package coord implements Excel-compatible grid coordinates (A1, ranges, absolute flags).
// It is a leaf package and depends only on the Go standard library.
package coord

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	// MaxRows matches Microsoft Excel's maximum row count (1..1,048,576).
	MaxRows int32 = 1_048_576
	// MaxCols matches Microsoft Excel's maximum column count (A..XFD).
	MaxCols int32 = 16_384
)

var (
	// ErrInvalidRef is returned when an A1 or range string cannot be parsed.
	ErrInvalidRef = errors.New("coord: invalid cell reference")
	// ErrOutOfBounds is returned when a row or column exceeds Excel limits.
	ErrOutOfBounds = errors.New("coord: reference out of bounds")
)

// CellRef is a zero-based cell coordinate passed by value.
type CellRef struct {
	Row int32 `json:"r"`
	Col int32 `json:"c"`
}

// Valid reports whether ref lies within [0, MaxRows) x [0, MaxCols).
func (r CellRef) Valid() bool {
	return r.Row >= 0 && r.Row < MaxRows && r.Col >= 0 && r.Col < MaxCols
}

// String formats ref in standard A1 notation (e.g. "B5").
func (r CellRef) String() string {
	if !r.Valid() {
		return "#REF!"
	}
	return ColToName(r.Col) + strconv.Itoa(int(r.Row)+1)
}

// Shift returns a shifted coordinate and reports whether the result is still in bounds.
func (r CellRef) Shift(dRow, dCol int32) (CellRef, bool) {
	nr := r.Row + dRow
	nc := r.Col + dCol
	res := CellRef{Row: nr, Col: nc}
	return res, res.Valid()
}

// AbsCellRef represents a formula cell reference with optional sheet qualifier and $ anchors.
type AbsCellRef struct {
	Sheet  string
	Ref    CellRef
	AbsRow bool
	AbsCol bool
}

// String formats an absolute/relative reference back to Excel syntax.
func (a AbsCellRef) String() string {
	var b strings.Builder
	if a.Sheet != "" {
		b.WriteString(QuoteSheetName(a.Sheet))
		b.WriteByte('!')
	}
	if a.AbsCol {
		b.WriteByte('$')
	}
	b.WriteString(ColToName(a.Ref.Col))
	if a.AbsRow {
		b.WriteByte('$')
	}
	b.WriteString(strconv.Itoa(int(a.Ref.Row) + 1))
	return b.String()
}

// Shift shifts relative axes while preserving anchored ($) axes.
func (a AbsCellRef) Shift(dRow, dCol int32) (AbsCellRef, bool) {
	out := a
	if !a.AbsRow {
		out.Ref.Row += dRow
	}
	if !a.AbsCol {
		out.Ref.Col += dCol
	}
	return out, out.Ref.Valid()
}

// RangeRef is an inclusive rectangular region of cells.
type RangeRef struct {
	Start CellRef `json:"start"`
	End   CellRef `json:"end"`
}

// Normalize returns a copy where Start <= End along both axes.
func (rg RangeRef) Normalize() RangeRef {
	r1, r2 := rg.Start.Row, rg.End.Row
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	c1, c2 := rg.Start.Col, rg.End.Col
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	return RangeRef{
		Start: CellRef{Row: r1, Col: c1},
		End:   CellRef{Row: r2, Col: c2},
	}
}

// Valid reports whether both endpoints are valid grid coordinates.
func (rg RangeRef) Valid() bool {
	return rg.Start.Valid() && rg.End.Valid()
}

// Contains reports whether c lies inside the normalized range.
func (rg RangeRef) Contains(c CellRef) bool {
	n := rg.Normalize()
	return c.Row >= n.Start.Row && c.Row <= n.End.Row &&
		c.Col >= n.Start.Col && c.Col <= n.End.Col
}

// Intersects reports whether rg and other share at least one cell.
func (rg RangeRef) Intersects(other RangeRef) bool {
	a := rg.Normalize()
	b := other.Normalize()
	return a.Start.Row <= b.End.Row && a.End.Row >= b.Start.Row &&
		a.Start.Col <= b.End.Col && a.End.Col >= b.Start.Col
}

// Area returns the number of cells covered by the normalized range.
func (rg RangeRef) Area() int64 {
	n := rg.Normalize()
	return int64(n.End.Row-n.Start.Row+1) * int64(n.End.Col-n.Start.Col+1)
}

// String formats the range in A1:B2 notation (or A1 when single-cell).
func (rg RangeRef) String() string {
	n := rg.Normalize()
	if n.Start == n.End {
		return n.Start.String()
	}
	return n.Start.String() + ":" + n.End.String()
}

// ColToName converts a zero-based column index to Excel letters (0 -> "A", 16383 -> "XFD").
func ColToName(col int32) string {
	if col < 0 {
		return ""
	}
	var buf [4]byte
	i := len(buf)
	n := col + 1
	for n > 0 {
		n--
		i--
		buf[i] = byte('A' + (n % 26))
		n /= 26
	}
	return string(buf[i:])
}

// NameToCol converts Excel column letters (case-insensitive) to a zero-based index.
func NameToCol(name string) (int32, error) {
	if len(name) == 0 || len(name) > 3 {
		return 0, fmt.Errorf("%w: column %q", ErrInvalidRef, name)
	}
	var col int32
	for i := 0; i < len(name); i++ {
		ch := name[i]
		if ch >= 'a' && ch <= 'z' {
			ch -= 'a' - 'A'
		}
		if ch < 'A' || ch > 'Z' {
			return 0, fmt.Errorf("%w: column %q", ErrInvalidRef, name)
		}
		col = col*26 + int32(ch-'A'+1)
	}
	col--
	if col < 0 || col >= MaxCols {
		return 0, fmt.Errorf("%w: column %q", ErrOutOfBounds, name)
	}
	return col, nil
}

// ParseA1 parses a plain or anchored A1 reference (e.g. "B12", "$B$12") into a CellRef.
func ParseA1(s string) (CellRef, error) {
	abs, err := ParseAbsA1(s)
	if err != nil {
		return CellRef{}, err
	}
	if abs.Sheet != "" {
		return CellRef{}, fmt.Errorf("%w: unexpected sheet prefix in %q", ErrInvalidRef, s)
	}
	return abs.Ref, nil
}

// ParseAbsA1 parses an optional sheet-qualified A1 reference with optional $ anchors.
func ParseAbsA1(s string) (AbsCellRef, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return AbsCellRef{}, ErrInvalidRef
	}

	var out AbsCellRef
	if bang := strings.LastIndexByte(raw, '!'); bang >= 0 {
		sheetPart := raw[:bang]
		raw = raw[bang+1:]
		if sheetPart == "" || raw == "" {
			return AbsCellRef{}, fmt.Errorf("%w: %q", ErrInvalidRef, s)
		}
		out.Sheet = UnquoteSheetName(sheetPart)
	}

	i := 0
	if i < len(raw) && raw[i] == '$' {
		out.AbsCol = true
		i++
	}
	colStart := i
	for i < len(raw) && ((raw[i] >= 'A' && raw[i] <= 'Z') || (raw[i] >= 'a' && raw[i] <= 'z')) {
		i++
	}
	if i == colStart {
		return AbsCellRef{}, fmt.Errorf("%w: %q", ErrInvalidRef, s)
	}
	col, err := NameToCol(raw[colStart:i])
	if err != nil {
		return AbsCellRef{}, err
	}

	if i < len(raw) && raw[i] == '$' {
		out.AbsRow = true
		i++
	}
	rowStart := i
	if rowStart >= len(raw) {
		return AbsCellRef{}, fmt.Errorf("%w: %q", ErrInvalidRef, s)
	}
	if raw[rowStart] == '0' {
		return AbsCellRef{}, fmt.Errorf("%w: leading zero row in %q", ErrInvalidRef, s)
	}
	var row int64
	for i < len(raw) {
		ch := raw[i]
		if ch < '0' || ch > '9' {
			return AbsCellRef{}, fmt.Errorf("%w: %q", ErrInvalidRef, s)
		}
		row = row*10 + int64(ch-'0')
		if row > int64(MaxRows) {
			return AbsCellRef{}, fmt.Errorf("%w: %q", ErrOutOfBounds, s)
		}
		i++
	}
	if row < 1 {
		return AbsCellRef{}, fmt.Errorf("%w: %q", ErrOutOfBounds, s)
	}

	out.Ref = CellRef{Row: int32(row - 1), Col: col}
	return out, nil
}

// ParseRangeA1 parses "A1:C10" or a single cell "A1" into a normalized RangeRef.
func ParseRangeA1(s string) (RangeRef, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return RangeRef{}, ErrInvalidRef
	}
	left, right, hasColon := strings.Cut(raw, ":")
	start, err := ParseA1(left)
	if err != nil {
		return RangeRef{}, err
	}
	if !hasColon {
		return RangeRef{Start: start, End: start}, nil
	}
	end, err := ParseA1(right)
	if err != nil {
		return RangeRef{}, err
	}
	return RangeRef{Start: start, End: end}.Normalize(), nil
}

// QuoteSheetName wraps a sheet name in single quotes when required by Excel formula syntax.
func QuoteSheetName(name string) string {
	needsQuote := false
	for i := 0; i < len(name); i++ {
		ch := name[i]
		isAlphaNum := (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_'
		if !isAlphaNum {
			needsQuote = true
			break
		}
	}
	if !needsQuote && len(name) > 0 && name[0] >= '0' && name[0] <= '9' {
		needsQuote = true
	}
	if !needsQuote {
		return name
	}
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

// UnquoteSheetName strips surrounding Excel single quotes and unescapes doubled quotes.
func UnquoteSheetName(raw string) string {
	if len(raw) >= 2 && raw[0] == '\'' && raw[len(raw)-1] == '\'' {
		return strings.ReplaceAll(raw[1:len(raw)-1], "''", "'")
	}
	return raw
}
