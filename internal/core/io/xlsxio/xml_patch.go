package xlsxio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

type worksheetXMLMeta struct {
	// arraySpills maps spill anchor -> normalized multi-cell spill range.
	arraySpills map[coord.CellRef]coord.RangeRef
	// protected is true when <sheetProtection .../> exists in the worksheet XML.
	protected bool
	// styledBlanks maps cells that carry a style (s="N") but no value or formula to that style index.
	// excelize's row iterator drops such cells at the end of a row (borders of a blank form).
	styledBlanks map[coord.CellRef]int
	// rows holds height (points, 0 = default), hidden, and outline metadata by 0-based row.
	rows map[int32]xmlRowProps
	// cols holds hidden and outline metadata by 0-based column.
	cols map[int32]xmlColProps
	// scanned is true when the worksheet XML was actually read (rows is authoritative).
	scanned bool
	// charts and sparklines are read from raw XML because excelize has no reader for them.
	charts     []xmlChart
	sparklines []xmlSparkline
	// Page Layout bits excelize cannot read: <printOptions> flags and manual page breaks (0-based).
	printGridlines, printHeadings bool
	rowBreaks, colBreaks          []int32
	// What-If data tables (<f t="dataTable">), which excelize ignores.
	dataTables []xmlDataTable
	// Scenario Manager scenarios (<scenarios>), which excelize ignores.
	scenarios []workbook.Scenario
	// Style-index -> OOXML underline value from xl/styles.xml (stored on meta key 0).
	styleUnderlines map[int]string
	// Workbook-level structure protection (<workbookProtection lockStructure="1"/>), stored on meta key 0.
	workbookProtected bool
	// Workbook theme from xl/theme/theme1.xml, stored on meta key 0.
	theme workbook.Theme
	// Preserved pass-through OOXML parts (VBA macros, customXml, externalLinks, controls), stored on meta key 0.
	preserved preservedArchiveData
	// Sheet tiled background image from <picture r:id="..."/>.
	background    string
	backgroundExt string
}

type xmlRowProps struct {
	height       float64
	hidden       bool
	outlineLevel uint8
	collapsed    bool
	// style is the row-level style index (s with customFormat="1"), 0 when absent.
	style int
}

type xmlColProps struct {
	hidden       bool
	outlineLevel uint8
	collapsed    bool
	// style is the column-level style index, 0 when absent.
	style int
}

