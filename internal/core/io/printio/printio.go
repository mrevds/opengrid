// Package printio renders a worksheet into a clean, styled, print-ready HTML document for PDF export.
package printio

import (
	"fmt"
	"html"
	"strings"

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
</style></head><body><h2>%s</h2><table>`,
		html.EscapeString(sh.Name), orient, tableWidth, borderCSS, html.EscapeString(sh.Name))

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
	b.WriteString("</table></body></html>")
	return b.String()
}
