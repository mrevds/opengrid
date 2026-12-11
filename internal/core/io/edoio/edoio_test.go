package edoio

import (
	"testing"

	"golang.org/x/text/encoding/charmap"
)

const sampleUPDXML = `<?xml version="1.0" encoding="windows-1251"?>
<Файл ИдФайл="ON_NSCHFDOPPR_2BM-1_2BM-2_20261110_test" ВерсФорм="5.01">
  <Документ КНД="1115131" Функция="СЧФДОП">
    <СвСчФакт НомерСчФ="УПД-0042" ДатаСчФ="10.11.2026" КодОКВ="643">
      <СвПрод>
        <ИдСв>
          <СвЮЛУч НаимОрг="ООО &quot;Поставщик Плюс&quot;" ИННЮЛ="7701234567" КПП="770101001"/>
        </ИдСв>
      </СвПрод>
      <СвПокуп>
        <ИдСв>
          <СвЮЛУч НаимОрг="АО &quot;Покупатель&quot;" ИННЮЛ="0077098765" КПП="770901001"/>
        </ИдСв>
      </СвПокуп>
    </СвСчФакт>
    <ТаблСчФакт>
      <СведТов НомСтр="1" НаимТов="Бумага офисная A4" ОКЕИ_Тов="796" КолТов="10" ЦенаТов="500.00" СтТовБезНДС="5000.00" НалСт="20%" СтТовУчНал="6000.00">
        <СумНал><СумНал>1000.00</СумНал></СумНал>
        <ДопСведТов НаимЕдИзм="пач"/>
      </СведТов>
      <СведТов НомСтр="2" НаимТов="Доставка по городу" ОКЕИ_Тов="796" КолТов="1" ЦенаТов="1000.00" СтТовБезНДС="1000.00" НалСт="без НДС" СтТовУчНал="1000.00">
        <СумНал><БезНДС>без НДС</БезНДС></СумНал>
      </СведТов>
      <ВсегоОпл СтТовБезНДСВсего="6000.00" СтТовУчНалВсего="7000.00">
        <СумНалВсего><СумНал>1000.00</СумНал></СумНалВсего>
      </ВсегоОпл>
    </ТаблСчФакт>
  </Документ>
</Файл>
`

const sampleActXML = `<?xml version="1.0" encoding="UTF-8"?>
<Файл ВерсФорм="5.52">
  <Документ КНД="1175012">
    <СвАкт НомДок="АКТ-17" ДатаДок="15.11.2026">
      <Исполнитель>
        <СвИП ИННФЛ="772800112233"><ФИО Фамилия="Петров" Имя="Иван" Отчество="Сергеевич"/></СвИП>
      </Исполнитель>
      <Заказчик>
        <СвЮЛ НаимОрг="ООО Вектор" ИННЮЛ="7705556677" КПП="770501001"/>
      </Заказчик>
    </СвАкт>
    <ОписРабот НомПп="1" НаимРаб="Консультация по бухучёту" ЕдИзм="час" Количество="4" Цена="2500" СуммаБезНДС="10000" СтавкаНДС="без НДС" Сумма="10000"/>
  </Документ>
</Файл>
`

func TestParse_UPDWindows1251(t *testing.T) {
	winBytes, err := charmap.Windows1251.NewEncoder().Bytes([]byte(sampleUPDXML))
	if err != nil {
		t.Fatalf("encode win1251: %v", err)
	}
	doc, err := Parse(winBytes)
	if err != nil {
		t.Fatalf("Parse(UPD): %v", err)
	}
	if doc.DocKind != "УПД (СЧФДОП)" || doc.DocNumber != "УПД-0042" || doc.DocDate != "10.11.2026" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.Seller.INN != "7701234567" || doc.Buyer.INN != "0077098765" {
		t.Fatalf("unexpected parties: seller=%+v buyer=%+v", doc.Seller, doc.Buyer)
	}
	if len(doc.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(doc.Items))
	}
	if doc.Items[0].Unit != "пач" || doc.Items[0].VATSum != 1000 || doc.Items[0].SumTotal != 6000 {
		t.Fatalf("unexpected item[0]: %+v", doc.Items[0])
	}
	if doc.TotalNoVAT != 6000 || doc.TotalVAT != 1000 || doc.TotalWithVAT != 7000 {
		t.Fatalf("unexpected totals: noVAT=%.2f vat=%.2f total=%.2f", doc.TotalNoVAT, doc.TotalVAT, doc.TotalWithVAT)
	}
}

func TestParse_ActUTF8(t *testing.T) {
	doc, err := Parse([]byte(sampleActXML))
	if err != nil {
		t.Fatalf("Parse(Act): %v", err)
	}
	if doc.DocKind != "Акт выполненных работ" || doc.DocNumber != "АКТ-17" {
		t.Fatalf("unexpected act header: %+v", doc)
	}
	if doc.Seller.Name != "ИП Петров Иван Сергеевич" || doc.Buyer.Name != "ООО Вектор" {
		t.Fatalf("unexpected act parties: seller=%+v buyer=%+v", doc.Seller, doc.Buyer)
	}
	if len(doc.Items) != 1 || doc.TotalWithVAT != 10000 {
		t.Fatalf("unexpected act items/totals: %+v", doc)
	}
}
