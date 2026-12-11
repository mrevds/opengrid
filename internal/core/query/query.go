// Package query provides sorting, AutoFilter, and Find/Replace over worksheet ranges.
package query

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// SortSpec defines a single sort key column and direction.
type SortSpec struct {
	Col  int32
	Desc bool
}

// SortRange sorts rows within rg by specs (stable sort; empty cells always sort last).
// If hasHeader is true, the first row of rg stays fixed.
func SortRange(sh *workbook.Sheet, rg coord.RangeRef, specs []SortSpec, hasHeader bool) {
	n := rg.Normalize()
	startRow := n.Start.Row
	if hasHeader {
		startRow++
	}
	if startRow >= n.End.Row || len(specs) == 0 {
		return
	}

	numRows := int(n.End.Row - startRow + 1)
	numCols := int(n.End.Col - n.Start.Col + 1)

	type rowData struct {
		origRow    int32
		records    []storage.CellRecord
		values     []value.Value
		comments   []string
		hyperlinks []string
	}

	rows := make([]rowData, numRows)
	for i := 0; i < numRows; i++ {
		r := startRow + int32(i)
		recs := make([]storage.CellRecord, numCols)
		vals := make([]value.Value, numCols)
		comms := make([]string, numCols)
		links := make([]string, numCols)
		for j := 0; j < numCols; j++ {
			ref := coord.CellRef{Row: r, Col: n.Start.Col + int32(j)}
			recs[j] = sh.Grid.GetRecord(ref)
			vals[j] = sh.Grid.RecordToValue(recs[j])
			comms[j] = sh.Comments[ref]
			links[j] = sh.Hyperlinks[ref]
		}
		rows[i] = rowData{origRow: r, records: recs, values: vals, comments: comms, hyperlinks: links}
	}

	sort.SliceStable(rows, func(i, j int) bool {
		for _, sp := range specs {
			cIdx := int(sp.Col - n.Start.Col)
			if cIdx < 0 || cIdx >= numCols {
				continue
			}
			a := rows[i].values[cIdx]
			b := rows[j].values[cIdx]
			// Empty cells always go to the bottom regardless of asc/desc.
			if a.IsEmpty() && b.IsEmpty() {
				continue
			}
			if a.IsEmpty() {
				return false
			}
			if b.IsEmpty() {
				return true
			}
			cmp := funcs.Compare(a, b)
			if cmp == 0 {
				continue
			}
			if sp.Desc {
				return cmp > 0
			}
			return cmp < 0
		}
		return false
	})

	for i, rd := range rows {
		dstRow := startRow + int32(i)
		dRow := dstRow - rd.origRow
		for j, rec := range rd.records {
			if rec.FormulaID != 0 && dRow != 0 {
				raw := sh.FormulaByID(rec.FormulaID)
				if parsed, err := parser.Parse(raw); err == nil {
					rec.FormulaID = sh.InternFormula("=" + ast.ShiftRefs(parsed, dRow, 0).Format())
				}
			}
			dstRef := coord.CellRef{Row: dstRow, Col: n.Start.Col + int32(j)}
			sh.Grid.SetRecord(dstRef, rec)
			if rd.comments[j] != "" {
				sh.Comments[dstRef] = rd.comments[j]
			} else {
				delete(sh.Comments, dstRef)
			}
			if rd.hyperlinks[j] != "" {
				sh.Hyperlinks[dstRef] = rd.hyperlinks[j]
			} else {
				delete(sh.Hyperlinks, dstRef)
			}
		}
	}
	sh.Touch()
}

// ColumnFilter specifies an active filter criterion for one column.
type ColumnFilter struct {
	Col      int32
	Criteria value.Value // e.g. ">100", "Apple", "<>0"
}

// ApplyAutoFilter hides rows in rg (excluding header row) that fail any filter,
// setting RowProps.FilterHidden without overwriting manual RowProps.Hidden.
// Returns the number of visible data rows.
func ApplyAutoFilter(sh *workbook.Sheet, rg coord.RangeRef, filters []ColumnFilter) int {
	n := rg.Normalize()
	visible := 0
	for r := n.Start.Row + 1; r <= n.End.Row; r++ {
		keep := true
		for _, f := range filters {
			v := sh.ValueAt(coord.CellRef{Row: r, Col: f.Col})
			if !funcs.MatchCriteria(v, f.Criteria) {
				keep = false
				break
			}
		}
		props := sh.RowMeta[r]
		props.FilterHidden = !keep
		if props == (workbook.RowProps{}) {
			delete(sh.RowMeta, r)
		} else {
			sh.RowMeta[r] = props
		}
		if keep {
			visible++
		}
	}
	sh.Touch()
	return visible
}

