package odsio

import (
	"archive/zip"
	"bytes"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestODS_WriteAndReadRoundtrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]
	sh.Name = "Отчёт"
	wb.Creator = "Иван Бухгалтер"

	boldStyle := wb.Styles.Intern(style.Style{
		Font:      style.Font{Bold: true, Italic: true, Color: "#1E3A8A", Size: 12},
		FillColor: "#DBEAFE",
		Align:     style.Alignment{Horizontal: style.HAlignCenter, WrapText: true},
	})

	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Показатель"))
	rec := sh.Grid.GetRecord(coord.CellRef{Row: 0, Col: 0})
	rec.StyleID = boldStyle
	sh.Grid.SetRecord(coord.CellRef{Row: 0, Col: 0}, rec)

	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("Значение"))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.String("Выручка"))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 1}, value.Number(1500.5))
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.String("Премия"))
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 1}, value.Number(499.5))
	sh.Grid.SetValue(coord.CellRef{Row: 3, Col: 0}, value.String("Итого"))
	rTot := sh.Grid.GetRecord(coord.CellRef{Row: 3, Col: 1})
	rTot.FormulaID = sh.InternFormula("=SUM(B2:B3)")
	sh.Grid.SetRecord(coord.CellRef{Row: 3, Col: 1}, rTot)

	sh.Grid.SetValue(coord.CellRef{Row: 4, Col: 0}, value.Bool(true))
	sh.Comments[coord.CellRef{Row: 1, Col: 1}] = "Проверено аудитором"
	sh.Merges = append(sh.Merges, coord.RangeRef{
		Start: coord.CellRef{Row: 5, Col: 0},
		End:   coord.CellRef{Row: 5, Col: 1},
	})
	sh.Grid.SetValue(coord.CellRef{Row: 5, Col: 0}, value.String("Подпись"))

	eng := dag.NewEngine(nil)
	eng.RecalcAll(wb)

	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatalf("Write ODS: %v", err)
	}

	// Verify ODF requirement: first ZIP entry is uncompressed mimetype
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	if len(zr.File) == 0 || zr.File[0].Name != "mimetype" || zr.File[0].Method != zip.Store {
		t.Fatalf("ODF spec violated: first entry must be uncompressed mimetype, got %+v", zr.File[0])
	}

	reopen, err := ReadBytes(buf.Bytes())
	if err != nil {
		t.Fatalf("ReadBytes ODS: %v", err)
	}
	if reopen.Creator != "Иван Бухгалтер" {
		t.Fatalf("creator lost: %q", reopen.Creator)
	}
	if len(reopen.Sheets) != 1 || reopen.Sheets[0].Name != "Отчёт" {
		t.Fatalf("unexpected sheets: %+v", reopen.Sheets)
	}
	rsh := reopen.Sheets[0]
	eng.RecalcAll(reopen)

	if got := rsh.ValueAt(coord.CellRef{Row: 3, Col: 1}).Num; got != 2000 {
		t.Fatalf("SUM formula expected 2000, got %.2f (formula=%q)", got, rsh.RawInputAt(coord.CellRef{Row: 3, Col: 1}))
	}
	if got := rsh.ValueAt(coord.CellRef{Row: 4, Col: 0}); got.Kind != value.KindBool || !got.Bool {
		t.Fatalf("bool cell lost: %+v", got)
	}
	if got := rsh.Comments[coord.CellRef{Row: 1, Col: 1}]; got != "Проверено аудитором" {
		t.Fatalf("comment lost: %q", got)
	}
	if len(rsh.Merges) != 1 || rsh.Merges[0].Start.Row != 5 || rsh.Merges[0].End.Col != 1 {
		t.Fatalf("merge lost: %+v", rsh.Merges)
	}
	a1Style := reopen.Styles.Get(rsh.Grid.GetRecord(coord.CellRef{Row: 0, Col: 0}).StyleID)
	if !a1Style.Font.Bold || !a1Style.Font.Italic || a1Style.FillColor != "#DBEAFE" {
		t.Fatalf("style lost on ODS round-trip: %+v", a1Style)
	}
}
