package analysis

import (
	"math"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func seedPivotV3Sheet(t *testing.T) (*workbook.Workbook, *workbook.Sheet) {
	t.Helper()
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Name = "SalesData"
	raw := [][]any{
		{"Region", "Category", "Product", "Channel", "Month", "Revenue", "Cost"},
		{"East", "Tech", "Laptop", "Online", "Jan", 500.0, 300.0},
		{"East", "Tech", "Phone", "Online", "Feb", 300.0, 200.0},
		{"East", "Office", "Desk", "Retail", "Jan", 200.0, 150.0},
		{"West", "Tech", "Laptop", "Online", "Jan", 800.0, 400.0},
		{"West", "Tech", "Laptop", "Retail", "Feb", 400.0, 250.0},
		{"West", "Office", "Chair", "Retail", "Jan", 100.0, 60.0},
	}
	for r, row := range raw {
		for c, cell := range row {
			ref := coord.CellRef{Row: int32(r), Col: int32(c)}
			switch v := cell.(type) {
			case string:
				sh.Grid.SetValue(ref, value.String(v))
			case float64:
				sh.Grid.SetValue(ref, value.Number(v))
			}
		}
	}
	sh.Tables = append(sh.Tables, workbook.TableSpec{
		Name:         "SalesTable",
		Range:        coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 6, Col: 6}},
		HasHeaderRow: true,
	})
	return wb, sh
}

func TestBuildPivotV3SourceTable3Row2ColMultiValueAndCalc(t *testing.T) {
	wb, _ := seedPivotV3Sheet(t)
	// Add a second sheet to prove SourceTable overrides SourceSheetID/SourceRange.
	otherSh, err := wb.AddSheet("PivotOut")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}

	res, err := BuildPivot(wb, PivotSpec{
		SourceSheetID: otherSh.ID, // intentionally wrong sheet; SourceTable overrides
		SourceTable:   "salestable",
		RowFieldCols:  []int32{0, 1, 2}, // Region, Category, Product
		ColFieldCols:  []int32{3, 4},    // Channel / Month
		ValueFields: []workbook.PivotValueField{
			{Col: 5, Agg: "SUM", Label: "Rev"},
			{Col: 6, Agg: "SUM", Label: "Cost"},
		},
		CalcFields: []workbook.PivotCalcField{
			{Name: "Profit", Formula: "Revenue - Cost"},
			{Name: "Margin", Formula: "Profit / Revenue"},
		},
	})
	if err != nil {
		t.Fatalf("BuildPivot v3: %v", err)
	}

	// Row headers: Region, Category, Product.
	if len(res.Headers) < 5 || res.Headers[0] != "Region" || res.Headers[1] != "Category" || res.Headers[2] != "Product" {
		t.Fatalf("unexpected row headers: %+v", res.Headers)
	}
	// Combined col keys: Online / Feb, Online / Jan, Retail / Feb, Retail / Jan
	// 3 row headers + 4 col keys * 4 measures + 4 Grand Total measures = 23 headers.
	if len(res.Headers) != 23 {
		t.Fatalf("expected 23 headers, got %d: %+v", len(res.Headers), res.Headers)
	}
	if res.Headers[3] != "Online / Feb - Rev" || res.Headers[5] != "Online / Feb - Profit" || res.Headers[6] != "Online / Feb - Margin" {
		t.Fatalf("unexpected col headers: %+v", res.Headers[:8])
	}
	if res.Headers[19] != "Grand Total - Rev" || res.Headers[21] != "Grand Total - Profit" || res.Headers[22] != "Grand Total - Margin" {
		t.Fatalf("unexpected grand total headers: %+v", res.Headers[19:])
	}

	// Verify row structure (sorted alphabetically: East -> Office -> Desk, Tech -> Laptop, Phone; West -> ...).
	// Row 0: East, Office, Desk -> Grand Total Rev=200, Cost=150, Profit=50, Margin=0.25
	if res.Rows[0][0].Str != "East" || res.Rows[0][1].Str != "Office" || res.Rows[0][2].Str != "Desk" {
		t.Fatalf("unexpected row 0 labels: %+v", res.Rows[0][:3])
	}
	if res.Rows[0][19] != value.Number(200) || res.Rows[0][21] != value.Number(50) || math.Abs(res.Rows[0][22].Num-0.25) > 1e-9 {
		t.Fatalf("unexpected row 0 totals: %+v", res.Rows[0][19:])
	}
	// Row 1: Office subtotal under East: ["", "Office Total", ""]
	if !res.Rows[1][0].IsEmpty() || res.Rows[1][1].Str != "Office Total" || !res.Rows[1][2].IsEmpty() {
		t.Fatalf("expected Office Total at row 1, got %+v", res.Rows[1][:3])
	}
	// Row 2: East, Tech, Laptop -> ["", "Tech", "Laptop"]
	if !res.Rows[2][0].IsEmpty() || res.Rows[2][1].Str != "Tech" || res.Rows[2][2].Str != "Laptop" {
		t.Fatalf("unexpected row 2 labels: %+v", res.Rows[2][:3])
	}
	// Row 4: Tech Total under East: Rev=800, Cost=500, Profit=300, Margin=300/800=0.375
	if res.Rows[4][1].Str != "Tech Total" || res.Rows[4][21] != value.Number(300) || math.Abs(res.Rows[4][22].Num-0.375) > 1e-9 {
		t.Fatalf("unexpected Tech Total row 4: %+v", res.Rows[4])
	}
	// Row 5: East Total: Rev=1000, Cost=650, Profit=350, Margin=0.35
	if res.Rows[5][0].Str != "East Total" || res.Rows[5][19] != value.Number(1000) || res.Rows[5][21] != value.Number(350) || math.Abs(res.Rows[5][22].Num-0.35) > 1e-9 {
		t.Fatalf("unexpected East Total row 5: %+v", res.Rows[5])
	}

	// Last row: Grand Total -> Rev=2300, Cost=1360, Profit=940, Margin=940/2300
	gt := res.Rows[len(res.Rows)-1]
	if gt[0].Str != "Grand Total" || gt[19] != value.Number(2300) || gt[20] != value.Number(1360) || gt[21] != value.Number(940) {
		t.Fatalf("unexpected Grand Total: %+v", gt)
	}
	if math.Abs(gt[22].Num-(940.0/2300.0)) > 1e-9 {
		t.Fatalf("unexpected Grand Total margin: %+v", gt[22])
	}
}

