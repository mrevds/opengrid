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
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/workbook"
)

const (
	metadataPartPath     = "xl/metadata.xml"
	metadataPartOverride = "/xl/metadata.xml"
	metadataContentType  = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheetMetadata+xml"
	metadataRelType      = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/sheetMetadata"
)

const canonicalXLDAPRMetadataXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<metadata xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:xda="http://schemas.microsoft.com/office/spreadsheetml/2017/dynamicarray">` +
	`<metadataTypes count="1">` +
	`<metadataType name="XLDAPR" minSupportedVersion="120000" copy="1" pasteAll="1" pasteValues="1" merge="1" splitFirst="1" rowColShift="1" clearFormats="1" clearComments="1" assign="1" coerce="1" cellMeta="1"/>` +
	`</metadataTypes>` +
	`<futureMetadata name="XLDAPR" count="1">` +
	`<bk><extLst><ext uri="{bdbb8cdc-fa1e-496e-a857-3c3f30c029c3}"><xda:dynamicArrayProperties fDynamic="1" fCollapsed="0"/></ext></extLst></bk>` +
	`</futureMetadata>` +
	`<cellMetadata count="1"><bk><rc t="1" v="0"/></bk></cellMetadata>` +
	`</metadata>`

// parseMetadataXLDAPR reads xl/metadata.xml and returns the set of 1-based cellMetadata
// indices (<c cm="N">) that correspond to the XLDAPR dynamic array metadata type.
func parseMetadataXLDAPR(zr *zip.Reader) map[int]bool {
	data := readZipEntry(zr, metadataPartPath)
	if len(data) == 0 {
		return nil
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	xldaprTypeIdx := 0
	typeIdx := 0
	inTypes := false
	inCellMeta := false
	bkIdx := 0
	cmSet := make(map[int]bool)

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "metadataTypes":
				inTypes = true
				typeIdx = 0
			case "metadataType":
				if inTypes {
					typeIdx++
					for _, a := range el.Attr {
						if a.Name.Local == "name" && strings.EqualFold(a.Value, "XLDAPR") {
							xldaprTypeIdx = typeIdx
						}
					}
				}
			case "cellMetadata":
				inCellMeta = true
				bkIdx = 0
			case "bk":
				if inCellMeta {
					bkIdx++
				}
			case "rc":
				if inCellMeta && bkIdx > 0 && xldaprTypeIdx > 0 {
					for _, a := range el.Attr {
						if a.Name.Local == "t" {
							if tVal, aErr := strconv.Atoi(a.Value); aErr == nil && tVal == xldaprTypeIdx {
								cmSet[bkIdx] = true
							}
						}
					}
				}
			}
		case xml.EndElement:
			switch el.Name.Local {
			case "metadataTypes":
				inTypes = false
			case "cellMetadata":
				inCellMeta = false
			}
		}
	}
	if len(cmSet) == 0 {
		return nil
	}
	return cmSet
}

// collectDynamicArrayAnchors collects dynamic array anchor cells per 1-based sheet order.
func collectDynamicArrayAnchors(wb *workbook.Workbook) (map[int]map[string]bool, bool) {
	out := make(map[int]map[string]bool)
	hasAny := false
	for i, sh := range wb.Sheets {
		var anchors map[string]bool
		addAnchor := func(ref coord.CellRef) {
			rec := sh.Grid.GetRecord(ref)
			if rec.FormulaID == 0 {
				return
			}
			if anchors == nil {
				anchors = make(map[string]bool)
			}
			anchors[ref.String()] = true
		}
		for ref := range sh.Spills {
			addAnchor(ref)
		}
		for ref, ok := range sh.DynamicArrays {
			if ok {
				addAnchor(ref)
			}
		}
		sh.Grid.ForEach(func(ref coord.CellRef, rec storage.CellRecord) bool {
			if rec.FormulaID == 0 {
				return true
			}
			addr := ref.String()
			if anchors != nil && anchors[addr] {
				return true
			}
			if formulaNeedsArrayEval(sh.FormulaByID(rec.FormulaID)) {
				if anchors == nil {
					anchors = make(map[string]bool)
				}
				anchors[addr] = true
			}
			return true
		})
		if len(anchors) > 0 {
			out[i+1] = anchors
			hasAny = true
		}
	}
	return out, hasAny
}

var reAttrCM = regexp.MustCompile(`\s+cm="[^"]*"`)

// patchWorksheetDynamicArrays injects cm="1" onto every dynamic array anchor <c> element.
func patchWorksheetDynamicArrays(xmlBytes []byte, anchors map[string]bool) []byte {
	if len(anchors) == 0 {
		return xmlBytes
	}
	return reCellElement.ReplaceAllFunc(xmlBytes, func(match []byte) []byte {
		sub := reCellElement.FindSubmatch(match)
		if len(sub) != 3 {
			return match
		}
		attrs := sub[1]
		rm := reAttrR.FindSubmatch(attrs)
		if len(rm) != 2 || !anchors[string(rm[1])] {
			return match
		}
		cleanAttrs := reAttrCM.ReplaceAll(attrs, nil)
		var rebuilt bytes.Buffer
		rebuilt.WriteString("<c")
		rebuilt.Write(cleanAttrs)
		rebuilt.WriteString(` cm="1">`)
		rebuilt.Write(sub[2])
		rebuilt.WriteString("</c>")
		return rebuilt.Bytes()
	})
}

