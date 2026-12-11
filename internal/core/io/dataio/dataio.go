// Package dataio flattens JSON, JSON Lines and XML documents into a table:
// one record per row, nested fields as "parent.child" columns.
package dataio

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/charmap"

	"opengrid/internal/core/value"
)

// MaxCells caps the size of an imported table.
const MaxCells = 5_000_000

// Table is a flat table: Headers name the columns of every row.
type Table struct {
	Headers []string
	Rows    [][]value.Value
	Path    string // where the records were found, e.g. "data.items" or "catalog/book"
	// DateCols marks columns whose numbers all came from ISO dates (format them as dates).
	DateCols []bool
}

// table accumulates records keeping columns in first-seen order.
type table struct {
	cols  map[string]int
	names []string
	rows  []map[int]value.Value
	cells int
	nums  []int // numbers per column
	dates []int // of them, converted from dates
}

// record is one flattened item; dates names the keys whose number is a date.
type record struct {
	vals  map[string]value.Value
	order []string
	dates map[string]bool
}

func newRecord() *record {
	return &record{vals: map[string]value.Value{}, dates: map[string]bool{}}
}

func (r *record) set(k string, v value.Value, isDate bool) {
	if _, ok := r.vals[k]; !ok {
		r.order = append(r.order, k)
	}
	r.vals[k] = v
	if isDate {
		r.dates[k] = true
	} else {
		delete(r.dates, k)
	}
}

func newTable() *table { return &table{cols: map[string]int{}} }

func (t *table) add(rec *record) error {
	row := make(map[int]value.Value, len(rec.vals))
	for _, k := range rec.order {
		v := rec.vals[k]
		i, seen := t.cols[k]
		if !seen {
			i = len(t.names)
			t.cols[k] = i
			t.names = append(t.names, k)
			t.nums = append(t.nums, 0)
			t.dates = append(t.dates, 0)
		}
		row[i] = v
		if v.Kind == value.KindNumber {
			t.nums[i]++
			if rec.dates[k] {
				t.dates[i]++
			}
		}
	}
	t.rows = append(t.rows, row)
	t.cells += len(row)
	if t.cells > MaxCells {
		return fmt.Errorf("слишком много данных: больше %d ячеек", MaxCells)
	}
	return nil
}

func (t *table) result(path string) Table {
	out := Table{Headers: t.names, Path: path, Rows: make([][]value.Value, len(t.rows)), DateCols: make([]bool, len(t.names))}
	for i := range t.names {
		out.DateCols[i] = t.nums[i] > 0 && t.dates[i] == t.nums[i]
	}
	for i, r := range t.rows {
		row := make([]value.Value, len(t.names))
		for c := range row {
			if v, ok := r[c]; ok {
				row[c] = v
			} else {
				row[c] = value.Empty()
			}
		}
		out.Rows[i] = row
	}
	return out
}

// ---------- JSON ----------

// ParseJSON reads a JSON document or JSON Lines. The records are the largest array of
// objects found in the document (so {"data": {"items": [...]}} works), or the document
// itself when it is a single object.
func ParseJSON(raw []byte) (Table, error) {
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	doc, err := decodeOrdered(dec)
	if err != nil {
		return Table{}, fmt.Errorf("это не JSON: %w", err)
	}
	// JSON Lines: several top-level values one after another.
	if dec.More() {
		docs := []any{doc}
		for dec.More() {
			next, err := decodeOrdered(dec)
			if err != nil {
				return Table{}, fmt.Errorf("JSON Lines, запись %d: %w", len(docs)+1, err)
			}
			docs = append(docs, next)
		}
		doc = docs
	}

	arr, path := largestArray(doc, "")
	if arr == nil {
		if obj, ok := doc.(*object); ok {
			arr = []any{obj}
		} else {
			return Table{}, fmt.Errorf("в JSON нет списка записей")
		}
	}
	t := newTable()
	for _, item := range arr {
		rec := newRecord()
		flattenJSON(item, "", rec)
		if err := t.add(rec); err != nil {
			return Table{}, err
		}
	}
	if len(t.names) == 0 {
		return Table{}, fmt.Errorf("в JSON нет данных")
	}
	return t.result(path), nil
}

