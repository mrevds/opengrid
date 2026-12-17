package xlsxio

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

const (
	relTypePivotTable    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotTable"
	relTypePivotCacheDef = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotCacheDefinition"
	relTypePivotCacheRec = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotCacheRecords"
	ctPivotTable         = "application/vnd.openxmlformats-officedocument.spreadsheetml.pivotTable+xml"
	ctPivotCacheDef      = "application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheDefinition+xml"
	ctPivotCacheRec      = "application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheRecords+xml"
	nsPivotMain          = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	nsPivotRel           = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	opengridPivotExtURI  = "{9E2C4A1D-8B7F-4D3A-9C1E-5B6A2E1F0001}"
	nsOpenGridPivotExt   = "http://opengrid.local/schemas/pivot/2026"
)

func hasAnyPivots(wb *workbook.Workbook) bool {
	if wb == nil {
		return false
	}
	for _, sh := range wb.Sheets {
		if sh != nil && (sh.Pivot != nil || len(sh.EmbeddedPivots) > 0) {
			return true
		}
	}
	return false
}

type pivotPackagePatch struct {
	extraFiles          map[string][]byte // zip path -> XML bytes for pivotTables and pivotCache parts
	sheetRelsEntries    map[string]string // sheet rels path -> Relationship element XML to inject/create
	contentTypeOvds     string            // Override XML elements to insert before </Types>
	workbookRelEntry    string            // Relationship XML elements to insert into xl/_rels/workbook.xml.rels
	workbookPivotCaches string            // <pivotCaches>...</pivotCaches> XML to insert before </workbook>
}

type resolvedPivotCacheSource struct {
	sheet      *workbook.Sheet
	sheetName  string
	rangeRef   coord.RangeRef
	tableName  string
	headers    []string
	records    [][]value.Value
	sharedCols [][]value.Value
	// inlineNum marks all-numeric measure columns: Excel stores them without shared items.
	inlineNum []bool
}

func resolvePivotMetaSource(wb *workbook.Workbook, pm *workbook.PivotMeta) (*workbook.Sheet, coord.RangeRef) {
	if wb == nil || pm == nil {
		return nil, coord.RangeRef{}
	}
	if tblName := strings.TrimSpace(pm.SourceTable); tblName != "" {
		for _, sh := range wb.Sheets {
			if sh == nil {
				continue
			}
			for _, tbl := range sh.Tables {
				if strings.EqualFold(tbl.Name, tblName) {
					rg := tbl.Range.Normalize()
					if tbl.HasTotalRow && rg.End.Row > rg.Start.Row {
						rg.End.Row--
					}
					return sh, rg
				}
			}
		}
	}
	if pm.SourceSheetID != "" {
		if sh, err := wb.SheetByID(pm.SourceSheetID); err == nil {
			return sh, pm.SourceRange.Normalize()
		}
	}
	return nil, pm.SourceRange.Normalize()
}

func effectivePivotRowCols(pm *workbook.PivotMeta) []int32 {
	if len(pm.RowFieldCols) > 0 {
		out := make([]int32, len(pm.RowFieldCols))
		copy(out, pm.RowFieldCols)
		return out
	}
	out := []int32{pm.RowFieldCol}
	if pm.SubRowFieldCol >= 0 {
		out = append(out, pm.SubRowFieldCol)
	}
	return out
}

func effectivePivotColCols(pm *workbook.PivotMeta) []int32 {
	if len(pm.ColFieldCols) > 0 {
		out := make([]int32, len(pm.ColFieldCols))
		copy(out, pm.ColFieldCols)
		return out
	}
	if pm.ColFieldCol >= 0 {
		return []int32{pm.ColFieldCol}
	}
	return nil
}

func effectivePivotValueFields(pm *workbook.PivotMeta) []workbook.PivotValueField {
	if len(pm.ValueFields) > 0 {
		out := make([]workbook.PivotValueField, len(pm.ValueFields))
		copy(out, pm.ValueFields)
		for i := range out {
			if out[i].Agg == "" {
				out[i].Agg = pm.Agg
			}
			if out[i].Agg == "" {
				out[i].Agg = "SUM"
			}
		}
		return out
	}
	if len(pm.CalcFields) > 0 && pm.ValueFieldCol < 0 {
		return nil
	}
	agg := pm.Agg
	if agg == "" {
		agg = "SUM"
	}
	return []workbook.PivotValueField{{
		Col:    pm.ValueFieldCol,
		Agg:    agg,
		ShowAs: pm.ShowAs,
	}}
}