func TestBuildPivotV3FlatMultiValueCalcDiv0AndSort(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	raw := [][]any{
		{"Region", "Revenue", "Cost"},
		{"Alpha", 100.0, 40.0},
		{"Beta", 500.0, 200.0},
		{"Gamma", 0.0, 10.0},
	}
	for r, row := range raw {
		for c, cell := range row {
			ref := coord.CellRef{Row: int32(r), Col: int32(c)}
			switch v := cell.(type) {
			case string:
				sh.Grid.SetValue(ref, value.String(v))
			case float64:
				sh.Grid.SetValue(ref, value.Number(v))
			}
		}
	}

	res, err := BuildPivot(wb, PivotSpec{
		SourceSheetID: sh.ID,
		SourceRange:   coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 3, Col: 2}},
		RowFieldCols:  []int32{0},
		ColFieldCol:   -1,
		ValueFields: []workbook.PivotValueField{
			{Col: 1, Agg: "SUM", Label: "Rev"},
			{Col: 1, Agg: "COUNT", Label: "Deals"},
		},
		CalcFields: []workbook.PivotCalcField{
			{Name: "Profit", Formula: "Revenue - Cost"},
			{Name: "Margin", Formula: "Profit / Revenue"},
		},
		SortByCol: 2, // 1-based output col 2 = Rev
		SortDesc:  true,
	})
	if err != nil {
		t.Fatalf("BuildPivot sort: %v", err)
	}
	// Headers: Region, Rev, Deals, Profit, Margin
	if len(res.Headers) != 5 || res.Headers[1] != "Rev" || res.Headers[4] != "Margin" {
		t.Fatalf("unexpected headers: %+v", res.Headers)
	}
	// Sorted descending by Rev: Beta (500), Alpha (100), Gamma (0), Grand Total (600)
	if res.Rows[0][0].Str != "Beta" || res.Rows[1][0].Str != "Alpha" || res.Rows[2][0].Str != "Gamma" || res.Rows[3][0].Str != "Grand Total" {
		t.Fatalf("unexpected sort order: %+v", res.Rows)
	}
	// Gamma has Revenue=0 -> Margin should be #DIV/0!
	if res.Rows[2][4] != value.Error(value.ErrDiv0) {
		t.Fatalf("expected #DIV/0! for Gamma margin, got %+v", res.Rows[2][4])
	}
}

