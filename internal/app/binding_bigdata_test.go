package app

import (
	"bytes"
	"encoding/base64"
	"math"
	"testing"

	"github.com/parquet-go/parquet-go"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func TestBigData_OpenBigDataCSV_FilterPivotAndUndo(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")

	csvText := "region,category,revenue\n" +
		"EMEA,Cloud,100\n" +
		"APAC,Cloud,50\n" +
		"EMEA,Hardware,25\n" +
		"APAC,Hardware,75\n"

	info, err := a.OpenBigDataCSV("big_sales.csv", csvText)
	if err != nil {
		t.Fatalf("OpenBigDataCSV: %v", err)
	}
	if !info.IsBigData || info.Format != "csv" || info.RowCount != 4 || info.VisibleRows != 4 || info.ColCount != 3 {
		t.Fatalf("unexpected BigDataSheetInfo: %+v", info)
	}
	if len(info.Headers) != 3 || info.Headers[0] != "region" || info.Headers[2] != "revenue" {
		t.Fatalf("unexpected headers: %v", info.Headers)
	}

	sh, err := a.wb.SheetByID(info.SheetID)
	if err != nil {
		t.Fatalf("SheetByID: %v", err)
	}
	if !sh.Protected || sh.BigData == nil {
		t.Fatalf("expected read-only Protected=true and non-nil BigData on sheet")
	}
	if a.wb.ActiveSheetID != info.SheetID {
		t.Fatalf("expected active sheet %q, got %q", info.SheetID, a.wb.ActiveSheetID)
	}

	// GetBigDataInfo returns identical metadata.
	gotInfo := a.GetBigDataInfo(info.SheetID)
	if !gotInfo.IsBigData || gotInfo.RowCount != 4 || gotInfo.VisibleRows != 4 {
		t.Fatalf("GetBigDataInfo mismatch: %+v", gotInfo)
	}

	// Non-BigData sheet returns IsBigData=false.
	stdInfo := a.GetBigDataInfo(a.wb.Sheets[0].ID)
	if stdInfo.IsBigData {
		t.Fatalf("expected IsBigData=false on standard sheet, got %+v", stdInfo)
	}

	// FilterBigDataSheet: region = EMEA -> 2 rows, increments revision.
	prevRev := sh.Revision
	filtered, err := a.FilterBigDataSheet(info.SheetID, 0, "=", "EMEA")
	if err != nil {
		t.Fatalf("FilterBigDataSheet: %v", err)
	}
	if filtered.RowCount != 4 || filtered.VisibleRows != 2 {
		t.Fatalf("filtered info = %+v, want RowCount=4 VisibleRows=2", filtered)
	}
	if sh.Revision <= prevRev {
		t.Fatalf("expected Revision to increment on FilterBigDataSheet (%d -> %d)", prevRev, sh.Revision)
	}

	// PivotBigDataSheet creates a new summary sheet with aggregated values (undoable).
	pivResp, err := a.PivotBigDataSheet(info.SheetID, 1, 2, "SUM")
	if err != nil {
		t.Fatalf("PivotBigDataSheet: %v", err)
	}
	pivSheetID := pivResp.Meta.ActiveSheetID
	if pivSheetID == info.SheetID {
		t.Fatalf("expected new pivot sheet to be activated")
	}
	pivSh, err := a.wb.SheetByID(pivSheetID)
	if err != nil {
		t.Fatalf("pivot sheet missing: %v", err)
	}
	if pivSh.BigData != nil {
		t.Fatalf("expected materialized pivot sheet to be a standard sheet, not BigData")
	}
	if pivSh.ValueAt(coord.CellRef{Row: 0, Col: 0}).Str != "category" ||
		pivSh.ValueAt(coord.CellRef{Row: 0, Col: 1}).Str != "SUM(revenue)" {
		t.Fatalf("unexpected pivot headers: %q, %q",
			pivSh.ValueAt(coord.CellRef{Row: 0, Col: 0}).Str,
			pivSh.ValueAt(coord.CellRef{Row: 0, Col: 1}).Str)
	}
	if pivSh.ValueAt(coord.CellRef{Row: 1, Col: 0}).Str != "Cloud" ||
		math.Abs(pivSh.ValueAt(coord.CellRef{Row: 1, Col: 1}).Num-100) > 1e-9 ||
		pivSh.ValueAt(coord.CellRef{Row: 2, Col: 0}).Str != "Hardware" ||
		math.Abs(pivSh.ValueAt(coord.CellRef{Row: 2, Col: 1}).Num-25) > 1e-9 {
		t.Fatalf("unexpected pivot data rows")
	}

	// Undo removes pivot sheet and reactivates BigData sheet.
	undoResp, err := a.Undo()
	if err != nil {
		t.Fatalf("Undo pivot: %v", err)
	}
	if undoResp.Meta.ActiveSheetID != info.SheetID {
		t.Fatalf("expected Undo to reactivate %q, got %q", info.SheetID, undoResp.Meta.ActiveSheetID)
	}
	if _, err := a.wb.SheetByID(pivSheetID); err == nil {
		t.Fatalf("expected pivot sheet %q to be deleted on Undo", pivSheetID)
	}

	// Undo again removes the BigData sheet itself.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo OpenBigDataCSV: %v", err)
	}
	if _, err := a.wb.SheetByID(info.SheetID); err == nil {
		t.Fatalf("expected BigData sheet %q to be deleted on Undo", info.SheetID)
	}

	// Redo restores the BigData sheet.
	if _, err := a.Redo(); err != nil {
		t.Fatalf("Redo OpenBigDataCSV: %v", err)
	}
	restored, err := a.wb.SheetByID(info.SheetID)
	if err != nil || restored.BigData == nil || !restored.Protected {
		t.Fatalf("expected BigData sheet to be restored on Redo: err=%v", err)
	}
}

