// Package printio renders a worksheet into a clean, styled, print-ready HTML document for PDF export.
package printio

import (
	"fmt"
	"html"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/style"
	"opengrid/internal/core/workbook"
)

// PrintOptions configures page layout for printing and PDF export.
type PrintOptions struct {
	Landscape       bool `json:"landscape"`
	FitToPageWidth  bool `json:"fitToPageWidth"`
	ShowGridlines   bool `json:"showGridlines"`
	RepeatHeaderRow bool `json:"repeatHeaderRow"`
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

// RenderSheetHTMLWithOptions produces a styled print HTML document honoring opts.
func RenderSheetHTMLWithOptions(wb *workbook.Workbook, sh *workbook.Sheet, opts PrintOptions) string {
	orient := "portrait"
	if opts.Landscape {
		orient = "landscape"
	}
	borderCSS := "none"
	if opts.ShowGridlines {
		borderCSS = "1px solid #d1d5db"
	}
	tableWidth := "auto"
	if opts.FitToPageWidth {
		tableWidth = "100%"
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<!doctype html><html><head><meta charset="utf-8"><title>%s</title><style>
@page { size: %s; margin: 12mm; }
body { font-family: "Liberation Sans", "Ubuntu", sans-serif; font-size: 11px; color: #111; margin: 0; }
h2 { font-size: 14px; margin: 0 0 8px 0; }
table { border-collapse: collapse; width: %s; table-layout: auto; }
th, td { border: %s; padding: 3px 6px; vertical-align: middle; }
thead { display: table-header-group; }
tr { page-break-inside: avoid; }
.og-hf { display: flex; justify-content: space-between; gap: 12px; font-size: 10px; color: #333; }
.og-hf span { flex: 1; white-space: pre-wrap; }
.og-hf span:nth-child(2) { text-align: center; }
.og-hf span:nth-child(3) { text-align: right; }
.og-hf-top { margin-bottom: 8px; }
.og-hf-bottom { margin-top: 8px; }
@media print {
  .og-hf-top { position: fixed; top: 0; left: 0; right: 0; }
  .og-hf-bottom { position: fixed; bottom: 0; left: 0; right: 0; }
  body.og-has-header { padding-top: 22px; }
  body.og-has-footer { padding-bottom: 22px; }
}
</style></head>`,
		html.EscapeString(sh.Name), orient, tableWidth, borderCSS)
	now := time.Now()
	header := RenderHeaderFooter(sh.PageHF.Header, sh.Name, wb.FilePath, now)
	footer := RenderHeaderFooter(sh.PageHF.Footer, sh.Name, wb.FilePath, now)
	var bodyClass []string
	if header != nil {
		bodyClass = append(bodyClass, "og-has-header")
	}
	if footer != nil {
		bodyClass = append(bodyClass, "og-has-footer")
	}
	fmt.Fprintf(&b, `<body class="%s">`, strings.Join(bodyClass, " "))
	if header != nil {
		writeHF(&b, "og-hf og-hf-top", header)
	} else {
		fmt.Fprintf(&b, `<h2>%s</h2>`, html.EscapeString(sh.Name))
	}
	b.WriteString("<table>")

	bounds, ok := sh.Grid.UsedBounds()
	if ok {
		maxR := min(bounds.End.Row, bounds.Start.Row+5000)
		maxC := min(bounds.End.Col, bounds.Start.Col+200)

		writeRow := func(r int32, tag string) {
			b.WriteString("<tr>")
			for c := bounds.Start.Col; c <= maxC; c++ {
				if props, has := sh.ColMeta[c]; has && props.Hidden {
					continue
				}
				ref := coord.CellRef{Row: r, Col: c}
				rec := sh.Grid.GetRecord(ref)
				v := sh.Grid.RecordToValue(rec)
				st := wb.Styles.Get(rec.StyleID)
				text := numfmt.Format(v, st.NumFmt)

				var css []string
				if st.Font.Bold {
					css = append(css, "font-weight:700")
				}
				if st.Font.Italic {
					css = append(css, "font-style:italic")
				}
				if st.Font.Color != "" {
					css = append(css, "color:"+st.Font.Color)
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
					}
				}
				if len(css) > 0 {
					fmt.Fprintf(&b, `<%s style="%s">%s</%s>`, tag, strings.Join(css, ";"), html.EscapeString(text), tag)
				} else {
					fmt.Fprintf(&b, `<%s>%s</%s>`, tag, html.EscapeString(text), tag)
				}
			}
			b.WriteString("</tr>")
		}

		bodyStart := bounds.Start.Row
		if opts.RepeatHeaderRow && bounds.End.Row > bounds.Start.Row {
			b.WriteString("<thead>")
			writeRow(bounds.Start.Row, "th")
			b.WriteString("</thead>")
			bodyStart++
		}
		b.WriteString("<tbody>")
		for r := bodyStart; r <= maxR; r++ {
			if props, has := sh.RowMeta[r]; has && props.EffectiveHidden() {
				continue
			}
			writeRow(r, "td")
		}
		b.WriteString("</tbody>")
	}
	b.WriteString("</table>")
	if footer != nil {
		writeHF(&b, "og-hf og-hf-bottom", footer)
	}
	b.WriteString("</body></html>")
	return b.String()
}

func writeHF(b *strings.Builder, class string, sec *[3]string) {
	fmt.Fprintf(b, `<div class="%s"><span>%s</span><span>%s</span><span>%s</span></div>`, class,
		html.EscapeString(sec[0]), html.EscapeString(sec[1]), html.EscapeString(sec[2]))
}

// RenderHeaderFooter expands an Excel header/footer code (&L/&C/&R sections, &D date, &T time,
// &A sheet, &F file, &Z folder, && ampersand) into left/center/right text. Font codes are dropped.
// Page numbers (&P, &N, &P+1) need the page layout, which the browser owns, so they render empty.
// It returns nil when the code is empty.
func RenderHeaderFooter(code, sheetName, filePath string, now time.Time) *[3]string {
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
		case 'P', 'p', 'N', 'n':
			for i+1 < len(rs) && (rs[i+1] == '+' || rs[i+1] == '-' || unicode.IsDigit(rs[i+1])) {
				i++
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
