package funcs

import (
	"encoding/xml"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"

	"opengrid/internal/core/value"
)

func registerEuroXML(r *Registry) {
	r.Register("EUROCONVERT", fnEuroConvert)
	r.RegisterArray("FILTERXML", fnFilterXML)
}

// euroRates are the irrevocably fixed conversion rates (units of currency per 1 EUR) with their
// rounding decimals, as supported by Excel's EUROCONVERT.
var euroRates = map[string]struct {
	rate     float64
	decimals int
}{
	"EUR": {1, 2}, "ATS": {13.7603, 2}, "BEF": {40.3399, 0}, "DEM": {1.95583, 2}, "ESP": {166.386, 0},
	"FIM": {5.94573, 2}, "FRF": {6.55957, 2}, "GRD": {340.750, 0}, "IEP": {0.787564, 2}, "ITL": {1936.27, 0},
	"LUF": {40.3399, 0}, "NLG": {2.20371, 2}, "PTE": {200.482, 0},
}

func roundDecimals(x float64, d int) float64 {
	p := math.Pow(10, float64(d))
	return math.Round(x*p) / p
}

// fnEuroConvert implements EUROCONVERT(number, source, target, [full_precision], [triangulation_precision]).
func fnEuroConvert(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 5 {
		return value.Error(value.ErrValue)
	}
	n, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	src, e1 := ToString(args[1].AsScalar())
	dst, e2 := ToString(args[2].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return value.Error(value.ErrValue)
	}
	s, okS := euroRates[strings.ToUpper(strings.TrimSpace(src))]
	d, okD := euroRates[strings.ToUpper(strings.TrimSpace(dst))]
	if !okS || !okD {
		return value.Error(value.ErrValue)
	}
	full := false
	if len(args) >= 4 && !args[3].Omitted {
		b, eb := ToBool(args[3].AsScalar())
		if eb != value.ErrNone {
			return value.Error(eb)
		}
		full = b
	}
	tri := 0
	if len(args) == 5 && !args[4].Omitted {
		t, et := ToNumber(args[4].AsScalar())
		if et != value.ErrNone {
			return value.Error(et)
		}
		if t < 3 {
			return value.Error(value.ErrNum)
		}
		tri = int(t)
	}
	if strings.EqualFold(strings.TrimSpace(src), strings.TrimSpace(dst)) {
		return value.Number(n)
	}
	eur := n / s.rate
	if tri > 0 && !strings.EqualFold(strings.TrimSpace(src), "EUR") && !strings.EqualFold(strings.TrimSpace(dst), "EUR") {
		if eur != 0 {
			mag := math.Pow(10, float64(tri)-1-math.Floor(math.Log10(math.Abs(eur))))
			eur = math.Round(eur*mag) / mag
		}
	}
	out := eur * d.rate
	if !full {
		out = roundDecimals(out, d.decimals)
	}
	return value.Number(out)
}

// --- FILTERXML: a small XPath 1.0 subset over encoding/xml ---

type xnode struct {
	name     string
	attrs    map[string]string
	children []*xnode
	text     string
	parent   *xnode
}

func parseXMLTree(s string) (*xnode, bool) {
	dec := xml.NewDecoder(strings.NewReader(s))
	root := &xnode{name: ""}
	cur := root
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, false
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &xnode{name: t.Name.Local, attrs: map[string]string{}, parent: cur}
			for _, a := range t.Attr {
				n.attrs[a.Name.Local] = a.Value
			}
			cur.children = append(cur.children, n)
			cur = n
		case xml.EndElement:
			if cur.parent == nil {
				return nil, false
			}
			cur = cur.parent
		case xml.CharData:
			cur.text += string(t)
		}
	}
	if cur != root || len(root.children) == 0 {
		return nil, false
	}
	return root, true
}

func (n *xnode) allText() string {
	var b strings.Builder
	b.WriteString(n.text)
	for _, c := range n.children {
		b.WriteString(c.allText())
	}
	return b.String()
}

type xstep struct {
	deep bool // preceded by //
	name string
	pred string
}

