// Package dbio executes read-only queries against external SQL databases
// (SQLite, PostgreSQL, MySQL, MS SQL Server) and ClickHouse over HTTP.
package dbio

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	_ "github.com/microsoft/go-mssqldb"
	_ "modernc.org/sqlite"

	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// DefaultMaxRows caps query result sets when callers pass maxRows <= 0.
const DefaultMaxRows = 100_000

const (
	defaultPostgresPort   = 5432
	defaultMySQLPort      = 3306
	defaultMSSQLPort      = 1433
	defaultClickHousePort = 8123
	maxErrorBodyBytes     = 4096
)

// BuildDSN builds the database/sql driver name and data source name for SQL drivers.
func BuildDSN(spec workbook.DBConnectionSpec, password string) (driverName, dsn string, err error) {
	driver := strings.ToLower(strings.TrimSpace(spec.Driver))
	switch driver {
	case "sqlite":
		filePath := strings.TrimSpace(spec.FilePath)
		if filePath == "" {
			return "", "", fmt.Errorf("dbio: sqlite file path is required")
		}
		return "sqlite", filePath, nil

	case "postgres":
		host := strings.TrimSpace(spec.Host)
		if host == "" {
			return "", "", fmt.Errorf("dbio: postgres host is required")
		}
		port := spec.Port
		if port <= 0 {
			port = defaultPostgresPort
		}
		u := &url.URL{
			Scheme: "postgres",
			Host:   net.JoinHostPort(host, strconv.Itoa(port)),
			Path:   "/" + strings.TrimPrefix(strings.TrimSpace(spec.Database), "/"),
		}
		if spec.Username != "" {
			if password != "" {
				u.User = url.UserPassword(spec.Username, password)
			} else {
				u.User = url.User(spec.Username)
			}
		}
		q := url.Values{}
		sslMode := strings.TrimSpace(spec.SSLMode)
		if sslMode == "" {
			sslMode = "prefer"
		}
		q.Set("sslmode", sslMode)
		u.RawQuery = q.Encode()
		return "postgres", u.String(), nil

	case "mysql":
		host := strings.TrimSpace(spec.Host)
		if host == "" {
			return "", "", fmt.Errorf("dbio: mysql host is required")
		}
		port := spec.Port
		if port <= 0 {
			port = defaultMySQLPort
		}
		var auth string
		if spec.Username != "" {
			if password != "" {
				auth = spec.Username + ":" + password + "@"
			} else {
				auth = spec.Username + "@"
			}
		}
		addr := net.JoinHostPort(host, strconv.Itoa(port))
		dbName := strings.TrimSpace(spec.Database)
		q := url.Values{}
		q.Set("parseTime", "true")
		if sslMode := strings.TrimSpace(spec.SSLMode); sslMode != "" {
			if strings.EqualFold(sslMode, "disable") {
				q.Set("tls", "false")
			} else {
				q.Set("tls", sslMode)
			}
		}
		return "mysql", fmt.Sprintf("%stcp(%s)/%s?%s", auth, addr, dbName, q.Encode()), nil

	case "mssql":
		host := strings.TrimSpace(spec.Host)
		if host == "" {
			return "", "", fmt.Errorf("dbio: mssql host is required")
		}
		port := spec.Port
		if port <= 0 {
			port = defaultMSSQLPort
		}
		u := &url.URL{
			Scheme: "sqlserver",
			Host:   net.JoinHostPort(host, strconv.Itoa(port)),
		}
		if spec.Username != "" {
			if password != "" {
				u.User = url.UserPassword(spec.Username, password)
			} else {
				u.User = url.User(spec.Username)
			}
		}
		q := url.Values{}
		if dbName := strings.TrimSpace(spec.Database); dbName != "" {
			q.Set("database", dbName)
		}
		if sslMode := strings.TrimSpace(spec.SSLMode); sslMode != "" {
			q.Set("encrypt", sslMode)
		}
		u.RawQuery = q.Encode()
		return "sqlserver", u.String(), nil

	default:
		return "", "", fmt.Errorf("dbio: unsupported sql driver %q", spec.Driver)
	}
}

