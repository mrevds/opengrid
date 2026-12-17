// Package printio renders a worksheet into a clean, styled, print-ready HTML document for PDF export.
package printio

import (
	"fmt"
	"html"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// PrintOptions configures page layout for printing and PDF export.
type PrintOptions struct {
	Landscape       bool `json:"landscape"`
	FitToPageWidth  bool `json:"fitToPageWidth"`
	ShowGridlines   bool `json:"showGridlines"`
	RepeatHeaderRow bool `json:"repeatHeaderRow"`
	PageSubtotals   bool `json:"pageSubtotals,omitempty"` // "Subtotal per page" row at bottom of each page
	PageNumbers     bool `json:"pageNumbers,omitempty"`   // "Page N of M" footer
	// Paper overrides the sheet's paper size (key of workbook.PaperSizes); "" keeps it.
	Paper string `json:"paper,omitempty"`
	// Margins overrides the sheet's margins with a preset: "normal", "narrow" or "wide"; "" keeps them.
	Margins string `json:"margins,omitempty"`
	// FitMode overrides FitToPageWidth: "width" (all columns on one page), "page" (whole sheet on
	// one page) or "none" (actual size); "" uses FitToPageWidth.
	FitMode string `json:"fitMode,omitempty"`
}

// DefaultPrintOptions returns sensible office defaults (landscape, fit-to-width, gridlines on).
func DefaultPrintOptions() PrintOptions {
	return PrintOptions{
		Landscape:       true,
		FitToPageWidth:  true,
		ShowGridlines:   true,
		RepeatHeaderRow: true,
	}
}

// RenderSheetHTML produces a standalone print-ready HTML page using default options.
func RenderSheetHTML(wb *workbook.Workbook, sh *workbook.Sheet) string {
	return RenderSheetHTMLWithOptions(wb, sh, DefaultPrintOptions())
}

// Print geometry: sheet pixels are screen sizes (104px columns, 24px rows); printed cells use
// Excel's proportions (64px columns, 20px rows) so an A4 page holds as many columns as in Excel.
const (
	printColScale = 64.0 / workbook.DefaultColWidth
	printRowScale = 20.0 / workbook.DefaultRowHeight
	headingColPx  = 34.0
	cssPxPerInch  = 96.0
	maxPrintRows  = 5000
	maxPrintCols  = 200
)

// EffectivePageSetup merges the quick print options of the preview dialog into the sheet's page
// setup: orientation, gridlines and "fit to width" from opts win; "repeat header" adds the first used
// row as a print title when the sheet has none.
func EffectivePageSetup(sh *workbook.Sheet, opts PrintOptions) workbook.PageSetup {
	ps := sh.PageSetup.Clone()
	ps.Landscape = opts.Landscape
	ps.PrintGridlines = opts.ShowGridlines
	if _, ok := workbook.PaperSizes[opts.Paper]; ok {
		ps.Paper = opts.Paper
	}
	switch opts.Margins {
	case "normal":
		ps.Margins = workbook.MarginsNormal
	case "narrow":
		ps.Margins = workbook.MarginsNarrow
	case "wide":
		ps.Margins = workbook.MarginsWide
	}
	switch {
	case opts.FitMode == "page":
		ps.FitToPage, ps.FitWidth, ps.FitHeight = true, 1, 1
	case opts.FitMode == "width":
		ps.FitToPage, ps.FitWidth, ps.FitHeight = true, 1, 0
	case opts.FitMode == "none":
		ps.FitToPage, ps.Scale = false, 100
	case !opts.FitToPageWidth:
		ps.FitToPage = false
	case !ps.FitToPage:
		ps.FitToPage, ps.FitWidth, ps.FitHeight = true, 1, 0
	}
	if !opts.RepeatHeaderRow {
		ps.TitleRows = nil
	} else if ps.TitleRows == nil {
		if b, ok := sh.Grid.UsedBounds(); ok && b.End.Row > b.Start.Row && (ps.PrintArea == nil || ps.PrintArea.Normalize().Start.Row == b.Start.Row) {
			ps.TitleRows = &[2]int32{b.Start.Row, b.Start.Row}
		}
	}
	return ps
}

// RenderSheetHTMLWithOptions produces a styled print HTML document honoring the sheet's page setup
// (paper, margins, print area, print titles, scale / fit to pages, manual row breaks, gridlines,
// headings) with opts applied on top.
func RenderSheetHTMLWithOptions(wb *workbook.Workbook, sh *workbook.Sheet, opts PrintOptions) string {
	ps := EffectivePageSetup(sh, opts)
	paper := ps.Paper
	if _, ok := workbook.PaperSizes[paper]; !ok {
		paper = "A4"
	}
	ppr := workbook.PaperSizes[paper]
	pageW, pageH := ppr.Width, ppr.Height
	orient := "portrait"
	if ps.Landscape {
		orient = "landscape"
		pageW, pageH = pageH, pageW
	}
	m := ps.EffectiveMargins()
	borderCSS := "none"
	if ps.PrintGridlines {
		borderCSS = "1px solid #d1d5db"
	}

	// Rows and columns to print.
	var area coord.RangeRef
	hasArea := false
	if ps.PrintArea != nil {
		area, hasArea = ps.PrintArea.Normalize(), true
	} else if b, ok := sh.Grid.UsedBounds(); ok {
		area, hasArea = b, true
	}
	var rows, cols []int32
	inTitles := func(t *[2]int32, i int32) bool { return t != nil && i >= t[0] && i <= t[1] }
	rowHidden := func(r int32) bool { p, has := sh.RowMeta[r]; return has && p.EffectiveHidden() }
	colHidden := func(c int32) bool { p, has := sh.ColMeta[c]; return has && p.Hidden }
	var titleRows, titleCols []int32
	if hasArea {
		if ps.TitleCols != nil {
			for c := ps.TitleCols[0]; c <= ps.TitleCols[1] && len(titleCols) < maxPrintCols; c++ {
				if !colHidden(c) {
					titleCols = append(titleCols, c)
				}
			}
		}
		for c := area.Start.Col; c <= area.End.Col && len(cols)+len(titleCols) < maxPrintCols; c++ {
			if !colHidden(c) && !inTitles(ps.TitleCols, c) {
				cols = append(cols, c)
			}
		}
		if ps.TitleRows != nil {
			for r := ps.TitleRows[0]; r <= ps.TitleRows[1]; r++ {
				if !rowHidden(r) {
					titleRows = append(titleRows, r)
				}
			}
		}
		for r := area.Start.Row; r <= area.End.Row && len(rows) < maxPrintRows; r++ {
			if !rowHidden(r) && !inTitles(ps.TitleRows, r) {
				rows = append(rows, r)
			}
		}
	}

	colPx := func(c int32) float64 {
		w := workbook.DefaultColWidth
		if p, has := sh.ColMeta[c]; has && p.Width > 0 {
			w = p.Width
		}
		return w * printColScale
	}
	rowPx := func(r int32) float64 {
		h := workbook.DefaultRowHeight
		if p, has := sh.RowMeta[r]; has && p.Height > 0 {
			h = p.Height
		}
		return h * printRowScale
	}
	// Manual column breaks split non-title columns into horizontal page chunks, repeating titleCols.
	var colChunks [][]int32
	if hasArea {
		curC := make([]int32, 0, len(cols))
		for _, c := range cols {
			if len(curC) > 0 && slices.Contains(ps.ColBreaks, c) {
				colChunks = append(colChunks, curC)
				curC = make([]int32, 0, len(cols))
			}
			curC = append(curC, c)
		}
		if len(curC) > 0 || len(titleCols) > 0 {
			colChunks = append(colChunks, curC)
		}
	}
	chunkColsFor := func(cc []int32) []int32 {
		return append(append([]int32(nil), titleCols...), cc...)
	}
	tableWidthFor := func(cs []int32) float64 {
		w := 0.0
		if ps.PrintHeadings {
			w += headingColPx
		}
		for _, c := range cs {
			w += colPx(c)
		}
		return w
	}
	maxTableW := 0.0
	for _, cc := range colChunks {
		if w := tableWidthFor(chunkColsFor(cc)); w > maxTableW {
			maxTableW = w
		}
	}

	// Manual row breaks split the body into vertical chunks, each printed as its own page table.
	var chunks [][]int32
	cur := make([]int32, 0, len(rows))
	for _, r := range rows {
		if len(cur) > 0 && slices.Contains(ps.RowBreaks, r) {
			chunks = append(chunks, cur)
			cur = make([]int32, 0, len(rows))
		}
		cur = append(cur, r)
	}
	chunks = append(chunks, cur)

	usableW := (pageW - m.Left - m.Right) * cssPxPerInch
	usableH := (pageH - m.Top - m.Bottom) * cssPxPerInch

	zoom := 1.0
	if ps.FitToPage {
		if ps.FitWidth > 0 && maxTableW > 0 {
			zoom = min(zoom, usableW*float64(ps.FitWidth)/maxTableW)
		}
		if ps.FitHeight > 0 {
			titleH := 0.0
			for _, r := range titleRows {
				titleH += rowPx(r)
			}
			pages := 0.0
			for _, ch := range chunks {
				h := titleH
				for _, r := range ch {
					h += rowPx(r)
				}
				pages += math.Ceil(h * zoom / usableH)
			}
			if pages > float64(ps.FitHeight) {
				total := 0.0
				for _, ch := range chunks {
					total += titleH
					for _, r := range ch {
						total += rowPx(r)
					}
				}
				if total > 0 {
					zoom = min(zoom, usableH*float64(ps.FitHeight)/total*0.93) // slack for page header/footer and subtotal rows
				}
			}
		}
		zoom = max(zoom, 0.1)
	} else if ps.Scale > 0 {
		zoom = float64(ps.Scale) / 100
	}

	now := time.Now()
	footerCode := sh.PageHF.Footer
	if opts.PageNumbers && strings.TrimSpace(footerCode) == "" {
		footerCode = "&RPage &P of &N"
	}
	pageCSSMargins := buildPageMarginBoxes(sh.PageHF.Header, footerCode, sh.Name, wb.FilePath, now)

	// Split columns that do not fit the page width into extra pages across (title columns repeat).
	if hasArea {
		titleW := tableWidthFor(titleCols)
		budgetW := max(60.0, usableW/max(0.1, zoom)-titleW) + 1 // +1: float slack when zoom fits exactly
		var split [][]int32
		for _, cc := range colChunks {
			var part []int32
			accW := 0.0
			for _, c := range cc {
				w := colPx(c)
				if len(part) > 0 && accW+w > budgetW {
					split = append(split, part)
					part, accW = nil, 0
				}
				part = append(part, c)
				accW += w
			}
			if len(part) > 0 || len(cc) == 0 {
				split = append(split, part)
			}
		}
		colChunks = split
	}

	// Paginate row chunks against the page height so the preview shows real pages and every page
	// gets its own page number (and "Subtotal per page" row when requested).
	if hasArea {
		titleH := 0.0
		for _, r := range titleRows {
			titleH += rowPx(r)
		}
		if ps.PrintHeadings {
			titleH += 20
		}
		extraPerPage := 4.0
		if sh.PageHF.Header != "" || footerCode != "" {
			extraPerPage += 28 // header/footer breathing room
		}
		if opts.PageSubtotals {
			extraPerPage += 24.0
		}
		budgetPx := max(80.0, usableH*0.97/max(0.1, zoom)-titleH-extraPerPage)
		var autoChunks [][]int32
		for _, ch := range chunks {
			if len(ch) == 0 {
				autoChunks = append(autoChunks, ch)
				continue
			}
			var pageRows []int32
			accH := 0.0
			for _, r := range ch {
				rh := rowPx(r)
				if len(pageRows) > 0 && accH+rh > budgetPx {
					autoChunks = append(autoChunks, pageRows)
					pageRows = nil
					accH = 0
				}
				pageRows = append(pageRows, r)
				accH += rh
			}
			if len(pageRows) > 0 {
				autoChunks = append(autoChunks, pageRows)
			}
		}
		chunks = autoChunks
	}

	// Build ordered list of printed pages (row chunks down, then column chunks across, matching Excel).
	type pageSlice struct {
		rows []int32
		cols []int32
	}
	var pages []pageSlice
	if hasArea {
		for _, cc := range colChunks {
			cs := chunkColsFor(cc)
			for _, rc := range chunks {
				pages = append(pages, pageSlice{rows: rc, cols: cs})
			}
		}
	}
	if len(pages) == 0 {
		pages = append(pages, pageSlice{}) // an empty sheet still prints one blank page
	}
	totalPages := len(pages)

	// Identify summable numeric columns for "Subtotal per page" (skipping date and "No"/"№" index columns).
	subtotalCols := map[int32]string{}
	if opts.PageSubtotals && hasArea {
		for _, c := range append(append([]int32(nil), titleCols...), cols...) {
			if len(titleRows) > 0 {
				hdr := strings.ToLower(strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: titleRows[0], Col: c}).DisplayString()))
				if hdr == "№" || hdr == "№ п/п" || hdr == "no" || hdr == "no." || hdr == "#" || hdr == "n" || hdr == "id" ||
					strings.Contains(hdr, "tax id") || strings.Contains(hdr, "zip") || strings.Contains(hdr, "code") || strings.Contains(hdr, "phone") || strings.Contains(hdr, "account") || strings.Contains(hdr, "date") ||
					strings.Contains(hdr, "инн") || strings.Contains(hdr, "кпп") || strings.Contains(hdr, "бик") || strings.Contains(hdr, "счет") || strings.Contains(hdr, "счёт") || strings.Contains(hdr, "дата") {
					continue
				}
			}
			numCount := 0
			domFmt := ""
			for _, r := range rows {
				ref := coord.CellRef{Row: r, Col: c}
				rec := sh.Grid.GetRecord(ref)
				v := sh.Grid.RecordToValue(rec)
				if v.Kind == value.KindNumber {
					nf := wb.Styles.Get(rec.StyleID).NumFmt
					if numfmt.IsDateFormat(nf) {
						numCount = 0
						break
					}
					numCount++
					if domFmt == "" && nf != "" && nf != "General" {
						domFmt = nf
					}
				}
			}
			if numCount > 0 {
				if domFmt == "" {
					domFmt = "#,##0.00"
				}
				subtotalCols[c] = domFmt
			}
		}
	}

	var b strings.Builder
	tableMargin := "0"
	if ps.CenterH {
		tableMargin = "0 auto"
	}
	centerVCSS := ""
	if ps.CenterV {
		printableHIn := max(1.0, pageH-m.Top-m.Bottom-0.35)
		centerVCSS = fmt.Sprintf(
			"\n.og-page.og-center-v { min-height: %.2fin; display: flex; flex-direction: column; justify-content: center; }",
			printableHIn,
		)
	}
	fmt.Fprintf(&b, `<!doctype html><html><head><meta charset="utf-8"><title>%s</title><style>
@page { size: %s %s; margin: %.2fin %.2fin %.2fin %.2fin;%s }
body { font-family: "Liberation Sans", "Ubuntu", sans-serif; font-size: 11px; color: #111; margin: 0; }
.og-page table { zoom: %.3f; }
.og-page + .og-page { break-before: page; page-break-before: always; }%s
h2 { font-size: 14px; margin: 0 0 8px 0; }
table { border-collapse: collapse; table-layout: fixed; margin: %s; }
table + table { break-before: page; page-break-before: always; }
th, td { border: %s; padding: 2px 4px; vertical-align: middle; overflow: hidden; white-space: nowrap; box-sizing: border-box; }
th { font-weight: 400; }
th.og-hd { background: #f3f4f6; color: #555; font-size: 9px; text-align: center; border: 1px solid #d1d5db; }
thead { display: table-header-group; }
tr { page-break-inside: avoid; }
.og-hf { display: flex; justify-content: space-between; gap: 12px; font-size: 10px; color: #333; }
.og-hf span { flex: 1; white-space: pre-wrap; }
.og-hf span:nth-child(2) { text-align: center; }
.og-hf span:nth-child(3) { text-align: right; }
.og-hf-top { margin-bottom: 8px; }
.og-hf-bottom { margin-top: 8px; }
.og-acc { display: inline-flex; justify-content: space-between; align-items: baseline; width: 100%%; box-sizing: border-box; }
.og-pad { visibility: hidden; white-space: pre; }
tr.og-page-subtotal td { font-weight: 700; background: #f8fafc; border-top: 1.5px solid #64748b; }
@media print {
  .og-hf-screen { display: none; }
}
@media screen {
  html { background: #d6d3d1; }
  body { padding: 28px 0; }
  .og-page { box-sizing: border-box; position: relative; width: %.2fin; height: %.2fin; padding: %.2fin %.2fin %.2fin %.2fin;
    margin: 0 auto 28px; background: #fff; box-shadow: 0 1px 3px rgba(0,0,0,.12), 0 6px 18px rgba(0,0,0,.14); overflow: hidden; }
  .og-page .og-hf { position: absolute; left: %.2fin; right: %.2fin; margin: 0; }
  .og-page .og-hf-top { top: %.2fin; }
  .og-page .og-hf-bottom { bottom: %.2fin; }
}
</style></head>`,
		html.EscapeString(sh.Name), paperCSS(paper), orient, m.Top, m.Right, m.Bottom, m.Left, pageCSSMargins,
		zoom, centerVCSS, tableMargin, borderCSS,
		pageW, pageH, m.Top, m.Right, m.Bottom, m.Left, m.Left, m.Right, m.Header, m.Footer)
	header := RenderHeaderFooterForPage(sh.PageHF.Header, sh.Name, wb.FilePath, now, 1, totalPages)
	footer := RenderHeaderFooterForPage(footerCode, sh.Name, wb.FilePath, now, 1, totalPages)
	var bodyClass []string
	if header != nil {
		bodyClass = append(bodyClass, "og-has-header")
	}
	if footer != nil {
		bodyClass = append(bodyClass, "og-has-footer")
	}
	fmt.Fprintf(&b, `<body class="%s">`, strings.Join(bodyClass, " "))
	b.WriteString(`<div class="og-print">`)

	writeRow := func(r int32, tag string, pageCols []int32) {
		fmt.Fprintf(&b, `<tr style="height:%.0fpx">`, rowPx(r))
		if ps.PrintHeadings {
			fmt.Fprintf(&b, `<th class="og-hd">%d</th>`, r+1)
		}
		for _, c := range pageCols {
			ref := coord.CellRef{Row: r, Col: c}
			rec := sh.Grid.GetRecord(ref)
			v := sh.Grid.RecordToValue(rec)
			st := wb.Styles.Get(rec.StyleID)
			fc := numfmt.FormatDetailed(v, st.NumFmt)
			var css []string
			if st.Font.Bold {
				css = append(css, "font-weight:700")
			}
			if st.Font.Italic {
				css = append(css, "font-style:italic")
			}
			switch st.Font.EffectiveUnderline() {
			case style.UnderlineSingle:
				css = append(css, "text-decoration:underline")
			case style.UnderlineDouble:
				css = append(css, "text-decoration:underline double")
			case style.UnderlineSingleAccounting:
				css = append(css, "border-bottom:1px solid currentColor")
			case style.UnderlineDoubleAccounting:
				css = append(css, "border-bottom:3px double currentColor")
			}
			if st.Font.Color != "" {
				css = append(css, "color:"+st.Font.Color)
			} else if fc.Color != "" {
				css = append(css, "color:"+fc.Color)
			}
			if st.FillColor != "" {
				css = append(css, "background:"+st.FillColor)
			}
			switch st.Align.Horizontal {
			case style.HAlignLeft:
				css = append(css, "text-align:left")
			case style.HAlignCenter:
				css = append(css, "text-align:center")
			case style.HAlignRight:
				css = append(css, "text-align:right")
			default:
				if v.Kind == 1 {
					css = append(css, "text-align:right")
				} else if tag == "th" {
					css = append(css, "text-align:left")
				}
			}
			innerHTML := formatPrintCellHTML(fc)
			if len(css) > 0 {
				fmt.Fprintf(&b, `<%s style="%s">%s</%s>`, tag, strings.Join(css, ";"), innerHTML, tag)
			} else {
				fmt.Fprintf(&b, `<%s>%s</%s>`, tag, innerHTML, tag)
			}
		}
		b.WriteString("</tr>")
	}

	pageClass := "og-page"
	if ps.CenterV {
		pageClass = "og-page og-center-v"
	}
	for pageIdx, pg := range pages {
		fmt.Fprintf(&b, `<section class="%s">`, pageClass)
		if ph := RenderHeaderFooterForPage(sh.PageHF.Header, sh.Name, wb.FilePath, now, pageIdx+1, totalPages); ph != nil {
			writeHF(&b, "og-hf og-hf-top og-hf-screen", ph)
		}
		if len(pg.rows) == 0 && len(pg.cols) == 0 {
			b.WriteString("</section>")
			continue
		}
		b.WriteString("<table><colgroup>")
		if ps.PrintHeadings {
			fmt.Fprintf(&b, `<col style="width:%.0fpx">`, headingColPx)
		}
		for _, c := range pg.cols {
			fmt.Fprintf(&b, `<col style="width:%.0fpx">`, colPx(c))
		}
		b.WriteString("</colgroup>")
		if ps.PrintHeadings || len(titleRows) > 0 {
			b.WriteString("<thead>")
			if ps.PrintHeadings {
				b.WriteString(`<tr><th class="og-hd"></th>`)
				for _, c := range pg.cols {
					fmt.Fprintf(&b, `<th class="og-hd">%s</th>`, coord.ColToName(c))
				}
				b.WriteString("</tr>")
			}
			for _, r := range titleRows {
				writeRow(r, "th", pg.cols)
			}
			b.WriteString("</thead>")
		}
		b.WriteString("<tbody>")
		for _, r := range pg.rows {
			writeRow(r, "td", pg.cols)
		}
		if opts.PageSubtotals && len(subtotalCols) > 0 && len(pg.rows) > 0 {
			b.WriteString(`<tr class="og-page-subtotal" style="height:22px">`)
			if ps.PrintHeadings {
				b.WriteString(`<th class="og-hd">Σ</th>`)
			}
			labelWritten := false
			for _, c := range pg.cols {
				if nf, isNum := subtotalCols[c]; isNum {
					sum := 0.0
					for _, r := range pg.rows {
						// Avoid double-counting an existing sheet summary/total row on the last page.
						if isSummaryRow(sh, r, pg.cols) {
							continue
						}
						v := sh.ValueAt(coord.CellRef{Row: r, Col: c})
						if v.Kind == value.KindNumber {
							sum += v.Num
						}
					}
					fmt.Fprintf(&b, `<td style="text-align:right">%s</td>`, html.EscapeString(numfmt.Format(value.Number(sum), nf)))
				} else if !labelWritten {
					b.WriteString(`<td style="text-align:left">Subtotal per page</td>`)
					labelWritten = true
				} else {
					b.WriteString(`<td></td>`)
				}
			}
			b.WriteString("</tr>")
		}
		b.WriteString("</tbody></table>")
		if pf := RenderHeaderFooterForPage(footerCode, sh.Name, wb.FilePath, now, pageIdx+1, totalPages); pf != nil {
			writeHF(&b, "og-hf og-hf-bottom og-hf-screen", pf)
		}
		b.WriteString("</section>")
	}
	b.WriteString("</div>")
	b.WriteString("</body></html>")
	return b.String()
}

