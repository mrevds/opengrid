package analysis

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

var (
	queryExcelEpoch = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	queryFuncReg    = funcs.NewDefaultRegistry()
)

// RunPowerQuery executes a step-based Power Query pipeline against wb and returns a SQLResult table.
func RunPowerQuery(wb *workbook.Workbook, q workbook.PowerQuery) (SQLResult, error) {
	if wb == nil {
		return SQLResult{}, fmt.Errorf("query: workbook is nil")
	}

	res, hasData, err := loadQuerySource(wb, q)
	if err != nil {
		return SQLResult{}, err
	}
	if !hasData {
		return SQLResult{}, nil
	}

	for i, step := range q.Steps {
		res, err = applyQueryStep(wb, res, step)
		if err != nil {
			return SQLResult{}, fmt.Errorf("query: step %d (%s): %w", i, step.Kind, err)
		}
	}
	return res, nil
}

func loadQuerySource(wb *workbook.Workbook, q workbook.PowerQuery) (SQLResult, bool, error) {
	if tblName := strings.TrimSpace(q.SourceTable); tblName != "" {
		for _, sh := range wb.Sheets {
			for _, tbl := range sh.Tables {
				if strings.EqualFold(tbl.Name, tblName) {
					return readQuerySheetTable(sh, tbl.Range.Normalize()), true, nil
				}
			}
		}
		return SQLResult{}, false, fmt.Errorf("query: table %q not found", q.SourceTable)
	}

	sh, err := resolveQuerySheet(wb, q.SourceSheet)
	if err != nil {
		return SQLResult{}, false, err
	}

	var rg coord.RangeRef
	if rawRange := strings.TrimSpace(q.SourceRange); rawRange != "" {
		parsed, err := parseQueryRange(rawRange)
		if err != nil {
			return SQLResult{}, false, fmt.Errorf("query: invalid source range %q: %w", q.SourceRange, err)
		}
		rg = parsed
	} else {
		ub, ok := sh.Grid.UsedBounds()
		if !ok {
			return SQLResult{}, false, nil
		}
		rg = ub
	}

	return readQuerySheetTable(sh, rg.Normalize()), true, nil
}

func resolveQuerySheet(wb *workbook.Workbook, ref string) (*workbook.Sheet, error) {
	key := strings.TrimSpace(ref)
	if key == "" {
		return nil, fmt.Errorf("query: source sheet is required")
	}
	if sh, err := wb.SheetByID(key); err == nil {
		return sh, nil
	}
	if sh, err := wb.SheetByName(key); err == nil {
		return sh, nil
	}
	return nil, fmt.Errorf("query: sheet %q not found", ref)
}

func parseQueryRange(raw string) (coord.RangeRef, error) {
	s := strings.TrimSpace(raw)
	if idx := strings.LastIndexByte(s, '!'); idx >= 0 {
		s = s[idx+1:]
	}
	s = strings.ReplaceAll(s, "$", "")
	return coord.ParseRangeA1(s)
}

func readQuerySheetTable(sh *workbook.Sheet, rg coord.RangeRef) SQLResult {
	n := rg.Normalize()
	colCount := int(n.End.Col - n.Start.Col + 1)
	cols := make([]string, 0, colCount)
	for c := n.Start.Col; c <= n.End.Col; c++ {
		h := strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: c}).DisplayString())
		if h == "" {
			h = coord.ColToName(c)
		}
		cols = append(cols, h)
	}

	rowCount := int(n.End.Row - n.Start.Row)
	if rowCount <= 0 {
		return SQLResult{Columns: cols}
	}
	rows := make([][]value.Value, 0, rowCount)
	for r := n.Start.Row + 1; r <= n.End.Row; r++ {
		row := make([]value.Value, colCount)
		for c := 0; c < colCount; c++ {
			row[c] = sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + int32(c)})
		}
		rows = append(rows, row)
	}
	return SQLResult{Columns: cols, Rows: rows}
}

func findQueryCol(cols []string, name string) int {
	want := strings.TrimSpace(name)
	for i, c := range cols {
		if strings.EqualFold(c, want) {
			return i
		}
	}
	return -1
}