// ClearAutoFilter removes FilterHidden flags and active multi-column filter sets from sh.
func ClearAutoFilter(sh *workbook.Sheet) {
	clear(sh.ColumnFilters)
	for r, p := range sh.RowMeta {
		if !p.FilterHidden {
			continue
		}
		p.FilterHidden = false
		if p == (workbook.RowProps{}) {
			delete(sh.RowMeta, r)
		} else {
			sh.RowMeta[r] = p
		}
	}
	sh.Touch()
}

// FindOptions configures search across a sheet.
type FindOptions struct {
	Query         string
	MatchCase     bool
	WholeCell     bool
	SearchFormula bool
	// Regex treats Query as a Go regular expression (RE2 syntax).
	Regex bool
}

// FindMatch represents a single cell matching a search query.
type FindMatch struct {
	SheetID string        `json:"sheetId"`
	Ref     coord.CellRef `json:"ref"`
	Text    string        `json:"text"`
}

// Matcher tests and rewrites text according to FindOptions.
type Matcher struct {
	opts   FindOptions
	re     *regexp.Regexp
	needle string
}

// NewMatcher compiles opts. A bad regular expression returns a Russian error.
func NewMatcher(opts FindOptions) (*Matcher, error) {
	m := &Matcher{opts: opts}
	if opts.Regex {
		pat := opts.Query
		if opts.WholeCell {
			pat = "^(?:" + pat + ")$"
		}
		if !opts.MatchCase {
			pat = "(?i)" + pat
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			return nil, fmt.Errorf("неверное регулярное выражение: %w", err)
		}
		m.re = re
		return m, nil
	}
	m.needle = opts.Query
	if !opts.MatchCase {
		m.needle = strings.ToLower(m.needle)
	}
	return m, nil
}

// Match reports whether text matches.
func (m *Matcher) Match(text string) bool {
	if m.re != nil {
		return m.re.MatchString(text)
	}
	hay := text
	if !m.opts.MatchCase {
		hay = strings.ToLower(hay)
	}
	if m.opts.WholeCell {
		return hay == m.needle
	}
	return strings.Contains(hay, m.needle)
}

// Replace rewrites every match in text. With Regex, repl may use $1, ${name}.
func (m *Matcher) Replace(text, repl string) string {
	switch {
	case m.re != nil:
		return m.re.ReplaceAllString(text, repl)
	case m.opts.WholeCell:
		return repl
	case m.opts.MatchCase:
		return strings.ReplaceAll(text, m.opts.Query, repl)
	default:
		return replaceFold(text, m.opts.Query, repl)
	}
}

// replaceFold replaces old in s ignoring case (Unicode-aware, so Cyrillic works).
func replaceFold(s, old, repl string) string {
	if old == "" {
		return s
	}
	lowS := []rune(strings.ToLower(s))
	src := []rune(s)
	if len(lowS) != len(src) {
		// Lower-casing changed rune count; fall back to a regexp.
		return regexp.MustCompile("(?i)"+regexp.QuoteMeta(old)).ReplaceAllLiteralString(s, repl)
	}
	lowOld := []rune(strings.ToLower(old))
	var b strings.Builder
	for i := 0; i < len(src); {
		if i+len(lowOld) <= len(src) && string(lowS[i:i+len(lowOld)]) == string(lowOld) {
			b.WriteString(repl)
			i += len(lowOld)
			continue
		}
		b.WriteRune(src[i])
		i++
	}
	return b.String()
}

// FindInSheet returns all cells matching opts (an invalid regex yields no matches).
func FindInSheet(sh *workbook.Sheet, opts FindOptions) []FindMatch {
	out, _ := Find(sh, opts)
	return out
}

// Find returns all cells of sh matching opts in row-major order.
func Find(sh *workbook.Sheet, opts FindOptions) ([]FindMatch, error) {
	if opts.Query == "" {
		return nil, nil
	}
	m, err := NewMatcher(opts)
	if err != nil {
		return nil, err
	}
	bounds, ok := sh.Grid.UsedBounds()
	if !ok {
		return nil, nil
	}
	var matches []FindMatch
	sh.Grid.RangeRect(bounds, func(ref coord.CellRef, rec storage.CellRecord) bool {
		var text string
		if opts.SearchFormula && rec.FormulaID != 0 {
			text = sh.FormulaByID(rec.FormulaID)
		} else {
			text = sh.Grid.RecordToValue(rec).DisplayString()
		}
		if text != "" && m.Match(text) {
			matches = append(matches, FindMatch{SheetID: sh.ID, Ref: ref, Text: text})
		}
		return true
	})
	sort.Slice(matches, func(i, j int) bool {
		a, b := matches[i].Ref, matches[j].Ref
		if a.Row != b.Row {
			return a.Row < b.Row
		}
		return a.Col < b.Col
	})
	return matches, nil
}
