package analysis

import (
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestBuildPivotSum(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	raw := [][]value.Value{
		{value.String("Region"), value.String("Quarter"), value.String("Revenue")},
		{value.String("East"), value.String("Q1"), value.Number(100)},
		{value.String("East"), value.String("Q2"), value.Number(150)},
		{value.String("West"), value.String("Q1"), value.Number(200)},
		{value.String("East"), value.String("Q1"), value.Number(50)},
	}
	for r, row := range raw {
		for c, v := range row {
			sh.Grid.SetValue(coord.CellRef{Row: int32(r), Col: int32(c)}, v)
		}
	}

	res, err := BuildPivot(wb, PivotSpec{
		SourceSheetID: sh.ID,
		SourceRange:   coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 4, Col: 2}},
		RowFieldCol:   0,
		ColFieldCol:   1,
		ValueFieldCol: 2,
		Agg:           AggSum,
	})
	if err != nil {
		t.Fatalf("BuildPivot error: %v", err)
	}

	// Headers: Region, Q1, Q2, Grand Total
	if len(res.Headers) != 4 || res.Headers[1] != "Q1" || res.Headers[3] != "Grand Total" {
		t.Fatalf("unexpected headers: %+v", res.Headers)
	}
	// Row 0 = East: Q1=150, Q2=150, GrandTotal=300
	if res.Rows[0][1] != value.Number(150) || res.Rows[0][3] != value.Number(300) {
		t.Errorf("unexpected East row: %+v", res.Rows[0])
	}
	// Row 2 = Grand Total: Q1=350, Q2=150, GrandTotal=500
	if res.Rows[2][3] != value.Number(500) {
		t.Errorf("unexpected Grand Total row: %+v", res.Rows[2])
	}
}

func TestBuildPivotV2SubRowFilterPctAndDateGroup(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	raw := [][]value.Value{
		{value.String("Date"), value.String("Region"), value.String("Channel"), value.String("Revenue")},
		{value.String("2026-01-15"), value.String("East"), value.String("Online"), value.Number(100)},
		{value.String("2026-02-20"), value.String("East"), value.String("Retail"), value.Number(300)},
		{value.String("2026-04-10"), value.String("West"), value.String("Online"), value.Number(200)},
		{value.String("2026-05-05"), value.String("West"), value.String("Online"), value.Number(400)},
	}
	for r, row := range raw {
		for c, v := range row {
			sh.Grid.SetValue(coord.CellRef{Row: int32(r), Col: int32(c)}, v)
		}
	}

	// Test DateGroup=quarter + SubRow (Region) + Filter (Channel=Online) + ShowAs=pct_grand.
	res, err := BuildPivot(wb, PivotSpec{
		SourceSheetID:  sh.ID,
		SourceRange:    coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 4, Col: 3}},
		RowFieldCol:    0,
		HasSubRow:      true,
		SubRowFieldCol: 1,
		ColFieldCol:    -1,
		ValueFieldCol:  3,
		FilterFieldCol: 2,
		FilterValue:    "Online",
		Agg:            AggSum,
		ShowAs:         "pct_grand",
		DateGroup:      "quarter",
	})
	if err != nil {
		t.Fatalf("BuildPivot v2 error: %v", err)
	}
	if !res.IsPct {
		t.Fatalf("expected IsPct=true")
	}
	// Online total = 100 (2026-Q1 East) + 600 (2026-Q2 West) = 700.
	// Rows: [2026-Q1, East, 1/7], [2026-Q1 Subtotal, "", 1/7], [2026-Q2, West, 6/7], [2026-Q2 Subtotal, "", 6/7], [Grand Total, "", 1.0]
	if len(res.Rows) != 5 {
		t.Fatalf("expected 5 rows (2 detail + 2 subtotals + grand total), got %d: %+v", len(res.Rows), res.Rows)
	}
	if res.Rows[0][0].Str != "2026-Q1" || res.Rows[0][1].Str != "East" {
		t.Fatalf("unexpected row 0: %+v", res.Rows[0])
	}
	if diff := res.Rows[0][2].Num - (100.0 / 700.0); diff < -1e-9 || diff > 1e-9 {
		t.Fatalf("row 0 pct = %v, want 100/700", res.Rows[0][2])
	}
	if res.Rows[1][0].Str != "2026-Q1 Subtotal" {
		t.Fatalf("expected subtotal row, got %+v", res.Rows[1])
	}
	if res.Rows[4][0].Str != "Grand Total" || res.Rows[4][2].Num != 1.0 {
		t.Fatalf("unexpected grand total: %+v", res.Rows[4])
	}
}