func applyQueryStep(wb *workbook.Workbook, tbl SQLResult, step workbook.QueryStep) (SQLResult, error) {
	switch strings.ToLower(strings.TrimSpace(step.Kind)) {
	case "filter":
		return stepFilter(tbl, step)
	case "select_cols":
		return stepSelectCols(tbl, step)
	case "sort":
		return stepSort(tbl, step)
	case "dedup":
		return stepDedup(tbl, step)
	case "unpivot":
		return stepUnpivot(tbl, step)
	case "join":
		return stepJoin(wb, tbl, step)
	case "group":
		return stepGroup(tbl, step)
	case "column_types":
		return stepColumnTypes(tbl, step)
	case "computed_col":
		return stepComputedCol(tbl, step)
	default:
		return SQLResult{}, fmt.Errorf("unsupported step kind %q", step.Kind)
	}
}

func stepFilter(tbl SQLResult, step workbook.QueryStep) (SQLResult, error) {
	colIdx := findQueryCol(tbl.Columns, step.Column)
	if colIdx < 0 {
		return SQLResult{}, fmt.Errorf("column %q not found", step.Column)
	}
	op := strings.ToLower(strings.TrimSpace(step.Operator))
	switch op {
	case "=", "==", "!=", "<>", ">", ">=", "<", "<=", "contains", "not_contains", "is_empty", "not_empty":
	default:
		return SQLResult{}, fmt.Errorf("unsupported filter operator %q", step.Operator)
	}

	targetVal := value.ParseUserInput(step.Value).Value
	needle := strings.ToLower(step.Value)

	var out [][]value.Value
	for _, row := range tbl.Rows {
		if matchFilterValue(row[colIdx], op, step.Value, targetVal, needle) {
			out = append(out, row)
		}
	}
	return SQLResult{Columns: tbl.Columns, Rows: out}, nil
}

func matchFilterValue(cell value.Value, op, rawTarget string, target value.Value, lowerNeedle string) bool {
	isEmpty := cell.IsEmpty() || strings.TrimSpace(cell.DisplayString()) == ""
	switch op {
	case "is_empty":
		return isEmpty
	case "not_empty":
		return !isEmpty
	case "contains":
		return strings.Contains(strings.ToLower(cell.DisplayString()), lowerNeedle)
	case "not_contains":
		return !strings.Contains(strings.ToLower(cell.DisplayString()), lowerNeedle)
	}

	if cell.IsEmpty() {
		switch op {
		case "=", "==":
			return target.IsEmpty() && rawTarget == ""
		case "!=", "<>":
			return !target.IsEmpty() || rawTarget != ""
		default:
			return false
		}
	}

	switch op {
	case "=", "==":
		if cell.Kind != target.Kind {
			return false
		}
		return funcs.Compare(cell, target) == 0
	case "!=", "<>":
		if cell.Kind != target.Kind {
			return true
		}
		return funcs.Compare(cell, target) != 0
	case ">", ">=", "<", "<=":
		if cell.Kind != target.Kind {
			return false
		}
		cmp := funcs.Compare(cell, target)
		switch op {
		case ">":
			return cmp > 0
		case ">=":
			return cmp >= 0
		case "<":
			return cmp < 0
		case "<=":
			return cmp <= 0
		}
	}
	return false
}

func stepSelectCols(tbl SQLResult, step workbook.QueryStep) (SQLResult, error) {
	if len(step.Columns) == 0 {
		return SQLResult{}, fmt.Errorf("select_cols requires at least one column")
	}
	indices := make([]int, len(step.Columns))
	cols := make([]string, len(step.Columns))
	for i, name := range step.Columns {
		idx := findQueryCol(tbl.Columns, name)
		if idx < 0 {
			return SQLResult{}, fmt.Errorf("column %q not found", name)
		}
		indices[i] = idx
		cols[i] = tbl.Columns[idx]
	}

	rows := make([][]value.Value, len(tbl.Rows))
	for r, src := range tbl.Rows {
		dst := make([]value.Value, len(indices))
		for c, idx := range indices {
			dst[c] = src[idx]
		}
		rows[r] = dst
	}
	return SQLResult{Columns: cols, Rows: rows}, nil
}

