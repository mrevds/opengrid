package bankio

import (
	"testing"

	"golang.org/x/text/encoding/charmap"
)

const sample1CStatement = `1CClientBankExchange
ВерсияФормата=1.03
Кодировка=Windows
Отправитель=Тестовый Банк
ДатаНачала=01.11.2026
ДатаКонца=30.11.2026
РасчСчет=40702810100000012345
СекцияРасчСчет
ДатаНачала=01.11.2026
ДатаКонца=30.11.2026
РасчСчет=40702810100000012345
НачальныйОстаток=100000.00
ВсегоПоступило=250000.50
ВсегоСписано=75000.00
КонечныйОстаток=275000.50
КонецРасчСчет
СекцияДокумент=Платежное поручение
Номер=101
Дата=05.11.2026
Сумма=250000.50
ДатаПоступило=05.11.2026
ПлательщикСчет=40702810900000099999
ПлательщикИНН=7707083893
ПлательщикКПП=770701001
Плательщик1=ООО "Ромашка"
ПлательщикБИК=044525225
ПлательщикБанк1=ПАО Сбербанк
ПолучательСчет=40702810100000012345
ПолучательИНН=7712345678
Получатель1=ООО "Наша Компания"
НазначениеПлатежа=Оплата по счету №15 от 01.11.2026, в т.ч. НДС 20%
КонецДокумента
СекцияДокумент=Платежное поручение
Номер=42
Дата=10.11.2026
Сумма=75000.00
ДатаСписано=10.11.2026
ПлательщикСчет=40702810100000012345
ПлательщикИНН=7712345678
Плательщик1=ООО "Наша Компания"
ПолучательСчет=40702810500000055555
ПолучательИНН=0077012345
ПолучательКПП=770101001
Получатель1=АО "Поставщик"
ПолучательБИК=044525999
НазначениеПлатежа=Аренда офиса за ноябрь 2026, без НДС
КонецДокумента
КонецФайла
`

func TestParse_Windows1251AndDirections(t *testing.T) {
	winBytes, err := charmap.Windows1251.NewEncoder().Bytes([]byte(sample1CStatement))
	if err != nil {
		t.Fatalf("encode win1251: %v", err)
	}

	st, err := Parse(winBytes)
	if err != nil {
		t.Fatalf("Parse(win1251): %v", err)
	}
	if st.FormatVersion != "1.03" || st.Sender != "Тестовый Банк" {
		t.Fatalf("unexpected header: %+v", st)
	}
	if len(st.Accounts) != 1 || st.Accounts[0].OpeningBalance != 100000 || st.Accounts[0].ClosingBalance != 275000.5 {
		t.Fatalf("unexpected accounts: %+v", st.Accounts)
	}
	if len(st.Transactions) != 2 {
		t.Fatalf("expected 2 transactions, got %d", len(st.Transactions))
	}

	in := st.Transactions[0]
	if in.Credit != 250000.5 || in.Debit != 0 {
		t.Fatalf("tx[0] expected credit=250000.5 debit=0, got %+v", in)
	}
	if in.Counterparty != `ООО "Ромашка"` || in.INN != "7707083893" || in.BIK != "044525225" {
		t.Fatalf("tx[0] counterparty mismatch: %+v", in)
	}

	out := st.Transactions[1]
	if out.Debit != 75000 || out.Credit != 0 {
		t.Fatalf("tx[1] expected debit=75000 credit=0, got %+v", out)
	}
	if out.Counterparty != `АО "Поставщик"` || out.INN != "0077012345" {
		t.Fatalf("tx[1] counterparty/leading-zero INN mismatch: %+v", out)
	}
}

func TestParse_InvalidHeader(t *testing.T) {
	if _, err := Parse([]byte("not a bank statement")); err == nil {
		t.Fatalf("expected error on invalid header")
	}
}
