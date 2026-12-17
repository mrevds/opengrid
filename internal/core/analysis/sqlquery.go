package analysis

import (
	"database/sql"
	"fmt"
	"math"
	"strings"

	_ "modernc.org/sqlite"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

const maxBigDataSQLRows = 250000

// SQLResult is the tabular result of an in-memory SQL query against a Workbook sheet.
type SQLResult struct {
	Columns []string        `json:"columns"`
	Rows    [][]value.Value `json:"rows"`
}

var forbiddenSQLKeywords = map[string]bool{
	"INSERT":  true,
	"UPDATE":  true,
	"DELETE":  true,
	"DROP":    true,
	"ALTER":   true,
	"CREATE":  true,
	"ATTACH":  true,
	"DETACH":  true,
	"PRAGMA":  true,
	"VACUUM":  true,
	"REPLACE": true,
}

// RunSheetSQL executes a read-only SQL query against all sheets in wb using an
// ephemeral in-memory SQLite engine.
func RunSheetSQL(wb *workbook.Workbook, query string) (SQLResult, error) {
	if wb == nil {
		return SQLResult{}, fmt.Errorf("sql: workbook is nil")
	}
	trimmed, tokens, err := validateSQLQuery(query)
	if err != nil {
		return SQLResult{}, err
	}
	execQuery := rewriteNumericComparisons(tokens)
	if execQuery == "" {
		execQuery = trimmed
	}

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return SQLResult{}, fmt.Errorf("sql: %w", err)
	}
	defer func() { _ = db.Close() }()
	// Keep a single connection so :memory: schema and rows remain visible across statements.
	db.SetMaxOpenConns(1)

	for i, sh := range wb.Sheets {
		if sh == nil {
			continue
		}
		tableName := sh.Name
		if strings.TrimSpace(tableName) == "" {
			tableName = fmt.Sprintf("Sheet%d", i+1)
		}
		if err := loadSheetIntoSQLite(db, tableName, sh); err != nil {
			return SQLResult{}, fmt.Errorf("sql: %w", err)
		}
	}

	if _, err := db.Exec("PRAGMA query_only = ON"); err != nil {
		return SQLResult{}, fmt.Errorf("sql: %w", err)
	}

	rows, err := db.Query(execQuery)
	if err != nil {
		return SQLResult{}, fmt.Errorf("sql: %w", err)
	}
	defer func() { _ = rows.Close() }()

	cols, err := rows.Columns()
	if err != nil {
		return SQLResult{}, fmt.Errorf("sql: %w", err)
	}

	outRows := make([][]value.Value, 0)
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		for i := range vals {
			vals[i] = nil
		}
		if err := rows.Scan(ptrs...); err != nil {
			return SQLResult{}, fmt.Errorf("sql: %w", err)
		}
		row := make([]value.Value, len(cols))
		for i, raw := range vals {
			row[i] = sqlValToCellValue(raw)
		}
		outRows = append(outRows, row)
	}
	if err := rows.Err(); err != nil {
		return SQLResult{}, fmt.Errorf("sql: %w", err)
	}

	return SQLResult{Columns: cols, Rows: outRows}, nil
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

func loadSheetIntoSQLite(db *sql.DB, tableName string, sh *workbook.Sheet) error {
	if sh.BigData != nil {
		return loadBigDataSheet(db, tableName, sh.BigData)
	}
	return loadGridSheet(db, tableName, sh)
}

func loadBigDataSheet(db *sql.DB, tableName string, bd *workbook.BigDataTable) error {
	rawHeaders := make([]string, len(bd.Columns))
	for i, c := range bd.Columns {
		rawHeaders[i] = c.Name
	}
	if len(rawHeaders) == 0 {
		rawHeaders = []string{"Col1"}
	}
	headers := normalizeHeaders(rawHeaders)

	if err := createSQLiteTable(db, tableName, headers); err != nil {
		return err
	}
	if len(bd.Columns) == 0 {
		return nil
	}

	vis := bd.VisibleRowCount()
	if vis <= 0 {
		return nil
	}
	if vis > maxBigDataSQLRows {
		vis = maxBigDataSQLRows
	}

	return insertRowsInTx(db, tableName, headers, int(vis), func(r int, args []any) bool {
		rawRow, ok := bd.SourceRowIndex(int64(r))
		if !ok {
			return false
		}
		for ci := range headers {
			args[ci] = valueToSQLArg(bd.ValueAt(rawRow, ci))
		}
		return true
	})
}

