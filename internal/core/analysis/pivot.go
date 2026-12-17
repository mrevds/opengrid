// Package analysis implements Pivot Tables and analytical aggregations over spreadsheet ranges.
package analysis

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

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

// PivotSpec configures a Pivot Table aggregation over SourceRange or SourceTable (row 0 is header).
type PivotSpec struct {
	SourceSheetID  string
	SourceRange    coord.RangeRef
	SourceTable    string                        // when non-empty, resolves TableSpec by case-insensitive name across wb.Sheets
	RowFieldCol    int32                         // relative column index in SourceRange (0-based)
	HasSubRow      bool                          // true to enable 2-level row grouping + subtotals
	SubRowFieldCol int32                         // relative column index for secondary row grouping
	ColFieldCol    int32                         // -1 when no column breakdown
	ValueFieldCol  int32                         // relative column index to aggregate
	RowFieldCols   []int32                       // multi-level row fields (falls back to RowFieldCol/SubRowFieldCol when empty)
	ColFieldCols   []int32                       // multi-level col fields (falls back to ColFieldCol when empty and >= 0)
	ValueFields    []workbook.PivotValueField    // multiple value columns (falls back to ValueFieldCol/Agg/ShowAs when empty)
	CalcFields     []workbook.PivotCalcField     // calculated measures evaluated per bucket over column sums
	SortByCol      int                           // 1-based output column index to sort top-level row groups, or <=0 for key order
	SortDesc       bool                          // true to sort descending when SortByCol > 0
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

type resolvedValueField struct {
	col    int32
	agg    AggFunc
	label  string
	showAs string
}

type pivotColMeta struct {
	hasColFilter bool
	colKey       string
}

type pivotRowMeta struct {
	prefix []string // length == 0 for Grand Total, 1..L for subtotals and leaf rows
}

type pivotLayout struct {
	sh       *workbook.Sheet
	srcRange coord.RangeRef
	rowCols  []int32
	colCols  []int32
	rowMeta  []pivotRowMeta
	colMeta  []pivotColMeta
}

func isPctShowAs(s string) bool {
	return s == "pct_grand" || s == "pct_row" || s == "pct_col"
}

func resolvePivotSource(wb *workbook.Workbook, spec PivotSpec) (*workbook.Sheet, coord.RangeRef, error) {
	if wb == nil {
		return nil, coord.RangeRef{}, fmt.Errorf("workbook is nil")
	}
	if tblName := strings.TrimSpace(spec.SourceTable); tblName != "" {
		for _, sh := range wb.Sheets {
			for _, tbl := range sh.Tables {
				if strings.EqualFold(tbl.Name, tblName) {
					rg := tbl.Range.Normalize()
					if tbl.HasTotalRow && rg.End.Row > rg.Start.Row {
						rg.End.Row--
					}
					return sh, rg, nil
				}
			}
		}
		return nil, coord.RangeRef{}, fmt.Errorf("source table %q not found", tblName)
	}
	sh, err := wb.SheetByID(spec.SourceSheetID)
	if err != nil {
		return nil, coord.RangeRef{}, err
	}
	return sh, spec.SourceRange.Normalize(), nil
}

func resolveRowCols(spec PivotSpec) []int32 {
	if len(spec.RowFieldCols) > 0 {
		out := make([]int32, len(spec.RowFieldCols))
		copy(out, spec.RowFieldCols)
		return out
	}
	out := []int32{spec.RowFieldCol}
	if spec.HasSubRow && spec.SubRowFieldCol >= 0 {
		out = append(out, spec.SubRowFieldCol)
	}
	return out
}

func resolveColCols(spec PivotSpec) []int32 {
	if len(spec.ColFieldCols) > 0 {
		out := make([]int32, len(spec.ColFieldCols))
		copy(out, spec.ColFieldCols)
		return out
	}
	if spec.ColFieldCol >= 0 {
		return []int32{spec.ColFieldCol}
	}
	return nil
}

func resolveValueFields(sh *workbook.Sheet, srcRange coord.RangeRef, spec PivotSpec) []resolvedValueField {
	defaultAgg := spec.Agg
	if defaultAgg == "" {
		defaultAgg = AggSum
	}
	srcHeader := func(relCol int32) string {
		if relCol < 0 {
			return ""
		}
		return strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: srcRange.Start.Row, Col: srcRange.Start.Col + relCol}).DisplayString())
	}
	if len(spec.ValueFields) > 0 {
		out := make([]resolvedValueField, 0, len(spec.ValueFields))
		for _, vf := range spec.ValueFields {
			agg := AggFunc(strings.ToUpper(strings.TrimSpace(vf.Agg)))
			if agg == "" {
				agg = defaultAgg
			}
			showAs := vf.ShowAs
			if showAs == "" {
				showAs = spec.ShowAs
			}
			label := strings.TrimSpace(vf.Label)
			if label == "" {
				label = srcHeader(vf.Col)
			}
			if label == "" {
				label = string(agg)
			}
			out = append(out, resolvedValueField{
				col:    vf.Col,
				agg:    agg,
				label:  label,
				showAs: showAs,
			})
		}
		return out
	}
	if len(spec.CalcFields) > 0 && spec.ValueFieldCol < 0 {
		return nil
	}
	return []resolvedValueField{{
		col:    spec.ValueFieldCol,
		agg:    defaultAgg,
		label:  string(defaultAgg),
		showAs: spec.ShowAs,
	}}
}

