package xlsxio

import (
	"bytes"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

func TestValidationKindsRoundTrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	cell := func(r, c int32) coord.RangeRef {
		return coord.RangeRef{Start: coord.CellRef{Row: r, Col: c}, End: coord.CellRef{Row: r + 4, Col: c}}
	}
	sh.Validations = []workbook.ValidationRule{
		{ID: "a", Range: cell(0, 0), Kind: workbook.ValWhole, Operator: "notBetween", Formula1: "1", Formula2: "5", AllowBlank: true, Strict: true,
			InputTitle: "Qty", InputMessage: "Whole number outside 1-5"},
		{ID: "b", Range: cell(0, 1), Kind: workbook.ValDate, Operator: "greaterThan", Formula1: "44927", AllowBlank: true, Strict: false, AlertStyle: "warning",
			ErrorTitle: "Date", ErrorMessage: "Pick a later date"},
		{ID: "c", Range: cell(0, 2), Kind: workbook.ValCustom, Formula1: "ISNUMBER(C1)", AllowBlank: true, Strict: true},
		{ID: "d", Range: cell(0, 3), Kind: workbook.ValTextLength, Operator: "between", Formula1: "2", Formula2: "8", AllowBlank: true, Strict: true},
		{ID: "e", Range: cell(0, 4), Kind: workbook.ValList, Options: []string{"x", "y"}, AllowBlank: true, Strict: true, HideDropdown: true},
	}
	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatal(err)
	}
	back, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	got := back.ActiveSheet().Validations
	if len(got) != 5 {
		t.Fatalf("validations after roundtrip = %d, want 5: %+v", len(got), got)
	}
	byCol := map[int32]workbook.ValidationRule{}
	for _, v := range got {
		byCol[v.Range.Start.Col] = v
	}
	if v := byCol[0]; v.Kind != workbook.ValWhole || v.Operator != "notBetween" || v.Formula1 != "1" || v.Formula2 != "5" || v.InputMessage != "Whole number outside 1-5" || v.InputTitle != "Qty" {
		t.Errorf("whole rule lost data: %+v", v)
	}
	if v := byCol[1]; v.Kind != workbook.ValDate || v.Operator != "greaterThan" || v.AlertStyle != "warning" || v.Strict || v.ErrorMessage != "Pick a later date" {
		t.Errorf("date rule lost data: %+v", v)
	}
	if v := byCol[2]; v.Kind != workbook.ValCustom || v.Formula1 != "ISNUMBER(C1)" {
		t.Errorf("custom rule lost data: %+v", v)
	}
	if v := byCol[3]; v.Kind != workbook.ValTextLength || v.Formula1 != "2" || v.Formula2 != "8" {
		t.Errorf("text length rule lost data: %+v", v)
	}
	if v := byCol[4]; v.Kind != workbook.ValList || !v.HideDropdown {
		t.Errorf("list rule lost HideDropdown: %+v", v)
	}
}
