package bench

import (
	"archive/zip"
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// Spec parameterizes a synthetic workbook for benchmarks.
type Spec struct {
	Sheets           int
	Rows             int
	ValueCols        int
	FormulaCols      int
	SharedStringPool int
	WithStyles       bool
}

// SpecCI returns a medium fixture (~100k formulas) suitable for fast CI comparisons.
func SpecCI() Spec {
	return Spec{
		Sheets:           2,
		Rows:             25000,
		ValueCols:        4,
		FormulaCols:      2,
		SharedStringPool: 4000,
		WithStyles:       true,
	}
}

// Spec50MB returns a fixture calibrated to produce a ~50+ MB compressed .xlsx archive.
func Spec50MB() Spec {
	return Spec{
		Sheets:           4,
		Rows:             135000,
		ValueCols:        8,
		FormulaCols:      2,
		SharedStringPool: 40000,
		WithStyles:       true,
	}
}

// Spec100MB returns a fixture calibrated to produce a ~100+ MB compressed .xlsx archive.
func Spec100MB() Spec {
	return Spec{
		Sheets:           5,
		Rows:             216000,
		ValueCols:        8,
		FormulaCols:      2,
		SharedStringPool: 60000,
		WithStyles:       true,
	}
}

// Spec1MFormulas returns a fixture containing 1,000,000 formulas (4 sheets * 50k rows * 5 formulas).
func Spec1MFormulas() Spec {
	return Spec{
		Sheets:           4,
		Rows:             50000,
		ValueCols:        4,
		FormulaCols:      5,
		SharedStringPool: 1000,
		WithStyles:       false,
	}
}

// SpecSaveCI returns a medium workbook (~20k cells) for CI save benchmarks.
func SpecSaveCI() Spec {
	return Spec{
		Sheets:           2,
		Rows:             2000,
		ValueCols:        4,
		FormulaCols:      1,
		SharedStringPool: 500,
		WithStyles:       true,
	}
}

// SpecSaveLarge returns a large workbook (~200k cells) for save throughput benchmarks.
func SpecSaveLarge() Spec {
	return Spec{
		Sheets:           2,
		Rows:             20000,
		ValueCols:        4,
		FormulaCols:      1,
		SharedStringPool: 2000,
		WithStyles:       true,
	}
}

func normalizeSpec(s Spec) Spec {
	if s.Sheets <= 0 {
		s.Sheets = 1
	}
	if s.Rows <= 0 {
		s.Rows = 100
	}
	if s.ValueCols <= 0 {
		s.ValueCols = 2
	}
	if s.SharedStringPool <= 0 {
		s.SharedStringPool = 100
	}
	return s
}

func colLetters(total int) []string {
	cols := make([]string, total)
	for i := 0; i < total; i++ {
		cols[i] = coord.ColToName(int32(i))
	}
	return cols
}

func sharedStringValue(idx int) string {
	const prefixes = 6
	switch idx % prefixes {
	case 0:
		return fmt.Sprintf("Account-%06d-OpEx", idx)
	case 1:
		return fmt.Sprintf("Region-%02d-Segment-%05d", idx%47, idx)
	case 2:
		return fmt.Sprintf("SKU-%06X-Unit", idx*7919+13)
	case 3:
		return fmt.Sprintf("Dept-%03d-CostCenter-%04d", idx%97, idx)
	case 4:
		return fmt.Sprintf("Invoice-%07d-Posted", idx*104729)
	default:
		return fmt.Sprintf("Project-%05d-Alpha", idx)
	}
}

func deterministicFloat(sheetIdx, row, col int) float64 {
	// Fast SplitMix-style hash mapped to varied 2-decimal numbers so XML deflates realistically.
	x := uint64(sheetIdx+1)*0x9e3779b97f4a7c15 ^ uint64(row+1)*0xbf58476d1ce4e5b9 ^ uint64(col+1)*0x94d049bb133111eb
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	x ^= x >> 31
	cents := int64(x % 99999999)
	return float64(cents) / 100.0
}

// GenerateXLSX streams a synthetic .xlsx workbook directly to path and returns its byte size.
func GenerateXLSX(path string, spec Spec) (int64, error) {
	spec = normalizeSpec(spec)
	f, err := os.Create(path)
	if err != nil {
		return 0, fmt.Errorf("bench: create %q: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	bw := bufio.NewWriterSize(f, 512*1024)
	zw := zip.NewWriter(bw)

	if err := writeContentTypesXML(zw, spec.Sheets); err != nil {
		return 0, err
	}
	if err := writeRootRelsXML(zw); err != nil {
		return 0, err
	}
	if err := writeWorkbookXML(zw, spec.Sheets); err != nil {
		return 0, err
	}
	if err := writeWorkbookRelsXML(zw, spec.Sheets); err != nil {
		return 0, err
	}
	if err := writeStylesXML(zw); err != nil {
		return 0, err
	}
	if err := writeSharedStringsXML(zw, spec.SharedStringPool); err != nil {
		return 0, err
	}

	totalCols := spec.ValueCols + spec.FormulaCols
	colNames := colLetters(totalCols)
	for s := 0; s < spec.Sheets; s++ {
		if err := writeWorksheetXML(zw, s, spec, colNames); err != nil {
			return 0, err
		}
	}

	if err := zw.Close(); err != nil {
		return 0, fmt.Errorf("bench: close zip: %w", err)
	}
	if err := bw.Flush(); err != nil {
		return 0, fmt.Errorf("bench: flush file: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, fmt.Errorf("bench: stat %q: %w", path, err)
	}
	return info.Size(), nil
}

func writeZipString(zw *zip.Writer, name, body string) error {
	w, err := zw.Create(name)
	if err != nil {
		return fmt.Errorf("bench: create entry %s: %w", name, err)
	}
	_, err = w.Write([]byte(body))
	return err
}

func writeContentTypesXML(zw *zip.Writer, sheets int) error {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	b.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	b.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	b.WriteString(`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	b.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	b.WriteString(`<Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/>`)
	for i := 1; i <= sheets; i++ {
		fmt.Fprintf(&b, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i)
	}
	b.WriteString(`</Types>`)
	return writeZipString(zw, "[Content_Types].xml", b.String())
}

func writeRootRelsXML(zw *zip.Writer) error {
	const body = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
		`</Relationships>`
	return writeZipString(zw, "_rels/.rels", body)
}

func writeWorkbookXML(zw *zip.Writer, sheets int) error {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`)
	for i := 1; i <= sheets; i++ {
		fmt.Fprintf(&b, `<sheet name="Sheet%d" sheetId="%d" r:id="rId%d"/>`, i, i, i)
	}
	b.WriteString(`</sheets></workbook>`)
	return writeZipString(zw, "xl/workbook.xml", b.String())
}

func writeWorkbookRelsXML(zw *zip.Writer, sheets int) error {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i := 1; i <= sheets; i++ {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i, i)
	}
	fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, sheets+1)
	fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/>`, sheets+2)
	b.WriteString(`</Relationships>`)
	return writeZipString(zw, "xl/_rels/workbook.xml.rels", b.String())
}

func writeStylesXML(zw *zip.Writer) error {
	const body = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<numFmts count="1"><numFmt numFmtId="164" formatCode="#,##0.00"/></numFmts>` +
		`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
		`<fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FFF3F4F6"/></patternFill></fill></fills>` +
		`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
		`<cellXfs count="4">` +
		`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
		`<xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyFont="1" applyFill="1"/>` +
		`<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
		`<xf numFmtId="10" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
		`</cellXfs>` +
		`</styleSheet>`
	return writeZipString(zw, "xl/styles.xml", body)
}

func writeSharedStringsXML(zw *zip.Writer, pool int) error {
	w, err := zw.Create("xl/sharedStrings.xml")
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(w, 256*1024)
	_, _ = fmt.Fprintf(bw, `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="%d" uniqueCount="%d">`, pool, pool)
	for i := 0; i < pool; i++ {
		_, _ = bw.WriteString(`<si><t>`)
		_, _ = bw.WriteString(sharedStringValue(i))
		_, _ = bw.WriteString(`</t></si>`)
	}
	_, _ = bw.WriteString(`</sst>`)
	return bw.Flush()
}

func writeWorksheetXML(zw *zip.Writer, sheetIdx int, spec Spec, colNames []string) error {
	entry := fmt.Sprintf("xl/worksheets/sheet%d.xml", sheetIdx+1)
	w, err := zw.Create(entry)
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(w, 512*1024)
	totalCols := spec.ValueCols + spec.FormulaCols
	lastCol := colNames[totalCols-1]

	_, _ = fmt.Fprintf(bw, `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	_, _ = fmt.Fprintf(bw, `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	_, _ = fmt.Fprintf(bw, `<dimension ref="A1:%s%d"/>`, lastCol, spec.Rows+1)
	_, _ = bw.WriteString(`<sheetData>`)

	// Header row
	_, _ = bw.WriteString(`<row r="1">`)
	for c := 0; c < totalCols; c++ {
		_, _ = bw.WriteString(`<c r="`)
		_, _ = bw.WriteString(colNames[c])
		_, _ = bw.WriteString(`1"`)
		if spec.WithStyles {
			_, _ = bw.WriteString(` s="1"`)
		}
		_, _ = bw.WriteString(` t="s"><v>`)
		_, _ = bw.WriteString(strconv.Itoa(c % spec.SharedStringPool))
		_, _ = bw.WriteString(`</v></c>`)
	}
	_, _ = bw.WriteString(`</row>`)

	buf := make([]byte, 0, 128)
	rowNumBuf := make([]byte, 0, 16)
	valBuf := make([]byte, 0, 32)
	pool := uint64(spec.SharedStringPool)

	for r := 2; r <= spec.Rows+1; r++ {
		rowNumBuf = strconv.AppendInt(rowNumBuf[:0], int64(r), 10)
		_, _ = bw.WriteString(`<row r="`)
		_, _ = bw.Write(rowNumBuf)
		_, _ = bw.WriteString(`">`)

		var firstVal, secondVal float64
		for c := 0; c < spec.ValueCols; c++ {
			buf = buf[:0]
			buf = append(buf, `<c r="`...)
			buf = append(buf, colNames[c]...)
			buf = append(buf, rowNumBuf...)
			buf = append(buf, '"')

			// Put strings in col 2 (and every 4th col thereafter) so formula inputs cols 0 & 1 are always numbers.
			if c >= 2 && c%3 == 2 {
				if spec.WithStyles {
					buf = append(buf, ` s="0"`...)
				}
				buf = append(buf, ` t="s"><v>`...)
				strIdx := (uint64(sheetIdx)*1315423911 + uint64(r)*2654435761 + uint64(c)*97) % pool
				buf = strconv.AppendUint(buf, strIdx, 10)
				buf = append(buf, `</v></c>`...)
			} else {
				v := deterministicFloat(sheetIdx, r, c)
				switch c {
				case 0:
					firstVal = v
				case 1:
					secondVal = v
				}
				if spec.WithStyles {
					buf = append(buf, ` s="2"`...)
				}
				buf = append(buf, `><v>`...)
				valBuf = strconv.AppendFloat(valBuf[:0], v, 'f', 2, 64)
				buf = append(buf, valBuf...)
				buf = append(buf, `</v></c>`...)
			}
			_, _ = bw.Write(buf)
		}

		for fc := 0; fc < spec.FormulaCols; fc++ {
			c := spec.ValueCols + fc
			buf = buf[:0]
			buf = append(buf, `<c r="`...)
			buf = append(buf, colNames[c]...)
			buf = append(buf, rowNumBuf...)
			buf = append(buf, '"')
			if spec.WithStyles {
				buf = append(buf, ` s="2"`...)
			}
			buf = append(buf, `><f>`...)
			var cached float64
			switch fc % 3 {
			case 0:
				// =A2+B2*1.05
				buf = append(buf, 'A')
				buf = append(buf, rowNumBuf...)
				buf = append(buf, '+')
				buf = append(buf, 'B')
				buf = append(buf, rowNumBuf...)
				buf = append(buf, "*1.05"...)
				cached = firstVal + secondVal*1.05
			case 1:
				// =SUM(A2:B2)
				buf = append(buf, "SUM(A"...)
				buf = append(buf, rowNumBuf...)
				buf = append(buf, ':')
				buf = append(buf, 'B')
				buf = append(buf, rowNumBuf...)
				buf = append(buf, ')')
				cached = firstVal + secondVal
			default:
				// =A2-B2*0.25
				buf = append(buf, 'A')
				buf = append(buf, rowNumBuf...)
				buf = append(buf, '-')
				buf = append(buf, 'B')
				buf = append(buf, rowNumBuf...)
				buf = append(buf, "*0.25"...)
				cached = firstVal - secondVal*0.25
			}
			buf = append(buf, `</f><v>`...)
			valBuf = strconv.AppendFloat(valBuf[:0], cached, 'f', 4, 64)
			buf = append(buf, valBuf...)
			buf = append(buf, `</v></c>`...)
			_, _ = bw.Write(buf)
		}

		_, _ = bw.WriteString(`</row>`)
	}

	_, _ = bw.WriteString(`</sheetData></worksheet>`)
	return bw.Flush()
}

// GenerateWorkbook constructs an in-memory Workbook matching spec without disk I/O.
func GenerateWorkbook(spec Spec) *workbook.Workbook {
	spec = normalizeSpec(spec)
	wb := workbook.New()
	wb.Sheets = wb.Sheets[:0]

	var styleNum uint32
	if spec.WithStyles {
		styleNum = wb.Styles.Intern(style.Style{NumFmt: "#,##0.00"})
	}
	stringsPool := make([]string, spec.SharedStringPool)
	for i := range stringsPool {
		stringsPool[i] = sharedStringValue(i)
	}

	for s := 0; s < spec.Sheets; s++ {
		sh := workbook.NewSheet(fmt.Sprintf("sheet-%d", s+1), fmt.Sprintf("Sheet%d", s+1))
		wb.Sheets = append(wb.Sheets, sh)
		if s == 0 {
			wb.ActiveSheetID = sh.ID
		}

		for r := int32(1); r <= int32(spec.Rows); r++ {
			rowStr := strconv.Itoa(int(r + 1))
			for c := int32(0); c < int32(spec.ValueCols); c++ {
				ref := coord.CellRef{Row: r, Col: c}
				var rec storage.CellRecord
				if c >= 2 && c%3 == 2 {
					idx := int((uint64(s)*1315423911 + uint64(r+1)*2654435761 + uint64(c)*97) % uint64(spec.SharedStringPool))
					sh.Grid.ApplyValue(&rec, value.String(stringsPool[idx]))
				} else {
					sh.Grid.ApplyValue(&rec, value.Number(deterministicFloat(s, int(r+1), int(c))))
					rec.StyleID = styleNum
				}
				sh.Grid.SetRecord(ref, rec)
			}
			for fc := 0; fc < spec.FormulaCols; fc++ {
				c := int32(spec.ValueCols + fc)
				ref := coord.CellRef{Row: r, Col: c}
				var raw string
				switch fc % 3 {
				case 0:
					raw = "=A" + rowStr + "+B" + rowStr + "*1.05"
				case 1:
					raw = "=SUM(A" + rowStr + ":B" + rowStr + ")"
				default:
					raw = "=A" + rowStr + "-B" + rowStr + "*0.25"
				}
				sh.Grid.SetRecord(ref, storage.CellRecord{
					FormulaID: sh.InternFormula(raw),
					StyleID:   styleNum,
				})
			}
		}
	}
	return wb
}