func encodeKeyParts(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(strconv.Itoa(len(p)))
		b.WriteByte(':')
		b.WriteString(p)
	}
	return b.String()
}

func rowPassesFilters(sh *workbook.Sheet, n coord.RangeRef, r int32, spec PivotSpec) bool {
	if strings.TrimSpace(spec.FilterValue) != "" && spec.FilterFieldCol >= 0 {
		fv := strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + spec.FilterFieldCol}).DisplayString())
		if !strings.EqualFold(fv, strings.TrimSpace(spec.FilterValue)) {
			return false
		}
	}
	for fCol, allowed := range spec.SlicerFilters {
		if len(allowed) == 0 {
			continue
		}
		v := sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + fCol}).DisplayString()
		if _, ok := allowed[v]; !ok {
			return false
		}
	}
	return true
}

func extractRowKeys(sh *workbook.Sheet, n coord.RangeRef, r int32, rowCols []int32, dateGroup string) []string {
	keys := make([]string, len(rowCols))
	for i, c := range rowCols {
		v := sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + c})
		if i == 0 {
			keys[i] = formatDateGroupKey(v, dateGroup)
			continue
		}
		s := v.DisplayString()
		if s == "" {
			s = "(blank)"
		}
		keys[i] = s
	}
	return keys
}

func extractColKey(sh *workbook.Sheet, n coord.RangeRef, r int32, colCols []int32) string {
	if len(colCols) == 0 {
		return ""
	}
	parts := make([]string, len(colCols))
	for i, c := range colCols {
		s := sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + c}).DisplayString()
		if s == "" {
			s = "(blank)"
		}
		parts[i] = s
	}
	return strings.Join(parts, " / ")
}

type bucketStats struct {
	accs    []*accumulator
	colSums []float64
	rows    int64
}

func newBucketStats(numVF, srcWidth int) *bucketStats {
	accs := make([]*accumulator, numVF)
	for i := range accs {
		accs[i] = &accumulator{min: math.Inf(1), max: math.Inf(-1)}
	}
	var colSums []float64
	if srcWidth > 0 {
		colSums = make([]float64, srcWidth)
	}
	return &bucketStats{accs: accs, colSums: colSums}
}

func (b *bucketStats) addRow(valValues []value.Value, rowNums []float64) {
	b.rows++
	for i, v := range valValues {
		b.accs[i].add(v)
	}
	for i, x := range rowNums {
		b.colSums[i] += x
	}
}

type bucketKey struct {
	rowEnc string
	colKey string
}

