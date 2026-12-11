package clipio

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"opengrid/internal/core/style"
)

// HTMLCell is one cell of a pasted HTML table (Excel, Google Sheets, LibreOffice, web pages).
type HTMLCell struct {
	// Raw is what to type into the cell: x:num / data-sheets-value number when present, else the text.
	Raw     string
	Style   style.Style
	ColSpan int
	RowSpan int
}

// HTMLTable is the first table of a clipboard HTML fragment laid out on a grid.
type HTMLTable struct {
	// Cells[r][c] is nil for positions covered by a merge.
	Cells [][]*HTMLCell
	// Merges are (row, col, rowSpan, colSpan) of merged areas.
	Merges [][4]int
}

// maxHTMLCells protects against giant web tables pasted by accident.
const maxHTMLCells = 200_000

// ParseHTMLTable reads the first <table> in s. ok is false when there is no table.
func ParseHTMLTable(s string) (HTMLTable, bool, error) {
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return HTMLTable{}, false, err
	}
	classes := map[string]map[string]string{}
	var table *html.Node
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.DataAtom == atom.Style {
			parseStyleSheet(textOf(n), classes)
		}
		if table == nil && n.Type == html.ElementNode && n.DataAtom == atom.Table {
			table = n
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if table == nil {
		return HTMLTable{}, false, nil
	}

	var out HTMLTable
	occupied := map[[2]int]bool{}
	row := 0
	total := 0
	var rowsOf func(n *html.Node)
	rowsOf = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			switch c.DataAtom {
			case atom.Thead, atom.Tbody, atom.Tfoot:
				rowsOf(c)
			case atom.Tr:
				rowStyle := cssOf(c, classes)
				col := 0
				for td := c.FirstChild; td != nil; td = td.NextSibling {
					if td.Type != html.ElementNode || (td.DataAtom != atom.Td && td.DataAtom != atom.Th) {
						continue
					}
					for occupied[[2]int{row, col}] {
						col++
					}
					total++
					if total > maxHTMLCells {
						return
					}
					cell := readCell(td, classes, rowStyle)
					for dr := 0; dr < cell.RowSpan; dr++ {
						for dc := 0; dc < cell.ColSpan; dc++ {
							occupied[[2]int{row + dr, col + dc}] = true
						}
					}
					put(&out, row, col, cell)
					if cell.RowSpan > 1 || cell.ColSpan > 1 {
						out.Merges = append(out.Merges, [4]int{row, col, cell.RowSpan, cell.ColSpan})
					}
					col += cell.ColSpan
				}
				row++
			}
		}
	}
	rowsOf(table)
	if total > maxHTMLCells {
		return HTMLTable{}, true, fmt.Errorf("слишком большая таблица для вставки (больше %d ячеек)", maxHTMLCells)
	}
	return out, true, nil
}

