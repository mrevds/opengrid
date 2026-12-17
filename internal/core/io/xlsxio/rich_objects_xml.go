package xlsxio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

const (
	richObjectsXMLPath = "customXml/opengrid_rich_objects.xml"
	richObjectsXMLNS   = "urn:opengrid:richobjects:v1"

	nsMathOMML     = "http://schemas.openxmlformats.org/officeDocument/2006/math"
	nsDrawingXDR   = "http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing"
	nsDrawingA     = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsMarkupCompat = "http://schemas.openxmlformats.org/markup-compatibility/2006"
	nsDrawingA14   = "http://schemas.microsoft.com/office/drawing/2010/main"
	nsDiagram      = "http://schemas.openxmlformats.org/drawingml/2006/diagram"
	nsDiagramDSP   = "http://schemas.microsoft.com/office/drawing/2008/diagram"

	ctDrawing        = "application/vnd.openxmlformats-officedocument.drawing+xml"
	ctDiagramData    = "application/vnd.openxmlformats-officedocument.drawingml.diagramData+xml"
	ctDiagramLayout  = "application/vnd.openxmlformats-officedocument.drawingml.diagramLayout+xml"
	ctDiagramStyle   = "application/vnd.openxmlformats-officedocument.drawingml.diagramStyle+xml"
	ctDiagramColors  = "application/vnd.openxmlformats-officedocument.drawingml.diagramColors+xml"
	ctDiagramDrawing = "application/vnd.ms-office.drawingml.diagramDrawing+xml"

	relTypeDrawing   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing"
	relTypeCustomXML = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/customXml"
)

// --- LaTeX <-> OMML Converter ---

var latexToUnicodeMap = map[string]string{
	// Lowercase Greek
	"alpha":      "α",
	"beta":       "β",
	"gamma":      "γ",
	"delta":      "δ",
	"epsilon":    "ε",
	"varepsilon": "ε",
	"zeta":       "ζ",
	"eta":        "η",
	"theta":      "θ",
	"vartheta":   "ϑ",
	"iota":       "ι",
	"kappa":      "κ",
	"lambda":     "λ",
	"mu":         "μ",
	"nu":         "ν",
	"xi":         "ξ",
	"pi":         "π",
	"varpi":      "ϖ",
	"rho":        "ρ",
	"varrho":     "ϱ",
	"sigma":      "σ",
	"varsigma":   "ς",
	"tau":        "τ",
	"upsilon":    "υ",
	"phi":        "φ",
	"varphi":     "ϕ",
	"chi":        "χ",
	"psi":        "ψ",
	"omega":      "ω",
	// Uppercase Greek
	"Gamma":   "Γ",
	"Delta":   "Δ",
	"Theta":   "Θ",
	"Lambda":  "Λ",
	"Xi":      "Ξ",
	"Pi":      "Π",
	"Sigma":   "Σ",
	"Upsilon": "Υ",
	"Phi":     "Φ",
	"Psi":     "Ψ",
	"Omega":   "Ω",
	// Operators & symbols
	"pm":             "±",
	"mp":             "∓",
	"times":          "×",
	"div":            "÷",
	"cdot":           "·",
	"ast":            "∗",
	"le":             "≤",
	"leq":            "≤",
	"ge":             "≥",
	"geq":            "≥",
	"ne":             "≠",
	"neq":            "≠",
	"approx":         "≈",
	"equiv":          "≡",
	"sim":            "∼",
	"simeq":          "≃",
	"propto":         "∝",
	"infty":          "∞",
	"partial":        "∂",
	"nabla":          "∇",
	"forall":         "∀",
	"exists":         "∃",
	"in":             "∈",
	"notin":          "∉",
	"subset":         "⊂",
	"subseteq":       "⊆",
	"supset":         "⊃",
	"supseteq":       "⊇",
	"cup":            "∪",
	"cap":            "∩",
	"to":             "→",
	"rightarrow":     "→",
	"leftarrow":      "←",
	"leftrightarrow": "↔",
	"Rightarrow":     "⇒",
	"Leftarrow":      "⇐",
	"Leftrightarrow": "⇔",
	"ldots":          "…",
	"dots":           "…",
	"cdots":          "⋯",
	"angle":          "∠",
	"perp":           "⊥",
	"parallel":       "∥",
	"degree":         "°",
}

var unicodeToLatexMap = map[rune]string{
	'α': `\alpha`,
	'β': `\beta`,
	'γ': `\gamma`,
	'δ': `\delta`,
	'ε': `\epsilon`,
	'ζ': `\zeta`,
	'η': `\eta`,
	'θ': `\theta`,
	'ϑ': `\vartheta`,
	'ι': `\iota`,
	'κ': `\kappa`,
	'λ': `\lambda`,
	'μ': `\mu`,
	'ν': `\nu`,
	'ξ': `\xi`,
	'π': `\pi`,
	'ϖ': `\varpi`,
	'ρ': `\rho`,
	'ϱ': `\varrho`,
	'σ': `\sigma`,
	'ς': `\varsigma`,
	'τ': `\tau`,
	'υ': `\upsilon`,
	'φ': `\phi`,
	'ϕ': `\varphi`,
	'χ': `\chi`,
	'ψ': `\psi`,
	'ω': `\omega`,
	'Γ': `\Gamma`,
	'Δ': `\Delta`,
	'Θ': `\Theta`,
	'Λ': `\Lambda`,
	'Ξ': `\Xi`,
	'Π': `\Pi`,
	'Σ': `\Sigma`,
	'Υ': `\Upsilon`,
	'Φ': `\Phi`,
	'Ψ': `\Psi`,
	'Ω': `\Omega`,
	'±': `\pm`,
	'∓': `\mp`,
	'×': `\times`,
	'÷': `\div`,
	'·': `\cdot`,
	'∗': `\ast`,
	'≤': `\le`,
	'≥': `\ge`,
	'≠': `\ne`,
	'≈': `\approx`,
	'≡': `\equiv`,
	'∼': `\sim`,
	'≃': `\simeq`,
	'∝': `\propto`,
	'∞': `\infty`,
	'∂': `\partial`,
	'∇': `\nabla`,
	'∀': `\forall`,
	'∃': `\exists`,
	'∈': `\in`,
	'∉': `\notin`,
	'⊂': `\subset`,
	'⊆': `\subseteq`,
	'⊃': `\supset`,
	'⊇': `\supseteq`,
	'∪': `\cup`,
	'∩': `\cap`,
	'→': `\to`,
	'←': `\leftarrow`,
	'↔': `\leftrightarrow`,
	'⇒': `\Rightarrow`,
	'⇐': `\Leftarrow`,
	'⇔': `\Leftrightarrow`,
	'…': `\ldots`,
	'⋯': `\cdots`,
	'∠': `\angle`,
	'⊥': `\perp`,
	'∥': `\parallel`,
}

var naryLatexToChar = map[string]string{
	"sum":    "∑",
	"int":    "∫",
	"iint":   "∬",
	"iiint":  "∭",
	"oint":   "∮",
	"prod":   "∏",
	"coprod": "∐",
	"bigcup": "⋃",
	"bigcap": "⋂",
}

var naryCharToLatex = map[string]string{
	"∑": `\sum`,
	"∫": `\int`,
	"∬": `\iint`,
	"∭": `\iiint`,
	"∮": `\oint`,
	"∏": `\prod`,
	"∐": `\coprod`,
	"⋃": `\bigcup`,
	"⋂": `\bigcap`,
}

type ommlNodeKind int

const (
	ommlNodeText ommlNodeKind = iota
	ommlNodeFrac
	ommlNodeRad
	ommlNodeScript
	ommlNodeNary
	ommlNodeDelim
)

type ommlNode struct {
	kind ommlNodeKind
	text string
	chr  string
	beg  string
	end  string
	a    []ommlNode // num / deg / base / body
	b    []ommlNode // den / radBase / sub
	c    []ommlNode // sup
	d    []ommlNode // nary body
}

type latexParser struct {
	runes []rune
	pos   int
}

func (p *latexParser) eof() bool {
	return p.pos >= len(p.runes)
}

func (p *latexParser) peek() rune {
	if p.eof() {
		return 0
	}
	return p.runes[p.pos]
}

func (p *latexParser) skipSpaces() {
	for !p.eof() && unicode.IsSpace(p.runes[p.pos]) {
		p.pos++
	}
}

func (p *latexParser) peekCommand() string {
	if p.eof() || p.runes[p.pos] != '\\' {
		return ""
	}
	i := p.pos + 1
	for i < len(p.runes) && ((p.runes[i] >= 'a' && p.runes[i] <= 'z') || (p.runes[i] >= 'A' && p.runes[i] <= 'Z')) {
		i++
	}
	if i == p.pos+1 {
		return ""
	}
	return string(p.runes[p.pos+1 : i])
}

func (p *latexParser) readCommand() string {
	p.pos++ // skip '\'
	start := p.pos
	for !p.eof() && ((p.runes[p.pos] >= 'a' && p.runes[p.pos] <= 'z') || (p.runes[p.pos] >= 'A' && p.runes[p.pos] <= 'Z')) {
		p.pos++
	}
	if p.pos == start && !p.eof() {
		ch := p.runes[p.pos]
		p.pos++
		return string(ch)
	}
	return string(p.runes[start:p.pos])
}

func (p *latexParser) readDelimiterChar() string {
	p.skipSpaces()
	if p.eof() {
		return ""
	}
	ch := p.runes[p.pos]
	if ch == '\\' {
		cmd := p.readCommand()
		if cmd == "{" || cmd == "}" || cmd == "|" {
			return cmd
		}
		if sym, ok := latexToUnicodeMap[cmd]; ok {
			return sym
		}
		return cmd
	}
	p.pos++
	if ch == '.' {
		return ""
	}
	return string(ch)
}

func (p *latexParser) parseGroupOrAtom() []ommlNode {
	p.skipSpaces()
	if p.eof() {
		return nil
	}
	if p.peek() == '{' {
		p.pos++
		return p.parseSeq(true, false, false)
	}
	return p.parseSingleAtomWithScripts()
}