// BuildPivot aggregates SourceRange or SourceTable according to spec and returns headers + rows (with Subtotals & Grand Totals).
func BuildPivot(wb *workbook.Workbook, spec PivotSpec) (PivotResult, error) {
	res, _, err := buildPivotWithLayout(wb, spec)
	return res, err
}

// BuildPivotDrillDown maps a cell (pivotRow, pivotCol) in the materialized pivot output
// (where row 0 is Headers and row 1+ are Rows) back to the matching source headers and rows.
func BuildPivotDrillDown(wb *workbook.Workbook, spec PivotSpec, pivotRow, pivotCol int32) (headers []string, rows [][]value.Value, ok bool) {
	if pivotRow <= 0 || pivotCol < 0 {
		return nil, nil, false
	}
	res, layout, err := buildPivotWithLayout(wb, spec)
	if err != nil {
		return nil, nil, false
	}
	rowIdx := int(pivotRow - 1)
	colIdx := int(pivotCol)
	if rowIdx < 0 || rowIdx >= len(res.Rows) || colIdx >= len(res.Headers) {
		return nil, nil, false
	}

	rm := layout.rowMeta[rowIdx]
	cm := layout.colMeta[colIdx]
	n := layout.srcRange
	sh := layout.sh

	width := int(n.End.Col - n.Start.Col + 1)
	headers = make([]string, width)
	for c := 0; c < width; c++ {
		headers[c] = sh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: n.Start.Col + int32(c)}).DisplayString()
	}

	for r := n.Start.Row + 1; r <= n.End.Row; r++ {
		if !rowPassesFilters(sh, n, r, spec) {
			continue
		}
		if len(rm.prefix) > 0 {
			rKeys := extractRowKeys(sh, n, r, layout.rowCols, spec.DateGroup)
			match := true
			for i, want := range rm.prefix {
				if rKeys[i] != want {
					match = false
					break
				}
			}
			if !match {
				continue
			}
		}
		if cm.hasColFilter {
			ck := extractColKey(sh, n, r, layout.colCols)
			if ck != cm.colKey {
				continue
			}
		}
		rowVals := make([]value.Value, width)
		for c := 0; c < width; c++ {
			rowVals[c] = sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + int32(c)})
		}
		rows = append(rows, rowVals)
	}
	return headers, rows, true
}

