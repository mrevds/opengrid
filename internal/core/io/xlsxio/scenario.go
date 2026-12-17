package xlsxio

import (
	"bytes"
	"encoding/xml"
	"strconv"
	"strings"

	"opengrid/internal/core/workbook"
)

// Scenario Manager scenarios live in the worksheet XML:
//
//	<scenarios current="0" show="0">
//	  <scenario name="Growth" count="2" user="" comment=""><inputCells r="A1" val="12"/>...</scenario>
//	</scenarios>
//
// The element must precede autoFilter, mergeCells, ..., pageMargins in CT_Worksheet order.

func importScenarios(sh *workbook.Sheet, meta worksheetXMLMeta) {
	for _, sc := range meta.scenarios {
		if strings.TrimSpace(sc.Name) == "" || len(sc.Cells) == 0 {
			continue
		}
		sh.Scenarios = append(sh.Scenarios, sc)
	}
}

func xmlAttr(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return strings.ReplaceAll(b.String(), `"`, "&#34;")
}

// scenarioXMLPatches returns the <scenarios> element per 1-based sheet index.
func scenarioXMLPatches(wb *workbook.Workbook) map[int]string {
	out := map[int]string{}
	for i, sh := range wb.Sheets {
		if len(sh.Scenarios) == 0 {
			continue
		}
		var b strings.Builder
		b.WriteString(`<scenarios current="0" show="0">`)
		for _, sc := range sh.Scenarios {
			b.WriteString(`<scenario name="` + xmlAttr(sc.Name) + `" count="` + strconv.Itoa(len(sc.Cells)) + `"`)
			if sc.Comment != "" {
				b.WriteString(` comment="` + xmlAttr(sc.Comment) + `"`)
			}
			b.WriteString(">")
			for _, c := range sc.Cells {
				b.WriteString(`<inputCells r="` + c.Ref.String() + `" val="` + xmlAttr(c.Value) + `"/>`)
			}
			b.WriteString("</scenario>")
		}
		b.WriteString("</scenarios>")
		out[i+1] = b.String()
	}
	return out
}

// scenariosFollowers are the worksheet children that must come after <scenarios>.
var scenariosFollowers = []string{
	"<autoFilter", "<sortState", "<dataConsolidate", "<customSheetViews", "<mergeCells", "<phoneticPr",
	"<conditionalFormatting", "<dataValidations", "<hyperlinks", "<printOptions", "<pageMargins",
	"<pageSetup", "<headerFooter", "<rowBreaks", "<colBreaks", "<customProperties", "<cellWatches",
	"<ignoredErrors", "<smartTags", "<drawing", "<legacyDrawing", "<picture", "<oleObjects",
	"<controls", "<webPublishItems", "<tableParts", "<extLst", "</worksheet>",
}

// insertScenariosXML puts el right after </sheetData> and its optional successors, before the first
// element that must follow it.
func insertScenariosXML(xmlBytes []byte, el string) []byte {
	if bytes.Contains(xmlBytes, []byte("<scenarios")) {
		return xmlBytes
	}
	start := bytes.Index(xmlBytes, []byte("</sheetData>"))
	if start < 0 {
		return xmlBytes
	}
	pos := -1
	for _, tag := range scenariosFollowers {
		if i := bytes.Index(xmlBytes[start:], []byte(tag)); i >= 0 && (pos < 0 || start+i < pos) {
			pos = start + i
		}
	}
	if pos < 0 {
		return xmlBytes
	}
	out := make([]byte, 0, len(xmlBytes)+len(el))
	out = append(out, xmlBytes[:pos]...)
	out = append(out, el...)
	return append(out, xmlBytes[pos:]...)
}