func put(t *HTMLTable, r, c int, cell *HTMLCell) {
	for len(t.Cells) <= r {
		t.Cells = append(t.Cells, nil)
	}
	for len(t.Cells[r]) <= c {
		t.Cells[r] = append(t.Cells[r], nil)
	}
	t.Cells[r][c] = cell
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func textOf(n *html.Node) string {
	var b strings.Builder
	var f func(*html.Node)
	f = func(n *html.Node) {
		switch {
		case n.Type == html.TextNode:
			b.WriteString(n.Data)
		case n.Type == html.ElementNode && n.DataAtom == atom.Br:
			b.WriteString("\n")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			f(c)
		}
		if n.Type == html.ElementNode && (n.DataAtom == atom.P || n.DataAtom == atom.Div) && n.NextSibling != nil {
			b.WriteString("\n")
		}
	}
	f(n)
	return b.String()
}

var spaceRun = regexp.MustCompile(`[ \t\r]+`)

func readCell(td *html.Node, classes map[string]map[string]string, inherited map[string]string) *HTMLCell {
	css := map[string]string{}
	for k, v := range inherited {
		css[k] = v
	}
	for k, v := range cssOf(td, classes) {
		css[k] = v
	}
	// Inline formatting tags inside the cell (Google Sheets, web pages).
	var tags func(*html.Node)
	tags = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			switch c.DataAtom {
			case atom.B, atom.Strong:
				css["font-weight"] = "bold"
			case atom.I, atom.Em:
				css["font-style"] = "italic"
			case atom.U:
				css["text-decoration"] = "underline"
			case atom.S, atom.Strike, atom.Del:
				css["text-decoration"] = "line-through"
			case atom.Span, atom.Font, atom.P, atom.Div:
				for k, v := range cssOf(c, classes) {
					css[k] = v
				}
				if col := attr(c, "color"); col != "" {
					css["color"] = col
				}
			}
			tags(c)
		}
	}
	tags(td)

	cell := &HTMLCell{ColSpan: 1, RowSpan: 1}
	if n, err := strconv.Atoi(attr(td, "colspan")); err == nil && n > 1 {
		cell.ColSpan = min(n, 1000)
	}
	if n, err := strconv.Atoi(attr(td, "rowspan")); err == nil && n > 1 {
		cell.RowSpan = min(n, 10000)
	}
	text := spaceRun.ReplaceAllString(textOf(td), " ")
	text = strings.ReplaceAll(text, " ", " ")
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	cell.Raw = strings.TrimSpace(strings.Join(lines, "\n"))
	// Excel puts the exact number in x:num when the text is formatted ("1 234,50 ₽").
	if num := attr(td, "x:num"); num != "" {
		if _, err := strconv.ParseFloat(num, 64); err == nil {
			cell.Raw = num
		}
	}
	if f := attr(td, "x:fmla"); strings.HasPrefix(f, "=") {
		cell.Raw = f
	}
	if v := googleNumber(attr(td, "data-sheets-value")); v != "" {
		cell.Raw = v
	}
	cell.Style = styleFromCSS(css)
	if strings.Contains(cell.Raw, "\n") {
		cell.Style.Align.WrapText = true
	}
	return cell
}

// googleNumber extracts the number from Google Sheets' data-sheets-value={"1":3,"3":1234.5}.
var googleNumRe = regexp.MustCompile(`"3"\s*:\s*(-?[0-9.eE+-]+)`)

func googleNumber(v string) string {
	if v == "" || !strings.Contains(v, `"1":3`) {
		return ""
	}
	m := googleNumRe.FindStringSubmatch(v)
	if m == nil {
		return ""
	}
	if _, err := strconv.ParseFloat(m[1], 64); err != nil {
		return ""
	}
	return m[1]
}

// cssOf merges class rules (.xl65, td.xl65) and the inline style attribute of n.
func cssOf(n *html.Node, classes map[string]map[string]string) map[string]string {
	out := map[string]string{}
	for _, cls := range strings.Fields(attr(n, "class")) {
		for k, v := range classes[strings.ToLower(cls)] {
			out[k] = v
		}
	}
	parseDecls(attr(n, "style"), out)
	return out
}

var ruleRe = regexp.MustCompile(`(?s)([^{}]+)\{([^{}]*)\}`)

func parseStyleSheet(css string, into map[string]map[string]string) {
	css = strings.ReplaceAll(css, "<!--", "")
	css = strings.ReplaceAll(css, "-->", "")
	for _, m := range ruleRe.FindAllStringSubmatch(css, -1) {
		for _, sel := range strings.Split(m[1], ",") {
			sel = strings.TrimSpace(sel)
			i := strings.LastIndex(sel, ".")
			if i < 0 {
				continue
			}
			name := strings.ToLower(strings.TrimSpace(sel[i+1:]))
			if name == "" {
				continue
			}
			if into[name] == nil {
				into[name] = map[string]string{}
			}
			parseDecls(m[2], into[name])
		}
	}
}

func parseDecls(s string, into map[string]string) {
	for _, d := range splitDecls(s) {
		k, v, ok := strings.Cut(d, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "!important"))
		if k != "" && v != "" {
			into[k] = v
		}
	}
}