func buildPivotWithLayout(wb *workbook.Workbook, spec PivotSpec) (PivotResult, pivotLayout, error) {
	sh, n, err := resolvePivotSource(wb, spec)
	if err != nil {
		return PivotResult{}, pivotLayout{}, err
	}
	if n.End.Row <= n.Start.Row {
		return PivotResult{}, pivotLayout{}, fmt.Errorf("select a table with a header and data (at least 2 rows) for the PivotTable")
	}

	rowCols := resolveRowCols(spec)
	if len(rowCols) == 0 {
		return PivotResult{}, pivotLayout{}, fmt.Errorf("pivot requires at least one row field")
	}
	colCols := resolveColCols(spec)
	valFields := resolveValueFields(sh, n, spec)
	hasCols := len(colCols) > 0
	numRowLevels := len(rowCols)
	numVF := len(valFields)
	numCF := len(spec.CalcFields)
	measuresCount := numVF + numCF

	srcWidth := int(n.End.Col - n.Start.Col + 1)
	srcHeaders := make([]string, srcWidth)
	for c := 0; c < srcWidth; c++ {
		srcHeaders[c] = strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: n.Start.Col + int32(c)}).DisplayString())
	}

	calcSumWidth := 0
	if numCF > 0 {
		calcSumWidth = srcWidth
	}

	buckets := make(map[bucketKey]*bucketStats)
	getBucket := func(rowEnc, ck string) *bucketStats {
		k := bucketKey{rowEnc: rowEnc, colKey: ck}
		if b, ok := buckets[k]; ok {
			return b
		}
		b := newBucketStats(numVF, calcSumWidth)
		buckets[k] = b
		return b
	}

	// children[parentEnc] = set of child keys at next level
	children := make(map[string]map[string]struct{})
	addChild := func(parentEnc, child string) {
		m := children[parentEnc]
		if m == nil {
			m = make(map[string]struct{})
			children[parentEnc] = m
		}
		m[child] = struct{}{}
	}
	colKeysSet := make(map[string]struct{})

	valScratch := make([]value.Value, numVF)
	var numScratch []float64
	if numCF > 0 {
		numScratch = make([]float64, srcWidth)
	}

	for r := n.Start.Row + 1; r <= n.End.Row; r++ {
		if !rowPassesFilters(sh, n, r, spec) {
			continue
		}
		rKeys := extractRowKeys(sh, n, r, rowCols, spec.DateGroup)
		ck := extractColKey(sh, n, r, colCols)
		if hasCols {
			colKeysSet[ck] = struct{}{}
		}
		for i, vf := range valFields {
			if vf.col >= 0 {
				valScratch[i] = sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + vf.col})
			} else {
				valScratch[i] = value.Empty()
			}
		}
		if numCF > 0 {
			for c := 0; c < srcWidth; c++ {
				v := sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + int32(c)})
				if v.Kind == value.KindNumber {
					numScratch[c] = v.Num
				} else {
					numScratch[c] = 0
				}
			}
		}

		// Record tree hierarchy and accumulate all prefix buckets.
		for lvl := 0; lvl < numRowLevels; lvl++ {
			parentEnc := encodeKeyParts(rKeys[:lvl])
			addChild(parentEnc, rKeys[lvl])
			rowEnc := encodeKeyParts(rKeys[:lvl+1])
			if hasCols {
				getBucket(rowEnc, ck).addRow(valScratch, numScratch)
			}
			getBucket(rowEnc, "").addRow(valScratch, numScratch)
		}
		if hasCols {
			getBucket("", ck).addRow(valScratch, numScratch)
		}
		getBucket("", "").addRow(valScratch, numScratch)
	}

	colKeys := make([]string, 0, len(colKeysSet))
	for k := range colKeysSet {
		colKeys = append(colKeys, k)
	}
	slices.Sort(colKeys)

	// Build headers and column metadata.
	headers := make([]string, 0, numRowLevels+len(colKeys)*measuresCount+measuresCount)
	colMeta := make([]pivotColMeta, 0, numRowLevels+len(colKeys)*measuresCount+measuresCount)
	for _, rc := range rowCols {
		h := ""
		if int(rc) >= 0 && int(rc) < len(srcHeaders) {
			h = srcHeaders[rc]
		} else {
			h = sh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: n.Start.Col + rc}).DisplayString()
		}
		headers = append(headers, h)
		colMeta = append(colMeta, pivotColMeta{})
	}
	if !hasCols {
		for _, vf := range valFields {
			headers = append(headers, vf.label)
			colMeta = append(colMeta, pivotColMeta{})
		}
		for _, cf := range spec.CalcFields {
			headers = append(headers, cf.Name)
			colMeta = append(colMeta, pivotColMeta{})
		}
	} else {
		for _, ck := range colKeys {
			if measuresCount == 1 && numVF == 1 {
				headers = append(headers, ck)
				colMeta = append(colMeta, pivotColMeta{hasColFilter: true, colKey: ck})
				continue
			}
			for _, vf := range valFields {
				headers = append(headers, ck+" - "+vf.label)
				colMeta = append(colMeta, pivotColMeta{hasColFilter: true, colKey: ck})
			}
			for _, cf := range spec.CalcFields {
				headers = append(headers, ck+" - "+cf.Name)
				colMeta = append(colMeta, pivotColMeta{hasColFilter: true, colKey: ck})
			}
		}
		if measuresCount == 1 && numVF == 1 {
			headers = append(headers, "Grand Total")
			colMeta = append(colMeta, pivotColMeta{})
		} else {
			for _, vf := range valFields {
				headers = append(headers, "Grand Total - "+vf.label)
				colMeta = append(colMeta, pivotColMeta{})
			}
			for _, cf := range spec.CalcFields {
				headers = append(headers, "Grand Total - "+cf.Name)
				colMeta = append(colMeta, pivotColMeta{})
			}
		}
	}

	grandBucket := buckets[bucketKey{rowEnc: "", colKey: ""}]
	grandTotals := make([]value.Value, numVF)
	for i, vf := range valFields {
		if grandBucket != nil {
			grandTotals[i] = grandBucket.accs[i].result(vf.agg)
		} else {
			grandTotals[i] = (&accumulator{min: math.Inf(1), max: math.Inf(-1)}).result(vf.agg)
		}
	}

	// Helper to append measure cells for a given (rowEnc, ck, isGrandRow, isRowTotalCol) bucket.
	appendMeasures := func(row []value.Value, rowEnc, ck string, rowTotalBucket *bucketStats) []value.Value {
		b := buckets[bucketKey{rowEnc: rowEnc, colKey: ck}]
		if b == nil || b.rows == 0 {
			for i := 0; i < measuresCount; i++ {
				row = append(row, value.Empty())
			}
			return row
		}
		vfVals := make([]value.Value, numVF)
		for i, vf := range valFields {
			rawVal := b.accs[i].result(vf.agg)
			var rtVal, ctVal value.Value
			if !hasCols {
				rtVal = rawVal
				ctVal = grandTotals[i]
			} else {
				if rowTotalBucket != nil {
					rtVal = rowTotalBucket.accs[i].result(vf.agg)
				}
				if ck == "" {
					ctVal = grandTotals[i]
				} else if cb := buckets[bucketKey{rowEnc: "", colKey: ck}]; cb != nil {
					ctVal = cb.accs[i].result(vf.agg)
				}
			}
			vfVals[i] = applyShowAs(rawVal, rtVal, ctVal, grandTotals[i], vf.showAs)
			row = append(row, vfVals[i])
		}
		if numCF > 0 {
			env := buildCalcEnv(srcHeaders, b.colSums, valFields, vfVals)
			for _, cf := range spec.CalcFields {
				cv := evalCalcFormula(cf.Formula, env)
				if cv.Kind == value.KindNumber {
					env[strings.ToLower(strings.TrimSpace(cf.Name))] = cv.Num
				}
				row = append(row, cv)
			}
		}
		return row
	}

	appendMeasureColsForRow := func(row []value.Value, rowEnc string) []value.Value {
		rowTot := buckets[bucketKey{rowEnc: rowEnc, colKey: ""}]
		if !hasCols {
			return appendMeasures(row, rowEnc, "", rowTot)
		}
		for _, ck := range colKeys {
			row = appendMeasures(row, rowEnc, ck, rowTot)
		}
		return appendMeasures(row, rowEnc, "", rowTot)
	}

	sortedChildren := func(parentEnc string) []string {
		m := children[parentEnc]
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		return keys
	}

	type topGroup struct {
		key      string
		rows     [][]value.Value
		rowMeta  []pivotRowMeta
		sortCell value.Value
	}

	topKeys := sortedChildren("")
	groups := make([]topGroup, 0, len(topKeys))

	for _, topKey := range topKeys {
		var grpRows [][]value.Value
		var grpMeta []pivotRowMeta
		emitted := make([]bool, numRowLevels)

		var walk func(lvl int, prefix []string)
		walk = func(lvl int, prefix []string) {
			parentEnc := encodeKeyParts(prefix)
			keys := sortedChildren(parentEnc)
			for _, k := range keys {
				nextPrefix := append(append([]string(nil), prefix...), k)
				for j := lvl; j < numRowLevels; j++ {
					emitted[j] = false
				}
				if lvl == numRowLevels-1 {
					row := make([]value.Value, 0, len(headers))
					for j := 0; j < numRowLevels; j++ {
						if j == numRowLevels-1 || !emitted[j] {
							row = append(row, value.String(nextPrefix[j]))
							emitted[j] = true
						} else {
							row = append(row, value.Empty())
						}
					}
					row = appendMeasureColsForRow(row, encodeKeyParts(nextPrefix))
					grpRows = append(grpRows, row)
					grpMeta = append(grpMeta, pivotRowMeta{prefix: nextPrefix})
					continue
				}
				walk(lvl+1, nextPrefix)
				// Subtotal row for nextPrefix at level lvl.
				subRow := make([]value.Value, 0, len(headers))
				for j := 0; j < numRowLevels; j++ {
					if j == lvl {
						subRow = append(subRow, value.String(k+" Total"))
					} else {
						subRow = append(subRow, value.Empty())
					}
				}
				subRow = appendMeasureColsForRow(subRow, encodeKeyParts(nextPrefix))
				grpRows = append(grpRows, subRow)
				grpMeta = append(grpMeta, pivotRowMeta{prefix: nextPrefix})
			}
		}

		// Seed level 0 with topKey so walk starts cleanly inside topKey.
		emitted[0] = false
		if numRowLevels == 1 {
			row := make([]value.Value, 0, len(headers))
			row = append(row, value.String(topKey))
			row = appendMeasureColsForRow(row, encodeKeyParts([]string{topKey}))
			grpRows = append(grpRows, row)
			grpMeta = append(grpMeta, pivotRowMeta{prefix: []string{topKey}})
		} else {
			walk(1, []string{topKey})
			subRow := make([]value.Value, 0, len(headers))
			subRow = append(subRow, value.String(topKey+" Total"))
			for j := 1; j < numRowLevels; j++ {
				subRow = append(subRow, value.Empty())
			}
			subRow = appendMeasureColsForRow(subRow, encodeKeyParts([]string{topKey}))
			grpRows = append(grpRows, subRow)
			grpMeta = append(grpMeta, pivotRowMeta{prefix: []string{topKey}})
		}

		var sortCell value.Value
		if spec.SortByCol > 0 && spec.SortByCol <= len(headers) {
			cIdx := spec.SortByCol - 1
			if cIdx == 0 {
				sortCell = value.String(topKey)
			} else if len(grpRows) > 0 {
				sortCell = grpRows[len(grpRows)-1][cIdx]
			}
		}
		groups = append(groups, topGroup{
			key:      topKey,
			rows:     grpRows,
			rowMeta:  grpMeta,
			sortCell: sortCell,
		})
	}

	if spec.SortByCol > 0 && spec.SortByCol <= len(headers) {
		slices.SortStableFunc(groups, func(a, b topGroup) int {
			if cmp := comparePivotSortValues(a.sortCell, b.sortCell, spec.SortDesc); cmp != 0 {
				return cmp
			}
			return strings.Compare(a.key, b.key)
		})
	}

	rows := make([][]value.Value, 0, len(topKeys)*2+1)
	rowMeta := make([]pivotRowMeta, 0, len(topKeys)*2+1)
	for _, g := range groups {
		rows = append(rows, g.rows...)
		rowMeta = append(rowMeta, g.rowMeta...)
	}

	// Grand Total bottom row.
	totalRow := make([]value.Value, 0, len(headers))
	totalRow = append(totalRow, value.String("Grand Total"))
	for j := 1; j < numRowLevels; j++ {
		totalRow = append(totalRow, value.Empty())
	}
	totalRow = appendMeasureColsForRow(totalRow, "")
	rows = append(rows, totalRow)
	rowMeta = append(rowMeta, pivotRowMeta{})

	allPct := false
	if len(valFields) > 0 && numCF == 0 {
		allPct = true
		for _, vf := range valFields {
			if !isPctShowAs(vf.showAs) {
				allPct = false
				break
			}
		}
	} else if isPctShowAs(spec.ShowAs) {
		allPct = true
	}

	return PivotResult{
		Headers: headers,
		Rows:    rows,
		IsPct:   allPct,
	}, pivotLayout{
		sh:       sh,
		srcRange: n,
		rowCols:  rowCols,
		colCols:  colCols,
		rowMeta:  rowMeta,
		colMeta:  colMeta,
	}, nil
}

