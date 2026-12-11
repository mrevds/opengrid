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
	"opengrid/internal/core/storage"
	"opengrid/internal/core/style"
	"opengrid/internal/core/workbook"
)

// excelize only emits "single" and "double" font underlines and ignores OOXML's
// "singleAccounting" and "doubleAccounting" values. We patch xl/styles.xml (cloning
// the target cell's <font> and <xf> with <u val="...Accounting"/>) and update the
// affected <c r="..." s="..."> references on write, and recover exact <u val="..."/>
// values from xl/styles.xml on read.

var (
	reFontsBlock   = regexp.MustCompile(`<fonts\b[^>]*>([\s\S]*?)</fonts>`)
	reFontEl       = regexp.MustCompile(`<font\b[^>]*>[\s\S]*?</font>`)
	reCellXfsBlock = regexp.MustCompile(`<cellXfs\b[^>]*>([\s\S]*?)</cellXfs>`)
	reXfEl         = regexp.MustCompile(`<xf\b[^>]*?(?:/>|>[\s\S]*?</xf>)`)
	reCountAttr    = regexp.MustCompile(`\bcount="\d+"`)
	reFontIDAttr   = regexp.MustCompile(`\bfontId="(\d+)"`)
	reUElement     = regexp.MustCompile(`<u\b[^>]*?(?:/>|>[\s\S]*?</u>)`)
	reCellRefAttr  = regexp.MustCompile(`\br="([A-Z]+\d+)"`)
	reCellSAttr    = regexp.MustCompile(`\bs="(\d+)"`)
)

// accountingUnderlineCells collects map[1-based sheetIdx][A1] -> "singleAccounting"|"doubleAccounting".
func accountingUnderlineCells(wb *workbook.Workbook) map[int]map[string]string {
	out := make(map[int]map[string]string)
	for i, sh := range wb.Sheets {
		sh.Grid.ForEach(func(ref coord.CellRef, rec storage.CellRecord) bool {
			if rec.StyleID == style.DefaultStyleID {
				return true
			}
			u := wb.Styles.Get(rec.StyleID).Font.EffectiveUnderline()
			if u == style.UnderlineSingleAccounting || u == style.UnderlineDoubleAccounting {
				if out[i+1] == nil {
					out[i+1] = make(map[string]string)
				}
				out[i+1][ref.String()] = u
			}
			return true
		})
	}
	return out
}

// extractStyleUnderlines reads xl/styles.xml from zipBytes and returns map[xfIndex] -> underlineVal
// for every cell style whose font has a non-empty underline (including accounting underlines).
func extractStyleUnderlines(zipBytes []byte) map[int]string {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil
	}
	var stylesData []byte
	for _, f := range zr.File {
		if f.Name == "xl/styles.xml" {
			rc, err := f.Open()
			if err != nil {
				return nil
			}
			stylesData, _ = io.ReadAll(rc)
			_ = rc.Close()
			break
		}
	}
	if len(stylesData) == 0 {
		return nil
	}

	dec := xml.NewDecoder(bytes.NewReader(stylesData))
	var fontUnderlines []string
	xfFontIDs := []int{}
	inFonts, inFont, inCellXfs := false, false, false
	curFontU := ""

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "fonts":
				inFonts = true
			case "font":
				if inFonts {
					inFont = true
					curFontU = ""
				}
			case "u":
				if inFont {
					curFontU = style.UnderlineSingle
					for _, a := range el.Attr {
						if a.Name.Local == "val" {
							curFontU = normalizeExcelUnderline(a.Value)
						}
					}
				}
			case "cellXfs":
				inCellXfs = true
			case "xf":
				if inCellXfs {
					fid := 0
					for _, a := range el.Attr {
						if a.Name.Local == "fontId" {
							if n, e := strconv.Atoi(a.Value); e == nil {
								fid = n
							}
						}
					}
					xfFontIDs = append(xfFontIDs, fid)
				}
			}
		case xml.EndElement:
			switch el.Name.Local {
			case "fonts":
				inFonts = false
			case "font":
				if inFont {
					fontUnderlines = append(fontUnderlines, curFontU)
					inFont = false
				}
			case "cellXfs":
				inCellXfs = false
			}
		}
	}

	out := make(map[int]string)
	for xfIdx, fid := range xfFontIDs {
		if fid >= 0 && fid < len(fontUnderlines) && fontUnderlines[fid] != "" {
			out[xfIdx] = fontUnderlines[fid]
		}
	}
	return out
}

