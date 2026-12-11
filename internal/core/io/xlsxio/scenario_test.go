package xlsxio

import (
	"bytes"
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestScenariosRoundTrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.Number(10))
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("Альфа"))
	_ = sh.AddMerge(coord.RangeRef{Start: coord.CellRef{Row: 5, Col: 0}, End: coord.CellRef{Row: 5, Col: 2}})
	sh.Scenarios = []workbook.Scenario{
		{Name: `Рост "плюс"`, Comment: "проверка <экранирования>", Cells: []workbook.ScenarioCell{
			{Ref: coord.CellRef{Row: 0, Col: 0}, Value: "12,5"},
			{Ref: coord.CellRef{Row: 0, Col: 1}, Value: "Бета & Гамма"},
		}},
		{Name: "Спад", Cells: []workbook.ScenarioCell{{Ref: coord.CellRef{Row: 0, Col: 0}, Value: "8"}}},
	}
	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatal(err)
	}
	xml := worksheetXML(t, buf.Bytes())
	si, mi := strings.Index(xml, "<scenarios"), strings.Index(xml, "<mergeCells")
	if si < 0 || mi < 0 || si > mi || si < strings.Index(xml, "</sheetData>") {
		t.Fatalf("<scenarios> must sit between </sheetData> and <mergeCells>: scenarios=%d merge=%d", si, mi)
	}
	got, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	gs := got.Sheets[0].Scenarios
	if len(gs) != 2 || gs[0].Name != sh.Scenarios[0].Name || gs[0].Comment != sh.Scenarios[0].Comment {
		t.Fatalf("scenarios after round-trip: %+v", gs)
	}
	for i, c := range sh.Scenarios[0].Cells {
		if gs[0].Cells[i] != c {
			t.Fatalf("cell %d = %+v, want %+v", i, gs[0].Cells[i], c)
		}
	}
	if len(gs[1].Cells) != 1 || gs[1].Cells[0].Value != "8" {
		t.Fatalf("second scenario: %+v", gs[1])
	}
	if len(got.Sheets[0].Merges) != 1 {
		t.Fatal("merges must survive the scenarios patch")
	}
}
