package analysis

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// MaxForecastHorizon caps the number of generated future periods to keep sheets responsive.
const MaxForecastHorizon = 500

// ForecastPoint is one historical (timeline, value) observation.
// Val may be KindNumber or KindEmpty (missing value handled by FORECAST.ETS data_completion).
type ForecastPoint struct {
	Time float64
	Val  value.Value
}

// ForecastOptions configures a Forecast Sheet (Excel Data → Forecast Sheet).
type ForecastOptions struct {
	Horizon         int                // Number of future periods (>= 1, default 6)
	IncludeConfInt  bool               // Include lower and upper confidence bound columns
	ConfidenceLevel float64            // Confidence level in (0, 1), e.g. 0.95
	Seasonality     int                // 1 = auto, 0 = none, >= 2 = explicit seasonal period
	DataCompletion  int                // 1 = linear interpolation, 0 = fill missing with zeros
	Aggregation     int                // 1=AVERAGE, 2=COUNT, 3=COUNTA, 4=MAX, 5=MEDIAN, 6=MIN, 7=SUM
	ChartType       workbook.ChartType // ChartLine (default) or ChartColumn
	IncludeStats    bool               // Add FORECAST.ETS.STAT summary block
}

// ForecastTimeline describes the detected step of a historical timeline.
type ForecastTimeline struct {
	Step       float64 // Numeric step (or average days per step for monthly timelines)
	Monthly    bool    // True for calendar monthly/quarterly/yearly progression
	MonthStep  int     // Months per step when Monthly is true
	AllEndOfMo bool    // True when every historical monthly date falls on the last day of its month
	GridLen    int     // Total number of timeline slots between first and last timestamp
	Missing    int     // Number of missing value slots on the timeline grid
}

// ForecastPlan holds the validated historical rows, generated future timestamps, headers,
// and normalized options ready to materialize onto a worksheet.
type ForecastPlan struct {
	TimeHeader  string
	ValueHeader string
	History     []ForecastPoint
	Future      []float64
	Timeline    ForecastTimeline
	Options     ForecastOptions
}

// NormalizeForecastOptions fills defaults and validates ForecastOptions.
func NormalizeForecastOptions(opt ForecastOptions) (ForecastOptions, error) {
	if opt.Horizon == 0 {
		opt.Horizon = 6
	}
	if opt.Horizon < 1 || opt.Horizon > MaxForecastHorizon {
		return ForecastOptions{}, fmt.Errorf("число периодов прогноза должно быть от 1 до %d", MaxForecastHorizon)
	}
	if opt.IncludeConfInt {
		if opt.ConfidenceLevel == 0 {
			opt.ConfidenceLevel = 0.95
		}
		if opt.ConfidenceLevel <= 0 || opt.ConfidenceLevel >= 1 {
			return ForecastOptions{}, fmt.Errorf("доверительный интервал должен быть больше 0%% и меньше 100%%")
		}
	}
	if opt.Seasonality < 0 {
		return ForecastOptions{}, fmt.Errorf("сезонность не может быть отрицательной")
	}
	if opt.DataCompletion != 0 && opt.DataCompletion != 1 {
		return ForecastOptions{}, fmt.Errorf("некорректный способ заполнения пропусков")
	}
	if opt.Aggregation == 0 {
		opt.Aggregation = 1
	}
	if opt.Aggregation < 1 || opt.Aggregation > 7 {
		return ForecastOptions{}, fmt.Errorf("некорректная функция агрегации дубликатов")
	}
	switch opt.ChartType {
	case "", workbook.ChartLine:
		opt.ChartType = workbook.ChartLine
	case workbook.ChartColumn:
	default:
		return ForecastOptions{}, fmt.Errorf("для листа прогноза поддерживаются график или гистограмма")
	}
	return opt, nil
}

