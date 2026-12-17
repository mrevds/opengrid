package analysis

import (
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func seedSheetRows(sh *workbook.Sheet, startRow, startCol int32, rows [][]value.Value) {
	for r, row := range rows {
		for c, v := range row {
			sh.Grid.SetValue(coord.CellRef{Row: startRow + int32(r), Col: startCol + int32(c)}, v)
		}
	}
}

func TestRunPowerQueryChainedPipeline(t *testing.T) {
	wb := workbook.New()
	sales := wb.ActiveSheet()
	sales.Name = "Sales"
	seedSheetRows(sales, 0, 0, [][]value.Value{
		{value.String("OrderID"), value.String("RegionID"), value.String("Price"), value.String("Qty"), value.String("Discount")},
		{value.Number(1), value.String("R1"), value.Number(100), value.Number(2), value.Number(20)},
		{value.Number(2), value.String("R2"), value.Number(50), value.Number(1), value.Number(0)},
		{value.Number(3), value.String("R1"), value.Number(80), value.Number(3), value.Number(40)},
		{value.Number(4), value.String("R3"), value.Number(120), value.Number(2), value.Number(10)},
		{value.Number(5), value.String("R2"), value.Number(10), value.Number(0), value.Number(0)}, // filtered out by Qty > 0
	})
	sales.Tables = append(sales.Tables, workbook.TableSpec{
		Name:         "SalesTable",
		Range:        coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 5, Col: 4}},
		HasHeaderRow: true,
	})

	regions, err := wb.AddSheet("Regions")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	seedSheetRows(regions, 0, 0, [][]value.Value{
		{value.String("ID"), value.String("RegionName")},
		{value.String("R1"), value.String("North")},
		{value.String("R2"), value.String("South")},
		{value.String("R3"), value.String("West")},
	})

	q := workbook.PowerQuery{
		ID:          "q1",
		Name:        "Net Revenue by Region",
		SourceTable: "salestable", // case-insensitive table lookup
		Steps: []workbook.QueryStep{
			{Kind: "filter", Column: "Qty", Operator: ">", Value: "0"},
			{Kind: "computed_col", NewCol: "NetRevenue", Expr: "Price * Qty - Discount"},
			{Kind: "join", RightSheet: "Regions", LeftKey: "RegionID", RightKey: "ID", JoinType: "inner"},
			{Kind: "group", GroupCol: "RegionName", AggCol: "NetRevenue", AggFunc: "SUM", NewCol: "TotalRevenue"},
			{Kind: "sort", Column: "TotalRevenue", Desc: true},
			{Kind: "column_types", Column: "TotalRevenue", Value: "text"},
		},
	}

	res, err := RunPowerQuery(wb, q)
	if err != nil {
		t.Fatalf("RunPowerQuery error: %v", err)
	}
	if len(res.Columns) != 2 || res.Columns[0] != "RegionName" || res.Columns[1] != "TotalRevenue" {
		t.Fatalf("unexpected columns: %+v", res.Columns)
	}
	if len(res.Rows) != 3 {
		t.Fatalf("expected 3 grouped rows, got %d: %+v", len(res.Rows), res.Rows)
	}
	// R1: (100*2-20) + (80*3-40) = 180 + 200 = 380
	// R3: (120*2-10) = 230
	// R2: (50*1-0) = 50
	want := []struct {
		region string
		total  string
	}{
		{"North", "380"},
		{"West", "230"},
		{"South", "50"},
	}
	for i, w := range want {
		if res.Rows[i][0].Str != w.region {
			t.Errorf("row %d region = %q, want %q", i, res.Rows[i][0].Str, w.region)
		}
		if res.Rows[i][1].Kind != value.KindString || res.Rows[i][1].Str != w.total {
			t.Errorf("row %d total = %+v, want string %q", i, res.Rows[i][1], w.total)
		}
	}
}

