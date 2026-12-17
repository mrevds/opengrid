package ast

import (
	"fmt"
	"strconv"
	"strings"

	"opengrid/internal/core/coord"
)

func isIdentContByte(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_' || b == '.'
}

func isSheetRangeNameByte(b byte) bool {
	return isIdentContByte(b) || b >= 0x80
}

func scan3DSheetPrefixAt(s string, pos int) (int, bool) {
	i := pos
	for i < len(s) && isSheetRangeNameByte(s[i]) {
		i++
	}
	if i == pos || i >= len(s) || s[i] != ':' {
		return 0, false
	}
	i++ // consume ':'
	start2 := i
	for i < len(s) && isSheetRangeNameByte(s[i]) {
		i++
	}
	if i == start2 || i >= len(s) || s[i] != '!' {
		return 0, false
	}
	return i + 1, true
}

func formatR1C1RowAxis(row int32, rowAbs bool, baseRow int32) string {
	switch {
	case rowAbs:
		return "R" + strconv.Itoa(int(row)+1)
	case row == baseRow:
		return "R"
	default:
		return fmt.Sprintf("R[%d]", row-baseRow)
	}
}

func formatR1C1ColAxis(col int32, colAbs bool, baseCol int32) string {
	switch {
	case colAbs:
		return "C" + strconv.Itoa(int(col)+1)
	case col == baseCol:
		return "C"
	default:
		return fmt.Sprintf("C[%d]", col-baseCol)
	}
}

func formatR1C1Cell(ref coord.CellRef, colAbs, rowAbs bool, base coord.CellRef) string {
	return formatR1C1RowAxis(ref.Row, rowAbs, base.Row) + formatR1C1ColAxis(ref.Col, colAbs, base.Col)
}

func parseA1RowEnd(s string, pos int) (row int32, rowAbs bool, endPos int, ok bool) {
	i := pos
	if i < len(s) && s[i] == '$' {
		rowAbs = true
		i++
	}
	start := i
	if i < len(s) && s[i] == '0' {
		return 0, false, 0, false
	}
	for i < len(s) && s[i] >= '0' && s[i] <= '9' && i-start < 7 {
		i++
	}
	if i == start {
		return 0, false, 0, false
	}
	n, err := strconv.Atoi(s[start:i])
	if err != nil || n < 1 || int32(n) > coord.MaxRows {
		return 0, false, 0, false
	}
	return int32(n - 1), rowAbs, i, true
}

func scanA1RowRangeAt(s string, pos int) (r1, r2 int32, abs1, abs2 bool, endPos int, ok bool) {
	if pos > 0 && (s[pos-1] == '$' || s[pos-1] == ':') {
		return 0, 0, false, false, 0, false
	}
	r1, abs1, i, ok1 := parseA1RowEnd(s, pos)
	if !ok1 || i >= len(s) || s[i] != ':' {
		return 0, 0, false, false, 0, false
	}
	r2, abs2, j, ok2 := parseA1RowEnd(s, i+1)
	if !ok2 {
		return 0, 0, false, false, 0, false
	}
	if j < len(s) && (isIdentContByte(s[j]) || s[j] == '!' || s[j] == '(' || s[j] == '[' || s[j] == ':') {
		return 0, 0, false, false, 0, false
	}
	return r1, r2, abs1, abs2, j, true
}

func parseA1ColEnd(s string, pos int) (col int32, colAbs bool, endPos int, ok bool) {
	i := pos
	if i < len(s) && s[i] == '$' {
		colAbs = true
		i++
	}
	start := i
	for i < len(s) && ((s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= 'a' && s[i] <= 'z')) && i-start < 3 {
		i++
	}
	if i == start {
		return 0, false, 0, false
	}
	c, err := coord.NameToCol(strings.ToUpper(s[start:i]))
	if err != nil {
		return 0, false, 0, false
	}
	return c, colAbs, i, true
}

func scanA1ColRangeAt(s string, pos int) (c1, c2 int32, abs1, abs2 bool, endPos int, ok bool) {
	if pos > 0 && (s[pos-1] == '$' || s[pos-1] == ':') {
		return 0, 0, false, false, 0, false
	}
	c1, abs1, i, ok1 := parseA1ColEnd(s, pos)
	if !ok1 || i >= len(s) || s[i] != ':' {
		return 0, 0, false, false, 0, false
	}
	c2, abs2, j, ok2 := parseA1ColEnd(s, i+1)
	if !ok2 {
		return 0, 0, false, false, 0, false
	}
	if j < len(s) && (isIdentContByte(s[j]) || s[j] == '!' || s[j] == '(' || s[j] == '[' || s[j] == '$' || s[j] == ':') {
		return 0, 0, false, false, 0, false
	}
	return c1, c2, abs1, abs2, j, true
}