func paperCSS(paper string) string {
	switch paper {
	case "Letter":
		return "letter"
	case "Legal":
		return "legal"
	}
	return paper
}

func isSummaryRow(sh *workbook.Sheet, r int32, cols []int32) bool {
	for _, c := range cols {
		s := strings.ToLower(strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: r, Col: c}).DisplayString()))
		if strings.HasPrefix(s, "total") || strings.HasPrefix(s, "grand total") || strings.HasPrefix(s, "subtotal") ||
			strings.HasPrefix(s, "итого") || strings.HasPrefix(s, "всего") || strings.HasPrefix(s, "общий итог") {
			return true
		}
	}
	return false
}

func writeHF(b *strings.Builder, class string, sec *[3]string) {
	fmt.Fprintf(b, `<div class="%s"><span>%s</span><span>%s</span><span>%s</span></div>`, class,
		html.EscapeString(sec[0]), html.EscapeString(sec[1]), html.EscapeString(sec[2]))
}

// RenderHeaderFooter expands an Excel header/footer code (&L/&C/&R sections, &D date, &T time,
// &A sheet, &F file, &Z folder, && ampersand) into left/center/right text. Font codes are dropped.
// Page numbers (&P, &N, &P+1) are rendered empty when pageNum <= 0; use RenderHeaderFooterForPage
// when concrete page numbers are known. Returns nil when the code is empty.
func RenderHeaderFooter(code, sheetName, filePath string, now time.Time) *[3]string {
	return RenderHeaderFooterForPage(code, sheetName, filePath, now, 0, 0)
}