// BuildForecastPlan validates raw timeline/value vectors (with optional header cells),
// sorts history chronologically, detects the timeline step using the same rules as FORECAST.ETS,
// and generates future timeline timestamps.
func BuildForecastPlan(
	rawTime, rawVal []value.Value,
	fallbackTimeHeader, fallbackValueHeader string,
	opt ForecastOptions,
) (ForecastPlan, error) {
	normOpt, err := NormalizeForecastOptions(opt)
	if err != nil {
		return ForecastPlan{}, err
	}
	if len(rawTime) != len(rawVal) {
		return ForecastPlan{}, fmt.Errorf("диапазоны дат (%d) и значений (%d) должны быть одинаковой длины", len(rawTime), len(rawVal))
	}
	if len(rawTime) < 2 {
		return ForecastPlan{}, fmt.Errorf("для прогноза нужно минимум 2 строки с данными")
	}

	timeHeader := strings.TrimSpace(fallbackTimeHeader)
	valHeader := strings.TrimSpace(fallbackValueHeader)
	start := 0
	// Strip a header row when the first entry is text and the second timeline cell is numeric.
	if len(rawTime) >= 3 && rawTime[1].Kind == value.KindNumber &&
		(rawTime[0].Kind == value.KindString || rawVal[0].Kind == value.KindString) {
		if rawTime[0].Kind == value.KindString && strings.TrimSpace(rawTime[0].Str) != "" {
			timeHeader = strings.TrimSpace(rawTime[0].Str)
		}
		if rawVal[0].Kind == value.KindString && strings.TrimSpace(rawVal[0].Str) != "" {
			valHeader = strings.TrimSpace(rawVal[0].Str)
		}
		start = 1
	}
	if timeHeader == "" {
		timeHeader = "Дата"
	}
	if valHeader == "" {
		valHeader = "Значения"
	}

	hist := make([]ForecastPoint, 0, len(rawTime)-start)
	for i := start; i < len(rawTime); i++ {
		tv := rawTime[i]
		vv := rawVal[i]
		if tv.IsError() {
			return ForecastPlan{}, fmt.Errorf("ошибка %s в диапазоне дат (элемент %d)", tv.Err.String(), i+1)
		}
		if vv.IsError() {
			return ForecastPlan{}, fmt.Errorf("ошибка %s в диапазоне значений (элемент %d)", vv.Err.String(), i+1)
		}
		if tv.Kind != value.KindNumber {
			return ForecastPlan{}, fmt.Errorf("в диапазоне дат должны быть числа или даты (элемент %d)", i+1)
		}
		if vv.Kind != value.KindEmpty && vv.Kind != value.KindNumber {
			return ForecastPlan{}, fmt.Errorf("в диапазоне значений должны быть числа или пустые ячейки (элемент %d)", i+1)
		}
		hist = append(hist, ForecastPoint{Time: tv.Num, Val: vv})
	}
	if len(hist) < 2 {
		return ForecastPlan{}, fmt.Errorf("для прогноза нужно минимум 2 точки с данными")
	}

	// Preserve relative order of identical timestamps while sorting chronologically.
	slices.SortStableFunc(hist, func(a, b ForecastPoint) int {
		if a.Time < b.Time {
			return -1
		}
		if a.Time > b.Time {
			return 1
		}
		return 0
	})

	tl, err := detectForecastTimeline(hist, normOpt.Aggregation)
	if err != nil {
		return ForecastPlan{}, err
	}
	future := nextTimelinePoints(hist[len(hist)-1].Time, tl, normOpt.Horizon)

	return ForecastPlan{
		TimeHeader:  timeHeader,
		ValueHeader: valHeader,
		History:     hist,
		Future:      future,
		Timeline:    tl,
		Options:     normOpt,
	}, nil
}