func extractPivotCacheSource(wb *workbook.Workbook, pm *workbook.PivotMeta, rowCols, colCols []int32, valFields []workbook.PivotValueField) resolvedPivotCacheSource {
	srcSh, rg := resolvePivotMetaSource(wb, pm)
	out := resolvedPivotCacheSource{
		sheet:     srcSh,
		rangeRef:  rg,
		tableName: strings.TrimSpace(pm.SourceTable),
	}
	if srcSh != nil {
		out.sheetName = srcSh.Name
	}

	maxCol := int32(0)
	for _, c := range rowCols {
		if c > maxCol {
			maxCol = c
		}
	}
	for _, c := range colCols {
		if c > maxCol {
			maxCol = c
		}
	}
	for _, vf := range valFields {
		if vf.Col > maxCol {
			maxCol = vf.Col
		}
	}
	if pm.FilterFieldCol > maxCol {
		maxCol = pm.FilterFieldCol
	}

	if srcSh != nil && rg.End.Row >= rg.Start.Row && rg.End.Col >= rg.Start.Col {
		width := int(rg.End.Col - rg.Start.Col + 1)
		if int(maxCol)+1 > width {
			width = int(maxCol) + 1
		}
		out.headers = make([]string, width)
		for c := 0; c < width; c++ {
			h := strings.TrimSpace(srcSh.ValueAt(coord.CellRef{Row: rg.Start.Row, Col: rg.Start.Col + int32(c)}).DisplayString())
			if h == "" {
				h = fmt.Sprintf("Field%d", c+1)
			}
			out.headers[c] = h
		}
		out.sharedCols = make([][]value.Value, width)
		seen := make([]map[string]struct{}, width)
		for c := 0; c < width; c++ {
			seen[c] = make(map[string]struct{})
		}
		for r := rg.Start.Row + 1; r <= rg.End.Row; r++ {
			rec := make([]value.Value, width)
			for c := 0; c < width; c++ {
				v := srcSh.ValueAt(coord.CellRef{Row: r, Col: rg.Start.Col + int32(c)})
				rec[c] = v
				key := cacheValueDedupKey(v)
				if _, ok := seen[c][key]; !ok {
					seen[c][key] = struct{}{}
					out.sharedCols[c] = append(out.sharedCols[c], v)
				}
			}
			out.records = append(out.records, rec)
		}
		return out
	}

	width := int(maxCol) + 1
	if width < 1 {
		width = 1
	}
	out.headers = make([]string, width)
	out.sharedCols = make([][]value.Value, width)
	for c := 0; c < width; c++ {
		out.headers[c] = fmt.Sprintf("Field%d", c+1)
	}
	return out
}

func cacheValueDedupKey(v value.Value) string {
	switch v.Kind {
	case value.KindNumber:
		return "n:" + strconv.FormatFloat(v.Num, 'g', 15, 64)
	case value.KindBool:
		if v.Bool {
			return "b:1"
		}
		return "b:0"
	case value.KindString:
		return "s:" + v.Str
	case value.KindError:
		return "e:" + v.Err.String()
	default:
		return "m:"
	}
}

func writeCacheAtomXML(buf *strings.Builder, v value.Value) {
	switch v.Kind {
	case value.KindNumber:
		fmt.Fprintf(buf, `<n v="%s"/>`, strconv.FormatFloat(v.Num, 'g', 15, 64))
	case value.KindBool:
		if v.Bool {
			buf.WriteString(`<b v="1"/>`)
		} else {
			buf.WriteString(`<b v="0"/>`)
		}
	case value.KindString:
		fmt.Fprintf(buf, `<s v="%s"/>`, xmlEscapeAttr(v.Str))
	case value.KindError:
		fmt.Fprintf(buf, `<e v="%s"/>`, xmlEscapeAttr(v.Err.String()))
	default:
		buf.WriteString(`<m/>`)
	}
}

func toOOXMLSubtotal(agg string) string {
	switch strings.ToUpper(strings.TrimSpace(agg)) {
	case "COUNT":
		return "count"
	case "AVERAGE", "AVG":
		return "average"
	case "MIN":
		return "min"
	case "MAX":
		return "max"
	default:
		return "sum"
	}
}

func fromOOXMLSubtotal(sub string) string {
	switch strings.ToLower(strings.TrimSpace(sub)) {
	case "count":
		return "COUNT"
	case "average":
		return "AVERAGE"
	case "min":
		return "MIN"
	case "max":
		return "MAX"
	default:
		return "SUM"
	}
}

func toOOXMLShowAs(showAs string) string {
	switch strings.TrimSpace(showAs) {
	case "pct_grand":
		return "percentOfTotal"
	case "pct_row":
		return "percentOfRow"
	case "pct_col":
		return "percentOfCol"
	default:
		return ""
	}
}

func fromOOXMLShowAs(showDataAs string) string {
	switch strings.TrimSpace(showDataAs) {
	case "percentOfTotal":
		return "pct_grand"
	case "percentOfRow":
		return "pct_row"
	case "percentOfCol":
		return "pct_col"
	default:
		return ""
	}
}

