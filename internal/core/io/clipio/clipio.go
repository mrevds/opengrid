// Package clipio converts cell matrices to/from TSV and HTML table formats for desktop clipboard interop.
package clipio

import (
	"html"
	"strings"
)

// EncodeTSV serializes a 2D grid of cell strings into RFC-style tab-separated text
// compatible with LibreOffice Calc, Excel, and Google Sheets.
func EncodeTSV(rows [][]string) string {
	var b strings.Builder
	for r, row := range rows {
		if r > 0 {
			b.WriteByte('\n')
		}
		for c, cell := range row {
			if c > 0 {
				b.WriteByte('\t')
			}
			if strings.ContainsAny(cell, "\t\n\r\"") {
				b.WriteByte('"')
				b.WriteString(strings.ReplaceAll(cell, `"`, `""`))
				b.WriteByte('"')
			} else {
				b.WriteString(cell)
			}
		}
	}
	return b.String()
}

// DecodeTSV parses TSV clipboard text (including quoted multiline cells and CRLF line endings).
func DecodeTSV(raw string) [][]string {
	if raw == "" {
		return nil
	}
	// Strip trailing single newline commonly added by spreadsheets.
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.TrimSuffix(raw, "\n")

	var rows [][]string
	var curRow []string
	var cell strings.Builder
	inQuotes := false

	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if inQuotes {
			if ch == '"' {
				if i+1 < len(raw) && raw[i+1] == '"' {
					cell.WriteByte('"')
					i++
				} else {
					inQuotes = false
				}
			} else {
				cell.WriteByte(ch)
			}
			continue
		}

		switch ch {
		case '"':
			if cell.Len() == 0 {
				inQuotes = true
			} else {
				cell.WriteByte(ch)
			}
		case '\t':
			curRow = append(curRow, cell.String())
			cell.Reset()
		case '\n':
			curRow = append(curRow, cell.String())
			cell.Reset()
			rows = append(rows, curRow)
			curRow = nil
		default:
			cell.WriteByte(ch)
		}
	}

	curRow = append(curRow, cell.String())
	rows = append(rows, curRow)
	return rows
}

// EncodeHTML builds a clean HTML <table> fragment for rich clipboard pasting.
func EncodeHTML(rows [][]string) string {
	var b strings.Builder
	b.WriteString("<table><tbody>")
	for _, row := range rows {
		b.WriteString("<tr>")
		for _, cell := range row {
			b.WriteString("<td>")
			b.WriteString(html.EscapeString(cell))
			b.WriteString("</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table>")
	return b.String()
}
