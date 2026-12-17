package analysis

import (
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func seedSQLTestSheetRows(sh *workbook.Sheet, rows [][]any) {
	for r, row := range rows {
		for c, cell := range row {
			if cell == nil {
				continue
			}
			ref := coord.CellRef{Row: int32(r), Col: int32(c)}
			switch v := cell.(type) {
			case string:
				sh.Grid.SetValue(ref, value.String(v))
			case float64:
				sh.Grid.SetValue(ref, value.Number(v))
			case int:
				sh.Grid.SetValue(ref, value.Number(float64(v)))
			case bool:
				sh.Grid.SetValue(ref, value.Bool(v))
			}
		}
	}
}

func makeOrdersCustomersWorkbook(t *testing.T) *workbook.Workbook {
	t.Helper()
	wb := workbook.New()
	orders := wb.ActiveSheet()
	orders.Name = "Orders"
	seedSQLTestSheetRows(orders, [][]any{
		{"order_id", "customer_id", "category", "amount", "note"},
		{1, 10, "Hardware", 120.0, "priority"},
		{2, 20, "Software", 45.0, nil},
		{3, 10, "Software", 200.0, "renewal"},
		{4, 30, "Services", 75.0, "DELETE later"},
		{5, 99, "Hardware", 300.0, ""},
	})

	customers, err := wb.AddSheet("Customers")
	if err != nil {
		t.Fatalf("AddSheet Customers: %v", err)
	}
	seedSQLTestSheetRows(customers, [][]any{
		{"id", "name", "tier"},
		{10, "Acme Corp", "Gold"},
		{20, "Beta LLC", "Silver"},
		{30, "Gamma Inc", "Gold"},
	})
	return wb
}

func TestSQLiteOperatorsAndNulls(t *testing.T) {
	wb := makeOrdersCustomersWorkbook(t)

	// OR + IN
	res, err := RunSheetSQL(wb, "SELECT order_id FROM Orders WHERE (category = 'Hardware' OR category = 'Services') AND customer_id IN (10, 30) ORDER BY order_id;")
	if err != nil {
		t.Fatalf("OR/IN error: %v", err)
	}
	if len(res.Rows) != 2 || res.Rows[0][0] != value.Number(1) || res.Rows[1][0] != value.Number(4) {
		t.Fatalf("unexpected OR/IN result: %+v", res.Rows)
	}

	// LIKE
	res, err = RunSheetSQL(wb, "SELECT name FROM Customers WHERE name LIKE '%Corp'")
	if err != nil || len(res.Rows) != 1 || res.Rows[0][0] != value.String("Acme Corp") {
		t.Fatalf("LIKE result = (%+v, %v), want Acme Corp", res.Rows, err)
	}

	// BETWEEN
	res, err = RunSheetSQL(wb, "SELECT order_id FROM Orders WHERE amount BETWEEN 50 AND 200 ORDER BY order_id")
	if err != nil || len(res.Rows) != 3 {
		t.Fatalf("BETWEEN result = (%+v, %v), want 3 rows", res.Rows, err)
	}

	// IS NULL and IS NOT NULL
	res, err = RunSheetSQL(wb, "SELECT order_id FROM Orders WHERE note IS NULL")
	if err != nil || len(res.Rows) != 1 || res.Rows[0][0] != value.Number(2) {
		t.Fatalf("IS NULL result = (%+v, %v), want order_id=2", res.Rows, err)
	}
	res, err = RunSheetSQL(wb, "SELECT COUNT(*) FROM Orders WHERE note IS NOT NULL")
	if err != nil || len(res.Rows) != 1 || res.Rows[0][0] != value.Number(4) {
		t.Fatalf("IS NOT NULL count = (%+v, %v), want 4", res.Rows, err)
	}
	if len(res.Columns) != 1 || res.Columns[0] != "COUNT(*)" {
		t.Fatalf("expected COUNT(*) column header, got %+v", res.Columns)
	}
}

func TestSQLiteJoins(t *testing.T) {
	wb := makeOrdersCustomersWorkbook(t)

	// INNER JOIN
	res, err := RunSheetSQL(wb, `
		SELECT o.order_id, c.name, o.amount
		FROM Orders o
		INNER JOIN Customers c ON o.customer_id = c.id
		ORDER BY o.order_id ASC
	`)
	if err != nil {
		t.Fatalf("INNER JOIN error: %v", err)
	}
	if len(res.Rows) != 4 {
		t.Fatalf("INNER JOIN rows = %d, want 4", len(res.Rows))
	}

	// LEFT JOIN (order 5 has customer_id=99 which has no customer row -> NULL name)
	res, err = RunSheetSQL(wb, `
		SELECT o.order_id, c.name
		FROM Orders o
		LEFT JOIN Customers c ON o.customer_id = c.id
		WHERE c.name IS NULL
	`)
	if err != nil {
		t.Fatalf("LEFT JOIN error: %v", err)
	}
	if len(res.Rows) != 1 || res.Rows[0][0] != value.Number(5) || !res.Rows[0][1].IsEmpty() {
		t.Fatalf("LEFT JOIN unmatched row = (%+v), want order_id=5 and Empty name", res.Rows)
	}
}

func TestSQLiteSubqueryAndCTE(t *testing.T) {
	wb := makeOrdersCustomersWorkbook(t)

	// Subquery in WHERE
	res, err := RunSheetSQL(wb, `
		SELECT order_id, amount
		FROM Orders
		WHERE customer_id IN (SELECT id FROM Customers WHERE tier = 'Gold')
		ORDER BY order_id
	`)
	if err != nil || len(res.Rows) != 3 {
		t.Fatalf("subquery result = (%+v, %v), want 3 rows", res.Rows, err)
	}

	// CTE with leading comments and trailing semicolon
	res, err = RunSheetSQL(wb, `
		/* Top customer spenders */
		-- using CTE
		WITH CustomerSpend AS (
			SELECT c.name AS customer_name, SUM(o.amount) AS total_spend
			FROM Orders o
			INNER JOIN Customers c ON o.customer_id = c.id
			GROUP BY c.name
		)
		SELECT customer_name, total_spend
		FROM CustomerSpend
		WHERE total_spend > 100
		ORDER BY total_spend DESC, customer_name ASC;
	`)
	if err != nil {
		t.Fatalf("CTE error: %v", err)
	}
	if len(res.Rows) != 1 || res.Rows[0][0] != value.String("Acme Corp") || res.Rows[0][1] != value.Number(320) {
		t.Fatalf("CTE result = %+v, want Acme Corp = 320", res.Rows)
	}
}

func TestSQLiteGroupByHavingMultiOrderBy(t *testing.T) {
	wb := makeOrdersCustomersWorkbook(t)

	res, err := RunSheetSQL(wb, `
		SELECT c.tier, o.category, SUM(o.amount) AS total
		FROM Orders o
		INNER JOIN Customers c ON o.customer_id = c.id
		GROUP BY c.tier, o.category
		HAVING SUM(o.amount) >= 75
		ORDER BY total DESC, o.category ASC
	`)
	if err != nil {
		t.Fatalf("GROUP BY HAVING error: %v", err)
	}
	// Gold+Software=200, Gold+Hardware=120, Gold+Services=75 (Silver+Software=45 excluded by HAVING)
	if len(res.Rows) != 3 {
		t.Fatalf("expected 3 grouped rows, got %+v", res.Rows)
	}
	if res.Rows[0][2] != value.Number(200) || res.Rows[1][2] != value.Number(120) || res.Rows[2][2] != value.Number(75) {
		t.Fatalf("unexpected GROUP BY/HAVING ordering: %+v", res.Rows)
	}
}

func TestSQLiteUnknownColumnAndEmptySheets(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Name = "EmptySheet"

	// Completely empty sheet should not raise missing-table error.
	res, err := RunSheetSQL(wb, "SELECT * FROM EmptySheet")
	if err != nil {
		t.Fatalf("empty sheet SELECT error: %v", err)
	}
	if len(res.Rows) != 0 {
		t.Fatalf("expected 0 rows from empty sheet, got %d", len(res.Rows))
	}

	// Header-only sheet with duplicate and blank headers.
	headersOnly, err := wb.AddSheet("HeadersOnly")
	if err != nil {
		t.Fatalf("AddSheet HeadersOnly: %v", err)
	}
	seedSQLTestSheetRows(headersOnly, [][]any{
		{"Name", "", "name"},
	})
	res, err = RunSheetSQL(wb, "SELECT Name, Col2, name_2 FROM HeadersOnly")
	if err != nil {
		t.Fatalf("header-only SELECT error: %v", err)
	}
	if len(res.Rows) != 0 || len(res.Columns) != 3 {
		t.Fatalf("unexpected header-only result: %+v", res)
	}

	// Unknown column must return wrapped lowercase sql: error.
	if _, err := RunSheetSQL(wb, "SELECT nonexistent FROM HeadersOnly"); err == nil || !strings.HasPrefix(err.Error(), "sql: ") {
		t.Fatalf("expected sql: error for unknown column, got %v", err)
	}
}

func TestSQLiteBigDataTableQuery(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Name = "BigSales"
	sh.BigData = &workbook.BigDataTable{
		Format:   "parquet",
		RowCount: 5,
		Columns: []workbook.BigDataColumn{
			{Name: "Region", Kind: "string", Strs: []string{"North", "South", "North", "West", "South"}},
			{Name: "Revenue", Kind: "number", Nums: []float64{100, 250, 300, 50, 150}, Nulls: []bool{false, false, false, true, false}},
			{Name: "Active", Kind: "bool", Bools: []bool{true, true, false, true, true}},
		},
		// Simulate an active filter hiding row index 2 ("North", 300, false)
		FilteredRows: []int64{0, 1, 3, 4},
	}

	res, err := RunSheetSQL(wb, `
		SELECT Region, SUM(Revenue) AS Total, COUNT(*) AS Cnt
		FROM BigSales
		WHERE Active = 1
		GROUP BY Region
		ORDER BY Total DESC, Region ASC
	`)
	if err != nil {
		t.Fatalf("BigData SQL error: %v", err)
	}
	if len(res.Rows) != 3 {
		t.Fatalf("expected 3 groups (South=400, North=100, West=NULL), got %+v", res.Rows)
	}
	if res.Rows[0][0] != value.String("South") || res.Rows[0][1] != value.Number(400) || res.Rows[0][2] != value.Number(2) {
		t.Fatalf("unexpected top BigData row: %+v", res.Rows[0])
	}
	if res.Rows[1][0] != value.String("North") || res.Rows[1][1] != value.Number(100) {
		t.Fatalf("unexpected North BigData row (filtered row 2 must be excluded): %+v", res.Rows[1])
	}
	if res.Rows[2][0] != value.String("West") || !res.Rows[2][1].IsEmpty() {
		t.Fatalf("expected West NULL sum to be Empty, got %+v", res.Rows[2])
	}
}

func TestSQLiteSafetyRejection(t *testing.T) {
	wb := makeOrdersCustomersWorkbook(t)

	badQueries := []string{
		"",
		"   -- only comment",
		"DELETE FROM Orders",
		"DROP TABLE Orders",
		"PRAGMA table_info(Orders)",
		"INSERT INTO Orders VALUES (9, 10, 'X', 1, '')",
		"UPDATE Orders SET amount = 0",
		"ALTER TABLE Orders ADD COLUMN x",
		"CREATE TABLE Evil (a INT)",
		"ATTACH DATABASE ':memory:' AS aux",
		"DETACH DATABASE main",
		"VACUUM",
		"REPLACE INTO Orders VALUES (1, 10, 'X', 1, '')",
		"SELECT * FROM Orders; DROP TABLE Orders",
		"WITH cte AS (SELECT 1) DELETE FROM Orders",
	}
	for _, q := range badQueries {
		if _, err := RunSheetSQL(wb, q); err == nil {
			t.Fatalf("expected error for unsafe query %q", q)
		} else if !strings.HasPrefix(err.Error(), "sql: ") {
			t.Fatalf("expected sql: prefix error for %q, got %v", q, err)
		}
	}

	// Keyword inside string literal MUST be allowed.
	res, err := RunSheetSQL(wb, "SELECT order_id FROM Orders WHERE note = 'DELETE later'")
	if err != nil || len(res.Rows) != 1 || res.Rows[0][0] != value.Number(4) {
		t.Fatalf("keyword inside string literal failed: (%+v, %v)", res.Rows, err)
	}
}
