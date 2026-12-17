package xlsxio

import (
	"archive/zip"
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"opengrid/internal/core/workbook"
)

func TestLatexAndOMMLRoundTrip(t *testing.T) {
	cases := []struct {
		latex      string
		wantOMML   string
		wantSubstr string
	}{
		{
			latex:      `\frac{-b \pm \sqrt{b^2 - 4ac}}{2a}`,
			wantOMML:   "<m:f>",
			wantSubstr: `\frac{`,
		},
		{
			latex:      `\sum_{i=1}^{n} x_i^2`,
			wantOMML:   "<m:nary>",
			wantSubstr: `\sum`,
		},
	}

	for _, tc := range cases {
		omml := LatexToOMML(tc.latex)
		if !strings.Contains(omml, "<m:oMath") || !strings.Contains(omml, tc.wantOMML) {
			t.Fatalf("LatexToOMML(%q) = %s, want %s", tc.latex, omml, tc.wantOMML)
		}
		got := OMMLToLatex(omml)
		if !strings.Contains(got, tc.wantSubstr) {
			t.Fatalf("OMMLToLatex(%s) = %q, want substring %q", omml, got, tc.wantSubstr)
		}
	}
}

func TestRichObjectsXLSXRoundTrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]

	sh.Equations = []workbook.EquationSpec{
		{
			ID:       "eq-1",
			Latex:    `E = mc^2`,
			X:        120,
			Y:        90,
			Width:    240,
			Height:   68,
			FontSize: 18,
			Color:    "#111827",
		},
	}
	sh.SmartArts = []workbook.SmartArtSpec{
		{
			ID:       "sa-1",
			Layout:   "org_chart",
			Category: "Hierarchy",
			Palette:  "emerald",
			Nodes: []workbook.SmartArtNode{
				{ID: "n1", Text: "CEO", Level: 0},
				{ID: "n2", Text: "VP Engineering", Level: 1},
				{ID: "n3", Text: "Core Platform", Level: 2},
			},
			X:      140,
			Y:      180,
			Width:  420,
			Height: 240,
		},
	}
	payload := []byte("%PDF-1.4\n%synthetic embedded report payload\n")
	sh.EmbeddedObjects = []workbook.EmbeddedObjectSpec{
		{
			ID:       "emb-1",
			FileName: "audit-report.pdf",
			MimeType: "application/pdf",
			Label:    "Audit Report PDF",
			Data:     payload,
			X:        80,
			Y:        460,
			Width:    180,
			Height:   72,
		},
	}

	// Also inject a third-party unknown xl/embeddings/oleObject1.bin and ensure it passes through verbatim.
	thirdPartyOLE := []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1, 0x01, 0x02, 0x03}
	wb.PreservedParts = map[string][]byte{
		"xl/embeddings/oleObject1.bin": thirdPartyOLE,
	}

	outPath := filepath.Join(t.TempDir(), "rich_objects.xlsx")
	if err := WriteFileAtomic(outPath, wb); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}

	// Inspect ZIP parts for OOXML math drawing, diagram parts, customXml, and embeddings.
	zr, err := zip.OpenReader(outPath)
	if err != nil {
		t.Fatalf("zip.OpenReader: %v", err)
	}
	partNames := map[string]bool{}
	for _, f := range zr.File {
		partNames[f.Name] = true
	}
	_ = zr.Close()

	for _, wantPart := range []string{
		"customXml/opengrid_rich_objects.xml",
		"xl/drawings/opengrid_math_s1.xml",
		"xl/diagrams/opengrid_data1.xml",
		"xl/diagrams/opengrid_layout1.xml",
		"xl/diagrams/opengrid_quickStyle1.xml",
		"xl/diagrams/opengrid_colors1.xml",
		"xl/diagrams/opengrid_drawing1.xml",
		"xl/embeddings/oleObject1.bin",
	} {
		if !partNames[wantPart] {
			t.Fatalf("expected ZIP entry %q in saved .xlsx, got parts: %v", wantPart, partNames)
		}
	}

	loaded, err := ReadFile(outPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	gotSh := loaded.Sheets[0]
	if len(gotSh.Equations) != 1 || gotSh.Equations[0].Latex != `E = mc^2` || !strings.Contains(gotSh.Equations[0].OMML, "<m:sSup>") {
		t.Fatalf("reloaded Equations = %+v", gotSh.Equations)
	}
	if len(gotSh.SmartArts) != 1 || gotSh.SmartArts[0].Layout != "org_chart" || len(gotSh.SmartArts[0].Nodes) != 3 {
		t.Fatalf("reloaded SmartArts = %+v", gotSh.SmartArts)
	}
	if gotSh.SmartArts[0].Nodes[2].Level != 2 || gotSh.SmartArts[0].Nodes[2].Text != "Core Platform" {
		t.Fatalf("reloaded SmartArt hierarchy lost: %+v", gotSh.SmartArts[0].Nodes)
	}
	if len(gotSh.EmbeddedObjects) != 1 || !bytes.Equal(gotSh.EmbeddedObjects[0].Data, payload) {
		t.Fatalf("reloaded EmbeddedObjects mismatch: %+v", gotSh.EmbeddedObjects)
	}
	if !bytes.Equal(loaded.PreservedParts["xl/embeddings/oleObject1.bin"], thirdPartyOLE) {
		t.Fatalf("third-party oleObject1.bin altered on roundtrip")
	}
}

