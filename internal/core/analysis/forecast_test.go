package analysis

import (
	"math"
	"testing"
	"time"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestBuildForecastPlan_MonthlyAndMonthEnd(t *testing.T) {
	// Monthly dates on day 1 with header row.
	rawT := []value.Value{value.String("Месяц")}
	rawV := []value.Value{value.String("Выручка")}
	for m := 1; m <= 12; m++ {
		rawT = append(rawT, value.Number(funcs.DateToSerial(time.Date(2024, time.Month(m), 1, 0, 0, 0, 0, time.UTC))))
		rawV = append(rawV, value.Number(float64(100+10*m)))
	}
	plan, err := BuildForecastPlan(rawT, rawV, "", "", ForecastOptions{Horizon: 3, IncludeConfInt: true, Seasonality: 1, DataCompletion: 1, Aggregation: 1})
	if err != nil {
		t.Fatalf("BuildForecastPlan monthly: %v", err)
	}
	if plan.TimeHeader != "Месяц" || plan.ValueHeader != "Выручка" {
		t.Fatalf("headers = %q, %q", plan.TimeHeader, plan.ValueHeader)
	}
	if !plan.Timeline.Monthly || plan.Timeline.MonthStep != 1 || plan.Timeline.AllEndOfMo {
		t.Fatalf("unexpected timeline: %+v", plan.Timeline)
	}
	wantFuture := []time.Time{
		time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC),
	}
	for i, w := range wantFuture {
		got := funcs.SerialToDate(plan.Future[i])
		if !got.Equal(w) {
			t.Errorf("future[%d] = %s, want %s", i, got.Format("2006-01-02"), w.Format("2006-01-02"))
		}
	}

	// Month-end dates across Oct..Jan (30, 31, 31 day diffs -> calendar month-end) into non-leap Feb 2025.
	endT := []value.Value{
		value.Number(funcs.DateToSerial(time.Date(2024, 10, 31, 0, 0, 0, 0, time.UTC))),
		value.Number(funcs.DateToSerial(time.Date(2024, 11, 30, 0, 0, 0, 0, time.UTC))),
		value.Number(funcs.DateToSerial(time.Date(2024, 12, 31, 0, 0, 0, 0, time.UTC))),
		value.Number(funcs.DateToSerial(time.Date(2025, 1, 31, 0, 0, 0, 0, time.UTC))),
	}
	endV := []value.Value{value.Number(10), value.Number(20), value.Number(30), value.Number(40)}
	endPlan, err := BuildForecastPlan(endT, endV, "Дата", "Сумма", ForecastOptions{Horizon: 2, Seasonality: 0, DataCompletion: 1, Aggregation: 1})
	if err != nil {
		t.Fatalf("BuildForecastPlan month-end: %v", err)
	}
	if !endPlan.Timeline.Monthly || !endPlan.Timeline.AllEndOfMo {
		t.Fatalf("expected AllEndOfMo, got %+v", endPlan.Timeline)
	}
	if got := funcs.SerialToDate(endPlan.Future[0]).Format("2006-01-02"); got != "2025-02-28" {
		t.Errorf("month-end Feb 2025 = %s, want 2025-02-28", got)
	}
	if got := funcs.SerialToDate(endPlan.Future[1]).Format("2006-01-02"); got != "2025-03-31" {
		t.Errorf("month-end Mar 2025 = %s, want 2025-03-31", got)
	}
}

func TestBuildForecastPlan_UnsortedNumericAndErrors(t *testing.T) {
	// Unsorted numeric periods with step 2.
	rawT := []value.Value{value.Number(6), value.Number(2), value.Number(4)}
	rawV := []value.Value{value.Number(60), value.Number(20), value.Number(40)}
	plan, err := BuildForecastPlan(rawT, rawV, "Период", "Показатель", ForecastOptions{Horizon: 2, Seasonality: 0, DataCompletion: 1, Aggregation: 1})
	if err != nil {
		t.Fatalf("numeric plan: %v", err)
	}
	if plan.History[0].Time != 2 || plan.History[2].Time != 6 {
		t.Fatalf("expected sorted history, got %+v", plan.History)
	}
	if math.Abs(plan.Future[0]-8) > 1e-9 || math.Abs(plan.Future[1]-10) > 1e-9 {
		t.Fatalf("future = %v, want [8 10]", plan.Future)
	}

	// Mismatched lengths.
	if _, err := BuildForecastPlan(rawT, rawV[:2], "", "", ForecastOptions{}); err == nil {
		t.Error("expected mismatched length error")
	}
	// Too many missing values (> 30%).
	missT := []value.Value{value.Number(1), value.Number(2), value.Number(3), value.Number(4)}
	missV := []value.Value{value.Number(10), value.Empty(), value.Empty(), value.Number(40)}
	if _, err := BuildForecastPlan(missT, missV, "", "", ForecastOptions{DataCompletion: 1}); err == nil {
		t.Error("expected >30% missing values error")
	}
	// Invalid confidence level.
	if _, err := BuildForecastPlan(rawT, rawV, "", "", ForecastOptions{IncludeConfInt: true, ConfidenceLevel: 1.0}); err == nil {
		t.Error("expected invalid confidence level error")
	}
}

func TestBuildChartData_MissingGapsAndDateFormat(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()

	dateSt := wb.Styles.Get(style.DefaultStyleID)
	dateSt.NumFmt = "dd.mm.yyyy"
	dateStID := wb.Styles.Intern(dateSt)

	put := func(r, c int32, v value.Value, stID uint32) {
		ref := coord.CellRef{Row: r, Col: c}
		rec := sh.Grid.GetRecord(ref)
		rec.StyleID = stID
		sh.Grid.ApplyValue(&rec, v)
		sh.Grid.SetRecord(ref, rec)
	}

	put(0, 0, value.String("Дата"), 0)
	put(0, 1, value.String("Факт"), 0)
	put(0, 2, value.String("Прогноз"), 0)

	put(1, 0, value.Number(funcs.DateToSerial(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))), dateStID)
	put(1, 1, value.Number(100), 0)
	// (1, 2) intentionally empty

	put(2, 0, value.Number(funcs.DateToSerial(time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC))), dateStID)
	// (2, 1) intentionally empty
	put(2, 2, value.Number(120), 0)

	cd, err := BuildChartData(wb, ChartSpec{
		ID:        "c1",
		SheetID:   sh.ID,
		Type:      ChartLine,
		DataRange: coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 2, Col: 2}},
	})
	if err != nil {
		t.Fatalf("BuildChartData: %v", err)
	}
	if cd.Categories[0] != "01.01.2025" || cd.Categories[1] != "01.02.2025" {
		t.Fatalf("formatted categories = %v, want [01.01.2025 01.02.2025]", cd.Categories)
	}
	if len(cd.Series[0].Missing) != 2 || cd.Series[0].Missing[0] || !cd.Series[0].Missing[1] {
		t.Fatalf("series 0 missing = %v, want [false true]", cd.Series[0].Missing)
	}
	if len(cd.Series[1].Missing) != 2 || !cd.Series[1].Missing[0] || cd.Series[1].Missing[1] {
		t.Fatalf("series 1 missing = %v, want [true false]", cd.Series[1].Missing)
	}
}
