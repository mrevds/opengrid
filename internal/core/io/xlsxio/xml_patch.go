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
)

type worksheetXMLMeta struct {
	// arraySpills maps spill anchor -> normalized multi-cell spill range.
	arraySpills map[coord.CellRef]coord.RangeRef
	// protected is true when <sheetProtection .../> exists in the worksheet XML.
	protected bool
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
	for _, f := range zr.File {
		idx, ok := worksheetIndexFromPath(f.Name)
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
			arraySpills: make(map[coord.CellRef]coord.RangeRef),
		}
		if bytes.Contains(data, []byte("<sheetProtection")) {
			meta.protected = true
		}
		dec := xml.NewDecoder(bytes.NewReader(data))
		var curCellRef string
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch el := tok.(type) {
			case xml.StartElement:
				switch el.Name.Local {
				case "c":
					curCellRef = ""
					for _, a := range el.Attr {
						if a.Name.Local == "r" {
							curCellRef = a.Value
							break
						}
					}
				case "f":
					var fType, fRef string
					for _, a := range el.Attr {
						switch a.Name.Local {
						case "t":
							fType = a.Value
						case "ref":
							fRef = a.Value
						}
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
				if el.Name.Local == "c" {
					curCellRef = ""
				}
			}
		}
		out[idx] = meta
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
func patchXLSXFormulaCaches(zipBytes []byte, caches map[int]map[string]value.Value) ([]byte, error) {
	if len(caches) == 0 {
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
		addr := string(rm[1])
		v, ok := sheetCache[addr]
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
