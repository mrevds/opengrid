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
	// rows holds height (points, 0 = default), hidden, and outline metadata by 0-based row.
	rows map[int32]xmlRowProps
	// cols holds hidden and outline metadata by 0-based column.
	cols map[int32]xmlColProps
	// scanned is true when the worksheet XML was actually read (rows is authoritative).
	scanned bool
	// charts and sparklines are read from raw XML because excelize has no reader for them.
	charts     []xmlChart
	sparklines []xmlSparkline
	// What-If data tables (<f t="dataTable">), which excelize ignores.
	dataTables []xmlDataTable
	// Scenario Manager scenarios (<scenarios>), which excelize ignores.
	scenarios []workbook.Scenario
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
