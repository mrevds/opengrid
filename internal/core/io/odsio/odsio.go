// Package odsio reads and writes OpenDocument Spreadsheet (.ods, ODF 1.2/1.3) files
// Package odsio reads and writes OpenDocument Spreadsheets (.ods) XML-compatible with LibreOffice Calc and Excel.
package odsio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

const odsMimeType = "application/vnd.oasis.opendocument.spreadsheet"

// ReadFile opens an .ods file from disk and parses it into a Workbook.
func ReadFile(path string) (*workbook.Workbook, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("odsio: read file: %w", err)
	}
	wb, err := ReadBytes(raw)
	if err != nil {
		return nil, err
	}
	wb.FilePath = path
	return wb, nil
}

// WriteFileAtomic writes wb as a standards-compliant .ods archive using atomic temp+rename.
func WriteFileAtomic(path string, wb *workbook.Workbook) error {
	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".opengrid-*.ods.tmp")
	if err != nil {
		return fmt.Errorf("odsio: create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("odsio: write temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("odsio: sync temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("odsio: close temp: %w", err)
	}
	_ = os.Chmod(tmpPath, 0o644)
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("odsio: rename temp: %w", err)
	}
	cleanup = false
	return nil
}

// Write serializes wb into an ODF 1.2 .ods ZIP archive.
func Write(w io.Writer, wb *workbook.Workbook) error {
	zw := zip.NewWriter(w)

	// 1. Per OASIS ODF spec, mimetype MUST be the first entry and stored uncompressed (Store).
	mh := &zip.FileHeader{Name: "mimetype", Method: zip.Store}
	mw, err := zw.CreateHeader(mh)
	if err != nil {
		_ = zw.Close()
		return err
	}
	if _, err := mw.Write([]byte(odsMimeType)); err != nil {
		_ = zw.Close()
		return err
	}

	writeEntry := func(name string, data []byte) error {
		ew, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = ew.Write(data)
		return err
	}

	if err := writeEntry("META-INF/manifest.xml", []byte(odsManifestXML)); err != nil {
		_ = zw.Close()
		return err
	}
	if err := writeEntry("meta.xml", buildMetaXML(wb)); err != nil {
		_ = zw.Close()
		return err
	}
	if err := writeEntry("styles.xml", []byte(odsStylesXML)); err != nil {
		_ = zw.Close()
		return err
	}
	if err := writeEntry("content.xml", buildContentXML(wb)); err != nil {
		_ = zw.Close()
		return err
	}
	return zw.Close()
}

const odsManifestXML = `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.2">
  <manifest:file-entry manifest:full-path="/" manifest:media-type="application/vnd.oasis.opendocument.spreadsheet"/>
  <manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>
  <manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/>
  <manifest:file-entry manifest:full-path="meta.xml" manifest:media-type="text/xml"/>
</manifest:manifest>`

const odsStylesXML = `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" office:version="1.2">
  <office:styles>
    <style:default-style style:family="table-cell">
      <style:text-properties fo:font-family="Calibri" fo:font-size="11pt"/>
    </style:default-style>
  </office:styles>
</office:document-styles>`

func buildMetaXML(wb *workbook.Workbook) []byte {
	author := strings.TrimSpace(wb.Creator)
	if author == "" {
		author = strings.TrimSpace(wb.Author)
	}
	if author == "" {
		author = "OpenGrid"
	}
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	b.WriteString(`<office:document-meta xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:meta="urn:oasis:names:tc:opendocument:xmlns:meta:1.0" office:version="1.2"><office:meta>`)
	b.WriteString(`<meta:generator>OpenGrid</meta:generator>`)
	b.WriteString(`<dc:creator>`)
	_ = xml.EscapeText(&b, []byte(author))
	b.WriteString(`</dc:creator>`)
	b.WriteString(`<dc:date>` + time.Now().UTC().Format(time.RFC3339) + `</dc:date>`)
	b.WriteString(`</office:meta></office:document-meta>`)
	return b.Bytes()
}