func loadGridSheet(db *sql.DB, tableName string, sh *workbook.Sheet) error {
	bounds, ok := sh.Grid.UsedBounds()
	if !ok {
		return createSQLiteTable(db, tableName, []string{"Col1"})
	}

	colCount := int(bounds.End.Col - bounds.Start.Col + 1)
	rawHeaders := make([]string, colCount)
	for ci := 0; ci < colCount; ci++ {
		v := sh.ValueAt(coord.CellRef{Row: bounds.Start.Row, Col: bounds.Start.Col + int32(ci)})
		rawHeaders[ci] = v.DisplayString()
	}
	headers := normalizeHeaders(rawHeaders)

	if err := createSQLiteTable(db, tableName, headers); err != nil {
		return err
	}

	dataRows := int(bounds.End.Row - bounds.Start.Row)
	if dataRows <= 0 {
		return nil
	}

	return insertRowsInTx(db, tableName, headers, dataRows, func(r int, args []any) bool {
		gridRow := bounds.Start.Row + 1 + int32(r)
		nonEmpty := false
		for ci := 0; ci < colCount; ci++ {
			v := sh.ValueAt(coord.CellRef{Row: gridRow, Col: bounds.Start.Col + int32(ci)})
			if !v.IsEmpty() {
				nonEmpty = true
			}
			args[ci] = valueToSQLArg(v)
		}
		return nonEmpty
	})
}

