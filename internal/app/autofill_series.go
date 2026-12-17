package app

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

var seriesLists = [][]string{
	{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"},
	{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"},
	{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
	{"Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс"},
	{"Понедельник", "Вторник", "Среда", "Четверг", "Пятница", "Суббота", "Воскресенье"},
	{"Янв", "Фев", "Мар", "Апр", "Май", "Июн", "Июл", "Авг", "Сен", "Окт", "Ноя", "Дек"},
	{"Январь", "Февраль", "Март", "Апрель", "Май", "Июнь", "Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь"},
}

type textCase uint8

const (
	caseMixed textCase = iota
	caseUpper
	caseLower
	caseTitle
)

func detectCase(s string) textCase {
	hasLower, hasUpper := false, false
	firstUpper := false
	for i, r := range s {
		if unicode.IsLetter(r) {
			if unicode.IsUpper(r) {
				hasUpper = true
				if i == 0 {
					firstUpper = true
				}
			} else if unicode.IsLower(r) {
				hasLower = true
			}
		}
	}
	switch {
	case hasUpper && !hasLower:
		return caseUpper
	case hasLower && !hasUpper:
		return caseLower
	case firstUpper:
		return caseTitle
	default:
		return caseMixed
	}
}

func applyCase(target string, c textCase) string {
	switch c {
	case caseUpper:
		return strings.ToUpper(target)
	case caseLower:
		return strings.ToLower(target)
	case caseTitle:
		runes := []rune(strings.ToLower(target))
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
		}
		return string(runes)
	default:
		return target
	}
}

var (
	reQuarter     = regexp.MustCompile(`(?i)^(q|qtr|quarter)([\s\-_]*)([1-4])(?:([\s\-_/,]+)(\d{2,4}))?$`)
	reTrailingNum = regexp.MustCompile(`^(.*?)(\d+)([^\d]*)$`)
)

type quarterParsed struct {
	prefix     string
	prefixCase textCase
	sep1       string
	quarter    int
	sep2       string
	hasYear    bool
	year       int
	yearWidth  int
}

func parseQuarter(s string) (quarterParsed, bool) {
	trimmed := strings.TrimSpace(s)
	m := reQuarter.FindStringSubmatch(trimmed)
	if len(m) == 0 {
		return quarterParsed{}, false
	}
	q, err := strconv.Atoi(m[3])
	if err != nil {
		return quarterParsed{}, false
	}
	out := quarterParsed{
		prefix:     m[1],
		prefixCase: detectCase(m[1]),
		sep1:       m[2],
		quarter:    q,
		sep2:       m[4],
	}
	if m[5] != "" {
		yr, yErr := strconv.Atoi(m[5])
		if yErr != nil {
			return quarterParsed{}, false
		}
		out.hasYear = true
		out.year = yr
		out.yearWidth = len(m[5])
	}
	return out, true
}

func formatQuarter(q quarterParsed, step int) string {
	total := (q.quarter - 1) + step
	yearDelta := 0
	for total < 0 {
		total += 4
		yearDelta--
	}
	for total >= 4 {
		total -= 4
		yearDelta++
	}
	nextQ := total + 1
	pfx := applyCase(strings.ToLower(q.prefix), q.prefixCase)
	if !q.hasYear {
		return fmt.Sprintf("%s%s%d", pfx, q.sep1, nextQ)
	}
	nextY := q.year + yearDelta
	if q.yearWidth == 2 {
		nextY = ((nextY % 100) + 100) % 100
		return fmt.Sprintf("%s%s%d%s%02d", pfx, q.sep1, nextQ, q.sep2, nextY)
	}
	return fmt.Sprintf("%s%s%d%s%04d", pfx, q.sep1, nextQ, q.sep2, nextY)
}

func matchSeriesList(s string) (list []string, idx int, c textCase, ok bool) {
	trimmed := strings.TrimSpace(s)
	for _, lst := range seriesLists {
		for i, item := range lst {
			if strings.EqualFold(item, trimmed) {
				return lst, i, detectCase(trimmed), true
			}
		}
	}
	return nil, 0, caseMixed, false
}

// extendTextSeries computes the text value at `step` offsets from a single seed cell.
func extendTextSeries(seed string, step int) (string, bool) {
	if step == 0 {
		return seed, true
	}
	if lst, idx, cs, ok := matchSeriesList(seed); ok {
		n := len(lst)
		target := ((idx+step)%n + n) % n
		return applyCase(lst[target], cs), true
	}
	if q, ok := parseQuarter(seed); ok {
		return formatQuarter(q, step), true
	}
	if prefix, num, width, suffix, ok := splitTrailingNumber(seed); ok {
		return formatNumberedItem(prefix, num+step, width, suffix), true
	}
	return "", false
}

func splitTrailingNumber(s string) (prefix string, num int, width int, suffix string, ok bool) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return "", 0, 0, "", false
	}
	// Pure numeric strings are handled numerically, not as text templates.
	if _, err := strconv.ParseFloat(trimmed, 64); err == nil {
		return "", 0, 0, "", false
	}
	m := reTrailingNum.FindStringSubmatch(trimmed)
	if len(m) != 4 {
		return "", 0, 0, "", false
	}
	n, err := strconv.Atoi(m[2])
	if err != nil {
		return "", 0, 0, "", false
	}
	return m[1], n, len(m[2]), m[3], true
}

