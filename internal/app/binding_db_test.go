package app

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestDBConnections_SQLite_CRUD_Run_Refresh_Undo_Dirty(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "inventory.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	_, err = db.Exec(`
		CREATE TABLE products (sku TEXT, qty INTEGER, price REAL);
		INSERT INTO products VALUES ('A-001', 10, 12.5), ('B-002', 5, 40.0);
	`)
	_ = db.Close()
	if err != nil {
		t.Fatalf("seed sqlite: %v", err)
	}

	a := New(testEnv{dir: t.TempDir()}, nil, "")

	// Validation errors.
	if _, err := a.SaveDBConnection(workbook.DBConnectionSpec{Driver: "sqlite"}, ""); err == nil {
		t.Fatal("expected error for empty connection name")
	}
	if _, err := a.SaveDBConnection(workbook.DBConnectionSpec{Name: "Bad", Driver: "oracle"}, ""); err == nil {
		t.Fatal("expected error for unsupported driver")
	}

	// 1. Save SQLite connection -> assigns ID "db-1", marks workbook dirty.
	resp, err := a.SaveDBConnection(workbook.DBConnectionSpec{
		Name:       "Inventory",
		Driver:     "sqlite",
		FilePath:   dbPath,
		SavedQuery: "SELECT sku, qty, price FROM products ORDER BY sku",
	}, "")
	if err != nil {
		t.Fatalf("SaveDBConnection: %v", err)
	}
	if !resp.Meta.Dirty {
		t.Fatal("expected Dirty=true after SaveDBConnection")
	}
	conns := a.ListDBConnections()
	if len(conns) != 1 || conns[0].ID != "db-1" {
		t.Fatalf("unexpected ListDBConnections: %+v", conns)
	}

	// 2. Test connectivity.
	if err := a.TestDBConnection(conns[0], ""); err != nil {
		t.Fatalf("TestDBConnection: %v", err)
	}

	// 3. Run without TargetSheet -> creates "DB_Inventory".
	runResp, err := a.RunDBConnection("db-1", "")
	if err != nil {
		t.Fatalf("RunDBConnection: %v", err)
	}
	outSh, err := a.wb.SheetByID(runResp.Meta.ActiveSheetID)
	if err != nil {
		t.Fatalf("output sheet missing: %v", err)
	}
	if outSh.Name != "DB_Inventory" {
		t.Fatalf("sheet name = %q, want DB_Inventory", outSh.Name)
	}
	if outSh.ValueAt(coord.CellRef{Row: 0, Col: 0}).Str != "sku" {
		t.Fatalf("header A1 = %q, want sku", outSh.ValueAt(coord.CellRef{Row: 0, Col: 0}).Str)
	}
	if outSh.ValueAt(coord.CellRef{Row: 1, Col: 0}).Str != "A-001" || outSh.ValueAt(coord.CellRef{Row: 1, Col: 2}).Num != 12.5 {
		t.Fatalf("unexpected row 1 values: %+v %+v", outSh.ValueAt(coord.CellRef{Row: 1, Col: 0}), outSh.ValueAt(coord.CellRef{Row: 1, Col: 2}))
	}

	// 4. Undo removes DB_Inventory; Redo restores it.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo RunDBConnection: %v", err)
	}
	if _, err := a.wb.SheetByName("DB_Inventory"); err == nil {
		t.Fatal("expected DB_Inventory to be removed on Undo")
	}
	if _, err := a.Redo(); err != nil {
		t.Fatalf("Redo RunDBConnection: %v", err)
	}
	if _, err := a.wb.SheetByName("DB_Inventory"); err != nil {
		t.Fatal("expected DB_Inventory to be restored on Redo")
	}

	// 5. Update DB source data + point TargetSheet to DB_Inventory -> Refresh overwrites in place & is undoable.
	db2, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("reopen sqlite: %v", err)
	}
	_, err = db2.Exec(`UPDATE products SET qty = 99 WHERE sku = 'A-001'`)
	_ = db2.Close()
	if err != nil {
		t.Fatalf("update sqlite: %v", err)
	}

	updated := conns[0]
	updated.TargetSheet = "DB_Inventory"
	if _, err := a.SaveDBConnection(updated, ""); err != nil {
		t.Fatalf("SaveDBConnection update: %v", err)
	}
	if _, err := a.RunDBConnection("db-1", ""); err != nil {
		t.Fatalf("RunDBConnection refresh: %v", err)
	}
	refreshedSh, err := a.wb.SheetByName("DB_Inventory")
	if err != nil {
		t.Fatalf("DB_Inventory missing after refresh: %v", err)
	}
	if got := refreshedSh.ValueAt(coord.CellRef{Row: 1, Col: 1}).Num; got != 99 {
		t.Fatalf("refreshed qty = %v, want 99", got)
	}
	// Undo refresh restores previous qty=10.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo refresh: %v", err)
	}
	if got := refreshedSh.ValueAt(coord.CellRef{Row: 1, Col: 1}).Num; got != 10 {
		t.Fatalf("qty after Undo refresh = %v, want 10", got)
	}

	// 6. Delete connection + Undo delete.
	if _, err := a.DeleteDBConnection("db-1"); err != nil {
		t.Fatalf("DeleteDBConnection: %v", err)
	}
	if len(a.ListDBConnections()) != 0 {
		t.Fatalf("expected 0 connections after delete, got %d", len(a.ListDBConnections()))
	}
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo DeleteDBConnection: %v", err)
	}
	if len(a.ListDBConnections()) != 1 {
		t.Fatalf("expected 1 connection after Undo delete, got %d", len(a.ListDBConnections()))
	}
}

func TestDBConnections_SessionPasswordVolatileLifecycle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-ClickHouse-Key") != "volatile-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"meta":[{"name":"k","type":"String"},{"name":"v","type":"Int64"}],"data":[["ok","7"]]}`))
	}))
	defer srv.Close()

	a := New(testEnv{dir: t.TempDir()}, nil, "")

	spec := workbook.DBConnectionSpec{
		Name:       "CH",
		Driver:     "clickhouse",
		Host:       srv.URL,
		Database:   "default",
		Username:   "admin",
		SavedQuery: "SELECT 'ok' AS k, toInt64(7) AS v",
	}
	if _, err := a.SaveDBConnection(spec, "volatile-secret"); err != nil {
		t.Fatalf("SaveDBConnection: %v", err)
	}
	saved := a.ListDBConnections()[0]

	// Workbook DBConnectionSpec never holds password, and TestDBConnection uses session cache.
	if err := a.TestDBConnection(saved, ""); err != nil {
		t.Fatalf("TestDBConnection with cached session password failed: %v", err)
	}

	// RunDBConnection with empty password also uses session cache.
	resp, err := a.RunDBConnection(saved.ID, "")
	if err != nil {
		t.Fatalf("RunDBConnection with cached session password: %v", err)
	}
	sh, err := a.wb.SheetByID(resp.Meta.ActiveSheetID)
	if err != nil {
		t.Fatalf("sheet missing: %v", err)
	}
	if sh.ValueAt(coord.CellRef{Row: 1, Col: 0}).Kind != value.KindString || sh.ValueAt(coord.CellRef{Row: 1, Col: 0}).Str != "ok" {
		t.Fatalf("unexpected cell A2: %+v", sh.ValueAt(coord.CellRef{Row: 1, Col: 0}))
	}
	if sh.ValueAt(coord.CellRef{Row: 1, Col: 1}).Num != 7 {
		t.Fatalf("unexpected cell B2: %+v", sh.ValueAt(coord.CellRef{Row: 1, Col: 1}))
	}

	// A fresh App instance (simulating reopening a saved workbook) does NOT have the password.
	b := New(testEnv{dir: t.TempDir()}, nil, "")
	if err := b.TestDBConnection(saved, ""); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected 401 on fresh App without session password, got: %v", err)
	}

	// DeleteDBConnection clears the volatile password from App a.
	if _, err := a.DeleteDBConnection(saved.ID); err != nil {
		t.Fatalf("DeleteDBConnection: %v", err)
	}
	if got := a.getDBPassword(saved.ID); got != "" {
		t.Fatalf("expected volatile password to be deleted, got %q", got)
	}
}