func normalizeHeaders(raw []string) []string {
	headers := make([]string, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for i, h := range raw {
		name := strings.TrimSpace(h)
		if name == "" {
			name = fmt.Sprintf("Col%d", i+1)
		}
		candidate := name
		suffix := 2
		for {
			key := strings.ToLower(candidate)
			if _, exists := seen[key]; !exists {
				seen[key] = struct{}{}
				headers[i] = candidate
				break
			}
			candidate = fmt.Sprintf("%s_%d", name, suffix)
			suffix++
		}
	}
	return headers
}

func quoteSQLIdent(ident string) string {
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}

func createSQLiteTable(db *sql.DB, tableName string, headers []string) error {
	colDefs := make([]string, len(headers))
	for i, h := range headers {
		colDefs[i] = quoteSQLIdent(h)
	}
	ddl := fmt.Sprintf("CREATE TABLE %s (%s)", quoteSQLIdent(tableName), strings.Join(colDefs, ", "))
	_, err := db.Exec(ddl)
	return err
}

func insertRowsInTx(db *sql.DB, tableName string, headers []string, rowCount int, fill func(rowIdx int, args []any) bool) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	placeholders := make([]string, len(headers))
	for i := range placeholders {
		placeholders[i] = "?"
	}
	insertSQL := fmt.Sprintf("INSERT INTO %s VALUES (%s)", quoteSQLIdent(tableName), strings.Join(placeholders, ", "))
	stmt, err := tx.Prepare(insertSQL)
	if err != nil {
		return err
	}
	defer func() { _ = stmt.Close() }()

	args := make([]any, len(headers))
	for r := 0; r < rowCount; r++ {
		if !fill(r, args) {
			continue
		}
		if _, err := stmt.Exec(args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func valueToSQLArg(v value.Value) any {
	switch v.Kind {
	case value.KindEmpty:
		return nil
	case value.KindNumber:
		if math.IsNaN(v.Num) || math.IsInf(v.Num, 0) {
			return nil
		}
		return v.Num
	case value.KindBool:
		if v.Bool {
			return int64(1)
		}
		return int64(0)
	case value.KindString:
		return v.Str
	case value.KindError:
		return v.DisplayString()
	default:
		return v.DisplayString()
	}
}

func sqlValToCellValue(raw any) value.Value {
	switch v := raw.(type) {
	case nil:
		return value.Empty()
	case int64:
		return value.Number(float64(v))
	case int:
		return value.Number(float64(v))
	case float64:
		return value.Number(v)
	case bool:
		return value.Bool(v)
	case []byte:
		return value.String(string(v))
	case string:
		return value.String(v)
	default:
		return value.String(fmt.Sprint(v))
	}
}

type sqlTokKind uint8

const (
	tokSpace sqlTokKind = iota
	tokComment
	tokWord
	tokQuoted
	tokString
	tokNumber
	tokOp
	tokOther
)

type sqlToken struct {
	kind  sqlTokKind
	raw   string
	upper string
}

func tokenizeSQL(s string) ([]sqlToken, error) {
	var out []sqlToken
	n := len(s)
	i := 0
	for i < n {
		ch := s[i]
		// Whitespace
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '\f' || ch == '\v' {
			j := i + 1
			for j < n && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n' || s[j] == '\r' || s[j] == '\f' || s[j] == '\v') {
				j++
			}
			out = append(out, sqlToken{kind: tokSpace, raw: s[i:j]})
			i = j
			continue
		}
		// Line comment --
		if ch == '-' && i+1 < n && s[i+1] == '-' {
			j := i + 2
			for j < n && s[j] != '\n' {
				j++
			}
			if j < n && s[j] == '\n' {
				j++
			}
			out = append(out, sqlToken{kind: tokComment, raw: s[i:j]})
			i = j
			continue
		}
		// Block comment /* ... */
		if ch == '/' && i+1 < n && s[i+1] == '*' {
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return nil, fmt.Errorf("sql: unclosed block comment")
			}
			j := i + 2 + end + 2
			out = append(out, sqlToken{kind: tokComment, raw: s[i:j]})
			i = j
			continue
		}
		// Single-quoted string literal
		if ch == '\'' {
			j := i + 1
			closed := false
			for j < n {
				if s[j] == '\'' {
					if j+1 < n && s[j+1] == '\'' {
						j += 2
						continue
					}
					j++
					closed = true
					break
				}
				j++
			}
			if !closed {
				return nil, fmt.Errorf("sql: unclosed string literal")
			}
			out = append(out, sqlToken{kind: tokString, raw: s[i:j]})
			i = j
			continue
		}
		// Double-quoted or backtick-quoted identifier
		if ch == '"' || ch == '`' {
			quote := ch
			j := i + 1
			closed := false
			for j < n {
				if s[j] == quote {
					if j+1 < n && s[j+1] == quote {
						j += 2
						continue
					}
					j++
					closed = true
					break
				}
				j++
			}
			if !closed {
				return nil, fmt.Errorf("sql: unclosed quoted identifier")
			}
			out = append(out, sqlToken{kind: tokQuoted, raw: s[i:j]})
			i = j
			continue
		}
		// Bracket-quoted identifier [...]
		if ch == '[' {
			end := strings.IndexByte(s[i+1:], ']')
			if end < 0 {
				return nil, fmt.Errorf("sql: unclosed bracket identifier")
			}
			j := i + 1 + end + 1
			out = append(out, sqlToken{kind: tokQuoted, raw: s[i:j]})
			i = j
			continue
		}
		// Numeric literal
		if isDigit(ch) || (ch == '.' && i+1 < n && isDigit(s[i+1])) {
			j := scanSQLNumber(s, i)
			out = append(out, sqlToken{kind: tokNumber, raw: s[i:j]})
			i = j
			continue
		}
		// Word (identifier or keyword)
		if isWordStart(ch) {
			j := i + 1
			for j < n && isWordPart(s[j]) {
				j++
			}
			raw := s[i:j]
			// Handle hex blob literal X'...'
			if (raw == "x" || raw == "X") && j < n && s[j] == '\'' {
				k := j + 1
				closed := false
				for k < n {
					if s[k] == '\'' {
						k++
						closed = true
						break
					}
					k++
				}
				if !closed {
					return nil, fmt.Errorf("sql: unclosed blob literal")
				}
				out = append(out, sqlToken{kind: tokString, raw: s[i:k]})
				i = k
				continue
			}
			out = append(out, sqlToken{kind: tokWord, raw: raw, upper: strings.ToUpper(raw)})
			i = j
			continue
		}
		// Multi-char operators
		if i+1 < n {
			two := s[i : i+2]
			if two == ">=" || two == "<=" || two == "<>" || two == "!=" || two == "==" || two == "||" {
				out = append(out, sqlToken{kind: tokOp, raw: two})
				i += 2
				continue
			}
		}
		// Single-char operators & punctuation
		if strings.IndexByte("><=+-*/%(),.;&|~", ch) >= 0 {
			out = append(out, sqlToken{kind: tokOp, raw: s[i : i+1]})
			i++
			continue
		}
		out = append(out, sqlToken{kind: tokOther, raw: s[i : i+1]})
		i++
	}
	return out, nil
}

func scanSQLNumber(s string, i int) int {
	n := len(s)
	j := i
	if j+1 < n && s[j] == '0' && (s[j+1] == 'x' || s[j+1] == 'X') {
		j += 2
		for j < n && isHexDigit(s[j]) {
			j++
		}
		return j
	}
	for j < n && isDigit(s[j]) {
		j++
	}
	if j < n && s[j] == '.' {
		j++
		for j < n && isDigit(s[j]) {
			j++
		}
	}
	if j < n && (s[j] == 'e' || s[j] == 'E') {
		k := j + 1
		if k < n && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if k < n && isDigit(s[k]) {
			j = k
			for j < n && isDigit(s[j]) {
				j++
			}
		}
	}
	return j
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isHexDigit(b byte) bool {
	return isDigit(b) || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func isWordStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b >= 0x80
}

func isWordPart(b byte) bool {
	return isWordStart(b) || isDigit(b) || b == '$'
}

func validateSQLQuery(query string) (string, []sqlToken, error) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return "", nil, fmt.Errorf("sql: query is empty")
	}
	tokens, err := tokenizeSQL(trimmed)
	if err != nil {
		return "", nil, err
	}

	// Trim trailing whitespace/comments and a single trailing semicolon.
	end := len(tokens)
	for end > 0 && (tokens[end-1].kind == tokSpace || tokens[end-1].kind == tokComment) {
		end--
	}
	if end > 0 && tokens[end-1].kind == tokOp && tokens[end-1].raw == ";" {
		end--
		for end > 0 && (tokens[end-1].kind == tokSpace || tokens[end-1].kind == tokComment) {
			end--
		}
	}
	tokens = tokens[:end]

	var firstWord *sqlToken
	for i := range tokens {
		tok := &tokens[i]
		if tok.kind == tokSpace || tok.kind == tokComment {
			continue
		}
		if firstWord == nil {
			firstWord = tok
		}
		if tok.kind == tokOp && tok.raw == ";" {
			return "", nil, fmt.Errorf("sql: multiple statements are not allowed")
		}
		if tok.kind == tokWord && forbiddenSQLKeywords[tok.upper] {
			return "", nil, fmt.Errorf("sql: forbidden keyword %s", tok.upper)
		}
	}

	if firstWord == nil {
		return "", nil, fmt.Errorf("sql: query is empty")
	}
	if firstWord.kind != tokWord || (firstWord.upper != "SELECT" && firstWord.upper != "WITH") {
		return "", nil, fmt.Errorf("sql: query must start with SELECT or WITH")
	}

	var sb strings.Builder
	for _, tok := range tokens {
		sb.WriteString(tok.raw)
	}
	return strings.TrimSpace(sb.String()), tokens, nil
}

