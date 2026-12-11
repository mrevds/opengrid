package xlsxio

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

// Page Layout settings ↔ .xlsx: <pageSetup>, <pageMargins>, <sheetPr><pageSetUpPr fitToPage>,
// _xlnm.Print_Area / _xlnm.Print_Titles names, <rowBreaks>/<colBreaks> and <printOptions>.
// excelize has no API for printOptions gridLines/headings or for reading page breaks, so those are
// written by patchPrintOptions and read by the worksheet XML scanner.

func exportPageSetup(f *excelize.File, sh *workbook.Sheet) {
	ps := sh.PageSetup
	if !ps.Custom {
		return
	}
	size := workbook.PaperSizes["A4"].Code
	if p, ok := workbook.PaperSizes[ps.Paper]; ok {
		size = p.Code
	}
	orient := "portrait"
	if ps.Landscape {
		orient = "landscape"
	}
	lay := excelize.PageLayoutOptions{Size: &size, Orientation: &orient}
	if ps.FitToPage {
		w, h := ps.FitWidth, ps.FitHeight
		lay.FitToWidth, lay.FitToHeight = &w, &h
	} else if ps.Scale > 0 {
		sc := uint(ps.Scale)
		lay.AdjustTo = &sc
	}
	_ = f.SetPageLayout(sh.Name, &lay)
	fit := ps.FitToPage
	_ = f.SetSheetProps(sh.Name, &excelize.SheetPropsOptions{FitToPage: &fit})
	m := ps.EffectiveMargins()
	_ = f.SetPageMargins(sh.Name, &excelize.PageLayoutMarginsOptions{
		Top: &m.Top, Bottom: &m.Bottom, Left: &m.Left, Right: &m.Right, Header: &m.Header, Footer: &m.Footer,
		Horizontally: &ps.CenterH, Vertically: &ps.CenterV,
	})
	q := coord.QuoteSheetName(sh.Name)
	if ps.PrintArea != nil {
		n := ps.PrintArea.Normalize()
		_ = f.SetDefinedName(&excelize.DefinedName{
			Name:     "_xlnm.Print_Area",
			RefersTo: fmt.Sprintf("%s!$%s$%d:$%s$%d", q, coord.ColToName(n.Start.Col), n.Start.Row+1, coord.ColToName(n.End.Col), n.End.Row+1),
			Scope:    sh.Name,
		})
	}
	var titles []string
	if t := ps.TitleCols; t != nil {
		titles = append(titles, fmt.Sprintf("%s!$%s:$%s", q, coord.ColToName(t[0]), coord.ColToName(t[1])))
	}
	if t := ps.TitleRows; t != nil {
		titles = append(titles, fmt.Sprintf("%s!$%d:$%d", q, t[0]+1, t[1]+1))
	}
	if len(titles) > 0 {
		_ = f.SetDefinedName(&excelize.DefinedName{Name: "_xlnm.Print_Titles", RefersTo: strings.Join(titles, ","), Scope: sh.Name})
	}
	for _, r := range ps.RowBreaks {
		_ = f.InsertPageBreak(sh.Name, fmt.Sprintf("A%d", r+1))
	}
	for _, c := range ps.ColBreaks {
		_ = f.InsertPageBreak(sh.Name, coord.ColToName(c)+"1")
	}
}

// printOptionsPatch lists the worksheets (1-based order) whose <printOptions> need gridLines/headings.
func printOptionsPatch(wb *workbook.Workbook) map[int][2]bool {
	out := map[int][2]bool{}
	for i, sh := range wb.Sheets {
		if ps := sh.PageSetup; ps.Custom && (ps.PrintGridlines || ps.PrintHeadings) {
			out[i+1] = [2]bool{ps.PrintGridlines, ps.PrintHeadings}
		}
	}
	return out
}

var (
	// Matches <printOptions .../> and <printOptions ...></printOptions> (excelize writes the latter).
	rePrintOptions   = regexp.MustCompile(`<printOptions\b([^>]*?)(?:/>|>\s*</printOptions>)`)
	rePrintFlagAttrs = regexp.MustCompile(`\s(gridLines|headings)="[^"]*"`)
)

// patchPrintOptions sets gridLines/headings on a worksheet's <printOptions>, inserting the element
// before <pageMargins> (its schema position) when excelize did not write one.
func patchPrintOptions(xmlBytes []byte, flags [2]bool) []byte {
	attrs := ""
	if flags[0] {
		attrs += ` gridLines="1"`
	}
	if flags[1] {
		attrs += ` headings="1"`
	}
	if attrs == "" {
		return xmlBytes
	}
	if loc := rePrintOptions.FindSubmatchIndex(xmlBytes); loc != nil {
		existing := string(xmlBytes[loc[2]:loc[3]])
		existing = rePrintFlagAttrs.ReplaceAllString(existing, "")
		repl := []byte("<printOptions" + existing + attrs + "/>")
		return append(append(append([]byte{}, xmlBytes[:loc[0]]...), repl...), xmlBytes[loc[1]:]...)
	}
	if i := bytes.Index(xmlBytes, []byte("<pageMargins")); i >= 0 {
		return append(append(append([]byte{}, xmlBytes[:i]...), []byte("<printOptions"+attrs+"/>")...), xmlBytes[i:]...)
	}
	return xmlBytes
}

