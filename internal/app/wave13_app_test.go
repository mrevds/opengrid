package app

import (
	"bytes"
	"encoding/base64"
	"math"
	"strings"
	"testing"

	"github.com/parquet-go/parquet-go"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func seedWave13SalesSheet(t *testing.T, a *App, sid string) {
	t.Helper()
	rows := [][]string{
		{"Region", "Category", "Channel", "Revenue", "Cost"},
		{"East", "Tech", "Online", "500", "300"},
		{"East", "Office", "Retail", "200", "150"},
		{"West", "Tech", "Online", "800", "400"},
		{"West", "Tech", "Retail", "400", "250"},
	}
	for r, row := range rows {
		for c, v := range row {
			if _, err := a.SetCellInput(sid, int32(r), int32(c), v); err != nil {
				t.Fatalf("SetCellInput(%d,%d): %v", r, c, err)
			}
		}
	}
	if _, err := a.CreateTable(sid, "SalesTable", 0, 0, 4, 4, false); err != nil {
		t.Fatalf("CreateTable: %v", err)
	}
}

func TestWave13_PivotV3_RefreshAndDrillDown(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	srcID := a.GetWorkbookMeta().ActiveSheetID
	seedWave13SalesSheet(t, a, srcID)

	resp, err := a.CreatePivot(dto.PivotRequest{
		SourceSheetID:  srcID,
		SourceTable:    "SalesTable",
		RowFieldCol:    0,
		SubRowFieldCol: -1,
		ColFieldCol:    -1,
		ValueFieldCol:  3,
		FilterFieldCol: -1,
		RowFieldCols:   []int32{0, 1}, // Region, Category
		ColFieldCols:   []int32{2},    // Channel
		ValueFields: []workbook.PivotValueField{
			{Col: 3, Agg: "SUM", Label: "Rev"},
		},
		CalcFields: []workbook.PivotCalcField{
			{Name: "Profit", Formula: "Revenue - Cost"},
		},
		SortByCol: 1,
		SortDesc:  true, // West before East
	})
	if err != nil {
		t.Fatalf("CreatePivot v3: %v", err)
	}
	pivotID := resp.Meta.ActiveSheetID
	pSh, err := a.wb.SheetByID(pivotID)
	if err != nil || pSh.Pivot == nil {
		t.Fatalf("expected pivot sheet, err=%v", err)
	}
	if pSh.Pivot.SourceTable != "SalesTable" || len(pSh.Pivot.RowFieldCols) != 2 || len(pSh.Pivot.CalcFields) != 1 || !pSh.Pivot.SortDesc {
		t.Fatalf("PivotMeta did not persist v3 fields: %+v", pSh.Pivot)
	}

	// Row 0 headers: Region, Category, Online - Rev, Online - Profit, Retail - Rev, Retail - Profit, Grand Total - Rev, Grand Total - Profit
	if pSh.ValueAt(coord.CellRef{Row: 0, Col: 0}).Str != "Region" || pSh.ValueAt(coord.CellRef{Row: 0, Col: 1}).Str != "Category" {
		t.Fatalf("unexpected pivot headers: %q %q", pSh.ValueAt(coord.CellRef{Row: 0, Col: 0}).Str, pSh.ValueAt(coord.CellRef{Row: 0, Col: 1}).Str)
	}
	// Because SortDesc=true on col 1 (Region), West comes first:
	// Row 1: West | Tech | 800 | 400 | 400 | 150 | 1200 | 550
	if pSh.ValueAt(coord.CellRef{Row: 1, Col: 0}).Str != "West" {
		t.Fatalf("expected West first with SortDesc=true, got %q", pSh.ValueAt(coord.CellRef{Row: 1, Col: 0}).Str)
	}
	if got := pSh.ValueAt(coord.CellRef{Row: 1, Col: 7}).Num; got != 550 {
		t.Fatalf("West Tech Grand Total Profit = %v, want 550", got)
	}

	// Update source Revenue for West Tech Online from 800 -> 1000 and RefreshPivot.
	if _, err := a.SetCellInput(srcID, 3, 3, "1000"); err != nil {
		t.Fatalf("SetCellInput: %v", err)
	}
	if _, err := a.RefreshPivot(pivotID); err != nil {
		t.Fatalf("RefreshPivot: %v", err)
	}
	if got := pSh.ValueAt(coord.CellRef{Row: 1, Col: 7}).Num; got != 750 {
		t.Fatalf("refreshed West Tech Grand Total Profit = %v, want 750", got)
	}

	// DrillDown on West Tech x Online (row 1, col 2) -> 1 source row (West, Tech, Online, 1000, 400).
	ddResp, err := a.DrillDownPivot(pivotID, 1, 2)
	if err != nil {
		t.Fatalf("DrillDownPivot: %v", err)
	}
	ddID := ddResp.Meta.ActiveSheetID
	ddSh, err := a.wb.SheetByID(ddID)
	if err != nil {
		t.Fatalf("drill-down sheet missing: %v", err)
	}
	if !strings.HasPrefix(ddSh.Name, "DrillDown_") {
		t.Fatalf("drill-down sheet name = %q, want DrillDown_*", ddSh.Name)
	}
	hdrStyle := a.wb.Styles.Get(ddSh.Grid.GetRecord(coord.CellRef{Row: 0, Col: 0}).StyleID)
	if !hdrStyle.Font.Bold {
		t.Fatal("expected drill-down header row 0 to be bold")
	}
	if ddSh.ValueAt(coord.CellRef{Row: 1, Col: 0}).Str != "West" || ddSh.ValueAt(coord.CellRef{Row: 1, Col: 3}).Num != 1000 {
		t.Fatalf("unexpected drill-down row 1: %q %v", ddSh.ValueAt(coord.CellRef{Row: 1, Col: 0}).Str, ddSh.ValueAt(coord.CellRef{Row: 1, Col: 3}).Num)
	}

	// Undo removes the drill-down sheet; Redo restores it.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo DrillDown: %v", err)
	}
	if _, err := a.wb.SheetByID(ddID); err == nil {
		t.Fatal("expected drill-down sheet to be deleted after Undo")
	}
	if _, err := a.Redo(); err != nil {
		t.Fatalf("Redo DrillDown: %v", err)
	}
	if _, err := a.wb.SheetByID(ddID); err != nil {
		t.Fatal("expected drill-down sheet to be restored after Redo")
	}

	// Error cases: header row drill-down and non-pivot sheet drill-down.
	if _, err := a.DrillDownPivot(pivotID, 0, 2); err == nil {
		t.Fatal("expected error drilling down on header row")
	}
	if _, err := a.DrillDownPivot(srcID, 1, 1); err == nil {
		t.Fatal("expected error drilling down on non-pivot sheet")
	}
}

