package xlsxio

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestPageSetupRoundTrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]
	for r := int32(0); r < 60; r++ {
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 0}, value.Number(float64(r)))
	}
	area := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 59, Col: 3}}
	want := workbook.PageSetup{
		Custom: true, Landscape: true, Paper: "A3",
		Margins:   workbook.MarginsNarrow,
		FitToPage: true, FitWidth: 1, FitHeight: 0,
		PrintArea: &area, TitleRows: &[2]int32{0, 1}, TitleCols: &[2]int32{0, 0},
		PrintGridlines: true, PrintHeadings: true, CenterH: true,
		RowBreaks: []int32{20, 40}, ColBreaks: []int32{2},
	}
	sh.PageSetup = want.Clone()
	second, _ := wb.AddSheet("Без настроек")
	second.Grid.SetValue(coord.CellRef{}, value.String("x"))

	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatal(err)
	}
	got, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	g := got.Sheets[0].PageSetup
	if !reflect.DeepEqual(g, want) {
		t.Fatalf("page setup:\n got %+v\nwant %+v\n area %v titles %v %v", g, want, g.PrintArea, g.TitleRows, g.TitleCols)
	}
	if got.Sheets[1].PageSetup.Custom {
		t.Fatalf("an untouched sheet must stay on defaults: %+v", got.Sheets[1].PageSetup)
	}

	// Excel must see the same: check with excelize directly.
	f, err := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	lay, _ := f.GetPageLayout("Sheet1")
	if lay.Orientation == nil || *lay.Orientation != "landscape" || lay.Size == nil || *lay.Size != 8 {
		t.Fatalf("excel layout %+v", lay)
	}
	names := map[string]string{}
	for _, dn := range f.GetDefinedName() {
		names[dn.Name] = dn.RefersTo
	}
	if names["_xlnm.Print_Area"] != "Sheet1!$A$1:$D$60" && names["_xlnm.Print_Area"] != "'Sheet1'!$A$1:$D$60" {
		t.Fatalf("print area name = %q", names["_xlnm.Print_Area"])
	}
}

func TestPageSetupScaleRoundTrip(t *testing.T) {
	wb := workbook.New()
	wb.Sheets[0].Grid.SetValue(coord.CellRef{}, value.Number(1))
	wb.Sheets[0].PageSetup = workbook.PageSetup{Custom: true, Paper: "Letter", Scale: 75, Margins: workbook.MarginsWide}
	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatal(err)
	}
	got, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	g := got.Sheets[0].PageSetup
	if g.Paper != "Letter" || g.Scale != 75 || g.FitToPage || g.Margins != workbook.MarginsWide {
		t.Fatalf("got %+v", g)
	}
}
