package xlsxio

import (
	"strconv"
	"strings"

	"opengrid/internal/core/coord"
)

// shiftSharedFormula shifts relative A1 cell references in an Excel formula body
// (without leading '=') by (dRow, dCol), respecting '$' anchors, string literals,
// quoted sheet names, and function calls.
func shiftSharedFormula(formula string, dRow, dCol int32) string {
	if (dRow == 0 && dCol == 0) || formula == "" {
		return formula
	}

	var b strings.Builder
	b.Grow(len(formula) + 8)

	n := len(formula)
	i := 0
	bracketDepth := 0
	for i < n {
		ch := formula[i]
		if bracketDepth > 0 {
			if ch == '\'' && i+1 < n {
				b.WriteString(formula[i : i+2])
				i += 2
				continue
			}
			switch ch {
			case '[':
				bracketDepth++
			case ']':
				bracketDepth--
			}
			b.WriteByte(ch)
			i++
			continue
		}
		// Skip double-quoted string literals verbatim ("" escapes inside string).
		if ch == '"' {
			start := i
			i++
			for i < n {
				if formula[i] == '"' {
					i++
					if i < n && formula[i] == '"' {
						i++
						continue
					}
					break
				}
				i++
			}
			b.WriteString(formula[start:i])
			continue
		}
		// Skip single-quoted sheet names verbatim ('' escapes inside sheet name).
		if ch == '\'' {
			start := i
			i++
			for i < n {
				if formula[i] == '\'' {
					i++
					if i < n && formula[i] == '\'' {
						i++
						continue
					}
					break
				}
				i++
			}
			b.WriteString(formula[start:i])
			continue
		}
		if ch == '[' {
			bracketDepth++
			b.WriteByte(ch)
			i++
			continue
		}

		// Candidate A1, whole-column, or whole-row reference starts with '$', ASCII letter,
		// or digit, not preceded by identifier/number/dot.
		if (ch == '$' || isASCIIAlpha(ch) || (ch >= '0' && ch <= '9')) && !isIdentPrev(formula, i) {
			if shifted, consumed, ok := tryShiftRefAt(formula[i:], dRow, dCol); ok {
				b.WriteString(shifted)
				i += consumed
				continue
			}
			if shifted, consumed, ok := tryShiftWholeColAt(formula[i:], dCol); ok {
				b.WriteString(shifted)
				i += consumed
				continue
			}
			if shifted, consumed, ok := tryShiftWholeRowAt(formula[i:], dRow); ok {
				b.WriteString(shifted)
				i += consumed
				continue
			}
		}

		b.WriteByte(ch)
		i++
	}
	return b.String()
}