// RenderHeaderFooterForPage expands Excel header/footer codes including &P (current page, with
// optional +N/-N offset) and &N (total pages) when pageNum > 0.
func RenderHeaderFooterForPage(code, sheetName, filePath string, now time.Time, pageNum, totalPages int) *[3]string {
	if strings.TrimSpace(code) == "" {
		return nil
	}
	var out [3]string
	sec := 1 // text before any &L/&C/&R goes to the centre, as in Excel
	rs := []rune(code)
	for i := 0; i < len(rs); i++ {
		if rs[i] != '&' || i+1 >= len(rs) {
			out[sec] += string(rs[i])
			continue
		}
		i++
		switch c := rs[i]; c {
		case '&':
			out[sec] += "&"
		case 'L', 'l':
			sec = 0
		case 'C', 'c':
			sec = 1
		case 'R', 'r':
			sec = 2
		case 'D', 'd':
			out[sec] += now.Format("02.01.2006")
		case 'T', 't':
			out[sec] += now.Format("15:04")
		case 'A', 'a':
			out[sec] += sheetName
		case 'F', 'f':
			if filePath != "" {
				out[sec] += filepath.Base(filePath)
			}
		case 'Z', 'z':
			if filePath != "" {
				out[sec] += filepath.Dir(filePath) + string(filepath.Separator)
			}
		case 'P', 'p':
			offset := 0
			if i+1 < len(rs) && (rs[i+1] == '+' || rs[i+1] == '-') {
				sign := 1
				if rs[i+1] == '-' {
					sign = -1
				}
				j := i + 2
				start := j
				for j < len(rs) && unicode.IsDigit(rs[j]) {
					j++
				}
				if j > start {
					if n, err := strconv.Atoi(string(rs[start:j])); err == nil {
						offset = sign * n
					}
					i = j - 1
				}
			}
			if pageNum > 0 {
				out[sec] += strconv.Itoa(max(1, pageNum+offset))
			}
		case 'N', 'n':
			if totalPages > 0 {
				out[sec] += strconv.Itoa(totalPages)
			}
		case '"': // &"Font,Style"
			for i+1 < len(rs) && rs[i+1] != '"' {
				i++
			}
			i++
		case 'K', 'k': // &KRRGGBB colour
			i = min(len(rs)-1, i+6)
		default:
			// &B &I &U &S &X &Y &E &G and &NN font sizes carry no text.
			for unicode.IsDigit(c) && i+1 < len(rs) && unicode.IsDigit(rs[i+1]) {
				i++
			}
		}
	}
	return &out
}

