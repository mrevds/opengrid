package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

const (
	maxFillSeriesCells = 100_000
	maxMultiInputCells = 50_000
)

func cellsEqualForDiff(sh *workbook.Sheet, a, b coord.CellRef) bool {
	va := sh.ValueAt(a)
	vb := sh.ValueAt(b)
	if va.Kind != vb.Kind {
		return false
	}
	switch va.Kind {
	case value.KindEmpty:
		return true
	case value.KindNumber:
		return math.Abs(va.Num-vb.Num) <= 1e-12
	case value.KindString:
		return strings.EqualFold(va.Str, vb.Str)
	case value.KindBool:
		return va.Bool == vb.Bool
	case value.KindError:
		return va.Err == vb.Err
	default:
		return va.DisplayString() == vb.DisplayString()
	}
}

// SetMultiSelectionInput implements Excel's Ctrl+Enter: writes raw (shifting relative formulas
// from (anchorRow, anchorCol)) into every cell of all selected ranges in a single Undo step.
func (a *App) SetMultiSelectionInput(sheetID string, anchorRow, anchorCol int32, ranges []dto.MergeDTO, raw string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if len(ranges) == 0 {
		ranges = []dto.MergeDTO{{R1: anchorRow, C1: anchorCol, R2: anchorRow, C2: anchorCol}}
	}

	seen := make(map[coord.CellRef]struct{})
	var targets []coord.CellRef
	for _, r := range ranges {
		rg := rangeOf(r.R1, r.C1, r.R2, r.C2)
		if err := a.checkRangeEditableLocked(sheetID, rg); err != nil {
			return dto.MutationResponse{}, err
		}
		for row := rg.Start.Row; row <= rg.End.Row; row++ {
			for col := rg.Start.Col; col <= rg.End.Col; col++ {
				ref := coord.CellRef{Row: row, Col: col}
				if _, dup := seen[ref]; dup {
					continue
				}
				if sh.DataTableAt(ref) >= 0 {
					return dto.MutationResponse{}, fmt.Errorf("cell %s belongs to a data table", ref.String())
				}
				seen[ref] = struct{}{}
				targets = append(targets, ref)
				if len(targets) > maxMultiInputCells {
					return dto.MutationResponse{}, fmt.Errorf("too many cells to fill at once (max %d)", maxMultiInputCells)
				}
			}
		}
	}

	isFormula := strings.HasPrefix(strings.TrimSpace(raw), "=")
	if a.settings.R1C1 && isFormula {
		raw = ast.FormulaR1C1ToA1(raw, coord.CellRef{Row: anchorRow, Col: anchorCol})
	}
	cmds := make([]command.Command, 0, len(targets))
	for _, ref := range targets {
		cellRaw := raw
		if isFormula && (ref.Row != anchorRow || ref.Col != anchorCol) {
			cellRaw = dag.ShiftFormula(raw, ref.Row-anchorRow, ref.Col-anchorCol)
		}
		cmds = append(cmds, &command.SetCellInputCommand{
			SheetID: sheetID,
			Ref:     ref,
			Raw:     cellRaw,
		})
	}
	if len(cmds) == 0 {
		return a.mutationRespLocked(sheetID, false), nil
	}
	if _, err := a.history.Execute(a.wb, &command.BatchCommand{
		Name:     "Fill Selection",
		Commands: cmds,
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// FillSeries implements Home -> Fill -> Series: linear, geometric growth,
// calendar date progressions (day, weekday, month, year), optional stop value, and linear/growth trend.
func (a *App) FillSeries(sheetID string, req dto.FillSeriesRequest) (dto.MutationResponse, error) {
	rg := rangeOf(req.R1, req.C1, req.R2, req.C2)
	byCols := strings.EqualFold(req.Direction, "cols")
	if req.Direction == "" {
		byCols = (rg.End.Row - rg.Start.Row) >= (rg.End.Col - rg.Start.Col)
	}

	sType := strings.ToLower(strings.TrimSpace(req.SeriesType))
	if sType == "" {
		sType = "linear"
	}
	if sType == "autofill" {
		src := rg
		if byCols {
			src.End.Row = src.Start.Row
		} else {
			src.End.Col = src.Start.Col
		}
		if src == rg {
			return dto.MutationResponse{}, fmt.Errorf("select more than one cell for AutoFill")
		}
		return a.AutoFill(sheetID, src.Start.Row, src.Start.Col, src.End.Row, src.End.Col, rg.Start.Row, rg.Start.Col, rg.End.Row, rg.End.Col)
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}

	switch sType {
	case "linear", "growth", "date":
	default:
		return dto.MutationResponse{}, fmt.Errorf("unknown series type %q", req.SeriesType)
	}
	dateUnit := strings.ToLower(strings.TrimSpace(req.DateUnit))
	if dateUnit == "" {
		dateUnit = "day"
	}
	if sType == "date" {
		switch dateUnit {
		case "day", "weekday", "month", "year":
		default:
			return dto.MutationResponse{}, fmt.Errorf("unknown date unit %q", req.DateUnit)
		}
	}

	// Determine number of parallel lanes (columns when filling down, rows when filling right) and lane length.
	singleCellExpand := rg.Start == rg.End && req.HasStop
	if rg.Start == rg.End && !req.HasStop {
		return dto.MutationResponse{}, fmt.Errorf("select a range to fill or specify a stop value")
	}

	var lanes, span int32
	if byCols {
		lanes = rg.End.Col - rg.Start.Col + 1
		span = rg.End.Row - rg.Start.Row + 1
	} else {
		lanes = rg.End.Row - rg.Start.Row + 1
		span = rg.End.Col - rg.Start.Col + 1
	}

	var cmds []command.Command
	maxWrittenR, maxWrittenC := rg.End.Row, rg.End.Col

	dateFmtStyleID := uint32(0)
	getDateStyleID := func(base uint32) uint32 {
		st := a.wb.Styles.Get(base)
		if numfmt.IsDateFormat(st.NumFmt) {
			return base
		}
		if dateFmtStyleID == 0 {
			ds := st
			ds.NumFmt = "dd.mm.yyyy"
			dateFmtStyleID = a.wb.Styles.Intern(ds)
		}
		return dateFmtStyleID
	}

	for lane := int32(0); lane < lanes; lane++ {
		cellAt := func(idx int32) coord.CellRef {
			if byCols {
				return coord.CellRef{Row: rg.Start.Row + idx, Col: rg.Start.Col + lane}
			}
			return coord.CellRef{Row: rg.Start.Row + lane, Col: rg.Start.Col + idx}
		}

		startRef := cellAt(0)
		startRec := sh.Grid.GetRecord(startRef)
		startVal := sh.Grid.RecordToValue(startRec)
		if startVal.Kind != value.KindNumber {
			return dto.MutationResponse{}, fmt.Errorf("starting cell %s must contain a number or date", startRef.String())
		}
		v0 := startVal.Num
		step := req.Step

		if req.Trend {
			if span < 2 {
				return dto.MutationResponse{}, fmt.Errorf("select at least 2 cells for Trend")
			}
			// Find the last numeric cell in the lane.
			lastIdx := int32(0)
			lastVal := v0
			for i := span - 1; i >= 1; i-- {
				v := sh.ValueAt(cellAt(i))
				if v.Kind == value.KindNumber {
					lastIdx = i
					lastVal = v.Num
					break
				}
			}
			if lastIdx == 0 {
				return dto.MutationResponse{}, fmt.Errorf("include at least two numeric values in the range for Trend")
			}
			if sType == "growth" {
				if v0 <= 0 || lastVal <= 0 {
					return dto.MutationResponse{}, fmt.Errorf("geometric growth trend requires positive values")
				}
				step = math.Pow(lastVal/v0, 1.0/float64(lastIdx))
			} else {
				step = (lastVal - v0) / float64(lastIdx)
			}
		}

		// Validate step against infinite loops when expanding from a single cell with StopValue.
		if singleCellExpand {
			switch sType {
			case "linear", "date":
				if step == 0 || (step > 0 && req.StopValue < v0) || (step < 0 && req.StopValue > v0) {
					return dto.MutationResponse{}, fmt.Errorf("step and stop values are incompatible with the start value")
				}
			case "growth":
				if step <= 0 || math.Abs(step-1) < 1e-12 {
					return dto.MutationResponse{}, fmt.Errorf("growth step must be positive and not equal to 1")
				}
				if v0 == 0 || (v0 > 0 && ((step > 1 && req.StopValue < v0) || (step < 1 && req.StopValue > v0))) {
					return dto.MutationResponse{}, fmt.Errorf("step and stop values are incompatible with the start value")
				}
			}
		}

		var values []float64
		values = append(values, v0)
		limit := int(span)
		if singleCellExpand {
			limit = maxFillSeriesCells
		}

		cur := v0
		for k := 1; k < limit; k++ {
			next, ok := nextSeriesValue(v0, cur, k, sType, dateUnit, step)
			if !ok {
				break
			}
			if req.HasStop && exceedsStop(v0, next, sType, step, req.StopValue) {
				break
			}
			ref := cellAt(int32(k))
			if !ref.Valid() {
				break
			}
			values = append(values, next)
			cur = next
		}

		if len(values) <= 1 {
			continue
		}
		lastRef := cellAt(int32(len(values) - 1))
		if lastRef.Row > maxWrittenR {
			maxWrittenR = lastRef.Row
		}
		if lastRef.Col > maxWrittenC {
			maxWrittenC = lastRef.Col
		}
		fillStyle := startRec.StyleID
		if sType == "date" {
			fillStyle = getDateStyleID(startRec.StyleID)
		}
		for k := 1; k < len(values); k++ {
			ref := cellAt(int32(k))
			cmds = append(cmds, &command.SetCellInputCommand{
				SheetID: sheetID,
				Ref:     ref,
				Raw:     strconv.FormatFloat(values[k], 'g', 15, 64),
			})
			if fillStyle != 0 {
				cmds = append(cmds, &command.SetCellStyleIDCommand{
					SheetID: sheetID,
					Ref:     ref,
					StyleID: fillStyle,
				})
			}
		}
	}

	if err := a.checkRangeEditableLocked(sheetID, coord.RangeRef{
		Start: rg.Start,
		End:   coord.CellRef{Row: maxWrittenR, Col: maxWrittenC},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	if len(cmds) == 0 {
		return a.mutationRespLocked(sheetID, false), nil
	}
	if _, err := a.history.Execute(a.wb, &command.BatchCommand{
		Name:     "Series",
		Commands: cmds,
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

func nextSeriesValue(v0, cur float64, k int, sType, dateUnit string, step float64) (float64, bool) {
	switch sType {
	case "linear":
		v := v0 + float64(k)*step
		return v, !math.IsInf(v, 0) && !math.IsNaN(v)
	case "growth":
		v := v0 * math.Pow(step, float64(k))
		return v, !math.IsInf(v, 0) && !math.IsNaN(v)
	case "date":
		switch dateUnit {
		case "day":
			return v0 + float64(k)*step, true
		case "weekday":
			nSteps := int(math.Round(step))
			if nSteps == 0 {
				return cur, true
			}
			d := funcs.SerialToDate(math.Round(cur))
			dir := 1
			rem := nSteps
			if nSteps < 0 {
				dir = -1
				rem = -nSteps
			}
			for rem > 0 {
				d = d.AddDate(0, 0, dir)
				if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
					rem--
				}
			}
			return funcs.DateToSerial(d), true
		case "month":
			mStep := int(math.Round(step))
			base := funcs.SerialToDate(math.Round(v0))
			isEnd := base.AddDate(0, 0, 1).Day() == 1
			ym := base.Year()*12 + int(base.Month()) - 1 + k*mStep
			y := ym / 12
			mIdx := ym % 12
			if mIdx < 0 {
				mIdx += 12
				y--
			}
			m := time.Month(mIdx + 1)
			lastDay := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
			day := base.Day()
			if isEnd || day > lastDay {
				day = lastDay
			}
			return funcs.DateToSerial(time.Date(y, m, day, 0, 0, 0, 0, time.UTC)), true
		case "year":
			yStep := int(math.Round(step))
			base := funcs.SerialToDate(math.Round(v0))
			y := base.Year() + k*yStep
			m := base.Month()
			lastDay := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
			day := min(base.Day(), lastDay)
			return funcs.DateToSerial(time.Date(y, m, day, 0, 0, 0, 0, time.UTC)), true
		}
	}
	return 0, false
}

func exceedsStop(v0, next float64, sType string, step, stop float64) bool {
	const eps = 1e-9
	if sType == "growth" {
		growing := (v0 >= 0 && step > 1) || (v0 < 0 && step > 0 && step < 1)
		if growing {
			return next > stop+eps
		}
		return next < stop-eps
	}
	if step >= 0 {
		return next > stop+eps
	}
	return next < stop-eps
}