func isASCIIAlpha(ch byte) bool {
	return (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')
}

func isIdentPrev(s string, pos int) bool {
	if pos == 0 {
		return false
	}
	p := s[pos-1]
	return isASCIIAlpha(p) || (p >= '0' && p <= '9') || p == '_' || p == '.'
}

func tryShiftRefAt(s string, dRow, dCol int32) (string, int, bool) {
	p := 0
	absCol := false
	if p < len(s) && s[p] == '$' {
		absCol = true
		p++
	}
	colStart := p
	for p < len(s) && isASCIIAlpha(s[p]) && p-colStart < 3 {
		p++
	}
	if p == colStart || (p < len(s) && isASCIIAlpha(s[p])) {
		return "", 0, false
	}
	colStr := s[colStart:p]
	colIdx, ok := parseColLetters(colStr)
	if !ok {
		return "", 0, false
	}

	absRow := false
	if p < len(s) && s[p] == '$' {
		absRow = true
		p++
	}
	rowStart := p
	for p < len(s) && s[p] >= '0' && s[p] <= '9' {
		p++
	}
	if p == rowStart {
		return "", 0, false
	}
	// If followed by identifier char, '.', '!', '(', or a 3D sheet range ':Sheet!', this is not a plain cell ref.
	if p < len(s) {
		next := s[p]
		if isASCIIAlpha(next) || next == '_' || next == '.' || next == '(' || next == '!' {
			return "", 0, false
		}
		if !absCol && !absRow && next == ':' && is3DSheetPrefix(s[p:]) {
			return "", 0, false
		}
	}
	rowNum, err := strconv.Atoi(s[rowStart:p])
	if err != nil || rowNum < 1 || rowNum > int(coord.MaxRows) {
		return "", 0, false
	}

	newCol := colIdx
	if !absCol {
		newCol += dCol
	}
	newRow := int32(rowNum - 1)
	if !absRow {
		newRow += dRow
	}
	if newCol < 0 || newCol >= coord.MaxCols || newRow < 0 || newRow >= coord.MaxRows {
		return "#REF!", p, true
	}

	var out strings.Builder
	out.Grow(p + 2)
	if absCol {
		out.WriteByte('$')
	}
	out.WriteString(coord.ColToName(newCol))
	if absRow {
		out.WriteByte('$')
	}
	out.WriteString(strconv.Itoa(int(newRow + 1)))
	return out.String(), p, true
}

func is3DSheetPrefix(s string) bool {
	if len(s) < 2 || s[0] != ':' {
		return false
	}
	if s[1] == '\'' {
		i := 2
		for i < len(s) {
			if s[i] == '\'' {
				i++
				if i < len(s) && s[i] == '\'' {
					i++
					continue
				}
				break
			}
			i++
		}
		return i < len(s) && s[i] == '!'
	}
	i := 1
	for i < len(s) {
		ch := s[i]
		if isASCIIAlpha(ch) || (ch >= '0' && ch <= '9') || ch == '_' || ch == '.' || ch >= 0x80 {
			i++
			continue
		}
		break
	}
	return i > 1 && i < len(s) && s[i] == '!'
}

func tryShiftWholeColAt(s string, dCol int32) (string, int, bool) {
	p := 0
	abs1 := false
	if p < len(s) && s[p] == '$' {
		abs1 = true
		p++
	}
	col1Start := p
	for p < len(s) && isASCIIAlpha(s[p]) && p-col1Start < 3 {
		p++
	}
	if p == col1Start || (p < len(s) && isASCIIAlpha(s[p])) {
		return "", 0, false
	}
	col1, ok := parseColLetters(s[col1Start:p])
	if !ok {
		return "", 0, false
	}
	if p >= len(s) || s[p] != ':' {
		return "", 0, false
	}
	p++

	abs2 := false
	if p < len(s) && s[p] == '$' {
		abs2 = true
		p++
	}
	col2Start := p
	for p < len(s) && isASCIIAlpha(s[p]) && p-col2Start < 3 {
		p++
	}
	if p == col2Start || (p < len(s) && isASCIIAlpha(s[p])) {
		return "", 0, false
	}
	col2, ok := parseColLetters(s[col2Start:p])
	if !ok {
		return "", 0, false
	}
	if p < len(s) {
		next := s[p]
		if isASCIIAlpha(next) || (next >= '0' && next <= '9') || next == '_' || next == '.' || next == '(' || next == '!' {
			return "", 0, false
		}
	}

	newCol1 := col1
	if !abs1 {
		newCol1 += dCol
	}
	newCol2 := col2
	if !abs2 {
		newCol2 += dCol
	}
	if newCol1 < 0 || newCol1 >= coord.MaxCols || newCol2 < 0 || newCol2 >= coord.MaxCols {
		return "#REF!", p, true
	}

	var out strings.Builder
	out.Grow(p + 2)
	if abs1 {
		out.WriteByte('$')
	}
	out.WriteString(coord.ColToName(newCol1))
	out.WriteByte(':')
	if abs2 {
		out.WriteByte('$')
	}
	out.WriteString(coord.ColToName(newCol2))
	return out.String(), p, true
}

func tryShiftWholeRowAt(s string, dRow int32) (string, int, bool) {
	p := 0
	abs1 := false
	if p < len(s) && s[p] == '$' {
		abs1 = true
		p++
	}
	row1Start := p
	for p < len(s) && s[p] >= '0' && s[p] <= '9' {
		p++
	}
	if p == row1Start {
		return "", 0, false
	}
	row1, err := strconv.Atoi(s[row1Start:p])
	if err != nil || row1 < 1 || row1 > int(coord.MaxRows) {
		return "", 0, false
	}
	if p >= len(s) || s[p] != ':' {
		return "", 0, false
	}
	p++

	abs2 := false
	if p < len(s) && s[p] == '$' {
		abs2 = true
		p++
	}
	row2Start := p
	for p < len(s) && s[p] >= '0' && s[p] <= '9' {
		p++
	}
	if p == row2Start {
		return "", 0, false
	}
	row2, err := strconv.Atoi(s[row2Start:p])
	if err != nil || row2 < 1 || row2 > int(coord.MaxRows) {
		return "", 0, false
	}
	if p < len(s) {
		next := s[p]
		if isASCIIAlpha(next) || (next >= '0' && next <= '9') || next == '_' || next == '.' || next == '(' || next == '!' {
			return "", 0, false
		}
	}

	newRow1 := int32(row1 - 1)
	if !abs1 {
		newRow1 += dRow
	}
	newRow2 := int32(row2 - 1)
	if !abs2 {
		newRow2 += dRow
	}
	if newRow1 < 0 || newRow1 >= coord.MaxRows || newRow2 < 0 || newRow2 >= coord.MaxRows {
		return "#REF!", p, true
	}

	var out strings.Builder
	out.Grow(p + 2)
	if abs1 {
		out.WriteByte('$')
	}
	out.WriteString(strconv.Itoa(int(newRow1 + 1)))
	out.WriteByte(':')
	if abs2 {
		out.WriteByte('$')
	}
	out.WriteString(strconv.Itoa(int(newRow2 + 1)))
	return out.String(), p, true
}

func parseColLetters(s string) (int32, bool) {
	if len(s) == 0 || len(s) > 3 {
		return 0, false
	}
	var col int32
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch >= 'a' && ch <= 'z' {
			ch -= 'a' - 'A'
		}
		if ch < 'A' || ch > 'Z' {
			return 0, false
		}
		col = col*26 + int32(ch-'A'+1)
	}
	col--
	if col < 0 || col >= coord.MaxCols {
		return 0, false
	}
	return col, true
}