// rewriteNumericComparisons guards ordered comparisons (<, <=, >, >=) against
// numeric literals so non-numeric spreadsheet text (e.g., "n/a") does not match
// numeric ordering due to SQLite's TEXT > REAL storage-class rank.
func rewriteNumericComparisons(tokens []sqlToken) string {
	var sigIdx []int
	for i, t := range tokens {
		if t.kind != tokSpace && t.kind != tokComment {
			sigIdx = append(sigIdx, i)
		}
	}
	if len(sigIdx) == 0 {
		return ""
	}

	// Track whether each significant token is in a top-level/subquery SELECT list.
	inSelect := make([]bool, len(sigIdx))
	var selectStack []bool
	var caseStack []int
	selectDepth := false
	caseDepth := 0
	for p, ti := range sigIdx {
		t := tokens[ti]
		switch t.kind {
		case tokOp:
			switch t.raw {
			case "(":
				selectStack = append(selectStack, selectDepth)
				caseStack = append(caseStack, caseDepth)
				selectDepth = false
				caseDepth = 0
			case ")":
				if len(selectStack) > 0 {
					selectDepth = selectStack[len(selectStack)-1]
					selectStack = selectStack[:len(selectStack)-1]
					caseDepth = caseStack[len(caseStack)-1]
					caseStack = caseStack[:len(caseStack)-1]
				}
			}
		case tokWord:
			switch t.upper {
			case "SELECT":
				selectDepth = true
			case "FROM", "WHERE", "GROUP", "HAVING", "ORDER", "LIMIT", "UNION", "INTERSECT", "EXCEPT":
				if caseDepth == 0 {
					selectDepth = false
				}
			case "CASE":
				caseDepth++
			case "END":
				if caseDepth > 0 {
					caseDepth--
				}
			}
		}
		inSelect[p] = selectDepth && caseDepth == 0
	}

	type replacement struct {
		startTok int
		endTok   int
		text     string
	}
	var reps []replacement

	p := 0
	for p < len(sigIdx) {
		opTok := tokens[sigIdx[p]]
		if opTok.kind != tokOp || (opTok.raw != ">" && opTok.raw != ">=" && opTok.raw != "<" && opTok.raw != "<=") || inSelect[p] {
			p++
			continue
		}

		// Check if RHS is a pure numeric literal/expression.
		if rhsEnd, ok := matchNumericExprForward(tokens, sigIdx, p+1); ok {
			lhsStart, hasSubquery := scanExprBackward(tokens, sigIdx, p-1)
			if lhsStart <= p-1 && !hasSubquery {
				// Only rewrite if LHS is not itself a plain numeric literal.
				if _, lhsIsNum := matchNumericExprForward(tokens, sigIdx, lhsStart); !lhsIsNum || lhsStart < p-1 && !isSpanNumericOnly(tokens, sigIdx, lhsStart, p-1) {
					lhsStr := joinRawTokens(tokens, sigIdx[lhsStart], sigIdx[p-1])
					rhsStr := joinRawTokens(tokens, sigIdx[p+1], sigIdx[rhsEnd])
					wrapped := fmt.Sprintf("(CASE WHEN typeof(%s) IN ('integer','real') THEN (%s %s %s) WHEN typeof(%s) = 'null' THEN NULL ELSE 0 END)",
						lhsStr, lhsStr, opTok.raw, rhsStr, lhsStr)
					reps = append(reps, replacement{
						startTok: sigIdx[lhsStart],
						endTok:   sigIdx[rhsEnd],
						text:     wrapped,
					})
					p = rhsEnd + 1
					continue
				}
			}
		}

		// Symmetric case: numeric literal on LHS, non-literal expression on RHS (e.g. 5 < amount).
		if lhsStart, ok := matchNumericExprBackward(tokens, sigIdx, p-1); ok {
			rhsEnd, hasSubquery := scanExprForward(tokens, sigIdx, p+1)
			if rhsEnd >= p+1 && !hasSubquery && !isSpanNumericOnly(tokens, sigIdx, p+1, rhsEnd) {
				lhsStr := joinRawTokens(tokens, sigIdx[lhsStart], sigIdx[p-1])
				rhsStr := joinRawTokens(tokens, sigIdx[p+1], sigIdx[rhsEnd])
				wrapped := fmt.Sprintf("(CASE WHEN typeof(%s) IN ('integer','real') THEN (%s %s %s) WHEN typeof(%s) = 'null' THEN NULL ELSE 0 END)",
					rhsStr, lhsStr, opTok.raw, rhsStr, rhsStr)
				reps = append(reps, replacement{
					startTok: sigIdx[lhsStart],
					endTok:   sigIdx[rhsEnd],
					text:     wrapped,
				})
				p = rhsEnd + 1
				continue
			}
		}

		p++
	}

	if len(reps) == 0 {
		return ""
	}
	var sb strings.Builder
	cur := 0
	for _, r := range reps {
		if r.startTok < cur {
			continue
		}
		for i := cur; i < r.startTok; i++ {
			sb.WriteString(tokens[i].raw)
		}
		sb.WriteString(r.text)
		cur = r.endTok + 1
	}
	for i := cur; i < len(tokens); i++ {
		sb.WriteString(tokens[i].raw)
	}
	return sb.String()
}

