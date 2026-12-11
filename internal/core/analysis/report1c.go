package analysis

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// Report1COptions controls how a 1C printed report is turned into a flat table.
type Report1COptions struct {
	DropTotals    bool // remove "Итого" / "Всего" rows
	DropEmptyCols bool // remove columns without data (1C layouts have many spacer columns)
	ConvertText   bool // "1 234,56" and "01.03.2025" stored as text become numbers and dates
}

// Report1CTable is the flat table extracted from a report sheet.
type Report1CTable struct {
	Rows          [][]value.Value // row 0 is the header
	NumFmts       []string        // per output column: "" | "@" | "dd.mm.yyyy" | "#,##0.00"
	Title         string          // first text above the header (report name, period)
	HeaderRow     int32           // 0-based source row of the (first) header line
	HeaderLines   int
	TotalsDropped int
	Converted     int // text cells turned into numbers or dates
}

const report1CMaxRows = 200_000

// Normalize1CReport finds the header, data and total rows of a report saved from 1C
// (or any "printed" report with a title area, merged multi-line headers and totals)
// and returns a flat table: one header line, one record per row.
func Normalize1CReport(sh *workbook.Sheet, opts Report1COptions) (Report1CTable, error) {
	bounds, ok := sh.Grid.UsedBounds()
	if !ok {
		return Report1CTable{}, fmt.Errorf("лист пустой")
	}
	if bounds.End.Row-bounds.Start.Row+1 > report1CMaxRows {
		return Report1CTable{}, fmt.Errorf("слишком большой отчёт: больше %d строк", report1CMaxRows)
	}
	c0, c1 := bounds.Start.Col, bounds.End.Col
	width := int(c1 - c0 + 1)

	cell := func(r, c int32) value.Value { return sh.ValueAt(coord.CellRef{Row: r, Col: c}) }

	// Header: among the first rows, the text-only row with the most filled cells.
	// Merged header cells are spread over their whole span first.
	headerAt := func(r int32) []string {
		out := make([]string, width)
		for c := c0; c <= c1; c++ {
			ref := coord.CellRef{Row: r, Col: c}
			v := cell(r, c)
			if m, ok := sh.FindMerge(ref); ok && v.IsEmpty() {
				v = cell(m.Start.Row, m.Start.Col)
			}
			out[c-c0] = strings.TrimSpace(v.DisplayString())
		}
		return out
	}
	textOnly := func(r int32) (filled int, ok bool) {
		for c := c0; c <= c1; c++ {
			v := cell(r, c)
			switch {
			case v.IsEmpty():
			case v.Kind == value.KindString && !looksNumeric(v.Str):
				if strings.TrimSpace(v.Str) != "" {
					filled++
				}
			default:
				return 0, false
			}
		}
		return filled, true
	}
	scanTo := min(bounds.End.Row, bounds.Start.Row+40)
	header, best := int32(-1), 1
	for r := bounds.Start.Row; r <= scanTo; r++ {
		if n, ok := textOnly(r); ok && n > best {
			header, best = r, n
		}
	}
	if header < 0 {
		return Report1CTable{}, fmt.Errorf("не найдена строка заголовков: нужна строка хотя бы с двумя подписями столбцов")
	}

	// Multi-line header: the next text-only line joins while the line above has merged
	// group captions ("Сальдо на начало" over "Дебет | Кредит").
	// The fullest line may be the lower line of a two-level header: climb up over
	// group captions that are merged across columns or merged down into it.
	for header > bounds.Start.Row && header-1 >= bounds.Start.Row {
		prev := header - 1
		n, ok := textOnly(prev)
		// A report title (one caption over the whole table) is not part of the header.
		groupCaption := hasMergeInto(sh, prev, header, c0, c1) || (n >= 2 && hasWideMerge(sh, prev, c0, c1))
		if !ok || !groupCaption {
			break
		}
		header = prev
	}
	lines := [][]string{}
	last := header
	for r := header; r <= bounds.End.Row && len(lines) < 3; r++ {
		if r > header && !hasWideMerge(sh, r-1, c0, c1) && !hasMergeInto(sh, r-1, r, c0, c1) {
			break
		}
		if n, ok := textOnly(r); !ok || n < 1 || (r > header && n < 2) {
			break
		}
		lines = append(lines, headerAt(r))
		last = r
	}
	names := make([]string, width)
	for c := range width {
		var parts []string
		for _, ln := range lines {
			if s := ln[c]; s != "" && (len(parts) == 0 || parts[len(parts)-1] != s) {
				parts = append(parts, s)
			}
		}
		names[c] = strings.Join(parts, " / ")
	}

	first := last + 1
	// 1C often prints column numbers "1 2 3 …" right under the header.
	if first <= bounds.End.Row && isColumnNumberRow(sh, first, c0, c1) {
		first++
	}

	t := Report1CTable{HeaderRow: header, HeaderLines: len(lines)}
	for r := bounds.Start.Row; r < header && t.Title == ""; r++ {
		for c := c0; c <= c1; c++ {
			if s := strings.TrimSpace(cell(r, c).DisplayString()); s != "" {
				t.Title = s
				break
			}
		}
	}

	codeCol := make([]bool, width)
	for c, n := range names {
		codeCol[c] = isCodeHeader(n)
	}

	var data [][]value.Value
	dateHits := make([]int, width)
	for r := first; r <= bounds.End.Row; r++ {
		row := make([]value.Value, width)
		empty := true
		for c := c0; c <= c1; c++ {
			v := cell(r, c)
			if v.Kind == value.KindString && strings.TrimSpace(v.Str) == "" {
				v = value.Empty()
			}
			if !v.IsEmpty() {
				empty = false
			}
			row[c-c0] = v
		}
		if empty {
			continue
		}
		if isTotalsRow(row) {
			if opts.DropTotals {
				t.TotalsDropped++
				continue
			}
		}
		if opts.ConvertText {
			for c, v := range row {
				if v.Kind != value.KindString || codeCol[c] {
					continue
				}
				if nv, isDate, ok := textToValue(v.Str); ok {
					row[c] = nv
					t.Converted++
					if isDate {
						dateHits[c]++
					}
				}
			}
		}
		data = append(data, row)
	}
	if len(data) == 0 {
		return Report1CTable{}, fmt.Errorf("под заголовком нет строк с данными")
	}

	// Columns to keep.
	keep := make([]int, 0, width)
	for c := range width {
		if !opts.DropEmptyCols {
			keep = append(keep, c)
			continue
		}
		for _, row := range data {
			if !row[c].IsEmpty() {
				keep = append(keep, c)
				break
			}
		}
	}

	used := map[string]int{}
	hdr := make([]value.Value, len(keep))
	for i, c := range keep {
		n := names[c]
		if n == "" {
			n = fmt.Sprintf("Столбец %d", i+1)
		}
		used[n]++
		if k := used[n]; k > 1 {
			n = fmt.Sprintf("%s %d", n, k)
		}
		hdr[i] = value.String(n)
	}
	t.Rows = append(t.Rows, hdr)
	for _, row := range data {
		out := make([]value.Value, len(keep))
		for i, c := range keep {
			out[i] = row[c]
		}
		t.Rows = append(t.Rows, out)
	}
	t.NumFmts = make([]string, len(keep))
	for i, c := range keep {
		t.NumFmts[i] = columnFormat(data, c, codeCol[c], dateHits[c])
	}
	return t, nil
}