// buildPivotPackagePatch generates OOXML PivotCache and PivotTable parts, relationships,
// and ContentTypes entries for every sheet in wb with sh.Pivot != nil.
func buildPivotPackagePatch(wb *workbook.Workbook) pivotPackagePatch {
	var p pivotPackagePatch
	if !hasAnyPivots(wb) {
		return p
	}
	p.extraFiles = make(map[string][]byte)
	p.sheetRelsEntries = make(map[string]string)

	var ctBuf strings.Builder
	var wbRelBuf strings.Builder
	var wbCacheBuf strings.Builder
	pivotIdx := 0

	type pivotItem struct {
		pm  *workbook.PivotMeta
		loc string
	}
	for i, sh := range wb.Sheets {
		if sh == nil || (sh.Pivot == nil && len(sh.EmbeddedPivots) == 0) {
			continue
		}
		var items []pivotItem
		if sh.Pivot != nil {
			loc := "A1:B2"
			if bounds, ok := sh.Grid.UsedBounds(); ok {
				loc = bounds.Start.String() + ":" + bounds.End.String()
			}
			items = append(items, pivotItem{pm: sh.Pivot, loc: loc})
		}
		for k := range sh.EmbeddedPivots {
			ep := sh.EmbeddedPivots[k]
			ext := ep.Extent.Normalize()
			items = append(items, pivotItem{pm: &ep.Meta, loc: ext.Start.String() + ":" + ext.End.String()})
		}
		for _, it := range items {
			pm := it.pm
			pivotIdx++
			cacheID := pivotIdx
			sheetNum := i + 1

			rowCols := effectivePivotRowCols(pm)
			colCols := effectivePivotColCols(pm)
			valFields := effectivePivotValueFields(pm)
			src := extractPivotCacheSource(wb, pm, rowCols, colCols, valFields)
			markInlineNumeric(&src, rowCols, colCols, pm.FilterFieldCol)

			// 1. xl/pivotCache/pivotCacheRecords{N}.xml
			recPath := fmt.Sprintf("xl/pivotCache/pivotCacheRecords%d.xml", pivotIdx)
			p.extraFiles[recPath] = buildPivotCacheRecordsXML(src)

			// 2. xl/pivotCache/pivotCacheDefinition{N}.xml & .rels
			defPath := fmt.Sprintf("xl/pivotCache/pivotCacheDefinition%d.xml", pivotIdx)
			p.extraFiles[defPath] = buildPivotCacheDefinitionXML(src)
			defRelsPath := fmt.Sprintf("xl/pivotCache/_rels/pivotCacheDefinition%d.xml.rels", pivotIdx)
			p.extraFiles[defRelsPath] = newRelsDocument(fmt.Sprintf(
				`<Relationship Id="rId1" Type="%s" Target="pivotCacheRecords%d.xml"/>`,
				relTypePivotCacheRec, pivotIdx,
			))

			// 3. xl/pivotTables/pivotTable{N}.xml & .rels
			ptPath := fmt.Sprintf("xl/pivotTables/pivotTable%d.xml", pivotIdx)
			p.extraFiles[ptPath] = buildPivotTableXML(pivotIdx, cacheID, it.loc, pm, src, rowCols, colCols, valFields)
			ptRelsPath := fmt.Sprintf("xl/pivotTables/_rels/pivotTable%d.xml.rels", pivotIdx)
			p.extraFiles[ptRelsPath] = newRelsDocument(fmt.Sprintf(
				`<Relationship Id="rId1" Type="%s" Target="../pivotCache/pivotCacheDefinition%d.xml"/>`,
				relTypePivotCacheDef, pivotIdx,
			))

			// 4. ContentTypes, sheet rels, workbook rels, workbook <pivotCaches>.
			fmt.Fprintf(&ctBuf, `<Override PartName="/%s" ContentType="%s"/>`, defPath, ctPivotCacheDef)
			fmt.Fprintf(&ctBuf, `<Override PartName="/%s" ContentType="%s"/>`, recPath, ctPivotCacheRec)
			fmt.Fprintf(&ctBuf, `<Override PartName="/%s" ContentType="%s"/>`, ptPath, ctPivotTable)

			sheetRelsPath := fmt.Sprintf("xl/worksheets/_rels/sheet%d.xml.rels", sheetNum)
			p.sheetRelsEntries[sheetRelsPath] += fmt.Sprintf(
				`<Relationship Id="rIdOgPT%d" Type="%s" Target="../pivotTables/pivotTable%d.xml"/>`,
				pivotIdx, relTypePivotTable, pivotIdx,
			)
			fmt.Fprintf(&wbRelBuf,
				`<Relationship Id="rIdOgPC%d" Type="%s" Target="pivotCache/pivotCacheDefinition%d.xml"/>`,
				pivotIdx, relTypePivotCacheDef, pivotIdx,
			)
			fmt.Fprintf(&wbCacheBuf, `<pivotCache cacheId="%d" r:id="rIdOgPC%d"/>`, cacheID, pivotIdx)
		}
	}

	p.contentTypeOvds = ctBuf.String()
	p.workbookRelEntry = wbRelBuf.String()
	if wbCacheBuf.Len() > 0 {
		p.workbookPivotCaches = `<pivotCaches>` + wbCacheBuf.String() + `</pivotCaches>`
	}
	return p
}

func buildPivotCacheRecordsXML(src resolvedPivotCacheSource) []byte {
	var buf strings.Builder
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	fmt.Fprintf(&buf, `<pivotCacheRecords xmlns="%s" xmlns:r="%s" count="%d">`, nsPivotMain, nsPivotRel, len(src.records))
	for _, rec := range src.records {
		buf.WriteString(`<r>`)
		for c, v := range rec {
			if c >= len(src.sharedCols) || (c < len(src.inlineNum) && src.inlineNum[c]) {
				writeCacheAtomXML(&buf, v)
				continue
			}
			fmt.Fprintf(&buf, `<x v="%d"/>`, cacheSharedIndex(src.sharedCols[c], v))
		}
		buf.WriteString(`</r>`)
	}
	buf.WriteString(`</pivotCacheRecords>`)
	return []byte(buf.String())
}

