package xlsxio

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestDataTablesRoundTrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	set := func(a1 string, v value.Value) {
		ref, _ := coord.ParseA1(a1)
		sh.Grid.SetValue(ref, v)
	}
	// One-variable column table A4:B6 (input A1) and two-variable table D1:F3 (inputs A1, B1).
	set("A1", value.Number(7))
	set("B1", value.Number(1))
	set("A5", value.Number(1))
	set("A6", value.Number(2))
	set("B5", value.Number(2))
	set("B6", value.Number(5))
	set("E2", value.Number(25))
	set("F3", value.Number(36))
	a1, b1 := coord.CellRef{Row: 0, Col: 0}, coord.CellRef{Row: 0, Col: 1}
	sh.DataTables = []workbook.DataTable{
		{Ref: coord.RangeRef{Start: coord.CellRef{Row: 3, Col: 0}, End: coord.CellRef{Row: 5, Col: 1}}, ColInput: &a1},
		{Ref: coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 3}, End: coord.CellRef{Row: 2, Col: 5}}, RowInput: &a1, ColInput: &b1},
	}

	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatal(err)
	}
	xml := worksheetXML(t, buf.Bytes())
	for _, want := range []string{
		`<f t="dataTable" ref="B5:B6" dt2D="0" dtr="0" r1="A1"/>`,
		`<f t="dataTable" ref="E2:F3" dt2D="1" dtr="1" r1="A1" r2="B1"/>`,
	} {
		if !strings.Contains(xml, want) {
			t.Fatalf("worksheet XML lacks %s", want)
		}
	}

	got, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	gsh := got.Sheets[0]
	if len(gsh.DataTables) != 2 {
		t.Fatalf("data tables after round-trip: %+v", gsh.DataTables)
	}
	for i, want := range sh.DataTables {
		var g workbook.DataTable
		for _, cand := range gsh.DataTables { // read back in worksheet row order
			if cand.Ref == want.Ref {
				g = cand
			}
		}
		if g.Ref != want.Ref || (g.RowInput == nil) != (want.RowInput == nil) || (g.ColInput == nil) != (want.ColInput == nil) {
			t.Fatalf("table %d = %+v, want %+v", i, g, want)
		}
		if want.RowInput != nil && *g.RowInput != *want.RowInput || want.ColInput != nil && *g.ColInput != *want.ColInput {
			t.Fatalf("table %d inputs differ", i)
		}
	}
	if v := gsh.ValueAt(coord.CellRef{Row: 5, Col: 1}); v.Num != 5 || gsh.Grid.GetRecord(coord.CellRef{Row: 4, Col: 1}).FormulaID != 0 {
		t.Fatalf("B6 = %+v, result cells must stay plain values", v)
	}
}

func worksheetXML(t *testing.T, xlsx []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(xlsx), int64(len(xlsx)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, _ := f.Open()
			data, _ := io.ReadAll(rc)
			_ = rc.Close()
			return string(data)
		}
	}
	t.Fatal("sheet1.xml not found")
	return ""
}