func comparePivotSortValues(a, b value.Value, desc bool) int {
	aEmpty := a.IsEmpty()
	bEmpty := b.IsEmpty()
	if aEmpty && bEmpty {
		return 0
	}
	if aEmpty != bEmpty {
		if aEmpty {
			return 1
		}
		return -1
	}
	var cmp int
	switch {
	case a.Kind == value.KindNumber && b.Kind == value.KindNumber:
		if a.Num < b.Num {
			cmp = -1
		} else if a.Num > b.Num {
			cmp = 1
		}
	case a.Kind == value.KindNumber && b.Kind != value.KindNumber:
		cmp = -1
	case a.Kind != value.KindNumber && b.Kind == value.KindNumber:
		cmp = 1
	default:
		cmp = strings.Compare(strings.ToLower(a.DisplayString()), strings.ToLower(b.DisplayString()))
	}
	if desc {
		return -cmp
	}
	return cmp
}

func buildCalcEnv(srcHeaders []string, colSums []float64, valFields []resolvedValueField, vfVals []value.Value) map[string]float64 {
	env := make(map[string]float64, len(srcHeaders)+len(valFields))
	for i, h := range srcHeaders {
		key := strings.ToLower(strings.TrimSpace(h))
		if key != "" && i < len(colSums) {
			env[key] = colSums[i]
		}
	}
	for i, vf := range valFields {
		key := strings.ToLower(strings.TrimSpace(vf.label))
		if key != "" && i < len(vfVals) && vfVals[i].Kind == value.KindNumber {
			if _, exists := env[key]; !exists {
				env[key] = vfVals[i].Num
			}
		}
	}
	return env
}

