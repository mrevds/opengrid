// Package analysis implements Pivot Tables and analytical aggregations over spreadsheet ranges.
package analysis

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// AggFunc selects the aggregation function used in Pivot Tables.
type AggFunc string

// Supported Pivot Table aggregation functions.
const (
	AggSum   AggFunc = "SUM"
	AggCount AggFunc = "COUNT"
	AggAvg   AggFunc = "AVERAGE"
	AggMin   AggFunc = "MIN"
	AggMax   AggFunc = "MAX"
)

// PivotSpec configures a Pivot Table v2 aggregation over SourceRange (row 0 is header).
type PivotSpec struct {
	SourceSheetID  string
	SourceRange    coord.RangeRef
	RowFieldCol    int32                         // relative column index in SourceRange (0-based)
	HasSubRow      bool                          // true to enable 2-level row grouping + subtotals
	SubRowFieldCol int32                         // relative column index for secondary row grouping
	ColFieldCol    int32                         // -1 when no column breakdown
	ValueFieldCol  int32                         // relative column index to aggregate
	FilterFieldCol int32                         // relative column index for report filter (active when FilterValue != "")
	FilterValue    string                        // non-empty string filters source rows where cell matches (case-insensitive)
	Agg            AggFunc                       // SUM, COUNT, AVERAGE, MIN, MAX
	ShowAs         string                        // "", "pct_grand", "pct_row", "pct_col"
	DateGroup      string                        // "", "year", "quarter", "month"
	SlicerFilters  map[int32]map[string]struct{} // relative source col -> allowed display values (AND across fields)
}

// PivotResult is the materialized 2D table produced by BuildPivot.
type PivotResult struct {
	Headers []string
	Rows    [][]value.Value
	IsPct   bool // true when ShowAs is a percentage mode (0..1 fractions)
}

type accumulator struct {
	sum      float64
	count    int64
	numCount int64
	min      float64
	max      float64
	has      bool
}

func (a *accumulator) add(v value.Value) {
	if v.Kind == value.KindNumber {
		a.sum += v.Num
		a.numCount++
		if !a.has || v.Num < a.min {
			a.min = v.Num
		}
		if !a.has || v.Num > a.max {
			a.max = v.Num
		}
		a.has = true
	}
	if !v.IsEmpty() {
		a.count++
	}
}

func (a *accumulator) result(fn AggFunc) value.Value {
	switch fn {
	case AggCount:
		return value.Number(float64(a.count))
	case AggSum:
		if !a.has {
			return value.Number(0)
		}
		return value.Number(a.sum)
	case AggAvg:
		if !a.has || a.numCount == 0 {
			return value.Empty()
		}
		return value.Number(a.sum / float64(a.numCount))
	case AggMin:
		if !a.has {
			return value.Empty()
		}
		return value.Number(a.min)
	case AggMax:
		if !a.has {
			return value.Empty()
		}
		return value.Number(a.max)
	default:
		return value.Number(a.sum)
	}
}

