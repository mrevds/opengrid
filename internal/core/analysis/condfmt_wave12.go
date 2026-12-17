package analysis

import (
	"math"
	"sort"
	"strings"
	"time"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// cfClockNow returns the current time for time-period conditional formatting rules (overridable in tests).
var cfClockNow = time.Now

func sortCFRulesByPriority(rules []CFRule) []CFRule {
	type indexed struct {
		rule CFRule
		prio int
		idx  int
	}
	items := make([]indexed, len(rules))
	for i, r := range rules {
		p := r.Priority
		if p <= 0 {
			p = 1_000_000 + i
		}
		items[i] = indexed{rule: r, prio: p, idx: i}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].prio != items[j].prio {
			return items[i].prio < items[j].prio
		}
		return items[i].idx < items[j].idx
	})
	out := make([]CFRule, len(items))
	for i := range items {
		out[i] = items[i].rule
	}
	return out
}

func mergeCFOverlay(out map[coord.CellRef]CFOverlay, stopped map[coord.CellRef]bool, ref coord.CellRef, patch CFOverlay, stopIfTrue bool) {
	if stopped[ref] {
		return
	}
	cur := out[ref]
	if cur.BgColor == "" && patch.BgColor != "" {
		cur.BgColor = patch.BgColor
	}
	if cur.TextColor == "" && patch.TextColor != "" {
		cur.TextColor = patch.TextColor
	}
	if cur.DataBarPct == 0 && patch.DataBarPct > 0 {
		cur.DataBarPct = patch.DataBarPct
		cur.DataBarColor = patch.DataBarColor
	}
	if cur.Icon == "" && patch.Icon != "" {
		cur.Icon = patch.Icon
	}
	out[ref] = cur
	if stopIfTrue {
		stopped[ref] = true
	}
}

func evalWave12CFRule(sh *workbook.Sheet, rule CFRule, rg, vp coord.RangeRef, out map[coord.CellRef]CFOverlay, stopped map[coord.CellRef]bool) {
	inter := intersectRange(rg, vp)
	switch rule.Kind {
	case CFTopN:
		var nums []float64
		sh.Grid.RangeRect(rg, func(_ coord.CellRef, rec storage.CellRecord) bool {
			if v := sh.Grid.RecordToValue(rec); v.Kind == value.KindNumber {
				nums = append(nums, v.Num)
			}
			return true
		})
		if len(nums) == 0 {
			return
		}
		sort.Float64s(nums)
		n := int(math.Round(rule.Val1))
		if n <= 0 {
			n = 10
		}
		count := n
		if rule.Percent {
			count = int(math.Ceil(float64(len(nums)) * float64(n) / 100.0))
		}
		if count < 1 {
			count = 1
		}
		if count > len(nums) {
			count = len(nums)
		}
		cutoff := nums[len(nums)-count]
		if rule.Bottom {
			cutoff = nums[count-1]
		}
		defBg, defFg := "#DCFCE7", "#166534"
		if rule.Bottom {
			defBg, defFg = "#FEE2E2", "#991B1B"
		}
		sh.Grid.RangeRect(inter, func(ref coord.CellRef, rec storage.CellRecord) bool {
			if stopped[ref] {
				return true
			}
			v := sh.Grid.RecordToValue(rec)
			if v.Kind != value.KindNumber {
				return true
			}
			match := v.Num >= cutoff
			if rule.Bottom {
				match = v.Num <= cutoff
			}
			if match {
				mergeCFOverlay(out, stopped, ref, CFOverlay{
					BgColor:   fallbackColor(rule.BgColor, defBg),
					TextColor: fallbackColor(rule.TextColor, defFg),
				}, rule.StopIfTrue)
			}
			return true
		})

	case CFAboveAvg:
		var sum float64
		var count int
		sh.Grid.RangeRect(rg, func(_ coord.CellRef, rec storage.CellRecord) bool {
			if v := sh.Grid.RecordToValue(rec); v.Kind == value.KindNumber {
				sum += v.Num
				count++
			}
			return true
		})
		if count == 0 {
			return
		}
		avg := sum / float64(count)
		defBg, defFg := "#DCFCE7", "#166534"
		if rule.Below {
			defBg, defFg = "#FEE2E2", "#991B1B"
		}
		sh.Grid.RangeRect(inter, func(ref coord.CellRef, rec storage.CellRecord) bool {
			if stopped[ref] {
				return true
			}
			v := sh.Grid.RecordToValue(rec)
			if v.Kind != value.KindNumber {
				return true
			}
			var match bool
			switch {
			case rule.Below && rule.EqualAvg:
				match = v.Num <= avg
			case rule.Below:
				match = v.Num < avg
			case rule.EqualAvg:
				match = v.Num >= avg
			default:
				match = v.Num > avg
			}
			if match {
				mergeCFOverlay(out, stopped, ref, CFOverlay{
					BgColor:   fallbackColor(rule.BgColor, defBg),
					TextColor: fallbackColor(rule.TextColor, defFg),
				}, rule.StopIfTrue)
			}
			return true
		})

	case CFTimePeriod:
		now := cfClockNow()
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		period := strings.TrimSpace(rule.TimePeriod)
		if period == "" {
			period = "today"
		}
		sh.Grid.RangeRect(inter, func(ref coord.CellRef, rec storage.CellRecord) bool {
			if stopped[ref] {
				return true
			}
			v := sh.Grid.RecordToValue(rec)
			if v.Kind != value.KindNumber || v.Num < 1 || v.Num >= 3000000 {
				return true
			}
			d := funcs.SerialToDate(v.Num)
			cellDay := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
			if matchesTimePeriod(cellDay, today, period) {
				mergeCFOverlay(out, stopped, ref, CFOverlay{
					BgColor:   fallbackColor(rule.BgColor, "#FEF3C7"),
					TextColor: fallbackColor(rule.TextColor, "#92400E"),
				}, rule.StopIfTrue)
			}
			return true
		})
	}
}

func matchesTimePeriod(d, today time.Time, period string) bool {
	switch strings.ToLower(strings.TrimSpace(period)) {
	case "today":
		return d.Equal(today)
	case "yesterday":
		return d.Equal(today.AddDate(0, 0, -1))
	case "tomorrow":
		return d.Equal(today.AddDate(0, 0, 1))
	case "last7days":
		start := today.AddDate(0, 0, -6)
		return !d.Before(start) && !d.After(today)
	case "thisweek":
		sun := today.AddDate(0, 0, -int(today.Weekday()))
		sat := sun.AddDate(0, 0, 6)
		return !d.Before(sun) && !d.After(sat)
	case "lastweek":
		sun := today.AddDate(0, 0, -int(today.Weekday())-7)
		sat := sun.AddDate(0, 0, 6)
		return !d.Before(sun) && !d.After(sat)
	case "nextweek":
		sun := today.AddDate(0, 0, -int(today.Weekday())+7)
		sat := sun.AddDate(0, 0, 6)
		return !d.Before(sun) && !d.After(sat)
	case "thismonth":
		return d.Year() == today.Year() && d.Month() == today.Month()
	case "lastmonth":
		first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
		lm := first.AddDate(0, -1, 0)
		return d.Year() == lm.Year() && d.Month() == lm.Month()
	case "nextmonth":
		first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
		nm := first.AddDate(0, 1, 0)
		return d.Year() == nm.Year() && d.Month() == nm.Month()
	default:
		return d.Equal(today)
	}
}