func stepSort(tbl SQLResult, step workbook.QueryStep) (SQLResult, error) {
	sortNames := []string{step.Column}
	if strings.TrimSpace(step.Column) == "" {
		sortNames = step.Columns
	}
	if len(sortNames) == 0 || (len(sortNames) == 1 && strings.TrimSpace(sortNames[0]) == "") {
		return SQLResult{}, fmt.Errorf("sort requires a column")
	}

	indices := make([]int, len(sortNames))
	for i, name := range sortNames {
		idx := findQueryCol(tbl.Columns, name)
		if idx < 0 {
			return SQLResult{}, fmt.Errorf("column %q not found", name)
		}
		indices[i] = idx
	}

	rows := make([][]value.Value, len(tbl.Rows))
	copy(rows, tbl.Rows)
	sort.SliceStable(rows, func(i, j int) bool {
		for _, idx := range indices {
			cmp := compareSortValues(rows[i][idx], rows[j][idx])
			if cmp == 0 {
				continue
			}
			if step.Desc {
				return cmp > 0
			}
			return cmp < 0
		}
		return false
	})
	return SQLResult{Columns: tbl.Columns, Rows: rows}, nil
}

func compareSortValues(a, b value.Value) int {
	if a.IsEmpty() && b.IsEmpty() {
		return 0
	}
	if a.IsEmpty() {
		return -1
	}
	if b.IsEmpty() {
		return 1
	}
	if a.Kind == value.KindNumber && b.Kind == value.KindNumber {
		if value.EqualNumbers(a.Num, b.Num) {
			return 0
		}
		if a.Num < b.Num {
			return -1
		}
		return 1
	}
	return strings.Compare(strings.ToLower(a.DisplayString()), strings.ToLower(b.DisplayString()))
}

func stepDedup(tbl SQLResult, step workbook.QueryStep) (SQLResult, error) {
	var indices []int
	if len(step.Columns) == 0 {
		indices = make([]int, len(tbl.Columns))
		for i := range tbl.Columns {
			indices[i] = i
		}
	} else {
		indices = make([]int, len(step.Columns))
		for i, name := range step.Columns {
			idx := findQueryCol(tbl.Columns, name)
			if idx < 0 {
				return SQLResult{}, fmt.Errorf("column %q not found", name)
			}
			indices[i] = idx
		}
	}

	seen := make(map[string]struct{}, len(tbl.Rows))
	var out [][]value.Value
	for _, row := range tbl.Rows {
		var kb strings.Builder
		for k, idx := range indices {
			if k > 0 {
				kb.WriteByte(0)
			}
			v := row[idx]
			kb.WriteByte(byte('0' + v.Kind))
			kb.WriteByte(':')
			kb.WriteString(v.DisplayString())
		}
		key := kb.String()
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, row)
	}
	return SQLResult{Columns: tbl.Columns, Rows: out}, nil
}

func stepUnpivot(tbl SQLResult, step workbook.QueryStep) (SQLResult, error) {
	idCols := step.IDCols
	if idCols < 1 {
		idCols = 1
	}
	if idCols >= len(tbl.Columns) {
		return SQLResult{}, fmt.Errorf("unpivot idCols (%d) must be less than total columns (%d)", idCols, len(tbl.Columns))
	}

	cols := make([]string, 0, idCols+2)
	cols = append(cols, tbl.Columns[:idCols]...)
	cols = append(cols, "Attribute", "Value")

	var out [][]value.Value
	for _, row := range tbl.Rows {
		allEmpty := true
		for c := 0; c < idCols; c++ {
			if !row[c].IsEmpty() {
				allEmpty = false
				break
			}
		}
		for c := idCols; c < len(tbl.Columns); c++ {
			v := row[c]
			if allEmpty && v.IsEmpty() {
				continue
			}
			newRow := make([]value.Value, 0, idCols+2)
			newRow = append(newRow, row[:idCols]...)
			newRow = append(newRow, value.String(tbl.Columns[c]), v)
			out = append(out, newRow)
		}
	}
	return SQLResult{Columns: cols, Rows: out}, nil
}