func hasWideMerge(sh *workbook.Sheet, r, c0, c1 int32) bool {
	for _, m := range sh.Merges {
		if m.Start.Row <= r && m.End.Row >= r && m.End.Row == r && m.End.Col > m.Start.Col &&
			m.End.Col >= c0 && m.Start.Col <= c1 {
			return true
		}
	}
	return false
}

// hasMergeInto reports a merge that starts on row a and reaches down to row b.
func hasMergeInto(sh *workbook.Sheet, a, b, c0, c1 int32) bool {
	for _, m := range sh.Merges {
		if m.Start.Row == a && m.End.Row >= b && m.End.Col >= c0 && m.Start.Col <= c1 {
			return true
		}
	}
	return false
}

func isColumnNumberRow(sh *workbook.Sheet, r, c0, c1 int32) bool {
	want := 1.0
	for c := c0; c <= c1; c++ {
		v := sh.ValueAt(coord.CellRef{Row: r, Col: c})
		if v.IsEmpty() {
			continue
		}
		n, ok := numberOf(v)
		if !ok || n != want {
			return false
		}
		want++
	}
	return want > 2
}

func numberOf(v value.Value) (float64, bool) {
	switch v.Kind {
	case value.KindNumber:
		return v.Num, true
	case value.KindString:
		n, err := strconv.ParseFloat(strings.TrimSpace(v.Str), 64)
		return n, err == nil
	default:
		return 0, false
	}
}