func scanA1At(s string, pos int) (ref coord.CellRef, colAbs, rowAbs bool, endPos int, ok bool) {
	i := pos
	if i < len(s) && s[i] == '$' {
		colAbs = true
		i++
	}
	colStart := i
	for i < len(s) && ((s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= 'a' && s[i] <= 'z')) && i-colStart < 3 {
		i++
	}
	if i == colStart {
		return coord.CellRef{}, false, false, 0, false
	}
	colEnd := i
	if i < len(s) && s[i] == '$' {
		rowAbs = true
		i++
	}
	rowStart := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' && i-rowStart < 7 {
		i++
	}
	if i == rowStart {
		return coord.CellRef{}, false, false, 0, false
	}
	if i < len(s) && (isIdentContByte(s[i]) || s[i] == '!' || s[i] == '(') {
		return coord.CellRef{}, false, false, 0, false
	}
	parsed, err := coord.ParseA1(strings.ToUpper(s[colStart:colEnd]) + s[rowStart:i])
	if err != nil {
		return coord.CellRef{}, false, false, 0, false
	}
	return parsed, colAbs, rowAbs, i, true
}

func parseR1C1Axis(s string, pos int, baseVal int32) (val int32, abs bool, nextPos int, ok bool) {
	i := pos
	if i < len(s) && s[i] == '[' {
		i++
		start := i
		if i < len(s) && (s[i] == '-' || s[i] == '+') {
			i++
		}
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == start || i >= len(s) || s[i] != ']' {
			return 0, false, 0, false
		}
		d, err := strconv.Atoi(s[start:i])
		if err != nil {
			return 0, false, 0, false
		}
		return baseVal + int32(d), false, i + 1, true
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i > start {
		n, err := strconv.Atoi(s[start:i])
		if err != nil || n <= 0 {
			return 0, false, 0, false
		}
		return int32(n - 1), true, i, true
	}
	return baseVal, false, i, true
}

func scanR1C1At(s string, pos int, base coord.CellRef) (absRef coord.AbsCellRef, endPos int, ok bool) {
	if pos >= len(s) || (s[pos] != 'R' && s[pos] != 'r') {
		return coord.AbsCellRef{}, 0, false
	}
	row, rowAbs, i, okR := parseR1C1Axis(s, pos+1, base.Row)
	if !okR || i >= len(s) || (s[i] != 'C' && s[i] != 'c') {
		return coord.AbsCellRef{}, 0, false
	}
	col, colAbs, j, okC := parseR1C1Axis(s, i+1, base.Col)
	if !okC {
		return coord.AbsCellRef{}, 0, false
	}
	if j < len(s) && (isIdentContByte(s[j]) || s[j] == '!' || s[j] == '(' || s[j] == '[') {
		return coord.AbsCellRef{}, 0, false
	}
	if row < 0 || row >= coord.MaxRows || col < 0 || col >= coord.MaxCols {
		return coord.AbsCellRef{}, 0, false
	}
	return coord.AbsCellRef{
		Ref:    coord.CellRef{Row: row, Col: col},
		AbsRow: rowAbs,
		AbsCol: colAbs,
	}, j, true
}

func scanR1C1RowRangeAt(s string, pos int, base coord.CellRef) (r1, r2 int32, abs1, abs2 bool, endPos int, ok bool) {
	if pos >= len(s) || (s[pos] != 'R' && s[pos] != 'r') {
		return 0, 0, false, false, 0, false
	}
	r1, abs1, i, ok1 := parseR1C1Axis(s, pos+1, base.Row)
	if !ok1 || i >= len(s) || s[i] != ':' {
		return 0, 0, false, false, 0, false
	}
	if i+1 >= len(s) || (s[i+1] != 'R' && s[i+1] != 'r') {
		return 0, 0, false, false, 0, false
	}
	r2, abs2, j, ok2 := parseR1C1Axis(s, i+2, base.Row)
	if !ok2 {
		return 0, 0, false, false, 0, false
	}
	if j < len(s) && (isIdentContByte(s[j]) || s[j] == '!' || s[j] == '(' || s[j] == '[' || s[j] == ':') {
		return 0, 0, false, false, 0, false
	}
	if r1 < 0 || r1 >= coord.MaxRows || r2 < 0 || r2 >= coord.MaxRows {
		return 0, 0, false, false, 0, false
	}
	return r1, r2, abs1, abs2, j, true
}

func scanR1C1ColRangeAt(s string, pos int, base coord.CellRef) (c1, c2 int32, abs1, abs2 bool, endPos int, ok bool) {
	if pos >= len(s) || (s[pos] != 'C' && s[pos] != 'c') {
		return 0, 0, false, false, 0, false
	}
	c1, abs1, i, ok1 := parseR1C1Axis(s, pos+1, base.Col)
	if !ok1 || i >= len(s) || s[i] != ':' {
		return 0, 0, false, false, 0, false
	}
	if i+1 >= len(s) || (s[i+1] != 'C' && s[i+1] != 'c') {
		return 0, 0, false, false, 0, false
	}
	c2, abs2, j, ok2 := parseR1C1Axis(s, i+2, base.Col)
	if !ok2 {
		return 0, 0, false, false, 0, false
	}
	if j < len(s) && (isIdentContByte(s[j]) || s[j] == '!' || s[j] == '(' || s[j] == '[' || s[j] == ':') {
		return 0, 0, false, false, 0, false
	}
	if c1 < 0 || c1 >= coord.MaxCols || c2 < 0 || c2 >= coord.MaxCols {
		return 0, 0, false, false, 0, false
	}
	return c1, c2, abs1, abs2, j, true
}

func formatA1RowAxis(row int32, abs bool) string {
	if abs {
		return "$" + strconv.Itoa(int(row)+1)
	}
	return strconv.Itoa(int(row) + 1)
}

func formatA1ColAxis(col int32, abs bool) string {
	if abs {
		return "$" + coord.ColToName(col)
	}
	return coord.ColToName(col)
}

func scanBracketedSpan(s string, pos int) int {
	depth := 1
	i := pos + 1
	for i < len(s) && depth > 0 {
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
		}
		i++
	}
	return i
}

