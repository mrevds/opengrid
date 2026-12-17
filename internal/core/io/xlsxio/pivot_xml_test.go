package xlsxio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"reflect"
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func buildSyntheticPivotZip(t *testing.T, patch pivotPackagePatch) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	ctXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		patch.contentTypeOvds +
		`</Types>`
	wbRelsXML := newRelsDocument(patch.workbookRelEntry)
	wbXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
		`<sheets><sheet name="Data" sheetId="1" r:id="rId1"/><sheet name="Pivot" sheetId="2" r:id="rId2"/></sheets>` +
		patch.workbookPivotCaches +
		`</workbook>`

	files := map[string][]byte{
		"[Content_Types].xml":        []byte(ctXML),
		"xl/_rels/workbook.xml.rels": wbRelsXML,
		"xl/workbook.xml":            []byte(wbXML),
		"xl/worksheets/sheet1.xml":   []byte(`<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData/></worksheet>`),
		"xl/worksheets/sheet2.xml":   []byte(`<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData/></worksheet>`),
	}
	for relPath, relEntry := range patch.sheetRelsEntries {
		files[relPath] = newRelsDocument(relEntry)
	}
	for p, data := range patch.extraFiles {
		files[p] = data
	}

	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip Create(%s): %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip Write(%s): %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip Close: %v", err)
	}
	return buf.Bytes()
}

