package analysis

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// SQLResult is the tabular result of an in-memory SQL query against a Workbook sheet.
type SQLResult struct {
	Columns []string        `json:"columns"`
	Rows    [][]value.Value `json:"rows"`
}

type sqlSelectItem struct {
	Raw     string
	Agg     string // "", "SUM", "COUNT", "AVG", "MIN", "MAX"
	ColName string // "*" or header name
	Alias   string
}

type sqlCondNode struct {
	op    string       // "OR", "AND", or comparison op ("=", "<>", "!=", "<=", ">=", "<", ">")
	left  *sqlCondNode // for AND/OR
	right *sqlCondNode // for AND/OR
	col   string       // for leaf comparison
	val   value.Value  // for leaf comparison
}

// RunSheetSQL executes a practical analytical SQL subset directly against a Workbook:
//
//	SELECT col1, SUM(col2) AS total FROM Sheet1 [WHERE (a = 'East' OR a = 'West') AND b > 10] [GROUP BY col1] [ORDER BY total DESC, col1 ASC] [LIMIT 50]
func RunSheetSQL(wb *workbook.Workbook, query string) (SQLResult, error) {
	q := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(query), ";"))
	upper := strings.ToUpper(q)
	if !strings.HasPrefix(upper, "SELECT ") {
		return SQLResult{}, fmt.Errorf("sql: query must start with SELECT")
	}

	fromIdx := findKeyword(q, "FROM")
	if fromIdx < 0 {
		return SQLResult{}, fmt.Errorf("sql: missing FROM clause")
	}
	selectPart := strings.TrimSpace(q[len("SELECT "):fromIdx])
	rest := strings.TrimSpace(q[fromIdx+len("FROM"):])

	// Split optional clauses: WHERE, GROUP BY, ORDER BY, LIMIT.
	whereIdx := findKeyword(rest, "WHERE")
	groupIdx := findKeyword(rest, "GROUP BY")
	orderIdx := findKeyword(rest, "ORDER BY")
	limitIdx := findKeyword(rest, "LIMIT")

	firstClause := minPositive(len(rest), whereIdx, groupIdx, orderIdx, limitIdx)
	sheetName := strings.Trim(strings.TrimSpace(rest[:firstClause]), `"'`+"`")
	sh, err := wb.SheetByName(sheetName)
	if err != nil {
		return SQLResult{}, fmt.Errorf("sql: sheet %q not found", sheetName)
	}

	var whereStr, groupStr, orderStr, limitStr string
	if whereIdx >= 0 {
		end := minPositive(len(rest), groupIdx, orderIdx, limitIdx)
		whereStr = strings.TrimSpace(rest[whereIdx+len("WHERE") : end])
	}
	if groupIdx >= 0 {
		end := minPositive(len(rest), orderIdx, limitIdx)
		groupStr = strings.TrimSpace(rest[groupIdx+len("GROUP BY") : end])
	}
	if orderIdx >= 0 {
		end := minPositive(len(rest), limitIdx)
		orderStr = strings.TrimSpace(rest[orderIdx+len("ORDER BY") : end])
	}
	if limitIdx >= 0 {
		limitStr = strings.TrimSpace(rest[limitIdx+len("LIMIT"):])
	}

	// Load table headers from row 0 of used bounds.
	bounds, ok := sh.Grid.UsedBounds()
	if !ok {
		return SQLResult{}, nil
	}
	colIndex := make(map[string]int)
	headers := make([]string, 0, bounds.End.Col-bounds.Start.Col+1)
	for c := bounds.Start.Col; c <= bounds.End.Col; c++ {
		h := strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: bounds.Start.Row, Col: c}).DisplayString())
		if h == "" {
			h = coord.ColToName(c)
		}
		colIndex[strings.ToLower(h)] = len(headers)
		headers = append(headers, h)
	}

	items := parseSelectItems(selectPart, headers)
	// Validate SELECT column names upfront.
	for _, it := range items {
		if it.Agg == "COUNT" && it.ColName == "*" {
			continue
		}
		if _, exists := colIndex[strings.ToLower(it.ColName)]; !exists {
			return SQLResult{}, fmt.Errorf("sql: unknown column %q in SELECT", it.ColName)
		}
	}

	whereNode, err := parseWhereExpr(whereStr)
	if err != nil {
		return SQLResult{}, err
	}
	if err := validateWhereColumns(whereNode, colIndex); err != nil {
		return SQLResult{}, err
	}

	groupCols := splitComma(groupStr)
	for _, gc := range groupCols {
		if _, exists := colIndex[strings.ToLower(strings.TrimSpace(gc))]; !exists {
			return SQLResult{}, fmt.Errorf("sql: unknown column %q in GROUP BY", gc)
		}
	}

	// Read and filter data rows.
	var dataRows [][]value.Value
	for r := bounds.Start.Row + 1; r <= bounds.End.Row; r++ {
		row := make([]value.Value, len(headers))
		nonEmpty := false
		for i := range headers {
			v := sh.ValueAt(coord.CellRef{Row: r, Col: bounds.Start.Col + int32(i)})
			if !v.IsEmpty() {
				nonEmpty = true
			}
			row[i] = v
		}
		if !nonEmpty {
			continue
		}
		if evalWhereNode(whereNode, row, colIndex) {
			dataRows = append(dataRows, row)
		}
	}

	hasAgg := false
	for _, it := range items {
		if it.Agg != "" {
			hasAgg = true
			break
		}
	}

	outCols := make([]string, len(items))
	for i, it := range items {
		if it.Alias != "" {
			outCols[i] = it.Alias
		} else {
			outCols[i] = it.Raw
		}
	}

	var outRows [][]value.Value
	if groupStr != "" || hasAgg {
		type groupBucket struct {
			key    string
			sample []value.Value
			rows   [][]value.Value
		}
		var orderKeys []string
		buckets := make(map[string]*groupBucket)

		for _, row := range dataRows {
			var kb strings.Builder
			for gi, gc := range groupCols {
				if gi > 0 {
					kb.WriteByte(0)
				}
				if idx, exists := colIndex[strings.ToLower(strings.TrimSpace(gc))]; exists {
					kb.WriteString(row[idx].DisplayString())
				}
			}
			k := kb.String()
			b, exists := buckets[k]
			if !exists {
				b = &groupBucket{key: k, sample: row}
				buckets[k] = b
				orderKeys = append(orderKeys, k)
			}
			b.rows = append(b.rows, row)
		}

		for _, k := range orderKeys {
			b := buckets[k]
			outRow := make([]value.Value, len(items))
			for i, it := range items {
				outRow[i] = evalSQLItem(it, b.sample, b.rows, colIndex)
			}
			outRows = append(outRows, outRow)
		}
	} else {
		for _, row := range dataRows {
			outRow := make([]value.Value, len(items))
			for i, it := range items {
				if idx, exists := colIndex[strings.ToLower(it.ColName)]; exists {
					outRow[i] = row[idx]
				}
			}
			outRows = append(outRows, outRow)
		}
	}

	// ORDER BY (supports multiple comma-separated keys: ORDER BY s DESC, region ASC)
	if orderStr != "" {
		type sortKey struct {
			idx  int
			desc bool
		}
		orderClauses := splitComma(orderStr)
		keys := make([]sortKey, 0, len(orderClauses))
		for _, clause := range orderClauses {
			parts := strings.Fields(clause)
			if len(parts) == 0 {
				continue
			}
			colName := strings.Trim(parts[0], `"'`+"`")
			desc := len(parts) > 1 && strings.EqualFold(parts[1], "DESC")
			sortIdx := -1
			for i, c := range outCols {
				if strings.EqualFold(c, colName) {
					sortIdx = i
					break
				}
			}
			if sortIdx < 0 {
				return SQLResult{}, fmt.Errorf("sql: unknown column %q in ORDER BY", colName)
			}
			keys = append(keys, sortKey{idx: sortIdx, desc: desc})
		}
		if len(keys) > 0 {
			sort.SliceStable(outRows, func(i, j int) bool {
				for _, k := range keys {
					cmp := funcs.Compare(outRows[i][k.idx], outRows[j][k.idx])
					if cmp == 0 {
						continue
					}
					if k.desc {
						return cmp > 0
					}
					return cmp < 0
				}
				return false
			})
		}
	}

	// LIMIT
	if limitStr != "" {
		if lim, err := strconv.Atoi(strings.TrimSpace(limitStr)); err == nil && lim >= 0 && lim < len(outRows) {
			outRows = outRows[:lim]
		}
	}

	return SQLResult{Columns: outCols, Rows: outRows}, nil
}

