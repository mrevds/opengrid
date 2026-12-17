package workbook

import (
	"fmt"
	"math"
	"strings"

	"opengrid/internal/core/value"
)

// BigDataColumn holds one typed column of an analytical big-data sheet (10M+ rows).
type BigDataColumn struct {
	Name  string    `json:"name"`
	Kind  string    `json:"kind"` // "number", "string", "bool"
	Nums  []float64 `json:"-"`
	Strs  []string  `json:"-"`
	Bools []bool    `json:"-"`
	Nulls []bool    `json:"-"`
}

// BigDataTable stores a read-only columnar dataset backed outside SparseGrid (beyond 1,048,576 rows).
type BigDataTable struct {
	SourcePath   string          `json:"sourcePath"`
	Format       string          `json:"format"` // "csv" or "parquet"
	RowCount     int64           `json:"rowCount"`
	Columns      []BigDataColumn `json:"columns"`
	FilteredRows []int64         `json:"-"` // nil = all rows 0..RowCount-1 visible
}

// VisibleRowCount returns the number of data rows visible under the active filter.
func (t *BigDataTable) VisibleRowCount() int64 {
	if t == nil {
		return 0
	}
	if t.FilteredRows != nil {
		return int64(len(t.FilteredRows))
	}
	return t.RowCount
}

// SourceRowIndex maps a 0-based visible data row index to the underlying row index.
func (t *BigDataTable) SourceRowIndex(visibleRow int64) (int64, bool) {
	if t == nil || visibleRow < 0 {
		return 0, false
	}
	if t.FilteredRows != nil {
		if visibleRow >= int64(len(t.FilteredRows)) {
			return 0, false
		}
		return t.FilteredRows[visibleRow], true
	}
	if visibleRow >= t.RowCount {
		return 0, false
	}
	return visibleRow, true
}

// ClearFilter removes the active row filter so all rows are visible.
func (t *BigDataTable) ClearFilter() {
	if t != nil {
		t.FilteredRows = nil
	}
}

// ValueAt returns the cell value at underlying 0-based row and column index.
func (t *BigDataTable) ValueAt(row int64, col int) value.Value {
	if t == nil || col < 0 || col >= len(t.Columns) || row < 0 || row >= t.RowCount {
		return value.Empty()
	}
	c := t.Columns[col]
	idx := int(row)
	if idx < len(c.Nulls) && c.Nulls[idx] {
		return value.Empty()
	}
	switch c.Kind {
	case "number":
		if idx < len(c.Nums) {
			return value.Number(c.Nums[idx])
		}
	case "bool":
		if idx < len(c.Bools) {
			return value.Bool(c.Bools[idx])
		}
	default:
		if idx < len(c.Strs) {
			return value.String(c.Strs[idx])
		}
	}
	return value.Empty()
}

// VisibleValueAt returns the cell value at 0-based visible data row and column index.
func (t *BigDataTable) VisibleValueAt(visibleRow int64, col int) value.Value {
	rawRow, ok := t.SourceRowIndex(visibleRow)
	if !ok {
		return value.Empty()
	}
	return t.ValueAt(rawRow, col)
}

// ApplyFilter sets FilteredRows according to op ("=", "!=", ">", ">=", "<", "<=", "contains", "clear").
func (t *BigDataTable) ApplyFilter(col int, op string, rawVal string) int64 {
	if t == nil {
		return 0
	}
	normOp := strings.ToLower(strings.TrimSpace(op))
	if normOp == "" || normOp == "clear" || col < 0 || col >= len(t.Columns) {
		t.FilteredRows = nil
		return t.RowCount
	}
	target := value.ParseUserInput(rawVal).Value
	lowerNeedle := strings.ToLower(strings.TrimSpace(rawVal))

	out := make([]int64, 0)
	for r := int64(0); r < t.RowCount; r++ {
		v := t.ValueAt(r, col)
		if matchBigDataCell(v, normOp, target, lowerNeedle) {
			out = append(out, r)
		}
	}
	t.FilteredRows = out
	return int64(len(out))
}