// patchDynamicArrays writes cm="1" on dynamic array anchor cells, xl/metadata.xml (XLDAPR),
// the [Content_Types].xml override, and the xl/_rels/workbook.xml.rels relationship.
func patchDynamicArrays(zipBytes []byte, wb *workbook.Workbook) ([]byte, error) {
	anchorsBySheet, hasAny := collectDynamicArrayAnchors(wb)
	if !hasAny {
		return zipBytes, nil
	}

	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, fmt.Errorf("xlsxio: read zip for dynamic arrays: %w", err)
	}

	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	wroteMetadata := false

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

		switch f.Name {
		case metadataPartPath:
			raw = []byte(canonicalXLDAPRMetadataXML)
			wroteMetadata = true
		case "[Content_Types].xml":
			if !bytes.Contains(raw, []byte(metadataPartOverride)) {
				override := fmt.Sprintf(`<Override PartName="%s" ContentType="%s"/>`, metadataPartOverride, metadataContentType)
				raw = bytes.Replace(raw, []byte("</Types>"), []byte(override+"</Types>"), 1)
			}
		case "xl/_rels/workbook.xml.rels":
			if !bytes.Contains(raw, []byte(metadataRelType)) {
				nextID := maxRelID(raw) + 1
				rel := fmt.Sprintf(`<Relationship Id="rId%d" Type="%s" Target="metadata.xml"/>`, nextID, metadataRelType)
				raw = bytes.Replace(raw, []byte("</Relationships>"), []byte(rel+"</Relationships>"), 1)
			}
		default:
			if idx, ok := worksheetIndexFromPath(f.Name); ok {
				if anchors := anchorsBySheet[idx]; len(anchors) > 0 {
					raw = patchWorksheetDynamicArrays(raw, anchors)
				}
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

	if !wroteMetadata {
		w, err := zw.Create(metadataPartPath)
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		if _, err := w.Write([]byte(canonicalXLDAPRMetadataXML)); err != nil {
			_ = zw.Close()
			return nil, err
		}
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// isDynamicArrayAnchor reports whether ref in sh should be exported as an Excel 365 dynamic array anchor.
func isDynamicArrayAnchor(sh *workbook.Sheet, ref coord.CellRef, rec storage.CellRecord, raw string) bool {
	if rec.FormulaID == 0 {
		return false
	}
	if _, ok := sh.Spills[ref]; ok {
		return true
	}
	if sh.DynamicArrays[ref] {
		return true
	}
	return formulaNeedsArrayEval(raw)
}

var dynamicArrayProducingFuncs = map[string]bool{
	"FILTER":     true,
	"SORT":       true,
	"SORTBY":     true,
	"UNIQUE":     true,
	"SEQUENCE":   true,
	"RANDARRAY":  true,
	"TOCOL":      true,
	"TOROW":      true,
	"WRAPROWS":   true,
	"WRAPCOLS":   true,
	"TAKE":       true,
	"DROP":       true,
	"EXPAND":     true,
	"VSTACK":     true,
	"HSTACK":     true,
	"CHOOSEROWS": true,
	"CHOOSECOLS": true,
	"TEXTSPLIT":  true,
	"MODE.MULT":  true,
	"FREQUENCY":  true,
	"MMULT":      true,
	"MINVERSE":   true,
	"TRANSPOSE":  true,
	"LINEST":     true,
	"LOGEST":     true,
	"TREND":      true,
	"GROWTH":     true,
	"MUNIT":      true,
	"MAP":        true,
	"SCAN":       true,
	"BYROW":      true,
	"BYCOL":      true,
	"MAKEARRAY":  true,
}

var rangeAcceptingFuncs = map[string]bool{
	"SUM":             true,
	"AVERAGE":         true,
	"AVERAGEA":        true,
	"COUNT":           true,
	"COUNTA":          true,
	"COUNTBLANK":      true,
	"MIN":             true,
	"MINA":            true,
	"MAX":             true,
	"MAXA":            true,
	"MEDIAN":          true,
	"MODE":            true,
	"MODE.SNGL":       true,
	"LARGE":           true,
	"SMALL":           true,
	"PERCENTILE":      true,
	"PERCENTILE.INC":  true,
	"PERCENTILE.EXC":  true,
	"QUARTILE":        true,
	"QUARTILE.INC":    true,
	"QUARTILE.EXC":    true,
	"PERCENTRANK":     true,
	"PERCENTRANK.INC": true,
	"PERCENTRANK.EXC": true,
	"RANK":            true,
	"RANK.EQ":         true,
	"RANK.AVG":        true,
	"STDEV":           true,
	"STDEV.S":         true,
	"STDEV.P":         true,
	"STDEVP":          true,
	"STDEVA":          true,
	"STDEVPA":         true,
	"VAR":             true,
	"VAR.S":           true,
	"VAR.P":           true,
	"VARP":            true,
	"VARA":            true,
	"VARPA":           true,
	"AVEDEV":          true,
	"DEVSQ":           true,
	"SUMSQ":           true,
	"SUMPRODUCT":      true,
	"SUMX2MY2":        true,
	"SUMX2PY2":        true,
	"SUMXMY2":         true,
	"CORREL":          true,
	"COVAR":           true,
	"COVARIANCE.S":    true,
	"COVARIANCE.P":    true,
	"PEARSON":         true,
	"RSQ":             true,
	"SLOPE":           true,
	"INTERCEPT":       true,
	"STEYX":           true,
	"FORECAST":        true,
	"FORECAST.LINEAR": true,
	"TRIMMEAN":        true,
	"GEOMEAN":         true,
	"HARMEAN":         true,
	"SKEW":            true,
	"SKEW.P":          true,
	"KURT":            true,
	"PROB":            true,
	"SUBTOTAL":        true,
	"AGGREGATE":       true,
	"SUMIF":           true,
	"SUMIFS":          true,
	"COUNTIF":         true,
	"COUNTIFS":        true,
	"AVERAGEIF":       true,
	"AVERAGEIFS":      true,
	"MAXIFS":          true,
	"MINIFS":          true,
	"INDEX":           true,
	"MATCH":           true,
	"XMATCH":          true,
	"VLOOKUP":         true,
	"HLOOKUP":         true,
	"LOOKUP":          true,
	"XLOOKUP":         true,
	"ROWS":            true,
	"COLUMNS":         true,
	"AREAS":           true,
	"ROW":             true,
	"COLUMN":          true,
	"OFFSET":          true,
	"INDIRECT":        true,
	"NPV":             true,
	"IRR":             true,
	"MIRR":            true,
	"XIRR":            true,
	"XNPV":            true,
	"FVSCHEDULE":      true,
	"CONCAT":          true,
	"CONCATENATE":     true,
	"TEXTJOIN":        true,
	"AND":             true,
	"OR":              true,
	"XOR":             true,
	"PRODUCT":         true,
	"GCD":             true,
	"LCM":             true,
	"MULTINOMIAL":     true,
	"MDETERM":         true,
	"CHOOSE":          true,
	"REDUCE":          true,
	"LET":             true,
	"LAMBDA":          true,
	"PY":              true,
	"PHONETIC":        true,
	"TYPE":            true,
}

// formulaNeedsArrayEval reports whether raw requires array-formula evaluation
// (t="array" + cm="1" + XLDAPR) in Excel even when it reduces to a scalar result.
func formulaNeedsArrayEval(raw string) bool {
	if strings.TrimSpace(raw) == "" {
		return false
	}
	expr, err := parser.Parse(raw)
	if err != nil {
		return false
	}
	needs, _ := inspectArrayExpr(expr)
	return needs
}

func inspectArrayExpr(expr ast.Expr) (needsArrayEval bool, producesArray bool) {
	if expr == nil {
		return false, false
	}
	switch e := expr.(type) {
	case *ast.ArrayLitExpr:
		return false, true
	case *ast.RangeExpr, *ast.SpillRefExpr, *ast.Ref3DExpr:
		return false, true
	case *ast.ParenExpr:
		return inspectArrayExpr(e.Inner)
	case *ast.UnaryExpr:
		needs, prod := inspectArrayExpr(e.Operand)
		if prod {
			return true, true
		}
		return needs, false
	case *ast.BinaryExpr:
		lNeeds, lProd := inspectArrayExpr(e.Left)
		rNeeds, rProd := inspectArrayExpr(e.Right)
		if lProd || rProd {
			return true, true
		}
		return lNeeds || rNeeds, false
	case *ast.UnionExpr:
		anyNeeds := false
		for _, p := range e.Parts {
			n, _ := inspectArrayExpr(p)
			if n {
				anyNeeds = true
			}
		}
		return anyNeeds, false
	case *ast.InvokeExpr:
		needs, _ := inspectArrayExpr(e.Callee)
		anyArgProd := false
		for _, a := range e.Args {
			n, p := inspectArrayExpr(a)
			if n {
				needs = true
			}
			if p {
				anyArgProd = true
			}
		}
		if anyArgProd {
			return true, true
		}
		return needs, false
	case *ast.CallExpr:
		anyArgNeeds := false
		anyArgProd := false
		for _, a := range e.Args {
			n, p := inspectArrayExpr(a)
			if n {
				anyArgNeeds = true
			}
			if p {
				anyArgProd = true
			}
		}
		name := funcs.StripXLFNPrefix(e.Name)
		if dynamicArrayProducingFuncs[name] {
			return true, true
		}
		if anyArgProd && !rangeAcceptingFuncs[name] {
			return true, true
		}
		return anyArgNeeds, false
	default:
		return false, false
	}
}

func maxRelID(raw []byte) int {
	maxID := 0
	for _, m := range reRelID.FindAllSubmatch(raw, -1) {
		if len(m) == 2 {
			if n, err := strconv.Atoi(string(m[1])); err == nil && n > maxID {
				maxID = n
			}
		}
	}
	return maxID
}
