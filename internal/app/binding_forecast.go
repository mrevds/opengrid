package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// PreviewForecastSheet computes a live chart preview and timeline summary for Data → Forecast Sheet
// without modifying the workbook.
func (a *App) PreviewForecastSheet(sheetID string, req dto.ForecastRequest) (dto.ForecastPreview, error) {
	a.mu.RLock()
	plan, timeNumFmt, valNumFmt, err := a.prepareForecastLocked(sheetID, req)
	a.mu.RUnlock()
	if err != nil {
		return dto.ForecastPreview{}, err
	}

	tmpWb := workbook.New()
	sh := tmpWb.ActiveSheet()
	populateForecastSheet(tmpWb, sh, plan, timeNumFmt, valNumFmt, "preview-forecast")

	eng := dag.NewEngine(funcs.NewDefaultRegistry())
	eng.RecalcAll(tmpWb)

	// Verify that the first forecast formula evaluated to a number (not #NUM!/#N/A).
	firstForecastRow := int32(len(plan.History) + 1)
	if v := sh.ValueAt(coord.CellRef{Row: firstForecastRow, Col: 2}); v.IsError() {
		return dto.ForecastPreview{}, fmt.Errorf("не удалось построить прогноз (%s): проверьте шаг дат и данные", v.Err.String())
	}

	var chData analysis.ChartData
	if len(sh.Charts) > 0 {
		chData, err = analysis.BuildChartData(tmpWb, sh.Charts[0])
		if err != nil {
			return dto.ForecastPreview{}, err
		}
	}

	seasonDetected := plan.Options.Seasonality
	if seasonDetected == 1 {
		// Evaluate detected seasonality via FORECAST.ETS.SEASONALITY on the copied history.
		lastHistRow := len(plan.History) + 1
		ref := coord.CellRef{Row: 0, Col: 10}
		rec := sh.Grid.GetRecord(ref)
		rec.FormulaID = sh.InternFormula(fmt.Sprintf("=FORECAST.ETS.SEASONALITY($B$2:$B$%d,$A$2:$A$%d,%d,%d)",
			lastHistRow, lastHistRow, plan.Options.DataCompletion, plan.Options.Aggregation))
		sh.Grid.SetRecord(ref, rec)
		eng.RecalcAll(tmpWb)
		if sv := sh.ValueAt(ref); sv.Kind == value.KindNumber {
			seasonDetected = int(math.Round(sv.Num))
		} else {
			seasonDetected = 0
		}
	}

	endVal := value.Number(plan.Future[len(plan.Future)-1])
	endLabel := numfmt.Format(endVal, timeNumFmt)
	return dto.ForecastPreview{
		Chart:        chData,
		HistoryCount: len(plan.History),
		StepLabel:    analysis.ForecastStepLabel(plan.Timeline, numfmt.IsDateFormat(timeNumFmt)),
		EndLabel:     endLabel,
		Seasonality:  seasonDetected,
	}, nil
}

