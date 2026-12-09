package printio

import (
	"strings"
	"testing"
	"time"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestRenderHeaderFooterCodes(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 5, 0, 0, time.UTC)
	got := RenderHeaderFooter(`&L&"Arial,Bold"&14ООО Ромашка&CОтчёт && итоги&RЛист &P из &N, &D &T &A &F`, "Касса", "/tmp/книга.xlsx", now)
	want := [3]string{"ООО Ромашка", "Отчёт & итоги", "Лист  из , 10.12.2026 09:05 Касса книга.xlsx"}
	if got == nil || *got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if RenderHeaderFooter("  ", "x", "", now) != nil {
		t.Error("blank code must render nothing")
	}
	if got := RenderHeaderFooter("Итого", "x", "", now); got == nil || got[1] != "Итого" {
		t.Errorf("text without section goes to the centre, got %q", got)
	}
}

func TestPrintHTMLShowsHeaderAndFooter(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]
	sh.Grid.SetValue(coord.CellRef{}, value.String("x"))
	sh.PageHF = workbook.PageHeaderFooter{Header: "&LООО Ромашка", Footer: "&RПодпись"}
	out := RenderSheetHTML(wb, sh)
	for _, s := range []string{"og-hf-top", "ООО Ромашка", "og-hf-bottom", "Подпись"} {
		if !strings.Contains(out, s) {
			t.Errorf("print HTML lacks %q", s)
		}
	}
}
