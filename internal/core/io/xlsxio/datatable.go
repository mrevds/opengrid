package xlsxio

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

// What-If data tables are stored by Excel on the first result cell:
//
//	<c r="B5"><f t="dataTable" ref="B5:C7" dt2D="0" dtr="0" r1="A1"/><v>2</v></c>
//
// ref is the result range; dt2D="1" marks a two-variable table with r1 = row input and r2 = column
// input; for one variable, dtr="1" means the input is a row input (values along the first row) and
// r1 is the input cell. excelize neither reads nor writes these, so both directions work on raw XML.

// xmlDataTable is a dataTable formula found while scanning worksheet XML.
type xmlDataTable struct {
	ref      string
	dt2D     bool
	dtr      bool
	r1, r2   string
	cellAddr string
}

func parseXMLDataTable(cellAddr string, attrs map[string]string) xmlDataTable {
	on := func(v string) bool { return v == "1" || v == "true" }
	return xmlDataTable{
		ref:      attrs["ref"],
		dt2D:     on(attrs["dt2D"]),
		dtr:      on(attrs["dtr"]),
		r1:       attrs["r1"],
		r2:       attrs["r2"],
		cellAddr: cellAddr,
	}
}

// importDataTables turns scanned dataTable formulas into sheet data tables. Result cells keep the
// cached values Excel saved; OpenGrid recomputes them after the next change.
func importDataTables(sh *workbook.Sheet, meta worksheetXMLMeta) {
	for _, x := range meta.dataTables {
		ref := x.ref
		if ref == "" {
			ref = x.cellAddr
		}
		body, err := coord.ParseRangeA1(strings.ReplaceAll(ref, "$", ""))
		if err != nil || body.Start.Row == 0 || body.Start.Col == 0 {
			continue
		}
		cell := func(s string) *coord.CellRef {
			if s == "" {
				return nil
			}
			c, err := coord.ParseA1(strings.ReplaceAll(s, "$", ""))
			if err != nil {
				return nil
			}
			return &c
		}
		dt := workbook.DataTable{Ref: coord.RangeRef{
			Start: coord.CellRef{Row: body.Start.Row - 1, Col: body.Start.Col - 1},
			End:   body.End,
		}}
		switch {
		case x.dt2D:
			dt.RowInput, dt.ColInput = cell(x.r1), cell(x.r2)
		case x.dtr:
			dt.RowInput = cell(x.r1)
		default:
			dt.ColInput = cell(x.r1)
		}
		if dt.RowInput == nil && dt.ColInput == nil {
			continue
		}
		// Result cells are values, never formulas of their own.
		for r := body.Start.Row; r <= body.End.Row; r++ {
			for c := body.Start.Col; c <= body.End.Col; c++ {
				ref := coord.CellRef{Row: r, Col: c}
				if rec := sh.Grid.GetRecord(ref); rec.FormulaID != 0 {
					rec.FormulaID = 0
					sh.Grid.SetRecord(ref, rec)
				}
			}
		}
		sh.DataTables = append(sh.DataTables, dt)
	}
}

// dataTableXMLPatches returns, per 1-based sheet index, first-result-cell address -> <f> element.
func dataTableXMLPatches(wb *workbook.Workbook) map[int]map[string]string {
	out := map[int]map[string]string{}
	for i, sh := range wb.Sheets {
		for _, dt := range sh.DataTables {
			body := dt.Body().Normalize()
			var attrs string
			switch {
			case dt.RowInput != nil && dt.ColInput != nil:
				attrs = fmt.Sprintf(` dt2D="1" dtr="1" r1="%s" r2="%s"`, dt.RowInput, dt.ColInput)
			case dt.RowInput != nil:
				attrs = fmt.Sprintf(` dt2D="0" dtr="1" r1="%s"`, dt.RowInput)
			case dt.ColInput != nil:
				attrs = fmt.Sprintf(` dt2D="0" dtr="0" r1="%s"`, dt.ColInput)
			default:
				continue
			}
			if out[i+1] == nil {
				out[i+1] = map[string]string{}
			}
			rg := body.Start.String() + ":" + body.End.String()
			out[i+1][body.Start.String()] = `<f t="dataTable" ref="` + rg + `"` + attrs + `/>`
		}
	}
	return out
}

var reCellAny = regexp.MustCompile(`<c\b[^>]*?(?:/>|>[\s\S]*?</c>)`)

