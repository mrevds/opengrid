package app

import (
	"path/filepath"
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
	// Row 4 is first transaction (headerRow=3), col 4 is INN — leading zeros preserved!
	if got := sh.ValueAt(coord.CellRef{Row: 4, Col: 4}).DisplayString(); got != "0077083893" {
		t.Fatalf("expected leading-zero INN 0077083893, got %q", got)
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

func TestWave7_ImportEDOXMLAndReconcile(t *testing.T) {
	a := newTestApp(t)
	upd := `<?xml version="1.0" encoding="UTF-8"?>
<Файл ВерсФорм="5.01">
  <Документ КНД="1115131" Функция="СЧФДОП">
    <СвСчФакт НомерСчФ="УПД-99" ДатаСчФ="12.11.2026" КодОКВ="643">
      <СвПрод><ИдСв><СвЮЛУч НаимОрг="ООО Поставщик" ИННЮЛ="7701112233" КПП="770101001"/></ИдСв></СвПрод>
      <СвПокуп><ИдСв><СвЮЛУч НаимОрг="ООО Покупатель" ИННЮЛ="7704445566" КПП="770401001"/></ИдСв></СвПокуп>
    </СвСчФакт>
    <ТаблСчФакт>
      <СведТов НомСтр="1" НаимТов="Монитор 27" ОКЕИ_Тов="796" КолТов="2" ЦенаТов="15000" СтТовБезНДС="30000" НалСт="20%" СтТовУчНал="36000">
        <СумНал><СумНал>6000</СумНал></СумНал>
      </СведТов>
    </ТаблСчФакт>
  </Документ>
</Файл>`

	edoRes, err := a.ImportEDOXMLBytes([]byte(upd))
	if err != nil {
		t.Fatalf("ImportEDOXMLBytes: %v", err)
	}
	if edoRes.ItemCount != 1 || edoRes.Total != 36000 || !strings.Contains(edoRes.DocKind, "УПД") {
		t.Fatalf("unexpected EDO import: %+v", edoRes)
	}

	// Reconciliation across two sheets
	leftSID := a.GetWorkbookMeta().Sheets[0].ID
	addResp, err := a.AddSheet("Контрагент")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	rightSID := addResp.Meta.ActiveSheetID

	for r, row := range [][]string{
		{"ИНН", "Документ", "Контрагент", "Сумма"},
		{"7701112233", "УПД-1", `ООО "Ромашка"`, "10000"},
		{"7702223344", "УПД-2", `АО "Вектор"`, "5000"},
	} {
		for c, v := range row {
			_, _ = a.SetCellInput(leftSID, int32(r), int32(c), v)
		}
	}
	for r, row := range [][]string{
		{"ИНН", "Документ", "Контрагент", "Сумма"},
		{"7701112233", "УПД-1", "Ромашка ООО", "10000"},
		{"7702223344", "УПД-2", "Вектор АО", "4500"},
		{"7709998877", "УПД-3", "ООО Новичок", "1200"},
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

func TestWave7_AccountingTemplatesAndPrint1C(t *testing.T) {
	a := newTestApp(t)
	list := a.ListAccountingTemplates()
	if len(list) != 6 {
		t.Fatalf("expected 6 templates, got %d", len(list))
	}
	for _, tpl := range list {
		if _, err := a.InsertAccountingTemplate(tpl.ID); err != nil {
			t.Fatalf("InsertAccountingTemplate(%s): %v", tpl.ID, err)
		}
	}

	// Verify ОСВ control formula evaluated to "Баланс сходится"
	osvSh, err := a.wb.SheetByName("ОСВ")
	if err != nil {
		t.Fatalf("ОСВ sheet not found: %v", err)
	}
	if got := osvSh.ValueAt(coord.CellRef{Row: 17, Col: 2}).DisplayString(); got != "Баланс сходится" {
		t.Fatalf("expected ОСВ control check 'Баланс сходится', got %q", got)
	}

	// Verify 1C print HTML on ОСВ
	html, err := a.ExportPrintHTMLWithOptions(osvSh.ID, printio.PrintOptions{
		Landscape:       true,
		FitToPageWidth:  true,
		ShowGridlines:   true,
		RepeatHeaderRow: true,
		PageSubtotals:   true,
		OneCPageNumbers: true,
	})
	if err != nil {
		t.Fatalf("ExportPrintHTMLWithOptions: %v", err)
	}
	if !strings.Contains(html, "Итого по странице") || !strings.Contains(html, "Лист 1 из ") {
		t.Fatalf("expected 1C subtotal & page numbering in print HTML")
	}

	// Verify all 6 template sheets round-trip through .xlsx cleanly
	p := filepath.Join(t.TempDir(), "wave7_templates.xlsx")
	if _, err := a.SaveFile(p); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	b := newTestApp(t)
	if _, err := b.OpenFile(p); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if len(b.GetWorkbookMeta().Sheets) != 7 {
		t.Fatalf("expected 7 sheets (Sheet1 + 6 templates) after reopen, got %d", len(b.GetWorkbookMeta().Sheets))
	}
}
