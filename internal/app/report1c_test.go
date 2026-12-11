package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/value"
)

// A report saved from 1C as .xlsx: title, two-level merged header, amounts as text, totals.
func write1CReport(t *testing.T, path string) {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	s := "Sheet1"
	set := func(cell, v string) {
		if err := f.SetCellStr(s, cell, v); err != nil {
			t.Fatal(err)
		}
	}
	set("A1", "Анализ счёта 60 за март 2026 г.")
	set("A3", "Контрагент")
	set("B3", "Обороты")
	set("B4", "Дебет")
	set("C4", "Кредит")
	set("A5", "Альфа")
	set("B5", "1 500,00")
	set("C5", "250,50")
	set("A6", "Бета")
	set("C6", "10 000,00")
	set("A7", "Итого")
	set("B7", "1 500,00")
	set("C7", "10 250,50")
	for _, m := range [][2]string{{"A3", "A4"}, {"B3", "C3"}} {
		if err := f.MergeCell(s, m[0], m[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
}

func TestNormalize1CReportFromXLSX(t *testing.T) {
	a := newTestApp(t)
	path := filepath.Join(t.TempDir(), "zz_отчёт.xlsx")
	write1CReport(t, path)
	if _, err := a.OpenFile(path); err != nil {
		t.Fatal(err)
	}
	before := len(a.wb.Sheets)
	res, err := a.Normalize1CReport(dto.Report1CRequest{SheetID: a.wb.ActiveSheetID, DropTotals: true, DropEmptyCols: true, ConvertText: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Rows != 2 || res.Cols != 3 || res.TotalsDropped != 1 || res.HeaderRow != 3 || res.HeaderLines != 2 || res.Converted != 3 {
		t.Fatalf("result %+v", res)
	}
	sh := a.wb.Sheets[len(a.wb.Sheets)-1]
	if got := sh.ValueAt(cellRef(0, 2)).Str; got != "Обороты / Кредит" {
		t.Fatalf("header %q", got)
	}
	if v := sh.ValueAt(cellRef(2, 2)); v.Kind != value.KindNumber || v.Num != 10000 {
		t.Fatalf("amount %+v", v)
	}
	if sh.Freeze.Rows != 1 || sh.AutoFilterRange == nil {
		t.Fatal("header must be frozen and filtered")
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if len(a.wb.Sheets) != before {
		t.Fatal("undo must remove the table sheet")
	}

	mxl := filepath.Join(t.TempDir(), "zz.mxl")
	if err := os.WriteFile(mxl, []byte("MOXCEL"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.OpenFile(mxl); err == nil || !strings.Contains(err.Error(), "Сохранить как") {
		t.Fatalf("mxl error %v", err)
	}
}
