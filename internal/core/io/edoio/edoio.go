// Package edoio parses Russian EDO XML primary accounting documents (УПД, Счёт-фактура, Акт)
// conforming to FNS XML schemas (UTF-8 and Windows-1251).
package edoio

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

// Party holds seller or buyer identification extracted from EDO XML.
type Party struct {
	Name string `json:"name"`
	INN  string `json:"inn"`
	KPP  string `json:"kpp"`
}

// LineItem represents one product or service row in the EDO XML document.
type LineItem struct {
	LineNo   int     `json:"lineNo"`
	Name     string  `json:"name"`
	Unit     string  `json:"unit"`
	Qty      float64 `json:"qty"`
	Price    float64 `json:"price"`
	SumNoVAT float64 `json:"sumNoVat"`
	VATRate  string  `json:"vatRate"`
	VATSum   float64 `json:"vatSum"`
	SumTotal float64 `json:"sumTotal"`
}

// Document represents a parsed Russian EDO XML document (УПД / Счёт-фактура / Акт).
type Document struct {
	DocKind      string     `json:"docKind"`
	KND          string     `json:"knd"`
	Function     string     `json:"function"`
	DocNumber    string     `json:"docNumber"`
	DocDate      string     `json:"docDate"`
	Currency     string     `json:"currency"`
	Seller       Party      `json:"seller"`
	Buyer        Party      `json:"buyer"`
	Items        []LineItem `json:"items"`
	TotalNoVAT   float64    `json:"totalNoVat"`
	TotalVAT     float64    `json:"totalVat"`
	TotalWithVAT float64    `json:"totalWithVat"`
}