func stepJoin(wb *workbook.Workbook, left SQLResult, step workbook.QueryStep) (SQLResult, error) {
	rightSh, err := resolveQuerySheet(wb, step.RightSheet)
	if err != nil {
		return SQLResult{}, err
	}
	rb, ok := rightSh.Grid.UsedBounds()
	if !ok {
		return SQLResult{}, fmt.Errorf("right sheet %q contains no data", step.RightSheet)
	}
	right := readQuerySheetTable(rightSh, rb)

	lkIdx := findQueryCol(left.Columns, step.LeftKey)
	if lkIdx < 0 {
		return SQLResult{}, fmt.Errorf("left key column %q not found", step.LeftKey)
	}
	rkIdx := findQueryCol(right.Columns, step.RightKey)
	if rkIdx < 0 {
		return SQLResult{}, fmt.Errorf("right key column %q not found", step.RightKey)
	}

	joinType := strings.ToLower(strings.TrimSpace(step.JoinType))
	if joinType != "" && joinType != "inner" && joinType != "left" {
		return SQLResult{}, fmt.Errorf("unsupported join type %q", step.JoinType)
	}
	isLeftJoin := joinType == "left"

	rightIndex := make(map[string][][]value.Value, len(right.Rows))
	for _, rRow := range right.Rows {
		key := strings.ToLower(strings.TrimSpace(rRow[rkIdx].DisplayString()))
		rightIndex[key] = append(rightIndex[key], rRow)
	}

	leftNameSet := make(map[string]struct{}, len(left.Columns))
	outCols := make([]string, 0, len(left.Columns)+len(right.Columns))
	for _, h := range left.Columns {
		leftNameSet[strings.ToLower(h)] = struct{}{}
		outCols = append(outCols, h)
	}
	rightKeepIdx := make([]int, 0, len(right.Columns))
	for i, h := range right.Columns {
		if i == rkIdx {
			continue
		}
		rightKeepIdx = append(rightKeepIdx, i)
		if _, dup := leftNameSet[strings.ToLower(h)]; dup {
			outCols = append(outCols, rightSh.Name+"."+h)
		} else {
			outCols = append(outCols, h)
		}
	}

	var outRows [][]value.Value
	for _, lRow := range left.Rows {
		key := strings.ToLower(strings.TrimSpace(lRow[lkIdx].DisplayString()))
		matches := rightIndex[key]
		if len(matches) == 0 {
			if isLeftJoin {
				combined := make([]value.Value, 0, len(outCols))
				combined = append(combined, lRow...)
				for range rightKeepIdx {
					combined = append(combined, value.Empty())
				}
				outRows = append(outRows, combined)
			}
			continue
		}
		for _, m := range matches {
			combined := make([]value.Value, 0, len(outCols))
			combined = append(combined, lRow...)
			for _, idx := range rightKeepIdx {
				combined = append(combined, m[idx])
			}
			outRows = append(outRows, combined)
		}
	}
	return SQLResult{Columns: outCols, Rows: outRows}, nil
}

func stepGroup(tbl SQLResult, step workbook.QueryStep) (SQLResult, error) {
	var groupColNames []string
	if len(step.Columns) > 0 {
		groupColNames = step.Columns
	} else if strings.TrimSpace(step.GroupCol) != "" {
		groupColNames = []string{step.GroupCol}
	}

	groupIdxs := make([]int, len(groupColNames))
	outCols := make([]string, 0, len(groupColNames)+1)
	for i, name := range groupColNames {
		idx := findQueryCol(tbl.Columns, name)
		if idx < 0 {
			return SQLResult{}, fmt.Errorf("group column %q not found", name)
		}
		groupIdxs[i] = idx
		outCols = append(outCols, tbl.Columns[idx])
	}

	aggFn, err := parseQueryAggFunc(step.AggFunc)
	if err != nil {
		return SQLResult{}, err
	}

	aggIdx := -1
	aggLabel := "*"
	if trimmedAgg := strings.TrimSpace(step.AggCol); trimmedAgg != "" && trimmedAgg != "*" {
		aggIdx = findQueryCol(tbl.Columns, trimmedAgg)
		if aggIdx < 0 {
			return SQLResult{}, fmt.Errorf("aggregate column %q not found", step.AggCol)
		}
		aggLabel = tbl.Columns[aggIdx]
	} else if aggFn != AggCount {
		return SQLResult{}, fmt.Errorf("aggCol is required for %s", aggFn)
	}

	outAggCol := strings.TrimSpace(step.NewCol)
	if outAggCol == "" {
		outAggCol = fmt.Sprintf("%s(%s)", aggFn, aggLabel)
	}
	outCols = append(outCols, outAggCol)

	type groupBucket struct {
		sample []value.Value
		acc    accumulator
		rows   int
	}
	buckets := make(map[string]*groupBucket)
	var order []string

	for _, row := range tbl.Rows {
		var kb strings.Builder
		for gi, idx := range groupIdxs {
			if gi > 0 {
				kb.WriteByte(0)
			}
			kb.WriteString(row[idx].DisplayString())
		}
		k := kb.String()
		b, exists := buckets[k]
		if !exists {
			b = &groupBucket{sample: row}
			buckets[k] = b
			order = append(order, k)
		}
		b.rows++
		if aggIdx >= 0 {
			b.acc.add(row[aggIdx])
		}
	}

	outRows := make([][]value.Value, 0, len(order))
	for _, k := range order {
		b := buckets[k]
		outRow := make([]value.Value, len(outCols))
		for i, idx := range groupIdxs {
			outRow[i] = b.sample[idx]
		}
		if aggIdx < 0 {
			outRow[len(groupIdxs)] = value.Number(float64(b.rows))
		} else {
			outRow[len(groupIdxs)] = b.acc.result(aggFn)
		}
		outRows = append(outRows, outRow)
	}
	return SQLResult{Columns: outCols, Rows: outRows}, nil
}