// buildPageMarginBoxes emits CSS Paged Media margin boxes (@top-left..@bottom-right) using
// counter(page) and counter(pages) so printed PDFs display accurate running page numbers.
func buildPageMarginBoxes(headerCode, footerCode, sheetName, filePath string, now time.Time) string {
	var out strings.Builder
	emit := func(pos [3]string, code string) {
		if strings.TrimSpace(code) == "" {
			return
		}
		exprs := headerFooterCSSContent(code, sheetName, filePath, now)
		for i, expr := range exprs {
			if expr == "" {
				continue
			}
			fmt.Fprintf(&out, " @%s { content: %s; font-size: 9pt; color: #333; }", pos[i], expr)
		}
	}
	emit([3]string{"top-left", "top-center", "top-right"}, headerCode)
	emit([3]string{"bottom-left", "bottom-center", "bottom-right"}, footerCode)
	return out.String()
}

func headerFooterCSSContent(code, sheetName, filePath string, now time.Time) [3]string {
	var parts [3][]string
	flushLit := func(sec int, lit *strings.Builder) {
		if lit.Len() == 0 {
			return
		}
		s := strings.ReplaceAll(lit.String(), `\`, `\\`)
		s = strings.ReplaceAll(s, `"`, `\"`)
		s = strings.ReplaceAll(s, "\n", `\A `)
		parts[sec] = append(parts[sec], `"`+s+`"`)
		lit.Reset()
	}
	sec := 1
	var lit strings.Builder
	rs := []rune(code)
	for i := 0; i < len(rs); i++ {
		if rs[i] != '&' || i+1 >= len(rs) {
			lit.WriteRune(rs[i])
			continue
		}
		i++
		switch c := rs[i]; c {
		case '&':
			lit.WriteByte('&')
		case 'L', 'l':
			flushLit(sec, &lit)
			sec = 0
		case 'C', 'c':
			flushLit(sec, &lit)
			sec = 1
		case 'R', 'r':
			flushLit(sec, &lit)
			sec = 2
		case 'D', 'd':
			lit.WriteString(now.Format("02.01.2006"))
		case 'T', 't':
			lit.WriteString(now.Format("15:04"))
		case 'A', 'a':
			lit.WriteString(sheetName)
		case 'F', 'f':
			if filePath != "" {
				lit.WriteString(filepath.Base(filePath))
			}
		case 'Z', 'z':
			if filePath != "" {
				lit.WriteString(filepath.Dir(filePath) + string(filepath.Separator))
			}
		case 'P', 'p':
			flushLit(sec, &lit)
			for i+1 < len(rs) && (rs[i+1] == '+' || rs[i+1] == '-' || unicode.IsDigit(rs[i+1])) {
				i++
			}
			parts[sec] = append(parts[sec], "counter(page)")
		case 'N', 'n':
			flushLit(sec, &lit)
			parts[sec] = append(parts[sec], "counter(pages)")
		case '"':
			for i+1 < len(rs) && rs[i+1] != '"' {
				i++
			}
			i++
		case 'K', 'k':
			i = min(len(rs)-1, i+6)
		default:
			for unicode.IsDigit(c) && i+1 < len(rs) && unicode.IsDigit(rs[i+1]) {
				i++
			}
		}
	}
	flushLit(sec, &lit)
	var res [3]string
	for i := range parts {
		res[i] = strings.Join(parts[i], " ")
	}
	return res
}

func formatPrintCellHTML(fc numfmt.FormattedCell) string {
	if !fc.HasSplit && fc.PadLeft == "" && fc.PadRight == "" {
		return html.EscapeString(fc.Text)
	}
	var sb strings.Builder
	if fc.HasSplit {
		sb.WriteString(`<span class="og-acc"><span>`)
		if fc.PadLeft != "" {
			fmt.Fprintf(&sb, `<span class="og-pad">%s</span>`, html.EscapeString(fc.PadLeft))
		}
		sb.WriteString(html.EscapeString(fc.Left))
		sb.WriteString(`</span><span>`)
		sb.WriteString(html.EscapeString(fc.Right))
		if fc.PadRight != "" {
			fmt.Fprintf(&sb, `<span class="og-pad">%s</span>`, html.EscapeString(fc.PadRight))
		}
		sb.WriteString(`</span></span>`)
		return sb.String()
	}
	if fc.PadLeft != "" {
		fmt.Fprintf(&sb, `<span class="og-pad">%s</span>`, html.EscapeString(fc.PadLeft))
	}
	sb.WriteString(html.EscapeString(fc.Text))
	if fc.PadRight != "" {
		fmt.Fprintf(&sb, `<span class="og-pad">%s</span>`, html.EscapeString(fc.PadRight))
	}
	return sb.String()
}
