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
