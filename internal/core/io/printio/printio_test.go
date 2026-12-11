package printio

import (
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestRenderSheetHTML(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Total"))
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.Number(1234.5))

	out := RenderSheetHTML(wb, sh)
	if !strings.Contains(out, "<td>Total</td>") || !strings.Contains(out, "1234.5") {
		t.Fatalf("unexpected print HTML: %s", out)
	}
}

func TestRenderSheetHTMLPageNumbersColBreaksAndCenterV(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	// 2 rows × 4 columns (A..D); TitleCols=[0,0], ColBreaks=[2] -> 2 pages: [A,B] and [A,C,D].
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Статья"))
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("Янв"))
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 2}, value.String("Фев"))
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 3}, value.String("Мар"))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.String("Альфа"))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 1}, value.Number(10))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 2}, value.Number(20))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 3}, value.Number(30))

	sh.PageHF.Footer = "&CСтр. &P из &N"
	sh.PageSetup = workbook.PageSetup{
		Custom:        true,
		Paper:         "A4",
		TitleCols:     &[2]int32{0, 0},
		ColBreaks:     []int32{2},
		CenterV:       true,
		PrintHeadings: true,
	}

	out := RenderSheetHTMLWithOptions(wb, sh, PrintOptions{ShowGridlines: true, RepeatHeaderRow: true})
	if strings.Count(out, "<table>") != 2 {
		t.Fatalf("expected 2 tables from ColBreaks=[2], got %d", strings.Count(out, "<table>"))
	}
	if strings.Count(out, "Альфа") != 2 {
		t.Fatalf("expected TitleCols A ('Альфа') repeated on both horizontal pages, got %d", strings.Count(out, "Альфа"))
	}
	if !strings.Contains(out, "og-center-v") || !strings.Contains(out, "justify-content: center") {
		t.Fatal("expected CenterV vertical centering CSS")
	}
	if !strings.Contains(out, "counter(page)") || !strings.Contains(out, "counter(pages)") {
		t.Fatal("expected @page margin box CSS counters for &P and &N")
	}
	if !strings.Contains(out, "Стр. 1 из 2") || !strings.Contains(out, "Стр. 2 из 2") {
		t.Fatalf("expected expanded screen preview page numbers 1/2 and 2/2")
	}
}

func TestRenderSheetHTMLSplitsIntoPaperPages(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Контрагент"))
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("Сумма"))
	for r := int32(1); r <= 120; r++ {
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 0}, value.String("Альфа"))
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 1}, value.Number(float64(r)))
	}
	opts := PrintOptions{ShowGridlines: true, RepeatHeaderRow: true, FitMode: "none"}

	portrait := RenderSheetHTMLWithOptions(wb, sh, opts)
	// A4 portrait, normal margins: 10.19in usable ≈ 978px at 20px rows → 46 data rows a page under
	// the repeated header, so 120 rows take 3 pages.
	if n := strings.Count(portrait, `<section class="og-page"`); n != 3 {
		t.Fatalf("portrait pages = %d, want 3", n)
	}
	if strings.Count(portrait, "Контрагент") != 3 {
		t.Fatal("header row must repeat on every page")
	}
	if strings.Contains(portrait, "<h2>") {
		t.Fatal("sheet name heading must not be printed")
	}
	if !strings.Contains(portrait, "width: 8.27in; height: 11.69in") {
		t.Fatal("screen preview must draw A4 portrait paper")
	}

	opts.Paper, opts.Landscape = "A3", true
	a3 := RenderSheetHTMLWithOptions(wb, sh, opts)
	if !strings.Contains(a3, "width: 16.54in; height: 11.69in") || !strings.Contains(a3, "size: A3 landscape") {
		t.Fatal("paper override must give A3 landscape")
	}

	opts.FitMode = "page"
	if n := strings.Count(RenderSheetHTMLWithOptions(wb, sh, opts), `<section class="og-page"`); n != 1 {
		t.Fatalf("fit to one page gave %d pages", n)
	}

	empty := workbook.New()
	if n := strings.Count(RenderSheetHTMLWithOptions(empty, empty.ActiveSheet(), DefaultPrintOptions()), `<section class="og-page"`); n != 1 {
		t.Fatalf("empty sheet pages = %d, want 1", n)
	}
}
