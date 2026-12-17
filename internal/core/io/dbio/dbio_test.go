package dbio

import (
	"context"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestBuildDSN(t *testing.T) {
	tests := []struct {
		name       string
		spec       workbook.DBConnectionSpec
		password   string
		wantDriver string
		wantSubs   []string
		wantErr    bool
	}{
		{
			name: "sqlite",
			spec: workbook.DBConnectionSpec{
				Driver:   "sqlite",
				FilePath: "/tmp/sample.db",
			},
			wantDriver: "sqlite",
			wantSubs:   []string{"/tmp/sample.db"},
		},
		{
			name: "sqlite missing path",
			spec: workbook.DBConnectionSpec{
				Driver: "sqlite",
			},
			wantErr: true,
		},
		{
			name: "postgres defaults",
			spec: workbook.DBConnectionSpec{
				Driver:   "postgres",
				Host:     "db.example.com",
				Database: "analytics",
				Username: "reader",
			},
			password:   "s3cr3t!",
			wantDriver: "postgres",
			wantSubs:   []string{"postgres://", "reader:s3cr3t%21@db.example.com:5432/analytics", "sslmode=prefer"},
		},
		{
			name: "postgres custom port and ssl",
			spec: workbook.DBConnectionSpec{
				Driver:   "postgres",
				Host:     "10.0.0.5",
				Port:     5433,
				Database: "prod",
				Username: "ro",
				SSLMode:  "require",
			},
			password:   "pw",
			wantDriver: "postgres",
			wantSubs:   []string{"10.0.0.5:5433/prod", "sslmode=require"},
		},
		{
			name:    "postgres missing host",
			spec:    workbook.DBConnectionSpec{Driver: "postgres"},
			wantErr: true,
		},
		{
			name: "mysql",
			spec: workbook.DBConnectionSpec{
				Driver:   "mysql",
				Host:     "mysql.local",
				Database: "sales",
				Username: "bi",
				SSLMode:  "true",
			},
			password:   "pass",
			wantDriver: "mysql",
			wantSubs:   []string{"bi:pass@tcp(mysql.local:3306)/sales", "parseTime=true", "tls=true"},
		},
		{
			name:    "mysql missing host",
			spec:    workbook.DBConnectionSpec{Driver: "mysql"},
			wantErr: true,
		},
		{
			name: "mssql",
			spec: workbook.DBConnectionSpec{
				Driver:   "mssql",
				Host:     "sql.corp.local",
				Port:     1434,
				Database: "Warehouse",
				Username: "sa",
				SSLMode:  "disable",
			},
			password:   "Secret",
			wantDriver: "sqlserver",
			wantSubs:   []string{"sqlserver://", "sa:Secret@sql.corp.local:1434", "database=Warehouse", "encrypt=disable"},
		},
		{
			name:    "mssql missing host",
			spec:    workbook.DBConnectionSpec{Driver: "mssql"},
			wantErr: true,
		},
		{
			name:    "unsupported driver",
			spec:    workbook.DBConnectionSpec{Driver: "oracle", Host: "localhost"},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			drv, dsn, err := BuildDSN(tc.spec, tc.password)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got driver=%q dsn=%q", drv, dsn)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if drv != tc.wantDriver {
				t.Fatalf("driver = %q, want %q", drv, tc.wantDriver)
			}
			for _, sub := range tc.wantSubs {
				if !strings.Contains(dsn, sub) {
					t.Fatalf("dsn %q missing %q", dsn, sub)
				}
			}
		})
	}
}

