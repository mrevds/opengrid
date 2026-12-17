package bigdata

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/parquet-go/parquet-go"

	"opengrid/internal/core/value"
)

func TestBigData_LoadCSV_TypesPromotionBOMFilterPivot(t *testing.T) {
	csvData := "\xEF\xBB\xBF" +
		"region,amount,active,code,mixed\n" +
		"North,100.5,true,00123,10\n" +
		"South,200,FALSE,00456,\n" +
		"North,50.5,true,00789,N/A\n" +
		",25,false,00999,20\n"

	tbl, err := LoadCSV(strings.NewReader(csvData), "sales.csv")
	if err != nil {
		t.Fatalf("LoadCSV: %v", err)
	}
	if tbl.Format != "csv" || tbl.SourcePath != "sales.csv" {
		t.Fatalf("unexpected table meta: %+v", tbl)
	}
	if tbl.RowCount != 4 || tbl.VisibleRowCount() != 4 {
		t.Fatalf("RowCount=%d Visible=%d, want 4", tbl.RowCount, tbl.VisibleRowCount())
	}
	if len(tbl.Columns) != 5 {
		t.Fatalf("ColCount=%d, want 5", len(tbl.Columns))
	}

	// Verify inferred column kinds.
	if tbl.Columns[0].Name != "region" || tbl.Columns[0].Kind != "string" {
		t.Fatalf("col 0 = %+v", tbl.Columns[0])
	}
	if tbl.Columns[1].Kind != "number" {
		t.Fatalf("col 1 kind = %q, want number", tbl.Columns[1].Kind)
	}
	if tbl.Columns[2].Kind != "bool" {
		t.Fatalf("col 2 kind = %q, want bool", tbl.Columns[2].Kind)
	}
	// Leading-zero codes must remain string.
	if tbl.Columns[3].Kind != "string" || tbl.ValueAt(0, 3).Str != "00123" {
		t.Fatalf("col 3 = %+v val=%+v", tbl.Columns[3], tbl.ValueAt(0, 3))
	}
	// Mixed column ("10", empty, "N/A", "20") must promote cleanly to string while preserving null.
	if tbl.Columns[4].Kind != "string" {
		t.Fatalf("col 4 kind = %q, want string", tbl.Columns[4].Kind)
	}
	if got := tbl.ValueAt(0, 4); got.Kind != value.KindString || got.Str != "10" {
		t.Fatalf("row 0 col 4 = %+v, want string 10", got)
	}
	if got := tbl.ValueAt(1, 4); !got.IsEmpty() {
		t.Fatalf("row 1 col 4 = %+v, want empty", got)
	}
	if got := tbl.ValueAt(2, 4); got.Kind != value.KindString || got.Str != "N/A" {
		t.Fatalf("row 2 col 4 = %+v, want string N/A", got)
	}
	if got := tbl.ValueAt(3, 0); !got.IsEmpty() {
		t.Fatalf("row 3 col 0 = %+v, want empty", got)
	}

	// Filter amount > 50 -> rows 0 (100.5), 1 (200), 2 (50.5) => 3 rows.
	vis := Filter(tbl, 1, ">", "50")
	if vis != 3 || tbl.VisibleRowCount() != 3 {
		t.Fatalf("Filter(>50) = %d, want 3", vis)
	}

	// Pivot on filtered rows: region vs SUM(amount).
	headers, rows, err := Pivot(tbl, 0, 1, "SUM")
	if err != nil {
		t.Fatalf("Pivot: %v", err)
	}
	if len(headers) != 2 || headers[0] != "region" || headers[1] != "SUM(amount)" {
		t.Fatalf("unexpected pivot headers: %v", headers)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 groups in filtered pivot, got %d", len(rows))
	}
	if rows[0][0].Str != "North" || math.Abs(rows[0][1].Num-151.0) > 1e-9 {
		t.Fatalf("unexpected group 0: %+v", rows[0])
	}
	if rows[1][0].Str != "South" || math.Abs(rows[1][1].Num-200.0) > 1e-9 {
		t.Fatalf("unexpected group 1: %+v", rows[1])
	}

	// Clear filter -> back to 4 rows.
	if vis := Filter(tbl, 0, "clear", ""); vis != 4 {
		t.Fatalf("ClearFilter visible = %d, want 4", vis)
	}
}