func buildPivotCacheDefinitionXML(src resolvedPivotCacheSource) []byte {
	var buf strings.Builder
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	fmt.Fprintf(&buf,
		`<pivotCacheDefinition xmlns="%s" xmlns:r="%s" r:id="rId1" refreshedVersion="8" createdVersion="8" recordCount="%d">`,
		nsPivotMain, nsPivotRel, len(src.records),
	)
	buf.WriteString(`<cacheSource type="worksheet"><worksheetSource`)
	if src.rangeRef != (coord.RangeRef{}) {
		rgStr := src.rangeRef.Start.String() + ":" + src.rangeRef.End.String()
		fmt.Fprintf(&buf, ` ref="%s"`, xmlEscapeAttr(rgStr))
	}
	if src.sheetName != "" {
		fmt.Fprintf(&buf, ` sheet="%s"`, xmlEscapeAttr(src.sheetName))
	}
	if src.tableName != "" {
		fmt.Fprintf(&buf, ` name="%s"`, xmlEscapeAttr(src.tableName))
	}
	buf.WriteString(`/></cacheSource>`)

	fmt.Fprintf(&buf, `<cacheFields count="%d">`, len(src.headers))
	for c, hdr := range src.headers {
		fmt.Fprintf(&buf, `<cacheField name="%s" numFmtId="0">`, xmlEscapeAttr(hdr))
		items := src.sharedCols[c]
		hasStr, hasNum, hasBlank := false, false, false
		for _, v := range items {
			switch v.Kind {
			case value.KindString:
				hasStr = true
			case value.KindNumber:
				hasNum = true
			case value.KindEmpty:
				hasBlank = true
			}
		}
		if c < len(src.inlineNum) && src.inlineNum[c] {
			lo, hi, allInt := items[0].Num, items[0].Num, true
			for _, v := range items {
				lo, hi = math.Min(lo, v.Num), math.Max(hi, v.Num)
				if v.Num != math.Trunc(v.Num) {
					allInt = false
				}
			}
			buf.WriteString(`<sharedItems containsSemiMixedTypes="0" containsString="0" containsNumber="1"`)
			if allInt {
				buf.WriteString(` containsInteger="1"`)
			}
			fmt.Fprintf(&buf, ` minValue="%s" maxValue="%s"/></cacheField>`,
				strconv.FormatFloat(lo, 'g', 15, 64), strconv.FormatFloat(hi, 'g', 15, 64))
			continue
		}
		fmt.Fprintf(&buf, `<sharedItems count="%d"`, len(items))
		if hasStr {
			buf.WriteString(` containsString="1"`)
		} else {
			buf.WriteString(` containsString="0"`)
		}
		if hasNum {
			buf.WriteString(` containsNumber="1"`)
		}
		if hasBlank {
			buf.WriteString(` containsBlank="1"`)
		}
		buf.WriteString(`>`)
		for _, v := range items {
			writeCacheAtomXML(&buf, v)
		}
		buf.WriteString(`</sharedItems></cacheField>`)
	}
	buf.WriteString(`</cacheFields></pivotCacheDefinition>`)
	return []byte(buf.String())
}