// patchSheetExtras writes what excelize cannot: data tables, scenarios, default font size, accounting underlines, and full CF rules.
func patchSheetExtras(zipBytes []byte, wb *workbook.Workbook) ([]byte, error) {
	patches := dataTableXMLPatches(wb)
	scenarios := scenarioXMLPatches(wb)
	fontSize := defaultFontSizePatch(wb)
	acctU := accountingUnderlineCells(wb)
	hasCF := hasAnyCFRules(wb)
	hasTC := hasAnyThreads(wb)
	hasCS := hasCustomCellStyles(wb)
	hasFillTheme := hasThemedFills(wb)
	hasBorderTheme := hasThemedBorders(wb)
	hasPivots := hasAnyPivots(wb)
	hasQueries := hasPowerQueries(wb)
	hasDash := hasDashboards(wb)
	hasDBConns := hasDBConnections(wb)
	hasRich := hasRichObjects(wb)
	hasTheme := wb.Theme.ID != "" || len(wb.Theme.Accents) > 0 || wb.Theme.MinorFont != ""
	if len(patches) == 0 && len(scenarios) == 0 && fontSize == "" && len(acctU) == 0 && !hasTheme && !hasCF && !hasTC && !hasCS && !hasFillTheme && !hasBorderTheme && !hasPivots && !hasQueries && !hasDash && !hasDBConns && !hasRich {
		return zipBytes, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, fmt.Errorf("xlsxio: read zip for data tables: %w", err)
	}

	// Pre-read styles.xml and worksheets needing accounting-underline style cloning, <dxfs>, or <cellStyles>.
	var stylesRaw []byte
	sheetRaw := make(map[int][]byte)
	if len(acctU) > 0 || hasCF || hasCS || hasFillTheme || hasBorderTheme {
		for _, f := range zr.File {
			if f.Name == "xl/styles.xml" {
				if rc, e := f.Open(); e == nil {
					stylesRaw, _ = io.ReadAll(rc)
					_ = rc.Close()
				}
			} else if idx, ok := worksheetIndexFromPath(f.Name); ok && len(acctU[idx]) > 0 {
				if rc, e := f.Open(); e == nil {
					sheetRaw[idx], _ = io.ReadAll(rc)
					_ = rc.Close()
				}
			}
		}
		if len(acctU) > 0 {
			stylesRaw, sheetRaw = patchAccountingUnderlines(stylesRaw, sheetRaw, acctU)
		}
	}
	if hasCS {
		stylesRaw = patchCustomCellStylesXML(stylesRaw, wb)
	}
	var cfPatches map[int]string
	if hasCF {
		stylesRaw, cfPatches = buildConditionalFormattingPatches(stylesRaw, wb)
	}
	if hasFillTheme {
		stylesRaw = patchThemedFillsXML(stylesRaw, wb)
	}
	if hasBorderTheme {
		stylesRaw = patchThemedBordersXML(stylesRaw, wb)
	}
	tcPatch := buildThreadedCommentsPatch(wb)
	ptPatch := buildPivotPackagePatch(wb)
	qPatch := buildQueriesPackagePatch(wb)
	dashXML, hasDashXML := buildDashboardCustomXML(wb)
	dbXML, hasDBXML := buildDBConnsCustomXML(wb)
	roPatch := buildRichObjectsPatch(wb)

	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	seenFiles := make(map[string]bool, len(zr.File))
	for _, f := range zr.File {
		seenFiles[f.Name] = true
		var raw []byte
		if f.Name == "xl/styles.xml" && len(stylesRaw) > 0 {
			raw = stylesRaw
		} else if idx, ok := worksheetIndexFromPath(f.Name); ok && sheetRaw[idx] != nil {
			raw = sheetRaw[idx]
		} else {
			rc, err := f.Open()
			if err != nil {
				_ = zw.Close()
				return nil, err
			}
			raw, err = io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				_ = zw.Close()
				return nil, err
			}
		}
		if f.Name == "xl/styles.xml" && fontSize != "" {
			raw = patchDefaultFontSize(raw, fontSize)
		}
		if f.Name == "xl/theme/theme1.xml" && hasTheme {
			raw = patchThemeXML(raw, wb.Theme)
		}
		if f.Name == "[Content_Types].xml" {
			if tcPatch.contentTypeOvds != "" {
				raw = injectXMLBeforeClosing(raw, "</Types>", tcPatch.contentTypeOvds)
			}
			if ptPatch.contentTypeOvds != "" {
				raw = injectXMLBeforeClosing(raw, "</Types>", ptPatch.contentTypeOvds)
			}
			if qPatch.contentTypeOvds != "" {
				raw = injectXMLBeforeClosing(raw, "</Types>", qPatch.contentTypeOvds)
			}
			if hasDashXML {
				raw = injectXMLBeforeClosing(raw, "</Types>", `<Override PartName="/customXml/opengrid_dashboard.xml" ContentType="application/xml"/>`)
			}
			if hasDBXML {
				raw = injectXMLBeforeClosing(raw, "</Types>", `<Override PartName="/customXml/opengrid_dbconns.xml" ContentType="application/xml"/>`)
			}
			if roPatch.contentTypeOvds != "" {
				raw = injectXMLBeforeClosing(raw, "</Types>", roPatch.contentTypeOvds)
			}
		}
		if f.Name == "xl/_rels/workbook.xml.rels" {
			if tcPatch.workbookRelEntry != "" {
				raw = injectXMLBeforeClosing(raw, "</Relationships>", tcPatch.workbookRelEntry)
			}
			if ptPatch.workbookRelEntry != "" {
				raw = injectXMLBeforeClosing(raw, "</Relationships>", ptPatch.workbookRelEntry)
			}
			if qPatch.workbookRelEntry != "" {
				raw = injectXMLBeforeClosing(raw, "</Relationships>", qPatch.workbookRelEntry)
			}
			if hasDashXML {
				raw = injectXMLBeforeClosing(raw, "</Relationships>", `<Relationship Id="rIdOgDash" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/customXml" Target="../customXml/opengrid_dashboard.xml"/>`)
			}
			if hasDBXML {
				raw = injectXMLBeforeClosing(raw, "</Relationships>", `<Relationship Id="rIdOgDBConns" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/customXml" Target="../customXml/opengrid_dbconns.xml"/>`)
			}
			if roPatch.workbookRelEntry != "" {
				raw = injectXMLBeforeClosing(raw, "</Relationships>", roPatch.workbookRelEntry)
			}
		}
		if f.Name == "xl/workbook.xml" && ptPatch.workbookPivotCaches != "" {
			raw = injectXMLBeforeClosing(raw, "</workbook>", ptPatch.workbookPivotCaches)
		}
		if relEntry, ok := tcPatch.sheetRelsEntries[f.Name]; ok && relEntry != "" {
			raw = injectXMLBeforeClosing(raw, "</Relationships>", relEntry)
		}
		if relEntry, ok := ptPatch.sheetRelsEntries[f.Name]; ok && relEntry != "" {
			raw = injectXMLBeforeClosing(raw, "</Relationships>", relEntry)
		}
		if relEntry, ok := roPatch.sheetRelsEntries[f.Name]; ok && relEntry != "" {
			raw = injectXMLBeforeClosing(raw, "</Relationships>", relEntry)
		}
		if idx, ok := worksheetIndexFromPath(f.Name); ok {
			if len(patches[idx]) > 0 {
				raw = patchWorksheetDataTables(raw, patches[idx])
			}
			if el := scenarios[idx]; el != "" {
				raw = insertScenariosXML(raw, el)
			}
			if cfXML := cfPatches[idx]; cfXML != "" {
				raw = insertConditionalFormattingXML(raw, cfXML)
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
	newFiles := make(map[string][]byte)
	sheetRelsMerged := make(map[string]string)
	for relsPath, relEntry := range tcPatch.sheetRelsEntries {
		if !seenFiles[relsPath] {
			sheetRelsMerged[relsPath] += relEntry
		}
	}
	for relsPath, relEntry := range ptPatch.sheetRelsEntries {
		if !seenFiles[relsPath] {
			sheetRelsMerged[relsPath] += relEntry
		}
	}
	for relsPath, relEntry := range roPatch.sheetRelsEntries {
		if !seenFiles[relsPath] {
			sheetRelsMerged[relsPath] += relEntry
		}
	}
	for relsPath, relEntry := range sheetRelsMerged {
		newFiles[relsPath] = newRelsDocument(relEntry)
	}
	for extraPath, data := range tcPatch.extraFiles {
		if !seenFiles[extraPath] {
			newFiles[extraPath] = data
		}
	}
	for extraPath, data := range ptPatch.extraFiles {
		if !seenFiles[extraPath] {
			newFiles[extraPath] = data
		}
	}
	for extraPath, data := range qPatch.extraFiles {
		if !seenFiles[extraPath] {
			newFiles[extraPath] = data
		}
	}
	for extraPath, data := range roPatch.extraFiles {
		if !seenFiles[extraPath] {
			newFiles[extraPath] = data
		}
	}
	if hasDashXML && !seenFiles["customXml/opengrid_dashboard.xml"] {
		newFiles["customXml/opengrid_dashboard.xml"] = dashXML
	}
	if hasDBXML && !seenFiles[dbConnsXMLPath] {
		newFiles[dbConnsXMLPath] = dbXML
	}
	if len(newFiles) > 0 {
		keys := make([]string, 0, len(newFiles))
		for k := range newFiles {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			w, err := zw.Create(k)
			if err != nil {
				_ = zw.Close()
				return nil, err
			}
			if _, err := w.Write(newFiles[k]); err != nil {
				_ = zw.Close()
				return nil, err
			}
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func patchWorksheetDataTables(xmlBytes []byte, cells map[string]string) []byte {
	return reCellAny.ReplaceAllFunc(xmlBytes, func(match []byte) []byte {
		rm := reAttrR.FindSubmatch(match)
		if len(rm) != 2 {
			return match
		}
		fEl, ok := cells[string(rm[1])]
		if !ok || bytes.Contains(match, []byte("<f")) {
			return match
		}
		if bytes.HasSuffix(match, []byte("/>")) {
			head := bytes.TrimSuffix(match, []byte("/>"))
			return []byte(string(head) + ">" + fEl + "</c>")
		}
		i := bytes.IndexByte(match, '>')
		return []byte(string(match[:i+1]) + fEl + string(match[i+1:]))
	})
}
