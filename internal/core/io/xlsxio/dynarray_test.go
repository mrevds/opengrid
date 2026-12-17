package xlsxio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestExcel365DynamicArraysFullRoundTripNoSpill(t *testing.T) {
	// Realistic Excel 365 file with XLDAPR xl/metadata.xml, cm="1" dynamic array anchors,
	// _xlfn._xlws.FILTER, _xlfn._xlws.SORT, _xlfn.UNIQUE, including multi-cell and 1x1 spills.
	srcZip := buildMinimalZip(t, map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`<Override PartName="/xl/metadata.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheetMetadata+xml"/>` +
			`</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
			`</Relationships>`,
		"xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
			`<sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sheetMetadata" Target="metadata.xml"/>` +
			`</Relationships>`,
		"xl/metadata.xml": canonicalXLDAPRMetadataXML,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` +
			`<row r="1">` +
			`<c r="A1" t="inlineStr"><is><t>Region</t></is></c>` +
			`<c r="B1" t="inlineStr"><is><t>Amount</t></is></c>` +
			`</row>` +
			`<row r="2">` +
			`<c r="A2" t="inlineStr"><is><t>East</t></is></c><c r="B2"><v>10</v></c>` +
			`<c r="D2" t="str" cm="1"><f t="array" ref="D2:D4">_xlfn.UNIQUE(A2:A6)</f><v>East</v></c>` +
			`<c r="E2" t="str" cm="1"><f t="array" ref="E2:E6">_xlfn._xlws.SORT(A2:A6)</f><v>East</v></c>` +
			`<c r="F2" cm="1"><f t="array" ref="F2:F3">_xlfn._xlws.FILTER(B2:B6,A2:A6="East")</f><v>10</v></c>` +
			`<c r="G2" cm="1"><f t="array" ref="G2">_xlfn._xlws.FILTER(B2:B6,A2:A6="North")</f><v>15</v></c>` +
			`</row>` +
			`<row r="3">` +
			`<c r="A3" t="inlineStr"><is><t>West</t></is></c><c r="B3"><v>20</v></c>` +
			`<c r="D3" t="str"><v>West</v></c>` +
			`<c r="E3" t="str"><v>East</v></c>` +
			`<c r="F3"><v>30</v></c>` +
			`</row>` +
			`<row r="4">` +
			`<c r="A4" t="inlineStr"><is><t>East</t></is></c><c r="B4"><v>30</v></c>` +
			`<c r="D4" t="str"><v>North</v></c>` +
			`<c r="E4" t="str"><v>North</v></c>` +
			`</row>` +
			`<row r="5">` +
			`<c r="A5" t="inlineStr"><is><t>North</t></is></c><c r="B5"><v>15</v></c>` +
			`<c r="E5" t="str"><v>West</v></c>` +
			`</row>` +
			`<row r="6">` +
			`<c r="A6" t="inlineStr"><is><t>West</t></is></c><c r="B6"><v>25</v></c>` +
			`<c r="E6" t="str"><v>West</v></c>` +
			`</row>` +
			`</sheetData></worksheet>`,
	})

	wb, err := Read(srcZip)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	sh := wb.Sheets[0]

	eng := dag.NewEngine(nil)
	wb.Recalc = eng
	eng.RecalcAll(wb)

	assertNoSpillErrors(t, sh)

	checkStr := func(addr, want string) {
		t.Helper()
		ref, _ := coord.ParseA1(addr)
		got := sh.ValueAt(ref)
		if got.Kind != value.KindString || got.Str != want {
			t.Fatalf("%s = %#v, want string %q", addr, got, want)
		}
	}
	checkNum := func(addr string, want float64) {
		t.Helper()
		ref, _ := coord.ParseA1(addr)
		got := sh.ValueAt(ref)
		if got.Kind != value.KindNumber || got.Num != want {
			t.Fatalf("%s = %#v, want number %v", addr, got, want)
		}
	}

	checkStr("D2", "East")
	checkStr("D3", "West")
	checkStr("D4", "North")
	checkStr("E2", "East")
	checkStr("E3", "East")
	checkStr("E4", "North")
	checkStr("E5", "West")
	checkStr("E6", "West")
	checkNum("F2", 10)
	checkNum("F3", 30)
	checkNum("G2", 15)

	g2Ref, _ := coord.ParseA1("G2")
	if !sh.DynamicArrays[g2Ref] {
		t.Fatalf("expected G2 to be tracked as a dynamic array anchor even when 1x1")
	}

	// Mutate A5 from "North" to "East" -> UNIQUE shrinks, FILTER(East) grows, FILTER(North) -> #CALC!.
	a5Ref, _ := coord.ParseA1("A5")
	sh.Grid.SetValue(a5Ref, value.String("East"))
	eng.OnCellChanged(wb, sh.ID, a5Ref)
	assertNoSpillErrors(t, sh)

	checkStr("D2", "East")
	checkStr("D3", "West")
	checkNum("F2", 10)
	checkNum("F3", 30)
	checkNum("F4", 15)

	// Save back to .xlsx and verify XLDAPR metadata + cm="1" + t="array" + _xlfn prefixes.
	var saved bytes.Buffer
	if err := Write(&saved, wb); err != nil {
		t.Fatalf("Write: %v", err)
	}
	rawSaved := saved.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(rawSaved), int64(len(rawSaved)))
	if err != nil {
		t.Fatalf("open saved zip: %v", err)
	}

	metaXML := string(readZipEntry(zr, metadataPartPath))
	if !strings.Contains(metaXML, "XLDAPR") || !strings.Contains(metaXML, `fDynamic="1"`) {
		t.Fatalf("xl/metadata.xml missing XLDAPR/fDynamic: %s", metaXML)
	}
	ctXML := string(readZipEntry(zr, "[Content_Types].xml"))
	if !strings.Contains(ctXML, metadataPartOverride) || !strings.Contains(ctXML, metadataContentType) {
		t.Fatalf("[Content_Types].xml missing metadata override: %s", ctXML)
	}
	wbRelsXML := string(readZipEntry(zr, "xl/_rels/workbook.xml.rels"))
	if !strings.Contains(wbRelsXML, metadataRelType) || !strings.Contains(wbRelsXML, `Target="metadata.xml"`) {
		t.Fatalf("workbook.xml.rels missing sheetMetadata relationship: %s", wbRelsXML)
	}
	sheetXML := string(readZipEntry(zr, "xl/worksheets/sheet1.xml"))
	for _, needle := range []string{`cm="1"`, `t="array"`, `_xlfn.UNIQUE`, `_xlfn._xlws.SORT`, `_xlfn._xlws.FILTER`} {
		if !strings.Contains(sheetXML, needle) {
			t.Fatalf("sheet1.xml missing %q: %s", needle, sheetXML)
		}
	}

	// Re-open the saved archive and verify clean RecalcAll with no #SPILL!.
	wb2, err := Read(bytes.NewReader(rawSaved))
	if err != nil {
		t.Fatalf("Read saved: %v", err)
	}
	eng2 := dag.NewEngine(nil)
	eng2.RecalcAll(wb2)
	sh2 := wb2.Sheets[0]
	assertNoSpillErrors(t, sh2)

	f4Ref, _ := coord.ParseA1("F4")
	if got := sh2.ValueAt(f4Ref); got.Kind != value.KindNumber || got.Num != 15 {
		t.Fatalf("roundtrip F4 = %#v, want 15", got)
	}
}

func TestFormulaNeedsArrayEval(t *testing.T) {
	pos := []string{
		`=SUM(IF(H1:H10>3,1,0))`,
		`=MAX(IF(I1:I10="apple",H1:H10))`,
		`=SUM(H1:H3+1)`,
		`=SUM(--(A1:A5="x"))`,
		`=SUM(ABS(A1:A5))`,
		`=SUM(Sheet2!H1:H10+1)`,
		`=FILTER(A1:A10,B1:B10>5)`,
		`=_xlfn._xlws.FILTER(A1:A10,B1:B10>5)`,
		`=_xlfn.UNIQUE(A1:A10)`,
		`=_xlfn.SEQUENCE(5)`,
		`=SUM({1,2,3}*2)`,
		`=SUM(IF(D2#>0,1,0))`,
	}
	for _, f := range pos {
		if !formulaNeedsArrayEval(f) {
			t.Errorf("formulaNeedsArrayEval(%q) = false, want true", f)
		}
	}

	neg := []string{
		`=SUM(H1:H10)`,
		`=VLOOKUP("fig",I1:K10,3,FALSE)`,
		`=INDEX(H1:J3,2,3)`,
		`=SUMPRODUCT(H1:H10,K1:K10)`,
		`=_xlfn.XLOOKUP("apple",A1:A2,B1:B2)`,
		`=IF(A1>0,SUM(B1:B10),0)`,
		`=SUM(Sheet2!H1:H10)`,
		`=SUM({1,2,3})`,
		`=SUM(D2#)`,
		`=A1+B1`,
		``,
		`=SUM(`,
	}
	for _, f := range neg {
		if formulaNeedsArrayEval(f) {
			t.Errorf("formulaNeedsArrayEval(%q) = true, want false", f)
		}
	}
}

func TestArrayEvaluatedScalarFormulasExportAndRoundTrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]

	setFormulaWithVal := func(addr, formula string, val value.Value) {
		ref, err := coord.ParseA1(addr)
		if err != nil {
			t.Fatalf("ParseA1(%q): %v", addr, err)
		}
		sh.Grid.SetValue(ref, val)
		rec := sh.Grid.GetRecord(ref)
		rec.FormulaID = sh.InternFormula(formula)
		sh.Grid.SetRecord(ref, rec)
	}

	setFormulaWithVal("A1", `=SUM(IF(H1:H10>3,1,0))`, value.Number(3))
	setFormulaWithVal("A2", `=MAX(IF(I1:I10="apple",H1:H10))`, value.Number(6))
	setFormulaWithVal("A3", `=SUM(H1:H3+1)`, value.Number(10))
	setFormulaWithVal("B1", `=SUM(H1:H10)`, value.Number(18))
	setFormulaWithVal("B2", `=VLOOKUP("fig",I1:K10,3,FALSE)`, value.Number(42))

	checkNum := func(s *workbook.Sheet, addr string, want float64) {
		t.Helper()
		ref, _ := coord.ParseA1(addr)
		got := s.ValueAt(ref)
		if got.Kind != value.KindNumber || got.Num != want {
			t.Fatalf("%s = %#v, want %v", addr, got, want)
		}
	}

	var saved bytes.Buffer
	if err := Write(&saved, wb); err != nil {
		t.Fatalf("Write: %v", err)
	}
	rawSaved := saved.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(rawSaved), int64(len(rawSaved)))
	if err != nil {
		t.Fatalf("open saved zip: %v", err)
	}

	metaXML := string(readZipEntry(zr, metadataPartPath))
	if !strings.Contains(metaXML, "XLDAPR") || !strings.Contains(metaXML, `fDynamic="1"`) {
		t.Fatalf("xl/metadata.xml missing XLDAPR/fDynamic: %s", metaXML)
	}
	ctXML := string(readZipEntry(zr, "[Content_Types].xml"))
	if !strings.Contains(ctXML, metadataPartOverride) || !strings.Contains(ctXML, metadataContentType) {
		t.Fatalf("[Content_Types].xml missing metadata override: %s", ctXML)
	}
	wbRelsXML := string(readZipEntry(zr, "xl/_rels/workbook.xml.rels"))
	if !strings.Contains(wbRelsXML, metadataRelType) || !strings.Contains(wbRelsXML, `Target="metadata.xml"`) {
		t.Fatalf("workbook.xml.rels missing sheetMetadata relationship: %s", wbRelsXML)
	}

	type xmlFormula struct {
		Type string `xml:"t,attr"`
		Ref  string `xml:"ref,attr"`
		Body string `xml:",chardata"`
	}
	type xmlCell struct {
		R  string      `xml:"r,attr"`
		CM string      `xml:"cm,attr"`
		F  *xmlFormula `xml:"f"`
	}
	type xmlWorksheet struct {
		Rows []struct {
			Cells []xmlCell `xml:"c"`
		} `xml:"sheetData>row"`
	}

	sheetBytes := readZipEntry(zr, "xl/worksheets/sheet1.xml")
	var parsedSheet xmlWorksheet
	if err := xml.Unmarshal(sheetBytes, &parsedSheet); err != nil {
		t.Fatalf("unmarshal sheet1.xml: %v", err)
	}
	cells := make(map[string]xmlCell)
	for _, row := range parsedSheet.Rows {
		for _, c := range row.Cells {
			cells[c.R] = c
		}
	}

	for _, addr := range []string{"A1", "A2", "A3"} {
		c, ok := cells[addr]
		if !ok || c.F == nil {
			t.Fatalf("missing formula cell %s in sheet1.xml", addr)
		}
		if c.CM != "1" {
			t.Fatalf("%s cm = %q, want \"1\"", addr, c.CM)
		}
		if c.F.Type != "array" || c.F.Ref != addr {
			t.Fatalf("%s <f t=%q ref=%q>, want t=\"array\" ref=%q", addr, c.F.Type, c.F.Ref, addr)
		}
	}
	for _, addr := range []string{"B1", "B2"} {
		c, ok := cells[addr]
		if !ok || c.F == nil {
			t.Fatalf("missing formula cell %s in sheet1.xml", addr)
		}
		if c.CM != "" {
			t.Fatalf("%s cm = %q, want empty (plain formula must not have cm=\"1\")", addr, c.CM)
		}
		if c.F.Type == "array" {
			t.Fatalf("%s <f t=%q>, plain formula must not have t=\"array\"", addr, c.F.Type)
		}
	}

	wb2, err := Read(bytes.NewReader(rawSaved))
	if err != nil {
		t.Fatalf("Read saved: %v", err)
	}
	sh2 := wb2.Sheets[0]
	checkNum(sh2, "A1", 3)
	checkNum(sh2, "A2", 6)
	checkNum(sh2, "A3", 10)
	checkNum(sh2, "B1", 18)
	checkNum(sh2, "B2", 42)

	for _, tc := range []struct {
		addr    string
		formula string
		dyn     bool
	}{
		{"A1", `=SUM(IF(H1:H10>3,1,0))`, true},
		{"A2", `=MAX(IF(I1:I10="apple",H1:H10))`, true},
		{"A3", `=SUM(H1:H3+1)`, true},
		{"B1", `=SUM(H1:H10)`, false},
		{"B2", `=VLOOKUP("fig",I1:K10,3,FALSE)`, false},
	} {
		ref, _ := coord.ParseA1(tc.addr)
		if got := sh2.RawInputAt(ref); got != tc.formula {
			t.Fatalf("roundtrip %s formula = %q, want %q", tc.addr, got, tc.formula)
		}
		if got := sh2.DynamicArrays[ref]; got != tc.dyn {
			t.Fatalf("roundtrip %s DynamicArrays = %v, want %v", tc.addr, got, tc.dyn)
		}
		if _, hasSpill := sh2.Spills[ref]; hasSpill {
			t.Fatalf("roundtrip %s unexpectedly has Spill entry", tc.addr)
		}
	}
}

func assertNoSpillErrors(t *testing.T, sh *workbook.Sheet) {
	t.Helper()
	b, ok := sh.Grid.UsedBounds()
	if !ok {
		return
	}
	for r := b.Start.Row; r <= b.End.Row; r++ {
		for c := b.Start.Col; c <= b.End.Col; c++ {
			ref := coord.CellRef{Row: r, Col: c}
			v := sh.ValueAt(ref)
			if v.Kind == value.KindError && v.Err == value.ErrSpill {
				t.Fatalf("unexpected #SPILL! error at %s", ref.String())
			}
		}
	}
}