func (p *latexParser) parseSingleAtom() []ommlNode {
	if p.eof() {
		return nil
	}
	ch := p.peek()
	if ch == '{' {
		p.pos++
		return p.parseSeq(true, false, false)
	}
	if ch == '\\' {
		cmd := p.readCommand()
		switch cmd {
		case "frac", "dfrac", "tfrac":
			num := p.parseGroupOrAtom()
			den := p.parseGroupOrAtom()
			return []ommlNode{{kind: ommlNodeFrac, a: num, b: den}}
		case "sqrt":
			p.skipSpaces()
			var deg []ommlNode
			if p.peek() == '[' {
				p.pos++
				start := p.pos
				for !p.eof() && p.runes[p.pos] != ']' {
					p.pos++
				}
				degStr := string(p.runes[start:p.pos])
				if !p.eof() && p.runes[p.pos] == ']' {
					p.pos++
				}
				if degStr != "" {
					deg = parseLatexNodes(degStr)
				}
			}
			base := p.parseGroupOrAtom()
			return []ommlNode{{kind: ommlNodeRad, a: deg, b: base}}
		case "left":
			beg := p.readDelimiterChar()
			body := p.parseSeq(false, true, false)
			var end string
			if p.peekCommand() == "right" {
				p.readCommand()
				end = p.readDelimiterChar()
			}
			return []ommlNode{{kind: ommlNodeDelim, beg: beg, end: end, a: body}}
		case "text", "mathrm", "mathbf", "mathit":
			inner := p.parseGroupOrAtom()
			return inner
		case "{", "}", "%", "|":
			return []ommlNode{{kind: ommlNodeText, text: cmd}}
		case ",", ";", ":", " ":
			return []ommlNode{{kind: ommlNodeText, text: " "}}
		case "\\":
			return []ommlNode{{kind: ommlNodeText, text: " "}}
		}
		if naryChr, ok := naryLatexToChar[cmd]; ok {
			var sub, sup []ommlNode
			for {
				p.skipSpaces()
				if p.peek() == '_' && sub == nil {
					p.pos++
					sub = p.parseGroupOrAtom()
					continue
				}
				if p.peek() == '^' && sup == nil {
					p.pos++
					sup = p.parseGroupOrAtom()
					continue
				}
				break
			}
			p.skipSpaces()
			body := p.parseSeq(false, false, true)
			return []ommlNode{{kind: ommlNodeNary, chr: naryChr, b: sub, c: sup, d: body}}
		}
		if sym, ok := latexToUnicodeMap[cmd]; ok {
			return []ommlNode{{kind: ommlNodeText, text: sym}}
		}
		return []ommlNode{{kind: ommlNodeText, text: cmd}}
	}
	p.pos++
	if ch == '\r' || ch == '\n' {
		return nil
	}
	if ch == '\t' {
		ch = ' '
	}
	return []ommlNode{{kind: ommlNodeText, text: string(ch)}}
}

func (p *latexParser) parseSingleAtomWithScripts() []ommlNode {
	base := p.parseSingleAtom()
	if len(base) == 0 {
		return nil
	}
	// N-ary operators consume their own sub/sup and body.
	if len(base) == 1 && base[0].kind == ommlNodeNary {
		return base
	}
	var sub, sup []ommlNode
	for !p.eof() {
		switch p.peek() {
		case '_':
			if sub != nil {
				goto done
			}
			p.pos++
			sub = p.parseGroupOrAtom()
		case '^':
			if sup != nil {
				goto done
			}
			p.pos++
			sup = p.parseGroupOrAtom()
		default:
			goto done
		}
	}
done:
	if sub != nil || sup != nil {
		return []ommlNode{{kind: ommlNodeScript, a: base, b: sub, c: sup}}
	}
	return base
}

func (p *latexParser) parseSeq(stopAtCloseBrace, stopAtRight, stopOnTopOp bool) []ommlNode {
	var nodes []ommlNode
	parenDepth := 0
	for !p.eof() {
		ch := p.peek()
		if stopAtCloseBrace && ch == '}' {
			p.pos++
			break
		}
		if stopAtRight && p.peekCommand() == "right" {
			break
		}
		if stopOnTopOp {
			if p.peekCommand() == "right" {
				break
			}
			if ch == '}' {
				break
			}
			if parenDepth == 0 {
				switch ch {
				case '+', '-', '=', ',', ';', '<', '>', ')':
					goto done
				}
				cmd := p.peekCommand()
				switch cmd {
				case "le", "leq", "ge", "geq", "ne", "neq", "approx", "equiv", "pm", "mp":
					goto done
				}
			}
			if ch == '(' || ch == '[' {
				parenDepth++
			} else if (ch == ')' || ch == ']') && parenDepth > 0 {
				parenDepth--
			}
		}
		atom := p.parseSingleAtomWithScripts()
		nodes = append(nodes, atom...)
	}
done:
	return trimTrailingSpaceNodes(nodes, stopOnTopOp)
}

func trimTrailingSpaceNodes(nodes []ommlNode, trim bool) []ommlNode {
	if !trim {
		return nodes
	}
	for len(nodes) > 0 && nodes[len(nodes)-1].kind == ommlNodeText && strings.TrimSpace(nodes[len(nodes)-1].text) == "" {
		nodes = nodes[:len(nodes)-1]
	}
	return nodes
}

func parseLatexNodes(latex string) []ommlNode {
	p := &latexParser{runes: []rune(latex)}
	return p.parseSeq(false, false, false)
}

func renderOMMLNodes(buf *strings.Builder, nodes []ommlNode) {
	var textBuf strings.Builder
	flushText := func() {
		if textBuf.Len() == 0 {
			return
		}
		s := textBuf.String()
		textBuf.Reset()
		buf.WriteString(`<m:r>`)
		if strings.TrimSpace(s) != s {
			buf.WriteString(`<m:t xml:space="preserve">`)
		} else {
			buf.WriteString(`<m:t>`)
		}
		buf.WriteString(xmlEscapeText(s))
		buf.WriteString(`</m:t></m:r>`)
	}

	for _, n := range nodes {
		if n.kind == ommlNodeText {
			textBuf.WriteString(n.text)
			continue
		}
		flushText()
		switch n.kind {
		case ommlNodeFrac:
			buf.WriteString(`<m:f><m:num>`)
			renderOMMLNodes(buf, n.a)
			buf.WriteString(`</m:num><m:den>`)
			renderOMMLNodes(buf, n.b)
			buf.WriteString(`</m:den></m:f>`)
		case ommlNodeRad:
			buf.WriteString(`<m:rad>`)
			if len(n.a) == 0 {
				buf.WriteString(`<m:radPr><m:degHide m:val="1"/></m:radPr><m:deg/>`)
			} else {
				buf.WriteString(`<m:deg>`)
				renderOMMLNodes(buf, n.a)
				buf.WriteString(`</m:deg>`)
			}
			buf.WriteString(`<m:e>`)
			renderOMMLNodes(buf, n.b)
			buf.WriteString(`</m:e></m:rad>`)
		case ommlNodeScript:
			switch {
			case len(n.b) > 0 && len(n.c) > 0:
				buf.WriteString(`<m:sSubSup><m:e>`)
				renderOMMLNodes(buf, n.a)
				buf.WriteString(`</m:e><m:sub>`)
				renderOMMLNodes(buf, n.b)
				buf.WriteString(`</m:sub><m:sup>`)
				renderOMMLNodes(buf, n.c)
				buf.WriteString(`</m:sup></m:sSubSup>`)
			case len(n.c) > 0:
				buf.WriteString(`<m:sSup><m:e>`)
				renderOMMLNodes(buf, n.a)
				buf.WriteString(`</m:e><m:sup>`)
				renderOMMLNodes(buf, n.c)
				buf.WriteString(`</m:sup></m:sSup>`)
			case len(n.b) > 0:
				buf.WriteString(`<m:sSub><m:e>`)
				renderOMMLNodes(buf, n.a)
				buf.WriteString(`</m:e><m:sub>`)
				renderOMMLNodes(buf, n.b)
				buf.WriteString(`</m:sub></m:sSub>`)
			default:
				renderOMMLNodes(buf, n.a)
			}
		case ommlNodeNary:
			buf.WriteString(`<m:nary><m:naryPr>`)
			if n.chr != "" {
				fmt.Fprintf(buf, `<m:chr m:val="%s"/>`, xmlEscapeAttr(n.chr))
			}
			if len(n.b) == 0 {
				buf.WriteString(`<m:subHide m:val="1"/>`)
			}
			if len(n.c) == 0 {
				buf.WriteString(`<m:supHide m:val="1"/>`)
			}
			buf.WriteString(`</m:naryPr>`)
			if len(n.b) > 0 {
				buf.WriteString(`<m:sub>`)
				renderOMMLNodes(buf, n.b)
				buf.WriteString(`</m:sub>`)
			} else {
				buf.WriteString(`<m:sub/>`)
			}
			if len(n.c) > 0 {
				buf.WriteString(`<m:sup>`)
				renderOMMLNodes(buf, n.c)
				buf.WriteString(`</m:sup>`)
			} else {
				buf.WriteString(`<m:sup/>`)
			}
			if len(n.d) > 0 {
				buf.WriteString(`<m:e>`)
				renderOMMLNodes(buf, n.d)
				buf.WriteString(`</m:e>`)
			} else {
				buf.WriteString(`<m:e/>`)
			}
			buf.WriteString(`</m:nary>`)
		case ommlNodeDelim:
			buf.WriteString(`<m:d><m:dPr>`)
			fmt.Fprintf(buf, `<m:begChr m:val="%s"/>`, xmlEscapeAttr(n.beg))
			fmt.Fprintf(buf, `<m:endChr m:val="%s"/>`, xmlEscapeAttr(n.end))
			buf.WriteString(`</m:dPr><m:e>`)
			renderOMMLNodes(buf, n.a)
			buf.WriteString(`</m:e></m:d>`)
		}
	}
	flushText()
}

// LatexToOMML converts LaTeX/linear math into an OOXML <m:oMath> element.
func LatexToOMML(latex string) string {
	if strings.TrimSpace(latex) == "" {
		return ""
	}
	nodes := parseLatexNodes(latex)
	var buf strings.Builder
	fmt.Fprintf(&buf, `<m:oMath xmlns:m="%s">`, nsMathOMML)
	renderOMMLNodes(&buf, nodes)
	buf.WriteString(`</m:oMath>`)
	return buf.String()
}

type xmlTreeNode struct {
	name     string
	attrs    map[string]string
	text     strings.Builder
	children []*xmlTreeNode
}

func parseXMLTree(raw string) (*xmlTreeNode, error) {
	dec := xml.NewDecoder(strings.NewReader(raw))
	var stack []*xmlTreeNode
	var root *xmlTreeNode
	for {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			node := &xmlTreeNode{
				name:  t.Name.Local,
				attrs: make(map[string]string, len(t.Attr)),
			}
			for _, a := range t.Attr {
				node.attrs[a.Name.Local] = a.Value
			}
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, node)
			} else if root == nil {
				root = node
			}
			stack = append(stack, node)
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text.Write(t)
			}
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	return root, nil
}

func (n *xmlTreeNode) child(local string) *xmlTreeNode {
	if n == nil {
		return nil
	}
	for _, c := range n.children {
		if c.name == local {
			return c
		}
	}
	return nil
}

func (n *xmlTreeNode) childrenNamed(local string) []*xmlTreeNode {
	if n == nil {
		return nil
	}
	var out []*xmlTreeNode
	for _, c := range n.children {
		if c.name == local {
			out = append(out, c)
		}
	}
	return out
}

