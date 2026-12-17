package xlsxio

import (
	"path/filepath"
	"testing"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestXLSXAtomicWriteAndReadRoundTrip(t *testing.T) {
	wb := workbook.New()
	wb.Recalc = dag.NewEngine(nil)
	hist := command.NewHistory(50)
	sid := wb.ActiveSheetID

	_, _ = hist.Execute(wb, &command.SetCellInputCommand{SheetID: sid, Ref: coord.CellRef{Row: 0, Col: 0}, Raw: "Price"})
	_, _ = hist.Execute(wb, &command.SetCellInputCommand{SheetID: sid, Ref: coord.CellRef{Row: 1, Col: 0}, Raw: "150"})
	_, _ = hist.Execute(wb, &command.SetCellInputCommand{SheetID: sid, Ref: coord.CellRef{Row: 2, Col: 0}, Raw: "=A2*2"})
	_, _ = hist.Execute(wb, &command.PatchRangeStyleCommand{
		SheetID: sid,
		Range:   coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 0, Col: 0}},
		Patch: func(s style.Style) style.Style {
			s.Font.Bold = true
			s.FillColor = "#E0F2FE"
			return s
		},
	})
	_ = wb.ActiveSheet().AddMerge(coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 1}, End: coord.CellRef{Row: 0, Col: 2}})
	wb.ActiveSheet().Freeze = workbook.FreezePanes{Rows: 1, Cols: 0}
	wb.ActiveSheet().SetColWidth(0, 160)
	wb.ActiveSheet().Comments[coord.CellRef{Row: 0, Col: 0}] = "Unit price in RUB"
	wb.ActiveSheet().Hyperlinks[coord.CellRef{Row: 1, Col: 0}] = "https://opengrid.dev"
	wb.ActiveSheet().Validations = append(wb.ActiveSheet().Validations, workbook.ValidationRule{
		ID: "v1", Range: coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 3}, End: coord.CellRef{Row: 5, Col: 3}},
		Kind: workbook.ValList, Options: []string{"Draft", "Done"}, AllowBlank: true, Strict: true,
	})
	wb.ActiveSheet().CFRules = append(wb.ActiveSheet().CFRules, workbook.CFRule{
		ID: "cf1", Range: coord.RangeRef{Start: coord.CellRef{Row: 1, Col: 0}, End: coord.CellRef{Row: 2, Col: 0}},
		Kind: workbook.CFDataBar, BarColor: "#3B82F6",
	})
	_ = wb.DefineName("TaxRate", "0.2")

	tmpFile := filepath.Join(t.TempDir(), "report.xlsx")
	if err := WriteFileAtomic(tmpFile, wb); err != nil {
		t.Fatalf("WriteFileAtomic error: %v", err)
	}

	loaded, err := ReadFile(tmpFile)
	if err != nil {
		t.Fatalf("ReadFile error: %v", err)
	}
	eng := dag.NewEngine(nil)
	loaded.Recalc = eng
	eng.RecalcAll(loaded)

	sh := loaded.ActiveSheet()
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 0}); got != value.String("Price") {
		t.Errorf("A1 = %+v, want Price", got)
	}
	if got := sh.RawInputAt(coord.CellRef{Row: 2, Col: 0}); got != "=A2*2" {
		t.Errorf("A3 formula = %q, want =A2*2", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 2, Col: 0}); got != value.Number(300) {
		t.Errorf("A3 value = %+v, want 300", got)
	}
	if got := sh.Comments[coord.CellRef{Row: 0, Col: 0}]; got != "Unit price in RUB" {
		t.Errorf("A1 comment = %q, want 'Unit price in RUB'", got)
	}
	if got := sh.Hyperlinks[coord.CellRef{Row: 1, Col: 0}]; got != "https://opengrid.dev" {
		t.Errorf("A2 hyperlink = %q, want https://opengrid.dev", got)
	}
	if ref, ok := loaded.ResolveName("TaxRate"); !ok || ref != "0.2" {
		t.Errorf("DefinedName TaxRate = (%q, %v), want ('0.2', true)", ref, ok)
	}
	recA1 := sh.Grid.GetRecord(coord.CellRef{Row: 0, Col: 0})
	stA1 := loaded.Styles.Get(recA1.StyleID)
	if !stA1.Font.Bold || stA1.FillColor != "#E0F2FE" {
		t.Errorf("A1 style lost on round-trip: %+v", stA1)
	}
	if len(sh.Merges) != 1 {
		t.Errorf("merges count = %d, want 1", len(sh.Merges))
	}
	if sh.Freeze.Rows != 1 {
		t.Errorf("freeze rows = %d, want 1", sh.Freeze.Rows)
	}
}