func matchBigDataCell(cell value.Value, op string, target value.Value, lowerNeedle string) bool {
	if op == "contains" {
		return !cell.IsEmpty() && strings.Contains(strings.ToLower(cell.DisplayString()), lowerNeedle)
	}
	if cell.IsEmpty() {
		return op == "!=" && !target.IsEmpty()
	}
	if cell.Kind == value.KindNumber && target.Kind == value.KindNumber {
		switch op {
		case "=":
			return cell.Num == target.Num
		case "!=":
			return cell.Num != target.Num
		case ">":
			return cell.Num > target.Num
		case ">=":
			return cell.Num >= target.Num
		case "<":
			return cell.Num < target.Num
		case "<=":
			return cell.Num <= target.Num
		}
	}
	cs := strings.ToLower(cell.DisplayString())
	switch op {
	case "=":
		return cs == lowerNeedle
	case "!=":
		return cs != lowerNeedle
	case ">":
		return cs > lowerNeedle
	case ">=":
		return cs >= lowerNeedle
	case "<":
		return cs < lowerNeedle
	case "<=":
		return cs <= lowerNeedle
	default:
		return false
	}
}

// Aggregate computes grouped summary statistics across visible rows for pivot aggregation.
func (t *BigDataTable) Aggregate(groupCol, valCol int, agg string) ([]string, [][]value.Value, error) {
	if t == nil {
		return nil, nil, fmt.Errorf("bigdata: nil table")
	}
	if groupCol < 0 || groupCol >= len(t.Columns) {
		return nil, nil, fmt.Errorf("bigdata: group column out of range")
	}
	if valCol < 0 || valCol >= len(t.Columns) {
		return nil, nil, fmt.Errorf("bigdata: value column out of range")
	}
	fn := strings.ToUpper(strings.TrimSpace(agg))
	if fn == "" {
		fn = "SUM"
	}
	type acc struct {
		sum      float64
		count    int64
		numCount int64
		min      float64
		max      float64
		has      bool
	}
	order := make([]string, 0)
	groups := make(map[string]*acc)
	vis := t.VisibleRowCount()
	for vr := int64(0); vr < vis; vr++ {
		gv := t.VisibleValueAt(vr, groupCol)
		gKey := "(blank)"
		if !gv.IsEmpty() {
			gKey = gv.DisplayString()
		}
		a := groups[gKey]
		if a == nil {
			a = &acc{}
			groups[gKey] = a
			order = append(order, gKey)
		}
		vv := t.VisibleValueAt(vr, valCol)
		if !vv.IsEmpty() {
			a.count++
		}
		if vv.Kind == value.KindNumber && !math.IsNaN(vv.Num) {
			a.sum += vv.Num
			a.numCount++
			if !a.has || vv.Num < a.min {
				a.min = vv.Num
			}
			if !a.has || vv.Num > a.max {
				a.max = vv.Num
			}
			a.has = true
		}
	}
	headers := []string{t.Columns[groupCol].Name, fmt.Sprintf("%s(%s)", fn, t.Columns[valCol].Name)}
	rows := make([][]value.Value, 0, len(order))
	for _, gKey := range order {
		a := groups[gKey]
		var outVal value.Value
		switch fn {
		case "COUNT":
			outVal = value.Number(float64(a.count))
		case "AVERAGE":
			if a.numCount > 0 {
				outVal = value.Number(a.sum / float64(a.numCount))
			} else {
				outVal = value.Empty()
			}
		case "MIN":
			if a.has {
				outVal = value.Number(a.min)
			} else {
				outVal = value.Empty()
			}
		case "MAX":
			if a.has {
				outVal = value.Number(a.max)
			} else {
				outVal = value.Empty()
			}
		default:
			outVal = value.Number(a.sum)
		}
		rows = append(rows, []value.Value{value.String(gKey), outVal})
	}
	return headers, rows, nil
}