func evalCalcFormula(formula string, env map[string]float64) value.Value {
	expr := strings.TrimSpace(formula)
	expr = strings.TrimSpace(strings.TrimPrefix(expr, "="))
	if expr == "" {
		return value.Error(value.ErrValue)
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		if k != "" {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}
		return keys[i] < keys[j]
	})

	p := &calcExprParser{
		s:          expr,
		env:        env,
		sortedKeys: keys,
	}
	res, errCode := p.parseExpr()
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	p.skipSpace()
	if p.pos < len(p.s) {
		return value.Error(value.ErrValue)
	}
	if math.IsNaN(res) || math.IsInf(res, 0) {
		return value.Error(value.ErrNum)
	}
	return value.Number(res)
}

type calcExprParser struct {
	s          string
	pos        int
	env        map[string]float64
	sortedKeys []string
}

func (p *calcExprParser) skipSpace() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t' || p.s[p.pos] == '\n' || p.s[p.pos] == '\r') {
		p.pos++
	}
}

func (p *calcExprParser) parseExpr() (float64, value.ErrorCode) {
	lhs, err := p.parseTerm()
	if err != value.ErrNone {
		return 0, err
	}
	for {
		p.skipSpace()
		if p.pos >= len(p.s) {
			return lhs, value.ErrNone
		}
		op := p.s[p.pos]
		if op != '+' && op != '-' {
			return lhs, value.ErrNone
		}
		p.pos++
		rhs, err := p.parseTerm()
		if err != value.ErrNone {
			return 0, err
		}
		if op == '+' {
			lhs += rhs
		} else {
			lhs -= rhs
		}
	}
}