func TestBuildPivotV3MultiLevelSortDesc(t *testing.T) {
	wb, _ := seedPivotV3Sheet(t)
	// East total revenue = 1000; West total revenue = 1300.
	// With SortByCol=3 (Revenue, 1-based output col 3 after Region, Category) and SortDesc=true, West must come before East.
	res, err := BuildPivot(wb, PivotSpec{
		SourceTable:  "SalesTable",
		RowFieldCols: []int32{0, 1},
		ColFieldCol:  -1,
		ValueFields: []workbook.PivotValueField{
			{Col: 5, Agg: "SUM", Label: "Revenue"},
		},
		SortByCol: 3,
		SortDesc:  true,
	})
	if err != nil {
		t.Fatalf("BuildPivot multi-level sort: %v", err)
	}
	if res.Rows[0][0].Str != "West" {
		t.Fatalf("expected West group first when sorting descending by Revenue, got %+v", res.Rows)
	}
	if res.Rows[2][0].Str != "West Total" || res.Rows[2][2] != value.Number(1300) {
		t.Fatalf("expected West Total = 1300 at row 2, got %+v", res.Rows[2])
	}
	if res.Rows[3][0].Str != "East" {
		t.Fatalf("expected East group second, got %+v", res.Rows[3])
	}
}

func TestBuildPivotDrillDown(t *testing.T) {
	wb, _ := seedPivotV3Sheet(t)
	spec := PivotSpec{
		SourceTable:  "SalesTable",
		RowFieldCols: []int32{0, 1}, // Region, Category
		ColFieldCols: []int32{3},    // Channel (Online, Retail)
		ValueFields: []workbook.PivotValueField{
			{Col: 5, Agg: "SUM", Label: "Revenue"},
		},
	}

	res, err := BuildPivot(wb, spec)
	if err != nil {
		t.Fatalf("BuildPivot: %v", err)
	}
	// Headers: [Region, Category, Online, Retail, Grand Total]
	// Rows:
	// 0 (pivotRow 1): East, Office, (empty), 200, 200
	// 1 (pivotRow 2): "",   Tech,   800,     (empty), 800
	// 2 (pivotRow 3): East Total, "", 800, 200, 1000
	// 3 (pivotRow 4): West, Office, (empty), 100, 100
	// 4 (pivotRow 5): "",   Tech,   800,     400, 1200
	// 5 (pivotRow 6): West Total, "", 800, 500, 1300
	// 6 (pivotRow 7): Grand Total, "", 1600, 700, 2300
	if len(res.Rows) != 7 {
		t.Fatalf("expected 7 rows, got %d: %+v", len(res.Rows), res.Rows)
	}

	// 1. Header row -> ok=false
	if _, _, ok := BuildPivotDrillDown(wb, spec, 0, 2); ok {
		t.Fatal("expected ok=false on header row 0")
	}

	// 2. Detail cell (West, Tech) x Online -> pivotRow=5, pivotCol=2 -> 1 row (West Tech Laptop Online 800)
	hdrs, rows, ok := BuildPivotDrillDown(wb, spec, 5, 2)
	if !ok || len(hdrs) != 7 || len(rows) != 1 {
		t.Fatalf("drill-down (West, Tech, Online) = (%d hdrs, %d rows, %v), want 1 row", len(hdrs), len(rows), ok)
	}
	if rows[0][0].Str != "West" || rows[0][2].Str != "Laptop" || rows[0][3].Str != "Online" || rows[0][5] != value.Number(800) {
		t.Fatalf("unexpected drill-down row: %+v", rows[0])
	}

	// 3. Detail row Grand Total cell (West, Tech) x Grand Total -> pivotRow=5, pivotCol=4 -> 2 rows (Online 800 + Retail 400)
	_, rows, ok = BuildPivotDrillDown(wb, spec, 5, 4)
	if !ok || len(rows) != 2 {
		t.Fatalf("drill-down (West, Tech, Grand Total) = (%d rows, %v), want 2 rows", len(rows), ok)
	}

	// 4. Subtotal row x Online (East Total, Online) -> pivotRow=3, pivotCol=2 -> 2 East Online rows
	_, rows, ok = BuildPivotDrillDown(wb, spec, 3, 2)
	if !ok || len(rows) != 2 {
		t.Fatalf("drill-down (East Total, Online) = (%d rows, %v), want 2 rows", len(rows), ok)
	}

	// 5. Grand Total row x Retail -> pivotRow=7, pivotCol=3 -> 3 Retail rows
	_, rows, ok = BuildPivotDrillDown(wb, spec, 7, 3)
	if !ok || len(rows) != 3 {
		t.Fatalf("drill-down (Grand Total, Retail) = (%d rows, %v), want 3 rows", len(rows), ok)
	}

	// 6. Grand Total row x Grand Total col -> pivotRow=7, pivotCol=4 -> all 6 source rows
	_, rows, ok = BuildPivotDrillDown(wb, spec, 7, 4)
	if !ok || len(rows) != 6 {
		t.Fatalf("drill-down (Grand Total, Grand Total) = (%d rows, %v), want 6 rows", len(rows), ok)
	}
}