func TestWave13_PowerQueries_CRUD_Run_RefreshAll_AndUndo(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	srcID := a.GetWorkbookMeta().ActiveSheetID
	seedWave13SalesSheet(t, a, srcID)

	// 1. Save a query (ID auto-assigned) -> creates Query_HighRev when run.
	_, err := a.SavePowerQuery(workbook.PowerQuery{
		Name:        "HighRev",
		SourceTable: "SalesTable",
		Steps: []workbook.QueryStep{
			{Kind: "filter", Column: "Revenue", Operator: ">=", Value: "400"},
			{Kind: "computed_col", NewCol: "Profit", Expr: "Revenue - Cost"},
			{Kind: "sort", Column: "Profit", Desc: true},
		},
	})
	if err != nil {
		t.Fatalf("SavePowerQuery: %v", err)
	}
	queries := a.ListPowerQueries()
	if len(queries) != 1 || queries[0].ID == "" || queries[0].Name != "HighRev" {
		t.Fatalf("unexpected ListPowerQueries: %+v", queries)
	}
	q1ID := queries[0].ID

	// Undo SavePowerQuery removes it; Redo restores it.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo SavePowerQuery: %v", err)
	}
	if len(a.ListPowerQueries()) != 0 {
		t.Fatalf("expected 0 queries after Undo, got %d", len(a.ListPowerQueries()))
	}
	if _, err := a.Redo(); err != nil {
		t.Fatalf("Redo SavePowerQuery: %v", err)
	}
	if len(a.ListPowerQueries()) != 1 {
		t.Fatalf("expected 1 query after Redo")
	}

	// RunPowerQuery onto new sheet Query_HighRev.
	runResp, err := a.RunPowerQuery(q1ID)
	if err != nil {
		t.Fatalf("RunPowerQuery: %v", err)
	}
	qSh, err := a.wb.SheetByID(runResp.Meta.ActiveSheetID)
	if err != nil {
		t.Fatalf("Query sheet missing: %v", err)
	}
	if qSh.Name != "Query_HighRev" {
		t.Fatalf("query sheet name = %q, want Query_HighRev", qSh.Name)
	}
	if qSh.ValueAt(coord.CellRef{Row: 0, Col: 5}).Str != "Profit" {
		t.Fatalf("expected Profit header in col 5, got %q", qSh.ValueAt(coord.CellRef{Row: 0, Col: 5}).Str)
	}
	// Sorted desc by Profit: West Online (400), East Online (200), West Retail (150).
	if qSh.ValueAt(coord.CellRef{Row: 1, Col: 5}).Num != 400 || qSh.ValueAt(coord.CellRef{Row: 3, Col: 5}).Num != 150 {
		t.Fatalf("unexpected query profits: %v, %v", qSh.ValueAt(coord.CellRef{Row: 1, Col: 5}).Num, qSh.ValueAt(coord.CellRef{Row: 3, Col: 5}).Num)
	}
	// Undo RunPowerQuery removes the created query sheet.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo RunPowerQuery: %v", err)
	}
	if _, err := a.wb.SheetByName("Query_HighRev"); err == nil {
		t.Fatal("expected Query_HighRev to be deleted after Undo")
	}

	// 2. Save a second query targeting an existing sheet "Summary" with stale content.
	sumResp, err := a.AddSheet("Summary")
	if err != nil {
		t.Fatalf("AddSheet Summary: %v", err)
	}
	sumID := sumResp.Meta.ActiveSheetID
	if _, err := a.SetCellInput(sumID, 10, 10, "STALE"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SavePowerQuery(workbook.PowerQuery{
		ID:          "q-summary",
		Name:        "ByRegion",
		SourceTable: "SalesTable",
		TargetSheet: "Summary",
		Steps: []workbook.QueryStep{
			{Kind: "group", GroupCol: "Region", AggCol: "Revenue", AggFunc: "SUM", NewCol: "TotalRev"},
			{Kind: "sort", Column: "Region"},
		},
	}); err != nil {
		t.Fatalf("SavePowerQuery q-summary: %v", err)
	}

	// RefreshAllPowerQueries runs both queries in one Undo step.
	if _, err := a.RefreshAllPowerQueries(); err != nil {
		t.Fatalf("RefreshAllPowerQueries: %v", err)
	}
	sumSh, _ := a.wb.SheetByID(sumID)
	if sumSh.ValueAt(coord.CellRef{Row: 10, Col: 10}).Kind != value.KindEmpty {
		t.Fatal("expected stale cell K11 on Summary to be cleared on rewrite")
	}
	if sumSh.ValueAt(coord.CellRef{Row: 1, Col: 0}).Str != "East" || sumSh.ValueAt(coord.CellRef{Row: 1, Col: 1}).Num != 700 {
		t.Fatalf("unexpected Summary row 1: %q %v", sumSh.ValueAt(coord.CellRef{Row: 1, Col: 0}).Str, sumSh.ValueAt(coord.CellRef{Row: 1, Col: 1}).Num)
	}
	if _, err := a.wb.SheetByName("Query_HighRev"); err != nil {
		t.Fatal("expected Query_HighRev created by RefreshAllPowerQueries")
	}

	// Undo RefreshAllPowerQueries restores stale Summary cell and removes Query_HighRev.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo RefreshAllPowerQueries: %v", err)
	}
	if sumSh.ValueAt(coord.CellRef{Row: 10, Col: 10}).Str != "STALE" {
		t.Fatalf("expected STALE restored after Undo, got %q", sumSh.ValueAt(coord.CellRef{Row: 10, Col: 10}).Str)
	}
	if _, err := a.wb.SheetByName("Query_HighRev"); err == nil {
		t.Fatal("expected Query_HighRev removed after Undo")
	}

	// 3. DeletePowerQuery + Undo.
	if _, err := a.DeletePowerQuery("q-summary"); err != nil {
		t.Fatalf("DeletePowerQuery: %v", err)
	}
	if len(a.ListPowerQueries()) != 1 {
		t.Fatalf("expected 1 query after delete, got %d", len(a.ListPowerQueries()))
	}
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo DeletePowerQuery: %v", err)
	}
	if len(a.ListPowerQueries()) != 2 {
		t.Fatalf("expected 2 queries after Undo delete, got %d", len(a.ListPowerQueries()))
	}
}