func formatNumberedItem(prefix string, n int, width int, suffix string) string {
	// Update English ordinal suffixes ("1st" -> "2nd", "3rd", "4th") when matching standard pattern.
	lowerSfx := strings.ToLower(suffix)
	if prefix == "" && (lowerSfx == "st" || lowerSfx == "nd" || lowerSfx == "rd" || lowerSfx == "th") && n >= 0 {
		sfx := ordinalSuffix(n)
		if detectCase(suffix) == caseUpper {
			sfx = strings.ToUpper(sfx)
		}
		return strconv.Itoa(n) + sfx
	}
	if width > 1 && n >= 0 {
		return fmt.Sprintf("%s%0*d%s", prefix, width, n, suffix)
	}
	return fmt.Sprintf("%s%d%s", prefix, n, suffix)
}

func ordinalSuffix(n int) string {
	mod100 := n % 100
	if mod100 >= 11 && mod100 <= 13 {
		return "th"
	}
	switch n % 10 {
	case 1:
		return "st"
	case 2:
		return "nd"
	case 3:
		return "rd"
	default:
		return "th"
	}
}

// autoFillVectorValue computes the input string for an offset >= len(seeds) along a single
// 1D slice of source cells (supporting multi-cell linear numbers, working-day/calendar dates,
// list/quarter steps, and numbered text series).
func autoFillVectorValue(wb *workbook.Workbook, sh *workbook.Sheet, refs []coord.CellRef, offset int) (raw string, ok bool) {
	if len(refs) == 0 || offset < 0 {
		return "", false
	}
	if offset < len(refs) {
		return sh.RawInputAt(refs[offset]), true
	}

	// 1. Date series (including working-day auto-detection when 2+ weekdays step cleanly without Sat/Sun).
	if val, handled := extendDateVector(wb, sh, refs, offset); handled {
		return val, true
	}

	// 2. Numeric linear regression/step for 2+ numeric seeds.
	if len(refs) >= 2 {
		v0 := sh.ValueAt(refs[0])
		v1 := sh.ValueAt(refs[1])
		if v0.Kind == value.KindNumber && v1.Kind == value.KindNumber {
			step := (v1.Num - v0.Num)
			if len(refs) > 2 {
				last := sh.ValueAt(refs[len(refs)-1])
				if last.Kind == value.KindNumber {
					step = (last.Num - v0.Num) / float64(len(refs)-1)
				}
			}
			nextVal := v0.Num + step*float64(offset)
			// Avoid float noise like 0.30000000000000004 for clean integer/decimal steps.
			nextVal = math.Round(nextVal*1e10) / 1e10
			return value.Number(nextVal).DisplayString(), true
		}
	}

	// 3. Multi-cell list / quarter / numbered-item step detection.
	if len(refs) >= 2 {
		s0 := sh.RawInputAt(refs[0])
		s1 := sh.RawInputAt(refs[1])
		if l0, i0, cs, ok0 := matchSeriesList(s0); ok0 {
			if l1, i1, _, ok1 := matchSeriesList(s1); ok1 && len(l0) == len(l1) && l0[0] == l1[0] {
				n := len(l0)
				diff := ((i1 - i0) + n) % n
				if diff == 0 {
					diff = n
				}
				target := ((i0+offset*diff)%n + n) % n
				return applyCase(l0[target], cs), true
			}
		}
		if q0, ok0 := parseQuarter(s0); ok0 {
			if q1, ok1 := parseQuarter(s1); ok1 {
				diff := (q1.quarter - q0.quarter)
				if q0.hasYear && q1.hasYear {
					diff += (q1.year - q0.year) * 4
				} else if diff <= 0 {
					diff += 4
				}
				return formatQuarter(q0, offset*diff), true
			}
		}
		if p0, n0, w0, sx0, ok0 := splitTrailingNumber(s0); ok0 {
			if p1, n1, _, sx1, ok1 := splitTrailingNumber(s1); ok1 && p0 == p1 && sx0 == sx1 {
				step := n1 - n0
				return formatNumberedItem(p0, n0+offset*step, w0, sx0), true
			}
		}
	}

	// 4. Single-cell text series extension.
	if len(refs) == 1 {
		seed := sh.RawInputAt(refs[0])
		if next, extOK := extendTextSeries(seed, offset); extOK {
			return next, true
		}
	}

	return "", false
}

