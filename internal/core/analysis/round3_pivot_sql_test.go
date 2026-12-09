package analysis

import (
	"testing"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestPivotAverageIgnoresTextValues(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	rows := [][]any{
		{"Region", "Amount"},
		{"East", 10.0},
		{"East", 20.0},
		{"East", "n/a"},
	}
	for r, row := range rows {
		for c, cell := range row {
			ref := coord.CellRef{Row: int32(r), Col: int32(c)}
			switch v := cell.(type) {
			case string:
				sh.Grid.SetValue(ref, value.String(v))
			case float64:
				sh.Grid.SetValue(ref, value.Number(v))
			}
		}
	}

	res, err := BuildPivot(wb, PivotSpec{
		SourceSheetID: sh.ID,
		SourceRange:   coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 3, Col: 1}},
		RowFieldCol:   0,
		ColFieldCol:   -1,
		ValueFieldCol: 1,
		Agg:           AggAvg,
	})
	if err != nil {
		t.Fatalf("BuildPivot: %v", err)
	}
	// Row 0 is "East": average of 10, 20, "n/a" must be 15 (NOT 10!).
	if len(res.Rows) < 2 || res.Rows[0][1] != value.Number(15) {
		t.Fatalf("Pivot AVERAGE = %+v, want 15", res.Rows)
	}
	// Grand Total must also be 15!
	if res.Rows[len(res.Rows)-1][1] != value.Number(15) {
		t.Fatalf("Pivot Grand Total AVERAGE = %+v, want 15", res.Rows[len(res.Rows)-1])
	}
}

func TestSQLOrMultiOrderByQuotesAndColumnValidation(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Name = "Sales"
	data := [][]any{
		{"region", "amount", "name"},
		{"East", 10.0, "ok"},
		{"West", 30.0, "a<>b"},
		{"North", "n/a", "skip"},
		{"East", 30.0, "tie"},
	}
	for r, row := range data {
		for c, cell := range row {
			ref := coord.CellRef{Row: int32(r), Col: int32(c)}
			switch v := cell.(type) {
			case string:
				sh.Grid.SetValue(ref, value.String(v))
			case float64:
				sh.Grid.SetValue(ref, value.Number(v))
			}
		}
	}

	// 1. OR operator
	res, err := RunSheetSQL(wb, "SELECT region, amount FROM Sales WHERE region='East' OR region='West'")
	if err != nil || len(res.Rows) != 3 {
		t.Fatalf("SQL OR = (%d rows, %v), want 3 rows", len(res.Rows), err)
	}

	// 2. Multi-column ORDER BY with DESC, region
	res, err = RunSheetSQL(wb, "SELECT region, amount FROM Sales WHERE amount > 5 ORDER BY amount DESC, region")
	if err != nil || len(res.Rows) != 3 {
		t.Fatalf("SQL ORDER BY + amount>5 = (%+v, %v), want 3 numeric rows (excluding n/a)", res.Rows, err)
	}
	// First two have amount=30: East before West; third has amount=10.
	if res.Rows[0][0] != value.String("East") || res.Rows[0][1] != value.Number(30) ||
		res.Rows[1][0] != value.String("West") || res.Rows[2][1] != value.Number(10) {
		t.Fatalf("unexpected ORDER BY result: %+v", res.Rows)
	}

	// 3. Operator inside quotes (name='a<>b')
	res, err = RunSheetSQL(wb, "SELECT region FROM Sales WHERE name='a<>b'")
	if err != nil || len(res.Rows) != 1 || res.Rows[0][0] != value.String("West") {
		t.Fatalf("SQL quoted operator = (%+v, %v), want West", res.Rows, err)
	}

	// 4. Unknown column returns an explicit error
	if _, err := RunSheetSQL(wb, "SELECT bogus FROM Sales"); err == nil {
		t.Fatal("expected error for unknown SELECT column")
	}
	if _, err := RunSheetSQL(wb, "SELECT region FROM Sales WHERE bogus = 1"); err == nil {
		t.Fatal("expected error for unknown WHERE column")
	}
}

func TestTextToColumnsRespectsQuotesAndBlocksOverwrite(t *testing.T) {
	wb := workbook.New()
	hist := command.NewHistory(50)
	sh := wb.ActiveSheet()

	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String(`"a,b",c`))
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("EXISTING"))

	rg := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 0, Col: 0}}
	if _, err := TextToColumns(wb, hist, sh.ID, rg, ","); err == nil {
		t.Fatal("expected TextToColumns to refuse overwriting non-empty B1")
	}

	// Clear B1 -> split succeeds and preserves "a,b" as one field!
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.Empty())
	cols, err := TextToColumns(wb, hist, sh.ID, rg, ",")
	if err != nil || cols != 2 {
		t.Fatalf("TextToColumns = (%d, %v), want (2, nil)", cols, err)
	}
	if sh.ValueAt(coord.CellRef{Row: 0, Col: 0}) != value.String("a,b") ||
		sh.ValueAt(coord.CellRef{Row: 0, Col: 1}) != value.String("c") {
		t.Fatalf("unexpected split cells: A1=%+v B1=%+v",
			sh.ValueAt(coord.CellRef{Row: 0, Col: 0}), sh.ValueAt(coord.CellRef{Row: 0, Col: 1}))
	}
}