func buildPivotTableXML(
	pivotIdx, cacheID int,
	locRef string,
	pm *workbook.PivotMeta,
	src resolvedPivotCacheSource,
	rowCols, colCols []int32,
	valFields []workbook.PivotValueField,
) []byte {
	firstDataCol := len(rowCols)
	if firstDataCol < 1 {
		firstDataCol = 1
	}

	rowSet := make(map[int32]bool, len(rowCols))
	for _, c := range rowCols {
		rowSet[c] = true
	}
	colSet := make(map[int32]bool, len(colCols))
	for _, c := range colCols {
		colSet[c] = true
	}
	valSet := make(map[int32]bool, len(valFields))
	for _, vf := range valFields {
		if vf.Col >= 0 {
			valSet[vf.Col] = true
		}
	}

	var buf strings.Builder
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	fmt.Fprintf(&buf,
		`<pivotTableDefinition xmlns="%s" name="PivotTable%d" cacheId="%d" dataCaption="Values" updatedVersion="8" minRefreshableVersion="3" createdVersion="8">`,
		nsPivotMain, pivotIdx, cacheID,
	)
	fmt.Fprintf(&buf, `<location ref="%s" firstHeaderRow="1" firstDataRow="1" firstDataCol="%d"/>`,
		xmlEscapeAttr(locRef), firstDataCol,
	)

	numFields := len(src.headers)
	fmt.Fprintf(&buf, `<pivotFields count="%d">`, numFields)
	for c := 0; c < numFields; c++ {
		idx := int32(c)
		buf.WriteString(`<pivotField`)
		switch {
		case rowSet[idx]:
			buf.WriteString(` axis="axisRow"`)
		case colSet[idx]:
			buf.WriteString(` axis="axisCol"`)
		case pm.FilterFieldCol == idx:
			buf.WriteString(` axis="axisPage"`)
		}
		if valSet[idx] {
			buf.WriteString(` dataField="1"`)
		}
		axisField := rowSet[idx] || colSet[idx] || pm.FilterFieldCol == idx
		if axisField && c < len(src.sharedCols) {
			n := len(src.sharedCols[c])
			fmt.Fprintf(&buf, ` showAll="0"><items count="%d">`, n+1)
			for k := 0; k < n; k++ {
				fmt.Fprintf(&buf, `<item x="%d"/>`, k)
			}
			buf.WriteString(`<item t="default"/></items></pivotField>`)
		} else {
			buf.WriteString(` showAll="0"/>`)
		}
	}
	buf.WriteString(`</pivotFields>`)

	if len(rowCols) > 0 {
		fmt.Fprintf(&buf, `<rowFields count="%d">`, len(rowCols))
		for _, c := range rowCols {
			fmt.Fprintf(&buf, `<field x="%d"/>`, c)
		}
		buf.WriteString(`</rowFields>`)
	}

	colFieldEntries := make([]int32, 0, len(colCols)+1)
	colFieldEntries = append(colFieldEntries, colCols...)
	if len(valFields)+len(pm.CalcFields) > 1 {
		colFieldEntries = append(colFieldEntries, -2)
	}
	if len(colFieldEntries) > 0 {
		fmt.Fprintf(&buf, `<colFields count="%d">`, len(colFieldEntries))
		for _, c := range colFieldEntries {
			fmt.Fprintf(&buf, `<field x="%d"/>`, c)
		}
		buf.WriteString(`</colFields>`)
	}

	if pm.FilterFieldCol >= 0 {
		fmt.Fprintf(&buf, `<pageFields count="1"><pageField fld="%d" hier="-1"/></pageFields>`, pm.FilterFieldCol)
	}

	if len(valFields) > 0 {
		fmt.Fprintf(&buf, `<dataFields count="%d">`, len(valFields))
		for _, vf := range valFields {
			name := strings.TrimSpace(vf.Label)
			if name == "" {
				if int(vf.Col) >= 0 && int(vf.Col) < len(src.headers) {
					// Excel requires data-field names that differ from every source field name.
					name = aggCaption(vf.Agg) + " of " + src.headers[vf.Col]
				} else {
					name = vf.Agg
				}
			}
			fmt.Fprintf(&buf, `<dataField name="%s" fld="%d" subtotal="%s"`,
				xmlEscapeAttr(name), vf.Col, toOOXMLSubtotal(vf.Agg),
			)
			if sda := toOOXMLShowAs(vf.ShowAs); sda != "" {
				fmt.Fprintf(&buf, ` showDataAs="%s"`, sda)
			}
			buf.WriteString(` baseField="0" baseItem="0"/>`)
		}
		buf.WriteString(`</dataFields>`)
	}

	// OpenGrid lossless extension metadata.
	writeOpenGridPivotExt(&buf, pm)
	buf.WriteString(`</pivotTableDefinition>`)
	return []byte(buf.String())
}

func writeOpenGridPivotExt(buf *strings.Builder, pm *workbook.PivotMeta) {
	rgStr := ""
	if pm.SourceRange != (coord.RangeRef{}) {
		n := pm.SourceRange.Normalize()
		rgStr = n.Start.String() + ":" + n.End.String()
	}
	sortDescStr := "0"
	if pm.SortDesc {
		sortDescStr = "1"
	}

	fmt.Fprintf(buf, `<extLst><ext uri="%s" xmlns:og="%s">`, opengridPivotExtURI, nsOpenGridPivotExt)
	fmt.Fprintf(buf,
		`<og:pivotMeta sourceSheetId="%s" sourceRange="%s" sourceTable="%s" rowFieldCol="%d" subRowFieldCol="%d" colFieldCol="%d" valueFieldCol="%d" filterFieldCol="%d" filterValue="%s" agg="%s" showAs="%s" dateGroup="%s" sortByCol="%d" sortDesc="%s">`,
		xmlEscapeAttr(pm.SourceSheetID),
		xmlEscapeAttr(rgStr),
		xmlEscapeAttr(pm.SourceTable),
		pm.RowFieldCol,
		pm.SubRowFieldCol,
		pm.ColFieldCol,
		pm.ValueFieldCol,
		pm.FilterFieldCol,
		xmlEscapeAttr(pm.FilterValue),
		xmlEscapeAttr(pm.Agg),
		xmlEscapeAttr(pm.ShowAs),
		xmlEscapeAttr(pm.DateGroup),
		pm.SortByCol,
		sortDescStr,
	)

	if len(pm.RowFieldCols) > 0 {
		buf.WriteString(`<og:rowFieldCols>`)
		for _, c := range pm.RowFieldCols {
			fmt.Fprintf(buf, `<og:col idx="%d"/>`, c)
		}
		buf.WriteString(`</og:rowFieldCols>`)
	}
	if len(pm.ColFieldCols) > 0 {
		buf.WriteString(`<og:colFieldCols>`)
		for _, c := range pm.ColFieldCols {
			fmt.Fprintf(buf, `<og:col idx="%d"/>`, c)
		}
		buf.WriteString(`</og:colFieldCols>`)
	}
	if len(pm.ValueFields) > 0 {
		buf.WriteString(`<og:valueFields>`)
		for _, vf := range pm.ValueFields {
			fmt.Fprintf(buf, `<og:valueField col="%d" agg="%s" label="%s" showAs="%s"/>`,
				vf.Col, xmlEscapeAttr(vf.Agg), xmlEscapeAttr(vf.Label), xmlEscapeAttr(vf.ShowAs),
			)
		}
		buf.WriteString(`</og:valueFields>`)
	}
	if len(pm.CalcFields) > 0 {
		buf.WriteString(`<og:calcFields>`)
		for _, cf := range pm.CalcFields {
			fmt.Fprintf(buf, `<og:calcField name="%s" formula="%s"/>`,
				xmlEscapeAttr(cf.Name), xmlEscapeAttr(cf.Formula),
			)
		}
		buf.WriteString(`</og:calcFields>`)
	}
	if len(pm.SlicerFilters) > 0 {
		cols := make([]int32, 0, len(pm.SlicerFilters))
		for c := range pm.SlicerFilters {
			cols = append(cols, c)
		}
		sort.Slice(cols, func(i, j int) bool { return cols[i] < cols[j] })
		buf.WriteString(`<og:slicerFilters>`)
		for _, c := range cols {
			fmt.Fprintf(buf, `<og:slicerFilter col="%d">`, c)
			for _, v := range pm.SlicerFilters[c] {
				fmt.Fprintf(buf, `<og:val v="%s"/>`, xmlEscapeAttr(v))
			}
			buf.WriteString(`</og:slicerFilter>`)
		}
		buf.WriteString(`</og:slicerFilters>`)
	}
	buf.WriteString(`</og:pivotMeta></ext></extLst>`)
}