func (p *calcExprParser) parseTerm() (float64, value.ErrorCode) {
	lhs, err := p.parsePower()
	if err != value.ErrNone {
		return 0, err
	}
	for {
		p.skipSpace()
		if p.pos >= len(p.s) {
			return lhs, value.ErrNone
		}
		op := p.s[p.pos]
		if op != '*' && op != '/' {
			return lhs, value.ErrNone
		}
		p.pos++
		rhs, err := p.parsePower()
		if err != value.ErrNone {
			return 0, err
		}
		if op == '*' {
			lhs *= rhs
		} else {
			if rhs == 0 {
				return 0, value.ErrDiv0
			}
			lhs /= rhs
		}
	}
}

func (p *calcExprParser) parsePower() (float64, value.ErrorCode) {
	base, err := p.parseUnary()
	if err != value.ErrNone {
		return 0, err
	}
	p.skipSpace()
	if p.pos < len(p.s) && p.s[p.pos] == '^' {
		p.pos++
		exp, err := p.parsePower()
		if err != value.ErrNone {
			return 0, err
		}
		return math.Pow(base, exp), value.ErrNone
	}
	return base, value.ErrNone
}

func (p *calcExprParser) parseUnary() (float64, value.ErrorCode) {
	p.skipSpace()
	if p.pos < len(p.s) && (p.s[p.pos] == '+' || p.s[p.pos] == '-') {
		op := p.s[p.pos]
		p.pos++
		v, err := p.parseUnary()
		if err != value.ErrNone {
			return 0, err
		}
		if op == '-' {
			return -v, value.ErrNone
		}
		return v, value.ErrNone
	}
	return p.parsePrimary()
}