func TestWave13_Dashboard_KPICards_LiveMath_PrintSetup_AndUndo(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	salesID := a.GetWorkbookMeta().ActiveSheetID
	salesSh, _ := a.wb.SheetByID(salesID)
	salesSh.Name = "Sales"

	// Sales!B1 = 1250, Sales!B2 = 1000 (prev), Sales!C1:C4 = [100, 200, 150, 300]
	for _, entry := range []struct {
		r, c int32
		raw  string
	}{
		{0, 1, "1250"},
		{1, 1, "1000"},
		{0, 2, "100"},
		{1, 2, "200"},
		{2, 2, "150"},
		{3, 2, "300"},
		{0, 3, "80"},
		{1, 3, "100"},
	} {
		if _, err := a.SetCellInput(salesID, entry.r, entry.c, entry.raw); err != nil {
			t.Fatal(err)
		}
	}

	dashResp, err := a.CreateDashboardSheet("Exec Dashboard")
	if err != nil {
		t.Fatalf("CreateDashboardSheet: %v", err)
	}
	dashID := dashResp.Meta.ActiveSheetID
	if !a.IsDashboardSheet(dashID) {
		t.Fatal("IsDashboardSheet = false, want true")
	}
	if a.IsDashboardSheet(salesID) {
		t.Fatal("IsDashboardSheet(Sales) = true, want false")
	}
	dashSh, _ := a.wb.SheetByID(dashID)
	if !dashSh.PageSetup.FitToPage || dashSh.PageSetup.FitWidth != 1 || dashSh.PageSetup.FitHeight != 1 || !dashSh.PageSetup.Landscape {
		t.Fatalf("unexpected dashboard PageSetup: %+v", dashSh.PageSetup)
	}
	if printHTML, err := a.ExportPrintHTML(dashID); err != nil || !strings.Contains(printHTML, "landscape") {
		t.Fatalf("ExportPrintHTML(dashboard) = (%d bytes, %v), expected landscape HTML", len(printHTML), err)
	}

	// Add two KPI cards: positive delta and negative delta.
	if _, err := a.AddKPICard(dashID, workbook.KPICardSpec{
		Title:          "Revenue",
		ValueRef:       "Sales!B1",
		PrevRef:        "Sales!B2",
		SparklineRange: "Sales!C1:C4",
		NumFmt:         "$#,##0",
		X:              20,
		Y:              20,
		Width:          260,
		Height:         130,
		Accent:         "#2563EB",
	}); err != nil {
		t.Fatalf("AddKPICard 1: %v", err)
	}
	if _, err := a.AddKPICard(dashID, workbook.KPICardSpec{
		ID:       "kpi-cost",
		Title:    "MarginIdx",
		ValueRef: "Sales!D1",
		PrevRef:  "Sales!D2",
		X:        300,
		Y:        20,
		Width:    240,
		Height:   120,
	}); err != nil {
		t.Fatalf("AddKPICard 2: %v", err)
	}

	cards := a.ListKPICards(dashID)
	if len(cards) != 2 {
		t.Fatalf("len(ListKPICards) = %d, want 2", len(cards))
	}
	if cards[0].DisplayValue != "$1,250" {
		t.Errorf("card[0].DisplayValue = %q, want $1,250", cards[0].DisplayValue)
	}
	if cards[0].DeltaText != "+25.0%" || !cards[0].DeltaPositive {
		t.Errorf("card[0] delta = (%q, %v), want (+25.0%%, true)", cards[0].DeltaText, cards[0].DeltaPositive)
	}
	wantSpark := []float64{100, 200, 150, 300}
	if len(cards[0].Sparkline) != len(wantSpark) {
		t.Fatalf("card[0].Sparkline = %v, want %v", cards[0].Sparkline, wantSpark)
	}
	for i := range wantSpark {
		if cards[0].Sparkline[i] != wantSpark[i] {
			t.Errorf("sparkline[%d] = %v, want %v", i, cards[0].Sparkline[i], wantSpark[i])
		}
	}
	if cards[1].DisplayValue != "80" || cards[1].DeltaText != "-20.0%" || cards[1].DeltaPositive {
		t.Errorf("card[1] = (%q, %q, %v), want (80, -20.0%%, false)", cards[1].DisplayValue, cards[1].DeltaText, cards[1].DeltaPositive)
	}

	// Live update of underlying cell reflects immediately in ListKPICards.
	if _, err := a.SetCellInput(salesID, 0, 1, "960"); err != nil {
		t.Fatal(err)
	}
	cards = a.ListKPICards(dashID)
	if cards[0].DisplayValue != "$960" || cards[0].DeltaText != "-4.0%" || cards[0].DeltaPositive {
		t.Errorf("updated card[0] = (%q, %q, %v), want ($960, -4.0%%, false)", cards[0].DisplayValue, cards[0].DeltaText, cards[0].DeltaPositive)
	}

	// UpdateKPICardGeometry + Undo.
	a.UpdateKPICardGeometry(dashID, cards[0].ID, 40, 50, 320, 160)
	moved := a.ListKPICards(dashID)[0]
	if moved.X != 40 || moved.Y != 50 || moved.Width != 320 || moved.Height != 160 {
		t.Fatalf("UpdateKPICardGeometry did not apply: %+v", moved)
	}
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo UpdateKPICardGeometry: %v", err)
	}
	reverted := a.ListKPICards(dashID)[0]
	if reverted.X != 20 || reverted.Width != 260 {
		t.Fatalf("expected card geometry reverted after Undo, got %+v", reverted)
	}

	// DeleteKPICard + Undo.
	if _, err := a.DeleteKPICard(dashID, "kpi-cost"); err != nil {
		t.Fatalf("DeleteKPICard: %v", err)
	}
	if len(a.ListKPICards(dashID)) != 1 {
		t.Fatalf("expected 1 card after DeleteKPICard")
	}
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo DeleteKPICard: %v", err)
	}
	if len(a.ListKPICards(dashID)) != 2 {
		t.Fatalf("expected 2 cards after Undo DeleteKPICard")
	}

	// Undo all the way back to remove dashboard sheet (10: Delete undo? no, Delete was undone, so: Undo AddCard2, Undo SetCellInput, Undo AddCard1, Undo CreateDashboard? Let's test Undo on a fresh dashboard).
	dash2, err := a.CreateDashboardSheet("Dash2")
	if err != nil {
		t.Fatal(err)
	}
	dash2ID := dash2.Meta.ActiveSheetID
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if a.IsDashboardSheet(dash2ID) {
		t.Fatal("expected Dash2 to be removed on Undo")
	}
}