func TestPivotPackagePatchAndReadRoundTrip(t *testing.T) {
	wb := workbook.New()
	dataSh := wb.ActiveSheet()
	dataSh.Name = "Data"

	// Populate source table with string, number, bool, and empty cells to test cache records.
	dataSh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Region"))
	dataSh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("Category"))
	dataSh.Grid.SetValue(coord.CellRef{Row: 0, Col: 2}, value.String("Channel"))
	dataSh.Grid.SetValue(coord.CellRef{Row: 0, Col: 3}, value.String("Active"))
	dataSh.Grid.SetValue(coord.CellRef{Row: 0, Col: 4}, value.String("Revenue"))
	dataSh.Grid.SetValue(coord.CellRef{Row: 0, Col: 5}, value.String("Cost"))

	dataSh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.String("East"))
	dataSh.Grid.SetValue(coord.CellRef{Row: 1, Col: 1}, value.String("Tech"))
	dataSh.Grid.SetValue(coord.CellRef{Row: 1, Col: 2}, value.String("Online"))
	dataSh.Grid.SetValue(coord.CellRef{Row: 1, Col: 3}, value.Bool(true))
	dataSh.Grid.SetValue(coord.CellRef{Row: 1, Col: 4}, value.Number(500))
	dataSh.Grid.SetValue(coord.CellRef{Row: 1, Col: 5}, value.Number(300))

	dataSh.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.String("West"))
	dataSh.Grid.SetValue(coord.CellRef{Row: 2, Col: 1}, value.Empty())
	dataSh.Grid.SetValue(coord.CellRef{Row: 2, Col: 2}, value.String("Retail"))
	dataSh.Grid.SetValue(coord.CellRef{Row: 2, Col: 3}, value.Bool(false))
	dataSh.Grid.SetValue(coord.CellRef{Row: 2, Col: 4}, value.Number(200))
	dataSh.Grid.SetValue(coord.CellRef{Row: 2, Col: 5}, value.Number(120))

	dataSh.Tables = append(dataSh.Tables, workbook.TableSpec{
		Name:         "SalesTable",
		Range:        coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 2, Col: 5}},
		HasHeaderRow: true,
	})

	if hasAnyPivots(wb) {
		t.Fatal("expected hasAnyPivots=false before adding pivot sheet")
	}

	pivSh, err := wb.AddSheet("Pivot")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	pivSh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Region"))
	pivSh.Grid.SetValue(coord.CellRef{Row: 1, Col: 1}, value.Number(500))

	wantPivot := &workbook.PivotMeta{
		SourceSheetID:  dataSh.ID,
		SourceRange:    coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 2, Col: 5}},
		SourceTable:    "SalesTable",
		RowFieldCol:    0,
		SubRowFieldCol: 1,
		ColFieldCol:    2,
		ValueFieldCol:  4,
		RowFieldCols:   []int32{0, 1},
		ColFieldCols:   []int32{2},
		ValueFields: []workbook.PivotValueField{
			{Col: 4, Agg: "SUM", Label: "Total Rev", ShowAs: ""},
			{Col: 5, Agg: "AVERAGE", Label: "Avg Cost", ShowAs: "pct_grand"},
		},
		CalcFields: []workbook.PivotCalcField{
			{Name: "Profit", Formula: "Revenue - Cost"},
		},
		SortByCol:      3,
		SortDesc:       true,
		FilterFieldCol: 3,
		FilterValue:    "true",
		Agg:            "SUM",
		ShowAs:         "pct_grand",
		DateGroup:      "quarter",
		SlicerFilters: map[int32][]string{
			0: {"East", "West"},
		},
	}
	pivSh.Pivot = wantPivot

	if !hasAnyPivots(wb) {
		t.Fatal("expected hasAnyPivots=true")
	}

	patch := buildPivotPackagePatch(wb)

	// Verify all required package files and XML structures.
	requiredPaths := []string{
		"xl/pivotCache/pivotCacheDefinition1.xml",
		"xl/pivotCache/pivotCacheRecords1.xml",
		"xl/pivotCache/_rels/pivotCacheDefinition1.xml.rels",
		"xl/pivotTables/pivotTable1.xml",
		"xl/pivotTables/_rels/pivotTable1.xml.rels",
	}
	for _, p := range requiredPaths {
		if len(patch.extraFiles[p]) == 0 {
			t.Fatalf("missing generated package part %s", p)
		}
	}

	// Shared items live in the cache definition; records point at them with <x v=idx>, measures stay inline.
	defXML := string(patch.extraFiles["xl/pivotCache/pivotCacheDefinition1.xml"])
	if !strings.Contains(defXML, `<s v="East"/>`) {
		t.Fatalf("pivotCacheDefinition1.xml missing shared item East:\n%s", defXML)
	}
	recXML := string(patch.extraFiles["xl/pivotCache/pivotCacheRecords1.xml"])
	for _, wantAtom := range []string{`<x v="0"/>`, `<n v="500"/>`} {
		if !strings.Contains(recXML, wantAtom) {
			t.Fatalf("pivotCacheRecords1.xml missing %s:\n%s", wantAtom, recXML)
		}
	}

	// Verify pivotTable1.xml contains standard elements + extLst.
	ptXML := string(patch.extraFiles["xl/pivotTables/pivotTable1.xml"])
	for _, wantEl := range []string{`<rowFields count="2">`, `<colFields count="2">`, `<dataFields count="2">`, `<pageFields count="1">`, `showDataAs="percentOfTotal"`, `<extLst>`} {
		if !strings.Contains(ptXML, wantEl) {
			t.Fatalf("pivotTable1.xml missing %s:\n%s", wantEl, ptXML)
		}
	}

	// Verify relationships & ContentTypes.
	if !strings.Contains(patch.workbookRelEntry, relTypePivotCacheDef) {
		t.Fatalf("workbookRelEntry missing pivotCacheDefinition rel: %s", patch.workbookRelEntry)
	}
	if !strings.Contains(patch.sheetRelsEntries["xl/worksheets/_rels/sheet2.xml.rels"], relTypePivotTable) {
		t.Fatalf("sheet2 rels missing pivotTable rel: %+v", patch.sheetRelsEntries)
	}
	for _, ct := range []string{ctPivotCacheDef, ctPivotCacheRec, ctPivotTable} {
		if !strings.Contains(patch.contentTypeOvds, ct) {
			t.Fatalf("contentTypeOvds missing %s", ct)
		}
	}

	// Open synthetic zip and call readSheetPivotTables.
	zipBytes := buildSyntheticPivotZip(t, patch)
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	zipIndex := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		zipIndex[f.Name] = f
	}

	wb2 := workbook.New()
	wb2.Sheets[0].Name = "Data"
	wb2.Sheets[0].Tables = append(wb2.Sheets[0].Tables, dataSh.Tables...)
	sh2, err := wb2.AddSheet("Pivot")
	if err != nil {
		t.Fatalf("wb2.AddSheet: %v", err)
	}

	readSheetPivotTables(zr, zipIndex, "xl/worksheets/sheet2.xml", wb2, sh2)
	if sh2.Pivot == nil {
		t.Fatal("expected sh2.Pivot to be populated by readSheetPivotTables")
	}

	got := sh2.Pivot
	if got.SourceSheetID != wb2.Sheets[0].ID {
		t.Errorf("SourceSheetID = %q, want %q", got.SourceSheetID, wb2.Sheets[0].ID)
	}
	if !reflect.DeepEqual(got, wantPivot) {
		t.Fatalf("round-tripped PivotMeta mismatch:\ngot:  %+v\nwant: %+v", got, wantPivot)
	}
}