// WriteSQLResultToSheet writes SQLResult into dst starting at A1.
func WriteSQLResultToSheet(dst *workbook.Sheet, res SQLResult) {
	for c, col := range res.Columns {
		dst.Grid.SetValue(coord.CellRef{Row: 0, Col: int32(c)}, value.String(col))
	}
	for r, row := range res.Rows {
		for c, v := range row {
			dst.Grid.SetValue(coord.CellRef{Row: int32(r + 1), Col: int32(c)}, v)
		}
	}
	dst.Touch()
}

func evalSQLItem(it sqlSelectItem, sample []value.Value, rows [][]value.Value, colIndex map[string]int) value.Value {
	if it.Agg == "" {
		if idx, ok := colIndex[strings.ToLower(it.ColName)]; ok {
			return sample[idx]
		}
		return value.Empty()
	}
	if it.Agg == "COUNT" && it.ColName == "*" {
		return value.Number(float64(len(rows)))
	}
	idx, ok := colIndex[strings.ToLower(it.ColName)]
	if !ok {
		return value.Error(value.ErrName)
	}
	var sum float64
	var cnt int
	minV, maxV := math.Inf(1), math.Inf(-1)
	for _, r := range rows {
		v := r[idx]
		if v.Kind == value.KindNumber {
			sum += v.Num
			if v.Num < minV {
				minV = v.Num
			}
			if v.Num > maxV {
				maxV = v.Num
			}
			cnt++
		} else if it.Agg == "COUNT" && !v.IsEmpty() {
			cnt++
		}
	}
	switch it.Agg {
	case "SUM":
		return value.Number(sum)
	case "COUNT":
		return value.Number(float64(cnt))
	case "AVG":
		if cnt == 0 {
			return value.Empty()
		}
		return value.Number(sum / float64(cnt))
	case "MIN":
		if cnt == 0 {
			return value.Empty()
		}
		return value.Number(minV)
	case "MAX":
		if cnt == 0 {
			return value.Empty()
		}
		return value.Number(maxV)
	default:
		return value.Empty()
	}
}

