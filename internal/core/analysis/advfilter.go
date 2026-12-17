package analysis

import (
	"fmt"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/eval"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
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
	col        int
	op         string
	operand    string
	num        float64
	isNum      bool
	formulaAST ast.Expr
	critRow    int32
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
			return nil, fmt.Errorf("criteria header %q not found in source range", strings.TrimSpace(h))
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
				return nil, fmt.Errorf("missing column header above criteria %q", text)
			}
			alt = append(alt, parseAdvCond(colOf[j], text))
		}
		f.alts = append(f.alts, alt)
	}
	return f, nil
}

// CompileAdvancedFilterWithFormulas compiles criteria supporting both column-header criteria and
// computed formula criteria (columns whose header is blank or does not match any list header and
// whose criteria cells hold formulas starting with "=").
func CompileAdvancedFilterWithFormulas(listHeaders, critHeaders []string, critInputs [][]string) (*AdvancedFilter, error) {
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
	}
	hasFormula := make([]bool, len(critHeaders))
	f := &AdvancedFilter{}
	for r, row := range critInputs {
		var alt []advCond
		for j, text := range row {
			if j >= len(colOf) || text == "" {
				continue
			}
			if colOf[j] >= 0 {
				alt = append(alt, parseAdvCond(colOf[j], text))
				continue
			}
			if strings.HasPrefix(text, "=") {
				parsed, err := parser.Parse(text)
				if err != nil {
					return nil, fmt.Errorf("criteria formula %q: %w", text, err)
				}
				hasFormula[j] = true
				alt = append(alt, advCond{
					col:        -1,
					formulaAST: parsed,
					critRow:    int32(r),
				})
				continue
			}
			if h := strings.TrimSpace(critHeaders[j]); h != "" {
				return nil, fmt.Errorf("criteria header %q not found in source range", h)
			}
			return nil, fmt.Errorf("missing column header above criteria %q", text)
		}
		f.alts = append(f.alts, alt)
	}
	for j, h := range critHeaders {
		if colOf[j] < 0 && strings.TrimSpace(h) != "" && !hasFormula[j] {
			return nil, fmt.Errorf("criteria header %q not found in source range", strings.TrimSpace(h))
		}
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
	return f.MatchWithRow(nil, "", 0, 0, row)
}

// MatchWithRow reports whether data row rowIdx (0-based relative to listStartRow) satisfies the
// criteria, evaluating any computed formula criteria against wb/sheetID.
func (f *AdvancedFilter) MatchWithRow(wb *workbook.Workbook, sheetID string, listStartRow int32, rowIdx int, row []AdvFilterCell) bool {
	if f == nil || len(f.alts) == 0 {
		return true
	}
	var ev *eval.Evaluator
	for _, alt := range f.alts {
		ok := true
		for _, c := range alt {
			if c.formulaAST != nil {
				if wb == nil {
					ok = false
					break
				}
				if ev == nil {
					ev = eval.New(nil)
				}
				shifted := ast.ShiftRefs(c.formulaAST, int32(rowIdx), 0)
				res := ev.Eval(wb, sheetID, coord.CellRef{Row: listStartRow + int32(rowIdx)}, shifted)
				if !((res.Kind == value.KindBool && res.Bool) || (res.Kind == value.KindNumber && res.Num != 0)) {
					ok = false
					break
				}
				continue
			}
			if c.col < 0 || c.col >= len(row) || !c.match(row[c.col]) {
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