func TestBigData_OpenBigDataParquetBytes(t *testing.T) {
	type pqRow struct {
		Dept   string  `parquet:"dept"`
		Salary float64 `parquet:"salary"`
		Active bool    `parquet:"active"`
	}
	var buf bytes.Buffer
	w := parquet.NewGenericWriter[pqRow](&buf)
	if _, err := w.Write([]pqRow{
		{Dept: "Eng", Salary: 150, Active: true},
		{Dept: "Eng", Salary: 200, Active: false},
		{Dept: "Sales", Salary: 120, Active: true},
	}); err != nil {
		t.Fatalf("parquet Write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("parquet Close: %v", err)
	}

	a := New(testEnv{dir: t.TempDir()}, nil, "")
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())

	info, err := a.OpenBigDataParquetBytes("", b64)
	if err != nil {
		t.Fatalf("OpenBigDataParquetBytes: %v", err)
	}
	if !info.IsBigData || info.Format != "parquet" || info.RowCount != 3 || info.ColCount != 3 {
		t.Fatalf("unexpected info: %+v", info)
	}
	sh, err := a.wb.SheetByID(info.SheetID)
	if err != nil {
		t.Fatalf("SheetByID: %v", err)
	}
	if sh.Name != "BigData_2" {
		t.Fatalf("expected default sheet name BigData_2, got %q", sh.Name)
	}
	if got := sh.BigData.ValueAt(0, 1); got.Kind != value.KindNumber || got.Num != 150 {
		t.Fatalf("row 0 col 1 = %+v, want 150", got)
	}

	// Error paths.
	if _, err := a.OpenBigDataParquetBytes("bad", "!!!not-base64!!!"); err == nil {
		t.Fatal("expected error for invalid base64")
	}
	if _, err := a.FilterBigDataSheet(a.wb.Sheets[0].ID, 0, "=", "x"); err == nil {
		t.Fatal("expected error filtering non-BigData sheet")
	}
	if _, err := a.PivotBigDataSheet(a.wb.Sheets[0].ID, 0, 1, "SUM"); err == nil {
		t.Fatal("expected error pivoting non-BigData sheet")
	}
}
