package analysis

import (
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func chartTestRange(r1, c1, r2, c2 int32) coord.RangeRef {
	return coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}
}

func TestChartLayoutSingleNumericColumn(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	for i, n := range []float64{3, 1, 4, 1, 5} {
		sh.Grid.SetValue(coord.CellRef{Row: int32(i), Col: 0}, value.Number(n))
	}
	rg := chartTestRange(0, 0, 4, 0)
	rowData, colData := ChartLayout(wb, sh.ID, rg)
	if !rowData || !colData {
		t.Fatalf("layout = %v,%v want true,true", rowData, colData)
	}
	cd, err := BuildChartData(wb, ChartSpec{SheetID: sh.ID, Type: ChartColumn, DataRange: rg, FirstRowData: rowData, FirstColData: colData})
	if err != nil {
		t.Fatal(err)
	}
	if len(cd.Series) != 1 || len(cd.Series[0].Values) != 5 || cd.Series[0].Values[4] != 5 || cd.Categories[0] != "1" {
		t.Fatalf("unexpected chart data %+v", cd)
	}
}

func TestChartLayoutTwoNumericColumnsAreTwoSeries(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	for i := int32(0); i < 4; i++ {
		sh.Grid.SetValue(coord.CellRef{Row: i, Col: 0}, value.Number(float64(i)))
		sh.Grid.SetValue(coord.CellRef{Row: i, Col: 1}, value.Number(float64(i*10)))
	}
	rg := chartTestRange(0, 0, 3, 1)
	rowData, colData := ChartLayout(wb, sh.ID, rg)
	if !rowData || !colData {
		t.Fatalf("layout = %v,%v want true,true", rowData, colData)
	}
	cd, _ := BuildChartData(wb, ChartSpec{SheetID: sh.ID, DataRange: rg, FirstRowData: rowData, FirstColData: colData})
	if len(cd.Series) != 2 || len(cd.Categories) != 4 {
		t.Fatalf("want 2 series x 4 points, got %d x %d", len(cd.Series), len(cd.Categories))
	}
}

func TestChartLayoutHeaderAndLabelsStayLegacy(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("Sales"))
	for i, lbl := range []string{"Jan", "Feb"} {
		sh.Grid.SetValue(coord.CellRef{Row: int32(i + 1), Col: 0}, value.String(lbl))
		sh.Grid.SetValue(coord.CellRef{Row: int32(i + 1), Col: 1}, value.Number(float64(10*(i+1))))
	}
	rg := chartTestRange(0, 0, 2, 1)
	rowData, colData := ChartLayout(wb, sh.ID, rg)
	if rowData || colData {
		t.Fatalf("layout = %v,%v want false,false", rowData, colData)
	}
	cd, _ := BuildChartData(wb, ChartSpec{SheetID: sh.ID, DataRange: rg})
	if cd.Series[0].Name != "Sales" || cd.Categories[1] != "Feb" {
		t.Fatalf("unexpected %+v", cd)
	}
}

func TestChartLayoutSingleColumnWithHeader(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Qty"))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.Number(7))
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.Number(9))
	rg := chartTestRange(0, 0, 2, 0)
	rowData, colData := ChartLayout(wb, sh.ID, rg)
	if rowData || !colData {
		t.Fatalf("layout = %v,%v want false,true", rowData, colData)
	}
	cd, err := BuildChartData(wb, ChartSpec{SheetID: sh.ID, DataRange: rg, FirstRowData: rowData, FirstColData: colData})
	if err != nil || cd.Series[0].Name != "Qty" || len(cd.Series[0].Values) != 2 {
		t.Fatalf("unexpected %+v %v", cd, err)
	}
}
