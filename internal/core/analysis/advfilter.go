package analysis

import (
	"fmt"
	"strings"

	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/value"
)

// Advanced Filter criteria, Excel semantics: the first row of the criteria range holds column
// headers of the list; each following row is one alternative (rows are OR-ed), and the non-empty
// cells of a row must all hold (AND). A criterion is "[op]operand" with op one of = <> < > <= >=.
// Without an operator, text means "begins with" and a number means "equals"; "=" alone matches
// empty cells and "<>" alone matches non-empty ones. Text comparisons ignore case and accept the
// wildcards * ? ~.

// AdvFilterCell is one cell of the list: its value and its displayed text.
type AdvFilterCell struct {
	Value value.Value
	Text  string
}

type advCond struct {
	col     int
	op      string
	operand string
	num     float64
	isNum   bool
}

// AdvancedFilter is a compiled criteria range.
type AdvancedFilter struct {
	alts [][]advCond
}

// CompileAdvancedFilter maps criteria headers onto list columns and parses every criterion.
// critRows holds the displayed text of the criteria cells below the header row.
func CompileAdvancedFilter(listHeaders, critHeaders []string, critRows [][]string) (*AdvancedFilter, error) {
	colOf := make([]int, len(critHeaders))
	for j, h := range critHeaders {
		colOf[j] = -1
		key := strings.ToLower(strings.TrimSpace(h))
		if key == "" {
			continue
		}
		for i, lh := range listHeaders {
			if strings.ToLower(strings.TrimSpace(lh)) == key {
				colOf[j] = i
				break
			}
		}
		if colOf[j] < 0 {
			return nil, fmt.Errorf("заголовок «%s» из диапазона условий не найден в исходном диапазоне", strings.TrimSpace(h))
		}
	}
	f := &AdvancedFilter{}
	for _, row := range critRows {
		var alt []advCond
		for j, text := range row {
			if j >= len(colOf) || text == "" {
				continue
			}
			if colOf[j] < 0 {
				return nil, fmt.Errorf("над условием «%s» нет заголовка столбца", text)
			}
			alt = append(alt, parseAdvCond(colOf[j], text))
		}
		f.alts = append(f.alts, alt)
	}
	return f, nil
}

func parseAdvCond(col int, text string) advCond {
	c := advCond{col: col}
	for _, op := range []string{">=", "<=", "<>", "=", ">", "<"} {
		if strings.HasPrefix(text, op) {
			c.op = op
			text = text[len(op):]
			break
		}
	}
	c.operand = text
	if text != "" {
		if p := value.ParseUserInput(text); !p.IsFormula && p.Value.Kind == value.KindNumber {
			c.num, c.isNum = p.Value.Num, true
		}
	}
	return c
}

// Match reports whether a list row satisfies the criteria. A filter with no alternatives, or with
// an alternative that has no conditions, accepts every row.
func (f *AdvancedFilter) Match(row []AdvFilterCell) bool {
	if f == nil || len(f.alts) == 0 {
		return true
	}
	for _, alt := range f.alts {
		ok := true
		for _, c := range alt {
			if c.col >= len(row) || !c.match(row[c.col]) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func (c advCond) match(cell AdvFilterCell) bool {
	empty := cell.Value.Kind == value.KindEmpty || cell.Text == ""
	if c.operand == "" {
		switch c.op {
		case "=":
			return empty
		case "<>":
			return !empty
		}
		return true
	}
	isNum := cell.Value.Kind == value.KindNumber
	textEq := func() bool {
		if isNum && c.isNum {
			return cell.Value.Num == c.num
		}
		if c.isNum && !funcs.HasWildcards(c.operand) {
			return strings.EqualFold(cell.Text, c.operand)
		}
		return funcs.WildcardMatch(cell.Text, c.operand)
	}
	switch c.op {
	case "":
		if c.isNum {
			return textEq()
		}
		return funcs.WildcardMatch(cell.Text, c.operand+"*")
	case "=":
		return textEq()
	case "<>":
		return !textEq()
	}
	// Ordering operators: numbers with numbers, text with text.
	var cmp int
	switch {
	case c.isNum:
		if !isNum {
			return false
		}
		switch {
		case cell.Value.Num < c.num:
			cmp = -1
		case cell.Value.Num > c.num:
			cmp = 1
		}
	default:
		if isNum || empty {
			return false
		}
		cmp = strings.Compare(strings.ToLower(cell.Text), strings.ToLower(c.operand))
	}
	switch c.op {
	case "<":
		return cmp < 0
	case ">":
		return cmp > 0
	case "<=":
		return cmp <= 0
	case ">=":
		return cmp >= 0
	}
	return false
}