// DateOf interprets v as a calendar date: an Excel serial number (1900 system) or
// text in ISO / Russian / US layouts. It reports false for anything else.
func DateOf(v value.Value) (time.Time, bool) {
	switch v.Kind {
	case value.KindNumber:
		if v.Num >= 1 && v.Num < 2958466 {
			epoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
			return epoch.AddDate(0, 0, int(math.Floor(v.Num))), true
		}
	case value.KindString:
		s := strings.TrimSpace(v.Str)
		for _, layout := range []string{"2006-01-02", "02.01.2006", "2006/01/02", "01/02/2006"} {
			if parsed, err := time.Parse(layout, s); err == nil {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}

func formatDateGroupKey(v value.Value, mode string) string {
	if mode == "" {
		s := v.DisplayString()
		if s == "" {
			return "(blank)"
		}
		return s
	}
	dt, ok := DateOf(v)
	if !ok {
		s := v.DisplayString()
		if s == "" {
			return "(blank)"
		}
		return s
	}
	switch strings.ToLower(mode) {
	case "year":
		return fmt.Sprintf("%04d", dt.Year())
	case "quarter":
		q := (int(dt.Month())-1)/3 + 1
		return fmt.Sprintf("%04d-Q%d", dt.Year(), q)
	case "month":
		return fmt.Sprintf("%04d-%02d", dt.Year(), int(dt.Month()))
	default:
		return v.DisplayString()
	}
}

func applyShowAs(val, rowTotal, colTotal, grandTotal value.Value, showAs string) value.Value {
	if showAs == "" || val.Kind != value.KindNumber {
		return val
	}
	var denom float64
	switch showAs {
	case "pct_grand":
		if grandTotal.Kind == value.KindNumber {
			denom = grandTotal.Num
		}
	case "pct_row":
		if rowTotal.Kind == value.KindNumber {
			denom = rowTotal.Num
		}
	case "pct_col":
		if colTotal.Kind == value.KindNumber {
			denom = colTotal.Num
		}
	default:
		return val
	}
	if denom == 0 {
		return value.Number(0)
	}
	return value.Number(val.Num / denom)
}

// BuildPivot aggregates SourceRange according to spec and returns headers + rows (with Subtotals & Grand Totals).
func BuildPivot(wb *workbook.Workbook, spec PivotSpec) (PivotResult, error) {
	sh, err := wb.SheetByID(spec.SourceSheetID)
	if err != nil {
		return PivotResult{}, err
	}
	n := spec.SourceRange.Normalize()
	if n.End.Row <= n.Start.Row {
		return PivotResult{}, fmt.Errorf("выделите таблицу с заголовком и данными (минимум 2 строки) для сводной таблицы")
	}

	useSubRow := spec.HasSubRow && spec.SubRowFieldCol >= 0
	useFilter := strings.TrimSpace(spec.FilterValue) != "" && spec.FilterFieldCol >= 0
	filterWant := strings.TrimSpace(spec.FilterValue)

	type pairKey struct{ rk, sk string }
	type cellBucket struct{ rk, sk, ck string }

	rowKeysSet := make(map[string]struct{})
	subKeysByRow := make(map[string]map[string]struct{})
	colKeysSet := make(map[string]struct{})

	buckets := make(map[cellBucket]*accumulator)
	pairTotals := make(map[pairKey]*accumulator)
	groupColTotals := make(map[cellBucket]*accumulator) // sk == ""
	groupTotals := make(map[string]*accumulator)
	colTotals := make(map[string]*accumulator)
	grandTotal := &accumulator{min: math.Inf(1), max: math.Inf(-1)}

	getBucket := func(m map[cellBucket]*accumulator, k cellBucket) *accumulator {
		if a, ok := m[k]; ok {
			return a
		}
		a := &accumulator{min: math.Inf(1), max: math.Inf(-1)}
		m[k] = a
		return a
	}
	getPair := func(m map[pairKey]*accumulator, k pairKey) *accumulator {
		if a, ok := m[k]; ok {
			return a
		}
		a := &accumulator{min: math.Inf(1), max: math.Inf(-1)}
		m[k] = a
		return a
	}
	getStr := func(m map[string]*accumulator, k string) *accumulator {
		if a, ok := m[k]; ok {
			return a
		}
		a := &accumulator{min: math.Inf(1), max: math.Inf(-1)}
		m[k] = a
		return a
	}

	for r := n.Start.Row + 1; r <= n.End.Row; r++ {
		if useFilter {
			fv := strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + spec.FilterFieldCol}).DisplayString())
			if !strings.EqualFold(fv, filterWant) {
				continue
			}
		}
		if len(spec.SlicerFilters) > 0 {
			skip := false
			for fCol, allowed := range spec.SlicerFilters {
				if len(allowed) == 0 {
					continue
				}
				v := sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + fCol}).DisplayString()
				if _, ok := allowed[v]; !ok {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
		}

		rkVal := sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + spec.RowFieldCol})
		rk := formatDateGroupKey(rkVal, spec.DateGroup)

		sk := ""
		if useSubRow {
			sk = sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + spec.SubRowFieldCol}).DisplayString()
			if sk == "" {
				sk = "(blank)"
			}
		}

		ck := string(spec.Agg)
		if spec.ColFieldCol >= 0 {
			ck = sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + spec.ColFieldCol}).DisplayString()
			if ck == "" {
				ck = "(blank)"
			}
		}
		val := sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + spec.ValueFieldCol})

		rowKeysSet[rk] = struct{}{}
		if useSubRow {
			if subKeysByRow[rk] == nil {
				subKeysByRow[rk] = make(map[string]struct{})
			}
			subKeysByRow[rk][sk] = struct{}{}
		}
		colKeysSet[ck] = struct{}{}

		getBucket(buckets, cellBucket{rk, sk, ck}).add(val)
		getPair(pairTotals, pairKey{rk, sk}).add(val)
		getBucket(groupColTotals, cellBucket{rk, "", ck}).add(val)
		getStr(groupTotals, rk).add(val)
		getStr(colTotals, ck).add(val)
		grandTotal.add(val)
	}

	rowKeys := make([]string, 0, len(rowKeysSet))
	for k := range rowKeysSet {
		rowKeys = append(rowKeys, k)
	}
	slices.Sort(rowKeys)

	colKeys := make([]string, 0, len(colKeysSet))
	for k := range colKeysSet {
		colKeys = append(colKeys, k)
	}
	slices.Sort(colKeys)

	rowHeader := sh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: n.Start.Col + spec.RowFieldCol}).DisplayString()
	headers := make([]string, 0, len(colKeys)+3)
	headers = append(headers, rowHeader)
	if useSubRow {
		subHeader := sh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: n.Start.Col + spec.SubRowFieldCol}).DisplayString()
		headers = append(headers, subHeader)
	}
	headers = append(headers, colKeys...)
	if spec.ColFieldCol >= 0 {
		headers = append(headers, "Общий итог")
	}

	gtVal := grandTotal.result(spec.Agg)
	rows := make([][]value.Value, 0, len(rowKeys)*2+1)

	for _, rk := range rowKeys {
		if !useSubRow {
			row := make([]value.Value, 0, len(headers))
			row = append(row, value.String(rk))
			rtVal := groupTotals[rk].result(spec.Agg)
			for _, ck := range colKeys {
				ctVal := colTotals[ck].result(spec.Agg)
				if acc, ok := buckets[cellBucket{rk, "", ck}]; ok {
					row = append(row, applyShowAs(acc.result(spec.Agg), rtVal, ctVal, gtVal, spec.ShowAs))
				} else {
					row = append(row, value.Empty())
				}
			}
			if spec.ColFieldCol >= 0 {
				row = append(row, applyShowAs(rtVal, rtVal, gtVal, gtVal, spec.ShowAs))
			}
			rows = append(rows, row)
			continue
		}

		// 2-level row grouping: emit each sub-row, then a Subtotal row for rk.
		subKeys := make([]string, 0, len(subKeysByRow[rk]))
		for sk := range subKeysByRow[rk] {
			subKeys = append(subKeys, sk)
		}
		slices.Sort(subKeys)

		for idx, sk := range subKeys {
			row := make([]value.Value, 0, len(headers))
			if idx == 0 {
				row = append(row, value.String(rk))
			} else {
				row = append(row, value.Empty())
			}
			row = append(row, value.String(sk))
			rtVal := pairTotals[pairKey{rk, sk}].result(spec.Agg)
			for _, ck := range colKeys {
				ctVal := colTotals[ck].result(spec.Agg)
				if acc, ok := buckets[cellBucket{rk, sk, ck}]; ok {
					row = append(row, applyShowAs(acc.result(spec.Agg), rtVal, ctVal, gtVal, spec.ShowAs))
				} else {
					row = append(row, value.Empty())
				}
			}
			if spec.ColFieldCol >= 0 {
				row = append(row, applyShowAs(rtVal, rtVal, gtVal, gtVal, spec.ShowAs))
			}
			rows = append(rows, row)
		}

		// Subtotal row for primary group rk.
		subRow := make([]value.Value, 0, len(headers))
		subRow = append(subRow, value.String(rk+" Итог"), value.Empty())
		grpTot := groupTotals[rk].result(spec.Agg)
		for _, ck := range colKeys {
			ctVal := colTotals[ck].result(spec.Agg)
			if acc, ok := groupColTotals[cellBucket{rk, "", ck}]; ok {
				subRow = append(subRow, applyShowAs(acc.result(spec.Agg), grpTot, ctVal, gtVal, spec.ShowAs))
			} else {
				subRow = append(subRow, value.Empty())
			}
		}
		if spec.ColFieldCol >= 0 {
			subRow = append(subRow, applyShowAs(grpTot, grpTot, gtVal, gtVal, spec.ShowAs))
		}
		rows = append(rows, subRow)
	}

	// Grand Total bottom row.
	totalRow := make([]value.Value, 0, len(headers))
	totalRow = append(totalRow, value.String("Общий итог"))
	if useSubRow {
		totalRow = append(totalRow, value.Empty())
	}
	for _, ck := range colKeys {
		ctVal := colTotals[ck].result(spec.Agg)
		totalRow = append(totalRow, applyShowAs(ctVal, gtVal, ctVal, gtVal, spec.ShowAs))
	}
	if spec.ColFieldCol >= 0 {
		totalRow = append(totalRow, applyShowAs(gtVal, gtVal, gtVal, gtVal, spec.ShowAs))
	}
	rows = append(rows, totalRow)

	return PivotResult{
		Headers: headers,
		Rows:    rows,
		IsPct:   spec.ShowAs == "pct_grand" || spec.ShowAs == "pct_row" || spec.ShowAs == "pct_col",
	}, nil
}

// WritePivotToSheet writes a PivotResult into dst starting at origin.
func WritePivotToSheet(dst *workbook.Sheet, origin coord.CellRef, res PivotResult) {
	for c, h := range res.Headers {
		dst.Grid.SetValue(coord.CellRef{Row: origin.Row, Col: origin.Col + int32(c)}, value.String(h))
	}
	for r, row := range res.Rows {
		for c, v := range row {
			dst.Grid.SetValue(coord.CellRef{Row: origin.Row + int32(r) + 1, Col: origin.Col + int32(c)}, v)
		}
	}
	dst.Touch()
}
