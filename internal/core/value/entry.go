package value

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Excel recognises many more spellings than plain numbers when something is typed into a cell:
// times ("5:30", "12:30 PM", "25:00"), dates with month names ("Mar 15", "15-Mar-2024"),
// numeric dates without padding ("3/5/2024", "3/5"), "$5.50", "(5)" and mixed fractions ("1 1/2").
// parseEntryExtras handles those and reports the number format Excel would apply.

var (
	timeRe     = regexp.MustCompile(`(?i)^(\d{1,4}):(\d{1,2})(?::(\d{1,2})(\.\d+)?)?\s*(AM|PM|A|P)?$`)
	numDateRe  = regexp.MustCompile(`^(\d{1,2})([/\-])(\d{1,2})(?:[/\-.](\d{2}|\d{4}))?$`)
	dotDateRe  = regexp.MustCompile(`^(\d{1,2})\.(\d{1,2})\.(\d{2}|\d{4})$`)
	dMonRe     = regexp.MustCompile(`^(\d{1,2})[ \-]([A-Za-z]{3,9})\.?(?:[ \-,]+\s*(\d{2}|\d{4}))?$`)
	monDRe     = regexp.MustCompile(`^([A-Za-z]{3,9})\.?[ \-](\d{1,2})(?:,?[ \-]\s*(\d{2}|\d{4}))?$`)
	currencyRe = regexp.MustCompile(`^(-)?\$\s?(-)?(\d[\d,]*(?:\.\d+)?|\.\d+)$`)
	parenRe    = regexp.MustCompile(`^\(\s*(\d[\d,]*(?:\.\d+)?|\.\d+)\s*\)$`)
	mixedFrac  = regexp.MustCompile(`^(\d+)\s+(\d+)/(\d+)$`)
)

var monthNames = map[string]time.Month{
	"jan": 1, "january": 1, "feb": 2, "february": 2, "mar": 3, "march": 3, "apr": 4, "april": 4, "may": 5,
	"jun": 6, "june": 6, "jul": 7, "july": 7, "aug": 8, "august": 8, "sep": 9, "sept": 9, "september": 9,
	"oct": 10, "october": 10, "nov": 11, "november": 11, "dec": 12, "december": 12,
}

func entryDate(y, m, d int) (float64, bool) {
	if m < 1 || m > 12 || d < 1 || d > 31 || y < 1900 || y > 9999 {
		return 0, false
	}
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if t.Day() != d || int(t.Month()) != m {
		return 0, false
	}
	return float64(t.Sub(excelEpoch)) / float64(24*time.Hour), true
}

func fullYear(s string) int {
	n, _ := strconv.Atoi(s)
	if len(s) == 2 {
		if n < 30 {
			return 2000 + n
		}
		return 1900 + n
	}
	return n
}

// parseEntryTime reads h:mm, h:mm:ss and 12-hour forms; the number is a fraction of a day.
func parseEntryTime(s string) (float64, string, bool) {
	m := timeRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, "", false
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	sec := 0
	if m[3] != "" {
		sec, _ = strconv.Atoi(m[3])
	}
	if mi > 59 || sec > 59 {
		return 0, "", false
	}
	frac := 0.0
	if m[4] != "" {
		frac, _ = strconv.ParseFloat("0"+m[4], 64)
	}
	suffix := strings.ToUpper(m[5])
	code := "h:mm"
	if m[3] != "" {
		code = "h:mm:ss"
	}
	if suffix != "" {
		if h < 1 || h > 12 {
			return 0, "", false
		}
		if suffix[0] == 'P' && h != 12 {
			h += 12
		}
		if suffix[0] == 'A' && h == 12 {
			h = 0
		}
		code += " AM/PM"
	} else if h >= 24 {
		code = "[h]:mm:ss"
	}
	return (float64(h*3600+mi*60+sec) + frac) / 86400, code, true
}