func joinRawTokens(tokens []sqlToken, fromTok, toTok int) string {
	var sb strings.Builder
	for i := fromTok; i <= toTok; i++ {
		sb.WriteString(tokens[i].raw)
	}
	return strings.TrimSpace(sb.String())
}

func isSpanNumericOnly(tokens []sqlToken, sigIdx []int, fromP, toP int) bool {
	end, ok := matchNumericExprForward(tokens, sigIdx, fromP)
	return ok && end == toP
}

func matchNumericExprForward(tokens []sqlToken, sigIdx []int, startP int) (int, bool) {
	p := startP
	if p >= len(sigIdx) {
		return -1, false
	}
	// Optional unary +/-
	if tokens[sigIdx[p]].kind == tokOp && (tokens[sigIdx[p]].raw == "-" || tokens[sigIdx[p]].raw == "+") {
		p++
	}
	if p >= len(sigIdx) || tokens[sigIdx[p]].kind != tokNumber {
		return -1, false
	}
	end := p
	// Allow arithmetic chain of numeric literals (e.g. 5 * 2)
	for end+1 < len(sigIdx) {
		next := tokens[sigIdx[end+1]]
		if next.kind == tokOp && (next.raw == "+" || next.raw == "-" || next.raw == "*" || next.raw == "/" || next.raw == "%") {
			q := end + 2
			if q < len(sigIdx) && tokens[sigIdx[q]].kind == tokOp && (tokens[sigIdx[q]].raw == "-" || tokens[sigIdx[q]].raw == "+") {
				q++
			}
			if q < len(sigIdx) && tokens[sigIdx[q]].kind == tokNumber {
				end = q
				continue
			}
			return -1, false
		}
		break
	}
	if end+1 < len(sigIdx) && !isComparisonExprBoundary(tokens[sigIdx[end+1]]) {
		return -1, false
	}
	return end, true
}