func parseSelectItems(part string, headers []string) []sqlSelectItem {
	rawItems := splitComma(part)
	var out []sqlSelectItem
	for _, raw := range rawItems {
		r := strings.TrimSpace(raw)
		if r == "*" {
			for _, h := range headers {
				out = append(out, sqlSelectItem{Raw: h, ColName: h})
			}
			continue
		}
		item := sqlSelectItem{Raw: r}
		upper := strings.ToUpper(r)
		if asIdx := strings.Index(upper, " AS "); asIdx > 0 {
			item.Alias = strings.TrimSpace(r[asIdx+4:])
			r = strings.TrimSpace(r[:asIdx])
		}
		if lp := strings.IndexByte(r, '('); lp > 0 && strings.HasSuffix(r, ")") {
			item.Agg = strings.ToUpper(strings.TrimSpace(r[:lp]))
			item.ColName = strings.TrimSpace(r[lp+1 : len(r)-1])
		} else {
			item.ColName = r
		}
		out = append(out, item)
	}
	return out
}

// parseWhereExpr parses boolean WHERE expressions with parentheses, OR (lower precedence),
// and AND (higher precedence), respecting single/double quoted string literals.
func parseWhereExpr(expr string) (*sqlCondNode, error) {
	s := stripOuterParens(strings.TrimSpace(expr))
	if s == "" {
		return nil, nil
	}
	// Split on top-level OR first (lowest precedence).
	if orParts := splitTopLevelKeyword(s, "OR"); len(orParts) > 1 {
		node, err := parseWhereExpr(orParts[0])
		if err != nil {
			return nil, err
		}
		for _, p := range orParts[1:] {
			rhs, err := parseWhereExpr(p)
			if err != nil {
				return nil, err
			}
			node = &sqlCondNode{op: "OR", left: node, right: rhs}
		}
		return node, nil
	}
	// Split on top-level AND next.
	if andParts := splitTopLevelKeyword(s, "AND"); len(andParts) > 1 {
		node, err := parseWhereExpr(andParts[0])
		if err != nil {
			return nil, err
		}
		for _, p := range andParts[1:] {
			rhs, err := parseWhereExpr(p)
			if err != nil {
				return nil, err
			}
			node = &sqlCondNode{op: "AND", left: node, right: rhs}
		}
		return node, nil
	}
	return parseSingleCondNode(s)
}