// readSheetPivotTables parses OOXML pivotTable and pivotCacheDefinition parts referenced
// by sheetPath and populates sh.Pivot when present.
func readSheetPivotTables(zr *zip.Reader, zipIndex map[string]*zip.File, sheetPath string, wb *workbook.Workbook, sh *workbook.Sheet) {
	if zr == nil || sh == nil {
		return
	}
	ptRels := relsOf(zr, sheetPath, "/pivotTable")
	if len(ptRels) == 0 {
		return
	}
	relIDs := make([]string, 0, len(ptRels))
	for rid := range ptRels {
		relIDs = append(relIDs, rid)
	}
	sort.Strings(relIDs)

	for _, rid := range relIDs {
		ptPath := ptRels[rid]
		ptData, err := readZipFileBytes(zipIndex[ptPath])
		if err != nil || len(ptData) == 0 {
			continue
		}
		pm := parsePivotTableAndCache(zr, zipIndex, ptPath, ptData, wb)
		if pm == nil {
			continue
		}
		var loc struct {
			Location struct {
				Ref string `xml:"ref,attr"`
			} `xml:"location"`
		}
		_ = xml.Unmarshal(ptData, &loc)
		ext, err := coord.ParseRangeA1(strings.ReplaceAll(loc.Location.Ref, "$", ""))
		// A single pivot that covers everything on the sheet is a "pivot sheet"; anything else lives on a
		// worksheet next to other cells (Existing Worksheet) and must not take the whole sheet over.
		covers := true // an empty sheet is a pivot sheet
		if b, ok := sh.Grid.UsedBounds(); ok && err == nil {
			e := ext.Normalize()
			covers = e.Start.Row <= b.Start.Row && e.Start.Col <= b.Start.Col && e.End.Row >= b.End.Row && e.End.Col >= b.End.Col
		}
		if (err != nil || covers) && sh.Pivot == nil && len(sh.EmbeddedPivots) == 0 && len(relIDs) == 1 {
			sh.Pivot = pm
			continue
		}
		if err != nil {
			continue
		}
		e := ext.Normalize()
		sh.EmbeddedPivots = append(sh.EmbeddedPivots, workbook.EmbeddedPivot{
			ID:     fmt.Sprintf("pivot_%d_%d_%d", e.Start.Row, e.Start.Col, len(sh.EmbeddedPivots)+1),
			Anchor: e.Start,
			Extent: e,
			Meta:   *pm,
		})
	}
}

type xmlPivotExtMeta struct {
	SourceSheetID  string `xml:"sourceSheetId,attr"`
	SourceRange    string `xml:"sourceRange,attr"`
	SourceTable    string `xml:"sourceTable,attr"`
	RowFieldCol    int32  `xml:"rowFieldCol,attr"`
	SubRowFieldCol int32  `xml:"subRowFieldCol,attr"`
	ColFieldCol    int32  `xml:"colFieldCol,attr"`
	ValueFieldCol  int32  `xml:"valueFieldCol,attr"`
	FilterFieldCol int32  `xml:"filterFieldCol,attr"`
	FilterValue    string `xml:"filterValue,attr"`
	Agg            string `xml:"agg,attr"`
	ShowAs         string `xml:"showAs,attr"`
	DateGroup      string `xml:"dateGroup,attr"`
	SortByCol      int    `xml:"sortByCol,attr"`
	SortDesc       string `xml:"sortDesc,attr"`
	RowFieldCols   []struct {
		Idx int32 `xml:"idx,attr"`
	} `xml:"rowFieldCols>col"`
	ColFieldCols []struct {
		Idx int32 `xml:"idx,attr"`
	} `xml:"colFieldCols>col"`
	ValueFields []struct {
		Col    int32  `xml:"col,attr"`
		Agg    string `xml:"agg,attr"`
		Label  string `xml:"label,attr"`
		ShowAs string `xml:"showAs,attr"`
	} `xml:"valueFields>valueField"`
	CalcFields []struct {
		Name    string `xml:"name,attr"`
		Formula string `xml:"formula,attr"`
	} `xml:"calcFields>calcField"`
	SlicerFilters []struct {
		Col  int32 `xml:"col,attr"`
		Vals []struct {
			V string `xml:"v,attr"`
		} `xml:"val"`
	} `xml:"slicerFilters>slicerFilter"`
}