func isCalcBoundary(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' ||
		ch == '+' || ch == '-' || ch == '*' || ch == '/' || ch == '^' || ch == ')'
}

func (p *calcExprParser) parsePrimary() (float64, value.ErrorCode) {
	p.skipSpace()
	if p.pos >= len(p.s) {
		return 0, value.ErrValue
	}
	ch := p.s[p.pos]
	if ch == '(' {
		p.pos++
		v, err := p.parseExpr()
		if err != value.ErrNone {
			return 0, err
		}
		p.skipSpace()
		if p.pos >= len(p.s) || p.s[p.pos] != ')' {
			return 0, value.ErrValue
		}
		p.pos++
		return v, value.ErrNone
	}
	if ch == '\'' || ch == '"' || ch == '[' {
		closeCh := ch
		if ch == '[' {
			closeCh = ']'
		}
		p.pos++
		start := p.pos
		for p.pos < len(p.s) && p.s[p.pos] != closeCh {
			p.pos++
		}
		if p.pos >= len(p.s) {
			return 0, value.ErrValue
		}
		name := strings.ToLower(strings.TrimSpace(p.s[start:p.pos]))
		p.pos++
		val, ok := p.env[name]
		if !ok {
			return 0, value.ErrName
		}
		return val, value.ErrNone
	}
	if (ch >= '0' && ch <= '9') || ch == '.' {
		start := p.pos
		for p.pos < len(p.s) {
			c := p.s[p.pos]
			if (c >= '0' && c <= '9') || c == '.' {
				p.pos++
				continue
			}
			if (c == 'e' || c == 'E') && p.pos > start {
				p.pos++
				if p.pos < len(p.s) && (p.s[p.pos] == '+' || p.s[p.pos] == '-') {
					p.pos++
				}
				continue
			}
			break
		}
		num, err := strconv.ParseFloat(p.s[start:p.pos], 64)
		if err != nil {
			return 0, value.ErrValue
		}
		return num, value.ErrNone
	}
	// Match longest known field name case-insensitively at token boundary.
	rest := p.s[p.pos:]
	for _, k := range p.sortedKeys {
		if len(rest) >= len(k) && strings.EqualFold(rest[:len(k)], k) {
			if len(rest) == len(k) || isCalcBoundary(rest[len(k)]) {
				p.pos += len(k)
				return p.env[k], value.ErrNone
			}
		}
	}
	// Fallback: consume identifier to report #NAME?.
	start := p.pos
	for p.pos < len(p.s) {
		r := rune(p.s[p.pos])
		if p.s[p.pos] < 0x80 {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && p.s[p.pos] != '_' {
				break
			}
			p.pos++
		} else {
			p.pos++
		}
	}
	if p.pos == start {
		return 0, value.ErrValue
	}
	name := strings.ToLower(p.s[start:p.pos])
	if val, ok := p.env[name]; ok {
		return val, value.ErrNone
	}
	return 0, value.ErrName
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