func stripOuterParens(s string) string {
	for len(s) >= 2 && s[0] == '(' && s[len(s)-1] == ')' {
		depth := 0
		inSingle, inDouble := false, false
		wrapsAll := true
		for i := 0; i < len(s); i++ {
			ch := s[i]
			switch {
			case ch == '\'' && !inDouble:
				inSingle = !inSingle
			case ch == '"' && !inSingle:
				inDouble = !inDouble
			case !inSingle && !inDouble:
				switch ch {
				case '(':
					depth++
				case ')':
					depth--
					if depth == 0 && i < len(s)-1 {
						wrapsAll = false
					}
				}
			}
			if !wrapsAll {
				break
			}
		}
		if !wrapsAll {
			break
		}
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

func parseSingleCondNode(expr string) (*sqlCondNode, error) {
	// Find comparison operator ONLY outside single/double quotes (so name='a<>b' works!).
	var foundOp string
	foundIdx := -1
	inSingle, inDouble := false, false
	for i := 0; i < len(expr); i++ {
		ch := expr[i]
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if inSingle || inDouble {
			continue
		}
		for _, op := range []string{"<>", "!=", "<=", ">=", "=", "<", ">"} {
			if strings.HasPrefix(expr[i:], op) {
				foundOp = op
				foundIdx = i
				break
			}
		}
		if foundIdx >= 0 {
			break
		}
	}
	if foundIdx <= 0 {
		return nil, fmt.Errorf("sql: invalid WHERE condition %q", expr)
	}
	col := strings.Trim(strings.TrimSpace(expr[:foundIdx]), `"'`+"`")
	rhs := strings.TrimSpace(expr[foundIdx+len(foundOp):])
	var val value.Value
	if (strings.HasPrefix(rhs, "'") && strings.HasSuffix(rhs, "'") && len(rhs) >= 2) ||
		(strings.HasPrefix(rhs, `"`) && strings.HasSuffix(rhs, `"`) && len(rhs) >= 2) {
		val = value.String(rhs[1 : len(rhs)-1])
	} else {
		val = value.ParseUserInput(rhs).Value
	}
	return &sqlCondNode{op: foundOp, col: col, val: val}, nil
}

func validateWhereColumns(node *sqlCondNode, colIndex map[string]int) error {
	if node == nil {
		return nil
	}
	if node.op == "AND" || node.op == "OR" {
		if err := validateWhereColumns(node.left, colIndex); err != nil {
			return err
		}
		return validateWhereColumns(node.right, colIndex)
	}
	if _, ok := colIndex[strings.ToLower(node.col)]; !ok {
		return fmt.Errorf("sql: unknown column %q in WHERE", node.col)
	}
	return nil
}

func evalWhereNode(node *sqlCondNode, row []value.Value, colIndex map[string]int) bool {
	if node == nil {
		return true
	}
	switch node.op {
	case "AND":
		return evalWhereNode(node.left, row, colIndex) && evalWhereNode(node.right, row, colIndex)
	case "OR":
		return evalWhereNode(node.left, row, colIndex) || evalWhereNode(node.right, row, colIndex)
	}
	idx, ok := colIndex[strings.ToLower(node.col)]
	if !ok {
		return false
	}
	cellVal := row[idx]

	// For ordered comparisons (<, <=, >, >=) against a numeric literal, non-numeric text/empty
	// cells (e.g. "n/a") must NOT match — never use Excel's Number < String type-rank ordering!
	switch node.op {
	case "<", "<=", ">", ">=":
		if node.val.Kind == value.KindNumber && cellVal.Kind != value.KindNumber {
			return false
		}
		if node.val.Kind == value.KindString && cellVal.Kind != value.KindString {
			return false
		}
	}

	cmp := funcs.Compare(cellVal, node.val)
	switch node.op {
	case "=":
		return cmp == 0
	case "<>", "!=":
		return cmp != 0
	case "<":
		return cmp < 0
	case "<=":
		return cmp <= 0
	case ">":
		return cmp > 0
	case ">=":
		return cmp >= 0
	default:
		return false
	}
}

func findKeyword(s, kw string) int {
	upper := strings.ToUpper(s)
	inSingle, inDouble := false, false
	depth := 0
	for i := 0; i+len(kw) <= len(upper); i++ {
		ch := s[i]
		switch {
		case ch == '\'' && !inDouble:
			inSingle = !inSingle
		case ch == '"' && !inSingle:
			inDouble = !inDouble
		case !inSingle && !inDouble:
			if ch == '(' {
				depth++
			} else if ch == ')' && depth > 0 {
				depth--
			}
		}
		if inSingle || inDouble || depth > 0 {
			continue
		}
		if strings.HasPrefix(upper[i:], kw) {
			beforeOK := i == 0 || isSQLSpace(upper[i-1]) || upper[i-1] == ')'
			afterIdx := i + len(kw)
			afterOK := afterIdx == len(upper) || isSQLSpace(upper[afterIdx]) || upper[afterIdx] == '('
			if beforeOK && afterOK {
				return i
			}
		}
	}
	return -1
}

func splitTopLevelKeyword(s, kw string) []string {
	var out []string
	cur := s
	for {
		idx := findKeyword(cur, kw)
		if idx < 0 {
			out = append(out, cur)
			break
		}
		out = append(out, strings.TrimSpace(cur[:idx]))
		cur = strings.TrimSpace(cur[idx+len(kw):])
	}
	return out
}

func isSQLSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func minPositive(def int, vals ...int) int {
	res := def
	for _, v := range vals {
		if v >= 0 && v < res {
			res = v
		}
	}
	return res
}

func splitComma(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}
