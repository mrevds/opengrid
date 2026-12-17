package xlsxio

import (
	"bytes"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// Sheets above the streaming threshold must keep their layout and overlays.
func TestStreamedSheetKeepsLayoutAndOverlays(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]
	for r := int32(0); r < 20000; r++ {
		for c := int32(0); c < 4; c++ {
			sh.Grid.SetValue(coord.CellRef{Row: r, Col: c}, value.Number(float64(r)))
		}
	}
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("a"))
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("b"))
	sh.ColMeta[1] = workbook.ColProps{Width: 200}
	sh.ColMeta[2] = workbook.ColProps{Hidden: true}
	sh.RowMeta[3] = workbook.RowProps{Height: 40}
	sh.RowMeta[4] = workbook.RowProps{Hidden: true}
	sh.Freeze = workbook.FreezePanes{Rows: 2, Cols: 1}
	sh.TabColor = "#FF0000"
	sh.Protected = true
	sh.Merges = append(sh.Merges, coord.RangeRef{Start: coord.CellRef{Row: 5, Col: 0}, End: coord.CellRef{Row: 5, Col: 1}})
	sh.Tables = append(sh.Tables, workbook.TableSpec{
		Name:         "T1",
		Range:        coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 100, Col: 1}},
		HasHeaderRow: true,
	})

	af := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 50, Col: 1}}
	sh.AutoFilterRange = &af
	sh.Hyperlinks[coord.CellRef{Row: 7, Col: 0}] = "https://example.com"
	sh.Validations = append(sh.Validations, workbook.ValidationRule{
		Range: coord.RangeRef{Start: coord.CellRef{Row: 9, Col: 3}, End: coord.CellRef{Row: 12, Col: 3}},
		Kind:  workbook.ValWhole, Operator: "between", Formula1: "1", Formula2: "5",
	})

	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatal(err)
	}
	wb2, err := Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	o := wb2.Sheets[0]
	if o.ColMeta[1].Width == 0 || !o.ColMeta[2].Hidden {
		t.Errorf("column layout lost: %+v %+v", o.ColMeta[1], o.ColMeta[2])
	}
	if o.RowMeta[3].Height == 0 || !o.RowMeta[4].Hidden {
		t.Errorf("row layout lost: %+v %+v", o.RowMeta[3], o.RowMeta[4])
	}
	if o.Freeze.Rows != 2 || o.Freeze.Cols != 1 {
		t.Errorf("freeze lost: %+v", o.Freeze)
	}
	if o.TabColor == "" || !o.Protected {
		t.Errorf("tab color/protection lost: %q %v", o.TabColor, o.Protected)
	}
	if o.AutoFilterRange == nil {
		t.Error("autofilter lost")
	}
	if len(o.Hyperlinks) != 1 {
		t.Errorf("hyperlink lost: %v", o.Hyperlinks)
	}
	if len(o.Validations) != 1 {
		t.Errorf("validation lost: %d", len(o.Validations))
	}
	if len(o.Merges) != 1 {
		t.Errorf("merge lost: %d", len(o.Merges))
	}
	if len(o.Tables) != 1 || o.Tables[0].Name != "T1" {
		t.Errorf("table lost: %+v", o.Tables)
	}
}
