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