// Parse decodes an EDO XML file (Windows-1251 or UTF-8) into a structured Document.
func Parse(raw []byte) (*Document, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("пустой XML-файл ЭДО")
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		cs := strings.ToLower(strings.TrimSpace(charset))
		switch cs {
		case "windows-1251", "cp1251", "win-1251":
			return charmap.Windows1251.NewDecoder().Reader(input), nil
		case "cp866", "ibm866":
			return charmap.CodePage866.NewDecoder().Reader(input), nil
		case "utf-8", "utf8", "":
			return input, nil
		default:
			return input, nil
		}
	}

	doc := &Document{Currency: "RUB"}
	var stack []string
	var curParty *Party
	var curItem *LineItem
	inVATSum := false
	inTotalVAT := false
	isDocumentXML := false

	attrMap := func(attrs []xml.Attr) map[string]string {
		m := make(map[string]string, len(attrs))
		for _, a := range attrs {
			m[a.Name.Local] = strings.TrimSpace(a.Value)
		}
		return m
	}

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("ошибка разбора XML ЭДО: %w", err)
		}

		switch el := tok.(type) {
		case xml.StartElement:
			name := el.Name.Local
			stack = append(stack, name)
			attrs := attrMap(el.Attr)

			switch name {
			case "Документ":
				isDocumentXML = true
				if v := attrs["КНД"]; v != "" {
					doc.KND = v
				}
				if v := attrs["Функция"]; v != "" {
					doc.Function = v
				}
				doc.DocKind = classifyDocKind(doc.KND, doc.Function, attrs["ПоФактХЖ"], attrs["НаимДокОпр"])

			case "СвСчФакт":
				isDocumentXML = true
				doc.DocNumber = firstNonEmpty(attrs["НомерСчФ"], attrs["НомерДок"], doc.DocNumber)
				doc.DocDate = firstNonEmpty(attrs["ДатаСчФ"], attrs["ДатаДок"], doc.DocDate)
				if cur := attrs["КодОКВ"]; cur != "" {
					doc.Currency = mapOKVCurrency(cur)
				}
				if doc.DocKind == "" {
					doc.DocKind = "УПД / Счёт-фактура"
				}

			case "СвДокПрПер", "СвАкт", "СвДокПрУсл", "СвПер":
				isDocumentXML = true
				doc.DocNumber = firstNonEmpty(attrs["НомДок"], attrs["НомерДок"], attrs["НомАкт"], doc.DocNumber)
				doc.DocDate = firstNonEmpty(attrs["ДатаДок"], attrs["ДатаАкт"], doc.DocDate)
				if doc.DocKind == "" {
					doc.DocKind = "Акт выполненных работ"
				}

			case "СвПрод", "Исполнитель", "СвИсполн", "Грузоот":
				if name != "Грузоот" || doc.Seller.Name == "" {
					curParty = &doc.Seller
				}
			case "СвПокуп", "Заказчик", "СвЗаказч":
				curParty = &doc.Buyer

			case "СвЮЛУч", "СвЮЛ":
				if curParty != nil {
					if v := attrs["НаимОрг"]; v != "" {
						curParty.Name = v
					}
					if v := attrs["ИННЮЛ"]; v != "" {
						curParty.INN = v
					}
					if v := attrs["КПП"]; v != "" {
						curParty.KPP = v
					}
				}
			case "СвИП":
				if curParty != nil {
					if v := attrs["ИННФЛ"]; v != "" {
						curParty.INN = v
					}
				}
			case "ФИО":
				if curParty != nil && curParty.Name == "" {
					parts := []string{}
					for _, k := range []string{"Фамилия", "Имя", "Отчество"} {
						if v := attrs[k]; v != "" {
							parts = append(parts, v)
						}
					}
					if len(parts) > 0 {
						curParty.Name = "ИП " + strings.Join(parts, " ")
					}
				}

			case "СведТов", "ОписРабот", "Работа":
				isDocumentXML = true
				lineNo, _ := strconv.Atoi(firstNonEmpty(attrs["НомСтр"], attrs["НомПп"]))
				if lineNo == 0 {
					lineNo = len(doc.Items) + 1
				}
				item := LineItem{
					LineNo:   lineNo,
					Name:     firstNonEmpty(attrs["НаимТов"], attrs["НаимРаб"], attrs["НаимУсл"], attrs["Содержание"]),
					Unit:     firstNonEmpty(attrs["НаимЕдИзм"], attrs["ОКЕИ_Тов"], attrs["ЕдИзм"]),
					Qty:      parseNum(firstNonEmpty(attrs["КолТов"], attrs["Количество"], attrs["КолРаб"])),
					Price:    parseNum(firstNonEmpty(attrs["ЦенаТов"], attrs["Цена"])),
					SumNoVAT: parseNum(firstNonEmpty(attrs["СтТовБезНДС"], attrs["СуммаБезНДС"], attrs["СтоимБезНДС"])),
					VATRate:  firstNonEmpty(attrs["НалСт"], attrs["СтавкаНДС"]),
					SumTotal: parseNum(firstNonEmpty(attrs["СтТовУчНал"], attrs["Сумма"], attrs["СтоимСНДС"])),
				}
				if item.Unit == "796" {
					item.Unit = "шт"
				}
				if item.Qty == 0 && item.Price > 0 && item.SumNoVAT > 0 {
					item.Qty = item.SumNoVAT / item.Price
				}
				if item.SumNoVAT == 0 && item.SumTotal > 0 {
					item.SumNoVAT = item.SumTotal
				}
				if item.SumTotal == 0 && item.SumNoVAT > 0 {
					item.SumTotal = item.SumNoVAT
				}
				doc.Items = append(doc.Items, item)
				curItem = &doc.Items[len(doc.Items)-1]

			case "ДопСведТов":
				if curItem != nil && attrs["НаимЕдИзм"] != "" {
					curItem.Unit = attrs["НаимЕдИзм"]
				}

			case "СумНал":
				if curItem != nil {
					inVATSum = true
				}
			case "СумНалВсего":
				inTotalVAT = true

			case "ВсегоОпл":
				doc.TotalNoVAT = parseNum(firstNonEmpty(attrs["СтТовБезНДСВсего"], attrs["СуммаБезНДС"]))
				doc.TotalWithVAT = parseNum(firstNonEmpty(attrs["СтТовУчНалВсего"], attrs["СуммаВсего"]))
			}

		case xml.CharData:
			text := strings.TrimSpace(string(el))
			if text == "" || len(stack) == 0 {
				continue
			}
			top := stack[len(stack)-1]
			if top == "СумНал" {
				if inVATSum && curItem != nil {
					curItem.VATSum = parseNum(text)
				} else if inTotalVAT {
					doc.TotalVAT = parseNum(text)
				}
			}

		case xml.EndElement:
			name := el.Name.Local
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			switch name {
			case "СвПрод", "Исполнитель", "СвИсполн", "СвПокуп", "Заказчик", "СвЗаказч":
				curParty = nil
			case "СведТов", "ОписРабот", "Работа":
				curItem = nil
				inVATSum = false
			case "СумНал":
				if len(stack) == 0 || stack[len(stack)-1] != "СумНал" {
					inVATSum = false
				}
			case "СумНалВсего":
				inTotalVAT = false
			}
		}
	}

	if !isDocumentXML && len(doc.Items) == 0 {
		return nil, fmt.Errorf("XML-файл не похож на документ ЭДО (УПД / счёт-фактура / акт)")
	}
	if doc.DocKind == "" {
		doc.DocKind = "Документ ЭДО"
	}
	// Derive totals from items if missing in XML summary.
	if doc.TotalNoVAT == 0 && doc.TotalWithVAT == 0 {
		for _, it := range doc.Items {
			doc.TotalNoVAT += it.SumNoVAT
			doc.TotalVAT += it.VATSum
			doc.TotalWithVAT += it.SumTotal
		}
	}
	return doc, nil
}

func classifyDocKind(knd, fn, fact, name string) string {
	switch {
	case strings.Contains(strings.ToUpper(fn), "СЧФДОП"):
		return "УПД (СЧФДОП)"
	case strings.EqualFold(fn, "СЧФ") || knd == "1115125":
		return "Счёт-фактура"
	case strings.EqualFold(fn, "ДОП") || knd == "1175012":
		return "Акт выполненных работ"
	case knd == "1115131":
		return "УПД"
	case strings.Contains(strings.ToLower(fact+name), "акт"):
		return "Акт выполненных работ"
	case strings.Contains(strings.ToLower(fact+name), "накладн"):
		return "Товарная накладная"
	default:
		return ""
	}
}

func mapOKVCurrency(code string) string {
	switch code {
	case "643", "810":
		return "RUB"
	case "840":
		return "USD"
	case "978":
		return "EUR"
	case "398":
		return "KZT"
	default:
		return code
	}
}

func parseNum(s string) float64 {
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
