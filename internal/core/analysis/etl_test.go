package analysis

import (
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestUnpivotRange(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	data := [][]value.Value{
		{value.String("City"), value.String("Jan"), value.String("Feb")},
		{value.String("Almaty"), value.Number(100), value.Number(120)},
		{value.String("Astana"), value.Number(80), value.Number(95)},
	}
	for r, row := range data {
		for c, v := range row {
			sh.Grid.SetValue(coord.CellRef{Row: int32(r), Col: int32(c)}, v)
		}
	}

	out, err := UnpivotRange(wb, sh.ID, coord.RangeRef{
		Start: coord.CellRef{Row: 0, Col: 0},
		End:   coord.CellRef{Row: 2, Col: 2},
	}, 1)
	if err != nil {
		t.Fatalf("UnpivotRange error: %v", err)
	}
	// 1 header + 2 cities * 2 months = 5 rows.
	if len(out) != 5 {
		t.Fatalf("expected 5 rows, got %d: %+v", len(out), out)
	}
	if out[0][0].Str != "City" || out[0][1].Str != "Attribute" || out[0][2].Str != "Value" {
		t.Fatalf("unexpected headers: %+v", out[0])
	}
	if out[2][0].Str != "Almaty" || out[2][1].Str != "Feb" || out[2][2].Num != 120 {
		t.Fatalf("unexpected row 2: %+v", out[2])
	}
}

func TestJoinSheetsInnerAndLeft(t *testing.T) {
	wb := workbook.New()
	orders := wb.ActiveSheet()
	orders.Name = "Orders"
	clients, err := wb.AddSheet("Clients")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}

	orderRows := [][]value.Value{
		{value.String("OrderID"), value.String("ClientID"), value.String("Amount")},
		{value.Number(1), value.String("C1"), value.Number(500)},
		{value.Number(2), value.String("C2"), value.Number(300)},
		{value.Number(3), value.String("C9"), value.Number(100)},
	}
	for r, row := range orderRows {
		for c, v := range row {
			orders.Grid.SetValue(coord.CellRef{Row: int32(r), Col: int32(c)}, v)
		}
	}

	clientRows := [][]value.Value{
		{value.String("ClientID"), value.String("Name")},
		{value.String("C1"), value.String("Acme")},
		{value.String("C2"), value.String("Beta")},
	}
	for r, row := range clientRows {
		for c, v := range row {
			clients.Grid.SetValue(coord.CellRef{Row: int32(r), Col: int32(c)}, v)
		}
	}

	inner, err := JoinSheets(wb, orders.ID, clients.ID, "ClientID", "ClientID", "inner")
	if err != nil {
		t.Fatalf("JoinSheets inner error: %v", err)
	}
	if len(inner.Columns) != 4 || inner.Columns[3] != "Name" {
		t.Fatalf("unexpected columns: %+v", inner.Columns)
	}
	if len(inner.Rows) != 2 || inner.Rows[0][3].Str != "Acme" || inner.Rows[1][3].Str != "Beta" {
		t.Fatalf("unexpected inner rows: %+v", inner.Rows)
	}

	left, err := JoinSheets(wb, orders.ID, clients.ID, "ClientID", "ClientID", "left")
	if err != nil {
		t.Fatalf("JoinSheets left error: %v", err)
	}
	if len(left.Rows) != 3 || !left.Rows[2][3].IsEmpty() {
		t.Fatalf("unexpected left rows: %+v", left.Rows)
	}
}