func matchNumericExprBackward(tokens []sqlToken, sigIdx []int, endP int) (int, bool) {
	if endP < 0 || tokens[sigIdx[endP]].kind != tokNumber {
		return -1, false
	}
	start := endP
	if start-1 >= 0 && tokens[sigIdx[start-1]].kind == tokOp && (tokens[sigIdx[start-1]].raw == "-" || tokens[sigIdx[start-1]].raw == "+") {
		if start-2 < 0 || isExprPrefixBoundary(tokens[sigIdx[start-2]]) {
			start--
		}
	}
	if start-1 >= 0 && !isExprPrefixBoundary(tokens[sigIdx[start-1]]) {
		return -1, false
	}
	return start, true
}

func isComparisonExprBoundary(t sqlToken) bool {
	if t.kind == tokOp {
		switch t.raw {
		case ")", ",", ";", "=", "==", "!=", "<>", ">", ">=", "<", "<=":
			return true
		}
		return false
	}
	if t.kind == tokWord {
		switch t.upper {
		case "AND", "OR", "NOT", "IS", "IN", "LIKE", "GLOB", "MATCH", "REGEXP", "BETWEEN",
			"ORDER", "GROUP", "HAVING", "LIMIT", "OFFSET", "UNION", "INTERSECT", "EXCEPT",
			"THEN", "ELSE", "END", "WHEN", "ASC", "DESC", "NULLS", "AS":
			return true
		}
	}
	return false
}