func buildContentXML(wb *workbook.Workbook) []byte {
	// Collect unique StyleIDs used across all sheets to emit <office:automatic-styles>.
	styleNames := make(map[uint32]string)
	var styleOrder []uint32
	for _, sh := range wb.Sheets {
		b, ok := sh.Grid.UsedBounds()
		if !ok {
			continue
		}
		for r := b.Start.Row; r <= b.End.Row; r++ {
			for c := b.Start.Col; c <= b.End.Col; c++ {
				sid := sh.Grid.GetRecord(coord.CellRef{Row: r, Col: c}).StyleID
				if sid != 0 {
					if _, exists := styleNames[sid]; !exists {
						styleNames[sid] = fmt.Sprintf("ce%d", len(styleOrder)+1)
						styleOrder = append(styleOrder, sid)
					}
				}
			}
		}
	}

	var out bytes.Buffer
	out.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	out.WriteString(`<office:document-content`)
	out.WriteString(` xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"`)
	out.WriteString(` xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"`)
	out.WriteString(` xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"`)
	out.WriteString(` xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"`)
	out.WriteString(` xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"`)
	out.WriteString(` xmlns:of="urn:oasis:names:tc:opendocument:xmlns:of:1.2"`)
	out.WriteString(` office:version="1.2">`)

	// Automatic styles
	out.WriteString(`<office:automatic-styles>`)
	for _, sid := range styleOrder {
		st := wb.Styles.Get(sid)
		out.WriteString(`<style:style style:name="` + styleNames[sid] + `" style:family="table-cell">`)
		// Cell properties
		var cp []string
		if st.FillColor != "" {
			cp = append(cp, `fo:background-color="`+xmlAttr(st.FillColor)+`"`)
		}
		if st.Align.WrapText {
			cp = append(cp, `fo:wrap-option="wrap"`)
		}
		if len(cp) > 0 {
			out.WriteString(`<style:table-cell-properties ` + strings.Join(cp, " ") + `/>`)
		}
		// Paragraph properties
		switch st.Align.Horizontal {
		case style.HAlignLeft:
			out.WriteString(`<style:paragraph-properties fo:text-align="start"/>`)
		case style.HAlignCenter:
			out.WriteString(`<style:paragraph-properties fo:text-align="center"/>`)
		case style.HAlignRight:
			out.WriteString(`<style:paragraph-properties fo:text-align="end"/>`)
		}
		// Text properties
		var tp []string
		if st.Font.Bold {
			tp = append(tp, `fo:font-weight="bold"`)
		}
		if st.Font.Italic {
			tp = append(tp, `fo:font-style="italic"`)
		}
		if st.Font.EffectiveUnderline() != style.UnderlineNone {
			uType := "single"
			if st.Font.EffectiveUnderline() == style.UnderlineDouble || st.Font.EffectiveUnderline() == style.UnderlineDoubleAccounting {
				uType = "double"
			}
			tp = append(tp, `style:text-underline-style="solid" style:text-underline-type="`+uType+`"`)
		}
		if st.Font.Size > 0 {
			tp = append(tp, fmt.Sprintf(`fo:font-size="%.1fpt"`, st.Font.Size))
		}
		if st.Font.Color != "" {
			tp = append(tp, `fo:color="`+xmlAttr(st.Font.Color)+`"`)
		}
		if st.Font.Family != "" {
			tp = append(tp, `fo:font-family="`+xmlAttr(st.Font.Family)+`"`)
		}
		if len(tp) > 0 {
			out.WriteString(`<style:text-properties ` + strings.Join(tp, " ") + `/>`)
		}
		out.WriteString(`</style:style>`)
	}
	out.WriteString(`</office:automatic-styles>`)

	out.WriteString(`<office:body><office:spreadsheet>`)
	for _, sh := range wb.Sheets {
		out.WriteString(`<table:table table:name="` + xmlAttr(sh.Name) + `">`)
		b, ok := sh.Grid.UsedBounds()
		if !ok {
			out.WriteString(`<table:table-column/><table:table-row><table:table-cell/></table:table-row></table:table>`)
			continue
		}
		// Map merge spans and covered cells
		mergeSpan := make(map[coord.CellRef][2]int32)
		covered := make(map[coord.CellRef]bool)
		for _, m := range sh.Merges {
			nm := m.Normalize()
			mergeSpan[nm.Start] = [2]int32{nm.End.Row - nm.Start.Row + 1, nm.End.Col - nm.Start.Col + 1}
			for mr := nm.Start.Row; mr <= nm.End.Row; mr++ {
				for mc := nm.Start.Col; mc <= nm.End.Col; mc++ {
					if mr != nm.Start.Row || mc != nm.Start.Col {
						covered[coord.CellRef{Row: mr, Col: mc}] = true
					}
				}
			}
		}

		maxCol := b.End.Col
		maxRow := b.End.Row
		for _, m := range sh.Merges {
			nm := m.Normalize()
			if nm.End.Col > maxCol {
				maxCol = nm.End.Col
			}
			if nm.End.Row > maxRow {
				maxRow = nm.End.Row
			}
		}
		fmt.Fprintf(&out, `<table:table-column table:number-columns-repeated="%d"/>`, maxCol+1)

		for r := int32(0); r <= maxRow; r++ {
			if p, has := sh.RowMeta[r]; has && p.Hidden {
				out.WriteString(`<table:table-row table:visibility="collapse">`)
			} else {
				out.WriteString(`<table:table-row>`)
			}
			for c := int32(0); c <= maxCol; c++ {
				ref := coord.CellRef{Row: r, Col: c}
				if covered[ref] {
					out.WriteString(`<table:covered-table-cell/>`)
					continue
				}
				rec := sh.Grid.GetRecord(ref)
				v := sh.Grid.RecordToValue(rec)
				comment := sh.Comments[ref]
				span, hasSpan := mergeSpan[ref]

				if v.Kind == value.KindEmpty && rec.FormulaID == 0 && rec.StyleID == 0 && comment == "" && !hasSpan {
					out.WriteString(`<table:table-cell/>`)
					continue
				}

				var attrs []string
				if sn, ok := styleNames[rec.StyleID]; ok {
					attrs = append(attrs, `table:style-name="`+sn+`"`)
				}
				if hasSpan {
					if span[1] > 1 {
						attrs = append(attrs, fmt.Sprintf(`table:number-columns-spanned="%d"`, span[1]))
					}
					if span[0] > 1 {
						attrs = append(attrs, fmt.Sprintf(`table:number-rows-spanned="%d"`, span[0]))
					}
				}
				if rec.FormulaID != 0 {
					if f := sh.FormulaByID(rec.FormulaID); f != "" {
						attrs = append(attrs, `table:formula="`+xmlAttr(excelToOpenFormula(f))+`"`)
					}
				}

				var displayText string
				switch v.Kind {
				case value.KindNumber:
					attrs = append(attrs, `office:value-type="float"`, `office:value="`+strconv.FormatFloat(v.Num, 'g', 15, 64)+`"`)
					displayText = v.DisplayString()
				case value.KindBool:
					bv := "false"
					if v.Bool {
						bv = "true"
					}
					attrs = append(attrs, `office:value-type="boolean"`, `office:boolean-value="`+bv+`"`)
					displayText = v.DisplayString()
				case value.KindString:
					attrs = append(attrs, `office:value-type="string"`)
					displayText = v.Str
				case value.KindError:
					attrs = append(attrs, `office:value-type="string"`)
					displayText = v.Err.String()
				}

				out.WriteString(`<table:table-cell`)
				if len(attrs) > 0 {
					out.WriteByte(' ')
					out.WriteString(strings.Join(attrs, " "))
				}
				if displayText == "" && comment == "" {
					out.WriteString(`/>`)
					continue
				}
				out.WriteByte('>')
				if displayText != "" {
					out.WriteString(`<text:p>`)
					_ = xml.EscapeText(&out, []byte(displayText))
					out.WriteString(`</text:p>`)
				}
				if comment != "" {
					out.WriteString(`<office:annotation><text:p>`)
					_ = xml.EscapeText(&out, []byte(comment))
					out.WriteString(`</text:p></office:annotation>`)
				}
				out.WriteString(`</table:table-cell>`)
			}
			out.WriteString(`</table:table-row>`)
		}
		out.WriteString(`</table:table>`)
	}
	out.WriteString(`</office:spreadsheet></office:body></office:document-content>`)
	return out.Bytes()
}

