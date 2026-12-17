// Package bankio parses Russian 1CClientBankExchange bank statements into structured transactions.
package bankio

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// AccountSummary holds opening/closing balances from СекцияРасчСчет.
type AccountSummary struct {
	Account        string  `json:"account"`
	DateFrom       string  `json:"dateFrom"`
	DateTo         string  `json:"dateTo"`
	OpeningBalance float64 `json:"openingBalance"`
	TotalCredit    float64 `json:"totalCredit"`
	TotalDebit     float64 `json:"totalDebit"`
	ClosingBalance float64 `json:"closingBalance"`
}

// Transaction represents one parsed payment order / bank document from СекцияДокумент.
type Transaction struct {
	DocType         string  `json:"docType"`
	Number          string  `json:"number"`
	Date            string  `json:"date"`
	Counterparty    string  `json:"counterparty"`
	INN             string  `json:"inn"`
	KPP             string  `json:"kpp"`
	Account         string  `json:"account"`
	BIK             string  `json:"bik"`
	Bank            string  `json:"bank"`
	Purpose         string  `json:"purpose"`
	Credit          float64 `json:"credit"` // Приход (incoming)
	Debit           float64 `json:"debit"`  // Расход (outgoing)
	OwnAccount      string  `json:"ownAccount"`
	DirectionSource string  `json:"-"`
}

// Statement is the complete parsed 1CClientBankExchange file.
type Statement struct {
	FormatVersion string           `json:"formatVersion"`
	Sender        string           `json:"sender"`
	DateFrom      string           `json:"dateFrom"`
	DateTo        string           `json:"dateTo"`
	Accounts      []AccountSummary `json:"accounts"`
	Transactions  []Transaction    `json:"transactions"`
}

