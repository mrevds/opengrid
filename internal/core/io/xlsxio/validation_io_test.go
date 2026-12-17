package xlsxio

import (
	"bytes"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestDataValidationRoundTripAllKinds(t *testing.T) {
	wb := workbook.New()
	src := wb.Sheets[0]
	src.Name = "Справочник"
	src.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Москва"))
	src.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.String("Казань"))

	sh, err := wb.AddSheet("Форма")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	srcRange := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 1, Col: 0}}
	sh.Validations = []workbook.ValidationRule{
		{
			ID:      "v-list",
			Range:   coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 0, Col: 0}},
			Kind:    workbook.ValList,
			Options: []string{"Да", "Нет"},
			Strict:  true,
		},
		{
			ID:            "v-range",
			Range:         coord.RangeRef{Start: coord.CellRef{Row: 1, Col: 0}, End: coord.CellRef{Row: 1, Col: 0}},
			Kind:          workbook.ValRange,
			SourceSheetID: src.ID,
			SourceRange:   &srcRange,
			Strict:        true,
		},
		{
			ID:           "v-num",
			Range:        coord.RangeRef{Start: coord.CellRef{Row: 2, Col: 0}, End: coord.CellRef{Row: 2, Col: 0}},
			Kind:         workbook.ValNumberBetween,
			Min:          1,
			Max:          100,
			Strict:       true,
			ErrorMessage: "Число от 1 до 100",
			ErrorTitle:   "Диапазон",
		},
		{
			ID:         "v-text",
			Range:      coord.RangeRef{Start: coord.CellRef{Row: 3, Col: 0}, End: coord.CellRef{Row: 3, Col: 0}},
			Kind:       workbook.ValTextLenMax,
			Max:        10,
			Strict:     true,
			AllowBlank: true,
		},
	}

	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}

	var form *workbook.Sheet
	for _, s := range got.Sheets {
		if s.Name == "Форма" {
			form = s
		}
	}
	if form == nil {
		t.Fatalf("sheet Форма not found")
	}
	if len(form.Validations) != 4 {
		t.Fatalf("expected 4 validations, got %d: %+v", len(form.Validations), form.Validations)
	}
	byKind := map[workbook.ValidationKind]workbook.ValidationRule{}
	for _, v := range form.Validations {
		byKind[v.Kind] = v
	}

	list, ok := byKind[workbook.ValList]
	if !ok || len(list.Options) != 2 || list.Options[0] != "Да" || list.Options[1] != "Нет" {
		t.Fatalf("list validation lost: %+v", list)
	}

	rng, ok := byKind[workbook.ValRange]
	if !ok || rng.SourceRange == nil {
		t.Fatalf("range validation lost: %+v", rng)
	}
	if srcSheet, err := got.SheetByID(rng.SourceSheetID); err != nil || srcSheet.Name != "Справочник" {
		t.Fatalf("range source sheet lost: %q err=%v", rng.SourceSheetID, err)
	}

	num, ok := byKind[workbook.ValNumberBetween]
	if !ok || num.Min != 1 || num.Max != 100 {
		t.Fatalf("number validation lost: %+v", num)
	}
	if num.ErrorMessage != "Число от 1 до 100" || num.ErrorTitle != "Диапазон" {
		t.Fatalf("validation error message lost: %+v", num)
	}

	txt, ok := byKind[workbook.ValTextLenMax]
	if !ok || txt.Max != 10 || !txt.AllowBlank || !txt.Strict {
		t.Fatalf("text length validation lost: %+v", txt)
	}
}