// patchAccountingUnderlines clones the referenced <font> and <xf> entries in stylesXML for cells
// needing singleAccounting or doubleAccounting underlines, and rewrites their s="..." indices in
// the worksheet XML buffers.
func patchAccountingUnderlines(stylesXML []byte, sheetXMLs map[int][]byte, acct map[int]map[string]string) ([]byte, map[int][]byte) {
	if len(acct) == 0 || len(stylesXML) == 0 {
		return stylesXML, sheetXMLs
	}

	fontsLoc := reFontsBlock.FindSubmatchIndex(stylesXML)
	xfsLoc := reCellXfsBlock.FindSubmatchIndex(stylesXML)
	if fontsLoc == nil || xfsLoc == nil {
		return stylesXML, sheetXMLs
	}

	origFonts := reFontEl.FindAll(stylesXML[fontsLoc[2]:fontsLoc[3]], -1)
	origXfs := reXfEl.FindAll(stylesXML[xfsLoc[2]:xfsLoc[3]], -1)
	if len(origFonts) == 0 || len(origXfs) == 0 {
		return stylesXML, sheetXMLs
	}

	type cloneKey struct {
		origXf int
		uStyle string
	}
	clonedXfID := make(map[cloneKey]int)
	var extraFonts [][]byte
	var extraXfs [][]byte

	getOrCloneXf := func(origXf int, uStyle string) int {
		if origXf < 0 || origXf >= len(origXfs) {
			origXf = 0
		}
		k := cloneKey{origXf: origXf, uStyle: uStyle}
		if id, ok := clonedXfID[k]; ok {
			return id
		}
		xfBytes := origXfs[origXf]
		fontIdx := 0
		if m := reFontIDAttr.FindSubmatch(xfBytes); m != nil {
			if n, err := strconv.Atoi(string(m[1])); err == nil && n >= 0 && n < len(origFonts) {
				fontIdx = n
			}
		}
		// Clone font with <u val="...Accounting"/>.
		newFont := replaceOrInsertFontUnderline(origFonts[fontIdx], uStyle)
		newFontID := len(origFonts) + len(extraFonts)
		extraFonts = append(extraFonts, newFont)

		// Clone xf pointing to newFontID with applyFont="1".
		newXf := setXfFontID(xfBytes, newFontID)
		newXfID := len(origXfs) + len(extraXfs)
		extraXfs = append(extraXfs, newXf)

		clonedXfID[k] = newXfID
		return newXfID
	}

	// Patch each worksheet's <c r="A3" ...> elements.
	patchedSheets := make(map[int][]byte, len(sheetXMLs))
	for idx, raw := range sheetXMLs {
		cells := acct[idx]
		if len(cells) == 0 {
			patchedSheets[idx] = raw
			continue
		}
		patched := reCellAny.ReplaceAllFunc(raw, func(cellXML []byte) []byte {
			rm := reCellRefAttr.FindSubmatch(cellXML)
			if rm == nil {
				return cellXML
			}
			uStyle, ok := cells[string(rm[1])]
			if !ok {
				return cellXML
			}
			origXf := 0
			sm := reCellSAttr.FindSubmatch(cellXML)
			if sm != nil {
				if n, err := strconv.Atoi(string(sm[1])); err == nil {
					origXf = n
				}
			}
			newXfID := getOrCloneXf(origXf, uStyle)
			if sm != nil {
				return reCellSAttr.ReplaceAll(cellXML, []byte(fmt.Sprintf(`s="%d"`, newXfID)))
			}
			// Inject s="..." right after "<c ".
			return bytes.Replace(cellXML, []byte("<c "), []byte(fmt.Sprintf(`<c s="%d" `, newXfID)), 1)
		})
		patchedSheets[idx] = patched
	}

	if len(extraFonts) == 0 && len(extraXfs) == 0 {
		return stylesXML, patchedSheets
	}

	// Splice appended <font> and <xf> elements into xl/styles.xml and update counts.
	outStyles := string(stylesXML)
	if len(extraFonts) > 0 {
		var fb strings.Builder
		for _, f := range extraFonts {
			fb.Write(f)
		}
		totalFonts := len(origFonts) + len(extraFonts)
		outStyles = reFontsBlock.ReplaceAllStringFunc(outStyles, func(block string) string {
			updated := reCountAttr.ReplaceAllString(block, fmt.Sprintf(`count="%d"`, totalFonts))
			return strings.Replace(updated, "</fonts>", fb.String()+"</fonts>", 1)
		})
	}
	if len(extraXfs) > 0 {
		var xb strings.Builder
		for _, x := range extraXfs {
			xb.Write(x)
		}
		totalXfs := len(origXfs) + len(extraXfs)
		outStyles = reCellXfsBlock.ReplaceAllStringFunc(outStyles, func(block string) string {
			updated := reCountAttr.ReplaceAllString(block, fmt.Sprintf(`count="%d"`, totalXfs))
			return strings.Replace(updated, "</cellXfs>", xb.String()+"</cellXfs>", 1)
		})
	}

	return []byte(outStyles), patchedSheets
}

func replaceOrInsertFontUnderline(fontXML []byte, uStyle string) []byte {
	uTag := []byte(`<u val="` + uStyle + `"/>`)
	if reUElement.Match(fontXML) {
		return reUElement.ReplaceAll(fontXML, uTag)
	}
	// Insert right after "<font>" (or "<font ...>").
	gt := bytes.IndexByte(fontXML, '>')
	if gt < 0 {
		return fontXML
	}
	out := make([]byte, 0, len(fontXML)+len(uTag))
	out = append(out, fontXML[:gt+1]...)
	out = append(out, uTag...)
	return append(out, fontXML[gt+1:]...)
}

func setXfFontID(xfXML []byte, fontID int) []byte {
	s := string(xfXML)
	if reFontIDAttr.MatchString(s) {
		s = reFontIDAttr.ReplaceAllString(s, fmt.Sprintf(`fontId="%d"`, fontID))
	} else {
		s = strings.Replace(s, "<xf", fmt.Sprintf(`<xf fontId="%d"`, fontID), 1)
	}
	if !strings.Contains(s, "applyFont=") {
		s = strings.Replace(s, "<xf", `<xf applyFont="1"`, 1)
	}
	return []byte(s)
}
