package analysis

import (
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Flash Fill: learn a string transformation from a few (source columns -> output) examples
// and apply it to the remaining rows. The program space is a concatenation of parts, where
// each part is either a constant string or a slice of one source column (whole text, text
// before/after a separator, or the N-th word) with an optional case change. The search is a
// beam search that consumes all example outputs in lockstep, so a program found is consistent
// with every example. Ties are broken by a cost model that prefers few parts, reading words in
// order and not reusing the same piece of the source twice.

// FlashFillExample is one row with a known output.
type FlashFillExample struct {
	Sources []string
	Output  string
}

type ffKind uint8

const (
	ffWhole ffKind = iota
	ffBeforeFirst
	ffBeforeLast
	ffAfterFirst
	ffAfterLast
	ffToken
)

type ffCase uint8

const (
	ffKeep ffCase = iota
	ffUpper
	ffLower
	ffTitle
	ffInitial
)

type ffPart struct {
	isConst bool
	text    string // constant text
	col     int
	kind    ffKind
	sep     string
	tok     int // token index; negative counts from the end
	cas     ffCase
}

// FlashFillProgram is a learned transformation.
type FlashFillProgram struct {
	parts []ffPart
}

// Apply runs the program on one row of sources. ok=false when the row lacks a needed piece
// (e.g. there is no third word); such rows are left empty, as Excel does.
func (p FlashFillProgram) Apply(sources []string) (string, bool) {
	var b strings.Builder
	for _, part := range p.parts {
		if part.isConst {
			b.WriteString(part.text)
			continue
		}
		s, _, ok := part.eval(sources)
		if !ok {
			return "", false
		}
		b.WriteString(s)
	}
	return b.String(), true
}

type ffWord struct {
	text       string
	start, end int
}

// ffTokens splits s into maximal runs of letters and digits.
func ffTokens(s string) []ffWord {
	var out []ffWord
	start := -1
	for i, r := range s {
		alnum := unicode.IsLetter(r) || unicode.IsDigit(r)
		if alnum && start < 0 {
			start = i
		} else if !alnum && start >= 0 {
			out = append(out, ffWord{s[start:i], start, i})
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, ffWord{s[start:], start, len(s)})
	}
	return out
}

// eval returns the part's text and the byte offset in the source where it starts.
func (p ffPart) eval(sources []string) (string, int, bool) {
	if p.col < 0 || p.col >= len(sources) {
		return "", 0, false
	}
	src := sources[p.col]
	var s string
	start := 0
	switch p.kind {
	case ffWhole:
		s = src
	case ffBeforeFirst, ffBeforeLast:
		i := strings.Index(src, p.sep)
		if p.kind == ffBeforeLast {
			i = strings.LastIndex(src, p.sep)
		}
		if i < 0 {
			return "", 0, false
		}
		s = src[:i]
	case ffAfterFirst, ffAfterLast:
		i := strings.Index(src, p.sep)
		if p.kind == ffAfterLast {
			i = strings.LastIndex(src, p.sep)
		}
		if i < 0 {
			return "", 0, false
		}
		start = i + len(p.sep)
		s = src[start:]
	case ffToken:
		toks := ffTokens(src)
		idx := p.tok
		if idx < 0 {
			idx += len(toks)
		}
		if idx < 0 || idx >= len(toks) {
			return "", 0, false
		}
		s, start = toks[idx].text, toks[idx].start
	}
	s = ffApplyCase(s, p.cas)
	return s, start, true
}

func ffApplyCase(s string, c ffCase) string {
	switch c {
	case ffUpper:
		return strings.ToUpper(s)
	case ffLower:
		return strings.ToLower(s)
	case ffTitle:
		r, n := utf8.DecodeRuneInString(s)
		if n == 0 {
			return s
		}
		return string(unicode.ToUpper(r)) + strings.ToLower(s[n:])
	case ffInitial:
		r, n := utf8.DecodeRuneInString(s)
		if n == 0 {
			return ""
		}
		return string(unicode.ToUpper(r))
	}
	return s
}

// ffAtom is a candidate non-constant part with its precomputed outputs per example.
type ffAtom struct {
	part ffPart
	vals []string
	cost float64
	// span of the source (column, byte range) used on the first example, for the
	// "don't reuse / read in order" heuristics.
	spanStart, spanEnd int
}

type ffState struct {
	pos   []int
	parts []ffPart
	cost  float64
	spans map[int][][2]int // col -> used spans (first example)
	last  map[int]int      // col -> start of the last span used
}

const ffBeamWidth = 40

// LearnFlashFill finds the cheapest program consistent with all examples.
func LearnFlashFill(examples []FlashFillExample) (FlashFillProgram, bool) {
	if len(examples) == 0 {
		return FlashFillProgram{}, false
	}
	for _, ex := range examples {
		if ex.Output == "" {
			return FlashFillProgram{}, false
		}
	}
	atoms := ffCandidateAtoms(examples)

	total := 0
	for _, ex := range examples {
		total += len(ex.Output)
	}
	// Buckets by the sum of positions: every step advances every example by at least one byte.
	buckets := make([]map[string][]*ffState, total+1)
	keyOf := func(pos []int) string {
		var b strings.Builder
		for _, p := range pos {
			b.WriteString(strconv.Itoa(p))
			b.WriteByte(',')
		}
		return b.String()
	}
	push := func(st *ffState) {
		sum := 0
		for _, p := range st.pos {
			sum += p
		}
		if buckets[sum] == nil {
			buckets[sum] = map[string][]*ffState{}
		}
		k := keyOf(st.pos)
		buckets[sum][k] = append(buckets[sum][k], st)
	}
	push(&ffState{pos: make([]int, len(examples)), spans: map[int][][2]int{}, last: map[int]int{}})

	var best *ffState
	for sum := 0; sum <= total; sum++ {
		bucket := buckets[sum]
		if bucket == nil {
			continue
		}
		keys := make([]string, 0, len(bucket))
		for k := range bucket {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			states := bucket[k]
			sort.SliceStable(states, func(i, j int) bool { return states[i].cost < states[j].cost })
			if len(states) > ffBeamWidth {
				states = states[:ffBeamWidth]
			}
			for _, st := range states {
				if sum == total {
					if best == nil || st.cost < best.cost {
						best = st
					}
					continue
				}
				ffExpand(st, examples, atoms, push)
			}
		}
	}
	if best == nil {
		return FlashFillProgram{}, false
	}
	prog := FlashFillProgram{parts: best.parts}
	for _, ex := range examples {
		if got, ok := prog.Apply(ex.Sources); !ok || got != ex.Output {
			return FlashFillProgram{}, false
		}
	}
	return prog, true
}

func ffExpand(st *ffState, examples []FlashFillExample, atoms []ffAtom, push func(*ffState)) {
	// Constant: the next rune must be the same in every example.
	r0, n0 := utf8.DecodeRuneInString(examples[0].Output[st.pos[0]:])
	sameRune := n0 > 0
	for i := 1; i < len(examples) && sameRune; i++ {
		r, n := utf8.DecodeRuneInString(examples[i].Output[st.pos[i]:])
		sameRune = n > 0 && r == r0
	}
	if sameRune {
		ns := st.clone()
		ch := string(r0)
		for i := range ns.pos {
			ns.pos[i] += len(ch)
		}
		if k := len(ns.parts); k > 0 && ns.parts[k-1].isConst {
			ns.parts[k-1].text += ch
			ns.cost += 2.0 // each constant char must cost more than any one-char source slice
		} else {
			ns.parts = append(ns.parts, ffPart{isConst: true, text: ch})
			ns.cost += 2.0
		}
		push(ns)
	}

	for ai := range atoms {
		a := &atoms[ai]
		fits := true
		for i, ex := range examples {
			if !strings.HasPrefix(ex.Output[st.pos[i]:], a.vals[i]) {
				fits = false
				break
			}
		}
		if !fits {
			continue
		}
		ns := st.clone()
		for i := range ns.pos {
			ns.pos[i] += len(a.vals[i])
		}
		ns.parts = append(ns.parts, a.part)
		cost := a.cost
		col := a.part.col
		for _, sp := range ns.spans[col] {
			if a.spanStart < sp[1] && sp[0] < a.spanEnd {
				cost += 0.6 // reusing the same piece of the source
				break
			}
		}
		if last, ok := ns.last[col]; ok && a.spanStart < last {
			cost += 0.4 // reading the source out of order
		}
		ns.spans[col] = append(ns.spans[col], [2]int{a.spanStart, a.spanEnd})
		ns.last[col] = a.spanStart
		ns.cost += cost
		push(ns)
	}
}

func (st *ffState) clone() *ffState {
	ns := &ffState{
		pos:   append([]int(nil), st.pos...),
		parts: append([]ffPart(nil), st.parts...),
		cost:  st.cost,
		spans: make(map[int][][2]int, len(st.spans)),
		last:  make(map[int]int, len(st.last)),
	}
	for k, v := range st.spans {
		ns.spans[k] = append([][2]int(nil), v...)
	}
	for k, v := range st.last {
		ns.last[k] = v
	}
	return ns
}

// ffCandidateAtoms enumerates every source slice that is defined and non-empty on all examples.
func ffCandidateAtoms(examples []FlashFillExample) []ffAtom {
	nCols := 0
	for _, ex := range examples {
		if len(ex.Sources) > nCols {
			nCols = len(ex.Sources)
		}
	}
	var parts []ffPart
	cases := []ffCase{ffKeep, ffUpper, ffLower, ffTitle, ffInitial}
	for c := 0; c < nCols; c++ {
		seps := map[string]bool{}
		maxTok := 0
		for _, ex := range examples {
			if c >= len(ex.Sources) {
				continue
			}
			for _, r := range ex.Sources[c] {
				if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
					seps[string(r)] = true
				}
			}
			if n := len(ffTokens(ex.Sources[c])); n > maxTok {
				maxTok = n
			}
		}
		if maxTok > 12 {
			maxTok = 12
		}
		sepList := make([]string, 0, len(seps))
		for s := range seps {
			sepList = append(sepList, s)
		}
		sort.Strings(sepList)
		for _, cas := range cases {
			parts = append(parts, ffPart{col: c, kind: ffWhole, cas: cas})
			for _, s := range sepList {
				for _, k := range []ffKind{ffBeforeFirst, ffBeforeLast, ffAfterFirst, ffAfterLast} {
					parts = append(parts, ffPart{col: c, kind: k, sep: s, cas: cas})
				}
			}
			for t := 0; t < maxTok; t++ {
				parts = append(parts, ffPart{col: c, kind: ffToken, tok: t, cas: cas})
				parts = append(parts, ffPart{col: c, kind: ffToken, tok: -(t + 1), cas: cas})
			}
		}
	}

	var atoms []ffAtom
	for _, p := range parts {
		vals := make([]string, len(examples))
		ok := true
		spanStart, spanEnd := 0, 0
		for i, ex := range examples {
			s, start, good := p.eval(ex.Sources)
			if !good || s == "" {
				ok = false
				break
			}
			vals[i] = s
			if i == 0 {
				raw := p
				raw.cas = ffKeep
				rs, _, _ := raw.eval(ex.Sources)
				spanStart, spanEnd = start, start+len(rs)
			}
		}
		if !ok {
			continue
		}
		cost := 1.0
		switch p.kind {
		case ffBeforeFirst, ffBeforeLast, ffAfterFirst, ffAfterLast:
			cost += 0.15
		case ffToken:
			cost += 0.25
			if p.tok < 0 {
				cost += 0.05
			}
		}
		if p.cas != ffKeep {
			cost += 0.2
		}
		atoms = append(atoms, ffAtom{part: p, vals: vals, cost: cost, spanStart: spanStart, spanEnd: spanEnd})
	}
	return atoms
}
