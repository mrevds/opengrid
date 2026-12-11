// Package query provides sorting, AutoFilter, and Find/Replace over worksheet ranges.
package query

import (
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
}

// FindMatch represents a single cell matching a search query.
type FindMatch struct {
	SheetID string        `json:"sheetId"`
	Ref     coord.CellRef `json:"ref"`
	Text    string        `json:"text"`
}

// FindInSheet returns all matching cells in sh in row-major order.
func FindInSheet(sh *workbook.Sheet, opts FindOptions) []FindMatch {
	if opts.Query == "" {
		return nil
	}
	needle := opts.Query
	if !opts.MatchCase {
		needle = strings.ToLower(needle)
	}

	bounds, ok := sh.Grid.UsedBounds()
	if !ok {
		return nil
	}

	var matches []FindMatch
	sh.Grid.RangeRect(bounds, func(ref coord.CellRef, rec storage.CellRecord) bool {
		var text string
		if opts.SearchFormula && rec.FormulaID != 0 {
			text = sh.FormulaByID(rec.FormulaID)
		} else {
			text = sh.Grid.RecordToValue(rec).DisplayString()
		}
		hay := text
		if !opts.MatchCase {
			hay = strings.ToLower(hay)
		}
		matched := false
		if opts.WholeCell {
			matched = hay == needle
		} else {
			matched = strings.Contains(hay, needle)
		}
		if matched {
			matches = append(matches, FindMatch{SheetID: sh.ID, Ref: ref, Text: text})
		}
		return true
	})
	return matches
}
