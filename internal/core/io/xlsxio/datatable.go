package xlsxio

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"regexp"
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

// patchSheetExtras writes what excelize cannot: data tables, scenarios, default font size, and accounting underlines.
func patchSheetExtras(zipBytes []byte, wb *workbook.Workbook) ([]byte, error) {
	patches := dataTableXMLPatches(wb)
	scenarios := scenarioXMLPatches(wb)
	fontSize := defaultFontSizePatch(wb)
	acctU := accountingUnderlineCells(wb)
	hasTheme := wb.Theme.ID != "" || len(wb.Theme.Accents) > 0 || wb.Theme.MinorFont != ""
	if len(patches) == 0 && len(scenarios) == 0 && fontSize == "" && len(acctU) == 0 && !hasTheme {
		return zipBytes, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, fmt.Errorf("xlsxio: read zip for data tables: %w", err)
	}

	// Pre-read styles.xml and worksheets needing accounting-underline style cloning so cross-file xf IDs align.
	var stylesRaw []byte
	sheetRaw := make(map[int][]byte)
	if len(acctU) > 0 {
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
		stylesRaw, sheetRaw = patchAccountingUnderlines(stylesRaw, sheetRaw, acctU)
	}

	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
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
		if idx, ok := worksheetIndexFromPath(f.Name); ok {
			if len(patches[idx]) > 0 {
				raw = patchWorksheetDataTables(raw, patches[idx])
			}
			if el := scenarios[idx]; el != "" {
				raw = insertScenariosXML(raw, el)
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