func parseQueryAggFunc(raw string) (AggFunc, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "SUM":
		return AggSum, nil
	case "COUNT":
		return AggCount, nil
	case "AVERAGE", "AVG":
		return AggAvg, nil
	case "MIN":
		return AggMin, nil
	case "MAX":
		return AggMax, nil
	default:
		return "", fmt.Errorf("unsupported aggregate function %q", raw)
	}
}

func stepColumnTypes(tbl SQLResult, step workbook.QueryStep) (SQLResult, error) {
	colIdx := findQueryCol(tbl.Columns, step.Column)
	if colIdx < 0 {
		return SQLResult{}, fmt.Errorf("column %q not found", step.Column)
	}
	targetType := strings.ToLower(strings.TrimSpace(step.Value))
	switch targetType {
	case "number", "text", "date", "bool":
	default:
		return SQLResult{}, fmt.Errorf("unsupported column type %q", step.Value)
	}

	rows := make([][]value.Value, len(tbl.Rows))
	for r, src := range tbl.Rows {
		dst := make([]value.Value, len(src))
		copy(dst, src)
		dst[colIdx] = coerceQueryValue(src[colIdx], targetType)
		rows[r] = dst
	}
	return SQLResult{Columns: tbl.Columns, Rows: rows}, nil
}

func coerceQueryValue(v value.Value, targetType string) value.Value {
	if v.IsEmpty() {
		return value.Empty()
	}
	if v.IsError() {
		return v
	}

	switch targetType {
	case "text":
		return value.String(v.DisplayString())
	case "number":
		switch v.Kind {
		case value.KindNumber:
			return v
		case value.KindBool:
			if v.Bool {
				return value.Number(1)
			}
			return value.Number(0)
		case value.KindString:
			s := strings.TrimSpace(v.Str)
			if s == "" {
				return value.Empty()
			}
			if n, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
				return value.Number(n)
			}
			parsed := value.ParseUserInput(s).Value
			if parsed.Kind == value.KindNumber {
				return parsed
			}
			return value.Error(value.ErrValue)
		}
	case "bool":
		switch v.Kind {
		case value.KindBool:
			return v
		case value.KindNumber:
			return value.Bool(v.Num != 0)
		case value.KindString:
			switch strings.ToLower(strings.TrimSpace(v.Str)) {
			case "true", "1", "yes", "y":
				return value.Bool(true)
			case "false", "0", "no", "n":
				return value.Bool(false)
			default:
				return value.Error(value.ErrValue)
			}
		}
	case "date":
		if dt, ok := DateOf(v); ok {
			serial := float64(dt.UTC().Sub(queryExcelEpoch)) / float64(24*time.Hour)
			return value.Number(serial)
		}
		if v.Kind == value.KindString {
			s := strings.TrimSpace(v.Str)
			if s == "" {
				return value.Empty()
			}
			parsed := value.ParseUserInput(s)
			if parsed.IsDate && parsed.Value.Kind == value.KindNumber {
				return parsed.Value
			}
			for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "02.01.2006 15:04", "2006-01-02 15:04"} {
				if dt, err := time.Parse(layout, s); err == nil {
					serial := float64(dt.UTC().Sub(queryExcelEpoch)) / float64(24*time.Hour)
					return value.Number(serial)
				}
			}
		}
		return value.Error(value.ErrValue)
	}
	return value.Error(value.ErrValue)
}