func isExprPrefixBoundary(t sqlToken) bool {
	if t.kind == tokOp {
		switch t.raw {
		case "(", ",", ";", "=", "==", "!=", "<>", ">", ">=", "<", "<=":
			return true
		}
		return false
	}
	if t.kind == tokWord {
		switch t.upper {
		case "WHERE", "ON", "HAVING", "AND", "OR", "NOT", "WHEN", "THEN", "ELSE",
			"SELECT", "SET", "AS", "BY", "IN", "IS", "LIKE", "GLOB", "MATCH", "REGEXP",
			"BETWEEN", "FROM", "JOIN", "VALUES", "DISTINCT", "ALL", "CASE":
			return true
		}
	}
	return false
}

func scanExprBackward(tokens []sqlToken, sigIdx []int, endP int) (int, bool) {
	parenDepth := 0
	caseDepth := 0
	hasSubquery := false
	i := endP
	for i >= 0 {
		t := tokens[sigIdx[i]]
		if t.kind == tokWord && (t.upper == "SELECT" || t.upper == "WITH") && parenDepth > 0 {
			hasSubquery = true
		}
		if t.kind == tokOp {
			if t.raw == ")" {
				parenDepth++
				i--
				continue
			}
			if t.raw == "(" {
				if parenDepth == 0 {
					return i + 1, hasSubquery
				}
				parenDepth--
				i--
				continue
			}
			if parenDepth == 0 && caseDepth == 0 {
				switch t.raw {
				case ",", ";", "=", "==", "!=", "<>", ">", ">=", "<", "<=":
					return i + 1, hasSubquery
				}
			}
		} else if t.kind == tokWord && parenDepth == 0 {
			if t.upper == "END" {
				caseDepth++
				i--
				continue
			}
			if t.upper == "CASE" {
				if caseDepth == 0 {
					return i + 1, hasSubquery
				}
				caseDepth--
				i--
				continue
			}
			if caseDepth == 0 && isExprPrefixBoundary(t) {
				return i + 1, hasSubquery
			}
		}
		i--
	}
	return 0, hasSubquery
}

func scanExprForward(tokens []sqlToken, sigIdx []int, startP int) (int, bool) {
	parenDepth := 0
	caseDepth := 0
	hasSubquery := false
	i := startP
	for i < len(sigIdx) {
		t := tokens[sigIdx[i]]
		if t.kind == tokWord && (t.upper == "SELECT" || t.upper == "WITH") && parenDepth > 0 {
			hasSubquery = true
		}
		if t.kind == tokOp {
			if t.raw == "(" {
				parenDepth++
				i++
				continue
			}
			if t.raw == ")" {
				if parenDepth == 0 {
					return i - 1, hasSubquery
				}
				parenDepth--
				i++
				continue
			}
			if parenDepth == 0 && caseDepth == 0 && isComparisonExprBoundary(t) {
				return i - 1, hasSubquery
			}
		} else if t.kind == tokWord && parenDepth == 0 {
			if t.upper == "CASE" {
				caseDepth++
				i++
				continue
			}
			if t.upper == "END" {
				if caseDepth == 0 {
					return i - 1, hasSubquery
				}
				caseDepth--
				i++
				continue
			}
			if caseDepth == 0 && isComparisonExprBoundary(t) {
				return i - 1, hasSubquery
			}
		}
		i++
	}
	return len(sigIdx) - 1, hasSubquery
}