// ReadBytes parses an .ods ZIP archive into an OpenGrid Workbook.
func ReadBytes(raw []byte) (*workbook.Workbook, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("odsio: failed to read .ods archive: %w", err)
	}
	var contentBytes, metaBytes []byte
	for _, f := range zr.File {
		switch f.Name {
		case "content.xml":
			rc, e := f.Open()
			if e != nil {
				return nil, fmt.Errorf("odsio: open content.xml: %w", e)
			}
			contentBytes, _ = io.ReadAll(rc)
			_ = rc.Close()
		case "meta.xml":
			rc, e := f.Open()
			if e == nil {
				metaBytes, _ = io.ReadAll(rc)
				_ = rc.Close()
			}
		}
	}
	if len(contentBytes) == 0 {
		return nil, fmt.Errorf("odsio: content.xml missing from .ods file")
	}

	wb := &workbook.Workbook{
		Styles: style.NewTable(),
		Names:  make(map[string]string),
	}
	if len(metaBytes) > 0 {
		wb.Creator = extractODSCreator(metaBytes)
	}

	if err := parseContentXML(wb, contentBytes); err != nil {
		return nil, err
	}
	if len(wb.Sheets) == 0 {
		first := workbook.NewSheet("sheet-1", "Sheet1")
		wb.Sheets = []*workbook.Sheet{first}
	}
	wb.ActiveSheetID = wb.Sheets[0].ID
	return wb, nil
}