// CreateForecastSheet implements Data → Forecast Sheet: builds a new worksheet containing the
// chronological history, live FORECAST.ETS and FORECAST.ETS.CONFINT formulas, optional
// FORECAST.ETS.STAT metrics, and an embedded chart. Reversible as a single Undo step.
func (a *App) CreateForecastSheet(sheetID string, req dto.ForecastRequest) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	plan, timeNumFmt, valNumFmt, err := a.prepareForecastLocked(sheetID, req)
	if err != nil {
		return dto.MutationResponse{}, err
	}

	// Validate on an isolated workbook first so invalid ETS setups fail cleanly before creating a sheet.
	tmpWb := workbook.New()
	tmpSh := tmpWb.ActiveSheet()
	populateForecastSheet(tmpWb, tmpSh, plan, timeNumFmt, valNumFmt, "validate-forecast")
	dag.NewEngine(funcs.NewDefaultRegistry()).RecalcAll(tmpWb)
	firstForecastRow := int32(len(plan.History) + 1)
	if v := tmpSh.ValueAt(coord.CellRef{Row: firstForecastRow, Col: 2}); v.IsError() {
		return dto.MutationResponse{}, fmt.Errorf("не удалось построить прогноз (%s): проверьте шаг дат и данные", v.Err.String())
	}

	sheetName := a.uniqueSheetNameLocked("Прогноз")
	a.nextID++
	chartID := fmt.Sprintf("ch-%d", a.nextID)

	cs, err := a.history.Execute(a.wb, &command.CreateSheetCommand{
		LabelText:      "Лист прогноза",
		SheetName:      sheetName,
		RecalcOnChange: true,
		Populate: func(sh *workbook.Sheet) error {
			populateForecastSheet(a.wb, sh, plan, timeNumFmt, valNumFmt, chartID)
			return nil
		},
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// prepareForecastLocked extracts the timeline and values vectors and builds a validated ForecastPlan.
func (a *App) prepareForecastLocked(sheetID string, req dto.ForecastRequest) (analysis.ForecastPlan, string, string, error) {
	tSh, tRg, err := a.parseSheetRangeLocked(sheetID, req.TimelineRange)
	if err != nil {
		return analysis.ForecastPlan{}, "", "", fmt.Errorf("диапазон дат: %w", err)
	}
	vSh, vRg, err := a.parseSheetRangeLocked(sheetID, req.ValuesRange)
	if err != nil {
		return analysis.ForecastPlan{}, "", "", fmt.Errorf("диапазон значений: %w", err)
	}
	rawTime, timeNumFmt, fallbackTimeHdr, err := extractVectorCells(a.wb, tSh, tRg, "диапазон дат")
	if err != nil {
		return analysis.ForecastPlan{}, "", "", err
	}
	rawVal, valNumFmt, fallbackValHdr, err := extractVectorCells(a.wb, vSh, vRg, "диапазон значений")
	if err != nil {
		return analysis.ForecastPlan{}, "", "", err
	}
	if fallbackTimeHdr == "" && !numfmt.IsDateFormat(timeNumFmt) {
		fallbackTimeHdr = "Период"
	}
	opt := analysis.ForecastOptions{
		Horizon:         req.Horizon,
		IncludeConfInt:  req.IncludeConfInt,
		ConfidenceLevel: req.ConfidenceLevel,
		Seasonality:     req.Seasonality,
		DataCompletion:  req.DataCompletion,
		Aggregation:     req.Aggregation,
		ChartType:       workbook.ChartType(req.ChartType),
		IncludeStats:    req.IncludeStats,
	}
	plan, err := analysis.BuildForecastPlan(rawTime, rawVal, fallbackTimeHdr, fallbackValHdr, opt)
	if err != nil {
		return analysis.ForecastPlan{}, "", "", err
	}
	return plan, timeNumFmt, valNumFmt, nil
}

// extractVectorCells reads a 1D (single-column or single-row) range, returns its cell values,
// the first numeric cell's number format, and an optional adjacent label immediately above/left.
func extractVectorCells(wb *workbook.Workbook, sh *workbook.Sheet, rg coord.RangeRef, label string) ([]value.Value, string, string, error) {
	rg = rg.Normalize()
	rows := rg.End.Row - rg.Start.Row + 1
	cols := rg.End.Col - rg.Start.Col + 1
	if rows > 1 && cols > 1 {
		return nil, "", "", fmt.Errorf("%s должен быть одним столбцом или одной строкой", label)
	}
	vertical := cols == 1
	n := rows
	if !vertical {
		n = cols
	}
	vals := make([]value.Value, n)
	var numFmt string
	for i := int32(0); i < n; i++ {
		var ref coord.CellRef
		if vertical {
			ref = coord.CellRef{Row: rg.Start.Row + i, Col: rg.Start.Col}
		} else {
			ref = coord.CellRef{Row: rg.Start.Row, Col: rg.Start.Col + i}
		}
		rec := sh.Grid.GetRecord(ref)
		v := sh.Grid.RecordToValue(rec)
		vals[i] = v
		if numFmt == "" && v.Kind == value.KindNumber {
			numFmt = wb.Styles.Get(rec.StyleID).NumFmt
		}
	}

	// Peek at the adjacent cell above/left when the range itself starts with numeric data.
	var adjacentHeader string
	if len(vals) > 0 && vals[0].Kind == value.KindNumber {
		var hdrRef coord.CellRef
		hasAdj := false
		if vertical && rg.Start.Row > 0 {
			hdrRef = coord.CellRef{Row: rg.Start.Row - 1, Col: rg.Start.Col}
			hasAdj = true
		} else if !vertical && rg.Start.Col > 0 {
			hdrRef = coord.CellRef{Row: rg.Start.Row, Col: rg.Start.Col - 1}
			hasAdj = true
		}
		if hasAdj {
			hv := sh.ValueAt(hdrRef)
			if hv.Kind == value.KindString {
				adjacentHeader = strings.TrimSpace(hv.Str)
			}
		}
	}
	return vals, numFmt, adjacentHeader, nil
}

// uniqueSheetNameLocked returns base if unused, otherwise "base 2", "base 3", ...
func (a *App) uniqueSheetNameLocked(base string) string {
	if _, err := a.wb.SheetByName(base); err != nil {
		return base
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s %d", base, i)
		if _, err := a.wb.SheetByName(cand); err != nil {
			return cand
		}
	}
}

// populateForecastSheet materializes a ForecastPlan onto sh with live FORECAST.ETS formulas,
// styling, optional statistics table, and an anchored embedded chart.
func populateForecastSheet(
	wb *workbook.Workbook,
	sh *workbook.Sheet,
	plan analysis.ForecastPlan,
	timeNumFmt, valNumFmt string,
	chartID string,
) {
	baseSt := wb.Styles.Get(style.DefaultStyleID)

	hdrSt := baseSt
	hdrSt.Font.Bold = true
	hdrSt.FillColor = "#E8EEF5"
	hdrSt.Borders.Bottom = style.BorderSide{Line: style.BorderThin, Color: "#CBD5E1"}
	hdrStyleID := wb.Styles.Intern(hdrSt)

	timeSt := baseSt
	timeSt.NumFmt = timeNumFmt
	timeStyleID := wb.Styles.Intern(timeSt)

	valSt := baseSt
	valSt.NumFmt = valNumFmt
	valStyleID := wb.Styles.Intern(valSt)

	forecastFmt := valNumFmt
	if forecastFmt == "" {
		forecastFmt = "#,##0.00"
	}
	fcSt := baseSt
	fcSt.NumFmt = forecastFmt
	fcStyleID := wb.Styles.Intern(fcSt)

	statNumSt := baseSt
	statNumSt.NumFmt = "0.000"
	statNumStyleID := wb.Styles.Intern(statNumSt)

	putVal := func(r, c int32, v value.Value, stID uint32) {
		ref := coord.CellRef{Row: r, Col: c}
		rec := sh.Grid.GetRecord(ref)
		rec.StyleID = stID
		sh.Grid.ApplyValue(&rec, v)
		sh.Grid.SetRecord(ref, rec)
	}
	putFormula := func(r, c int32, formula string, stID uint32) {
		ref := coord.CellRef{Row: r, Col: c}
		rec := sh.Grid.GetRecord(ref)
		rec.StyleID = stID
		rec.FormulaID = sh.InternFormula(formula)
		sh.Grid.ApplyValue(&rec, value.Empty())
		sh.Grid.SetRecord(ref, rec)
	}

	opt := plan.Options
	lastTableCol := int32(2)
	putVal(0, 0, value.String(plan.TimeHeader), hdrStyleID)
	putVal(0, 1, value.String(plan.ValueHeader), hdrStyleID)
	putVal(0, 2, value.String("Прогноз ("+plan.ValueHeader+")"), hdrStyleID)
	if opt.IncludeConfInt {
		lastTableCol = 4
		pct := formatConfidencePct(opt.ConfidenceLevel)
		putVal(0, 3, value.String("Нижняя граница ("+pct+")"), hdrStyleID)
		putVal(0, 4, value.String("Верхняя граница ("+pct+")"), hdrStyleID)
	}

	nHist := len(plan.History)
	lastHistRow := nHist + 1 // 1-based Excel row of the last historical observation
	valRange := fmt.Sprintf("$B$2:$B$%d", lastHistRow)
	timeRange := fmt.Sprintf("$A$2:$A$%d", lastHistRow)
	confStr := strconv.FormatFloat(opt.ConfidenceLevel, 'f', -1, 64)

	for i, pt := range plan.History {
		r := int32(i + 1)
		putVal(r, 0, value.Number(pt.Time), timeStyleID)
		if pt.Val.Kind != value.KindEmpty {
			putVal(r, 1, pt.Val, valStyleID)
		}
	}

	// Bridge cell on the last historical row so forecast and confidence lines join the history seamlessly.
	bridgeRowIdx := int32(nHist)
	bridgeFormula := fmt.Sprintf("=B%d", lastHistRow)
	if plan.History[nHist-1].Val.Kind == value.KindEmpty {
		bridgeFormula = fmt.Sprintf("=FORECAST.ETS(A%d,%s,%s,%d,%d,%d)",
			lastHistRow, valRange, timeRange, opt.Seasonality, opt.DataCompletion, opt.Aggregation)
	}
	putFormula(bridgeRowIdx, 2, bridgeFormula, valStyleID)
	if opt.IncludeConfInt {
		putFormula(bridgeRowIdx, 3, bridgeFormula, valStyleID)
		putFormula(bridgeRowIdx, 4, bridgeFormula, valStyleID)
	}

	// Forecast horizon rows with live Excel-compatible FORECAST.ETS formulas.
	for k, t := range plan.Future {
		r := int32(nHist + 1 + k)
		rowNum := int(r) + 1
		putVal(r, 0, value.Number(t), timeStyleID)
		putFormula(r, 2, fmt.Sprintf("=FORECAST.ETS(A%d,%s,%s,%d,%d,%d)",
			rowNum, valRange, timeRange, opt.Seasonality, opt.DataCompletion, opt.Aggregation), fcStyleID)
		if opt.IncludeConfInt {
			ci := fmt.Sprintf("FORECAST.ETS.CONFINT(A%d,%s,%s,%s,%d,%d,%d)",
				rowNum, valRange, timeRange, confStr, opt.Seasonality, opt.DataCompletion, opt.Aggregation)
			putFormula(r, 3, fmt.Sprintf("=C%d-%s", rowNum, ci), fcStyleID)
			putFormula(r, 4, fmt.Sprintf("=C%d+%s", rowNum, ci), fcStyleID)
		}
	}

	sh.SetColWidth(0, 120)
	sh.SetColWidth(1, 130)
	sh.SetColWidth(2, 150)
	if opt.IncludeConfInt {
		sh.SetColWidth(3, 165)
		sh.SetColWidth(4, 165)
	}

	chartCol := lastTableCol + 2
	chartRow := int32(0)

	if opt.IncludeStats {
		statCol := chartCol
		putVal(0, statCol, value.String("Статистика"), hdrStyleID)
		putVal(0, statCol+1, value.String("Значение"), hdrStyleID)
		stats := []struct {
			label   string
			formula string
			stID    uint32
		}{
			{"Альфа (уровень)", fmt.Sprintf("=FORECAST.ETS.STAT(%s,%s,1,%d,%d,%d)", valRange, timeRange, opt.Seasonality, opt.DataCompletion, opt.Aggregation), statNumStyleID},
			{"Бета (тренд)", fmt.Sprintf("=FORECAST.ETS.STAT(%s,%s,2,%d,%d,%d)", valRange, timeRange, opt.Seasonality, opt.DataCompletion, opt.Aggregation), statNumStyleID},
			{"Гамма (сезонность)", fmt.Sprintf("=FORECAST.ETS.STAT(%s,%s,3,%d,%d,%d)", valRange, timeRange, opt.Seasonality, opt.DataCompletion, opt.Aggregation), statNumStyleID},
			{"MASE", fmt.Sprintf("=FORECAST.ETS.STAT(%s,%s,4,%d,%d,%d)", valRange, timeRange, opt.Seasonality, opt.DataCompletion, opt.Aggregation), statNumStyleID},
			{"SMAPE", fmt.Sprintf("=FORECAST.ETS.STAT(%s,%s,5,%d,%d,%d)", valRange, timeRange, opt.Seasonality, opt.DataCompletion, opt.Aggregation), statNumStyleID},
			{"MAE", fmt.Sprintf("=FORECAST.ETS.STAT(%s,%s,6,%d,%d,%d)", valRange, timeRange, opt.Seasonality, opt.DataCompletion, opt.Aggregation), statNumStyleID},
			{"RMSE", fmt.Sprintf("=FORECAST.ETS.STAT(%s,%s,7,%d,%d,%d)", valRange, timeRange, opt.Seasonality, opt.DataCompletion, opt.Aggregation), statNumStyleID},
			{"Сезонность (период)", fmt.Sprintf("=FORECAST.ETS.SEASONALITY(%s,%s,%d,%d)", valRange, timeRange, opt.DataCompletion, opt.Aggregation), style.DefaultStyleID},
		}
		for i, st := range stats {
			r := int32(i + 1)
			putVal(r, statCol, value.String(st.label), style.DefaultStyleID)
			putFormula(r, statCol+1, st.formula, st.stID)
		}
		sh.SetColWidth(statCol, 175)
		sh.SetColWidth(statCol+1, 110)
		chartRow = int32(len(stats) + 2)
	}

	lastForecastRowIdx := int32(nHist + len(plan.Future))
	anchor := coord.CellRef{Row: chartRow, Col: chartCol}
	chX, chY := sh.AnchorToPixel(anchor, 4, 4)
	chSpec := workbook.ChartSpec{
		ID:        chartID,
		SheetID:   sh.ID,
		Title:     "Прогноз: " + plan.ValueHeader,
		Type:      opt.ChartType,
		DataRange: coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: lastForecastRowIdx, Col: lastTableCol}},
		X:         chX,
		Y:         chY,
		Width:     520,
		Height:    320,
		Anchor:    &anchor,
		OffX:      4,
		OffY:      4,
	}
	sh.Charts = append(sh.Charts, chSpec)
}

func formatConfidencePct(level float64) string {
	pct := level * 100
	if math.Abs(pct-math.Round(pct)) < 1e-6 {
		return fmt.Sprintf("%.0f%%", math.Round(pct))
	}
	return fmt.Sprintf("%.1f%%", pct)
}