// extractWorksheetXMLMeta reads raw worksheet XML entries inside an .xlsx archive
// to recover dynamic/CSE array formula ranges (<f t="array" ref="A1:A3">) and
// <sheetProtection> flags before cell import.
func extractWorksheetXMLMeta(zipBytes []byte) map[int]worksheetXMLMeta {
	out := make(map[int]worksheetXMLMeta)
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return out
	}
	uMap := extractStyleUnderlines(zipBytes)
	rootMeta := worksheetXMLMeta{
		workbookProtected: extractWorkbookProtected(zr),
		theme:             extractThemeXML(zr),
		preserved:         extractPreservedParts(zr),
	}
	if rootMeta.workbookProtected || rootMeta.theme.ID != "" || rootMeta.preserved.isMacroEnabled || len(rootMeta.preserved.parts) > 0 {
		out[0] = rootMeta
	}
	order := worksheetOrder(zr)
	for _, f := range zr.File {
		idx, ok := order[f.Name]
		if !ok {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		data, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			continue
		}
		meta := worksheetXMLMeta{
			arraySpills:     make(map[coord.CellRef]coord.RangeRef),
			styledBlanks:    make(map[coord.CellRef]int),
			rows:            make(map[int32]xmlRowProps),
			cols:            make(map[int32]xmlColProps),
			scanned:         true,
			styleUnderlines: uMap,
		}
		if bytes.Contains(data, []byte("<sheetProtection")) {
			meta.protected = true
		}
		dec := xml.NewDecoder(bytes.NewReader(data))
		var spark sparklineScanner
		var curCellRef string
		curStyle, cellHasContent := 0, false
		lastRowNum := 0
		breaksOf := ""
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch el := tok.(type) {
			case xml.CharData:
				spark.text(el)
			case xml.StartElement:
				if spark.start(el) {
					continue
				}
				switch el.Name.Local {
				case "printOptions":
					for _, a := range el.Attr {
						on := a.Value == "1" || a.Value == "true"
						switch a.Name.Local {
						case "gridLines":
							meta.printGridlines = on
						case "headings":
							meta.printHeadings = on
						}
					}
				case "picture":
					for _, a := range el.Attr {
						if a.Name.Local == "id" && a.Value != "" {
							meta.background, meta.backgroundExt = extractSheetBackground(zr, f.Name, a.Value)
						}
					}
				case "rowBreaks", "colBreaks":
					breaksOf = el.Name.Local
				case "brk":
					for _, a := range el.Attr {
						if a.Name.Local != "id" {
							continue
						}
						if n, aErr := strconv.Atoi(a.Value); aErr == nil && n > 0 {
							if breaksOf == "rowBreaks" && n < int(coord.MaxRows) {
								meta.rowBreaks = append(meta.rowBreaks, int32(n))
							} else if breaksOf == "colBreaks" && n < int(coord.MaxCols) {
								meta.colBreaks = append(meta.colBreaks, int32(n))
							}
						}
					}
				case "col":
					var cMin, cMax int
					var cp xmlColProps
					for _, a := range el.Attr {
						switch a.Name.Local {
						case "min":
							cMin, _ = strconv.Atoi(a.Value)
						case "max":
							cMax, _ = strconv.Atoi(a.Value)
						case "hidden":
							cp.hidden = a.Value == "1" || a.Value == "true"
						case "outlineLevel":
							if n, aErr := strconv.Atoi(a.Value); aErr == nil && n > 0 {
								cp.outlineLevel = uint8(min(n, maxOutlineLevel))
							}
						case "collapsed":
							cp.collapsed = a.Value == "1" || a.Value == "true"
						case "style":
							cp.style, _ = strconv.Atoi(a.Value)
						}
					}
					if cp.style > 0 && cMin >= 1 && cMax >= cMin {
						for c := cMin; c <= cMax && c <= int(coord.MaxCols); c++ {
							colIdx := int32(c - 1)
							cur := meta.cols[colIdx]
							cur.style = cp.style
							meta.cols[colIdx] = cur
						}
					}
					if (cp.hidden || cp.outlineLevel > 0 || cp.collapsed) && cMin >= 1 && cMax >= cMin && cMax-cMin < 2048 {
						for c := cMin; c <= cMax && c <= int(coord.MaxCols); c++ {
							colIdx := int32(c - 1)
							cur := meta.cols[colIdx]
							cur.hidden = cur.hidden || cp.hidden
							if cp.outlineLevel > cur.outlineLevel {
								cur.outlineLevel = cp.outlineLevel
							}
							cur.collapsed = cur.collapsed || cp.collapsed
							meta.cols[colIdx] = cur
						}
					}
				case "row":
					rowNum := lastRowNum + 1
					var props xmlRowProps
					customFormat := false
					for _, a := range el.Attr {
						switch a.Name.Local {
						case "r":
							if n, aErr := strconv.Atoi(a.Value); aErr == nil {
								rowNum = n
							}
						case "hidden":
							props.hidden = a.Value == "1" || a.Value == "true"
						case "ht":
							props.height, _ = strconv.ParseFloat(a.Value, 64)
						case "outlineLevel":
							if n, aErr := strconv.Atoi(a.Value); aErr == nil && n > 0 {
								props.outlineLevel = uint8(min(n, maxOutlineLevel))
							}
						case "collapsed":
							props.collapsed = a.Value == "1" || a.Value == "true"
						case "s":
							props.style, _ = strconv.Atoi(a.Value)
						case "customFormat":
							customFormat = a.Value == "1" || a.Value == "true"
						}
					}
					if !customFormat {
						props.style = 0
					}
					lastRowNum = rowNum
					if (props.hidden || props.height > 0 || props.outlineLevel > 0 || props.collapsed || props.style > 0) && rowNum >= 1 && rowNum <= int(coord.MaxRows) {
						meta.rows[int32(rowNum-1)] = props
					}
				case "scenario":
					var sc workbook.Scenario
					for _, a := range el.Attr {
						switch a.Name.Local {
						case "name":
							sc.Name = a.Value
						case "comment":
							sc.Comment = a.Value
						}
					}
					meta.scenarios = append(meta.scenarios, sc)
				case "inputCells":
					if n := len(meta.scenarios); n > 0 {
						var sc workbook.ScenarioCell
						ok := false
						for _, a := range el.Attr {
							switch a.Name.Local {
							case "r":
								if ref, rErr := coord.ParseA1(strings.ReplaceAll(a.Value, "$", "")); rErr == nil {
									sc.Ref, ok = ref, true
								}
							case "val":
								sc.Value = a.Value
							}
						}
						if ok {
							meta.scenarios[n-1].Cells = append(meta.scenarios[n-1].Cells, sc)
						}
					}
				case "c":
					curCellRef, curStyle, cellHasContent = "", 0, false
					for _, a := range el.Attr {
						switch a.Name.Local {
						case "r":
							curCellRef = a.Value
						case "s":
							curStyle, _ = strconv.Atoi(a.Value)
						}
					}
				case "v", "is":
					cellHasContent = true
				case "f":
					cellHasContent = true
					var fType, fRef string
					for _, a := range el.Attr {
						switch a.Name.Local {
						case "t":
							fType = a.Value
						case "ref":
							fRef = a.Value
						}
					}
					if fType == "dataTable" {
						attrs := map[string]string{}
						for _, a := range el.Attr {
							attrs[a.Name.Local] = a.Value
						}
						meta.dataTables = append(meta.dataTables, parseXMLDataTable(curCellRef, attrs))
					}
					if fType == "array" && fRef != "" && strings.Contains(fRef, ":") {
						if rg, pErr := coord.ParseRangeA1(fRef); pErr == nil {
							n := rg.Normalize()
							anchor := n.Start
							if curCellRef != "" {
								if cr, cErr := coord.ParseA1(curCellRef); cErr == nil {
									anchor = cr
								}
							}
							if n.Start != n.End {
								meta.arraySpills[anchor] = n
							}
						}
					}
				}
			case xml.EndElement:
				spark.end(el)
				if el.Name.Local == "rowBreaks" || el.Name.Local == "colBreaks" {
					breaksOf = ""
				}
				if el.Name.Local == "c" {
					if curStyle > 0 && !cellHasContent && curCellRef != "" {
						if cr, cErr := coord.ParseA1(curCellRef); cErr == nil {
							meta.styledBlanks[cr] = curStyle
						}
					}
					curCellRef = ""
				}
			}
		}
		meta.sparklines = spark.out
		meta.charts = readSheetCharts(zr, f.Name)
		out[idx] = meta
	}
	return out
}