func decodeOMMLText(s string) string {
	runes := []rune(s)
	var out strings.Builder
	for i, r := range runes {
		if cmd, ok := unicodeToLatexMap[r]; ok {
			out.WriteString(cmd)
			if i+1 < len(runes) {
				next := runes[i+1]
				if (next >= 'a' && next <= 'z') || (next >= 'A' && next <= 'Z') {
					out.WriteByte(' ')
				}
			}
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func isSingleLatexAtom(s string) bool {
	if s == "" {
		return false
	}
	runes := []rune(s)
	if len(runes) == 1 {
		r := runes[0]
		return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
	}
	return false
}

func formatScriptArg(s string) string {
	if isSingleLatexAtom(s) {
		return s
	}
	return "{" + s + "}"
}

func formatScriptBase(s string) string {
	if isSingleLatexAtom(s) {
		return s
	}
	if strings.HasPrefix(s, `\`) && !strings.ContainsAny(s[1:], " \t+-=*/^_{}()") {
		return s
	}
	if len([]rune(s)) == 1 {
		return s
	}
	return "{" + s + "}"
}

func ommlNodeToLatex(n *xmlTreeNode) string {
	if n == nil {
		return ""
	}
	switch n.name {
	case "oMathPara":
		parts := make([]string, 0, len(n.children))
		for _, c := range n.children {
			if s := ommlNodeToLatex(c); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " ")
	case "oMath", "num", "den", "e", "sub", "sup", "deg", "fName", "lim":
		var out strings.Builder
		for _, c := range n.children {
			out.WriteString(ommlNodeToLatex(c))
		}
		return out.String()
	case "r":
		var out strings.Builder
		for _, c := range n.children {
			if c.name == "t" {
				out.WriteString(decodeOMMLText(c.text.String()))
			}
		}
		return out.String()
	case "t":
		return decodeOMMLText(n.text.String())
	case "f":
		num := ommlNodeToLatex(n.child("num"))
		den := ommlNodeToLatex(n.child("den"))
		return `\frac{` + num + `}{` + den + `}`
	case "rad":
		degHide := false
		if pr := n.child("radPr"); pr != nil {
			if dh := pr.child("degHide"); dh != nil && (dh.attrs["val"] == "1" || dh.attrs["val"] == "true") {
				degHide = true
			}
		}
		deg := ""
		if !degHide {
			deg = ommlNodeToLatex(n.child("deg"))
		}
		base := ommlNodeToLatex(n.child("e"))
		if deg != "" {
			return `\sqrt[` + deg + `]{` + base + `}`
		}
		return `\sqrt{` + base + `}`
	case "sSup":
		base := formatScriptBase(ommlNodeToLatex(n.child("e")))
		sup := formatScriptArg(ommlNodeToLatex(n.child("sup")))
		return base + `^` + sup
	case "sSub":
		base := formatScriptBase(ommlNodeToLatex(n.child("e")))
		sub := formatScriptArg(ommlNodeToLatex(n.child("sub")))
		return base + `_` + sub
	case "sSubSup":
		base := formatScriptBase(ommlNodeToLatex(n.child("e")))
		sub := formatScriptArg(ommlNodeToLatex(n.child("sub")))
		sup := formatScriptArg(ommlNodeToLatex(n.child("sup")))
		return base + `_` + sub + `^` + sup
	case "sPre":
		sub := ommlNodeToLatex(n.child("sub"))
		sup := ommlNodeToLatex(n.child("sup"))
		base := ommlNodeToLatex(n.child("e"))
		var out strings.Builder
		if sub != "" {
			out.WriteString("_" + formatScriptArg(sub))
		}
		if sup != "" {
			out.WriteString("^" + formatScriptArg(sup))
		}
		out.WriteString(base)
		return out.String()
	case "nary":
		chr := "∫"
		subHide, supHide := false, false
		if pr := n.child("naryPr"); pr != nil {
			if c := pr.child("chr"); c != nil && c.attrs["val"] != "" {
				chr = c.attrs["val"]
			}
			if sh := pr.child("subHide"); sh != nil && (sh.attrs["val"] == "1" || sh.attrs["val"] == "true") {
				subHide = true
			}
			if sh := pr.child("supHide"); sh != nil && (sh.attrs["val"] == "1" || sh.attrs["val"] == "true") {
				supHide = true
			}
		}
		cmd, ok := naryCharToLatex[chr]
		if !ok {
			cmd = decodeOMMLText(chr)
		}
		var out strings.Builder
		out.WriteString(cmd)
		if !subHide {
			if sub := ommlNodeToLatex(n.child("sub")); sub != "" {
				out.WriteString("_" + formatScriptArg(sub))
			}
		}
		if !supHide {
			if sup := ommlNodeToLatex(n.child("sup")); sup != "" {
				out.WriteString("^" + formatScriptArg(sup))
			}
		}
		if body := ommlNodeToLatex(n.child("e")); body != "" {
			out.WriteByte(' ')
			out.WriteString(body)
		}
		return out.String()
	case "d":
		beg, end, sep := "(", ")", "|"
		if pr := n.child("dPr"); pr != nil {
			if b := pr.child("begChr"); b != nil {
				beg = b.attrs["val"]
			}
			if e := pr.child("endChr"); e != nil {
				end = e.attrs["val"]
			}
			if s := pr.child("sepChr"); s != nil && s.attrs["val"] != "" {
				sep = s.attrs["val"]
			}
		}
		elems := n.childrenNamed("e")
		parts := make([]string, len(elems))
		for i, el := range elems {
			parts[i] = ommlNodeToLatex(el)
		}
		return beg + strings.Join(parts, sep) + end
	case "func":
		fn := ommlNodeToLatex(n.child("fName"))
		body := ommlNodeToLatex(n.child("e"))
		return fn + " " + body
	case "limLow":
		base := ommlNodeToLatex(n.child("e"))
		lim := ommlNodeToLatex(n.child("lim"))
		return base + "_" + formatScriptArg(lim)
	case "limUpp":
		base := ommlNodeToLatex(n.child("e"))
		lim := ommlNodeToLatex(n.child("lim"))
		return base + "^" + formatScriptArg(lim)
	case "bar":
		pos := "top"
		if pr := n.child("barPr"); pr != nil {
			if p := pr.child("pos"); p != nil && p.attrs["val"] != "" {
				pos = p.attrs["val"]
			}
		}
		base := ommlNodeToLatex(n.child("e"))
		if pos == "bot" {
			return `\underline{` + base + `}`
		}
		return `\overline{` + base + `}`
	case "acc":
		chr := "\u0302"
		if pr := n.child("accPr"); pr != nil {
			if c := pr.child("chr"); c != nil && c.attrs["val"] != "" {
				chr = c.attrs["val"]
			}
		}
		base := ommlNodeToLatex(n.child("e"))
		switch chr {
		case "\u20d7", "→":
			return `\vec{` + base + `}`
		case "\u0303", "~":
			return `\tilde{` + base + `}`
		case "\u0304", "¯":
			return `\bar{` + base + `}`
		default:
			return `\hat{` + base + `}`
		}
	case "m":
		rows := n.childrenNamed("mr")
		rowStrs := make([]string, len(rows))
		for i, mr := range rows {
			cells := mr.childrenNamed("e")
			cellStrs := make([]string, len(cells))
			for j, ce := range cells {
				cellStrs[j] = ommlNodeToLatex(ce)
			}
			rowStrs[i] = strings.Join(cellStrs, " & ")
		}
		return `\begin{matrix}` + strings.Join(rowStrs, ` \\ `) + `\end{matrix}`
	case "eqArr":
		elems := n.childrenNamed("e")
		lines := make([]string, len(elems))
		for i, el := range elems {
			lines[i] = ommlNodeToLatex(el)
		}
		return strings.Join(lines, ` \\ `)
	case "box", "groupChr", "borderBox":
		return ommlNodeToLatex(n.child("e"))
	default:
		if strings.HasSuffix(n.name, "Pr") {
			return ""
		}
		var out strings.Builder
		for _, c := range n.children {
			out.WriteString(ommlNodeToLatex(c))
		}
		return out.String()
	}
}

// OMMLToLatex decodes an OOXML <m:oMath> (or <m:oMathPara>) fragment back into LaTeX.
func OMMLToLatex(omml string) string {
	trimmed := strings.TrimSpace(omml)
	if trimmed == "" {
		return ""
	}
	root, err := parseXMLTree(trimmed)
	if err != nil || root == nil {
		return ""
	}
	return strings.TrimSpace(ommlNodeToLatex(root))
}

// --- CustomXML Schema ---

type richObjectsCustomXML struct {
	XMLName xml.Name              `xml:"opengridRichObjects"`
	Xmlns   string                `xml:"xmlns,attr,omitempty"`
	Sheets  []richObjectsSheetXML `xml:"sheet"`
}

type richObjectsSheetXML struct {
	Index           *int                `xml:"index,attr,omitempty"`
	Name            string              `xml:"name,attr"`
	Equations       []equationXML       `xml:"equation"`
	SmartArts       []smartArtXML       `xml:"smartArt"`
	EmbeddedObjects []embeddedObjectXML `xml:"embeddedObject"`
}

type equationXML struct {
	ID       string  `xml:"id,attr"`
	Anchor   string  `xml:"anchor,attr,omitempty"`
	OffX     float64 `xml:"offX,attr,omitempty"`
	OffY     float64 `xml:"offY,attr,omitempty"`
	X        float64 `xml:"x,attr"`
	Y        float64 `xml:"y,attr"`
	Width    float64 `xml:"width,attr"`
	Height   float64 `xml:"height,attr"`
	FontSize float64 `xml:"fontSize,attr,omitempty"`
	Color    string  `xml:"color,attr,omitempty"`
	Latex    string  `xml:"latex"`
	OMML     string  `xml:"omml,omitempty"`
}

type smartArtNodeXML struct {
	ID    string `xml:"id,attr"`
	Text  string `xml:"text,attr"`
	Level int    `xml:"level,attr"`
}

type cachedShapeXML struct {
	ID       string  `xml:"id,attr"`
	Kind     string  `xml:"kind,attr"`
	Anchor   string  `xml:"anchor,attr,omitempty"`
	OffX     float64 `xml:"offX,attr,omitempty"`
	OffY     float64 `xml:"offY,attr,omitempty"`
	X        float64 `xml:"x,attr"`
	Y        float64 `xml:"y,attr"`
	Width    float64 `xml:"width,attr"`
	Height   float64 `xml:"height,attr"`
	Text     string  `xml:"text,omitempty"`
	Fill     string  `xml:"fill,attr,omitempty"`
	Line     string  `xml:"line,attr,omitempty"`
	Color    string  `xml:"color,attr,omitempty"`
	FontSize float64 `xml:"fontSize,attr,omitempty"`
	Bold     bool    `xml:"bold,attr,omitempty"`
	Italic   bool    `xml:"italic,attr,omitempty"`
	Align    string  `xml:"align,attr,omitempty"`
	GroupID  string  `xml:"groupId,attr,omitempty"`
}

type smartArtXML struct {
	ID           string            `xml:"id,attr"`
	Layout       string            `xml:"layout,attr"`
	Category     string            `xml:"category,attr"`
	Palette      string            `xml:"palette,attr,omitempty"`
	Anchor       string            `xml:"anchor,attr,omitempty"`
	OffX         float64           `xml:"offX,attr,omitempty"`
	OffY         float64           `xml:"offY,attr,omitempty"`
	X            float64           `xml:"x,attr"`
	Y            float64           `xml:"y,attr"`
	Width        float64           `xml:"width,attr"`
	Height       float64           `xml:"height,attr"`
	ReadOnly     bool              `xml:"readOnly,attr,omitempty"`
	Nodes        []smartArtNodeXML `xml:"node"`
	CachedShapes []cachedShapeXML  `xml:"cachedShape"`
}

type embeddedObjectXML struct {
	ID       string  `xml:"id,attr"`
	FileName string  `xml:"fileName,attr"`
	MimeType string  `xml:"mimeType,attr,omitempty"`
	Label    string  `xml:"label,attr,omitempty"`
	PartPath string  `xml:"partPath,attr,omitempty"`
	Anchor   string  `xml:"anchor,attr,omitempty"`
	OffX     float64 `xml:"offX,attr,omitempty"`
	OffY     float64 `xml:"offY,attr,omitempty"`
	X        float64 `xml:"x,attr"`
	Y        float64 `xml:"y,attr"`
	Width    float64 `xml:"width,attr"`
	Height   float64 `xml:"height,attr"`
}

// --- Export Patch ---

type richObjectsPackagePatch struct {
	extraFiles       map[string][]byte
	contentTypeOvds  string
	workbookRelEntry string
	sheetRelsEntries map[string]string
}

func hasRichObjects(wb *workbook.Workbook) bool {
	if wb == nil {
		return false
	}
	for _, sh := range wb.Sheets {
		if sh != nil && (len(sh.Equations) > 0 || len(sh.SmartArts) > 0 || len(sh.EmbeddedObjects) > 0) {
			return true
		}
	}
	return false
}

func formatAnchorAttr(ref *coord.CellRef) string {
	if ref == nil || !ref.Valid() {
		return ""
	}
	return ref.String()
}

func parseAnchorAttr(s string) *coord.CellRef {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	ref, err := coord.ParseA1(s)
	if err != nil || !ref.Valid() {
		return nil
	}
	return &ref
}

func cleanEmbeddedFileName(name string) string {
	base := path.Base(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"))
	if base == "" || base == "." || base == "/" {
		return "object.bin"
	}
	var out strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			out.WriteRune(r)
		} else {
			out.WriteByte('_')
		}
	}
	cleaned := strings.TrimLeft(out.String(), ".")
	if cleaned == "" {
		return "object.bin"
	}
	return cleaned
}

func resolveExportAnchor(sh *workbook.Sheet, anchor *coord.CellRef, offX, offY, x, y float64) (coord.CellRef, float64, float64) {
	if anchor != nil && anchor.Valid() {
		return *anchor, offX, offY
	}
	return sh.PixelToAnchor(x, y)
}

func pxToEMU(px float64) int64 {
	if px <= 0 {
		return 0
	}
	return int64(math.Round(px * emuPerPx))
}

func buildRichObjectsPatch(wb *workbook.Workbook) richObjectsPackagePatch {
	var p richObjectsPackagePatch
	if !hasRichObjects(wb) {
		return p
	}
	p.extraFiles = make(map[string][]byte)
	p.sheetRelsEntries = make(map[string]string)

	var ctBuf strings.Builder
	doc := richObjectsCustomXML{
		Xmlns:  richObjectsXMLNS,
		Sheets: make([]richObjectsSheetXML, 0, len(wb.Sheets)),
	}

	diagramSeq := 0
	for i, sh := range wb.Sheets {
		if sh == nil {
			continue
		}
		if len(sh.Equations) == 0 && len(sh.SmartArts) == 0 && len(sh.EmbeddedObjects) == 0 {
			continue
		}
		sheetNum := i + 1
		idx := i
		entry := richObjectsSheetXML{
			Index: &idx,
			Name:  sh.Name,
		}

		// Equations -> metadata + xl/drawings/opengrid_math_s<sheetNum>.xml
		if len(sh.Equations) > 0 {
			entry.Equations = make([]equationXML, len(sh.Equations))
			for j, eq := range sh.Equations {
				omml := strings.TrimSpace(eq.OMML)
				if omml == "" && strings.TrimSpace(eq.Latex) != "" {
					omml = LatexToOMML(eq.Latex)
				}
				entry.Equations[j] = equationXML{
					ID:       eq.ID,
					Anchor:   formatAnchorAttr(eq.Anchor),
					OffX:     eq.OffX,
					OffY:     eq.OffY,
					X:        eq.X,
					Y:        eq.Y,
					Width:    eq.Width,
					Height:   eq.Height,
					FontSize: eq.FontSize,
					Color:    eq.Color,
					Latex:    eq.Latex,
					OMML:     omml,
				}
			}
			mathDrawingPath := fmt.Sprintf("xl/drawings/opengrid_math_s%d.xml", sheetNum)
			p.extraFiles[mathDrawingPath] = buildMathDrawingXML(sh, sh.Equations)
			fmt.Fprintf(&ctBuf, `<Override PartName="/%s" ContentType="%s"/>`, mathDrawingPath, ctDrawing)
			relsPath := fmt.Sprintf("xl/worksheets/_rels/sheet%d.xml.rels", sheetNum)
			p.sheetRelsEntries[relsPath] = fmt.Sprintf(
				`<Relationship Id="rIdOgMath%d" Type="%s" Target="../drawings/opengrid_math_s%d.xml"/>`,
				sheetNum, relTypeDrawing, sheetNum,
			)
		}

		// SmartArts -> metadata + xl/diagrams/opengrid_{data,layout,quickStyle,colors,drawing}<k>.xml
		if len(sh.SmartArts) > 0 {
			entry.SmartArts = make([]smartArtXML, len(sh.SmartArts))
			for j, sa := range sh.SmartArts {
				diagramSeq++
				k := diagramSeq
				nodes := make([]smartArtNodeXML, len(sa.Nodes))
				for ni, n := range sa.Nodes {
					nodes[ni] = smartArtNodeXML{
						ID:    n.ID,
						Text:  n.Text,
						Level: n.Level,
					}
				}
				shapes := make([]cachedShapeXML, len(sa.CachedShapes))
				for si, sp := range sa.CachedShapes {
					shapes[si] = cachedShapeXML{
						ID:       sp.ID,
						Kind:     string(sp.Kind),
						Anchor:   formatAnchorAttr(sp.Anchor),
						OffX:     sp.OffX,
						OffY:     sp.OffY,
						X:        sp.X,
						Y:        sp.Y,
						Width:    sp.Width,
						Height:   sp.Height,
						Text:     sp.Text,
						Fill:     sp.Fill,
						Line:     sp.Line,
						Color:    sp.Color,
						FontSize: sp.FontSize,
						Bold:     sp.Bold,
						Italic:   sp.Italic,
						Align:    sp.Align,
						GroupID:  sp.GroupID,
					}
				}
				entry.SmartArts[j] = smartArtXML{
					ID:           sa.ID,
					Layout:       sa.Layout,
					Category:     sa.Category,
					Palette:      sa.Palette,
					Anchor:       formatAnchorAttr(sa.Anchor),
					OffX:         sa.OffX,
					OffY:         sa.OffY,
					X:            sa.X,
					Y:            sa.Y,
					Width:        sa.Width,
					Height:       sa.Height,
					ReadOnly:     sa.ReadOnly,
					Nodes:        nodes,
					CachedShapes: shapes,
				}

				dataPath := fmt.Sprintf("xl/diagrams/opengrid_data%d.xml", k)
				layoutPath := fmt.Sprintf("xl/diagrams/opengrid_layout%d.xml", k)
				stylePath := fmt.Sprintf("xl/diagrams/opengrid_quickStyle%d.xml", k)
				colorsPath := fmt.Sprintf("xl/diagrams/opengrid_colors%d.xml", k)
				drawingPath := fmt.Sprintf("xl/diagrams/opengrid_drawing%d.xml", k)

				p.extraFiles[dataPath] = buildSmartArtDataXML(k, sa)
				p.extraFiles[layoutPath] = buildSmartArtLayoutXML(sa)
				p.extraFiles[stylePath] = buildSmartArtQuickStyleXML(sa)
				p.extraFiles[colorsPath] = buildSmartArtColorsXML(sa)
				p.extraFiles[drawingPath] = buildSmartArtDrawingXML(sa)

				fmt.Fprintf(&ctBuf, `<Override PartName="/%s" ContentType="%s"/>`, dataPath, ctDiagramData)
				fmt.Fprintf(&ctBuf, `<Override PartName="/%s" ContentType="%s"/>`, layoutPath, ctDiagramLayout)
				fmt.Fprintf(&ctBuf, `<Override PartName="/%s" ContentType="%s"/>`, stylePath, ctDiagramStyle)
				fmt.Fprintf(&ctBuf, `<Override PartName="/%s" ContentType="%s"/>`, colorsPath, ctDiagramColors)
				fmt.Fprintf(&ctBuf, `<Override PartName="/%s" ContentType="%s"/>`, drawingPath, ctDiagramDrawing)
			}
		}

		// EmbeddedObjects -> metadata + xl/embeddings/opengrid_<sheetNum>_<objIdx>_<cleanName>
		if len(sh.EmbeddedObjects) > 0 {
			entry.EmbeddedObjects = make([]embeddedObjectXML, len(sh.EmbeddedObjects))
			for j, obj := range sh.EmbeddedObjects {
				objIdx := j + 1
				partPath := obj.PartPath
				if len(obj.Data) > 0 {
					cleanName := cleanEmbeddedFileName(obj.FileName)
					partPath = fmt.Sprintf("xl/embeddings/opengrid_%d_%d_%s", sheetNum, objIdx, cleanName)
					p.extraFiles[partPath] = append([]byte(nil), obj.Data...)
					ct := strings.TrimSpace(obj.MimeType)
					if ct == "" {
						ct = "application/octet-stream"
					}
					fmt.Fprintf(&ctBuf, `<Override PartName="/%s" ContentType="%s"/>`, partPath, xmlEscapeAttr(ct))
				}
				entry.EmbeddedObjects[j] = embeddedObjectXML{
					ID:       obj.ID,
					FileName: obj.FileName,
					MimeType: obj.MimeType,
					Label:    obj.Label,
					PartPath: partPath,
					Anchor:   formatAnchorAttr(obj.Anchor),
					OffX:     obj.OffX,
					OffY:     obj.OffY,
					X:        obj.X,
					Y:        obj.Y,
					Width:    obj.Width,
					Height:   obj.Height,
				}
			}
		}

		doc.Sheets = append(doc.Sheets, entry)
	}

	if body, err := xml.MarshalIndent(&doc, "", "  "); err == nil {
		var customBuf bytes.Buffer
		customBuf.WriteString(xml.Header)
		customBuf.Write(body)
		customBuf.WriteByte('\n')
		p.extraFiles[richObjectsXMLPath] = customBuf.Bytes()
		fmt.Fprintf(&ctBuf, `<Override PartName="/%s" ContentType="application/xml"/>`, richObjectsXMLPath)
		p.workbookRelEntry = fmt.Sprintf(
			`<Relationship Id="rIdOgRichObj" Type="%s" Target="../%s"/>`,
			relTypeCustomXML, richObjectsXMLPath,
		)
	}

	p.contentTypeOvds = ctBuf.String()
	return p
}

func stripOuterOMathNS(omml string) string {
	// Ensure embedded <m:oMath> does not repeat an invalid/redundant xmlns if nested,
	// though repeating xmlns:m is valid XML; keeping it clean if present is fine.
	return strings.TrimSpace(omml)
}

func buildMathDrawingXML(sh *workbook.Sheet, eqs []workbook.EquationSpec) []byte {
	var buf strings.Builder
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	fmt.Fprintf(&buf,
		`<xdr:wsDr xmlns:xdr="%s" xmlns:a="%s" xmlns:mc="%s" xmlns:a14="%s" xmlns:m="%s" xmlns:r="%s">`,
		nsDrawingXDR, nsDrawingA, nsMarkupCompat, nsDrawingA14, nsMathOMML, nsRelations,
	)
	for i, eq := range eqs {
		anchor, offX, offY := resolveExportAnchor(sh, eq.Anchor, eq.OffX, eq.OffY, eq.X, eq.Y)
		w := eq.Width
		if w <= 0 {
			w = 220
		}
		h := eq.Height
		if h <= 0 {
			h = 64
		}
		cx := pxToEMU(w)
		cy := pxToEMU(h)
		colOff := pxToEMU(offX)
		rowOff := pxToEMU(offY)

		omml := strings.TrimSpace(eq.OMML)
		if omml == "" && strings.TrimSpace(eq.Latex) != "" {
			omml = LatexToOMML(eq.Latex)
		}
		omml = stripOuterOMathNS(omml)

		buf.WriteString(`<xdr:oneCellAnchor>`)
		fmt.Fprintf(&buf,
			`<xdr:from><xdr:col>%d</xdr:col><xdr:colOff>%d</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>%d</xdr:rowOff></xdr:from>`,
			anchor.Col, colOff, anchor.Row, rowOff,
		)
		fmt.Fprintf(&buf, `<xdr:ext cx="%d" cy="%d"/>`, cx, cy)
		buf.WriteString(`<xdr:sp macro="" textlink="">`)
		fmt.Fprintf(&buf, `<xdr:nvSpPr><xdr:cNvPr id="%d" name="Equation %d"/><xdr:cNvSpPr txBox="1"/></xdr:nvSpPr>`, i+1, i+1)
		fmt.Fprintf(&buf, `<xdr:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/></xdr:spPr>`, cx, cy)
		buf.WriteString(`<xdr:txBody><a:bodyPr wrap="square" rtlCol="0"/><a:lstStyle/><a:p>`)
		if omml != "" {
			buf.WriteString(`<mc:AlternateContent><mc:Choice Requires="a14"><a14:m><m:oMathPara>`)
			buf.WriteString(omml)
			buf.WriteString(`</m:oMathPara></a14:m></mc:Choice><mc:Fallback><a:r><a:t>`)
			buf.WriteString(xmlEscapeText(eq.Latex))
			buf.WriteString(`</a:t></a:r></mc:Fallback></mc:AlternateContent>`)
		} else {
			fmt.Fprintf(&buf, `<a:r><a:t>%s</a:t></a:r>`, xmlEscapeText(eq.Latex))
		}
		buf.WriteString(`</a:p></xdr:txBody></xdr:sp><xdr:clientData/></xdr:oneCellAnchor>`)
	}
	buf.WriteString(`</xdr:wsDr>`)
	return []byte(buf.String())
}

func buildSmartArtDataXML(diagIdx int, sa workbook.SmartArtSpec) []byte {
	docGUID := toSTGuid("smartart-doc-"+sa.ID, fmt.Sprintf("sa-doc-%d", diagIdx))
	var ptBuf strings.Builder
	var cxnBuf strings.Builder

	fmt.Fprintf(&ptBuf, `<dgm:pt modelId="%s" type="doc">`, docGUID)
	ptBuf.WriteString(`<dgm:prSet`)
	if sa.Layout != "" {
		fmt.Fprintf(&ptBuf, ` loTypeId="%s"`, xmlEscapeAttr(sa.Layout))
	}
	if sa.Category != "" {
		fmt.Fprintf(&ptBuf, ` loCatId="%s"`, xmlEscapeAttr(sa.Category))
	}
	if sa.Palette != "" {
		fmt.Fprintf(&ptBuf, ` csTypeId="%s"`, xmlEscapeAttr(sa.Palette))
	}
	ptBuf.WriteString(`/><dgm:spPr/><dgm:t><a:bodyPr/><a:lstStyle/><a:p/></dgm:t></dgm:pt>`)

	// Track the most recent node GUID at each depth so Level > 0 attaches to nearest parent with level < node.Level.
	type levelEntry struct {
		level int
		guid  string
	}
	stack := []levelEntry{{level: -1, guid: docGUID}}
	childCount := make(map[string]int)

	for i, n := range sa.Nodes {
		lvl := n.Level
		if lvl < 0 {
			lvl = 0
		}
		for len(stack) > 1 && stack[len(stack)-1].level >= lvl {
			stack = stack[:len(stack)-1]
		}
		parentGUID := stack[len(stack)-1].guid
		ord := childCount[parentGUID]
		childCount[parentGUID] = ord + 1

		nodeSeed := fmt.Sprintf("sa-%d-node-%d-%s", diagIdx, i, n.ID)
		nodeGUID := toSTGuid(nodeSeed, nodeSeed)
		cxnSeed := fmt.Sprintf("sa-%d-cxn-%d-%s", diagIdx, i, n.ID)
		cxnGUID := toSTGuid(cxnSeed, cxnSeed)

		fmt.Fprintf(&ptBuf, `<dgm:pt modelId="%s">`, nodeGUID)
		ptBuf.WriteString(`<dgm:prSet phldr="0"/><dgm:spPr/>`)
		fmt.Fprintf(&ptBuf, `<dgm:t><a:bodyPr/><a:lstStyle/><a:p><a:r><a:t>%s</a:t></a:r></a:p></dgm:t>`, xmlEscapeText(n.Text))
		ptBuf.WriteString(`</dgm:pt>`)

		fmt.Fprintf(&cxnBuf,
			`<dgm:cxn modelId="%s" type="parOf" srcId="%s" destId="%s" srcOrd="%d" destOrd="0"/>`,
			cxnGUID, parentGUID, nodeGUID, ord,
		)
		stack = append(stack, levelEntry{level: lvl, guid: nodeGUID})
	}

	var buf strings.Builder
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	fmt.Fprintf(&buf, `<dgm:dataModel xmlns:dgm="%s" xmlns:a="%s">`, nsDiagram, nsDrawingA)
	buf.WriteString(`<dgm:ptLst>`)
	buf.WriteString(ptBuf.String())
	buf.WriteString(`</dgm:ptLst><dgm:cxnLst>`)
	buf.WriteString(cxnBuf.String())
	buf.WriteString(`</dgm:cxnLst><dgm:bg/><dgm:whole/></dgm:dataModel>`)
	return []byte(buf.String())
}

func buildSmartArtLayoutXML(sa workbook.SmartArtSpec) []byte {
	layoutID := sa.Layout
	if layoutID == "" {
		layoutID = "hierarchy"
	}
	catID := sa.Category
	if catID == "" {
		catID = "hierarchy"
	}
	var buf strings.Builder
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	fmt.Fprintf(&buf,
		`<dgm:layoutDef xmlns:dgm="%s" xmlns:a="%s" uniqueId="urn:opengrid:layout:%s">`,
		nsDiagram, nsDrawingA, xmlEscapeAttr(layoutID),
	)
	fmt.Fprintf(&buf, `<dgm:title val="%s"/>`, xmlEscapeAttr(layoutID))
	fmt.Fprintf(&buf, `<dgm:catLst><dgm:cat type="%s" pri="1000"/></dgm:catLst>`, xmlEscapeAttr(catID))
	buf.WriteString(`<dgm:layoutNode name="diagram"><dgm:alg type="lin"/><dgm:shape/></dgm:layoutNode></dgm:layoutDef>`)
	return []byte(buf.String())
}

func buildSmartArtQuickStyleXML(sa workbook.SmartArtSpec) []byte {
	var buf strings.Builder
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	fmt.Fprintf(&buf, `<dgm:styleDef xmlns:dgm="%s" xmlns:a="%s" uniqueId="urn:opengrid:style:default">`, nsDiagram, nsDrawingA)
	buf.WriteString(`<dgm:title val="OpenGrid Default"/>`)
	buf.WriteString(`<dgm:styleLbl name="node0"><dgm:style><a:lnRef idx="1"><a:schemeClr val="accent1"/></a:lnRef><a:fillRef idx="2"><a:schemeClr val="accent1"/></a:fillRef><a:effectRef idx="0"><a:schemeClr val="accent1"/></a:effectRef><a:fontRef idx="minor"><a:schemeClr val="lt1"/></a:fontRef></dgm:style></dgm:styleLbl>`)
	buf.WriteString(`</dgm:styleDef>`)
	return []byte(buf.String())
}

func buildSmartArtColorsXML(sa workbook.SmartArtSpec) []byte {
	pal := sa.Palette
	if pal == "" {
		pal = "accent1"
	}
	var buf strings.Builder
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	fmt.Fprintf(&buf,
		`<dgm:colorsDef xmlns:dgm="%s" xmlns:a="%s" uniqueId="urn:opengrid:colors:%s">`,
		nsDiagram, nsDrawingA, xmlEscapeAttr(pal),
	)
	fmt.Fprintf(&buf, `<dgm:title val="%s"/>`, xmlEscapeAttr(pal))
	buf.WriteString(`<dgm:styleLbl name="node0"><dgm:fillClrLst meth="repeat"><a:schemeClr val="accent1"/><a:schemeClr val="accent2"/><a:schemeClr val="accent3"/></dgm:fillClrLst></dgm:styleLbl>`)
	buf.WriteString(`</dgm:colorsDef>`)
	return []byte(buf.String())
}

func shapeKindToOOXMLPrst(kind workbook.ShapeKind) string {
	switch kind {
	case workbook.ShapeRoundRect:
		return "roundRect"
	case workbook.ShapeEllipse:
		return "ellipse"
	case workbook.ShapeArrow:
		return "rightArrow"
	case workbook.ShapeRect, workbook.ShapeTextBox, "":
		return "rect"
	default:
		return string(kind)
	}
}

func ooxmlPrstToShapeKind(prst string) workbook.ShapeKind {
	switch prst {
	case "roundRect":
		return workbook.ShapeRoundRect
	case "ellipse":
		return workbook.ShapeEllipse
	case "rightArrow":
		return workbook.ShapeArrow
	case "", "rect":
		return workbook.ShapeRect
	default:
		return workbook.ShapeKind(prst)
	}
}

func buildSmartArtDrawingXML(sa workbook.SmartArtSpec) []byte {
	var buf strings.Builder
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	fmt.Fprintf(&buf, `<dsp:drawing xmlns:dsp="%s" xmlns:a="%s">`, nsDiagramDSP, nsDrawingA)
	buf.WriteString(`<dsp:spTree><dsp:nvGrpSpPr><dsp:cNvPr id="0" name=""/><dsp:cNvGrpSpPr/></dsp:nvGrpSpPr><dsp:grpSpPr/>`)

	shapes := sa.CachedShapes
	if len(shapes) == 0 && len(sa.Nodes) > 0 {
		// Synthesize fallback shapes for Excel/third-party viewers from the SmartArt node list.
		w := sa.Width
		if w <= 0 {
			w = 420
		}
		h := sa.Height
		if h <= 0 {
			h = 260
		}
		boxW := math.Max(120, math.Min(220, w*0.42))
		boxH := math.Max(32, math.Min(48, (h-20)/float64(len(sa.Nodes))-8))
		for i, n := range sa.Nodes {
			shapes = append(shapes, workbook.ShapeSpec{
				ID:     fmt.Sprintf("node-%d", i+1),
				Kind:   workbook.ShapeRoundRect,
				X:      float64(n.Level) * 32,
				Y:      float64(i) * (boxH + 10),
				Width:  boxW,
				Height: boxH,
				Text:   n.Text,
				Fill:   "#2563EB",
				Color:  "#FFFFFF",
			})
		}
	}

	for i, sp := range shapes {
		x := pxToEMU(sp.X)
		y := pxToEMU(sp.Y)
		cx := pxToEMU(max(sp.Width, 60))
		cy := pxToEMU(max(sp.Height, 24))
		prst := shapeKindToOOXMLPrst(sp.Kind)

		buf.WriteString(`<dsp:sp>`)
		fmt.Fprintf(&buf, `<dsp:nvSpPr><dsp:cNvPr id="%d" name="Node %d"/><dsp:cNvSpPr/></dsp:nvSpPr>`, i+1, i+1)
		fmt.Fprintf(&buf, `<dsp:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="%s"><a:avLst/></a:prstGeom>`, x, y, cx, cy, prst)
		if fill := hexColor(sp.Fill); fill != "" {
			fmt.Fprintf(&buf, `<a:solidFill><a:srgbClr val="%s"/></a:solidFill>`, xmlEscapeAttr(fill))
		}
		if line := hexColor(sp.Line); line != "" {
			fmt.Fprintf(&buf, `<a:ln><a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:ln>`, xmlEscapeAttr(line))
		}
		buf.WriteString(`</dsp:spPr>`)
		fmt.Fprintf(&buf, `<dsp:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:t>%s</a:t></a:r></a:p></dsp:txBody>`, xmlEscapeText(sp.Text))
		buf.WriteString(`</dsp:sp>`)
	}

	buf.WriteString(`</dsp:spTree></dsp:drawing>`)
	return []byte(buf.String())
}

// --- Import Reader ---

func resolveRichObjectsTargetSheet(wb *workbook.Workbook, byName map[string]*workbook.Sheet, entry richObjectsSheetXML) (int, *workbook.Sheet) {
	if entry.Index != nil {
		idx := *entry.Index
		if idx >= 0 && idx < len(wb.Sheets) && wb.Sheets[idx] != nil {
			if entry.Name == "" || wb.Sheets[idx].Name == entry.Name {
				return idx, wb.Sheets[idx]
			}
		}
	}
	if entry.Name != "" {
		if sh := byName[entry.Name]; sh != nil {
			for idx, candidate := range wb.Sheets {
				if candidate == sh {
					return idx, sh
				}
			}
		}
	}
	if entry.Name == "" && entry.Index != nil {
		idx := *entry.Index
		if idx >= 0 && idx < len(wb.Sheets) {
			return idx, wb.Sheets[idx]
		}
	}
	return -1, nil
}

func hydrateAnchorAndPos(sh *workbook.Sheet, anchor *coord.CellRef, offX, offY, x, y float64) (*coord.CellRef, float64, float64, float64, float64) {
	if anchor != nil && anchor.Valid() {
		if x == 0 && y == 0 {
			x, y = anchorToPixel(sh, *anchor, offX, offY)
		}
		return anchor, offX, offY, x, y
	}
	ref, ox, oy := sh.PixelToAnchor(x, y)
	return &ref, ox, oy, x, y
}

// readRichObjectsFromZip restores OpenGrid customXml rich objects (equations, SmartArt, embedded binaries)
// and also imports native Excel <m:oMath> drawing equations and third-party xl/diagrams/* SmartArt.
func readRichObjectsFromZip(zr *zip.Reader, wb *workbook.Workbook) {
	if zr == nil || wb == nil || len(wb.Sheets) == 0 {
		return
	}

	zipIndex := make(map[string]*zip.File, len(zr.File))
	for _, zf := range zr.File {
		zipIndex[zf.Name] = zf
	}

	sheetHasOpenGridSmartArt := make(map[int]bool)

	// 1. Load OpenGrid customXml/opengrid_rich_objects.xml + xl/embeddings/opengrid_*
	if zf := zipIndex[richObjectsXMLPath]; zf != nil {
		if data, err := readZipFileBytes(zf); err == nil && len(bytes.TrimSpace(data)) > 0 {
			var doc richObjectsCustomXML
			if xml.Unmarshal(data, &doc) == nil && doc.XMLName.Local == "opengridRichObjects" {
				byName := make(map[string]*workbook.Sheet, len(wb.Sheets))
				for _, sh := range wb.Sheets {
					if sh != nil {
						byName[sh.Name] = sh
					}
				}
				for _, entry := range doc.Sheets {
					shIdx, sh := resolveRichObjectsTargetSheet(wb, byName, entry)
					if sh == nil {
						continue
					}
					if len(entry.Equations) > 0 {
						eqs := make([]workbook.EquationSpec, len(entry.Equations))
						for i, eq := range entry.Equations {
							anchor := parseAnchorAttr(eq.Anchor)
							a, ox, oy, x, y := hydrateAnchorAndPos(sh, anchor, eq.OffX, eq.OffY, eq.X, eq.Y)
							latex := eq.Latex
							omml := strings.TrimSpace(eq.OMML)
							if latex == "" && omml != "" {
								latex = OMMLToLatex(omml)
							}
							if omml == "" && latex != "" {
								omml = LatexToOMML(latex)
							}
							eqs[i] = workbook.EquationSpec{
								ID:       eq.ID,
								Latex:    latex,
								OMML:     omml,
								Anchor:   a,
								OffX:     ox,
								OffY:     oy,
								X:        x,
								Y:        y,
								Width:    eq.Width,
								Height:   eq.Height,
								FontSize: eq.FontSize,
								Color:    eq.Color,
							}
						}
						sh.Equations = eqs
					}
					if len(entry.SmartArts) > 0 {
						sheetHasOpenGridSmartArt[shIdx] = true
						sas := make([]workbook.SmartArtSpec, len(entry.SmartArts))
						for i, sa := range entry.SmartArts {
							anchor := parseAnchorAttr(sa.Anchor)
							a, ox, oy, x, y := hydrateAnchorAndPos(sh, anchor, sa.OffX, sa.OffY, sa.X, sa.Y)
							nodes := make([]workbook.SmartArtNode, len(sa.Nodes))
							for ni, n := range sa.Nodes {
								nodes[ni] = workbook.SmartArtNode{
									ID:    n.ID,
									Text:  n.Text,
									Level: n.Level,
								}
							}
							shapes := make([]workbook.ShapeSpec, len(sa.CachedShapes))
							for si, sp := range sa.CachedShapes {
								spAnchor := parseAnchorAttr(sp.Anchor)
								shapes[si] = workbook.ShapeSpec{
									ID:       sp.ID,
									Kind:     workbook.ShapeKind(sp.Kind),
									Anchor:   spAnchor,
									OffX:     sp.OffX,
									OffY:     sp.OffY,
									X:        sp.X,
									Y:        sp.Y,
									Width:    sp.Width,
									Height:   sp.Height,
									Text:     sp.Text,
									Fill:     sp.Fill,
									Line:     sp.Line,
									Color:    sp.Color,
									FontSize: sp.FontSize,
									Bold:     sp.Bold,
									Italic:   sp.Italic,
									Align:    sp.Align,
									GroupID:  sp.GroupID,
								}
							}
							sas[i] = workbook.SmartArtSpec{
								ID:           sa.ID,
								Layout:       sa.Layout,
								Category:     sa.Category,
								Palette:      sa.Palette,
								Nodes:        nodes,
								Anchor:       a,
								OffX:         ox,
								OffY:         oy,
								X:            x,
								Y:            y,
								Width:        sa.Width,
								Height:       sa.Height,
								CachedShapes: shapes,
								ReadOnly:     sa.ReadOnly,
							}
						}
						sh.SmartArts = sas
					}
					if len(entry.EmbeddedObjects) > 0 {
						objs := make([]workbook.EmbeddedObjectSpec, len(entry.EmbeddedObjects))
						for i, obj := range entry.EmbeddedObjects {
							anchor := parseAnchorAttr(obj.Anchor)
							a, ox, oy, x, y := hydrateAnchorAndPos(sh, anchor, obj.OffX, obj.OffY, obj.X, obj.Y)
							var raw []byte
							if obj.PartPath != "" {
								if partZF := zipIndex[obj.PartPath]; partZF != nil {
									raw, _ = readZipFileBytes(partZF)
								}
							}
							objs[i] = workbook.EmbeddedObjectSpec{
								ID:       obj.ID,
								FileName: obj.FileName,
								MimeType: obj.MimeType,
								Label:    obj.Label,
								PartPath: obj.PartPath,
								Data:     raw,
								Anchor:   a,
								OffX:     ox,
								OffY:     oy,
								X:        x,
								Y:        y,
								Width:    obj.Width,
								Height:   obj.Height,
							}
						}
						sh.EmbeddedObjects = objs
					}
				}
			}
		}
	}

	// 2. Resolve sheet paths to scan standard xl/drawings/drawing*.xml and linked xl/diagrams/*
	sheetPaths := resolveSheetPathsForRichObjects(zipIndex, wb)
	visitedDiagData := make(map[string]bool)
	visitedDiagDrawing := make(map[string]bool)
	eqSeq := 0
	saSeq := 0

	for shIdx, sh := range wb.Sheets {
		if sh == nil {
			continue
		}
		sheetPath := sheetPaths[shIdx]
		if sheetPath == "" {
			continue
		}
		drawings := relsOf(zr, sheetPath, "/drawing")
		drawingList := make([]string, 0, len(drawings))
		for _, dp := range drawings {
			drawingList = append(drawingList, dp)
		}
		sort.Strings(drawingList)

		for _, drawingPath := range drawingList {
			if strings.HasPrefix(path.Base(drawingPath), "opengrid_math_") {
				continue
			}
			zf := zipIndex[drawingPath]
			if zf == nil {
				continue
			}
			drawBytes, err := readZipFileBytes(zf)
			if err != nil || len(drawBytes) == 0 {
				continue
			}

			anchors := parseDrawingRichAnchors(drawBytes)
			diagDataRels := relsOf(zr, drawingPath, "/diagramData")
			diagDrawRels := relsOf(zr, drawingPath, "/diagramDrawing")

			for _, a := range anchors {
				anchor, offX, offY, x, y, w, h := drawingAnchorGeometry(sh, a)
				for _, omml := range a.oMaths {
					latex := OMMLToLatex(omml)
					if equationAlreadyImported(sh.Equations, omml, latex) {
						continue
					}
					eqSeq++
					sh.Equations = append(sh.Equations, workbook.EquationSpec{
						ID:       fmt.Sprintf("eq-imp-%d", eqSeq),
						Latex:    latex,
						OMML:     omml,
						Anchor:   &anchor,
						OffX:     offX,
						OffY:     offY,
						X:        x,
						Y:        y,
						Width:    w,
						Height:   h,
						FontSize: 14,
					})
				}

				if a.diagramDM != "" {
					dataPath := diagDataRels[a.diagramDM]
					if dataPath != "" {
						visitedDiagData[dataPath] = true
					}
					var diagDrawPath string
					for _, dd := range diagDrawRels {
						diagDrawPath = dd
						break
					}
					if diagDrawPath == "" && dataPath != "" {
						for _, dd := range relsOf(zr, dataPath, "/diagramDrawing") {
							diagDrawPath = dd
							break
						}
					}
					if diagDrawPath == "" && dataPath != "" {
						guess := strings.Replace(dataPath, "/data", "/drawing", 1)
						if zipIndex[guess] != nil {
							diagDrawPath = guess
						}
					}
					if diagDrawPath != "" {
						visitedDiagDrawing[diagDrawPath] = true
					}
					if !sheetHasOpenGridSmartArt[shIdx] {
						saSeq++
						sa := importThirdPartySmartArt(saSeq, zipIndex[dataPath], zipIndex[diagDrawPath], &anchor, offX, offY, x, y, w, h)
						sh.SmartArts = append(sh.SmartArts, sa)
					}
				}
			}
		}
	}

	// 3. Fallback: scan unlinked standard xl/diagrams/data*.xml & xl/diagrams/drawing*.xml
	// (excluding xl/diagrams/opengrid_*) when not already imported via drawing rels or customXml.
	if !sheetHasOpenGridSmartArt[0] && wb.Sheets[0] != nil {
		var dataFiles, drawFiles []string
		for name := range zipIndex {
			if strings.HasPrefix(name, "xl/diagrams/opengrid_") {
				continue
			}
			if strings.HasPrefix(name, "xl/diagrams/data") && strings.HasSuffix(name, ".xml") && !visitedDiagData[name] {
				dataFiles = append(dataFiles, name)
			} else if strings.HasPrefix(name, "xl/diagrams/drawing") && strings.HasSuffix(name, ".xml") && !visitedDiagDrawing[name] {
				drawFiles = append(drawFiles, name)
			}
		}
		sort.Strings(dataFiles)
		sort.Strings(drawFiles)

		usedDraw := make(map[string]bool)
		sh := wb.Sheets[0]
		for _, df := range dataFiles {
			suffix := strings.TrimSuffix(strings.TrimPrefix(df, "xl/diagrams/data"), ".xml")
			matchingDraw := "xl/diagrams/drawing" + suffix + ".xml"
			var drawZF *zip.File
			if zipIndex[matchingDraw] != nil && !visitedDiagDrawing[matchingDraw] {
				drawZF = zipIndex[matchingDraw]
				usedDraw[matchingDraw] = true
			}
			saSeq++
			sa := importThirdPartySmartArt(saSeq, zipIndex[df], drawZF, nil, 0, 0, 80, 60, 0, 0)
			if sa.Anchor == nil {
				ref, ox, oy := sh.PixelToAnchor(sa.X, sa.Y)
				sa.Anchor = &ref
				sa.OffX, sa.OffY = ox, oy
			}
			sh.SmartArts = append(sh.SmartArts, sa)
		}
		for _, drf := range drawFiles {
			if usedDraw[drf] {
				continue
			}
			saSeq++
			sa := importThirdPartySmartArt(saSeq, nil, zipIndex[drf], nil, 0, 0, 80, 60, 0, 0)
			if sa.Anchor == nil {
				ref, ox, oy := sh.PixelToAnchor(sa.X, sa.Y)
				sa.Anchor = &ref
				sa.OffX, sa.OffY = ox, oy
			}
			sh.SmartArts = append(sh.SmartArts, sa)
		}
	}
}

func resolveSheetPathsForRichObjects(zipIndex map[string]*zip.File, wb *workbook.Workbook) []string {
	out := make([]string, len(wb.Sheets))
	if infos, _, _, _, err := readWorkbookManifest(zipIndex); err == nil && len(infos) > 0 {
		byName := make(map[string]string, len(infos))
		for _, info := range infos {
			byName[info.name] = info.path
		}
		for i, sh := range wb.Sheets {
			if sh == nil {
				continue
			}
			if p, ok := byName[sh.Name]; ok && p != "" {
				out[i] = p
			} else if i < len(infos) && infos[i].path != "" {
				out[i] = infos[i].path
			}
		}
	}
	for i := range out {
		if out[i] == "" {
			out[i] = fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
		}
	}
	return out
}

func equationAlreadyImported(existing []workbook.EquationSpec, omml, latex string) bool {
	for _, eq := range existing {
		if omml != "" && strings.TrimSpace(eq.OMML) == strings.TrimSpace(omml) {
			return true
		}
		if latex != "" && strings.TrimSpace(eq.Latex) == strings.TrimSpace(latex) {
			return true
		}
	}
	return false
}

type drawingRichAnchor struct {
	hasFrom   bool
	fromCol   int32
	fromRow   int32
	fromColOf int64
	fromRowOf int64
	hasTo     bool
	toCol     int32
	toRow     int32
	toColOff  int64
	toRowOff  int64
	hasExt    bool
	extCx     int64
	extCy     int64
	oMaths    []string
	diagramDM string
}

func drawingAnchorGeometry(sh *workbook.Sheet, a drawingRichAnchor) (anchor coord.CellRef, offX, offY, x, y, w, h float64) {
	if a.hasFrom {
		anchor = coord.CellRef{Row: max(a.fromRow, 0), Col: max(a.fromCol, 0)}
		if !anchor.Valid() {
			anchor = coord.CellRef{Row: 0, Col: 0}
		}
		offX = float64(a.fromColOf) / emuPerPx
		offY = float64(a.fromRowOf) / emuPerPx
		x, y = anchorToPixel(sh, anchor, offX, offY)
	} else {
		x, y = 80, 60
		anchor, offX, offY = sh.PixelToAnchor(x, y)
	}
	switch {
	case a.hasExt && a.extCx > 0 && a.extCy > 0:
		w = float64(a.extCx) / emuPerPx
		h = float64(a.extCy) / emuPerPx
	case a.hasTo:
		w = float64(a.toColOff-a.fromColOf) / emuPerPx
		for c := a.fromCol; c < a.toCol && c < coord.MaxCols; c++ {
			w += excelColPx(sh, c)
		}
		h = float64(a.toRowOff-a.fromRowOf) / emuPerPx
		for r := a.fromRow; r < a.toRow && r < coord.MaxRows; r++ {
			h += excelRowPx(sh, r)
		}
	}
	if w <= 0 {
		w = 240
	}
	if h <= 0 {
		h = 64
	}
	return anchor, offX, offY, x, y, w, h
}

func parseDrawingRichAnchors(data []byte) []drawingRichAnchor {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var anchors []drawingRichAnchor
	var cur *drawingRichAnchor
	depth := 0
	anchorDepth := 0
	inFrom, inTo := false, false
	curField := ""
	var textBuf strings.Builder

	capturingMath := false
	mathDepth := 0
	var mathBuf strings.Builder

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if capturingMath {
				mathDepth++
				writeStartTagRaw(&mathBuf, t)
				continue
			}
			if cur == nil && (t.Name.Local == "twoCellAnchor" || t.Name.Local == "oneCellAnchor") {
				cur = &drawingRichAnchor{}
				anchorDepth = depth
				continue
			}
			if cur == nil {
				continue
			}
			switch t.Name.Local {
			case "from":
				inFrom = true
				cur.hasFrom = true
			case "to":
				inTo = true
				cur.hasTo = true
			case "col", "colOff", "row", "rowOff":
				if inFrom || inTo {
					curField = t.Name.Local
					textBuf.Reset()
				}
			case "ext":
				if depth == anchorDepth+1 {
					for _, attr := range t.Attr {
						switch attr.Name.Local {
						case "cx":
							cur.extCx, _ = strconv.ParseInt(attr.Value, 10, 64)
							cur.hasExt = true
						case "cy":
							cur.extCy, _ = strconv.ParseInt(attr.Value, 10, 64)
							cur.hasExt = true
						}
					}
				}
			case "relIds":
				for _, attr := range t.Attr {
					if attr.Name.Local == "dm" && attr.Value != "" {
						cur.diagramDM = attr.Value
					}
				}
			case "oMath":
				capturingMath = true
				mathDepth = 1
				mathBuf.Reset()
				writeStartTagRaw(&mathBuf, t)
			}
		case xml.CharData:
			if capturingMath {
				mathBuf.WriteString(xmlEscapeText(string(t)))
				continue
			}
			if curField != "" {
				textBuf.Write(t)
			}
		case xml.EndElement:
			if capturingMath {
				writeEndTagRaw(&mathBuf, t)
				mathDepth--
				depth--
				if mathDepth == 0 {
					capturingMath = false
					if cur != nil {
						cur.oMaths = append(cur.oMaths, mathBuf.String())
					}
				}
				continue
			}
			if cur != nil {
				if curField != "" {
					val, _ := strconv.ParseInt(strings.TrimSpace(textBuf.String()), 10, 64)
					if inFrom {
						switch curField {
						case "col":
							cur.fromCol = int32(val)
						case "colOff":
							cur.fromColOf = val
						case "row":
							cur.fromRow = int32(val)
						case "rowOff":
							cur.fromRowOf = val
						}
					} else if inTo {
						switch curField {
						case "col":
							cur.toCol = int32(val)
						case "colOff":
							cur.toColOff = val
						case "row":
							cur.toRow = int32(val)
						case "rowOff":
							cur.toRowOff = val
						}
					}
					curField = ""
				}
				switch t.Name.Local {
				case "from":
					inFrom = false
				case "to":
					inTo = false
				}
				if depth == anchorDepth && (t.Name.Local == "twoCellAnchor" || t.Name.Local == "oneCellAnchor") {
					if len(cur.oMaths) > 0 || cur.diagramDM != "" {
						anchors = append(anchors, *cur)
					}
					cur = nil
				}
			}
			depth--
		}
	}
	return anchors
}

func writeStartTagRaw(buf *strings.Builder, t xml.StartElement) {
	prefix := "m"
	if t.Name.Space != "" && t.Name.Space != nsMathOMML {
		prefix = ""
	}
	if prefix != "" {
		buf.WriteByte('<')
		buf.WriteString(prefix)
		buf.WriteByte(':')
		buf.WriteString(t.Name.Local)
	} else {
		buf.WriteByte('<')
		buf.WriteString(t.Name.Local)
	}
	hasMNS := false
	for _, a := range t.Attr {
		if a.Name.Local == "m" && a.Name.Space == "xmlns" {
			hasMNS = true
		}
		switch a.Name.Space {
		case nsMathOMML:
			fmt.Fprintf(buf, ` m:%s="%s"`, a.Name.Local, xmlEscapeAttr(a.Value))
		case "http://www.w3.org/XML/1998/namespace":
			fmt.Fprintf(buf, ` xml:%s="%s"`, a.Name.Local, xmlEscapeAttr(a.Value))
		case "xmlns":
			fmt.Fprintf(buf, ` xmlns:%s="%s"`, a.Name.Local, xmlEscapeAttr(a.Value))
		default:
			fmt.Fprintf(buf, ` %s="%s"`, a.Name.Local, xmlEscapeAttr(a.Value))
		}
	}
	if t.Name.Local == "oMath" && !hasMNS {
		fmt.Fprintf(buf, ` xmlns:m="%s"`, nsMathOMML)
	}
	buf.WriteByte('>')
}

func writeEndTagRaw(buf *strings.Builder, t xml.EndElement) {
	if t.Name.Space == "" || t.Name.Space == nsMathOMML {
		buf.WriteString("</m:")
		buf.WriteString(t.Name.Local)
		buf.WriteByte('>')
	} else {
		buf.WriteString("</")
		buf.WriteString(t.Name.Local)
		buf.WriteByte('>')
	}
}

func importThirdPartySmartArt(
	seq int,
	dataZF, drawZF *zip.File,
	anchor *coord.CellRef,
	offX, offY, x, y, w, h float64,
) workbook.SmartArtSpec {
	sa := workbook.SmartArtSpec{
		ID:       fmt.Sprintf("smartart-imp-%d", seq),
		Layout:   "imported",
		Category: "other",
		Anchor:   anchor,
		OffX:     offX,
		OffY:     offY,
		X:        x,
		Y:        y,
		Width:    w,
		Height:   h,
		ReadOnly: true,
	}

	if dataZF != nil {
		if dataBytes, err := readZipFileBytes(dataZF); err == nil && len(dataBytes) > 0 {
			nodes, layout, cat, pal := parseDiagramDataXML(dataBytes)
			if len(nodes) > 0 {
				sa.Nodes = nodes
			}
			if layout != "" {
				sa.Layout = layout
			}
			if cat != "" {
				sa.Category = cat
			}
			if pal != "" {
				sa.Palette = pal
			}
		}
	}

	if drawZF != nil {
		if drawBytes, err := readZipFileBytes(drawZF); err == nil && len(drawBytes) > 0 {
			sa.CachedShapes = parseDiagramDrawingXML(drawBytes)
		}
	}

	if sa.Width <= 0 || sa.Height <= 0 {
		var maxX, maxY float64
		for _, sp := range sa.CachedShapes {
			if sp.X+sp.Width > maxX {
				maxX = sp.X + sp.Width
			}
			if sp.Y+sp.Height > maxY {
				maxY = sp.Y + sp.Height
			}
		}
		if sa.Width <= 0 {
			sa.Width = max(maxX, 420)
		}
		if sa.Height <= 0 {
			sa.Height = max(maxY, 260)
		}
	}
	return sa
}

func parseDiagramDataXML(data []byte) (nodes []workbook.SmartArtNode, layout, category, palette string) {
	root, err := parseXMLTree(string(data))
	if err != nil || root == nil {
		return nil, "", "", ""
	}
	type diagPt struct {
		id   string
		typ  string
		text string
	}
	pts := make(map[string]diagPt)
	var docIDs []string
	var nodeOrder []string

	if ptLst := root.child("ptLst"); ptLst != nil {
		for _, pt := range ptLst.childrenNamed("pt") {
			id := pt.attrs["modelId"]
			typ := pt.attrs["type"]
			if typ == "doc" {
				docIDs = append(docIDs, id)
				if pr := pt.child("prSet"); pr != nil {
					layout = pr.attrs["loTypeId"]
					category = pr.attrs["loCatId"]
					palette = pr.attrs["csTypeId"]
				}
			}
			txt := extractDiagramPointText(pt.child("t"))
			pts[id] = diagPt{id: id, typ: typ, text: txt}
			if typ == "" || typ == "node" || typ == "asst" {
				nodeOrder = append(nodeOrder, id)
			}
		}
	}

	type edge struct {
		dest string
		ord  int
	}
	children := make(map[string][]edge)
	hasParent := make(map[string]bool)

	if cxnLst := root.child("cxnLst"); cxnLst != nil {
		for _, cxn := range cxnLst.childrenNamed("cxn") {
			typ := cxn.attrs["type"]
			if typ != "" && typ != "parOf" {
				continue
			}
			src := cxn.attrs["srcId"]
			dst := cxn.attrs["destId"]
			if src == "" || dst == "" {
				continue
			}
			ord, _ := strconv.Atoi(cxn.attrs["srcOrd"])
			children[src] = append(children[src], edge{dest: dst, ord: ord})
			hasParent[dst] = true
		}
	}
	for k := range children {
		sort.SliceStable(children[k], func(i, j int) bool {
			return children[k][i].ord < children[k][j].ord
		})
	}

	visited := make(map[string]bool)
	var walk func(id string, level int)
	walk = func(id string, level int) {
		if visited[id] {
			return
		}
		visited[id] = true
		pt, ok := pts[id]
		if ok && (pt.typ == "" || pt.typ == "node" || pt.typ == "asst") {
			nodes = append(nodes, workbook.SmartArtNode{
				ID:    id,
				Text:  pt.text,
				Level: level,
			})
			level++
		}
		for _, e := range children[id] {
			walk(e.dest, level)
		}
	}

	for _, docID := range docIDs {
		visited[docID] = true
		for _, e := range children[docID] {
			walk(e.dest, 0)
		}
	}
	// Fallback for any disconnected node points.
	for _, id := range nodeOrder {
		if !visited[id] && !hasParent[id] {
			walk(id, 0)
		}
	}
	for _, id := range nodeOrder {
		if !visited[id] {
			pt := pts[id]
			nodes = append(nodes, workbook.SmartArtNode{
				ID:    id,
				Text:  pt.text,
				Level: 0,
			})
		}
	}
	return nodes, layout, category, palette
}

func extractDiagramPointText(tNode *xmlTreeNode) string {
	if tNode == nil {
		return ""
	}
	var paras []string
	var collectParas func(n *xmlTreeNode)
	collectParas = func(n *xmlTreeNode) {
		if n == nil {
			return
		}
		if n.name == "p" {
			var pBuf strings.Builder
			var collectText func(x *xmlTreeNode)
			collectText = func(x *xmlTreeNode) {
				if x.name == "t" {
					pBuf.WriteString(x.text.String())
				}
				for _, ch := range x.children {
					collectText(ch)
				}
			}
			collectText(n)
			if s := strings.TrimSpace(pBuf.String()); s != "" {
				paras = append(paras, s)
			}
			return
		}
		for _, ch := range n.children {
			collectParas(ch)
		}
	}
	collectParas(tNode)
	return strings.Join(paras, "\n")
}

func parseDiagramDrawingXML(data []byte) []workbook.ShapeSpec {
	root, err := parseXMLTree(string(data))
	if err != nil || root == nil {
		return nil
	}
	var out []workbook.ShapeSpec
	seq := 0

	var collectShapes func(n *xmlTreeNode)
	collectShapes = func(n *xmlTreeNode) {
		if n == nil {
			return
		}
		if n.name == "sp" {
			seq++
			sp := workbook.ShapeSpec{
				ID:       fmt.Sprintf("sa-shape-%d", seq),
				Kind:     workbook.ShapeRect,
				FontSize: 11,
			}
			if nv := n.child("nvSpPr"); nv != nil {
				if cnv := nv.child("cNvPr"); cnv != nil && cnv.attrs["id"] != "" {
					sp.ID = "sa-shape-" + cnv.attrs["id"]
				}
			}
			if spPr := n.child("spPr"); spPr != nil {
				if xfrm := spPr.child("xfrm"); xfrm != nil {
					if off := xfrm.child("off"); off != nil {
						xEMU, _ := strconv.ParseInt(off.attrs["x"], 10, 64)
						yEMU, _ := strconv.ParseInt(off.attrs["y"], 10, 64)
						sp.X = float64(xEMU) / emuPerPx
						sp.Y = float64(yEMU) / emuPerPx
					}
					if ext := xfrm.child("ext"); ext != nil {
						cxEMU, _ := strconv.ParseInt(ext.attrs["cx"], 10, 64)
						cyEMU, _ := strconv.ParseInt(ext.attrs["cy"], 10, 64)
						sp.Width = float64(cxEMU) / emuPerPx
						sp.Height = float64(cyEMU) / emuPerPx
					}
				}
				if prst := spPr.child("prstGeom"); prst != nil {
					sp.Kind = ooxmlPrstToShapeKind(prst.attrs["prst"])
				}
				if sf := spPr.child("solidFill"); sf != nil {
					if clr := sf.child("srgbClr"); clr != nil && clr.attrs["val"] != "" {
						sp.Fill = "#" + strings.ToUpper(clr.attrs["val"])
					}
				}
				if ln := spPr.child("ln"); ln != nil {
					if sf := ln.child("solidFill"); sf != nil {
						if clr := sf.child("srgbClr"); clr != nil && clr.attrs["val"] != "" {
							sp.Line = "#" + strings.ToUpper(clr.attrs["val"])
						}
					}
				}
			}
			if txBody := n.child("txBody"); txBody != nil {
				sp.Text = extractDiagramPointText(txBody)
			}
			if sp.Width <= 0 {
				sp.Width = 140
			}
			if sp.Height <= 0 {
				sp.Height = 40
			}
			out = append(out, sp)
			return
		}
		for _, ch := range n.children {
			collectShapes(ch)
		}
	}
	collectShapes(root)
	return out
}