func TestImportThirdPartyOMathAndDiagram(t *testing.T) {
	wb := workbook.New()
	baseBuf := &bytes.Buffer{}
	if err := Write(baseBuf, wb); err != nil {
		t.Fatalf("Write base: %v", err)
	}

	var patched bytes.Buffer
	inZR, err := zip.NewReader(bytes.NewReader(baseBuf.Bytes()), int64(baseBuf.Len()))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	zw := zip.NewWriter(&patched)
	for _, f := range inZR.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw := make([]byte, f.UncompressedSize64)
		_, _ = rc.Read(raw)
		_ = rc.Close()

		if f.Name == "xl/worksheets/sheet1.xml" {
			raw = bytes.Replace(raw, []byte("</worksheet>"), []byte(`<drawing r:id="rIdExtDraw"/></worksheet>`), 1)
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(raw)
	}

	addZipFile := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(content))
	}
	addZipFile("xl/worksheets/_rels/sheet1.xml.rels",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="rIdExtDraw" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/>`+
			`</Relationships>`)
	addZipFile("xl/drawings/_rels/drawing1.xml.rels",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="rIdDiagData" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/diagramData" Target="../diagrams/data1.xml"/>`+
			`<Relationship Id="rIdDiagDraw" Type="http://schemas.microsoft.com/office/2007/relationships/diagramDrawing" Target="../diagrams/drawing1.xml"/>`+
			`</Relationships>`)
	addZipFile("xl/drawings/drawing1.xml",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math" xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`+
			`<xdr:twoCellAnchor><xdr:from><xdr:col>1</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>1</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from><xdr:to><xdr:col>4</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>4</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:to>`+
			`<xdr:sp><xdr:nvSpPr><xdr:cNvPr id="2" name="Equation 1"/><xdr:cNvSpPr txBox="1"/></xdr:nvSpPr><xdr:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1905000" cy="476250"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></xdr:spPr><xdr:txBody><a:bodyPr/><a:lstStyle/><a:p><m:oMath><m:f><m:num><m:r><m:t>a</m:t></m:r></m:num><m:den><m:r><m:t>b</m:t></m:r></m:den></m:f></m:oMath></a:p></xdr:txBody></xdr:sp>`+
			`<xdr:graphicFrame><a:graphic><a:graphicData><dgm:relIds r:dm="rIdDiagData"/></a:graphicData></a:graphic></xdr:graphicFrame>`+
			`</xdr:twoCellAnchor></xdr:wsDr>`)
	addZipFile("xl/diagrams/data1.xml",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<dgm:dataModel xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">`+
			`<dgm:ptLst><dgm:pt modelId="root" type="doc"/><dgm:pt modelId="p1"><dgm:t><a:p><a:r><a:t>Step 1</a:t></a:r></a:p></dgm:t></dgm:pt></dgm:ptLst></dgm:dataModel>`)
	addZipFile("xl/diagrams/drawing1.xml",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<dsp:drawing xmlns:dsp="http://schemas.microsoft.com/office/drawing/2008/diagram" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">`+
			`<dsp:spTree><dsp:sp><dsp:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="952500" cy="476250"/></a:xfrm><a:prstGeom prst="roundRect"><a:avLst/></a:prstGeom></dsp:spPr><dsp:txBody><a:p><a:r><a:t>Cached Node</a:t></a:r></a:p></dsp:txBody></dsp:sp></dsp:spTree></dsp:drawing>`)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	gotWB, err := Read(bytes.NewReader(patched.Bytes()))
	if err != nil {
		t.Fatalf("Read patched: %v", err)
	}
	sh := gotWB.Sheets[0]
	if len(sh.Equations) == 0 || !strings.Contains(sh.Equations[0].Latex, `\frac{a}{b}`) {
		t.Fatalf("expected imported <m:oMath> equation \\frac{a}{b}, got %+v", sh.Equations)
	}
	if len(sh.SmartArts) == 0 || !sh.SmartArts[0].ReadOnly || len(sh.SmartArts[0].CachedShapes) == 0 {
		t.Fatalf("expected read-only imported SmartArt with CachedShapes, got %+v", sh.SmartArts)
	}
}
