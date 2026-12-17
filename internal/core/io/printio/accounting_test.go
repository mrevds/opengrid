package printio

import (
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestPrintHTMLAccountingFormat(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]

	usdSid := wb.Styles.Intern(style.Style{
		NumFmt: `_($* #,##0.00_);_($* (#,##0.00);_($* "-"??_);_(@_)`,
	})
	rubSid := wb.Styles.Intern(style.Style{
		NumFmt: `_-* #,##0.00\ [$₽-419]_-;_-* \-#,##0.00\ [$₽-419]_-;_-* "-"\ [$₽-419]_-;_-@_-`,
	})

	setCell := func(r, c int32, v value.Value, sid uint32) {
		var rec storage.CellRecord
		sh.Grid.ApplyValue(&rec, v)
		rec.StyleID = sid
		sh.Grid.SetRecord(coord.CellRef{Row: r, Col: c}, rec)
	}

	setCell(0, 0, value.Number(1234.5), usdSid)
	setCell(1, 0, value.Number(-1234.5), usdSid)
	setCell(2, 0, value.Number(0), usdSid)
	setCell(3, 0, value.Number(500), rubSid)

	htmlOut := RenderSheetHTML(wb, sh)
	for _, want := range []string{
		`.og-acc { display: inline-flex; justify-content: space-between;`,
		`.og-pad { visibility: hidden;`,
		`<span class="og-acc"><span><span class="og-pad">(</span>$</span><span>1,234.50<span class="og-pad">)</span></span></span>`,
		`<span class="og-acc"><span><span class="og-pad">(</span>$</span><span>(1,234.50)</span></span>`,
		`<span class="og-acc"><span><span class="og-pad">(</span>$</span><span>-<span class="og-pad">00)</span></span></span>`,
		`500,00 ₽`,
	} {
		if !strings.Contains(htmlOut, want) {
			t.Fatalf("print HTML missing %q\nHTML:\n%s", want, htmlOut)
		}
	}
}
