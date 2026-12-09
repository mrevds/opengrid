// Package numfmt formats typed spreadsheet values according to Excel number/date format codes.
package numfmt

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"opengrid/internal/core/value"
)

var excelEpoch = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)

// Format renders v using the Excel format string fmtCode (empty or "General" uses default formatting).
func Format(v value.Value, fmtCode string) string {
	text, _ := FormatWithColor(v, fmtCode)
	return text
}

// FormatWithColor renders v using Excel 4-section format codes (pos;neg;zero;text)
// and returns an optional CSS hex color extracted from color tags like [Red] or [Green].
func FormatWithColor(v value.Value, fmtCode string) (string, string) {
	code := strings.TrimSpace(fmtCode)
	if code == "" || strings.EqualFold(code, "General") {
		return v.DisplayString(), ""
	}
	sections := splitSections(code)

	if v.Kind == value.KindString {
		if len(sections) >= 4 {
			sec, colorHex := extractSectionColor(sections[3])
			clean := strings.ReplaceAll(stripBrackets(sec), `"`, "")
			if strings.Contains(clean, "@") {
				return strings.ReplaceAll(clean, "@", v.Str), colorHex
			}
			return clean, colorHex
		}
		return v.DisplayString(), ""
	}
	if v.Kind != value.KindNumber {
		return v.DisplayString(), ""
	}

	section := sections[0]
	n := v.Num
	switch {
	case n < 0 && len(sections) >= 2:
		section = sections[1]
		n = math.Abs(n)
	case n == 0 && len(sections) >= 3:
		section = sections[2]
	}

	section, colorHex := extractSectionColor(section)

	// Duration format [h]:mm or [h]:mm:ss (elapsed hours > 24).
	lowerSec := strings.ToLower(section)
	if strings.Contains(lowerSec, "[h]") || strings.Contains(lowerSec, "[hh]") {
		return formatElapsedDuration(v.Num, section), colorHex
	}

	section = stripBrackets(section)

	if isDateTimeFormat(section) {
		return formatDateTime(v.Num, section), colorHex
	}
	if isScientificFormat(section) {
		return formatScientific(n, section), colorHex
	}
	return formatNumber(n, section), colorHex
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
	for i := 0; i < len(s); i++ {
		if s[i] == '[' {
			end := strings.IndexByte(s[i:], ']')
			if end > 0 {
				// Preserve currency tokens like [$₽-419] -> ₽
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
			// Excel accounting spacing directive "_)" -> space
			b.WriteByte(' ')
			i++
			continue
		}
		if s[i] == '*' && i+1 < len(s) {
			// Repeat fill char directive "* " -> single space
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

func isScientificFormat(s string) bool {
	u := strings.ToUpper(s)
	return strings.Contains(u, "E+") || strings.Contains(u, "E-")
}

func formatScientific(n float64, section string) string {
	u := strings.ToUpper(strings.ReplaceAll(section, `"`, ""))
	eIdx := strings.IndexByte(u, 'E')
	decimals := 2
	if eIdx > 0 {
		mant := u[:eIdx]
		if dot := strings.IndexByte(mant, '.'); dot >= 0 {
			decimals = 0
			for i := dot + 1; i < len(mant); i++ {
				if mant[i] == '0' || mant[i] == '#' {
					decimals++
				}
			}
		}
	}
	return strings.ToUpper(strconv.FormatFloat(n, 'e', decimals, 64))
}

func isDateTimeFormat(s string) bool {
	lower := strings.ToLower(s)
	return strings.Contains(lower, "yyyy") ||
		strings.Contains(lower, "yy") ||
		strings.Contains(lower, "dd") ||
		strings.Contains(lower, "hh") ||
		strings.Contains(lower, ":mm") ||
		strings.Contains(lower, "mm:")
}

func formatDateTime(serial float64, fmtStr string) string {
	if serial < 0 {
		return "###"
	}
	ns := time.Duration(math.Round(serial * float64(24*time.Hour)))
	t := excelEpoch.Add(ns).UTC()

	repl := strings.NewReplacer(
		"YYYY", t.Format("2006"),
		"yyyy", t.Format("2006"),
		"YY", t.Format("06"),
		"yy", t.Format("06"),
		"MMMM", t.Format("January"),
		"mmmm", t.Format("January"),
		"MMM", t.Format("Jan"),
		"mmm", t.Format("Jan"),
		"DD", t.Format("02"),
		"dd", t.Format("02"),
		"HH", t.Format("15"),
		"hh", t.Format("15"),
		"SS", t.Format("05"),
		"ss", t.Format("05"),
	)
	out := repl.Replace(fmtStr)
	out = strings.ReplaceAll(out, ":mm", ":"+t.Format("04"))
	out = strings.ReplaceAll(out, ":MM", ":"+t.Format("04"))
	out = strings.ReplaceAll(out, "mm:", t.Format("04")+":")
	out = strings.ReplaceAll(out, "MM:", t.Format("04")+":")
	out = strings.ReplaceAll(out, "mm", t.Format("01"))
	out = strings.ReplaceAll(out, "MM", t.Format("01"))
	return out
}

func formatNumber(n float64, section string) string {
	isPercent := strings.Contains(section, "%")
	if isPercent {
		n *= 100
	}

	clean := strings.ReplaceAll(section, `"`, "")
	firstDigit := strings.IndexAny(clean, "0#")
	lastDigit := strings.LastIndexAny(clean, "0#")
	if firstDigit < 0 {
		return strings.TrimSpace(clean)
	}
	prefix := clean[:firstDigit]
	pattern := clean[firstDigit : lastDigit+1]
	suffix := clean[lastDigit+1:]

	useGrouping := strings.Contains(pattern, ",")
	decimals := 0
	if dot := strings.IndexByte(pattern, '.'); dot >= 0 {
		for i := dot + 1; i < len(pattern); i++ {
			if pattern[i] == '0' || pattern[i] == '#' {
				decimals++
			}
		}
	}

	neg := n < 0
	absVal := math.Abs(n)
	formatted := strconv.FormatFloat(absVal, 'f', decimals, 64)
	if useGrouping {
		formatted = addThousandsSep(formatted, ' ')
	}

	sign := ""
	if neg && !strings.HasPrefix(strings.TrimSpace(prefix), "-") && !strings.Contains(prefix, "(") {
		sign = "-"
	}
	return fmt.Sprintf("%s%s%s%s", sign, prefix, formatted, suffix)
}

func addThousandsSep(numStr string, sep byte) string {
	intPart, fracPart, hasFrac := strings.Cut(numStr, ".")
	if len(intPart) <= 3 {
		return numStr
	}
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
	if hasFrac {
		b.WriteByte('.')
		b.WriteString(fracPart)
	}
	return b.String()
}