func TestXLSXPasswordProtectedRoundTrip(t *testing.T) {
	wb := workbook.New()
	wb.ActiveSheet().Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Secret Budget"))
	tmp := filepath.Join(t.TempDir(), "secret.xlsx")

	if err := WriteFileAtomicWithPassword(tmp, wb, "ubuntu2026"); err != nil {
		t.Fatalf("WriteFileAtomicWithPassword error: %v", err)
	}
	if _, err := ReadFile(tmp); err == nil {
		t.Fatal("expected error opening encrypted xlsx without password")
	}
	loaded, err := ReadFileWithPassword(tmp, "ubuntu2026")
	if err != nil {
		t.Fatalf("ReadFileWithPassword error: %v", err)
	}
	if got := loaded.ActiveSheet().ValueAt(coord.CellRef{Row: 0, Col: 0}); got != value.String("Secret Budget") {
		t.Errorf("A1 = %+v, want Secret Budget", got)
	}
}

func TestXLSXWave4TablesRotationAndPicturesRoundTrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Item"))
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("Total"))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.String("Server"))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 1}, value.Number(2500))

	// Apply rotated text style (+45 deg) to B1.
	st := wb.Styles.Get(style.DefaultStyleID)
	st.Align.Rotation = 45
	st.Align.Vertical = style.VAlignTop
	sid := wb.Styles.Intern(st)
	rec := sh.Grid.GetRecord(coord.CellRef{Row: 0, Col: 1})
	rec.StyleID = sid
	sh.Grid.SetRecord(coord.CellRef{Row: 0, Col: 1}, rec)

	// Add Structured Table.
	sh.Tables = append(sh.Tables, workbook.TableSpec{
		Name:           "Inventory",
		Range:          coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 1, Col: 1}},
		HasHeaderRow:   true,
		ShowRowStripes: true,
	})

	// Add valid 1x1 PNG embedded picture.
	const onePxPNG = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	sh.Images = append(sh.Images, workbook.ImageSpec{
		ID:      "logo-1",
		Anchor:  coord.CellRef{Row: 0, Col: 3},
		X:       320,
		Y:       10,
		Width:   120,
		Height:  80,
		DataURL: onePxPNG,
		Ext:     ".png",
	})

	tmp := filepath.Join(t.TempDir(), "wave4.xlsx")
	if err := WriteFileAtomic(tmp, wb); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	loaded, err := ReadFile(tmp)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	lsh := loaded.ActiveSheet()
	gotSt := loaded.Styles.Get(lsh.Grid.GetRecord(coord.CellRef{Row: 0, Col: 1}).StyleID)
	if gotSt.Align.Rotation != 45 || gotSt.Align.Vertical != style.VAlignTop {
		t.Errorf("B1 alignment round-trip lost: %+v", gotSt.Align)
	}
	if len(lsh.Tables) != 1 || lsh.Tables[0].Name != "Inventory" {
		t.Errorf("Tables round-trip failed: %+v", lsh.Tables)
	}
	if len(lsh.Images) != 1 || lsh.Images[0].Anchor != (coord.CellRef{Row: 0, Col: 3}) {
		t.Errorf("Images round-trip failed: %+v", lsh.Images)
	}
}

func TestReadSharedStringsSelfClosingAndMultiAreaCF(t *testing.T) {
	rawZip := buildMinimalZip(t, map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?>` +
			`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-officedocument.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`<Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/>` +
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
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/>` +
			`</Relationships>`,
		"xl/sharedStrings.xml": `<?xml version="1.0" encoding="UTF-8"?>` +
			`<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="3" uniqueCount="3">` +
			`<si/><si><t>Hello</t></si><si><t>World</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8"?>` +
			`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` +
			`<row r="1"><c r="A1" t="s"><v>0</v></c></row>` +
			`<row r="2"><c r="A2" t="s"><v>1</v></c></row>` +
			`<row r="3"><c r="A3" t="s"><v>2</v></c></row>` +
			`</sheetData>` +
			`<conditionalFormatting sqref="A1:A10 C1:C10"><cfRule type="cellIs" operator="greaterThan" priority="1"><formula>10</formula></cfRule></conditionalFormatting>` +
			`<conditionalFormatting><cfRule type="cellIs" operator="lessThan" priority="2"><formula>5</formula></cfRule></conditionalFormatting>` +
			`</worksheet>`,
	})

	wb, err := Read(rawZip)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	sh := wb.Sheets[0]
	if got := sh.Grid.GetValue(coord.CellRef{Row: 0, Col: 0}).DisplayString(); got != "" {
		t.Fatalf("A1 = %q, want empty string", got)
	}
	if got := sh.Grid.GetValue(coord.CellRef{Row: 1, Col: 0}).DisplayString(); got != "Hello" {
		t.Fatalf("A2 = %q, want %q", got, "Hello")
	}
	if got := sh.Grid.GetValue(coord.CellRef{Row: 2, Col: 0}).DisplayString(); got != "World" {
		t.Fatalf("A3 = %q, want %q", got, "World")
	}

	if len(sh.CFRules) != 2 {
		t.Fatalf("CFRules count = %d, want 2 (%+v)", len(sh.CFRules), sh.CFRules)
	}
	wantA := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 9, Col: 0}}
	wantC := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 2}, End: coord.CellRef{Row: 9, Col: 2}}
	if sh.CFRules[0].Range != wantA || sh.CFRules[1].Range != wantC {
		t.Fatalf("multi-area CF ranges = (%v, %v), want (%v, %v)", sh.CFRules[0].Range, sh.CFRules[1].Range, wantA, wantC)
	}
}