func stepComputedCol(tbl SQLResult, step workbook.QueryStep) (SQLResult, error) {
	newCol := strings.TrimSpace(step.NewCol)
	if newCol == "" {
		return SQLResult{}, fmt.Errorf("computed_col requires newCol")
	}
	rawExpr := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(step.Expr), "="))
	if rawExpr == "" {
		return SQLResult{}, fmt.Errorf("computed_col requires expr")
	}

	rewritten := wrapQueryColumnRefs(rawExpr, tbl.Columns)
	expr, err := parser.Parse(rewritten)
	if err != nil {
		return SQLResult{}, fmt.Errorf("invalid expression %q: %w", step.Expr, err)
	}
	if err := validateQueryExpr(expr, tbl.Columns); err != nil {
		return SQLResult{}, err
	}

	outCols := make([]string, len(tbl.Columns)+1)
	copy(outCols, tbl.Columns)
	outCols[len(tbl.Columns)] = newCol

	outRows := make([][]value.Value, len(tbl.Rows))
	for r, src := range tbl.Rows {
		val := evalQueryExpr(expr, src, tbl.Columns)
		dst := make([]value.Value, len(src)+1)
		copy(dst, src)
		dst[len(src)] = val
		outRows[r] = dst
	}
	return SQLResult{Columns: outCols, Rows: outRows}, nil
}

func wrapQueryColumnRefs(expr string, cols []string) string {
	// Match longest column names first so "Unit Price" takes precedence over "Price".
	ordered := make([]string, 0, len(cols))
	for _, c := range cols {
		if strings.TrimSpace(c) != "" {
			ordered = append(ordered, c)
		}
	}
	sort.Slice(ordered, func(i, j int) bool {
		return len(ordered[i]) > len(ordered[j])
	})

	var out strings.Builder
	out.Grow(len(expr) + 16)
	i := 0
	for i < len(expr) {
		ch := expr[i]
		if ch == '"' {
			start := i
			i++
			for i < len(expr) {
				if expr[i] == '"' {
					i++
					if i < len(expr) && expr[i] == '"' {
						i++
						continue
					}
					break
				}
				i++
			}
			out.WriteString(expr[start:i])
			continue
		}
		if ch == '[' {
			start := i
			i++
			for i < len(expr) && expr[i] != ']' {
				i++
			}
			if i < len(expr) {
				i++
			}
			out.WriteString(expr[start:i])
			continue
		}

		if i == 0 || !isQueryIdentByte(expr[i-1]) {
			matched := ""
			for _, col := range ordered {
				if len(expr)-i < len(col) {
					continue
				}
				if !strings.EqualFold(expr[i:i+len(col)], col) {
					continue
				}
				end := i + len(col)
				if end < len(expr) && isQueryIdentByte(expr[end]) {
					continue
				}
				// Do not rewrite function calls like ROUND(...) even if a column shares the name.
				rest := strings.TrimLeft(expr[end:], " \t")
				if strings.HasPrefix(rest, "(") {
					continue
				}
				matched = col
				break
			}
			if matched != "" {
				out.WriteByte('[')
				out.WriteString(matched)
				out.WriteByte(']')
				i += len(matched)
				continue
			}
		}
		out.WriteByte(ch)
		i++
	}
	return out.String()
}

func isQueryIdentByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b >= 0x80
}

func validateQueryExpr(e ast.Expr, cols []string) error {
	switch n := e.(type) {
	case *ast.NumberLit, *ast.StringLit, *ast.BoolLit, *ast.ErrorLit:
		return nil
	case *ast.ParenExpr:
		return validateQueryExpr(n.Inner, cols)
	case *ast.UnaryExpr:
		return validateQueryExpr(n.Operand, cols)
	case *ast.BinaryExpr:
		if err := validateQueryExpr(n.Left, cols); err != nil {
			return err
		}
		return validateQueryExpr(n.Right, cols)
	case *ast.StructuredRefExpr:
		if findQueryCol(cols, n.Column) < 0 {
			return fmt.Errorf("unknown column %q", n.Column)
		}
		return nil
	case *ast.NameRefExpr:
		if findQueryCol(cols, n.Name) < 0 {
			return fmt.Errorf("unknown column %q", n.Name)
		}
		return nil
	case *ast.CellRefExpr:
		if findQueryCol(cols, n.Ref.Ref.String()) < 0 {
			return fmt.Errorf("unknown column %q", n.Ref.Ref.String())
		}
		return nil
	case *ast.CallExpr:
		if _, ok := queryFuncReg.Lookup(n.Name); !ok {
			return fmt.Errorf("unsupported function %q", n.Name)
		}
		for _, arg := range n.Args {
			if arg != nil {
				if err := validateQueryExpr(arg, cols); err != nil {
					return err
				}
			}
		}
		return nil
	default:
		return fmt.Errorf("unsupported expression node %T", e)
	}
}