func parsePivotTableAndCache(
	zr *zip.Reader,
	zipIndex map[string]*zip.File,
	ptPath string,
	ptData []byte,
	wb *workbook.Workbook,
) *workbook.PivotMeta {
	var ptDoc struct {
		CacheID   int `xml:"cacheId,attr"`
		RowFields []struct {
			X int32 `xml:"x,attr"`
		} `xml:"rowFields>field"`
		ColFields []struct {
			X int32 `xml:"x,attr"`
		} `xml:"colFields>field"`
		PageFields []struct {
			Fld int32 `xml:"fld,attr"`
		} `xml:"pageFields>pageField"`
		DataFields []struct {
			Name       string `xml:"name,attr"`
			Fld        int32  `xml:"fld,attr"`
			Subtotal   string `xml:"subtotal,attr"`
			ShowDataAs string `xml:"showDataAs,attr"`
		} `xml:"dataFields>dataField"`
		Exts []struct {
			URI  string           `xml:"uri,attr"`
			Meta *xmlPivotExtMeta `xml:"pivotMeta"`
		} `xml:"extLst>ext"`
	}
	if xml.Unmarshal(ptData, &ptDoc) != nil {
		return nil
	}

	pm := &workbook.PivotMeta{
		SubRowFieldCol: -1,
		ColFieldCol:    -1,
		FilterFieldCol: -1,
		Agg:            "SUM",
	}

	// Read associated pivotCacheDefinition if linked.
	pcRels := relsOf(zr, ptPath, "/pivotCacheDefinition")
	if len(pcRels) > 0 {
		rids := make([]string, 0, len(pcRels))
		for rid := range pcRels {
			rids = append(rids, rid)
		}
		sort.Strings(rids)
		if pcData, err := readZipFileBytes(zipIndex[pcRels[rids[0]]]); err == nil && len(pcData) > 0 {
			var pcDoc struct {
				CacheSource struct {
					WorksheetSource *struct {
						Ref   string `xml:"ref,attr"`
						Sheet string `xml:"sheet,attr"`
						Name  string `xml:"name,attr"`
					} `xml:"worksheetSource"`
				} `xml:"cacheSource"`
			}
			if xml.Unmarshal(pcData, &pcDoc) == nil && pcDoc.CacheSource.WorksheetSource != nil {
				ws := pcDoc.CacheSource.WorksheetSource
				if ws.Name != "" {
					pm.SourceTable = ws.Name
				}
				if ws.Sheet != "" && wb != nil {
					if srcSh, err := wb.SheetByName(ws.Sheet); err == nil {
						pm.SourceSheetID = srcSh.ID
					}
				}
				if ws.Ref != "" {
					if rg, err := coord.ParseRangeA1(strings.ReplaceAll(ws.Ref, "$", "")); err == nil {
						pm.SourceRange = rg.Normalize()
					}
				}
			}
		}
	}

	// Fallback table lookup when worksheetSource specifies table name without sheet/ref.
	if pm.SourceTable != "" && (pm.SourceSheetID == "" || pm.SourceRange == (coord.RangeRef{})) && wb != nil {
		if srcSh, rg := resolvePivotMetaSource(wb, pm); srcSh != nil {
			if pm.SourceSheetID == "" {
				pm.SourceSheetID = srcSh.ID
			}
			if pm.SourceRange == (coord.RangeRef{}) {
				pm.SourceRange = rg
			}
		}
	}

	// Populate standard OOXML axis and data fields.
	var rowCols []int32
	for _, rf := range ptDoc.RowFields {
		if rf.X >= 0 {
			rowCols = append(rowCols, rf.X)
		}
	}
	if len(rowCols) > 0 {
		pm.RowFieldCols = rowCols
		pm.RowFieldCol = rowCols[0]
		if len(rowCols) >= 2 {
			pm.SubRowFieldCol = rowCols[1]
		}
	}

	var colCols []int32
	for _, cf := range ptDoc.ColFields {
		if cf.X >= 0 {
			colCols = append(colCols, cf.X)
		}
	}
	if len(colCols) > 0 {
		pm.ColFieldCols = colCols
		pm.ColFieldCol = colCols[0]
	}

	if len(ptDoc.PageFields) > 0 && ptDoc.PageFields[0].Fld >= 0 {
		pm.FilterFieldCol = ptDoc.PageFields[0].Fld
	}

	if len(ptDoc.DataFields) > 0 {
		pm.ValueFields = make([]workbook.PivotValueField, 0, len(ptDoc.DataFields))
		for _, df := range ptDoc.DataFields {
			pm.ValueFields = append(pm.ValueFields, workbook.PivotValueField{
				Col:    df.Fld,
				Agg:    fromOOXMLSubtotal(df.Subtotal),
				Label:  df.Name,
				ShowAs: fromOOXMLShowAs(df.ShowDataAs),
			})
		}
		pm.ValueFieldCol = pm.ValueFields[0].Col
		pm.Agg = pm.ValueFields[0].Agg
		pm.ShowAs = pm.ValueFields[0].ShowAs
	}

	// Overlay OpenGrid lossless extension metadata if present.
	for _, ext := range ptDoc.Exts {
		if ext.URI == opengridPivotExtURI && ext.Meta != nil {
			applyOpenGridPivotExt(pm, ext.Meta, wb)
			break
		}
	}

	return pm
}