// worksheetOrder maps worksheet part paths (xl/worksheets/sheetN.xml) to their 1-based position in
// the workbook's sheet list, following xl/workbook.xml and its relationships. Excel keeps sheetN.xml
// names when sheets are reordered, so N alone is not the sheet's position. Falls back to N.
func worksheetOrder(zr *zip.Reader) map[string]int {
	read := func(name string) []byte {
		for _, f := range zr.File {
			if f.Name == name {
				rc, err := f.Open()
				if err != nil {
					return nil
				}
				defer func() { _ = rc.Close() }()
				data, _ := io.ReadAll(rc)
				return data
			}
		}
		return nil
	}
	var wbXML struct {
		Sheets []struct {
			RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	var rels struct {
		Rels []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	out := make(map[string]int)
	if xml.Unmarshal(read("xl/workbook.xml"), &wbXML) == nil && xml.Unmarshal(read("xl/_rels/workbook.xml.rels"), &rels) == nil {
		targets := make(map[string]string, len(rels.Rels))
		for _, r := range rels.Rels {
			t := strings.TrimPrefix(r.Target, "/")
			if !strings.HasPrefix(t, "xl/") {
				t = "xl/" + t
			}
			targets[r.ID] = t
		}
		for i, sh := range wbXML.Sheets {
			if t, ok := targets[sh.RID]; ok {
				out[t] = i + 1
			}
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, f := range zr.File {
		if n, ok := worksheetIndexFromPath(f.Name); ok {
			out[f.Name] = n
		}
	}
	return out
}

func worksheetIndexFromPath(name string) (int, bool) {
	const prefix = "xl/worksheets/sheet"
	const suffix = ".xml"
	if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
		return 0, false
	}
	numStr := name[len(prefix) : len(name)-len(suffix)]
	n, err := strconv.Atoi(numStr)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// patchXLSXFormulaCaches rewrites cached formula values (<v> and cell type attribute t)
// inside xl/worksheets/sheet{N}.xml so string formula results store literal strings with t="str"
// (never sharedStrings SST indices), numbers store numeric <v> without t="str", booleans store
// t="b" with 1/0, and errors store t="e" with the canonical Excel error token.
func patchXLSXFormulaCaches(
	zipBytes []byte,
	caches map[int]map[string]value.Value,
	printFlags map[int][2]bool,
	outlines map[int]outlinePatch,
) ([]byte, error) {
	if len(caches) == 0 && len(printFlags) == 0 && len(outlines) == 0 {
		return zipBytes, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, fmt.Errorf("xlsxio: read zip for cache patch: %w", err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		if idx, ok := worksheetIndexFromPath(f.Name); ok {
			if sheetCache := caches[idx]; len(sheetCache) > 0 {
				raw = patchWorksheetXMLFormulaCaches(raw, sheetCache)
			}
			if flags, ok := printFlags[idx]; ok {
				raw = patchPrintOptions(raw, flags)
			}
			if op, ok := outlines[idx]; ok {
				raw = patchOutlineCollapsed(raw, op)
			}
		}
		hdr := f.FileHeader
		hdr.Method = zip.Deflate
		w, err := zw.CreateHeader(&hdr)
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		if _, err := w.Write(raw); err != nil {
			_ = zw.Close()
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

var (
	reCellElement = regexp.MustCompile(`<c\b([^>]*)>([\s\S]*?)</c>`)
	reAttrR       = regexp.MustCompile(`\br="([A-Z]+[0-9]+)"`)
	reAttrT       = regexp.MustCompile(`\s+t="[^"]*"`)
	reVTag        = regexp.MustCompile(`<v(?:\s[^>]*)?>[\s\S]*?</v>`)
)

func patchWorksheetXMLFormulaCaches(xmlBytes []byte, sheetCache map[string]value.Value) []byte {
	return reCellElement.ReplaceAllFunc(xmlBytes, func(match []byte) []byte {
		sub := reCellElement.FindSubmatch(match)
		if len(sub) != 3 {
			return match
		}
		attrs := sub[1]
		inner := sub[2]
		rm := reAttrR.FindSubmatch(attrs)
		if len(rm) != 2 {
			return match
		}
		v, ok := sheetCache[string(rm[1])]
		if !ok || v.Kind == value.KindEmpty {
			return match
		}

		// Strip any existing t="..." attribute on <c> and add the exact OOXML cached type.
		cleanAttrs := reAttrT.ReplaceAll(attrs, nil)
		var valText string
		switch v.Kind {
		case value.KindNumber:
			valText = strconv.FormatFloat(v.Num, 'g', 15, 64)
		case value.KindString:
			cleanAttrs = append(cleanAttrs, []byte(` t="str"`)...)
			var esc bytes.Buffer
			_ = xml.EscapeText(&esc, []byte(v.Str))
			valText = esc.String()
		case value.KindBool:
			cleanAttrs = append(cleanAttrs, []byte(` t="b"`)...)
			if v.Bool {
				valText = "1"
			} else {
				valText = "0"
			}
		case value.KindError:
			cleanAttrs = append(cleanAttrs, []byte(` t="e"`)...)
			valText = v.Err.String()
		default:
			return match
		}

		// Remove any stale <v>...</v> inside this <c> and append the exact cached <v>.
		cleanInner := reVTag.ReplaceAll(inner, nil)
		var rebuilt bytes.Buffer
		rebuilt.WriteString("<c")
		rebuilt.Write(cleanAttrs)
		rebuilt.WriteByte('>')
		rebuilt.Write(cleanInner)
		rebuilt.WriteString("<v>")
		rebuilt.WriteString(valText)
		rebuilt.WriteString("</v></c>")
		return rebuilt.Bytes()
	})
}

func extractWorkbookProtected(zr *zip.Reader) bool {
	for _, f := range zr.File {
		if f.Name != "xl/workbook.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return false
		}
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		dec := xml.NewDecoder(bytes.NewReader(data))
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			if el, ok := tok.(xml.StartElement); ok && el.Name.Local == "workbookProtection" {
				for _, a := range el.Attr {
					if a.Name.Local == "lockStructure" && (a.Value == "1" || strings.EqualFold(a.Value, "true")) {
						return true
					}
				}
			}
		}
		return false
	}
	return false
}