func TestWave13_ImportParquetBytes_AndUndo(t *testing.T) {
	type pqRow struct {
		Item   string  `parquet:"item"`
		Qty    int64   `parquet:"qty"`
		Price  float64 `parquet:"price"`
		InStok bool    `parquet:"in_stock"`
		Note   *string `parquet:"note"`
	}
	note := "promo"
	var buf bytes.Buffer
	w := parquet.NewGenericWriter[pqRow](&buf)
	if _, err := w.Write([]pqRow{
		{Item: "Widget", Qty: 10, Price: 12.5, InStok: true, Note: &note},
		{Item: "Gadget", Qty: 3, Price: 99.25, InStok: false, Note: nil},
	}); err != nil {
		t.Fatalf("parquet Write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("parquet Close: %v", err)
	}

	a := New(testEnv{dir: t.TempDir()}, nil, "")
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())

	res, err := a.ImportParquetBytes("orders.parquet", b64)
	if err != nil {
		t.Fatalf("ImportParquetBytes: %v", err)
	}
	if res.SheetName != "orders" || res.Rows != 2 || res.Cols != 5 {
		t.Fatalf("unexpected DataImportResult: %+v", res)
	}

	sh, err := a.wb.SheetByID(res.Mutation.Meta.ActiveSheetID)
	if err != nil {
		t.Fatalf("imported sheet missing: %v", err)
	}
	if sh.ValueAt(coord.CellRef{Row: 0, Col: 0}).Str != "item" || sh.ValueAt(coord.CellRef{Row: 0, Col: 2}).Str != "price" {
		t.Fatalf("unexpected headers: %q %q", sh.ValueAt(coord.CellRef{Row: 0, Col: 0}).Str, sh.ValueAt(coord.CellRef{Row: 0, Col: 2}).Str)
	}
	if !a.wb.Styles.Get(sh.Grid.GetRecord(coord.CellRef{Row: 0, Col: 0}).StyleID).Font.Bold {
		t.Fatal("expected bold style on Parquet header row")
	}
	if sh.ValueAt(coord.CellRef{Row: 1, Col: 0}).Str != "Widget" ||
		sh.ValueAt(coord.CellRef{Row: 1, Col: 1}).Num != 10 ||
		math.Abs(sh.ValueAt(coord.CellRef{Row: 1, Col: 2}).Num-12.5) > 1e-9 ||
		!sh.ValueAt(coord.CellRef{Row: 1, Col: 3}).Bool ||
		sh.ValueAt(coord.CellRef{Row: 1, Col: 4}).Str != "promo" {
		t.Fatalf("unexpected row 1 values")
	}
	if sh.ValueAt(coord.CellRef{Row: 2, Col: 4}).Kind != value.KindEmpty {
		t.Fatalf("expected empty null cell at (2,4), got %+v", sh.ValueAt(coord.CellRef{Row: 2, Col: 4}))
	}

	// Undo removes imported sheet.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo ImportParquetBytes: %v", err)
	}
	if _, err := a.wb.SheetByName("orders"); err == nil {
		t.Fatal("expected imported sheet to be removed on Undo")
	}

	// Error cases.
	if _, err := a.ImportParquetBytes("bad", "!!!not-base64!!!"); err == nil {
		t.Fatal("expected error for invalid base64")
	}
	if _, err := a.ImportParquetBytes("bad", base64.StdEncoding.EncodeToString([]byte("not-parquet"))); err == nil {
		t.Fatal("expected error for invalid parquet bytes")
	}
}