func TestRunPowerQuerySourceRangeAndFilterOperators(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Name = "Data"
	seedSheetRows(sh, 1, 1, [][]value.Value{
		{value.String("Name"), value.String("Score"), value.String("Note")},
		{value.String("Alpha"), value.Number(10), value.String("ok")},
		{value.String("Beta"), value.Number(25), value.Empty()},
		{value.String("Gamma"), value.Number(25), value.String("vip client")},
		{value.String("Delta"), value.Number(5), value.String("VIP")},
	})

	cases := []struct {
		name string
		step workbook.QueryStep
		want int
	}{
		{"eq", workbook.QueryStep{Kind: "filter", Column: "Score", Operator: "=", Value: "25"}, 2},
		{"neq", workbook.QueryStep{Kind: "filter", Column: "Score", Operator: "!=", Value: "25"}, 2},
		{"gte", workbook.QueryStep{Kind: "filter", Column: "Score", Operator: ">=", Value: "10"}, 3},
		{"lt", workbook.QueryStep{Kind: "filter", Column: "Score", Operator: "<", Value: "10"}, 1},
		{"lte", workbook.QueryStep{Kind: "filter", Column: "Score", Operator: "<=", Value: "10"}, 2},
		{"contains", workbook.QueryStep{Kind: "filter", Column: "Note", Operator: "contains", Value: "vip"}, 2},
		{"not_contains", workbook.QueryStep{Kind: "filter", Column: "Note", Operator: "not_contains", Value: "vip"}, 2},
		{"is_empty", workbook.QueryStep{Kind: "filter", Column: "Note", Operator: "is_empty"}, 1},
		{"not_empty", workbook.QueryStep{Kind: "filter", Column: "Note", Operator: "not_empty"}, 3},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := RunPowerQuery(wb, workbook.PowerQuery{
				SourceSheet: sh.ID,
				SourceRange: "B2:D6",
				Steps:       []workbook.QueryStep{tc.step},
			})
			if err != nil {
				t.Fatalf("RunPowerQuery(%s): %v", tc.name, err)
			}
			if len(res.Rows) != tc.want {
				t.Fatalf("got %d rows, want %d: %+v", len(res.Rows), tc.want, res.Rows)
			}
		})
	}
}

func TestRunPowerQuerySelectSortDedupUnpivot(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	seedSheetRows(sh, 0, 0, [][]value.Value{
		{value.String("City"), value.String("Tier"), value.String("Jan"), value.String("Feb")},
		{value.String("Almaty"), value.String("A"), value.Number(10), value.Number(20)},
		{value.String("Astana"), value.String("B"), value.Number(2), value.Number(5)},
		{value.String("Almaty"), value.String("A"), value.Number(10), value.Number(20)},
	})

	// Dedup all columns -> 2 rows, then select_cols, then sort numeric-aware on Jan.
	res, err := RunPowerQuery(wb, workbook.PowerQuery{
		SourceSheet: sh.Name,
		Steps: []workbook.QueryStep{
			{Kind: "dedup"},
			{Kind: "select_cols", Columns: []string{"Jan", "City"}},
			{Kind: "sort", Column: "Jan"},
		},
	})
	if err != nil {
		t.Fatalf("RunPowerQuery: %v", err)
	}
	if len(res.Rows) != 2 {
		t.Fatalf("expected 2 deduped rows, got %d", len(res.Rows))
	}
	if len(res.Columns) != 2 || res.Columns[0] != "Jan" || res.Columns[1] != "City" {
		t.Fatalf("unexpected columns: %+v", res.Columns)
	}
	// Numeric sort: 2 (Astana) < 10 (Almaty)
	if res.Rows[0][0].Num != 2 || res.Rows[1][0].Num != 10 {
		t.Fatalf("expected numeric sort [2, 10], got [%v, %v]", res.Rows[0][0].Num, res.Rows[1][0].Num)
	}

	// Dedup by Tier + Unpivot with IDCols=2.
	unpiv, err := RunPowerQuery(wb, workbook.PowerQuery{
		SourceSheet: sh.Name,
		Steps: []workbook.QueryStep{
			{Kind: "dedup", Columns: []string{"City", "Tier"}},
			{Kind: "unpivot", IDCols: 2},
		},
	})
	if err != nil {
		t.Fatalf("RunPowerQuery unpivot: %v", err)
	}
	if len(unpiv.Columns) != 4 || unpiv.Columns[2] != "Attribute" || unpiv.Columns[3] != "Value" {
		t.Fatalf("unexpected unpivot columns: %+v", unpiv.Columns)
	}
	if len(unpiv.Rows) != 4 {
		t.Fatalf("expected 4 unpivoted rows, got %d", len(unpiv.Rows))
	}
	if unpiv.Rows[1][0].Str != "Almaty" || unpiv.Rows[1][2].Str != "Feb" || unpiv.Rows[1][3].Num != 20 {
		t.Fatalf("unexpected unpivot row 1: %+v", unpiv.Rows[1])
	}
}

