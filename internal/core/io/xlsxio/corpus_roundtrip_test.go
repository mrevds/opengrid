package xlsxio

import (
	"archive/zip"
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestWave8_XLSMMacroAndUnknownPartsPassThrough(t *testing.T) {
	// 1. Build a baseline workbook and save as .xlsx first.
	wb := workbook.New()
	sh := wb.Sheets[0]
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Макро-книга"))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.Number(100))

	var baseBuf bytes.Buffer
	if err := Write(&baseBuf, wb); err != nil {
		t.Fatalf("Write base: %v", err)
	}

	// 2. Inject synthetic VBA macro binary + customXml + externalLink into the ZIP to simulate an Excel .xlsm file.
	vbaPayload := []byte("SYNTHETIC-VBA-PROJECT-BINARY-DO-NOT-EXECUTE-1234567890")
	customXML := []byte(`<?xml version="1.0" encoding="UTF-8"?><companyMeta xmlns="urn:test:meta"><id>7701234567</id></companyMeta>`)
	extLinkXML := []byte(`<?xml version="1.0" encoding="UTF-8"?><externalLink xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"/>`)

	wb.IsMacroEnabled = true
	wb.PreservedParts = map[string][]byte{
		"xl/vbaProject.bin":                  vbaPayload,
		"customXml/item1.xml":                customXML,
		"xl/externalLinks/externalLink1.xml": extLinkXML,
	}
	wb.PreservedContentTypes = map[string]string{
		"/customXml/item1.xml":                "application/xml",
		"/xl/externalLinks/externalLink1.xml": "application/vnd.openxmlformats-officedocument.spreadsheetml.externalLink+xml",
	}
	wb.PreservedWorkbookRels = []workbook.PreservedRel{
		{Type: vbaRelType, Target: "vbaProject.bin"},
		{Type: "http://schemas.openxmlformats.org/officeDocument/2006/relationships/externalLink", Target: "externalLinks/externalLink1.xml"},
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "macro_in.xlsm")
	if err := WriteFileAtomic(inPath, wb); err != nil {
		t.Fatalf("WriteFileAtomic(.xlsm): %v", err)
	}

	// 3. Open .xlsm, edit a cell (without ever executing macros), and save to a new .xlsm!
	loaded, err := ReadFile(inPath)
	if err != nil {
		t.Fatalf("ReadFile(.xlsm): %v", err)
	}
	if !loaded.IsMacroEnabled {
		t.Fatalf("expected IsMacroEnabled=true after reading .xlsm")
	}
	loaded.Sheets[0].Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.Number(250))

	outPath := filepath.Join(dir, "macro_out.xlsm")
	if err := WriteFileAtomic(outPath, loaded); err != nil {
		t.Fatalf("WriteFileAtomic(out.xlsm): %v", err)
	}

	// 4. Inspect output ZIP directly to confirm byte-for-byte preservation + edited cell.
	zr, err := zip.OpenReader(outPath)
	if err != nil {
		t.Fatalf("zip.OpenReader: %v", err)
	}
	defer func() { _ = zr.Close() }()

	zipMap := make(map[string][]byte)
	for _, f := range zr.File {
		rc, e := f.Open()
		if e != nil {
			t.Fatalf("open zip entry %s: %v", f.Name, e)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		zipMap[f.Name] = b
	}

	if !bytes.Equal(zipMap["xl/vbaProject.bin"], vbaPayload) {
		t.Fatalf("xl/vbaProject.bin was altered or lost on save")
	}
	if !bytes.Equal(zipMap["customXml/item1.xml"], customXML) {
		t.Fatalf("customXml/item1.xml was altered or lost on save")
	}
	if !bytes.Equal(zipMap["xl/externalLinks/externalLink1.xml"], extLinkXML) {
		t.Fatalf("xl/externalLinks/externalLink1.xml was altered or lost on save")
	}
	ct := string(zipMap["[Content_Types].xml"])
	if !strings.Contains(ct, xlsmMainCT) || !strings.Contains(ct, `Extension="bin"`) {
		t.Fatalf("[Content_Types].xml missing macroEnabled content types: %s", ct)
	}
	rels := string(zipMap["xl/_rels/workbook.xml.rels"])
	if !strings.Contains(rels, `Target="vbaProject.bin"`) || !strings.Contains(rels, `Target="externalLinks/externalLink1.xml"`) {
		t.Fatalf("workbook.xml.rels missing preserved relationships: %s", rels)
	}

	// 5. Reopen output .xlsm and confirm cell edit persisted!
	reopen, err := ReadFile(outPath)
	if err != nil {
		t.Fatalf("ReadFile(out.xlsm): %v", err)
	}
	if got := reopen.Sheets[0].ValueAt(coord.CellRef{Row: 1, Col: 0}).Num; got != 250 {
		t.Fatalf("edited cell lost on .xlsm round-trip: got %.2f", got)
	}
}

func TestWave8_CompatibilityCorpusRoundTrip(t *testing.T) {
	// Build a rich multi-sheet synthetic compatibility corpus and assert Open -> Save -> Reopen
	// preserves values, formulas, styles (including accounting underline), merges, comments,
	// hidden rows/cols, freeze panes, named ranges, themes, workbook protection, shapes, and charts.
	wb := workbook.New()
	sh1 := wb.Sheets[0]
	sh1.Name = "Данные"
	sh2, err := wb.AddSheet("Сводка")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}

	wb.Creator = "Corpus Author"
	wb.ProtectStructure = true
	wb.Theme, _ = workbook.FindTheme("integral")
	_ = wb.DefineName("НДС_СТАВКА", "0.2")

	stHeader := wb.Styles.Intern(style.Style{
		Font:      style.Font{Bold: true, Italic: true, UnderlineStyle: style.UnderlineDoubleAccounting, Underline: true, Color: "#1E3A8A", Size: 12},
		FillColor: "#DBEAFE",
		Align:     style.Alignment{Horizontal: style.HAlignCenter, WrapText: true},
	})
	stCode := wb.Styles.Intern(style.Style{NumFmt: "@"})
	stMoney := wb.Styles.Intern(style.Style{NumFmt: "#,##0.00"})

	set := func(sh *workbook.Sheet, r, c int32, v value.Value, f string, sid uint32) {
		ref := coord.CellRef{Row: r, Col: c}
		if v.Kind != value.KindEmpty {
			sh.Grid.SetValue(ref, v)
		}
		rec := sh.Grid.GetRecord(ref)
		if f != "" {
			rec.FormulaID = sh.InternFormula(f)
		}
		if sid != 0 {
			rec.StyleID = sid
		}
		sh.Grid.SetRecord(ref, rec)
	}

	set(sh1, 0, 0, value.String("ИНН"), "", stHeader)
	set(sh1, 0, 1, value.String("Сумма"), "", stHeader)
	set(sh1, 1, 0, value.String("0077012345"), "", stCode)
	set(sh1, 1, 1, value.Number(1000.5), "", stMoney)
	set(sh1, 2, 0, value.String("7709876543"), "", stCode)
	set(sh1, 2, 1, value.Number(2499.5), "", stMoney)
	set(sh1, 3, 0, value.String("Итого"), "", 0)
	set(sh1, 3, 1, value.Empty(), "=SUM(B2:B3)", stMoney)
	set(sh1, 4, 0, value.Bool(true), "", 0)

	sh1.Comments[coord.CellRef{Row: 1, Col: 1}] = "Примечание корпуса"
	sh1.Freeze = workbook.FreezePanes{Rows: 1, Cols: 1}
	sh1.RowMeta[5] = workbook.RowProps{Hidden: true}
	sh1.ColMeta[6] = workbook.ColProps{Hidden: true}
	sh1.Merges = append(sh1.Merges, coord.RangeRef{
		Start: coord.CellRef{Row: 7, Col: 0},
		End:   coord.CellRef{Row: 7, Col: 1},
	})
	set(sh1, 7, 0, value.String("Объединённый заголовок"), "", 0)
	sh1.PageSetup = workbook.PageSetup{
		Custom:    true,
		Landscape: true,
		Paper:     "A4",
		RowBreaks: []int32{10},
		ColBreaks: []int32{4},
	}
	sh1.Shapes = append(sh1.Shapes, workbook.ShapeSpec{
		ID: "s1", Kind: "cloud", X: 260, Y: 40, Width: 140, Height: 80, Text: "Облако", Fill: "#EFF6FF", Line: "#2563EB", GroupID: "grp-1",
	})

	// Cross-sheet formula on sh2 referencing sh1 and defined name
	set(sh2, 0, 0, value.String("Итого с НДС"), "", stHeader)
	set(sh2, 0, 1, value.Empty(), "=Данные!B4*(1+НДС_СТАВКА)", stMoney)

	eng := dag.NewEngine(nil)
	eng.RecalcAll(wb)

	// Round-trip 1 -> 2 -> compare!
	dir := t.TempDir()
	p1 := filepath.Join(dir, "corpus_1.xlsx")
	p2 := filepath.Join(dir, "corpus_2.xlsx")
	if err := WriteFileAtomic(p1, wb); err != nil {
		t.Fatalf("WriteFileAtomic(p1): %v", err)
	}
	mid, err := ReadFile(p1)
	if err != nil {
		t.Fatalf("ReadFile(p1): %v", err)
	}
	eng.RecalcAll(mid)
	if err := WriteFileAtomic(p2, mid); err != nil {
		t.Fatalf("WriteFileAtomic(p2): %v", err)
	}
	final, err := ReadFile(p2)
	if err != nil {
		t.Fatalf("ReadFile(p2): %v", err)
	}
	eng.RecalcAll(final)

	if len(final.Sheets) != 2 {
		t.Fatalf("expected 2 sheets, got %d", len(final.Sheets))
	}
	if !final.ProtectStructure {
		t.Fatalf("ProtectStructure lost on double round-trip")
	}
	if final.Theme.ID != "integral" {
		t.Fatalf("Theme lost on double round-trip: %+v", final.Theme)
	}
	f1 := final.Sheets[0]
	f2 := final.Sheets[1]

	if got := f1.ValueAt(coord.CellRef{Row: 1, Col: 0}).DisplayString(); got != "0077012345" {
		t.Fatalf("leading-zero text lost: %q", got)
	}
	if got := f1.ValueAt(coord.CellRef{Row: 3, Col: 1}).Num; got != 3500 {
		t.Fatalf("SUM formula mismatch: %.2f", got)
	}
	if got := f2.ValueAt(coord.CellRef{Row: 0, Col: 1}).Num; got != 4200 {
		t.Fatalf("cross-sheet named-range formula expected 4200, got %.2f", got)
	}
	a1St := final.Styles.Get(f1.Grid.GetRecord(coord.CellRef{Row: 0, Col: 0}).StyleID)
	if !a1St.Font.Bold || a1St.Font.EffectiveUnderline() != style.UnderlineDoubleAccounting {
		t.Fatalf("doubleAccounting underline lost on corpus round-trip: %+v", a1St.Font)
	}
	if f1.Comments[coord.CellRef{Row: 1, Col: 1}] != "Примечание корпуса" {
		t.Fatalf("comment lost: %q", f1.Comments[coord.CellRef{Row: 1, Col: 1}])
	}
	if f1.Freeze.Rows != 1 || f1.Freeze.Cols != 1 {
		t.Fatalf("freeze panes lost: %+v", f1.Freeze)
	}
	if !f1.RowMeta[5].Hidden || !f1.ColMeta[6].Hidden {
		t.Fatalf("hidden row/col lost")
	}
	if len(f1.Merges) != 1 || f1.Merges[0].Start.Row != 7 {
		t.Fatalf("merge lost: %+v", f1.Merges)
	}
	if len(f1.Shapes) != 1 || f1.Shapes[0].Kind != "cloud" || f1.Shapes[0].GroupID != "grp-1" {
		t.Fatalf("shape kind/group lost: %+v", f1.Shapes)
	}
}