func TestBigData_LoadParquet(t *testing.T) {
	type pqRow struct {
		Region    string    `parquet:"region"`
		Qty       int64     `parquet:"qty"`
		Price     float64   `parquet:"price"`
		InStock   bool      `parquet:"in_stock"`
		Note      *string   `parquet:"note"`
		CreatedAt time.Time `parquet:"created_at"`
	}

	note1 := "promo"
	ts := time.Date(2026, 5, 1, 10, 30, 0, 0, time.UTC)
	var buf bytes.Buffer
	w := parquet.NewGenericWriter[pqRow](&buf)
	if _, err := w.Write([]pqRow{
		{Region: "East", Qty: 10, Price: 12.5, InStock: true, Note: &note1, CreatedAt: ts},
		{Region: "West", Qty: 4, Price: 99.25, InStock: false, Note: nil, CreatedAt: ts},
		{Region: "East", Qty: 5, Price: 20.0, InStock: true, Note: nil, CreatedAt: ts},
	}); err != nil {
		t.Fatalf("parquet Write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("parquet Close: %v", err)
	}

	raw := buf.Bytes()
	tbl, err := LoadParquet(bytes.NewReader(raw), int64(len(raw)), "orders.parquet")
	if err != nil {
		t.Fatalf("LoadParquet: %v", err)
	}
	if tbl.Format != "parquet" || tbl.RowCount != 3 || len(tbl.Columns) != 6 {
		t.Fatalf("unexpected parquet table: %+v", tbl)
	}
	if tbl.Columns[0].Kind != "string" || tbl.Columns[1].Kind != "number" ||
		tbl.Columns[2].Kind != "number" || tbl.Columns[3].Kind != "bool" {
		t.Fatalf("unexpected column kinds: %+v", tbl.Columns)
	}
	if got := tbl.ValueAt(0, 0); got.Str != "East" {
		t.Fatalf("row 0 col 0 = %+v", got)
	}
	if got := tbl.ValueAt(0, 1); got.Kind != value.KindNumber || got.Num != 10 {
		t.Fatalf("row 0 col 1 = %+v", got)
	}
	if got := tbl.ValueAt(0, 2); got.Kind != value.KindNumber || math.Abs(got.Num-12.5) > 1e-9 {
		t.Fatalf("row 0 col 2 = %+v", got)
	}
	if got := tbl.ValueAt(0, 3); got.Kind != value.KindBool || !got.Bool {
		t.Fatalf("row 0 col 3 = %+v", got)
	}
	if got := tbl.ValueAt(0, 4); got.Kind != value.KindString || got.Str != "promo" {
		t.Fatalf("row 0 col 4 = %+v", got)
	}
	if got := tbl.ValueAt(1, 4); !got.IsEmpty() {
		t.Fatalf("row 1 col 4 = %+v, want empty", got)
	}
	if got := tbl.ValueAt(0, 5); got.Kind != value.KindString || !strings.HasPrefix(got.Str, "2026-05-01") {
		t.Fatalf("row 0 col 5 = %+v", got)
	}

	// Filter InStock == true -> 2 rows.
	if vis := Filter(tbl, 3, "=", "true"); vis != 2 {
		t.Fatalf("Filter(InStock=true) = %d, want 2", vis)
	}
	// Pivot East SUM(Qty) = 15.
	_, rows, err := Pivot(tbl, 0, 1, "SUM")
	if err != nil {
		t.Fatalf("Pivot: %v", err)
	}
	if len(rows) != 1 || rows[0][0].Str != "East" || rows[0][1].Num != 15 {
		t.Fatalf("unexpected pivot rows: %+v", rows)
	}
}

// syntheticCSVReader streams N rows of deterministic CSV without allocating the entire input upfront.
type syntheticCSVReader struct {
	totalRows int
	sentHdr   bool
	rowIdx    int
	buf       []byte
	pos       int
}

func (s *syntheticCSVReader) Read(p []byte) (int, error) {
	if s.pos >= len(s.buf) {
		switch {
		case !s.sentHdr:
			s.sentHdr = true
			s.buf = []byte("region,amount\n")
			s.pos = 0
		case s.rowIdx < s.totalRows:
			var b strings.Builder
			b.Grow(4096)
			for i := 0; i < 256 && s.rowIdx < s.totalRows; i++ {
				switch s.rowIdx % 3 {
				case 0:
					b.WriteString("East,10\n")
				case 1:
					b.WriteString("West,20\n")
				default:
					b.WriteString("North,30\n")
				}
				s.rowIdx++
			}
			s.buf = []byte(b.String())
			s.pos = 0
		default:
			return 0, io.EOF
		}
	}
	n := copy(p, s.buf[s.pos:])
	s.pos += n
	return n, nil
}

func TestBigData_ExceedsExcelRowLimit_1200000Rows(t *testing.T) {
	const totalRows = 1_200_000 // Exceeds Excel's 1,048,576-row limit.

	tbl, err := LoadCSV(&syntheticCSVReader{totalRows: totalRows}, "million_plus.csv")
	if err != nil {
		t.Fatalf("LoadCSV(1.2M rows): %v", err)
	}
	if tbl.RowCount != totalRows {
		t.Fatalf("RowCount = %d, want %d", tbl.RowCount, totalRows)
	}
	if got := tbl.VisibleRowCount(); got != totalRows {
		t.Fatalf("VisibleRowCount() = %d, want %d", got, totalRows)
	}
	if tbl.Columns[0].Kind != "string" || tbl.Columns[1].Kind != "number" {
		t.Fatalf("unexpected column kinds: %s, %s", tbl.Columns[0].Kind, tbl.Columns[1].Kind)
	}

	// Columnar filter: amount >= 20 matches West (20) and North (30), i.e. 2/3 of 1,200,000 = 800,000 rows.
	vis := Filter(tbl, 1, ">=", "20")
	if vis != 800_000 || tbl.VisibleRowCount() != 800_000 {
		t.Fatalf("Filter(>=20) = %d, want 800000", vis)
	}

	// Columnar pivot across filtered 800,000 rows.
	headers, rows, err := Pivot(tbl, 0, 1, "SUM")
	if err != nil {
		t.Fatalf("Pivot(1.2M filtered): %v", err)
	}
	if len(headers) != 2 || len(rows) != 2 {
		t.Fatalf("unexpected pivot shape headers=%v rows=%d", headers, len(rows))
	}
	gotSums := map[string]float64{}
	for _, r := range rows {
		gotSums[r[0].Str] = r[1].Num
	}
	// Each group has 400,000 rows: West*20 = 8,000,000; North*30 = 12,000,000.
	if math.Abs(gotSums["West"]-8_000_000) > 1e-6 || math.Abs(gotSums["North"]-12_000_000) > 1e-6 {
		t.Fatalf("unexpected pivot sums: %v (want West=8000000, North=12000000)", gotSums)
	}

	// Also verify COUNT aggregation on full 1,200,000 rows.
	if vis := Filter(tbl, 0, "clear", ""); vis != totalRows {
		t.Fatalf("clear filter = %d, want %d", vis, totalRows)
	}
	_, cntRows, err := Pivot(tbl, 0, 1, "COUNT")
	if err != nil {
		t.Fatalf("Pivot(COUNT): %v", err)
	}
	for _, r := range cntRows {
		if r[1].Num != 400_000 {
			t.Fatalf("group %q count = %v, want 400000", r[0].Str, r[1].Num)
		}
	}
	_ = fmt.Sprintf("verified %d rows", tbl.RowCount)
}
