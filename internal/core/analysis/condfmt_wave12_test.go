package analysis

import (
	"testing"
	"time"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestCFWave12TopBottomAboveAvgDatesFormulaAndPriority(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	// A1:A5 = 10, 20, 30, 40, 100
	vals := []float64{10, 20, 30, 40, 100}
	for i, v := range vals {
		sh.Grid.SetValue(coord.CellRef{Row: int32(i), Col: 0}, value.Number(v))
	}
	rg := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 4, Col: 0}}

	// Top 2 values (40, 100), Bottom 20% (10 -> 1 cell).
	ovTop := EvaluateCFForViewport(sh, []CFRule{
		{ID: "top2", Range: rg, Kind: CFTopN, Val1: 2, BgColor: "#AAFFAA"},
	}, rg)
	if ovTop[coord.CellRef{Row: 4, Col: 0}].BgColor != "#AAFFAA" || ovTop[coord.CellRef{Row: 3, Col: 0}].BgColor != "#AAFFAA" {
		t.Fatalf("Top 2 mismatch: %+v", ovTop)
	}
	if ovTop[coord.CellRef{Row: 2, Col: 0}].BgColor != "" {
		t.Fatalf("Row 3 (30) should not match Top 2: %+v", ovTop[coord.CellRef{Row: 2, Col: 0}])
	}

	ovBotPct := EvaluateCFForViewport(sh, []CFRule{
		{ID: "bot20", Range: rg, Kind: CFTopN, Val1: 20, Percent: true, Bottom: true, BgColor: "#FFAAAA"},
	}, rg)
	if ovBotPct[coord.CellRef{Row: 0, Col: 0}].BgColor != "#FFAAAA" || ovBotPct[coord.CellRef{Row: 1, Col: 0}].BgColor != "" {
		t.Fatalf("Bottom 20%% mismatch: %+v", ovBotPct)
	}

	// Above average (avg = 40 -> only 100 is strictly > 40).
	ovAvg := EvaluateCFForViewport(sh, []CFRule{
		{ID: "abv", Range: rg, Kind: CFAboveAvg, BgColor: "#BBCCFF"},
	}, rg)
	if ovAvg[coord.CellRef{Row: 4, Col: 0}].BgColor != "#BBCCFF" || ovAvg[coord.CellRef{Row: 3, Col: 0}].BgColor != "" {
		t.Fatalf("Above average mismatch: %+v", ovAvg)
	}

	// Priority + StopIfTrue: rule1 (Priority 1, >50, red, StopIfTrue=true) stops rule2 (>0, green) on A5 (100).
	ovPrio := EvaluateCFForViewport(sh, []CFRule{
		{ID: "r2", Range: rg, Kind: CFGreater, Val1: 0, Priority: 2, BgColor: "#00FF00"},
		{ID: "r1", Range: rg, Kind: CFGreater, Val1: 50, Priority: 1, StopIfTrue: true, BgColor: "#FF0000"},
	}, rg)
	if ovPrio[coord.CellRef{Row: 4, Col: 0}].BgColor != "#FF0000" {
		t.Fatalf("StopIfTrue / priority failed on A5: %+v", ovPrio[coord.CellRef{Row: 4, Col: 0}])
	}
	if ovPrio[coord.CellRef{Row: 0, Col: 0}].BgColor != "#00FF00" {
		t.Fatalf("Lower priority rule should still style A1: %+v", ovPrio[coord.CellRef{Row: 0, Col: 0}])
	}

	// TimePeriod with pinned clock (2026-12-14 Monday).
	prevNow := cfClockNow
	cfClockNow = func() time.Time { return time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC) }
	defer func() { cfClockNow = prevNow }()

	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.Number(funcs.DateToSerial(time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)))) // yesterday
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 1}, value.Number(funcs.DateToSerial(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC))))  // lastWeek
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 1}, value.Number(funcs.DateToSerial(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)))) // lastMonth
	rgB := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 1}, End: coord.CellRef{Row: 2, Col: 1}}
	ovTime := EvaluateCFForViewport(sh, []CFRule{
		{ID: "yest", Range: rgB, Kind: CFTimePeriod, TimePeriod: "yesterday", BgColor: "#111111"},
		{ID: "lw", Range: rgB, Kind: CFTimePeriod, TimePeriod: "lastWeek", BgColor: "#222222"},
		{ID: "lm", Range: rgB, Kind: CFTimePeriod, TimePeriod: "lastMonth", BgColor: "#333333"},
	}, rgB)
	if ovTime[coord.CellRef{Row: 0, Col: 1}].BgColor != "#111111" ||
		ovTime[coord.CellRef{Row: 1, Col: 1}].BgColor != "#222222" ||
		ovTime[coord.CellRef{Row: 2, Col: 1}].BgColor != "#333333" {
		t.Fatalf("TimePeriod mismatch: %+v", ovTime)
	}

	// Whole-table formula rule: =$A1>=40 across A1:C5 highlights entire row A4:C4 and A5:C5.
	tblRg := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 4, Col: 2}}
	ovTbl := EvaluateCFForViewportWithWorkbook(wb, sh, []CFRule{
		{ID: "tbl", Range: tblRg, Kind: CFFormula, Text: "=$A1>=40", BgColor: "#EEEEEE"},
	}, tblRg)
	if ovTbl[coord.CellRef{Row: 3, Col: 2}].BgColor != "#EEEEEE" || ovTbl[coord.CellRef{Row: 2, Col: 2}].BgColor != "" {
		t.Fatalf("Whole-table formula CF mismatch: row4C=%+v row3C=%+v",
			ovTbl[coord.CellRef{Row: 3, Col: 2}], ovTbl[coord.CellRef{Row: 2, Col: 2}])
	}
}