func extractODSCreator(metaBytes []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(metaBytes))
	inCreator := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if el.Name.Local == "creator" {
				inCreator = true
			}
		case xml.EndElement:
			if el.Name.Local == "creator" {
				inCreator = false
			}
		case xml.CharData:
			if inCreator {
				return strings.TrimSpace(string(el))
			}
		}
	}
	return ""
}

func parseContentXML(wb *workbook.Workbook, data []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(data))

	// Automatic styles: styleName -> style.Style
	stylesByName := make(map[string]style.Style)
	internedStyles := make(map[string]uint32)
	var curStyleName string
	var curStyle style.Style
	inStyle := false

	var curSheet *workbook.Sheet
	var rowIdx int32
	var colIdx int32
	var rowRepeat int32 = 1
	var rowHidden bool

	inCell := false
	inAnnotation := false
	inTextP := false
	var cellRepeat int32 = 1
	var cellStyleName string
	var cellValType string
	var cellValAttr string
	var cellBoolAttr string
	var cellDateAttr string
	var cellFormula string
	var cellRowSpan int32 = 1
	var cellColSpan int32 = 1
	var cellTextBuf strings.Builder
	var annoTextBuf strings.Builder

	getStyleID := func(name string) uint32 {
		if name == "" {
			return 0
		}
		if id, ok := internedStyles[name]; ok {
			return id
		}
		st, ok := stylesByName[name]
		if !ok || st == (style.Style{}) {
			internedStyles[name] = 0
			return 0
		}
		id := wb.Styles.Intern(st)
		internedStyles[name] = id
		return id
	}

	attr := func(el xml.StartElement, local string) string {
		for _, a := range el.Attr {
			if a.Name.Local == local {
				return a.Value
			}
		}
		return ""
	}

	const maxSafeRepeat = 2000

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("odsio: parse content.xml: %w", err)
		}

		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "style":
				if attr(el, "family") == "table-cell" {
					curStyleName = attr(el, "name")
					curStyle = style.Style{}
					inStyle = curStyleName != ""
				}
			case "table-cell-properties":
				if inStyle {
					if bg := attr(el, "background-color"); strings.HasPrefix(bg, "#") {
						curStyle.FillColor = bg
					}
					if attr(el, "wrap-option") == "wrap" {
						curStyle.Align.WrapText = true
					}
				}
			case "paragraph-properties":
				if inStyle {
					switch attr(el, "text-align") {
					case "start", "left":
						curStyle.Align.Horizontal = style.HAlignLeft
					case "center":
						curStyle.Align.Horizontal = style.HAlignCenter
					case "end", "right":
						curStyle.Align.Horizontal = style.HAlignRight
					}
				}
			case "text-properties":
				if inStyle {
					if attr(el, "font-weight") == "bold" {
						curStyle.Font.Bold = true
					}
					if attr(el, "font-style") == "italic" {
						curStyle.Font.Italic = true
					}
					if u := attr(el, "text-underline-style"); u != "" && u != "none" {
						if attr(el, "text-underline-type") == "double" {
							curStyle.Font.UnderlineStyle = style.UnderlineDouble
						} else {
							curStyle.Font.UnderlineStyle = style.UnderlineSingle
						}
						curStyle.Font.Underline = true
					}
					if sz := strings.TrimSuffix(attr(el, "font-size"), "pt"); sz != "" {
						if f, e := strconv.ParseFloat(sz, 64); e == nil && f > 0 {
							curStyle.Font.Size = float32(f)
						}
					}
					if c := attr(el, "color"); strings.HasPrefix(c, "#") {
						curStyle.Font.Color = c
					}
					if fam := attr(el, "font-family"); fam != "" {
						curStyle.Font.Family = strings.Trim(fam, `'"`)
					}
				}

			case "table":
				name := attr(el, "name")
				if name == "" {
					name = fmt.Sprintf("Sheet%d", len(wb.Sheets)+1)
				}
				sh, err := wb.AddSheet(name)
				if err != nil {
					sh = workbook.NewSheet(fmt.Sprintf("sheet-ods-%d", len(wb.Sheets)+1), name)
					wb.Sheets = append(wb.Sheets, sh)
				}
				curSheet = sh
				rowIdx = 0

			case "table-row":
				if curSheet == nil {
					continue
				}
				colIdx = 0
				rowRepeat = 1
				if rep := attr(el, "number-rows-repeated"); rep != "" {
					if n, e := strconv.Atoi(rep); e == nil && n > 0 {
						rowRepeat = int32(n)
					}
				}
				vis := attr(el, "visibility")
				rowHidden = vis == "collapse" || vis == "filter"

			case "covered-table-cell":
				rep := int32(1)
				if rStr := attr(el, "number-columns-repeated"); rStr != "" {
					if n, e := strconv.Atoi(rStr); e == nil && n > 0 {
						rep = int32(n)
					}
				}
				colIdx += rep

			case "table-cell":
				if curSheet == nil {
					continue
				}
				inCell = true
				inAnnotation = false
				cellRepeat = 1
				if rStr := attr(el, "number-columns-repeated"); rStr != "" {
					if n, e := strconv.Atoi(rStr); e == nil && n > 0 {
						cellRepeat = int32(n)
					}
				}
				cellStyleName = attr(el, "style-name")
				cellValType = attr(el, "value-type")
				cellValAttr = attr(el, "value")
				cellBoolAttr = attr(el, "boolean-value")
				cellDateAttr = attr(el, "date-value")
				cellFormula = attr(el, "formula")
				cellRowSpan = 1
				cellColSpan = 1
				if rs := attr(el, "number-rows-spanned"); rs != "" {
					if n, e := strconv.Atoi(rs); e == nil && n > 1 {
						cellRowSpan = int32(n)
					}
				}
				if cs := attr(el, "number-columns-spanned"); cs != "" {
					if n, e := strconv.Atoi(cs); e == nil && n > 1 {
						cellColSpan = int32(n)
					}
				}
				cellTextBuf.Reset()
				annoTextBuf.Reset()

			case "annotation":
				if inCell {
					inAnnotation = true
				}
			case "p":
				if inCell {
					if inAnnotation {
						if annoTextBuf.Len() > 0 {
							annoTextBuf.WriteByte('\n')
						}
					} else if cellTextBuf.Len() > 0 {
						cellTextBuf.WriteByte('\n')
					}
					inTextP = true
				}
			}

		case xml.CharData:
			if inCell && inTextP {
				if inAnnotation {
					annoTextBuf.Write(el)
				} else {
					cellTextBuf.Write(el)
				}
			}

		case xml.EndElement:
			switch el.Name.Local {
			case "style":
				if inStyle {
					stylesByName[curStyleName] = curStyle
					inStyle = false
				}
			case "p":
				inTextP = false
			case "annotation":
				inAnnotation = false
			case "table-cell":
				if curSheet != nil && inCell {
					inCell = false
					hasPayload := cellValType != "" || cellFormula != "" || cellTextBuf.Len() > 0 || annoTextBuf.Len() > 0 || cellRowSpan > 1 || cellColSpan > 1
					if hasPayload {
						effRowRep := min(rowRepeat, maxSafeRepeat)
						effColRep := min(cellRepeat, maxSafeRepeat)
						sid := getStyleID(cellStyleName)
						var val value.Value
						switch cellValType {
						case "float", "currency", "percentage":
							if f, e := strconv.ParseFloat(cellValAttr, 64); e == nil {
								val = value.Number(f)
							}
						case "boolean":
							val = value.Bool(strings.EqualFold(cellBoolAttr, "true"))
						case "date":
							if ser, ok := parseODFDateToSerial(cellDateAttr); ok {
								val = value.Number(ser)
								if sid == 0 {
									sid = wb.Styles.Intern(style.Style{NumFmt: "dd.mm.yyyy"})
								}
							} else if cellTextBuf.Len() > 0 {
								val = value.String(cellTextBuf.String())
							}
						default:
							if cellTextBuf.Len() > 0 {
								val = value.String(cellTextBuf.String())
							}
						}

						var fml string
						if cellFormula != "" {
							fml = openFormulaToExcel(cellFormula)
						}
						cmt := strings.TrimSpace(annoTextBuf.String())

						for dr := int32(0); dr < effRowRep; dr++ {
							r := rowIdx + dr
							if r >= coord.MaxRows {
								break
							}
							if rowHidden {
								rp := curSheet.RowMeta[r]
								rp.Hidden = true
								curSheet.RowMeta[r] = rp
							}
							for dc := int32(0); dc < effColRep; dc++ {
								c := colIdx + dc
								if c >= coord.MaxCols {
									break
								}
								ref := coord.CellRef{Row: r, Col: c}
								if val.Kind != value.KindEmpty {
									curSheet.Grid.SetValue(ref, val)
								}
								if fml != "" || sid != 0 {
									rec := curSheet.Grid.GetRecord(ref)
									if fml != "" {
										rec.FormulaID = curSheet.InternFormula(fml)
									}
									if sid != 0 {
										rec.StyleID = sid
									}
									curSheet.Grid.SetRecord(ref, rec)
								}
								if cmt != "" && dr == 0 && dc == 0 {
									curSheet.Comments[ref] = cmt
								}
								if (cellRowSpan > 1 || cellColSpan > 1) && dr == 0 && dc == 0 {
									curSheet.Merges = append(curSheet.Merges, coord.RangeRef{
										Start: ref,
										End:   coord.CellRef{Row: r + cellRowSpan - 1, Col: c + cellColSpan - 1},
									})
								}
							}
						}
					}
					colIdx += cellRepeat
				}
			case "table-row":
				if curSheet != nil {
					if rowHidden && rowRepeat <= maxSafeRepeat {
						for dr := int32(0); dr < rowRepeat; dr++ {
							rp := curSheet.RowMeta[rowIdx+dr]
							rp.Hidden = true
							curSheet.RowMeta[rowIdx+dr] = rp
						}
					}
					rowIdx += rowRepeat
				}
			case "table":
				curSheet = nil
			}
		}
	}
	return nil
}

