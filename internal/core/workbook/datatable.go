package workbook

import "opengrid/internal/core/coord"

// DataTable is a What-If data table (Data → What-If Analysis → Data Table). Ref covers the whole
// table: the first row and/or first column hold the substituted values and the formulas; the rest
// (Body) holds results computed by putting each value into the input cell(s) and recalculating.
//
//   - Column input only: values go down the first column, formulas run along the first row.
//   - Row input only: values go along the first row, formulas run down the first column.
//   - Both: the formula sits in the top-left corner, row values in the first row and column values
//     in the first column.
type DataTable struct {
	Ref      coord.RangeRef `json:"ref"`
	RowInput *coord.CellRef `json:"rowInput,omitempty"`
	ColInput *coord.CellRef `json:"colInput,omitempty"`
}

// Body returns the result cells (Ref without its first row and first column).
func (d DataTable) Body() coord.RangeRef {
	n := d.Ref.Normalize()
	return coord.RangeRef{Start: coord.CellRef{Row: n.Start.Row + 1, Col: n.Start.Col + 1}, End: n.End}
}

// Clone returns a deep copy.
func (d DataTable) Clone() DataTable {
	out := DataTable{Ref: d.Ref}
	if d.RowInput != nil {
		r := *d.RowInput
		out.RowInput = &r
	}
	if d.ColInput != nil {
		c := *d.ColInput
		out.ColInput = &c
	}
	return out
}

// CloneDataTables deep-copies a slice of data tables.
func CloneDataTables(src []DataTable) []DataTable {
	if src == nil {
		return nil
	}
	out := make([]DataTable, len(src))
	for i, d := range src {
		out[i] = d.Clone()
	}
	return out
}

// DataTableAt returns the index of the data table whose body contains ref, or -1.
func (s *Sheet) DataTableAt(ref coord.CellRef) int {
	for i, d := range s.DataTables {
		if d.Body().Normalize().Contains(ref) {
			return i
		}
	}
	return -1
}