// detectForecastTimeline mirrors parseETSSeries in internal/core/formula/funcs/excel_gaps2_stats.go
// so generated future timestamps land on exact integer horizons in FORECAST.ETS.
func detectForecastTimeline(hist []ForecastPoint, agg int) (ForecastTimeline, error) {
	type uniqPt struct {
		t       float64
		present bool
	}
	var uniq []uniqPt
	for i := 0; i < len(hist); {
		j := i + 1
		for j < len(hist) && math.Abs(hist[j].Time-hist[i].Time) <= 1e-9 {
			j++
		}
		hasNum := false
		for k := i; k < j; k++ {
			if hist[k].Val.Kind == value.KindNumber {
				hasNum = true
				break
			}
		}
		// COUNT (2) and COUNTA (3) always produce a numeric value even when all values are empty.
		present := hasNum || agg == 2 || agg == 3
		uniq = append(uniq, uniqPt{t: hist[i].Time, present: present})
		i = j
	}
	if len(uniq) < 2 {
		return ForecastTimeline{}, fmt.Errorf("в шкале времени должно быть минимум 2 разные даты или периода")
	}

	minDiff := math.Inf(1)
	for i := 1; i < len(uniq); i++ {
		d := uniq[i].t - uniq[i-1].t
		if d > 0 && d < minDiff {
			minDiff = d
		}
	}
	if math.IsInf(minDiff, 1) || minDiff <= 0 {
		return ForecastTimeline{}, fmt.Errorf("не удалось определить шаг шкалы времени")
	}

	isUniformNumeric := true
	for i := 1; i < len(uniq); i++ {
		d := uniq[i].t - uniq[i-1].t
		k := math.Round(d / minDiff)
		if k < 1 || math.Abs(d-k*minDiff) > 1e-6*math.Max(1, minDiff) {
			isUniformNumeric = false
			break
		}
	}

	var tl ForecastTimeline
	var present []bool

	if isUniformNumeric {
		total := int(math.Round((uniq[len(uniq)-1].t-uniq[0].t)/minDiff)) + 1
		if total < 2 || total > 100000 {
			return ForecastTimeline{}, fmt.Errorf("шкала времени содержит слишком много пропущенных интервалов")
		}
		tl = ForecastTimeline{Step: minDiff, GridLen: total}
		present = make([]bool, total)
		for _, u := range uniq {
			idx := int(math.Round((u.t - uniq[0].t) / minDiff))
			if idx >= 0 && idx < total && u.present {
				present[idx] = true
			}
		}
	} else {
		// Check monthly / quarterly / yearly calendar date progression.
		months := make([]int, len(uniq))
		allEnd := true
		for i, u := range uniq {
			if math.Abs(u.t-math.Round(u.t)) > 1e-6 || u.t < 1 {
				return ForecastTimeline{}, fmt.Errorf("шкала времени должна идти с постоянным шагом (дни, недели, месяцы, кварталы или числа)")
			}
			d := funcs.SerialToDate(math.Round(u.t))
			months[i] = d.Year()*12 + int(d.Month()) - 1
			if d.AddDate(0, 0, 1).Day() != 1 {
				allEnd = false
			}
		}
		minM := 1 << 30
		for i := 1; i < len(months); i++ {
			dm := months[i] - months[i-1]
			if dm <= 0 {
				return ForecastTimeline{}, fmt.Errorf("шкала времени должна идти с постоянным шагом")
			}
			if dm < minM {
				minM = dm
			}
		}
		for i := 1; i < len(months); i++ {
			if (months[i]-months[i-1])%minM != 0 {
				return ForecastTimeline{}, fmt.Errorf("шкала времени должна идти с постоянным шагом (например, каждый месяц или квартал)")
			}
		}
		total := (months[len(months)-1]-months[0])/minM + 1
		if total < 2 || total > 100000 {
			return ForecastTimeline{}, fmt.Errorf("шкала времени содержит слишком много пропущенных интервалов")
		}
		tl = ForecastTimeline{
			Step:       (uniq[len(uniq)-1].t - uniq[0].t) / float64(total-1),
			Monthly:    true,
			MonthStep:  minM,
			AllEndOfMo: allEnd,
			GridLen:    total,
		}
		present = make([]bool, total)
		for i, u := range uniq {
			idx := (months[i] - months[0]) / minM
			if idx >= 0 && idx < total && u.present {
				present[idx] = true
			}
		}
	}

	missing := 0
	for _, ok := range present {
		if !ok {
			missing++
		}
	}
	tl.Missing = missing
	if missing == len(present) || float64(missing) > 0.30*float64(len(present))+1e-12 {
		return ForecastTimeline{}, fmt.Errorf("слишком много пропущенных значений (больше 30%% точек шкалы времени)")
	}
	return tl, nil
}

// nextTimelinePoints produces horizon timestamps after tEnd following tl's step.
func nextTimelinePoints(tEnd float64, tl ForecastTimeline, horizon int) []float64 {
	out := make([]float64, horizon)
	if tl.Monthly {
		base := funcs.SerialToDate(math.Round(tEnd))
		baseYM := base.Year()*12 + int(base.Month()) - 1
		for k := 1; k <= horizon; k++ {
			ym := baseYM + k*tl.MonthStep
			y := ym / 12
			m := time.Month(ym%12 + 1)
			lastDay := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
			day := base.Day()
			if tl.AllEndOfMo || day > lastDay {
				day = lastDay
			}
			out[k-1] = funcs.DateToSerial(time.Date(y, m, day, 0, 0, 0, 0, time.UTC))
		}
		return out
	}
	for k := 1; k <= horizon; k++ {
		out[k-1] = tEnd + float64(k)*tl.Step
	}
	return out
}

// ForecastStepLabel returns a short Russian description of the detected timeline step.
func ForecastStepLabel(tl ForecastTimeline, isDate bool) string {
	if tl.Monthly {
		switch tl.MonthStep {
		case 1:
			return "1 мес."
		case 3:
			return "1 квартал"
		case 12:
			return "1 год"
		default:
			return fmt.Sprintf("%d мес.", tl.MonthStep)
		}
	}
	if isDate {
		rounded := math.Round(tl.Step)
		if math.Abs(tl.Step-rounded) < 1e-6 {
			switch int(rounded) {
			case 1:
				return "1 день"
			case 7:
				return "1 неделя"
			case 14:
				return "2 недели"
			default:
				return fmt.Sprintf("%d дн.", int(rounded))
			}
		}
	}
	if math.Abs(tl.Step-math.Round(tl.Step)) < 1e-9 {
		return fmt.Sprintf("%.0f", tl.Step)
	}
	return fmt.Sprintf("%.4g", tl.Step)
}
