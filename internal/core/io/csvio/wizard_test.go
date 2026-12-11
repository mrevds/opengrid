package csvio

import (
	"math"
	"testing"

	"golang.org/x/text/encoding/charmap"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestWizard_CP1251SkipRowsSuggestTextAndPopulate(t *testing.T) {
	// Synthetic export with 2 preamble lines, semicolon delimiter, leading-zero INN and 20-digit account.
	utf8Text := "Выгрузка из учётной системы\r\n" +
		"Период: 01.01.2025 - 31.01.2025\r\n" +
		"Контрагент;ИНН;Счёт;Служебное;Дата;Сумма\r\n" +
		"ООО Альфа;0077012345;40702810900000012345;игнор;15.01.2025;12 345,67\r\n" +
		"ООО Бета;044525225;40702810100000098765;игнор;20.01.2025;1 500,50\r\n"

	cp1251Bytes, err := charmap.Windows1251.NewEncoder().Bytes([]byte(utf8Text))
	if err != nil {
		t.Fatalf("encode cp1251: %v", err)
	}

	prev, err := Preview(cp1251Bytes, WizardOptions{
		Encoding:  EncodingAuto,
		Delimiter: 0,
		SkipRows:  2,
		HasHeader: true,
	}, 10)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if prev.DetectedEncoding != EncodingCP1251 {
		t.Fatalf("DetectedEncoding = %q, want %q", prev.DetectedEncoding, EncodingCP1251)
	}
	if prev.DetectedDelimiter != ';' {
		t.Fatalf("DetectedDelimiter = %q, want ';'", prev.DetectedDelimiter)
	}
	if prev.TotalRows != 3 || prev.NumCols != 6 {
		t.Fatalf("TotalRows=%d NumCols=%d, want 3, 6", prev.TotalRows, prev.NumCols)
	}
	// Columns 1 (ИНН with leading zero) and 2 (20-digit Счёт) must be suggested as ColText!
	if prev.SuggestedTypes[1] != ColText || prev.SuggestedTypes[2] != ColText {
		t.Fatalf("SuggestedTypes = %v, want ColText at cols 1 and 2", prev.SuggestedTypes)
	}
	if prev.DisplayRows[1][1] != "0077012345" || prev.DisplayRows[1][2] != "40702810900000012345" {
		t.Fatalf("leading zeros / digits lost in preview: %v", prev.DisplayRows[1])
	}

	// Populate a workbook skipping column 3 ("Служебное"), forcing Text on cols 1..2, Date on col 4, Number on col 5.
	wb := workbook.New()
	sh := wb.ActiveSheet()
	rows, cols, err := PopulateSheet(wb, sh, 0, 0, cp1251Bytes, WizardOptions{
		Encoding:    EncodingCP1251,
		Delimiter:   ';',
		SkipRows:    2,
		DecimalSep:  ',',
		HasHeader:   true,
		ColumnTypes: []ColumnType{ColText, ColText, ColText, ColSkip, ColDate, ColNumber},
	})
	if err != nil {
		t.Fatalf("PopulateSheet: %v", err)
	}
	if rows != 3 || cols != 5 {
		t.Fatalf("written rows=%d cols=%d, want 3, 5", rows, cols)
	}

	// Row 0 headers (bold), column 3 skipped so "Дата" moved to col 3 and "Сумма" to col 4.
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 3}); got != value.String("Дата") {
		t.Fatalf("header col 3 = %+v, want Дата", got)
	}
	if !wb.Styles.Get(sh.Grid.GetRecord(coord.CellRef{Row: 0, Col: 0}).StyleID).Font.Bold {
		t.Error("expected bold header row")
	}

	// Leading-zero INN and 20-digit account stored as exact KindString with "@" format.
	innRef := coord.CellRef{Row: 1, Col: 1}
	accRef := coord.CellRef{Row: 1, Col: 2}
	if got := sh.ValueAt(innRef); got.Kind != value.KindString || got.Str != "0077012345" {
		t.Fatalf("INN = %+v, want string 0077012345", got)
	}
	if fmtCode := wb.Styles.Get(sh.Grid.GetRecord(innRef).StyleID).NumFmt; fmtCode != "@" {
		t.Fatalf("INN NumFmt = %q, want '@'", fmtCode)
	}
	if got := sh.ValueAt(accRef); got.Kind != value.KindString || got.Str != "40702810900000012345" {
		t.Fatalf("Account = %+v, want exact 20-digit string", got)
	}

	// Date column parsed as Excel date serial with date format.
	dateRef := coord.CellRef{Row: 1, Col: 3}
	if got := sh.ValueAt(dateRef); got.Kind != value.KindNumber {
		t.Fatalf("Date = %+v, want number serial", got)
	}
	if fmtCode := wb.Styles.Get(sh.Grid.GetRecord(dateRef).StyleID).NumFmt; fmtCode == "" || fmtCode == "@" {
		t.Fatalf("Date NumFmt = %q, want date format", fmtCode)
	}

	// Number column with space thousands and comma decimal parsed as 12345.67.
	sumRef := coord.CellRef{Row: 1, Col: 4}
	if got := sh.ValueAt(sumRef); got.Kind != value.KindNumber || math.Abs(got.Num-12345.67) > 1e-9 {
		t.Fatalf("Sum = %+v, want 12345.67", got)
	}
}

func TestWizard_Errors(t *testing.T) {
	data := []byte("A,B\n1,2\n")
	if _, err := Preview(data, WizardOptions{SkipRows: -1}, 10); err == nil {
		t.Error("expected error for negative SkipRows")
	}
	if _, _, _, err := ParseAll(data, WizardOptions{SkipRows: 5}); err == nil {
		t.Error("expected error when all rows skipped")
	}
	if _, _, _, err := ParseAll(data, WizardOptions{ColumnTypes: []ColumnType{ColSkip, ColSkip}}); err == nil {
		t.Error("expected error when all columns skipped")
	}
}