func TestCFTimePeriodMonthEndRollover(t *testing.T) {
	prevNow := cfClockNow
	defer func() { cfClockNow = prevNow }()

	wb := workbook.New()
	sh := wb.ActiveSheet()
	rg := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 2, Col: 0}}

	// 2026-03-31: lastMonth must be Feb 2026 (not March via Feb 31 rollover), nextMonth must be Apr 2026.
	cfClockNow = func() time.Time { return time.Date(2026, 3, 31, 10, 0, 0, 0, time.UTC) }
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.Number(funcs.DateToSerial(time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC))))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.Number(funcs.DateToSerial(time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC))))
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.Number(funcs.DateToSerial(time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC))))

	ovMar := EvaluateCFForViewport(sh, []CFRule{
		{ID: "lm", Range: rg, Kind: CFTimePeriod, TimePeriod: "lastMonth", BgColor: "#111111"},
		{ID: "nm", Range: rg, Kind: CFTimePeriod, TimePeriod: "nextMonth", BgColor: "#222222"},
	}, rg)
	if ovMar[coord.CellRef{Row: 0, Col: 0}].BgColor != "#111111" {
		t.Fatalf("2026-03-31 lastMonth should match 2026-02-15, got %+v", ovMar)
	}
	if ovMar[coord.CellRef{Row: 1, Col: 0}].BgColor != "" {
		t.Fatalf("2026-03-31 should not match 2026-03-15 as lastMonth, got %+v", ovMar)
	}
	if ovMar[coord.CellRef{Row: 2, Col: 0}].BgColor != "#222222" {
		t.Fatalf("2026-03-31 nextMonth should match 2026-04-15, got %+v", ovMar)
	}

	// 2026-01-31: lastMonth must be Dec 2025, nextMonth must be Feb 2026 (not March via Feb 31 rollover).
	cfClockNow = func() time.Time { return time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC) }
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.Number(funcs.DateToSerial(time.Date(2025, 12, 20, 0, 0, 0, 0, time.UTC))))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.Number(funcs.DateToSerial(time.Date(2026, 2, 10, 0, 0, 0, 0, time.UTC))))
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.Number(funcs.DateToSerial(time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC))))

	ovJan := EvaluateCFForViewport(sh, []CFRule{
		{ID: "lm", Range: rg, Kind: CFTimePeriod, TimePeriod: "lastMonth", BgColor: "#333333"},
		{ID: "nm", Range: rg, Kind: CFTimePeriod, TimePeriod: "nextMonth", BgColor: "#444444"},
	}, rg)
	if ovJan[coord.CellRef{Row: 0, Col: 0}].BgColor != "#333333" {
		t.Fatalf("2026-01-31 lastMonth should match 2025-12-20, got %+v", ovJan)
	}
	if ovJan[coord.CellRef{Row: 1, Col: 0}].BgColor != "#444444" {
		t.Fatalf("2026-01-31 nextMonth should match 2026-02-10, got %+v", ovJan)
	}
	if ovJan[coord.CellRef{Row: 2, Col: 0}].BgColor != "" {
		t.Fatalf("2026-01-31 nextMonth should not match 2026-03-10, got %+v", ovJan)
	}
}
