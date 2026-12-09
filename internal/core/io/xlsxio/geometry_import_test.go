package xlsxio

import (
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/coord"
)

// Hidden rows, row heights and style-only cells must land on the right sheet even when the
// workbook's sheet order differs from the sheetN.xml part numbers (sheets reordered in Excel).
func TestImportRowGeometryAndStyledBlanksFollowSheetOrder(t *testing.T) {
	f := excelize.NewFile()
	if _, err := f.NewSheet("Second"); err != nil {
		t.Fatal(err)
	}
	_ = f.SetCellValue("Second", "A1", "data")
	_ = f.SetRowVisible("Second", 10, false) // empty hidden row below the data
	_ = f.SetRowHeight("Second", 3, 40)
	border, _ := f.NewStyle(&excelize.Style{Border: []excelize.Border{{Type: "bottom", Color: "000000", Style: 1}}})
	_ = f.SetCellStyle("Second", "E2", "E2", border) // blank cell with only a border
	if err := f.MoveSheet("Second", "Sheet1"); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}

	wb, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if wb.Sheets[0].Name != "Second" {
		t.Fatalf("sheet order = %s, %s", wb.Sheets[0].Name, wb.Sheets[1].Name)
	}
	second, first := wb.Sheets[0], wb.Sheets[1]
	if !second.RowMeta[9].Hidden {
		t.Fatal("hidden empty row 10 lost")
	}
	if second.RowMeta[2].Height < 50 {
		t.Fatalf("row 3 height = %v, want ~53px", second.RowMeta[2].Height)
	}
	if second.Grid.GetRecord(coord.CellRef{Row: 1, Col: 4}).StyleID == 0 {
		t.Fatal("style-only cell E2 lost its border")
	}
	if first.RowMeta[9].Hidden || first.RowMeta[2].Height != 0 {
		t.Fatal("row geometry leaked onto the other sheet")
	}
}