func TestReadExternalOOXMLPivotWithoutExtLst(t *testing.T) {
	// Simulate an Excel-authored OOXML pivotTable without OpenGrid <extLst>.
	ptXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<pivotTableDefinition xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" name="PivotTable1" cacheId="1">` +
		`<location ref="A1:C5" firstHeaderRow="1" firstDataRow="1" firstDataCol="1"/>` +
		`<rowFields count="1"><field x="0"/></rowFields>` +
		`<colFields count="2"><field x="1"/><field x="-2"/></colFields>` +
		`<pageFields count="1"><pageField fld="3" hier="-1"/></pageFields>` +
		`<dataFields count="1"><dataField name="Avg Sales" fld="2" subtotal="average" showDataAs="percentOfRow"/></dataFields>` +
		`</pivotTableDefinition>`

	pcDefXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<pivotCacheDefinition xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" recordCount="4">` +
		`<cacheSource type="worksheet"><worksheetSource ref="$A$1:$D$10" sheet="RawData"/></cacheSource>` +
		`</pivotCacheDefinition>`

	patch := pivotPackagePatch{
		extraFiles: map[string][]byte{
			"xl/pivotTables/pivotTable1.xml":                     []byte(ptXML),
			"xl/pivotTables/_rels/pivotTable1.xml.rels":          newRelsDocument(`<Relationship Id="rId1" Type="` + relTypePivotCacheDef + `" Target="../pivotCache/pivotCacheDefinition1.xml"/>`),
			"xl/pivotCache/pivotCacheDefinition1.xml":            []byte(pcDefXML),
			"xl/pivotCache/_rels/pivotCacheDefinition1.xml.rels": newRelsDocument(`<Relationship Id="rId1" Type="` + relTypePivotCacheRec + `" Target="pivotCacheRecords1.xml"/>`),
		},
		sheetRelsEntries: map[string]string{
			"xl/worksheets/_rels/sheet2.xml.rels": `<Relationship Id="rId1" Type="` + relTypePivotTable + `" Target="../pivotTables/pivotTable1.xml"/>`,
		},
	}

	zipBytes := buildSyntheticPivotZip(t, patch)
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	zipIndex := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		zipIndex[f.Name] = f
	}

	// Verify XML well-formedness of our synthetic test input as well.
	var v any
	if err := xml.Unmarshal([]byte(ptXML), &v); err != nil {
		t.Fatalf("xml.Unmarshal ptXML: %v", err)
	}

	wb := workbook.New()
	wb.Sheets[0].Name = "RawData"
	sh2, err := wb.AddSheet("Pivot")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}

	readSheetPivotTables(zr, zipIndex, "xl/worksheets/sheet2.xml", wb, sh2)
	pm := sh2.Pivot
	if pm == nil {
		t.Fatal("expected sh2.Pivot to be populated")
	}
	if pm.SourceSheetID != wb.Sheets[0].ID {
		t.Errorf("SourceSheetID = %q, want %q", pm.SourceSheetID, wb.Sheets[0].ID)
	}
	wantRange := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 9, Col: 3}}
	if pm.SourceRange != wantRange {
		t.Errorf("SourceRange = %+v, want %+v", pm.SourceRange, wantRange)
	}
	if !reflect.DeepEqual(pm.RowFieldCols, []int32{0}) || pm.RowFieldCol != 0 {
		t.Errorf("unexpected RowFieldCols=%+v RowFieldCol=%d", pm.RowFieldCols, pm.RowFieldCol)
	}
	if !reflect.DeepEqual(pm.ColFieldCols, []int32{1}) || pm.ColFieldCol != 1 {
		t.Errorf("unexpected ColFieldCols=%+v ColFieldCol=%d", pm.ColFieldCols, pm.ColFieldCol)
	}
	if pm.FilterFieldCol != 3 {
		t.Errorf("FilterFieldCol = %d, want 3", pm.FilterFieldCol)
	}
	if len(pm.ValueFields) != 1 || pm.ValueFields[0].Col != 2 || pm.ValueFields[0].Agg != "AVERAGE" || pm.ValueFields[0].ShowAs != "pct_row" || pm.ValueFields[0].Label != "Avg Sales" {
		t.Errorf("unexpected ValueFields: %+v", pm.ValueFields)
	}
}

func TestEmbeddedPivotsRoundTrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]
	data := [][]any{{"Dept", "Sales"}, {"A", 10.0}, {"B", 20.0}, {"A", 30.0}}
	for r, row := range data {
		for c, v := range row {
			ref := coord.CellRef{Row: int32(r), Col: int32(c)}
			switch x := v.(type) {
			case string:
				sh.Grid.SetValue(ref, value.String(x))
			case float64:
				sh.Grid.SetValue(ref, value.Number(x))
			}
		}
	}
	meta := workbook.PivotMeta{
		SourceSheetID: sh.ID, SourceRange: rng("A1:B4"), RowFieldCol: 0, SubRowFieldCol: -1, ColFieldCol: -1,
		ValueFieldCol: 1, FilterFieldCol: -1, Agg: "SUM",
	}
	put := func(r, c int32, v value.Value) { sh.Grid.SetValue(coord.CellRef{Row: r, Col: c}, v) }
	put(0, 4, value.String("Dept"))
	put(0, 5, value.String("SUM"))
	put(1, 4, value.String("A"))
	put(1, 5, value.Number(40))
	put(2, 4, value.String("B"))
	put(2, 5, value.Number(20))
	sh.EmbeddedPivots = []workbook.EmbeddedPivot{
		{ID: "p1", Anchor: cell("E1"), Extent: rng("E1:F3"), Meta: meta},
		{ID: "p2", Anchor: cell("H1"), Extent: rng("H1:I3"), Meta: meta},
	}
	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatal(err)
	}
	got, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	g := got.Sheets[0]
	if g.Pivot != nil {
		t.Fatal("worksheet with data beside the pivot must not become a pivot sheet")
	}
	if len(g.EmbeddedPivots) != 2 {
		t.Fatalf("embedded pivots after reopen = %d, want 2", len(g.EmbeddedPivots))
	}
	if g.EmbeddedPivots[0].Extent != rng("E1:F3") || g.EmbeddedPivots[1].Anchor != cell("H1") {
		t.Fatalf("locations lost: %+v", g.EmbeddedPivots)
	}
	if g.EmbeddedPivots[0].Meta.SourceRange != rng("A1:B4") || g.EmbeddedPivots[0].Meta.Agg != "SUM" {
		t.Fatalf("settings lost: %+v", g.EmbeddedPivots[0].Meta)
	}
}