func splitXPath(p string) ([]xstep, string, bool) {
	p = strings.TrimSpace(p)
	if !strings.HasPrefix(p, "/") {
		return nil, "", false
	}
	var steps []xstep
	terminal := ""
	i := 0
	for i < len(p) {
		deep := false
		switch {
		case strings.HasPrefix(p[i:], "//"):
			deep = true
			i += 2
		case p[i] == '/':
			i++
		default:
			return nil, "", false
		}
		j, depth := i, 0
		for j < len(p) {
			if p[j] == '/' && depth == 0 {
				break
			}
			switch p[j] {
			case '[':
				depth++
			case ']':
				depth--
			}
			j++
		}
		seg := p[i:j]
		i = j
		if seg == "" {
			return nil, "", false
		}
		if strings.HasPrefix(seg, "@") || seg == "text()" {
			terminal = seg
			if i != len(p) {
				return nil, "", false
			}
			break
		}
		st := xstep{deep: deep, name: seg}
		if k := strings.Index(seg, "["); k >= 0 {
			if !strings.HasSuffix(seg, "]") {
				return nil, "", false
			}
			st.name = seg[:k]
			st.pred = seg[k+1 : len(seg)-1]
		}
		steps = append(steps, st)
	}
	return steps, terminal, len(steps) > 0
}

func descendants(n *xnode, out *[]*xnode) {
	for _, c := range n.children {
		*out = append(*out, c)
		descendants(c, out)
	}
}

func applyPredicate(nodes []*xnode, pred string) []*xnode {
	if pred == "" {
		return nodes
	}
	if idx, err := strconv.Atoi(pred); err == nil {
		if idx >= 1 && idx <= len(nodes) {
			return []*xnode{nodes[idx-1]}
		}
		return nil
	}
	if pred == "last()" {
		if len(nodes) == 0 {
			return nil
		}
		return []*xnode{nodes[len(nodes)-1]}
	}
	k := strings.Index(pred, "=")
	if k < 0 {
		return nil
	}
	lhs, rhs := strings.TrimSpace(pred[:k]), strings.Trim(strings.TrimSpace(pred[k+1:]), "'\"")
	var out []*xnode
	for _, n := range nodes {
		switch {
		case strings.HasPrefix(lhs, "@"):
			if v, ok := n.attrs[lhs[1:]]; ok && v == rhs {
				out = append(out, n)
			}
		case lhs == "text()" || lhs == ".":
			if strings.TrimSpace(n.allText()) == rhs {
				out = append(out, n)
			}
		default:
			for _, c := range n.children {
				if c.name == lhs && strings.TrimSpace(c.allText()) == rhs {
					out = append(out, n)
					break
				}
			}
		}
	}
	return out
}

func fnFilterXML(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) != 2 {
		return Matrix{}, value.ErrValue
	}
	src, e1 := ToString(args[0].AsScalar())
	path, e2 := ToString(args[1].AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return Matrix{}, value.ErrValue
	}
	root, ok := parseXMLTree(src)
	if !ok {
		return Matrix{}, value.ErrValue
	}
	steps, terminal, ok := splitXPath(path)
	if !ok {
		return Matrix{}, value.ErrValue
	}
	cur := []*xnode{root}
	for _, st := range steps {
		var next []*xnode
		for _, n := range cur {
			var cand []*xnode
			if st.deep {
				descendants(n, &cand)
			} else {
				cand = n.children
			}
			var match []*xnode
			for _, c := range cand {
				if st.name == "*" || c.name == st.name {
					match = append(match, c)
				}
			}
			next = append(next, applyPredicate(match, st.pred)...)
		}
		cur = next
	}
	var vals []value.Value
	for _, n := range cur {
		switch {
		case strings.HasPrefix(terminal, "@"):
			if v, ok := n.attrs[terminal[1:]]; ok {
				vals = append(vals, xmlScalar(v))
			}
		default:
			vals = append(vals, xmlScalar(strings.TrimSpace(n.allText())))
		}
	}
	if len(vals) == 0 {
		return Matrix{}, value.ErrNA
	}
	return Matrix{Rows: len(vals), Cols: 1, Data: vals}, value.ErrNone
}

func xmlScalar(s string) value.Value {
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return value.Number(f)
	}
	return value.String(s)
}