// splitDecls splits on ';' outside quotes (mso-number-format values contain ';').
func splitDecls(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	escaped := false
	for _, r := range s {
		switch {
		case escaped:
			escaped = false
		case r == '\\':
			escaped = true
		case quote != 0 && r == quote:
			quote = 0
		case quote == 0 && (r == '"' || r == '\''):
			quote = r
		case quote == 0 && r == ';':
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteRune(r)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func styleFromCSS(css map[string]string) style.Style {
	var st style.Style
	if w := strings.ToLower(css["font-weight"]); w == "bold" || w == "bolder" {
		st.Font.Bold = true
	} else if n, err := strconv.Atoi(w); err == nil && n >= 600 {
		st.Font.Bold = true
	}
	if strings.Contains(strings.ToLower(css["font-style"]), "italic") {
		st.Font.Italic = true
	}
	deco := strings.ToLower(css["text-decoration"] + " " + css["text-decoration-line"])
	if strings.Contains(deco, "underline") || css["text-underline-style"] != "" {
		st.Font.Underline = true
		st.Font.UnderlineStyle = style.UnderlineSingle
		if strings.Contains(strings.ToLower(css["text-underline-style"]), "double") {
			st.Font.UnderlineStyle = style.UnderlineDouble
		}
	}
	if strings.Contains(deco, "line-through") {
		st.Font.Strikethrough = true
	}
	if c := cssColor(css["color"]); c != "" && c != "#000000" {
		st.Font.Color = c
	}
	bg := css["background-color"]
	if bg == "" {
		bg = css["background"]
	}
	if c := cssColor(bg); c != "" && c != "#FFFFFF" {
		st.FillColor = c
	}
	if sz := cssFontSize(css["font-size"]); sz > 0 && sz != 11 {
		st.Font.Size = sz
	}
	if fam := cssFontFamily(css["font-family"]); fam != "" {
		st.Font.Family = fam
	}
	switch strings.ToLower(css["text-align"]) {
	case "left", "start":
		st.Align.Horizontal = style.HAlignLeft
	case "center":
		st.Align.Horizontal = style.HAlignCenter
	case "right", "end":
		st.Align.Horizontal = style.HAlignRight
	}
	switch strings.ToLower(css["vertical-align"]) {
	case "top":
		st.Align.Vertical = style.VAlignTop
	case "bottom":
		st.Align.Vertical = style.VAlignBottom
	}
	if ws := strings.ToLower(css["white-space"]); ws == "normal" || ws == "pre-wrap" {
		st.Align.WrapText = true
	}
	if ws := strings.ToLower(css["white-space"]); ws == "nowrap" {
		st.Align.WrapText = false
	}
	if f := msoNumberFormat(css["mso-number-format"]); f != "" {
		st.NumFmt = f
	}
	all := css["border"]
	st.Borders.Top = cssBorder(firstNonEmpty(css["border-top"], all))
	st.Borders.Right = cssBorder(firstNonEmpty(css["border-right"], all))
	st.Borders.Bottom = cssBorder(firstNonEmpty(css["border-bottom"], all))
	st.Borders.Left = cssBorder(firstNonEmpty(css["border-left"], all))
	return st
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

var namedColors = map[string]string{
	"black": "#000000", "white": "#FFFFFF", "red": "#FF0000", "green": "#008000", "blue": "#0000FF",
	"yellow": "#FFFF00", "orange": "#FFA500", "gray": "#808080", "grey": "#808080", "silver": "#C0C0C0",
	"maroon": "#800000", "navy": "#000080", "purple": "#800080", "teal": "#008080", "olive": "#808000",
	"lime": "#00FF00", "aqua": "#00FFFF", "fuchsia": "#FF00FF",
}

var rgbRe = regexp.MustCompile(`rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*(?:,\s*([0-9.]+)\s*)?\)`)
var hexRe = regexp.MustCompile(`#([0-9a-fA-F]{6}|[0-9a-fA-F]{3})\b`)

// cssColor normalizes a CSS color to #RRGGBB; "" for none/transparent/system colors.
func cssColor(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" || strings.Contains(v, "transparent") || v == "none" || v == "inherit" || v == "windowtext" || v == "auto" {
		return ""
	}
	if m := rgbRe.FindStringSubmatch(v); m != nil {
		if m[4] != "" {
			if a, err := strconv.ParseFloat(m[4], 64); err == nil && a == 0 {
				return ""
			}
		}
		r, _ := strconv.Atoi(m[1])
		g, _ := strconv.Atoi(m[2])
		b, _ := strconv.Atoi(m[3])
		return fmt.Sprintf("#%02X%02X%02X", min(r, 255), min(g, 255), min(b, 255))
	}
	if m := hexRe.FindStringSubmatch(v); m != nil {
		h := strings.ToUpper(m[1])
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		return "#" + h
	}
	for _, w := range strings.Fields(v) {
		if c, ok := namedColors[w]; ok {
			return c
		}
	}
	return ""
}

func cssFontSize(v string) float32 {
	v = strings.ToLower(strings.TrimSpace(v))
	var unit float64 = 1
	switch {
	case strings.HasSuffix(v, "pt"):
		v = strings.TrimSuffix(v, "pt")
	case strings.HasSuffix(v, "px"):
		v = strings.TrimSuffix(v, "px")
		unit = 0.75
	default:
		return 0
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || n <= 0 || n > 409 {
		return 0
	}
	return float32(mathRound(n*unit*2) / 2)
}

func mathRound(x float64) float64 {
	return float64(int64(x + 0.5))
}

func cssFontFamily(v string) string {
	for _, f := range strings.Split(v, ",") {
		f = strings.Trim(strings.TrimSpace(f), `"'`)
		switch strings.ToLower(f) {
		case "", "sans-serif", "serif", "monospace", "arial unicode ms", "system-ui", "-apple-system":
			continue
		}
		return f
	}
	return ""
}

// cssBorder reads "0.5pt solid #000000" / "1px dashed black" / ".5pt solid windowtext".
func cssBorder(v string) style.BorderSide {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" || strings.HasPrefix(v, "none") || v == "0" {
		return style.BorderSide{}
	}
	var side style.BorderSide
	width := 1.0
	for _, w := range strings.Fields(v) {
		switch w {
		case "solid":
			side.Line = style.BorderThin
		case "dashed":
			side.Line = style.BorderDashed
		case "dotted":
			side.Line = style.BorderDotted
		case "double":
			side.Line = style.BorderDouble
		case "none", "hidden":
			return style.BorderSide{}
		}
		if strings.HasSuffix(w, "pt") || strings.HasSuffix(w, "px") {
			n, err := strconv.ParseFloat(strings.TrimRight(w, "ptx"), 64)
			if err == nil {
				if strings.HasSuffix(w, "px") {
					n *= 0.75
				}
				width = n
			}
		}
	}
	if side.Line == 0 {
		return style.BorderSide{}
	}
	if side.Line == style.BorderThin {
		switch {
		case width >= 2.25:
			side.Line = style.BorderThick
		case width >= 1.25:
			side.Line = style.BorderMedium
		}
	}
	if c := cssColor(v); c != "" && c != "#000000" {
		side.Color = c
	}
	return side
}

var cssHexEscape = regexp.MustCompile(`\\00[0-9a-fA-F]{2}`)

// msoNumberFormat turns Excel's mso-number-format into a format code.
func msoNumberFormat(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		v = v[1 : len(v)-1]
	}
	// CSS hex escapes Excel uses for quotes: \0022 -> ".
	v = cssHexEscape.ReplaceAllStringFunc(v, func(m string) string {
		n, err := strconv.ParseUint(m[1:], 16, 32)
		if err != nil {
			return m
		}
		return string(rune(n))
	})
	var b strings.Builder
	esc := false
	for _, r := range v {
		if esc {
			b.WriteRune(r)
			esc = false
			continue
		}
		if r == '\\' {
			esc = true
			continue
		}
		b.WriteRune(r)
	}
	f := strings.TrimSpace(b.String())
	switch strings.ToLower(f) {
	case "general", "@":
		if f == "@" {
			return "@"
		}
		return ""
	case "standard":
		return "#,##0.00"
	case "fixed":
		return "0.00"
	case "percent":
		return "0.00%"
	case "short date":
		return "dd.mm.yyyy"
	case "medium date":
		return "dd-mmm-yy"
	case "long date":
		return "d mmmm yyyy"
	case "short time":
		return "h:mm"
	case "long time":
		return "h:mm:ss"
	case "scientific":
		return "0.00E+00"
	}
	return f
}