func parseODFDateToSerial(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if len(s) < 10 {
		return 0, false
	}
	t, err := time.Parse("2006-01-02", s[:10])
	if err != nil {
		return 0, false
	}
	epoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	return t.Sub(epoch).Hours() / 24.0, true
}

var (
	reOFRef    = regexp.MustCompile(`\[([^\[\]]+)\]`)
	reExcelRef = regexp.MustCompile(`(?:'([^']+)'!|([\p{L}0-9_]+)!)?(\$?[A-Z]{1,3}\$?[1-9]\d*(?::\$?[A-Z]{1,3}\$?[1-9]\d*)?)`)
)

// openFormulaToExcel converts ODF OpenFormula syntax ("of:=SUM([.A1:.A5];[.B1])") to Excel ("=SUM(A1:A5,B1)").
func openFormulaToExcel(raw string) string {
	s := strings.TrimSpace(raw)
	for _, pfx := range []string{"of:", "oooc:", "msoxl:"} {
		if strings.HasPrefix(strings.ToLower(s), pfx) {
			s = s[len(pfx):]
			break
		}
	}
	if !strings.HasPrefix(s, "=") {
		s = "=" + s
	}
	s = reOFRef.ReplaceAllStringFunc(s, func(m string) string {
		inner := m[1 : len(m)-1]
		parts := strings.Split(inner, ":")
		var out []string
		for idx, part := range parts {
			part = strings.TrimSpace(part)
			if strings.HasPrefix(part, ".") {
				out = append(out, part[1:])
			} else if dot := strings.LastIndexByte(part, '.'); dot >= 0 {
				sh := part[:dot]
				cell := part[dot+1:]
				if idx == 0 && sh != "" {
					out = append(out, sh+"!"+cell)
				} else {
					out = append(out, cell)
				}
			} else {
				out = append(out, part)
			}
		}
		return strings.Join(out, ":")
	})
	// Replace OpenFormula ';' argument separators outside string literals with ','.
	var res strings.Builder
	inQuote := false
	for _, r := range s {
		if r == '"' {
			inQuote = !inQuote
		}
		if r == ';' && !inQuote {
			res.WriteByte(',')
		} else {
			res.WriteRune(r)
		}
	}
	return res.String()
}