var totalsPrefixes = []string{"итого", "итог", "всего", "total", "grand total"}

// isTotalsRow reports whether one of the first filled text cells starts with "Итого" / "Всего".
func isTotalsRow(row []value.Value) bool {
	seen := 0
	for _, v := range row {
		if v.IsEmpty() {
			continue
		}
		seen++
		if seen > 3 {
			return false
		}
		if v.Kind != value.KindString {
			continue
		}
		s := strings.ToLower(strings.TrimSpace(v.Str))
		for _, p := range totalsPrefixes {
			if strings.HasPrefix(s, p) {
				rest := strings.TrimPrefix(s, p)
				if rest == "" || !unicode.IsLetter([]rune(rest)[0]) {
					return true
				}
			}
		}
	}
	return false
}

var codeWords = []string{"инн", "кпп", "бик", "огрн", "код", "счет", "счёт", "номер", "№", "артикул", "телефон", "снилс"}

// isCodeHeader marks columns whose numbers-as-text are identifiers and must stay text.
func isCodeHeader(name string) bool {
	s := strings.ToLower(name)
	for _, w := range codeWords {
		if strings.Contains(s, w) {
			// "Сумма по счёту" is still an amount.
			if strings.Contains(s, "сумм") || strings.Contains(s, "сальдо") || strings.Contains(s, "оборот") {
				return false
			}
			return true
		}
	}
	return false
}

// looksNumeric reports whether text is a number 1C wrote as text ("1 234,56", "-500,00").
func looksNumeric(s string) bool {
	_, ok := parseRuAmount(s)
	return ok
}

// parseRuAmount reads amounts printed by 1C: spaces or NBSP as thousands, comma decimal,
// optional sign or parentheses, optional "руб." / "₽" suffix. Plain integers count too,
// except identifiers (leading zero or 10+ digits).
func parseRuAmount(s string) (float64, bool) {
	t := strings.TrimSpace(s)
	for _, suf := range []string{"руб.", "руб", "р.", "₽"} {
		t = strings.TrimSpace(strings.TrimSuffix(t, suf))
	}
	if t == "" {
		return 0, false
	}
	neg := false
	if strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") {
		neg, t = true, t[1:len(t)-1]
	}
	if strings.HasPrefix(t, "-") || strings.HasPrefix(t, "−") {
		neg = true
		t = strings.TrimLeft(t, "-−")
	}
	var b strings.Builder
	commas := 0
	for _, r := range t {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == ' ' || r == ' ':
		case r == ',':
			commas++
			b.WriteByte('.')
		default:
			// A dot means "60.01"-like codes or English numbers: not a 1C amount.
			return 0, false
		}
	}
	digits := b.String()
	if digits == "" || commas > 1 || strings.HasPrefix(digits, ".") {
		return 0, false
	}
	if commas == 0 && (len(digits) >= 10 || (len(digits) > 1 && digits[0] == '0')) {
		return 0, false
	}
	n, err := strconv.ParseFloat(digits, 64)
	if err != nil {
		return 0, false
	}
	if neg {
		n = -n
	}
	return n, true
}

// textToValue converts amounts and dd.mm.yyyy dates stored as text.
func textToValue(s string) (v value.Value, isDate, ok bool) {
	if n, ok := parseRuAmount(s); ok {
		return value.Number(n), false, true
	}
	t := strings.TrimSpace(s)
	if len(t) >= 8 && strings.Count(t, ".") == 2 && t[0] >= '0' && t[0] <= '9' {
		if p := value.ParseUserInput(t); p.IsDate {
			return p.Value, true, true
		}
	}
	return value.Value{}, false, false
}

func columnFormat(data [][]value.Value, c int, code bool, dates int) string {
	if code {
		return "@"
	}
	nums, fractional := 0, false
	for _, row := range data {
		v := row[c]
		if v.Kind != value.KindNumber {
			continue
		}
		nums++
		if v.Num != math.Trunc(v.Num) {
			fractional = true
		}
	}
	switch {
	case nums > 0 && dates == nums:
		return "dd.mm.yyyy"
	case fractional:
		return "#,##0.00"
	default:
		return ""
	}
}