// largestArray finds the array with the most elements, preferring arrays of objects.
func largestArray(v any, path string) ([]any, string) {
	var best []any
	bestPath := ""
	score := func(a []any) int {
		objs := 0
		for _, x := range a {
			if _, ok := x.(*object); ok {
				objs++
			}
		}
		return objs*2 + len(a)
	}
	var walk func(v any, path string, depth int)
	walk = func(v any, path string, depth int) {
		if depth > 8 {
			return
		}
		switch x := v.(type) {
		case []any:
			if best == nil || score(x) > score(best) {
				best, bestPath = x, path
			}
		case *object:
			for _, k := range x.keys {
				walk(x.vals[k], joinPath(path, k), depth+1)
			}
		}
	}
	walk(v, path, 0)
	return best, bestPath
}

func joinPath(a, b string) string {
	if a == "" {
		return b
	}
	return a + "." + b
}

// object is a JSON object that remembers key order.
type object struct {
	keys []string
	vals map[string]any
}

func (o *object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		vb, err := json.Marshal(o.vals[k])
		if err != nil {
			return nil, err
		}
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// decodeOrdered reads one JSON value keeping object key order.
func decodeOrdered(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	return decodeValue(dec, tok, 0)
}

func decodeValue(dec *json.Decoder, tok json.Token, depth int) (any, error) {
	if depth > 200 {
		return nil, fmt.Errorf("слишком глубокая вложенность")
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return tok, nil
	}
	switch d {
	case '{':
		o := &object{vals: map[string]any{}}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			k, _ := kt.(string)
			vt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			v, err := decodeValue(dec, vt, depth+1)
			if err != nil {
				return nil, err
			}
			if _, dup := o.vals[k]; !dup {
				o.keys = append(o.keys, k)
			}
			o.vals[k] = v
		}
		_, err := dec.Token() // '}'
		return o, err
	case '[':
		arr := []any{}
		for dec.More() {
			vt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			v, err := decodeValue(dec, vt, depth+1)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
		_, err := dec.Token() // ']'
		return arr, err
	}
	return nil, fmt.Errorf("неожиданный символ %v", d)
}

func flattenJSON(v any, prefix string, rec *record) {
	key := prefix
	if key == "" {
		key = "Значение"
	}
	switch x := v.(type) {
	case *object:
		for _, k := range x.keys {
			flattenJSON(x.vals[k], joinPath(prefix, k), rec)
		}
	case []any:
		if len(x) == 0 {
			rec.set(key, value.Empty(), false)
			return
		}
		simple := true
		parts := make([]string, 0, len(x))
		for _, e := range x {
			switch s := e.(type) {
			case *object, []any:
				simple = false
			case nil:
				parts = append(parts, "")
			default:
				parts = append(parts, fmt.Sprint(s))
			}
		}
		if simple {
			rec.set(key, value.String(strings.Join(parts, "; ")), false)
			return
		}
		b, _ := json.Marshal(x)
		rec.set(key, value.String(string(b)), false)
	case json.Number:
		if f, err := x.Float64(); err == nil {
			rec.set(key, value.Number(f), false)
		} else {
			rec.set(key, value.String(x.String()), false)
		}
	case bool:
		rec.set(key, value.Bool(x), false)
	case nil:
		rec.set(key, value.Empty(), false)
	case string:
		v, isDate := stringValue(x)
		rec.set(key, v, isDate)
	default:
		rec.set(key, value.String(fmt.Sprint(x)), false)
	}
}

var isoDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// stringValue keeps strings as text (codes with leading zeros stay intact) except ISO dates.
func stringValue(s string) (value.Value, bool) {
	if isoDate.MatchString(s) {
		if p := value.ParseUserInput(s); p.IsDate {
			return p.Value, true
		}
	}
	return value.String(s), false
}

// ---------- XML ----------

type xnode struct {
	name     string
	attrs    []xml.Attr
	children []*xnode
	text     strings.Builder
}

// ParseXML reads an XML document. The records are the most repeated element that has
// attributes or child elements; each record's attributes and nested leaf elements
// become columns.
func ParseXML(raw []byte) (Table, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		switch strings.ToLower(charset) {
		case "windows-1251", "cp1251":
			return charmap.Windows1251.NewDecoder().Reader(input), nil
		case "cp866", "ibm866":
			return charmap.CodePage866.NewDecoder().Reader(input), nil
		case "utf-8", "us-ascii", "":
			return input, nil
		}
		return nil, fmt.Errorf("кодировка %s не поддерживается", charset)
	}
	root := &xnode{}
	stack := []*xnode{root}
	nodes := 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Table{}, fmt.Errorf("это не XML: %w", err)
		}
		switch x := tok.(type) {
		case xml.StartElement:
			nodes++
			if nodes > MaxCells {
				return Table{}, fmt.Errorf("слишком большой XML")
			}
			n := &xnode{name: x.Name.Local, attrs: x.Attr}
			top := stack[len(stack)-1]
			top.children = append(top.children, n)
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			stack[len(stack)-1].text.Write(x)
		}
	}
	if len(root.children) == 0 {
		return Table{}, fmt.Errorf("XML пустой")
	}

	// Find the parent whose same-named children repeat the most.
	var bestParent *xnode
	bestName, bestCount, bestPath := "", 0, ""
	var walk func(n *xnode, path string)
	walk = func(n *xnode, path string) {
		counts := map[string]int{}
		for _, c := range n.children {
			if len(c.children) > 0 || len(c.attrs) > 0 {
				counts[c.name]++
			}
		}
		for name, k := range counts {
			if k > bestCount || (k == bestCount && name < bestName) {
				bestParent, bestName, bestCount, bestPath = n, name, k, joinXPath(path, name)
			}
		}
		for _, c := range n.children {
			walk(c, joinXPath(path, c.name))
		}
	}
	walk(root, "")
	var records []*xnode
	if bestParent == nil {
		records = []*xnode{root.children[0]}
		bestPath = root.children[0].name
	} else {
		for _, c := range bestParent.children {
			if c.name == bestName {
				records = append(records, c)
			}
		}
	}

	t := newTable()
	for _, r := range records {
		rec := newRecord()
		flattenXML(r, "", rec)
		if err := t.add(rec); err != nil {
			return Table{}, err
		}
	}
	if len(t.names) == 0 {
		return Table{}, fmt.Errorf("в XML нет данных")
	}
	return t.result(bestPath), nil
}