// parseEntryDate reads dates written as d/m/y, d-m, "Mar 15", "15-Mar-2024" and so on.
func parseEntryDate(s string, now time.Time) (float64, string, bool) {
	s = strings.TrimSpace(s)
	if m := numDateRe.FindStringSubmatch(s); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[3])
		day, mon := a, b // day first, like the regional settings this app follows
		if mon > 12 && day <= 12 {
			day, mon = b, a // "3/15/2024" is unambiguous
		}
		if m[4] == "" {
			if serial, ok := entryDate(now.Year(), mon, day); ok {
				return serial, "d-mmm", true
			}
			return 0, "", false
		}
		if serial, ok := entryDate(fullYear(m[4]), mon, day); ok {
			return serial, "dd.mm.yyyy", true
		}
		return 0, "", false
	}
	if m := dotDateRe.FindStringSubmatch(s); m != nil {
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		if serial, ok := entryDate(fullYear(m[3]), mo, d); ok {
			return serial, "dd.mm.yyyy", true
		}
		return 0, "", false
	}
	word := func(name, dayStr, yearStr string) (float64, string, bool) {
		mon, ok := monthNames[strings.ToLower(name)]
		if !ok {
			return 0, "", false
		}
		d, _ := strconv.Atoi(dayStr)
		y := now.Year()
		code := "d-mmm"
		if yearStr != "" {
			y = fullYear(yearStr)
			code = "d-mmm-yy"
		}
		serial, ok := entryDate(y, int(mon), d)
		return serial, code, ok
	}
	if m := dMonRe.FindStringSubmatch(s); m != nil {
		return word(m[2], m[1], m[3])
	}
	if m := monDRe.FindStringSubmatch(s); m != nil {
		return word(m[1], m[2], m[3])
	}
	return 0, "", false
}

func parseEntryExtras(s string) (ParsedInput, bool) {
	if n, code, ok := parseEntryTime(s); ok {
		return ParsedInput{IsDate: true, DateFormat: code, Value: Number(n)}, true
	}
	// "date time" such as "15.03.2024 10:30" or "Mar 15 10:30 PM".
	if i := strings.LastIndexByte(strings.TrimSpace(s), ' '); i > 0 {
		head, tail := strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:])
		if strings.Contains(tail, ":") || strings.EqualFold(tail, "AM") || strings.EqualFold(tail, "PM") {
			if d, dcode, ok := parseEntryDate(head, time.Now()); ok {
				if tv, tcode, ok2 := parseEntryTime(tail); ok2 {
					return ParsedInput{IsDate: true, DateFormat: dcode + " " + tcode, Value: Number(d + tv)}, true
				}
			}
			// "10:30 PM" splits at the last space: try the whole string as a 12-hour time first (done above),
			// then "date h:mm AM/PM".
			if j := strings.LastIndexByte(head, ' '); j > 0 && (strings.EqualFold(tail, "AM") || strings.EqualFold(tail, "PM")) {
				if d, dcode, ok := parseEntryDate(strings.TrimSpace(head[:j]), time.Now()); ok {
					if tv, tcode, ok2 := parseEntryTime(strings.TrimSpace(head[j+1:]) + " " + tail); ok2 {
						return ParsedInput{IsDate: true, DateFormat: dcode + " " + tcode, Value: Number(d + tv)}, true
					}
				}
			}
		}
	}
	if serial, code, ok := parseEntryDate(s, time.Now()); ok {
		return ParsedInput{IsDate: true, DateFormat: code, Value: Number(serial)}, true
	}
	if m := currencyRe.FindStringSubmatch(s); m != nil {
		n, err := strconv.ParseFloat(strings.ReplaceAll(m[3], ",", ""), 64)
		if err == nil {
			if m[1] != "" || m[2] != "" {
				n = -n
			}
			code := "$#,##0"
			if strings.Contains(m[3], ".") {
				code = "$#,##0.00"
			}
			return ParsedInput{NumFmt: code, Value: Number(n)}, true
		}
	}
	if m := parenRe.FindStringSubmatch(s); m != nil {
		n, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
		if err == nil {
			code := "0_);(0)"
			switch {
			case strings.Contains(m[1], ".") && strings.Contains(m[1], ","):
				code = "#,##0.00_);(#,##0.00)"
			case strings.Contains(m[1], ","):
				code = "#,##0_);(#,##0)"
			case strings.Contains(m[1], "."):
				code = "0.00_);(0.00)"
			}
			return ParsedInput{NumFmt: code, Value: Number(-n)}, true
		}
	}
	if m := mixedFrac.FindStringSubmatch(s); m != nil {
		w, _ := strconv.Atoi(m[1])
		num, _ := strconv.Atoi(m[2])
		den, _ := strconv.Atoi(m[3])
		if den > 0 {
			return ParsedInput{NumFmt: "# ?/?", Value: Number(float64(w) + float64(num)/float64(den))}, true
		}
	}
	return ParsedInput{}, false
}