// excelToOpenFormula converts an Excel formula ("=SUM(A1:A5,Sheet2!B1)") into ODF OpenFormula ("of:=SUM([.A1:.A5];[Sheet2.B1])").
func excelToOpenFormula(raw string) string {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "=") {
		s = "=" + s
	}
	// Replace outside string literals only.
	var out strings.Builder
	inQuote := false
	segStart := 0
	flush := func(seg string) {
		conv := reExcelRef.ReplaceAllStringFunc(seg, func(m string) string {
			sub := reExcelRef.FindStringSubmatch(m)
			if len(sub) < 4 {
				return m
			}
			sh := sub[1]
			if sh != "" {
				sh = "'" + sh + "'"
			} else {
				sh = sub[2]
			}
			ref := sub[3]
			if colon := strings.IndexByte(ref, ':'); colon >= 0 {
				a, b := ref[:colon], ref[colon+1:]
				if sh != "" {
					return "[" + sh + "." + a + ":." + b + "]"
				}
				return "[." + a + ":." + b + "]"
			}
			if sh != "" {
				return "[" + sh + "." + ref + "]"
			}
			return "[." + ref + "]"
		})
		conv = strings.ReplaceAll(conv, ",", ";")
		out.WriteString(conv)
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			if !inQuote {
				flush(s[segStart:i])
				segStart = i
				inQuote = true
			} else {
				out.WriteString(s[segStart : i+1])
				segStart = i + 1
				inQuote = false
			}
		}
	}
	if segStart < len(s) {
		if inQuote {
			out.WriteString(s[segStart:])
		} else {
			flush(s[segStart:])
		}
	}
	return "of:" + out.String()
}

func xmlAttr(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