func applyOpenGridPivotExt(pm *workbook.PivotMeta, m *xmlPivotExtMeta, wb *workbook.Workbook) {
	pm.SourceTable = m.SourceTable
	if m.SourceRange != "" {
		if rg, err := coord.ParseRangeA1(strings.ReplaceAll(m.SourceRange, "$", "")); err == nil {
			pm.SourceRange = rg.Normalize()
		}
	}
	if pm.SourceSheetID == "" && m.SourceSheetID != "" {
		pm.SourceSheetID = m.SourceSheetID
	}
	pm.RowFieldCol = m.RowFieldCol
	pm.SubRowFieldCol = m.SubRowFieldCol
	pm.ColFieldCol = m.ColFieldCol
	pm.ValueFieldCol = m.ValueFieldCol
	pm.FilterFieldCol = m.FilterFieldCol
	pm.FilterValue = m.FilterValue
	if m.Agg != "" {
		pm.Agg = m.Agg
	}
	pm.ShowAs = m.ShowAs
	pm.DateGroup = m.DateGroup
	pm.SortByCol = m.SortByCol
	pm.SortDesc = m.SortDesc == "1" || strings.EqualFold(m.SortDesc, "true")

	if len(m.RowFieldCols) > 0 {
		pm.RowFieldCols = make([]int32, len(m.RowFieldCols))
		for i, c := range m.RowFieldCols {
			pm.RowFieldCols[i] = c.Idx
		}
	} else {
		pm.RowFieldCols = nil
	}
	if len(m.ColFieldCols) > 0 {
		pm.ColFieldCols = make([]int32, len(m.ColFieldCols))
		for i, c := range m.ColFieldCols {
			pm.ColFieldCols[i] = c.Idx
		}
	} else {
		pm.ColFieldCols = nil
	}
	if len(m.ValueFields) > 0 {
		pm.ValueFields = make([]workbook.PivotValueField, len(m.ValueFields))
		for i, vf := range m.ValueFields {
			pm.ValueFields[i] = workbook.PivotValueField{
				Col:    vf.Col,
				Agg:    vf.Agg,
				Label:  vf.Label,
				ShowAs: vf.ShowAs,
			}
		}
	} else {
		pm.ValueFields = nil
	}
	if len(m.CalcFields) > 0 {
		pm.CalcFields = make([]workbook.PivotCalcField, len(m.CalcFields))
		for i, cf := range m.CalcFields {
			pm.CalcFields[i] = workbook.PivotCalcField{
				Name:    cf.Name,
				Formula: cf.Formula,
			}
		}
	}
	if len(m.SlicerFilters) > 0 {
		pm.SlicerFilters = make(map[int32][]string, len(m.SlicerFilters))
		for _, sf := range m.SlicerFilters {
			vals := make([]string, len(sf.Vals))
			for i, v := range sf.Vals {
				vals[i] = v.V
			}
			pm.SlicerFilters[sf.Col] = vals
		}
	}
}

// aggCaption is the word Excel puts before the field name in a value field ("Sum of Sales").
func aggCaption(agg string) string {
	switch strings.ToUpper(strings.TrimSpace(agg)) {
	case "COUNT":
		return "Count"
	case "AVERAGE", "AVG":
		return "Average"
	case "MIN":
		return "Min"
	case "MAX":
		return "Max"
	default:
		return "Sum"
	}
}

// markInlineNumeric flags numeric-only columns that are not on a row/column/page axis.
func markInlineNumeric(src *resolvedPivotCacheSource, rowCols, colCols []int32, filterCol int32) {
	src.inlineNum = make([]bool, len(src.sharedCols))
	axis := map[int]bool{int(filterCol): true}
	for _, c := range rowCols {
		axis[int(c)] = true
	}
	for _, c := range colCols {
		axis[int(c)] = true
	}
	for c, items := range src.sharedCols {
		if axis[c] || len(items) == 0 {
			continue
		}
		ok := true
		for _, v := range items {
			if v.Kind != value.KindNumber {
				ok = false
				break
			}
		}
		src.inlineNum[c] = ok
	}
}

// cacheSharedIndex returns the position of v in the column's shared items.
func cacheSharedIndex(items []value.Value, v value.Value) int {
	key := cacheValueDedupKey(v)
	for i, it := range items {
		if cacheValueDedupKey(it) == key {
			return i
		}
	}
	return 0
}