func TestRunPowerQueryLeftJoinGroupAggsAndTypes(t *testing.T) {
	wb := workbook.New()
	orders := wb.ActiveSheet()
	orders.Name = "Orders"
	seedSheetRows(orders, 0, 0, [][]value.Value{
		{value.String("Cat"), value.String("Sub"), value.String("ClientID"), value.String("Unit Price"), value.String("Qty"), value.String("When"), value.String("Active")},
		{value.String("Hardware"), value.String("CPU"), value.String("C1"), value.String("100"), value.Number(2), value.String("2026-01-15"), value.String("true")},
		{value.String("Hardware"), value.String("CPU"), value.String("C2"), value.String("50"), value.Number(4), value.String("2026-02-01"), value.String("false")},
		{value.String("Hardware"), value.String("GPU"), value.String("C9"), value.String("200"), value.Number(1), value.String("bad-date"), value.Empty()},
	})

	clients, err := wb.AddSheet("Clients")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	seedSheetRows(clients, 0, 0, [][]value.Value{
		{value.String("ID"), value.String("Cat")}, // collides with Orders.Cat
		{value.String("C1"), value.String("Enterprise")},
		{value.String("C2"), value.String("SMB")},
	})

	// Test column_types, multi-word computed_col, and left join with colliding header.
	res, err := RunPowerQuery(wb, workbook.PowerQuery{
		SourceSheet: "Orders",
		Steps: []workbook.QueryStep{
			{Kind: "column_types", Column: "Unit Price", Value: "number"},
			{Kind: "column_types", Column: "When", Value: "date"},
			{Kind: "column_types", Column: "Active", Value: "bool"},
			{Kind: "computed_col", NewCol: "LineTotal", Expr: "Unit Price * Qty"},
			{Kind: "join", RightSheet: clients.ID, LeftKey: "ClientID", RightKey: "ID", JoinType: "left"},
		},
	})
	if err != nil {
		t.Fatalf("RunPowerQuery: %v", err)
	}
	if len(res.Rows) != 3 {
		t.Fatalf("expected 3 left-joined rows, got %d", len(res.Rows))
	}
	if res.Columns[len(res.Columns)-1] != "Clients.Cat" {
		t.Fatalf("expected colliding join column Clients.Cat, got %+v", res.Columns)
	}
	if res.Rows[0][3].Kind != value.KindNumber || res.Rows[0][3].Num != 100 {
		t.Fatalf("expected coerced number 100, got %+v", res.Rows[0][3])
	}
	if res.Rows[0][5].Kind != value.KindNumber || res.Rows[0][5].Num <= 40000 {
		t.Fatalf("expected Excel serial date, got %+v", res.Rows[0][5])
	}
	if res.Rows[0][6].Kind != value.KindBool || !res.Rows[0][6].Bool {
		t.Fatalf("expected bool true, got %+v", res.Rows[0][6])
	}
	if res.Rows[2][5].Kind != value.KindError || res.Rows[2][5].Err != value.ErrValue {
		t.Fatalf("expected #VALUE! for invalid date coercion, got %+v", res.Rows[2][5])
	}
	if !res.Rows[2][6].IsEmpty() {
		t.Fatalf("expected empty preserved for empty cell coercion, got %+v", res.Rows[2][6])
	}
	if res.Rows[0][7].Num != 200 || !res.Rows[2][8].IsEmpty() {
		t.Fatalf("unexpected LineTotal or unmatched left-join value: %+v", res.Rows)
	}

	// Test group multi-column and all AggFuncs.
	for _, tc := range []struct {
		agg  string
		want float64
	}{
		{"SUM", 6},
		{"COUNT", 2},
		{"AVERAGE", 3},
		{"MIN", 2},
		{"MAX", 4},
	} {
		gr, err := RunPowerQuery(wb, workbook.PowerQuery{
			SourceSheet: "Orders",
			Steps: []workbook.QueryStep{
				{Kind: "group", Columns: []string{"Cat", "Sub"}, AggCol: "Qty", AggFunc: tc.agg},
			},
		})
		if err != nil {
			t.Fatalf("group %s: %v", tc.agg, err)
		}
		if len(gr.Rows) != 2 || gr.Rows[0][2].Num != tc.want {
			t.Fatalf("group %s got %+v, want first group = %v", tc.agg, gr.Rows, tc.want)
		}
	}
}

func TestRunPowerQueryErrors(t *testing.T) {
	if _, err := RunPowerQuery(nil, workbook.PowerQuery{}); err == nil {
		t.Fatal("expected error for nil workbook")
	}

	wb := workbook.New()
	sh := wb.ActiveSheet()
	seedSheetRows(sh, 0, 0, [][]value.Value{
		{value.String("A"), value.String("B")},
		{value.Number(1), value.Number(2)},
	})

	badQueries := []workbook.PowerQuery{
		{SourceTable: "NoSuchTable"},
		{SourceSheet: "NoSuchSheet"},
		{SourceSheet: sh.Name, SourceRange: "INVALID"},
		{SourceSheet: sh.Name, Steps: []workbook.QueryStep{{Kind: "filter", Column: "Missing", Operator: "=", Value: "1"}}},
		{SourceSheet: sh.Name, Steps: []workbook.QueryStep{{Kind: "filter", Column: "A", Operator: "~=", Value: "1"}}},
		{SourceSheet: sh.Name, Steps: []workbook.QueryStep{{Kind: "computed_col", NewCol: "C", Expr: "Missing + 1"}}},
		{SourceSheet: sh.Name, Steps: []workbook.QueryStep{{Kind: "unknown_step"}}},
	}
	for i, q := range badQueries {
		if _, err := RunPowerQuery(wb, q); err == nil {
			t.Errorf("case %d: expected error, got nil", i)
		}
	}
}