func isDateCell(wb *workbook.Workbook, sh *workbook.Sheet, ref coord.CellRef) (float64, bool) {
	rec := sh.Grid.GetRecord(ref)
	if rec.Kind != value.KindNumber {
		return 0, false
	}
	sid := sh.EffectiveStyleID(ref, rec.StyleID)
	if sid == 0 {
		return 0, false
	}
	st := wb.Styles.Get(sid)
	if !numfmt.IsDateFormat(st.NumFmt) {
		return 0, false
	}
	return math.Trunc(rec.Num), true
}

func extendDateVector(wb *workbook.Workbook, sh *workbook.Sheet, refs []coord.CellRef, offset int) (string, bool) {
	serials := make([]float64, 0, len(refs))
	for _, r := range refs {
		s, ok := isDateCell(wb, sh, r)
		if !ok {
			return "", false
		}
		serials = append(serials, s)
	}
	if len(serials) == 1 {
		nextTime := funcs.SerialToDate(serials[0]).AddDate(0, 0, offset)
		return nextTime.Format("2006-01-02"), true
	}

	// Check if all seed dates are Mon..Fri and advance by 1 working day per step.
	workdayFwd, workdayBack := true, true
	for i, ser := range serials {
		t := funcs.SerialToDate(ser)
		wd := t.Weekday()
		if wd == time.Saturday || wd == time.Sunday {
			workdayFwd, workdayBack = false, false
			break
		}
		if i > 0 {
			prev := funcs.SerialToDate(serials[i-1])
			if !prev.Equal(addWorkdaysDate(t, -1)) {
				workdayFwd = false
			}
			if !prev.Equal(addWorkdaysDate(t, 1)) {
				workdayBack = false
			}
		}
	}

	lastDate := funcs.SerialToDate(serials[len(serials)-1])
	extra := offset - (len(serials) - 1)
	if workdayFwd {
		return addWorkdaysDate(lastDate, extra).Format("2006-01-02"), true
	}
	if workdayBack {
		return addWorkdaysDate(lastDate, -extra).Format("2006-01-02"), true
	}

	dayStep := int(serials[1] - serials[0])
	if len(serials) > 2 {
		dayStep = int(math.Round((serials[len(serials)-1] - serials[0]) / float64(len(serials)-1)))
	}
	target := funcs.SerialToDate(serials[0]).AddDate(0, 0, offset*dayStep)
	return target.Format("2006-01-02"), true
}

func addWorkdaysDate(t time.Time, delta int) time.Time {
	step := 1
	rem := delta
	if delta < 0 {
		step = -1
		rem = -delta
	}
	cur := t
	for rem > 0 {
		cur = cur.AddDate(0, 0, step)
		wd := cur.Weekday()
		if wd != time.Saturday && wd != time.Sunday {
			rem--
		}
	}
	return cur
}

var _ = storage.CellRecord{}