// Parse decodes and parses a 1CClientBankExchange text file (Windows-1251, CP866, or UTF-8).
func Parse(raw []byte) (*Statement, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("empty bank statement file")
	}
	text := decodeBankText(raw)
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")

	headerFound := false
	for _, ln := range lines {
		t := strings.TrimSpace(strings.TrimPrefix(ln, "\ufeff"))
		if t == "" {
			continue
		}
		if strings.EqualFold(t, "1CClientBankExchange") {
			headerFound = true
		}
		break
	}
	if !headerFound {
		return nil, fmt.Errorf("file does not start with 1CClientBankExchange header")
	}

	st := &Statement{}
	ownAccounts := map[string]bool{}

	type rawDoc struct {
		docType string
		kv      map[string]string
	}
	var rawDocs []rawDoc

	mode := "header"
	var curAcc AccountSummary
	var curDoc rawDoc

	for _, rawLine := range lines {
		line := strings.TrimSpace(strings.TrimPrefix(rawLine, "\ufeff"))
		if line == "" {
			continue
		}
		switch {
		case strings.EqualFold(line, "КонецФайла"):
			mode = "eof"
			continue
		case strings.EqualFold(line, "СекцияРасчСчет"):
			mode = "account"
			curAcc = AccountSummary{}
			continue
		case strings.EqualFold(line, "КонецРасчСчет"):
			if curAcc.Account != "" {
				ownAccounts[curAcc.Account] = true
			}
			st.Accounts = append(st.Accounts, curAcc)
			mode = "header"
			continue
		case strings.HasPrefix(line, "СекцияДокумент="):
			mode = "doc"
			curDoc = rawDoc{
				docType: strings.TrimSpace(strings.TrimPrefix(line, "СекцияДокумент=")),
				kv:      make(map[string]string),
			}
			continue
		case strings.EqualFold(line, "КонецДокумента"):
			if mode == "doc" {
				rawDocs = append(rawDocs, curDoc)
			}
			mode = "header"
			continue
		}

		if mode == "eof" {
			break
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		k := strings.TrimSpace(line[:eq])
		v := strings.TrimSpace(line[eq+1:])

		switch mode {
		case "header":
			switch k {
			case "ВерсияФормата":
				st.FormatVersion = v
			case "Отправитель":
				st.Sender = v
			case "ДатаНачала":
				st.DateFrom = v
			case "ДатаКонца":
				st.DateTo = v
			case "РасчСчет":
				if v != "" {
					ownAccounts[v] = true
				}
			}
		case "account":
			switch k {
			case "РасчСчет":
				curAcc.Account = v
			case "ДатаНачала":
				curAcc.DateFrom = v
			case "ДатаКонца":
				curAcc.DateTo = v
			case "НачальныйОстаток":
				curAcc.OpeningBalance = parseAmount(v)
			case "ВсегоПоступило":
				curAcc.TotalCredit = parseAmount(v)
			case "ВсегоСписано":
				curAcc.TotalDebit = parseAmount(v)
			case "КонечныйОстаток":
				curAcc.ClosingBalance = parseAmount(v)
			}
		case "doc":
			curDoc.kv[k] = v
		}
	}

	for _, rd := range rawDocs {
		kv := rd.kv
		amount := parseAmount(kv["Сумма"])
		payerAcc := kv["ПлательщикСчет"]
		if payerAcc == "" {
			payerAcc = kv["ПлательщикРасчСчет"]
		}
		recAcc := kv["ПолучательСчет"]
		if recAcc == "" {
			recAcc = kv["ПолучательРасчСчет"]
		}

		// Determine direction: incoming (credit) vs outgoing (debit).
		incoming := false
		switch {
		case recAcc != "" && ownAccounts[recAcc] && !ownAccounts[payerAcc]:
			incoming = true
		case payerAcc != "" && ownAccounts[payerAcc] && !ownAccounts[recAcc]:
			incoming = false
		case kv["ДатаПоступило"] != "" && kv["ДатаСписано"] == "":
			incoming = true
		case kv["ДатаСписано"] != "" && kv["ДатаПоступило"] == "":
			incoming = false
		}

		tx := Transaction{
			DocType: rd.docType,
			Number:  kv["Номер"],
			Date:    firstNonEmpty(kv["ДатаПоступило"], kv["ДатаСписано"], kv["Дата"]),
			Purpose: kv["НазначениеПлатежа"],
		}
		if incoming {
			tx.Credit = amount
			tx.OwnAccount = recAcc
			tx.Counterparty = firstNonEmpty(kv["Плательщик1"], kv["Плательщик"])
			tx.INN = kv["ПлательщикИНН"]
			tx.KPP = kv["ПлательщикКПП"]
			tx.Account = payerAcc
			tx.BIK = kv["ПлательщикБИК"]
			tx.Bank = firstNonEmpty(kv["ПлательщикБанк1"], kv["ПлательщикБанк"])
		} else {
			tx.Debit = amount
			tx.OwnAccount = payerAcc
			tx.Counterparty = firstNonEmpty(kv["Получатель1"], kv["Получатель"])
			tx.INN = kv["ПолучательИНН"]
			tx.KPP = kv["ПолучательКПП"]
			tx.Account = recAcc
			tx.BIK = kv["ПолучательБИК"]
			tx.Bank = firstNonEmpty(kv["ПолучательБанк1"], kv["ПолучательБанк"])
		}
		st.Transactions = append(st.Transactions, tx)
	}
	return st, nil
}

func decodeBankText(raw []byte) string {
	// Strip UTF-8 BOM if present.
	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		return string(raw[3:])
	}
	// Check explicit Кодировка header in ASCII/UTF-8 or Windows-1251 bytes.
	head := raw
	if len(head) > 512 {
		head = head[:512]
	}
	if utf8.Valid(raw) && !bytes.Contains(head, []byte("=Windows")) && !bytes.Contains(head, []byte("=DOS")) {
		return string(raw)
	}
	if bytes.Contains(head, []byte("=DOS")) {
		if dec, err := charmap.CodePage866.NewDecoder().Bytes(raw); err == nil {
			return string(dec)
		}
	}
	if dec, err := charmap.Windows1251.NewDecoder().Bytes(raw); err == nil {
		return string(dec)
	}
	return string(raw)
}

func parseAmount(s string) float64 {
	clean := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), ",", "."))
	if clean == "" {
		return 0
	}
	v, err := strconv.ParseFloat(clean, 64)
	if err != nil {
		return 0
	}
	return v
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
