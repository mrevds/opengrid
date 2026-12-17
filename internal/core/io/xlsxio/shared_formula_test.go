package xlsxio

import (
	"archive/zip"
	"bytes"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/value"
)

func buildMinimalZip(t *testing.T, files map[string]string) *bytes.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	b := buf.Bytes()
	return bytes.NewReader(b)
}

func TestShiftSharedFormula(t *testing.T) {
	tests := []struct {
		formula string
		dRow    int32
		dCol    int32
		want    string
	}{
		{"A2+B2*1.05", 1, 0, "A3+B3*1.05"},
		{"A2+$B$2", 3, 2, "C5+$B$2"},
		{"$A2+B$2", 2, 1, "$A4+C$2"},
		{"SUM(A2:B2)", 4, 0, "SUM(A6:B6)"},
		{`'My Sheet'!B2+"A2+B2"`, 2, 1, `'My Sheet'!C4+"A2+B2"`},
		{"Sheet2!A1+LOG10(C3)", 1, 0, "Sheet2!A2+LOG10(C4)"},
		{"X1048576", 1, 0, "#REF!"},
		// Structured table references and nested brackets must not shift.
		{"SUM(Sales[Q1])+A1", 2, 1, "SUM(Sales[Q1])+B3"},
		{"Sales[[#This Row],[Q1]]+[@FY24]+B2", 1, 1, "Sales[[#This Row],[Q1]]+[@FY24]+C3"},
		{"[Book1.xlsx]Sheet1!A1", 1, 1, "[Book1.xlsx]Sheet1!B2"},
		// 3D sheet ranges whose names resemble A1 or column ranges must not shift sheet names.
		{"SUM(Q1:Q4!A1)", 2, 1, "SUM(Q1:Q4!B3)"},
		{"SUM(Q1:Q4!A1:B2)", 1, 0, "SUM(Q1:Q4!A2:B3)"},
		{"SUM(Jan:Mar!A1)", 1, 1, "SUM(Jan:Mar!B2)"},
		// Whole-column references.
		{"SUM(A:A)", 0, 2, "SUM(C:C)"},
		{"SUM(A:A)", 3, 0, "SUM(A:A)"},
		{"SUM($A:B)", 1, 2, "SUM($A:D)"},
		{"SUM(A:$B)", 1, 1, "SUM(B:$B)"},
		{"SUM(A:B)", 0, -1, "SUM(#REF!)"},
		// Whole-row references.
		{"SUM(1:1)", 2, 0, "SUM(3:3)"},
		{"SUM(1:1)", 0, 3, "SUM(1:1)"},
		{"SUM($1:5)", 2, 1, "SUM($1:7)"},
		{"SUM(1:$5)", 2, 0, "SUM(3:$5)"},
		{"Sheet2!2:4", 1, 1, "Sheet2!3:5"},
		{"SUM(1:5)", -1, 0, "SUM(#REF!)"},
	}
	for _, tc := range tests {
		got := shiftSharedFormula(tc.formula, tc.dRow, tc.dCol)
		if got != tc.want {
			t.Errorf("shiftSharedFormula(%q, %d, %d) = %q, want %q", tc.formula, tc.dRow, tc.dCol, got, tc.want)
		}
	}
}

func TestReadSharedFormulasFromXLSX(t *testing.T) {
	rawZip := buildMinimalZip(t, map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?>` +
			`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
			`</Relationships>`,
		"xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8"?>` +
			`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
			`<sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
			`</Relationships>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8"?>` +
			`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` +
			`<row r="1"><c r="A1"><v>10</v></c><c r="B1"><f t="shared" ref="B1:B3" si="0">A1*2+$A$1</f><v>30</v></c></row>` +
			`<row r="2"><c r="A2"><v>20</v></c><c r="B2"><f t="shared" si="0"/><v>50</v></c></row>` +
			`<row r="3"><c r="A3"><v>5</v></c><c r="B3"><f t="shared" si="0"/><v>20</v></c></row>` +
			`</sheetData></worksheet>`,
	})

	wb, err := Read(rawZip)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	sh := wb.Sheets[0]
	for r, want := range map[int32]string{
		0: "=A1*2+$A$1",
		1: "=A2*2+$A$1",
		2: "=A3*2+$A$1",
	} {
		rec := sh.Grid.GetRecord(coord.CellRef{Row: r, Col: 1})
		if got := sh.FormulaByID(rec.FormulaID); got != want {
			t.Fatalf("row %d formula = %q, want %q", r+1, got, want)
		}
	}
	eng := dag.NewEngine(nil)
	eng.RecalcAll(wb)
	if got := sh.Grid.GetValue(coord.CellRef{Row: 1, Col: 1}); got.Kind != value.KindNumber || got.Num != 50 {
		t.Fatalf("B2 = %v, want 50", got)
	}
	if got := sh.Grid.GetValue(coord.CellRef{Row: 2, Col: 1}); got.Kind != value.KindNumber || got.Num != 20 {
		t.Fatalf("B3 = %v, want 20", got)
	}
}
