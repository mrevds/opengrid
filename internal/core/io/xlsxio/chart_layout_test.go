package xlsxio

import (
	"bytes"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestChartWithoutHeaderOrCategoriesRoundTrips(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	for i, n := range []float64{3, 1, 4, 1, 5} {
		sh.Grid.SetValue(coord.CellRef{Row: int32(i + 2), Col: 1}, value.Number(n))
	}
	sh.Charts = append(sh.Charts, workbook.ChartSpec{
		ID: "c1", SheetID: sh.ID, Title: "T", Type: workbook.ChartColumn,
		DataRange:    coord.RangeRef{Start: coord.CellRef{Row: 2, Col: 1}, End: coord.CellRef{Row: 6, Col: 1}},
		FirstRowData: true, FirstColData: true, Width: 400, Height: 250,
	})
	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatal(err)
	}
	back, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	got := back.ActiveSheet().Charts
	if len(got) != 1 {
		t.Fatalf("charts after roundtrip = %d, want 1", len(got))
	}
	c := got[0]
	if !c.FirstRowData || !c.FirstColData || c.DataRange.Start.Row != 2 || c.DataRange.End.Row != 6 || c.DataRange.Start.Col != 1 {
		t.Fatalf("unexpected chart after roundtrip: %+v", c)
	}
}