func TestSQLiteQueryAndTestConnection(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "sales.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	_, err = db.Exec(`
		CREATE TABLE orders (
			id INTEGER PRIMARY KEY,
			customer TEXT,
			amount REAL,
			paid INTEGER,
			raw_tag BLOB,
			created_at DATETIME
		);
		INSERT INTO orders (id, customer, amount, paid, raw_tag, created_at) VALUES
			(1, 'Acme', 125.50, 1, X'4142', '2026-01-15'),
			(2, 'Beta', NULL, 0, NULL, '2026-02-01 09:30:00'),
			(3, 'Gamma', 99.0, 1, X'43', NULL);
	`)
	_ = db.Close()
	if err != nil {
		t.Fatalf("seed sqlite: %v", err)
	}

	spec := workbook.DBConnectionSpec{
		ID:       "db-1",
		Name:     "Local SQLite",
		Driver:   "sqlite",
		FilePath: dbPath,
	}

	ctx := context.Background()
	if err := TestConnection(ctx, spec, ""); err != nil {
		t.Fatalf("TestConnection: %v", err)
	}

	// Missing SQLite file should fail cleanly without creating a blank DB file.
	missingSpec := workbook.DBConnectionSpec{
		Driver:   "sqlite",
		FilePath: filepath.Join(t.TempDir(), "does_not_exist.db"),
	}
	if err := TestConnection(ctx, missingSpec, ""); err == nil {
		t.Fatal("expected error for missing sqlite file")
	}

	// Query with leading comment, CTE, and trailing semicolon.
	headers, rows, err := QueryDatabase(ctx, spec, "", `
		-- fetch paid orders
		WITH recent AS (SELECT id, customer, amount, raw_tag, created_at FROM orders)
		SELECT id, customer, amount, raw_tag, created_at FROM recent ORDER BY id;
	`, 0)
	if err != nil {
		t.Fatalf("QueryDatabase: %v", err)
	}
	if len(headers) != 5 || headers[0] != "id" || headers[1] != "customer" {
		t.Fatalf("unexpected headers: %+v", headers)
	}
	if len(rows) != 3 {
		t.Fatalf("len(rows) = %d, want 3", len(rows))
	}
	if rows[0][0].Kind != value.KindNumber || rows[0][0].Num != 1 {
		t.Fatalf("row 0 id = %+v, want 1", rows[0][0])
	}
	if rows[0][1].Kind != value.KindString || rows[0][1].Str != "Acme" {
		t.Fatalf("row 0 customer = %+v, want Acme", rows[0][1])
	}
	if rows[0][2].Kind != value.KindNumber || rows[0][2].Num != 125.5 {
		t.Fatalf("row 0 amount = %+v, want 125.5", rows[0][2])
	}
	if rows[0][3].Kind != value.KindString || rows[0][3].Str != "AB" {
		t.Fatalf("row 0 raw_tag = %+v, want AB", rows[0][3])
	}
	if !rows[1][2].IsEmpty() {
		t.Fatalf("row 1 null amount = %+v, want Empty", rows[1][2])
	}

	// Verify maxRows cap.
	_, capped, err := QueryDatabase(ctx, spec, "", "SELECT id FROM orders ORDER BY id", 2)
	if err != nil {
		t.Fatalf("QueryDatabase maxRows=2: %v", err)
	}
	if len(capped) != 2 {
		t.Fatalf("len(capped) = %d, want 2", len(capped))
	}
}

func TestQueryDatabaseReadOnlyValidation(t *testing.T) {
	spec := workbook.DBConnectionSpec{
		Driver:   "sqlite",
		FilePath: ":memory:",
	}
	invalid := []string{
		"",
		"   \n\t ",
		"DROP TABLE users",
		"INSERT INTO t VALUES (1)",
		"UPDATE t SET a = 1",
		"DELETE FROM t",
		"SELECT 1; DROP TABLE t",
		"WITH d AS (DELETE FROM t RETURNING *) SELECT * FROM d",
	}
	for _, q := range invalid {
		if _, _, err := QueryDatabase(context.Background(), spec, "", q, 0); err == nil {
			t.Fatalf("expected read-only validation error for %q", q)
		}
	}
}

func TestClickHouseQueryAndTestConnection(t *testing.T) {
	var seenMethod, seenDB, seenFormat, seenUser, seenKey, seenBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenMethod = r.Method
		seenDB = r.URL.Query().Get("database")
		seenFormat = r.URL.Query().Get("default_format")
		seenUser = r.Header.Get("X-ClickHouse-User")
		seenKey = r.Header.Get("X-ClickHouse-Key")
		b, _ := io.ReadAll(r.Body)
		seenBody = string(b)

		if seenKey != "ch-secret" {
			http.Error(w, "Authentication failed", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if strings.TrimSpace(seenBody) == "SELECT 1" {
			_, _ = w.Write([]byte(`{"meta":[{"name":"1","type":"UInt8"}],"data":[[1]]}`))
			return
		}
		_, _ = w.Write([]byte(`{
			"meta": [
				{"name": "id", "type": "UInt64"},
				{"name": "region", "type": "LowCardinality(String)"},
				{"name": "rev", "type": "Nullable(Float64)"},
				{"name": "active", "type": "Bool"}
			],
			"data": [
				["101", "EMEA", 450.25, true],
				["102", "APAC", null, false]
			]
		}`))
	}))
	defer srv.Close()

	spec := workbook.DBConnectionSpec{
		ID:       "ch-1",
		Name:     "ClickHouse Mock",
		Driver:   "clickhouse",
		Host:     srv.URL,
		Database: "metrics",
		Username: "analyst",
	}

	ctx := context.Background()
	if err := TestConnection(ctx, spec, "wrong"); err == nil {
		t.Fatal("expected auth failure for wrong ClickHouse password")
	}
	if err := TestConnection(ctx, spec, "ch-secret"); err != nil {
		t.Fatalf("TestConnection: %v", err)
	}

	headers, rows, err := QueryDatabase(ctx, spec, "ch-secret", "SELECT id, region, rev, active FROM events;", 0)
	if err != nil {
		t.Fatalf("QueryDatabase clickhouse: %v", err)
	}
	if seenMethod != http.MethodPost || seenDB != "metrics" || seenFormat != "JSONCompact" {
		t.Fatalf("unexpected request metadata: method=%q db=%q fmt=%q", seenMethod, seenDB, seenFormat)
	}
	if seenUser != "analyst" || seenKey != "ch-secret" {
		t.Fatalf("unexpected auth headers: user=%q key=%q", seenUser, seenKey)
	}
	if seenBody != "SELECT id, region, rev, active FROM events" {
		t.Fatalf("unexpected body: %q", seenBody)
	}
	if len(headers) != 4 || headers[0] != "id" || headers[3] != "active" {
		t.Fatalf("unexpected headers: %+v", headers)
	}
	if len(rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2", len(rows))
	}
	if rows[0][0].Kind != value.KindNumber || rows[0][0].Num != 101 {
		t.Fatalf("row 0 id = %+v, want Number(101)", rows[0][0])
	}
	if rows[0][1].Kind != value.KindString || rows[0][1].Str != "EMEA" {
		t.Fatalf("row 0 region = %+v, want String(EMEA)", rows[0][1])
	}
	if rows[0][2].Kind != value.KindNumber || rows[0][2].Num != 450.25 {
		t.Fatalf("row 0 rev = %+v, want Number(450.25)", rows[0][2])
	}
	if rows[0][3].Kind != value.KindBool || !rows[0][3].Bool {
		t.Fatalf("row 0 active = %+v, want Bool(true)", rows[0][3])
	}
	if !rows[1][2].IsEmpty() {
		t.Fatalf("row 1 rev = %+v, want Empty", rows[1][2])
	}
	if rows[1][3].Kind != value.KindBool || rows[1][3].Bool {
		t.Fatalf("row 1 active = %+v, want Bool(false)", rows[1][3])
	}
}
