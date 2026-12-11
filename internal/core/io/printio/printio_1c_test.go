package printio

import (
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestRenderSheetHTML_OneCPageSubtotalsAndPageNumbers(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]
	sh.Name = "Ведомость"

	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("№"))
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("Контрагент"))
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 2}, value.String("Сумма"))

	// 60 rows -> spans multiple A4 portrait pages
	for r := int32(1); r <= 60; r++ {
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 0}, value.Number(float64(r)))
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 1}, value.String("ООО Контрагент"))
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 2}, value.Number(100))
	}

	html := RenderSheetHTMLWithOptions(wb, sh, PrintOptions{
		Landscape:       false,
		FitToPageWidth:  true,
		ShowGridlines:   true,
		RepeatHeaderRow: true,
		PageSubtotals:   true,
		OneCPageNumbers: true,
	})

	if !strings.Contains(html, "Итого по странице") {
		t.Fatalf("expected 1C page subtotal row in HTML")
	}
	if !strings.Contains(html, "Лист 1 из ") || !strings.Contains(html, "Лист 2 из ") {
		t.Fatalf("expected multi-page 'Лист N из M' footers in HTML")
	}
	if strings.Count(html, `class="og-page-subtotal"`) < 2 {
		t.Fatalf("expected at least 2 page subtotal rows across pages, got %d", strings.Count(html, `class="og-page-subtotal"`))
	}
}