func evalQueryExpr(e ast.Expr, row []value.Value, cols []string) value.Value {
	switch n := e.(type) {
	case *ast.NumberLit:
		return value.Number(n.Val)
	case *ast.StringLit:
		return value.String(n.Val)
	case *ast.BoolLit:
		return value.Bool(n.Val)
	case *ast.ErrorLit:
		return value.Error(n.Code)
	case *ast.ParenExpr:
		return evalQueryExpr(n.Inner, row, cols)
	case *ast.StructuredRefExpr:
		if idx := findQueryCol(cols, n.Column); idx >= 0 {
			return row[idx]
		}
		return value.Error(value.ErrName)
	case *ast.NameRefExpr:
		if idx := findQueryCol(cols, n.Name); idx >= 0 {
			return row[idx]
		}
		return value.Error(value.ErrName)
	case *ast.CellRefExpr:
		if idx := findQueryCol(cols, n.Ref.Ref.String()); idx >= 0 {
			return row[idx]
		}
		return value.Error(value.ErrName)
	case *ast.UnaryExpr:
		opVal := evalQueryExpr(n.Operand, row, cols)
		if opVal.IsError() {
			return opVal
		}
		num, errCode := funcs.ToNumber(opVal)
		if errCode != value.ErrNone {
			return value.Error(errCode)
		}
		switch n.Op {
		case "-":
			return value.Number(-num)
		case "+":
			return value.Number(num)
		case "%":
			return value.Number(num / 100.0)
		default:
			return value.Error(value.ErrValue)
		}
	case *ast.BinaryExpr:
		lv := evalQueryExpr(n.Left, row, cols)
		if lv.IsError() {
			return lv
		}
		rv := evalQueryExpr(n.Right, row, cols)
		if rv.IsError() {
			return rv
		}
		switch n.Op {
		case "&":
			return value.String(lv.DisplayString() + rv.DisplayString())
		case "=", "<>", "<", "<=", ">", ">=":
			cmp := funcs.Compare(lv, rv)
			switch n.Op {
			case "=":
				return value.Bool(cmp == 0)
			case "<>":
				return value.Bool(cmp != 0)
			case "<":
				return value.Bool(cmp < 0)
			case "<=":
				return value.Bool(cmp <= 0)
			case ">":
				return value.Bool(cmp > 0)
			case ">=":
				return value.Bool(cmp >= 0)
			}
		case "+", "-", "*", "/", "^":
			ln, lErr := funcs.ToNumber(lv)
			if lErr != value.ErrNone {
				return value.Error(lErr)
			}
			rn, rErr := funcs.ToNumber(rv)
			if rErr != value.ErrNone {
				return value.Error(rErr)
			}
			switch n.Op {
			case "+":
				return value.Number(ln + rn)
			case "-":
				return value.Number(ln - rn)
			case "*":
				return value.Number(ln * rn)
			case "/":
				if rn == 0 {
					return value.Error(value.ErrDiv0)
				}
				return value.Number(ln / rn)
			case "^":
				return value.Number(math.Pow(ln, rn))
			}
		}
		return value.Error(value.ErrValue)
	case *ast.CallExpr:
		fn, ok := queryFuncReg.Lookup(n.Name)
		if !ok {
			return value.Error(value.ErrName)
		}
		args := make([]funcs.Arg, len(n.Args))
		for i, a := range n.Args {
			if a == nil {
				args[i] = funcs.Arg{Omitted: true}
			} else {
				args[i] = funcs.Arg{Scalar: evalQueryExpr(a, row, cols)}
			}
		}
		return fn(funcs.Context{Now: time.Now}, args)
	default:
		return value.Error(value.ErrValue)
	}
}