// importPageSetup reads the print layout of sh from the workbook (meta carries what excelize cannot read).
func importPageSetup(f *excelize.File, sh *workbook.Sheet, meta worksheetXMLMeta) {
	ps := workbook.PageSetup{Paper: "A4"}
	custom := false
	if lay, err := f.GetPageLayout(sh.Name); err == nil {
		if lay.Size != nil {
			for name, p := range workbook.PaperSizes {
				if p.Code == *lay.Size && *lay.Size != 9 {
					ps.Paper, custom = name, true
				}
			}
		}
		if lay.Orientation != nil && *lay.Orientation == "landscape" {
			ps.Landscape, custom = true, true
		}
		if lay.AdjustTo != nil && *lay.AdjustTo != 100 && *lay.AdjustTo >= 10 && *lay.AdjustTo <= 400 {
			ps.Scale, custom = int(*lay.AdjustTo), true
		}
		if lay.FitToWidth != nil {
			ps.FitWidth = *lay.FitToWidth
		}
		if lay.FitToHeight != nil {
			ps.FitHeight = *lay.FitToHeight
		}
	}
	if props, err := f.GetSheetProps(sh.Name); err == nil && props.FitToPage != nil && *props.FitToPage {
		ps.FitToPage, custom = true, true
	} else {
		ps.FitWidth, ps.FitHeight = 0, 0
	}
	if m, err := f.GetPageMargins(sh.Name); err == nil {
		get := func(p *float64, def float64) float64 {
			if p == nil {
				return def
			}
			return *p
		}
		n := workbook.MarginsNormal
		pm := workbook.PageMargins{
			Top: get(m.Top, n.Top), Bottom: get(m.Bottom, n.Bottom), Left: get(m.Left, n.Left),
			Right: get(m.Right, n.Right), Header: get(m.Header, n.Header), Footer: get(m.Footer, n.Footer),
		}
		if pm != n {
			ps.Margins, custom = pm, true
		}
		if m.Horizontally != nil && *m.Horizontally {
			ps.CenterH, custom = true, true
		}
		if m.Vertically != nil && *m.Vertically {
			ps.CenterV, custom = true, true
		}
	}
	for _, dn := range f.GetDefinedName() {
		if !strings.EqualFold(dn.Scope, sh.Name) {
			continue
		}
		switch strings.ToLower(dn.Name) {
		case "_xlnm.print_area":
			// Several areas print on separate pages in Excel; OpenGrid keeps the first.
			first := strings.Split(dn.RefersTo, ",")[0]
			if _, rg, err := splitSheetRef(first); err == nil {
				ps.PrintArea, custom = &rg, true
			}
		case "_xlnm.print_titles":
			for _, part := range strings.Split(dn.RefersTo, ",") {
				if rows, cols, ok := parseTitleSpan(part); ok {
					if rows != nil {
						ps.TitleRows = rows
					}
					if cols != nil {
						ps.TitleCols = cols
					}
					custom = true
				}
			}
		}
	}
	ps.PrintGridlines, ps.PrintHeadings = meta.printGridlines, meta.printHeadings
	ps.RowBreaks, ps.ColBreaks = meta.rowBreaks, meta.colBreaks
	if ps.PrintGridlines || ps.PrintHeadings || len(ps.RowBreaks) > 0 || len(ps.ColBreaks) > 0 {
		custom = true
	}
	if custom {
		ps.Custom = true
		sh.PageSetup = ps
	}
}

// parseTitleSpan parses one print-titles part: 'Sheet'!$1:$2 (rows) or 'Sheet'!$A:$B (columns).
func parseTitleSpan(part string) (rows, cols *[2]int32, ok bool) {
	ref := part
	if i := strings.LastIndex(ref, "!"); i >= 0 {
		ref = ref[i+1:]
	}
	ref = strings.ReplaceAll(strings.TrimSpace(ref), "$", "")
	a, b, found := strings.Cut(ref, ":")
	if !found {
		return nil, nil, false
	}
	if r1, err1 := strconv.Atoi(a); err1 == nil {
		r2, err2 := strconv.Atoi(b)
		if err2 != nil || r1 < 1 || r2 < r1 {
			return nil, nil, false
		}
		return &[2]int32{int32(r1 - 1), int32(r2 - 1)}, nil, true
	}
	c1, err1 := coord.NameToCol(a)
	c2, err2 := coord.NameToCol(b)
	if err1 != nil || err2 != nil || c2 < c1 {
		return nil, nil, false
	}
	return nil, &[2]int32{c1, c2}, true
}
