package xlsxio

import (
	"bytes"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestBubbleAndFunnelCharts(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]
	rows := [][]any{{"Name", "X", "Y", "Size"}, {"a", 1.0, 2.0, 5.0}, {"b", 2.0, 4.0, 9.0}, {"c", 3.0, 3.0, 2.0}}
	for r, row := range rows {
		for c, v := range row {
			ref := coord.CellRef{Row: int32(r), Col: int32(c)}
			switch x := v.(type) {
			case string:
				sh.Grid.SetValue(ref, value.String(x))
			case float64:
				sh.Grid.SetValue(ref, value.Number(x))
			}
		}
	}
	sh.Charts = []workbook.ChartSpec{
		{ID: "b", SheetID: sh.ID, Title: "bub", Type: workbook.ChartBubble, DataRange: rng("A1:D4"), X: 400, Y: 20, Width: 300, Height: 200},
		{ID: "f", SheetID: sh.ID, Title: "fun", Type: workbook.ChartFunnel, DataRange: rng("A1:B4"), X: 400, Y: 300, Width: 300, Height: 200},
	}
	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatal(err)
	}
	got, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(got.Sheets[0].Charts); n != 2 {
		t.Fatalf("charts after reopen = %d, want 2", n)
	}
	types := map[string]workbook.ChartType{}
	for _, c := range got.Sheets[0].Charts {
		types[c.Title] = c.Type
	}
	if types["bub"] != workbook.ChartBubble {
		t.Errorf("bubble came back as %q", types["bub"])
	}
}