// FormulaA1ToR1C1 converts an A1 formula string into R1C1 notation relative to base,
// preserving string literals, sheet prefixes, structured references, and function identifiers.
func FormulaA1ToR1C1(formula string, base coord.CellRef) string {
	if !strings.HasPrefix(strings.TrimSpace(formula), "=") {
		return formula
	}
	var b strings.Builder
	b.Grow(len(formula) + 8)
	inStr := false
	inSheetQ := false
	for i := 0; i < len(formula); {
		ch := formula[i]
		if ch == '"' && !inSheetQ {
			inStr = !inStr
			b.WriteByte(ch)
			i++
			continue
		}
		if ch == '\'' && !inStr {
			inSheetQ = !inSheetQ
			b.WriteByte(ch)
			i++
			continue
		}
		if ch == '[' && !inStr && !inSheetQ {
			endPos := scanBracketedSpan(formula, i)
			b.WriteString(formula[i:endPos])
			i = endPos
			continue
		}
		if !inStr && !inSheetQ && (i == 0 || !isIdentContByte(formula[i-1])) {
			if endPos, ok := scan3DSheetPrefixAt(formula, i); ok {
				b.WriteString(formula[i:endPos])
				i = endPos
				continue
			}
			if ref, colAbs, rowAbs, endPos, ok := scanA1At(formula, i); ok {
				b.WriteString(formatR1C1Cell(ref, colAbs, rowAbs, base))
				i = endPos
				continue
			}
			if r1, r2, abs1, abs2, endPos, ok := scanA1RowRangeAt(formula, i); ok {
				b.WriteString(formatR1C1RowAxis(r1, abs1, base.Row))
				b.WriteByte(':')
				b.WriteString(formatR1C1RowAxis(r2, abs2, base.Row))
				i = endPos
				continue
			}
			if c1, c2, abs1, abs2, endPos, ok := scanA1ColRangeAt(formula, i); ok {
				b.WriteString(formatR1C1ColAxis(c1, abs1, base.Col))
				b.WriteByte(':')
				b.WriteString(formatR1C1ColAxis(c2, abs2, base.Col))
				i = endPos
				continue
			}
		}
		b.WriteByte(ch)
		i++
	}
	return b.String()
}

// FormulaR1C1ToA1 converts an R1C1 formula string into A1 notation relative to base
// for internal canonical storage, preserving string literals, sheet prefixes, and structured references.
func FormulaR1C1ToA1(formula string, base coord.CellRef) string {
	if !strings.HasPrefix(strings.TrimSpace(formula), "=") {
		return formula
	}
	var b strings.Builder
	b.Grow(len(formula) + 8)
	inStr := false
	inSheetQ := false
	for i := 0; i < len(formula); {
		ch := formula[i]
		if ch == '"' && !inSheetQ {
			inStr = !inStr
			b.WriteByte(ch)
			i++
			continue
		}
		if ch == '\'' && !inStr {
			inSheetQ = !inSheetQ
			b.WriteByte(ch)
			i++
			continue
		}
		if ch == '[' && !inStr && !inSheetQ {
			endPos := scanBracketedSpan(formula, i)
			b.WriteString(formula[i:endPos])
			i = endPos
			continue
		}
		if !inStr && !inSheetQ && (i == 0 || !isIdentContByte(formula[i-1])) {
			if endPos, ok := scan3DSheetPrefixAt(formula, i); ok {
				b.WriteString(formula[i:endPos])
				i = endPos
				continue
			}
			if absRef, endPos, ok := scanR1C1At(formula, i, base); ok {
				b.WriteString(absRef.String())
				i = endPos
				continue
			}
			if r1, r2, abs1, abs2, endPos, ok := scanR1C1RowRangeAt(formula, i, base); ok {
				b.WriteString(formatA1RowAxis(r1, abs1))
				b.WriteByte(':')
				b.WriteString(formatA1RowAxis(r2, abs2))
				i = endPos
				continue
			}
			if c1, c2, abs1, abs2, endPos, ok := scanR1C1ColRangeAt(formula, i, base); ok {
				b.WriteString(formatA1ColAxis(c1, abs1))
				b.WriteByte(':')
				b.WriteString(formatA1ColAxis(c2, abs2))
				i = endPos
				continue
			}
		}
		b.WriteByte(ch)
		i++
	}
	return b.String()
}
