package app

import (
	"fmt"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/io/printio"
)

func TestWave7_Import1CBankStatementAndUndo(t *testing.T) {
	a := newTestApp(t)
	rawUTF := `1CClientBankExchange
ВерсияФормата=1.03
Кодировка=Windows
Отправитель=Банк Тест
ДатаНачала=01.11.2026
ДатаКонца=30.11.2026
РасчСчет=40702810100000012345
СекцияРасчСчет
РасчСчет=40702810100000012345
НачальныйОстаток=50000.00
ВсегоПоступило=120000.00
ВсегоСписано=30000.00
КонечныйОстаток=140000.00
КонецРасчСчет
СекцияДокумент=Платежное поручение
Номер=7
ДатаПоступило=05.11.2026
Сумма=120000.00
ПлательщикСчет=40702810900000099999
ПлательщикИНН=0077083893
Плательщик1=ООО "Ромашка"
ПолучательСчет=40702810100000012345
НазначениеПлатежа=Оплата по договору 12
КонецДокумента
СекцияДокумент=Платежное поручение
Номер=8
ДатаСписано=06.11.2026
Сумма=30000.00
ПлательщикСчет=40702810100000012345
ПолучательСчет=40702810500000055555
ПолучательИНН=7701234567
Получатель1=АО "Поставщик"
НазначениеПлатежа=Оплата услуг связи
КонецДокумента
КонецФайла
`
	winBytes, err := charmap.Windows1251.NewEncoder().Bytes([]byte(rawUTF))
	if err != nil {
		t.Fatalf("encode win1251: %v", err)
	}

	res, err := a.Import1CBankBytes(winBytes)
	if err != nil {
		t.Fatalf("Import1CBankBytes: %v", err)
	}
	if res.TransactionCount != 2 || res.TotalCredit != 120000 || res.TotalDebit != 30000 {
		t.Fatalf("unexpected bank import result: %+v", res)
	}
	sh, _ := a.wb.SheetByID(res.SheetID)
	// Row 4 is first transaction (headerRow=3), col 4 is Tax ID — leading zeros preserved!
	if got := sh.ValueAt(coord.CellRef{Row: 4, Col: 4}).DisplayString(); got != "0077083893" {
		t.Fatalf("expected leading-zero Tax ID 0077083893, got %q", got)
	}
	// Row 6 is totals row (=SUM(...))
	if got := sh.ValueAt(coord.CellRef{Row: 6, Col: 9}).Num; got != 120000 {
		t.Fatalf("expected credit SUM=120000, got %.2f", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 6, Col: 10}).Num; got != 30000 {
		t.Fatalf("expected debit SUM=30000, got %.2f", got)
	}

	// Single Undo removes the imported sheet
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	if len(a.GetWorkbookMeta().Sheets) != 1 {
		t.Fatalf("expected 1 sheet after Undo, got %d", len(a.GetWorkbookMeta().Sheets))
	}
}

func TestWave7_ReconcileSheets(t *testing.T) {
	a := newTestApp(t)
	// Reconciliation across two sheets
	leftSID := a.GetWorkbookMeta().Sheets[0].ID
	addResp, err := a.AddSheet("Partner")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	rightSID := addResp.Meta.ActiveSheetID

	for r, row := range [][]string{
		{"Key", "Document", "Name", "Amount"},
		{"ID-101", "INV-1", "Acme LLC", "10000"},
		{"ID-202", "INV-2", "Alpha Corp", "5000"},
	} {
		for c, v := range row {
			_, _ = a.SetCellInput(leftSID, int32(r), int32(c), v)
		}
	}
	for r, row := range [][]string{
		{"Key", "Document", "Name", "Amount"},
		{"ID-101", "INV-1", "LLC Acme", "10000"},
		{"ID-202", "INV-2", "Corp Alpha", "4500"},
		{"ID-999", "INV-3", "Gamma Inc", "1200"},
	} {
		for c, v := range row {
			_, _ = a.SetCellInput(rightSID, int32(r), int32(c), v)
		}
	}

	recRes, err := a.ReconcileSheets(dto.ReconcileRequest{
		LeftSheetID:    leftSID,
		RightSheetID:   rightSID,
		LeftKeyCol:     0,
		RightKeyCol:    0,
		LeftDocCol:     1,
		RightDocCol:    1,
		LeftNameCol:    2,
		RightNameCol:   2,
		LeftAmountCol:  3,
		RightAmountCol: 3,
		FuzzyThreshold: 0.80,
		Tolerance:      0.01,
	})
	if err != nil {
		t.Fatalf("ReconcileSheets: %v", err)
	}
	if recRes.MatchedCount != 1 || recRes.DiffCount != 1 || recRes.LeftOnlyCount != 0 || recRes.RightOnlyCount != 1 {
		t.Fatalf("unexpected reconcile counts: %+v", recRes)
	}
}

func TestWave7_PrintPageSubtotalsAndPageNumbers(t *testing.T) {
	a := newTestApp(t)
	sid := a.GetWorkbookMeta().ActiveSheetID
	_, _ = a.SetCellInput(sid, 0, 0, "No")
	_, _ = a.SetCellInput(sid, 0, 1, "Item")
	_, _ = a.SetCellInput(sid, 0, 2, "Amount")
	for r := int32(1); r <= 60; r++ {
		_, _ = a.SetCellInput(sid, r, 0, fmt.Sprintf("%d", r))
		_, _ = a.SetCellInput(sid, r, 1, "Item")
		_, _ = a.SetCellInput(sid, r, 2, "100")
	}

	html, err := a.ExportPrintHTMLWithOptions(sid, printio.PrintOptions{
		Landscape:       true,
		FitToPageWidth:  true,
		ShowGridlines:   true,
		RepeatHeaderRow: true,
		PageSubtotals:   true,
		PageNumbers:     true,
	})
	if err != nil {
		t.Fatalf("ExportPrintHTMLWithOptions: %v", err)
	}
	if !strings.Contains(html, "Subtotal per page") || !strings.Contains(html, "Page 1 of ") {
		t.Fatalf("expected subtotal & page numbering in print HTML")
	}
}