// TestConnection verifies connectivity to the configured database.
func TestConnection(ctx context.Context, spec workbook.DBConnectionSpec, password string) error {
	driver := strings.ToLower(strings.TrimSpace(spec.Driver))
	if driver == "clickhouse" {
		_, _, err := QueryDatabase(ctx, spec, password, "SELECT 1", 1)
		return err
	}
	driverName, dsn, err := BuildDSN(spec, password)
	if err != nil {
		return err
	}
	if driver == "sqlite" && dsn != ":memory:" && !strings.HasPrefix(dsn, "file:") {
		if _, statErr := os.Stat(dsn); statErr != nil {
			return fmt.Errorf("dbio: sqlite file %q: %w", dsn, statErr)
		}
	}
	db, err := sql.Open(driverName, dsn)
	if err != nil {
		return fmt.Errorf("dbio: open %s: %w", driver, err)
	}
	defer func() { _ = db.Close() }()

	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("dbio: ping %s: %w", driver, err)
	}
	return nil
}

// QueryDatabase executes a validated read-only query and returns column headers and typed rows.
func QueryDatabase(ctx context.Context, spec workbook.DBConnectionSpec, password, query string, maxRows int) ([]string, [][]value.Value, error) {
	cleanQuery, err := validateReadOnlyQuery(query)
	if err != nil {
		return nil, nil, err
	}
	if maxRows <= 0 {
		maxRows = DefaultMaxRows
	}

	driver := strings.ToLower(strings.TrimSpace(spec.Driver))
	if driver == "clickhouse" {
		return queryClickHouse(ctx, spec, password, cleanQuery, maxRows)
	}
	return querySQL(ctx, spec, password, cleanQuery, maxRows)
}

func querySQL(ctx context.Context, spec workbook.DBConnectionSpec, password, query string, maxRows int) ([]string, [][]value.Value, error) {
	driverName, dsn, err := BuildDSN(spec, password)
	if err != nil {
		return nil, nil, err
	}
	if strings.EqualFold(strings.TrimSpace(spec.Driver), "sqlite") && dsn != ":memory:" && !strings.HasPrefix(dsn, "file:") {
		if _, statErr := os.Stat(dsn); statErr != nil {
			return nil, nil, fmt.Errorf("dbio: sqlite file %q: %w", dsn, statErr)
		}
	}

	db, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("dbio: open %s: %w", spec.Driver, err)
	}
	defer func() { _ = db.Close() }()

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, nil, fmt.Errorf("dbio: query %s: %w", spec.Driver, err)
	}
	defer func() { _ = rows.Close() }()

	cols, err := rows.Columns()
	if err != nil {
		return nil, nil, fmt.Errorf("dbio: columns: %w", err)
	}

	rawVals := make([]any, len(cols))
	scanDest := make([]any, len(cols))
	for i := range rawVals {
		scanDest[i] = &rawVals[i]
	}

	var result [][]value.Value
	for rows.Next() {
		if len(result) >= maxRows {
			break
		}
		if err := rows.Scan(scanDest...); err != nil {
			return nil, nil, fmt.Errorf("dbio: scan row: %w", err)
		}
		row := make([]value.Value, len(cols))
		for i, v := range rawVals {
			row[i] = sqlValueToCell(v)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("dbio: iterate rows: %w", err)
	}
	return cols, result, nil
}

