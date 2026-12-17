// Package numfmt formats typed spreadsheet values according to Excel number/date format codes.
package numfmt

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"opengrid/internal/core/value"
)

var excelEpoch = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)

var (
	enMonthsFull  = [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
	enMonthsShort = [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	enDaysFull    = [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	enDaysShort   = [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}

	ruMonthsNom   = [12]string{"январь", "февраль", "март", "апрель", "май", "июнь", "июль", "август", "сентябрь", "октябрь", "ноябрь", "декабрь"}
	ruMonthsGen   = [12]string{"января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"}
	ruMonthsShort = [12]string{"янв", "фев", "мар", "апр", "май", "июн", "июл", "авг", "сен", "окт", "ноя", "дек"}
	ruDaysFull    = [7]string{"воскресенье", "понедельник", "вторник", "среда", "четверг", "пятница", "суббота"}
	ruDaysShort   = [7]string{"вс", "пн", "вт", "ср", "чт", "пт", "сб"}
)

// FormattedCell holds structured display output for a formatted value, including
// Excel-style Accounting split alignment (* repeat fill) and width padding (_x).
type FormattedCell struct {
	Text     string
	Color    string
	HasSplit bool
	Left     string
	Right    string
	FillChar string
	PadLeft  string
	PadRight string
}

// Format renders v using the Excel format string fmtCode (empty or "General" uses default formatting).
func Format(v value.Value, fmtCode string) string {
	text, _ := FormatWithColor(v, fmtCode)
	return text
}

// FormatWithColor renders v using Excel 4-section format codes (pos;neg;zero;text)
// and returns an optional CSS hex color extracted from color tags like [Red] or [Green].
func FormatWithColor(v value.Value, fmtCode string) (string, string) {
	fc := FormatDetailed(v, fmtCode)
	return fc.Text, fc.Color
}

// FormatDetailed renders v using Excel 4-section format codes and preserves structured
// Accounting alignment metadata (*x repeat fill splitting Left/Right and _x width padding).
func FormatDetailed(v value.Value, fmtCode string) FormattedCell {
	code := strings.TrimSpace(fmtCode)
	if code == "" || strings.EqualFold(code, "General") {
		return FormattedCell{Text: v.DisplayString()}
	}
	sections := splitSections(code)

	if v.Kind == value.KindString {
		var textSec string
		hasTextSec := false
		if len(sections) >= 4 {
			textSec = sections[3]
			hasTextSec = true
		} else if len(sections) == 1 {
			sec, _ := extractSectionColor(sections[0])
			if hasTextPlaceholder(tokenizeSection(sec)) {
				textSec = sections[0]
				hasTextSec = true
			}
		}
		if hasTextSec {
			sec, colorHex := extractSectionColor(textSec)
			tokens := tokenizeSection(sec)
			tokens, padLeft, padRight := trimEdgeSkips(tokens)
			return FormattedCell{
				Text:     renderTextSectionTokens(tokens, v.Str),
				Color:    colorHex,
				PadLeft:  padLeft,
				PadRight: padRight,
			}
		}
		return FormattedCell{Text: v.DisplayString()}
	}
	if v.Kind != value.KindNumber {
		return FormattedCell{Text: v.DisplayString()}
	}
	// A lone text section ("@") does not format numbers: Excel shows them as General.
	if len(sections) == 1 && hasTextPlaceholder(tokenizeSection(sections[0])) {
		return FormattedCell{Text: v.DisplayString()}
	}

	section := sections[0]
	n := v.Num
	if idx, ok := pickConditionalSection(sections, v.Num); ok {
		if idx < 0 {
			return FormattedCell{Text: v.DisplayString()}
		}
		section = stripCondition(sections[idx])
	} else {
		switch {
		case n < 0 && len(sections) >= 2:
			section = sections[1]
			n = math.Abs(n)
		case n == 0 && len(sections) >= 3:
			section = sections[2]
		}
	}

	section, colorHex := extractSectionColor(section)
	isRu := detectRussianLocale(section)

	// Duration format [h]:mm or [h]:mm:ss (elapsed hours > 24).
	lowerSec := strings.ToLower(section)
	if strings.Contains(lowerSec, "[h]") || strings.Contains(lowerSec, "[hh]") {
		return FormattedCell{Text: formatElapsedDuration(v.Num, section), Color: colorHex}
	}
	if t, ok := formatElapsedMinSec(v.Num, lowerSec); ok {
		return FormattedCell{Text: t, Color: colorHex}
	}

	// Quick check for date/time, fraction, and scientific formats using existing stripBrackets.
	plainSec := stripBrackets(section)
	if isDateTimeFormat(plainSec) {
		return FormattedCell{Text: formatDateTime(v.Num, plainSec, isRu), Color: colorHex}
	}
	if isFractionFormat(plainSec) {
		return FormattedCell{Text: formatFraction(n, plainSec), Color: colorHex}
	}
	if isScientificFormat(plainSec) {
		return FormattedCell{Text: formatScientific(n, plainSec), Color: colorHex}
	}

	tokens := tokenizeSection(section)
	tokens, padLeft, padRight := trimEdgeSkips(tokens)

	repIdx := -1
	for i, tk := range tokens {
		if tk.kind == fmtTokRepeat {
			repIdx = i
			break
		}
	}
	if repIdx >= 0 {
		fillChar := tokens[repIdx].text
		if fillChar == "" {
			fillChar = " "
		}
		leftToks := tokens[:repIdx]
		rightToks := tokens[repIdx+1:]

		var leftStr, rightStr, qPad string
		switch {
		case hasDigitPlaceholder(rightToks):
			leftStr = renderLiteralTokens(leftToks)
			rightStr, qPad = formatNumberFromTokens(n, rightToks, isRu)
		case hasDigitPlaceholder(leftToks):
			leftStr, qPad = formatNumberFromTokens(n, leftToks, isRu)
			rightStr = renderLiteralTokens(rightToks)
		default:
			leftStr = renderLiteralTokens(leftToks)
			rightStr = renderLiteralTokens(rightToks)
		}

		// Preserve leading spaces intentionally kept inside Left/Right after outer _x trim only when non-empty.
		leftTrim := strings.TrimSpace(leftStr)
		rightTrim := strings.TrimSpace(rightStr)
		var combined string
		switch {
		case leftTrim != "" && rightTrim != "":
			combined = leftTrim + " " + rightTrim
		case leftTrim != "":
			combined = leftTrim
		default:
			combined = rightTrim
		}
		return FormattedCell{
			Text:     combined,
			Color:    colorHex,
			HasSplit: true,
			Left:     leftTrim,
			Right:    rightTrim,
			FillChar: fillChar,
			PadLeft:  padLeft,
			PadRight: qPad + padRight,
		}
	}

	txt, qPad := formatNumberFromTokens(n, tokens, isRu)
	return FormattedCell{
		Text:     txt,
		Color:    colorHex,
		PadLeft:  padLeft,
		PadRight: qPad + padRight,
	}
}

func detectRussianLocale(s string) bool {
	u := strings.ToUpper(s)
	return strings.Contains(u, "-419]") || strings.Contains(u, "-0419]") || strings.Contains(u, "-F800]") && strings.Contains(u, "₽")
}

func splitSections(code string) []string {
	var parts []string
	inQuote := false
	start := 0
	for i := 0; i < len(code); i++ {
		switch code[i] {
		case '"':
			inQuote = !inQuote
		case ';':
			if !inQuote {
				parts = append(parts, code[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, code[start:])
	return parts
}

func extractSectionColor(s string) (string, string) {
	colorMap := map[string]string{
		"red":     "#c50f1f",
		"green":   "#107c41",
		"blue":    "#0063b1",
		"magenta": "#881798",
		"cyan":    "#008272",
		"yellow":  "#9a6700",
		"white":   "#ffffff",
		"black":   "#000000",
	}
	var found string
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '[' {
			end := strings.IndexByte(s[i:], ']')
			if end > 0 {
				inner := strings.ToLower(strings.TrimSpace(s[i+1 : i+end]))
				if hex, ok := colorMap[inner]; ok {
					found = hex
					i += end
					continue
				}
			}
		}
		b.WriteByte(s[i])
	}
	return b.String(), found
}

func stripBrackets(s string) string {
	var b strings.Builder
	inQuote := false
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			inQuote = !inQuote
			b.WriteByte(s[i])
			continue
		}
		if inQuote {
			b.WriteByte(s[i])
			continue
		}
		if s[i] == '[' {
			end := strings.IndexByte(s[i:], ']')
			if end > 0 {
				// Preserve currency tokens like [$₽-419] -> ₽, strip pure locale tags like [$-419]
				inner := s[i+1 : i+end]
				if strings.HasPrefix(inner, "$") {
					sym, _, _ := strings.Cut(inner[1:], "-")
					b.WriteString(sym)
				}
				i += end
				continue
			}
		}
		if s[i] == '_' && i+1 < len(s) {
			b.WriteByte(' ')
			i++
			continue
		}
		if s[i] == '*' && i+1 < len(s) {
			b.WriteByte(' ')
			i++
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func formatElapsedDuration(serial float64, fmtStr string) string {
	neg := serial < 0
	totalSec := int64(math.Round(math.Abs(serial) * 86400))
	hours := totalSec / 3600
	mins := (totalSec % 3600) / 60
	secs := totalSec % 60
	prefix := ""
	if neg {
		prefix = "-"
	}
	if strings.Contains(strings.ToLower(fmtStr), "ss") {
		return fmt.Sprintf("%s%d:%02d:%02d", prefix, hours, mins, secs)
	}
	return fmt.Sprintf("%s%d:%02d", prefix, hours, mins)
}

// formatElapsedMinSec handles "[m]", "[mm]", "[m]:ss", "[s]" and "[ss]" (elapsed minutes/seconds).
func formatElapsedMinSec(serial float64, lowerSec string) (string, bool) {
	neg := serial < 0
	totalSec := int64(math.Round(math.Abs(serial) * 86400))
	prefix := ""
	if neg {
		prefix = "-"
	}
	switch {
	case strings.Contains(lowerSec, "[mm]") || strings.Contains(lowerSec, "[m]"):
		mins := totalSec / 60
		pad := "%d"
		if strings.Contains(lowerSec, "[mm]") {
			pad = "%02d"
		}
		out := prefix + fmt.Sprintf(pad, mins)
		if strings.Contains(lowerSec, "ss") {
			out += fmt.Sprintf(":%02d", totalSec%60)
		}
		return out, true
	case strings.Contains(lowerSec, "[ss]") || strings.Contains(lowerSec, "[s]"):
		pad := "%d"
		if strings.Contains(lowerSec, "[ss]") {
			pad = "%02d"
		}
		return prefix + fmt.Sprintf(pad, totalSec), true
	}
	return "", false
}

func stripQuotedLiterals(s string) string {
	var b strings.Builder
	inQuote := false
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && !inQuote && i+1 < len(s) {
			i++
			continue
		}
		if s[i] == '"' {
			inQuote = !inQuote
			continue
		}
		if !inQuote {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func isScientificFormat(s string) bool {
	u := strings.ToUpper(stripQuotedLiterals(s))
	return strings.Contains(u, "E+") || strings.Contains(u, "E-")
}

func formatScientific(n float64, section string) string {
	u := strings.ToUpper(stripQuotedLiterals(section))
	eIdx := strings.IndexByte(u, 'E')
	decimals := 2
	expDigits := 2
	plus := true
	if eIdx > 0 {
		mant := u[:eIdx]
		if dot := strings.IndexByte(mant, '.'); dot >= 0 {
			decimals = 0
			for i := dot + 1; i < len(mant); i++ {
				if mant[i] == '0' || mant[i] == '#' || mant[i] == '?' {
					decimals++
				}
			}
		} else {
			decimals = 0
		}
		if eIdx+1 < len(u) {
			plus = u[eIdx+1] == '+'
			expDigits = 0
			for _, c := range u[eIdx+2:] {
				if c == '0' || c == '#' || c == '?' {
					expDigits++
				}
			}
			if expDigits == 0 {
				expDigits = 1
			}
		}
	}
	base := strconv.FormatFloat(n, 'e', decimals, 64) // d.ddde+XX
	mant, exp, _ := strings.Cut(base, "e")
	sign := exp[0]
	digits := strings.TrimLeft(exp[1:], "0")
	for len(digits) < expDigits {
		digits = "0" + digits
	}
	out := mant + "E"
	switch {
	case sign == '-':
		out += "-"
	case plus:
		out += "+"
	}
	return out + digits
}

// sectionCond is a "[>=100]"-style condition of a format section.
type sectionCond struct {
	op  string
	arg float64
}

func (c sectionCond) holds(n float64) bool {
	switch c.op {
	case "<":
		return n < c.arg
	case "<=":
		return n <= c.arg
	case ">":
		return n > c.arg
	case ">=":
		return n >= c.arg
	case "<>":
		return n != c.arg
	default:
		return n == c.arg
	}
}

var condRe = regexp.MustCompile(`\[\s*(<=|>=|<>|<|>|=)\s*(-?[0-9.]+(?:[eE][+-]?[0-9]+)?)\s*\]`)

func parseCondition(sec string) (sectionCond, bool) {
	m := condRe.FindStringSubmatch(sec)
	if m == nil {
		return sectionCond{}, false
	}
	f, err := strconv.ParseFloat(m[2], 64)
	if err != nil {
		return sectionCond{}, false
	}
	return sectionCond{op: m[1], arg: f}, true
}

func stripCondition(sec string) string { return condRe.ReplaceAllString(sec, "") }

// pickConditionalSection implements Excel's rule for formats with "[cond]" sections: the first section
// whose condition holds wins; a section without a condition is the "otherwise" branch. ok=false means
// the format has no conditions (default positive/negative/zero rules apply); idx<0 means nothing matched.
func pickConditionalSection(sections []string, n float64) (idx int, ok bool) {
	conds := make([]*sectionCond, len(sections))
	any := false
	for i, sec := range sections {
		if i > 2 {
			break
		}
		if c, has := parseCondition(sec); has {
			cc := c
			conds[i] = &cc
			any = true
		}
	}
	if !any {
		return 0, false
	}
	last := min(len(sections), 3) - 1
	for i := 0; i <= last; i++ {
		switch {
		case conds[i] != nil:
			if conds[i].holds(n) {
				return i, true
			}
		case i == last:
			return i, true
		default:
			// An unconditioned leading section behaves like [>0] (first) or [<0] (second).
			def := sectionCond{op: ">", arg: 0}
			if i == 1 {
				def = sectionCond{op: "<", arg: 0}
			}
			if def.holds(n) {
				return i, true
			}
		}
	}
	return -1, true
}

// IsDateFormat reports whether fmtCode displays numbers as a date or time.
func IsDateFormat(fmtCode string) bool {
	c := strings.TrimSpace(fmtCode)
	if c == "" || strings.EqualFold(c, "general") || c == "@" {
		return false
	}
	return isDateTimeFormat(splitSections(c)[0])
}

func isDateTimeFormat(s string) bool {
	u := strings.ToLower(stripQuotedLiterals(s))
	if strings.ContainsAny(u, "0#?") {
		// Could be mixed or numeric; only date/time if explicit date/time markers appear.
		return strings.Contains(u, "yyyy") || strings.Contains(u, "dd") || strings.Contains(u, "hh") ||
			strings.Contains(u, ":mm") || strings.Contains(u, "mm:") || strings.Contains(u, "am/pm") || strings.Contains(u, "a/p")
	}
	if strings.Contains(u, "am/pm") || strings.Contains(u, "a/p") {
		return true
	}
	for i := 0; i < len(u); i++ {
		switch u[i] {
		case 'y', 'm', 'd', 'h', 's':
			return true
		}
	}
	return false
}

type dtTok struct {
	lit   bool
	text  string
	lower string
}

func formatDateTime(serial float64, fmtStr string, isRu bool) string {
	if serial < 0 {
		return "###"
	}
	// Round total seconds to nearest integer so computed times like 1/1440 format as 01:00, never 00:59.
	totalSec := int64(math.Round(serial * 86400.0))
	t := excelEpoch.Add(time.Duration(totalSec) * time.Second).UTC()

	// Tokenize fmtStr into date/time directives and literal text.
	var toks []dtTok
	use12Hour := false
	hasDayToken := false
	for i := 0; i < len(fmtStr); {
		ch := fmtStr[i]
		if ch == '"' {
			j := i + 1
			for j < len(fmtStr) && fmtStr[j] != '"' {
				j++
			}
			toks = append(toks, dtTok{lit: true, text: fmtStr[i+1 : j]})
			if j < len(fmtStr) {
				j++
			}
			i = j
			continue
		}
		if ch == '\\' && i+1 < len(fmtStr) {
			toks = append(toks, dtTok{lit: true, text: fmtStr[i+1 : i+2]})
			i += 2
			continue
		}
		rem := fmtStr[i:]
		remLow := strings.ToLower(rem)
		if strings.HasPrefix(remLow, "am/pm") {
			use12Hour = true
			toks = append(toks, dtTok{text: rem[:5], lower: "am/pm"})
			i += 5
			continue
		}
		if strings.HasPrefix(remLow, "a/p") {
			use12Hour = true
			toks = append(toks, dtTok{text: rem[:3], lower: "a/p"})
			i += 3
			continue
		}
		lc := byte(strings.ToLower(string(ch))[0])
		if lc == 'y' || lc == 'm' || lc == 'd' || lc == 'h' || lc == 's' {
			j := i + 1
			for j < len(fmtStr) && strings.ToLower(string(fmtStr[j]))[0] == lc {
				j++
			}
			seg := fmtStr[i:j]
			low := strings.ToLower(seg)
			if low == "d" || low == "dd" {
				hasDayToken = true
			}
			toks = append(toks, dtTok{text: seg, lower: low})
			i = j
			continue
		}
		toks = append(toks, dtTok{lit: true, text: string(ch)})
		i++
	}

	// Disambiguate 'm'/'mm' between minutes (adjacent to h/s) and months.
	isMinuteTok := make([]bool, len(toks))
	for i, tk := range toks {
		if tk.lit || (tk.lower != "m" && tk.lower != "mm") {
			continue
		}
		// Look backward for h/hh
		for j := i - 1; j >= 0; j-- {
			if toks[j].lit {
				continue
			}
			if toks[j].lower == "h" || toks[j].lower == "hh" {
				isMinuteTok[i] = true
			}
			break
		}
		// Or look forward for s/ss
		if !isMinuteTok[i] {
			for j := i + 1; j < len(toks); j++ {
				if toks[j].lit {
					continue
				}
				if toks[j].lower == "s" || toks[j].lower == "ss" {
					isMinuteTok[i] = true
				}
				break
			}
		}
	}

	hour := t.Hour()
	isPM := hour >= 12
	dispHour := hour
	if use12Hour {
		dispHour = hour % 12
		if dispHour == 0 {
			dispHour = 12
		}
	}

	var b strings.Builder
	for i, tk := range toks {
		if tk.lit {
			b.WriteString(tk.text)
			continue
		}
		switch tk.lower {
		case "yyyy", "yyy":
			fmt.Fprintf(&b, "%04d", t.Year())
		case "yy", "y":
			fmt.Fprintf(&b, "%02d", t.Year()%100)
		case "mmmm":
			mIdx := int(t.Month()) - 1
			if isRu {
				if hasDayToken {
					b.WriteString(ruMonthsGen[mIdx])
				} else {
					b.WriteString(ruMonthsNom[mIdx])
				}
			} else {
				b.WriteString(enMonthsFull[mIdx])
			}
		case "mmm":
			mIdx := int(t.Month()) - 1
			if isRu {
				b.WriteString(ruMonthsShort[mIdx])
			} else {
				b.WriteString(enMonthsShort[mIdx])
			}
		case "mm":
			if isMinuteTok[i] {
				fmt.Fprintf(&b, "%02d", t.Minute())
			} else {
				fmt.Fprintf(&b, "%02d", int(t.Month()))
			}
		case "m":
			if isMinuteTok[i] {
				b.WriteString(strconv.Itoa(t.Minute()))
			} else {
				b.WriteString(strconv.Itoa(int(t.Month())))
			}
		case "dddd":
			wd := int(t.Weekday())
			if isRu {
				b.WriteString(ruDaysFull[wd])
			} else {
				b.WriteString(enDaysFull[wd])
			}
		case "ddd":
			wd := int(t.Weekday())
			if isRu {
				b.WriteString(ruDaysShort[wd])
			} else {
				b.WriteString(enDaysShort[wd])
			}
		case "dd":
			fmt.Fprintf(&b, "%02d", t.Day())
		case "d":
			b.WriteString(strconv.Itoa(t.Day()))
		case "hh":
			fmt.Fprintf(&b, "%02d", dispHour)
		case "h":
			b.WriteString(strconv.Itoa(dispHour))
		case "ss":
			fmt.Fprintf(&b, "%02d", t.Second())
		case "s":
			b.WriteString(strconv.Itoa(t.Second()))
		case "am/pm":
			if tk.text == strings.ToLower(tk.text) {
				if isPM {
					b.WriteString("pm")
				} else {
					b.WriteString("am")
				}
			} else {
				if isPM {
					b.WriteString("PM")
				} else {
					b.WriteString("AM")
				}
			}
		case "a/p":
			if tk.text == strings.ToLower(tk.text) {
				if isPM {
					b.WriteString("p")
				} else {
					b.WriteString("a")
				}
			} else {
				if isPM {
					b.WriteString("P")
				} else {
					b.WriteString("A")
				}
			}
		default:
			b.WriteString(tk.text)
		}
	}
	return b.String()
}

func isFractionFormat(s string) bool {
	u := stripQuotedLiterals(s)
	slash := strings.IndexByte(u, '/')
	if slash < 0 {
		return false
	}
	left := u[:slash]
	right := u[slash+1:]
	return strings.ContainsAny(left, "?#0") && strings.ContainsAny(right, "?#0123456789")
}

func formatFraction(n float64, section string) string {
	u := stripQuotedLiterals(section)
	slash := strings.IndexByte(u, '/')
	left := u[:slash]
	right := u[slash+1:]

	// Determine whether whole integer part is shown (e.g. "# ?/?" vs "?/?").
	hasWhole := strings.Contains(strings.TrimSpace(left), " ")

	// Determine denominator constraint: fixed numeric denominator (e.g. "/8") or max digits (e.g. "/?" -> 9, "/??" -> 99).
	fixedDen := 0
	qCount := 0
	var fixedBuf strings.Builder
	for i := 0; i < len(right); i++ {
		ch := right[i]
		if ch == '?' || ch == '#' {
			qCount++
		} else if ch >= '0' && ch <= '9' {
			fixedBuf.WriteByte(ch)
		}
	}
	if fixedBuf.Len() > 0 && qCount == 0 {
		if d, err := strconv.Atoi(fixedBuf.String()); err == nil && d > 0 {
			fixedDen = d
		}
	}
	maxDen := 9
	if qCount == 2 {
		maxDen = 99
	} else if qCount >= 3 {
		maxDen = 999
	}

	neg := n < 0
	absVal := math.Abs(n)
	whole := int64(0)
	frac := absVal
	if hasWhole {
		whole = int64(math.Floor(absVal))
		frac = absVal - float64(whole)
	}

	bestNum, bestDen := 0, 1
	if fixedDen > 0 {
		bestDen = fixedDen
		bestNum = int(math.Round(frac * float64(fixedDen)))
	} else {
		bestErr := math.MaxFloat64
		for d := 1; d <= maxDen; d++ {
			num := int(math.Round(frac * float64(d)))
			err := math.Abs(frac - float64(num)/float64(d))
			if err < bestErr-1e-12 {
				bestErr = err
				bestNum = num
				bestDen = d
			}
		}
	}
	if hasWhole && bestNum == bestDen {
		whole++
		bestNum = 0
	}

	sign := ""
	if neg && (whole > 0 || bestNum > 0) {
		sign = "-"
	}
	if hasWhole {
		if bestNum == 0 {
			return fmt.Sprintf("%s%d", sign, whole)
		}
		if whole == 0 {
			return fmt.Sprintf("%s%d/%d", sign, bestNum, bestDen)
		}
		return fmt.Sprintf("%s%d %d/%d", sign, whole, bestNum, bestDen)
	}
	return fmt.Sprintf("%s%d/%d", sign, bestNum, bestDen)
}

type fmtTokKind uint8

const (
	fmtTokRaw fmtTokKind = iota
	fmtTokLit
	fmtTokSkip
	fmtTokRepeat
)

type fmtToken struct {
	kind fmtTokKind
	text string
}

// tokenizeSection parses one Excel format section into typed tokens, preserving
// currency symbols inside [$sym-locale], quoted literals, backslash escapes,
// _x width-skips, and *x repeat-fills.
func tokenizeSection(s string) []fmtToken {
	var out []fmtToken
	inQuote := false
	for i := 0; i < len(s); {
		ch := s[i]
		if ch == '"' {
			inQuote = !inQuote
			i++
			continue
		}
		if inQuote {
			r, sz := utf8.DecodeRuneInString(s[i:])
			out = append(out, fmtToken{kind: fmtTokLit, text: string(r)})
			i += sz
			continue
		}
		if ch == '\\' && i+1 < len(s) {
			r, sz := utf8.DecodeRuneInString(s[i+1:])
			out = append(out, fmtToken{kind: fmtTokLit, text: string(r)})
			i += 1 + sz
			continue
		}
		if ch == '[' {
			if end := strings.IndexByte(s[i:], ']'); end > 0 {
				inner := s[i+1 : i+end]
				if strings.HasPrefix(inner, "$") {
					sym, _, _ := strings.Cut(inner[1:], "-")
					if sym != "" {
						out = append(out, fmtToken{kind: fmtTokLit, text: sym})
					}
				}
				i += end + 1
				continue
			}
		}
		if ch == '_' && i+1 < len(s) {
			r, sz := utf8.DecodeRuneInString(s[i+1:])
			out = append(out, fmtToken{kind: fmtTokSkip, text: string(r)})
			i += 1 + sz
			continue
		}
		if ch == '*' && i+1 < len(s) {
			r, sz := utf8.DecodeRuneInString(s[i+1:])
			out = append(out, fmtToken{kind: fmtTokRepeat, text: string(r)})
			i += 1 + sz
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		out = append(out, fmtToken{kind: fmtTokRaw, text: string(r)})
		i += sz
	}
	return out
}

func trimEdgeSkips(tokens []fmtToken) (trimmed []fmtToken, padLeft, padRight string) {
	start := 0
	for start < len(tokens) && tokens[start].kind == fmtTokSkip {
		padLeft += tokens[start].text
		start++
	}
	end := len(tokens)
	for end > start && tokens[end-1].kind == fmtTokSkip {
		end--
	}
	for i := end; i < len(tokens); i++ {
		padRight += tokens[i].text
	}
	return tokens[start:end], padLeft, padRight
}

func hasDigitPlaceholder(tokens []fmtToken) bool {
	for _, tk := range tokens {
		if tk.kind == fmtTokRaw && (tk.text == "0" || tk.text == "#" || tk.text == "?") {
			return true
		}
	}
	return false
}

func renderLiteralTokens(tokens []fmtToken) string {
	var b strings.Builder
	for _, tk := range tokens {
		switch tk.kind {
		case fmtTokSkip:
			b.WriteByte(' ')
		case fmtTokRepeat:
			b.WriteByte(' ')
		default:
			b.WriteString(tk.text)
		}
	}
	return b.String()
}

func hasTextPlaceholder(tokens []fmtToken) bool {
	for _, tk := range tokens {
		if tk.kind == fmtTokRaw && tk.text == "@" {
			return true
		}
	}
	return false
}

func renderTextSectionTokens(tokens []fmtToken, text string) string {
	var b strings.Builder
	for _, tk := range tokens {
		switch tk.kind {
		case fmtTokSkip, fmtTokRepeat:
			b.WriteByte(' ')
		case fmtTokRaw:
			if tk.text == "@" {
				b.WriteString(text)
			} else {
				b.WriteString(tk.text)
			}
		default:
			b.WriteString(tk.text)
		}
	}
	return b.String()
}

func formatNumberFromTokens(n float64, tokens []fmtToken, isRu bool) (string, string) {
	hasPercent := false
	firstDigit, lastDigit := -1, -1
	for i, tk := range tokens {
		if tk.kind == fmtTokRaw {
			if tk.text == "%" {
				hasPercent = true
			}
			if tk.text == "0" || tk.text == "#" || tk.text == "?" {
				if firstDigit < 0 {
					firstDigit = i
				}
				lastDigit = i
			}
		}
	}
	if hasPercent {
		n *= 100
	}
	if firstDigit < 0 {
		return renderLiteralTokens(tokens), ""
	}

	// Count trailing scaling commas immediately after lastDigit (e.g. #,##0,,"M" divides by 10^6).
	scaleCommas := 0
	suffixStart := lastDigit + 1
	for suffixStart < len(tokens) && tokens[suffixStart].kind == fmtTokRaw && tokens[suffixStart].text == "," {
		scaleCommas++
		suffixStart++
	}
	if scaleCommas > 0 {
		n /= math.Pow10(scaleCommas * 3)
	}

	prefix := renderLiteralTokens(tokens[:firstDigit])
	var patternB strings.Builder
	for i := firstDigit; i <= lastDigit; i++ {
		if tokens[i].kind == fmtTokSkip {
			patternB.WriteByte(' ')
		} else {
			patternB.WriteString(tokens[i].text)
		}
	}
	pattern := patternB.String()
	suffix := renderLiteralTokens(tokens[suffixStart:])

	// Special zero/dash Accounting placeholder pattern like "-"?? or # with no '0' placeholders.
	if n == 0 && !strings.Contains(pattern, "0") && !strings.Contains(pattern, "#") && strings.Contains(pattern, "?") {
		qCount := strings.Count(pattern, "?")
		qPad := strings.Repeat("0", qCount)
		return prefix + suffix, qPad
	}

	useGrouping := strings.Contains(pattern, ",") || strings.Contains(pattern, " ")
	intPat, fracPat, hasDot := strings.Cut(pattern, ".")

	minIntZeros := 0
	for i := 0; i < len(intPat); i++ {
		if intPat[i] == '0' {
			minIntZeros++
		}
	}

	maxDec := 0
	minDec := 0
	if hasDot {
		for i := 0; i < len(fracPat); i++ {
			switch fracPat[i] {
			case '0':
				maxDec++
				minDec = maxDec
			case '#', '?':
				maxDec++
			}
		}
	}

	neg := n < 0
	rounded := value.ExcelRound(math.Abs(n), maxDec)
	if rounded == 0 {
		neg = false
	}
	formatted := limitSignificant(strconv.FormatFloat(rounded, 'f', maxDec, 64), 15)

	intPart, fracPart, hasFrac := strings.Cut(formatted, ".")
	// Apply zero-padding for formats like "00", "000" (e.g. TEXT(5, "00") -> "05").
	if minIntZeros > len(intPart) {
		intPart = strings.Repeat("0", minIntZeros-len(intPart)) + intPart
	} else if minIntZeros == 0 && intPart == "0" && strings.Contains(intPat, "#") && !strings.Contains(intPat, "0") && (hasFrac || rounded == 0) {
		intPart = ""
	}
	// Trim optional trailing decimal '#' zeros beyond minDec.
	if hasFrac && maxDec > minDec {
		for len(fracPart) > minDec && fracPart[len(fracPart)-1] == '0' {
			fracPart = fracPart[:len(fracPart)-1]
		}
		if fracPart == "" {
			hasFrac = false
		}
	}

	thousandsSep := byte(',')
	decSep := byte('.')
	if isRu {
		thousandsSep = ' '
		decSep = ','
	} else if strings.Contains(intPat, " ") && !strings.Contains(intPat, ",") {
		thousandsSep = ' '
	}

	if embeddedLiterals(tokens[firstDigit:lastDigit+1]) && !hasDot {
		intPart = applyIntTemplate(intPart, tokens[firstDigit:lastDigit+1])
		useGrouping = false
	}
	if useGrouping && len(intPart) > 3 {
		intPart = insertGrouping(intPart, thousandsSep)
	}

	var numOut strings.Builder
	numOut.WriteString(intPart)
	if hasFrac {
		numOut.WriteByte(decSep)
		numOut.WriteString(fracPart)
	} else if hasDot {
		numOut.WriteByte(decSep) // Excel keeps the decimal point: TEXT(12,"0.##") is "12."
	}

	sign := ""
	if neg && !strings.HasPrefix(strings.TrimSpace(prefix), "-") && !strings.Contains(prefix, "(") {
		sign = "-"
	}
	return fmt.Sprintf("%s%s%s%s", sign, prefix, numOut.String(), suffix), ""
}

// limitSignificant zeroes every digit after the first n significant ones (Excel keeps 15).
func limitSignificant(num string, n int) string {
	b := []byte(num)
	seen := 0
	started := false
	for i, c := range b {
		if c < '0' || c > '9' {
			continue
		}
		if c != '0' {
			started = true
		}
		if started {
			seen++
			if seen > n {
				b[i] = '0'
			}
		}
	}
	return string(b)
}

func isDigitPlaceholder(tk fmtToken) bool {
	return tk.kind == fmtTokRaw && (tk.text == "0" || tk.text == "#" || tk.text == "?")
}

// embeddedLiterals reports whether literal text (a dash, parenthesis, quoted text...) sits between digit
// placeholders, as in "(###) ###-####" or "00\-00".
func embeddedLiterals(tokens []fmtToken) bool {
	for _, tk := range tokens {
		if isDigitPlaceholder(tk) || (tk.kind == fmtTokRaw && (tk.text == "," || tk.text == "." || tk.text == " ")) {
			continue
		}
		return true
	}
	return false
}

// applyIntTemplate pours the digits of intPart into the integer template from the right; surplus digits
// go in front of it (Excel: 5551234567 with "(###) ###-####" is "(555) 123-4567").
func applyIntTemplate(intPart string, tokens []fmtToken) string {
	digits := []byte(intPart)
	var out []string
	for i := len(tokens) - 1; i >= 0; i-- {
		tk := tokens[i]
		switch {
		case isDigitPlaceholder(tk):
			switch {
			case len(digits) > 0:
				out = append(out, string(digits[len(digits)-1]))
				digits = digits[:len(digits)-1]
			case tk.text == "0":
				out = append(out, "0")
			case tk.text == "?":
				out = append(out, " ")
			}
		case tk.kind == fmtTokRaw && tk.text == ",":
		case tk.kind == fmtTokSkip:
			out = append(out, " ")
		default:
			out = append(out, tk.text)
		}
	}
	var b strings.Builder
	b.Write(digits)
	for i := len(out) - 1; i >= 0; i-- {
		b.WriteString(out[i])
	}
	return b.String()
}

func insertGrouping(intPart string, sep byte) string {
	var b strings.Builder
	rem := len(intPart) % 3
	if rem > 0 {
		b.WriteString(intPart[:rem])
	}
	for i := rem; i < len(intPart); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(sep)
		}
		b.WriteString(intPart[i : i+3])
	}
	return b.String()
}
