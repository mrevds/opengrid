package dataio

import (
	"bytes"
	"math"
	"testing"
	"time"

	"github.com/parquet-go/parquet-go"

	"opengrid/internal/core/value"
)

func TestParseParquetGenericStructAndNulls(t *testing.T) {
	type recordRow struct {
		Name   string  `parquet:"name"`
		Count  int64   `parquet:"count"`
		Price  float64 `parquet:"price"`
		Active bool    `parquet:"active"`
		Note   *string `parquet:"note"`
	}

	note1 := "first item"
	input := []recordRow{
		{Name: "Alpha", Count: 42, Price: 19.75, Active: true, Note: &note1},
		{Name: "Beta", Count: -7, Price: 0.5, Active: false, Note: nil},
	}

	var buf bytes.Buffer
	w := parquet.NewGenericWriter[recordRow](&buf)
	if _, err := w.Write(input); err != nil {
		t.Fatalf("writer.Write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("writer.Close: %v", err)
	}

	headers, rows, err := ParseParquet(buf.Bytes())
	if err != nil {
		t.Fatalf("ParseParquet: %v", err)
	}

	wantHeaders := []string{"name", "count", "price", "active", "note"}
	if len(headers) != len(wantHeaders) {
		t.Fatalf("headers = %v, want %v", headers, wantHeaders)
	}
	for i := range wantHeaders {
		if headers[i] != wantHeaders[i] {
			t.Fatalf("headers[%d] = %q, want %q", i, headers[i], wantHeaders[i])
		}
	}

	if len(rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2", len(rows))
	}

	wantRow0 := []value.Value{
		value.String("Alpha"),
		value.Number(42),
		value.Number(19.75),
		value.Bool(true),
		value.String("first item"),
	}
	for i, want := range wantRow0 {
		if rows[0][i] != want {
			t.Fatalf("row[0][%d] = %+v, want %+v", i, rows[0][i], want)
		}
	}

	wantRow1 := []value.Value{
		value.String("Beta"),
		value.Number(-7),
		value.Number(0.5),
		value.Bool(false),
		value.Empty(),
	}
	for i, want := range wantRow1 {
		if rows[1][i] != want {
			t.Fatalf("row[1][%d] = %+v, want %+v", i, rows[1][i], want)
		}
	}
}

func TestParseParquetLogicalTypesAndErrors(t *testing.T) {
	type logicalRow struct {
		ID        int32     `parquet:"id"`
		Ratio     float32   `parquet:"ratio"`
		Amount    int64     `parquet:"amount,decimal(2:10)"`
		CreatedAt time.Time `parquet:"created_at"`
	}

	ts := time.Date(2026, 3, 15, 14, 30, 0, 0, time.UTC)
	var buf bytes.Buffer
	w := parquet.NewGenericWriter[logicalRow](&buf)
	if _, err := w.Write([]logicalRow{
		{ID: 7, Ratio: 1.5, Amount: 12345, CreatedAt: ts},
		{ID: -3, Ratio: -2.25, Amount: -99, CreatedAt: ts.Add(time.Hour)},
	}); err != nil {
		t.Fatalf("writer.Write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("writer.Close: %v", err)
	}

	headers, rows, err := ParseParquet(buf.Bytes())
	if err != nil {
		t.Fatalf("ParseParquet: %v", err)
	}
	wantHeaders := []string{"id", "ratio", "amount", "created_at"}
	if len(headers) != len(wantHeaders) {
		t.Fatalf("headers = %v, want %v", headers, wantHeaders)
	}
	for i := range wantHeaders {
		if headers[i] != wantHeaders[i] {
			t.Fatalf("headers[%d] = %q, want %q", i, headers[i], wantHeaders[i])
		}
	}
	if len(rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2", len(rows))
	}

	if rows[0][0] != value.Number(7) || rows[0][1] != value.Number(1.5) {
		t.Fatalf("row 0 primitive mismatch: %+v", rows[0])
	}
	if math.Abs(rows[0][2].Num-123.45) > 1e-9 || rows[0][2].Kind != value.KindNumber {
		t.Fatalf("row 0 decimal = %+v, want 123.45", rows[0][2])
	}
	if rows[0][3] != value.String("2026-03-15T14:30:00Z") {
		t.Fatalf("row 0 timestamp = %+v, want 2026-03-15T14:30:00Z", rows[0][3])
	}
	if math.Abs(rows[1][2].Num-(-0.99)) > 1e-9 {
		t.Fatalf("row 1 decimal = %+v, want -0.99", rows[1][2])
	}

	if _, _, err := ParseParquet(nil); err == nil {
		t.Fatal("expected error for empty parquet bytes")
	}
	if _, _, err := ParseParquet([]byte("not-parquet")); err == nil {
		t.Fatal("expected error for invalid parquet bytes")
	}
}