type clickHouseCompactResponse struct {
	Meta []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"meta"`
	Data [][]any `json:"data"`
}

func buildClickHouseURL(spec workbook.DBConnectionSpec) (string, error) {
	host := strings.TrimSpace(spec.Host)
	if host == "" {
		return "", fmt.Errorf("dbio: clickhouse host is required")
	}

	var u *url.URL
	if strings.HasPrefix(host, "http://") || strings.HasPrefix(host, "https://") {
		parsed, err := url.Parse(host)
		if err != nil {
			return "", fmt.Errorf("dbio: invalid clickhouse url %q: %w", host, err)
		}
		if spec.Port > 0 && parsed.Port() == "" {
			parsed.Host = net.JoinHostPort(parsed.Hostname(), strconv.Itoa(spec.Port))
		}
		if parsed.Path == "" {
			parsed.Path = "/"
		}
		u = parsed
	} else {
		scheme := "http"
		if strings.EqualFold(spec.SSLMode, "require") ||
			strings.EqualFold(spec.SSLMode, "verify-full") ||
			strings.EqualFold(spec.SSLMode, "true") ||
			spec.Port == 8443 {
			scheme = "https"
		}
		hostPort := host
		if spec.Port > 0 {
			h := host
			if parsedHost, _, err := net.SplitHostPort(host); err == nil {
				h = parsedHost
			}
			hostPort = net.JoinHostPort(h, strconv.Itoa(spec.Port))
		} else if _, _, err := net.SplitHostPort(host); err != nil {
			hostPort = net.JoinHostPort(host, strconv.Itoa(defaultClickHousePort))
		}
		u = &url.URL{
			Scheme: scheme,
			Host:   hostPort,
			Path:   "/",
		}
	}

	q := u.Query()
	if dbName := strings.TrimSpace(spec.Database); dbName != "" {
		q.Set("database", dbName)
	}
	q.Set("default_format", "JSONCompact")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func queryClickHouse(ctx context.Context, spec workbook.DBConnectionSpec, password, query string, maxRows int) ([]string, [][]value.Value, error) {
	endpoint, err := buildClickHouseURL(spec)
	if err != nil {
		return nil, nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(query))
	if err != nil {
		return nil, nil, fmt.Errorf("dbio: build clickhouse request: %w", err)
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	if spec.Username != "" {
		req.Header.Set("X-ClickHouse-User", spec.Username)
	}
	if password != "" {
		req.Header.Set("X-ClickHouse-Key", password)
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("dbio: clickhouse request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
		return nil, nil, fmt.Errorf("dbio: clickhouse HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	var decoded clickHouseCompactResponse
	dec := json.NewDecoder(resp.Body)
	dec.UseNumber()
	if err := dec.Decode(&decoded); err != nil {
		return nil, nil, fmt.Errorf("dbio: decode clickhouse json: %w", err)
	}

	headers := make([]string, len(decoded.Meta))
	colTypes := make([]string, len(decoded.Meta))
	for i, m := range decoded.Meta {
		headers[i] = m.Name
		colTypes[i] = m.Type
	}

	limit := len(decoded.Data)
	if limit > maxRows {
		limit = maxRows
	}
	rows := make([][]value.Value, limit)
	for r := 0; r < limit; r++ {
		srcRow := decoded.Data[r]
		row := make([]value.Value, len(headers))
		for c := 0; c < len(headers); c++ {
			if c >= len(srcRow) {
				row[c] = value.Empty()
				continue
			}
			row[c] = clickHouseValueToCell(srcRow[c], colTypes[c])
		}
		rows[r] = row
	}
	return headers, rows, nil
}

func sqlValueToCell(v any) value.Value {
	switch x := v.(type) {
	case nil:
		return value.Empty()
	case int64:
		return value.Number(float64(x))
	case int32:
		return value.Number(float64(x))
	case int:
		return value.Number(float64(x))
	case uint64:
		return value.Number(float64(x))
	case float64:
		return value.Number(x)
	case float32:
		return value.Number(float64(x))
	case bool:
		return value.Bool(x)
	case []byte:
		return value.String(string(x))
	case string:
		return value.String(x)
	case time.Time:
		return timeToCell(x)
	default:
		return value.String(fmt.Sprint(x))
	}
}

func timeToCell(t time.Time) value.Value {
	if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 && t.Nanosecond() == 0 {
		return value.String(t.Format("2006-01-02"))
	}
	if t.Nanosecond() == 0 {
		return value.String(t.Format("2006-01-02 15:04:05"))
	}
	return value.String(t.Format(time.RFC3339Nano))
}

func clickHouseValueToCell(v any, colType string) value.Value {
	switch x := v.(type) {
	case nil:
		return value.Empty()
	case bool:
		return value.Bool(x)
	case json.Number:
		if f, err := x.Float64(); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return value.Number(f)
		}
		return value.String(x.String())
	case string:
		if isClickHouseNumericType(colType) {
			if f, err := strconv.ParseFloat(x, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
				return value.Number(f)
			}
		}
		return value.String(x)
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return value.String(fmt.Sprint(x))
		}
		return value.String(string(b))
	}
}

func isClickHouseNumericType(t string) bool {
	for {
		t = strings.TrimSpace(t)
		switch {
		case strings.HasPrefix(t, "Nullable(") && strings.HasSuffix(t, ")"):
			t = t[len("Nullable(") : len(t)-1]
		case strings.HasPrefix(t, "LowCardinality(") && strings.HasSuffix(t, ")"):
			t = t[len("LowCardinality(") : len(t)-1]
		default:
			goto checked
		}
	}
checked:
	switch {
	case strings.HasPrefix(t, "Int"),
		strings.HasPrefix(t, "UInt"),
		strings.HasPrefix(t, "Float"),
		strings.HasPrefix(t, "Decimal"):
		return true
	default:
		return false
	}
}

func validateReadOnlyQuery(query string) (string, error) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return "", fmt.Errorf("dbio: query is required")
	}

	tokens := tokenizeSQL(trimmed)
	if len(tokens) == 0 {
		return "", fmt.Errorf("dbio: query is required")
	}

	first := strings.ToUpper(tokens[0])
	switch first {
	case "SELECT", "WITH", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "VALUES":
	default:
		return "", fmt.Errorf("dbio: only read-only queries are allowed (got %q)", tokens[0])
	}

	// Reject multi-statement queries (a semicolon followed by any token) and mutating CTEs.
	for i, tok := range tokens {
		if tok == ";" && i < len(tokens)-1 {
			return "", fmt.Errorf("dbio: multiple SQL statements are not allowed")
		}
		switch strings.ToUpper(tok) {
		case "INSERT", "UPDATE", "DELETE", "DROP", "ALTER", "CREATE", "TRUNCATE",
			"REPLACE", "MERGE", "GRANT", "REVOKE", "ATTACH", "DETACH", "VACUUM":
			return "", fmt.Errorf("dbio: mutating SQL keyword %q is not allowed", tok)
		}
	}

	// Strip trailing semicolon so ClickHouse default_format=JSONCompact works cleanly.
	out := strings.TrimSpace(trimmed)
	for strings.HasSuffix(out, ";") {
		out = strings.TrimSpace(strings.TrimSuffix(out, ";"))
	}
	return out, nil
}

// tokenizeSQL extracts SQL word tokens and ';' outside comments and quoted literals/identifiers.
func tokenizeSQL(s string) []string {
	var tokens []string
	i := 0
	n := len(s)
	for i < n {
		ch := s[i]
		// Whitespace.
		if unicode.IsSpace(rune(ch)) {
			i++
			continue
		}
		// Line comment (-- ...)
		if ch == '-' && i+1 < n && s[i+1] == '-' {
			i += 2
			for i < n && s[i] != '\n' {
				i++
			}
			continue
		}
		// Block comment (/* ... */)
		if ch == '/' && i+1 < n && s[i+1] == '*' {
			i += 2
			for i+1 < n && (s[i] != '*' || s[i+1] != '/') {
				i++
			}
			if i+1 < n {
				i += 2
			} else {
				i = n
			}
			continue
		}
		// Quoted string or identifier ('...', "...", `...`).
		if ch == '\'' || ch == '"' || ch == '`' {
			quote := ch
			i++
			for i < n {
				if s[i] == quote {
					if i+1 < n && s[i+1] == quote {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			continue
		}
		if ch == ';' {
			tokens = append(tokens, ";")
			i++
			continue
		}
		if isSQLIdentChar(ch) {
			start := i
			for i < n && isSQLIdentChar(s[i]) {
				i++
			}
			tokens = append(tokens, s[start:i])
			continue
		}
		i++
	}
	return tokens
}

func isSQLIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}