func joinXPath(a, b string) string {
	if a == "" {
		return b
	}
	return a + "/" + b
}

func flattenXML(n *xnode, prefix string, rec *record) {
	put := func(k, s string) {
		if k == "" {
			k = n.name
		}
		if old, ok := rec.vals[k]; ok {
			// Repeated leaf elements are joined like JSON arrays of simple values.
			rec.set(k, value.String(old.DisplayString()+"; "+s), false)
			return
		}
		v, isDate := xmlValue(s)
		rec.set(k, v, isDate)
	}
	for _, a := range n.attrs {
		if a.Name.Space == "xmlns" || a.Name.Local == "xmlns" {
			continue
		}
		put(joinPath(prefix, "@"+a.Name.Local), a.Value)
	}
	if len(n.children) == 0 {
		if s := strings.TrimSpace(n.text.String()); s != "" || len(n.attrs) == 0 {
			put(prefix, s)
		}
		return
	}
	for _, c := range n.children {
		flattenXML(c, joinPath(prefix, c.name), rec)
	}
}

// xmlValue: XML has no types, so plain numbers (not codes) become numbers, ISO dates dates.
func xmlValue(s string) (value.Value, bool) {
	if s == "" {
		return value.Empty(), false
	}
	if isoDate.MatchString(s) {
		return stringValue(s)
	}
	if looksPlainNumber(s) {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return value.Number(f), false
		}
	}
	return value.String(s), false
}

func looksPlainNumber(s string) bool {
	u := strings.TrimPrefix(s, "-")
	if u == "" || len(u) > 15 || (len(u) > 1 && u[0] == '0' && u[1] != '.') {
		return false
	}
	dots := 0
	for _, r := range u {
		switch {
		case r == '.':
			dots++
		case r < '0' || r > '9':
			return false
		}
	}
	return dots <= 1 && u[0] != '.' && u[len(u)-1] != '.'
}
