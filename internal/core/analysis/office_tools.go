package analysis

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// RemoveDuplicates removes duplicate rows inside rg (optionally keeping header row 0)
// using keyColOffsets (relative 0-based columns; empty = all columns). Executed as 1 undoable batch.
func RemoveDuplicates(wb *workbook.Workbook, hist *command.History, sheetID string, rg coord.RangeRef, keyColOffsets []int32, hasHeader bool) (int, error) {
	sh, err := wb.SheetByID(sheetID)
	if err != nil {
		return 0, err
	}
	n := rg.Normalize()
	startRow := n.Start.Row
	if hasHeader {
		startRow++
	}
	if startRow > n.End.Row {
		return 0, nil
	}
	numCols := int(n.End.Col - n.Start.Col + 1)
	if len(keyColOffsets) == 0 {
		for c := 0; c < numCols; c++ {
			keyColOffsets = append(keyColOffsets, int32(c))
		}
	}

	seen := make(map[string]struct{})
	var kept [][]string
	removed := 0
	for r := startRow; r <= n.End.Row; r++ {
		var keyB strings.Builder
		for i, off := range keyColOffsets {
			if i > 0 {
				keyB.WriteByte(0)
			}
			col := n.Start.Col + off
			keyB.WriteString(strings.ToLower(sh.ValueAt(coord.CellRef{Row: r, Col: col}).DisplayString()))
		}
		k := keyB.String()
		if _, dup := seen[k]; dup {
			removed++
			continue
		}
		seen[k] = struct{}{}
		rowRaw := make([]string, numCols)
		for c := 0; c < numCols; c++ {
			rowRaw[c] = sh.RawInputAt(coord.CellRef{Row: r, Col: n.Start.Col + int32(c)})
		}
		kept = append(kept, rowRaw)
	}
	if removed == 0 {
		return 0, nil
	}

	var cmds []command.Command
	for i := 0; i <= int(n.End.Row-startRow); i++ {
		r := startRow + int32(i)
		for c := 0; c < numCols; c++ {
			raw := ""
			if i < len(kept) {
				raw = kept[i][c]
			}
			cmds = append(cmds, &command.SetCellInputCommand{
				SheetID: sheetID,
				Ref:     coord.CellRef{Row: r, Col: n.Start.Col + int32(c)},
				Raw:     raw,
			})
		}
	}
	if _, err := hist.Execute(wb, &command.BatchCommand{Name: "Remove Duplicates", Commands: cmds}); err != nil {
		return 0, err
	}
	return removed, nil
}

// TextToColumns splits each cell in the first column of rg by delimiter into adjacent right columns (undoable).
func TextToColumns(wb *workbook.Workbook, hist *command.History, sheetID string, rg coord.RangeRef, delimiter string) (int, error) {
	sh, err := wb.SheetByID(sheetID)
	if err != nil {
		return 0, err
	}
	if delimiter == "" {
		delimiter = ","
	}
	n := rg.Normalize()
	var cmds []command.Command
	maxCols := 0
	for r := n.Start.Row; r <= n.End.Row; r++ {
		raw := sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col}).DisplayString()
		if raw == "" {
			continue
		}
		parts := strings.Split(raw, delimiter)
		if len(parts) > maxCols {
			maxCols = len(parts)
		}
		for cOff, part := range parts {
			target := coord.CellRef{Row: r, Col: n.Start.Col + int32(cOff)}
			if !target.Valid() {
				break
			}
			cmds = append(cmds, &command.SetCellInputCommand{
				SheetID: sheetID,
				Ref:     target,
				Raw:     strings.TrimSpace(part),
			})
		}
	}
	if len(cmds) == 0 {
		return 0, nil
	}
	if _, err := hist.Execute(wb, &command.BatchCommand{Name: "Text to Columns", Commands: cmds}); err != nil {
		return 0, err
	}
	return maxCols, nil
}

// GoalSeekResult reports the numeric solution discovered by GoalSeek.
type GoalSeekResult struct {
	Converged    bool    `json:"converged"`
	FoundValue   float64 `json:"foundValue"`
	TargetResult float64 `json:"targetResult"`
	Iterations   int     `json:"iterations"`
}

// GoalSeek uses secant/Newton numerical iteration to find the value of changingRef that makes
// targetFormulaRef evaluate to goalVal, committing the solution via a single undoable command.
func GoalSeek(wb *workbook.Workbook, hist *command.History, sheetID string, targetRef, changingRef coord.CellRef, goalVal float64) (GoalSeekResult, error) {
	sh, err := wb.SheetByID(sheetID)
	if err != nil {
		return GoalSeekResult{}, err
	}
	if sh.Grid.GetRecord(targetRef).FormulaID == 0 {
		return GoalSeekResult{}, fmt.Errorf("goalseek: target cell %s must contain a formula", targetRef)
	}
	if sh.Grid.GetRecord(changingRef).FormulaID != 0 {
		return GoalSeekResult{}, fmt.Errorf("goalseek: changing cell %s must be a value, not a formula", changingRef)
	}

	origRec := sh.Grid.GetRecord(changingRef)
	x0 := 0.0
	if origRec.Kind == value.KindNumber {
		x0 = origRec.Num
	}

	evalAt := func(x float64) (float64, bool) {
		sh.Grid.SetValue(changingRef, value.Number(x))
		if wb.Recalc != nil {
			wb.Recalc.OnCellChanged(wb, sheetID, changingRef)
		}
		v := sh.ValueAt(targetRef)
		if v.Kind != value.KindNumber {
			return 0, false
		}
		return v.Num - goalVal, true
	}

	f0, ok0 := evalAt(x0)
	if !ok0 {
		sh.Grid.SetRecord(changingRef, origRec)
		if wb.Recalc != nil {
			wb.Recalc.OnCellChanged(wb, sheetID, changingRef)
		}
		return GoalSeekResult{}, fmt.Errorf("goalseek: target cell did not evaluate to a number")
	}

	x1 := x0 + 1.0
	if math.Abs(x0) > 1 {
		x1 = x0 * 1.01
	}
	f1, ok1 := evalAt(x1)
	if !ok1 {
		x1 = x0 - 1.0
		f1, _ = evalAt(x1)
	}

	const tol = 1e-7
	bestX, bestErr := x0, math.Abs(f0)
	if math.Abs(f1) < bestErr {
		bestX, bestErr = x1, math.Abs(f1)
	}

	iters := 0
	converged := bestErr <= tol
	for i := 1; i <= 100 && !converged; i++ {
		iters = i
		denom := f1 - f0
		if math.Abs(denom) < 1e-14 {
			// Perturb slightly to escape flat derivative
			xNext := x1 + 0.5
			fNext, ok := evalAt(xNext)
			if !ok {
				break
			}
			x0, f0 = x1, f1
			x1, f1 = xNext, fNext
			continue
		}
		step := f1 * (x1 - x0) / denom
		// Clamp runaway jumps
		if math.IsNaN(step) || math.IsInf(step, 0) {
			break
		}
		xNext := x1 - step
		fNext, ok := evalAt(xNext)
		if !ok {
			break
		}
		if math.Abs(fNext) < bestErr {
			bestX, bestErr = xNext, math.Abs(fNext)
		}
		if math.Abs(fNext) <= tol {
			converged = true
			bestX = xNext
			break
		}
		x0, f0 = x1, f1
		x1, f1 = xNext, fNext
	}

	// Restore original record before executing official undoable command so Undo reverts cleanly!
	sh.Grid.SetRecord(changingRef, origRec)
	if wb.Recalc != nil {
		wb.Recalc.OnCellChanged(wb, sheetID, changingRef)
	}

	rounded := math.Round(bestX*1e9) / 1e9
	if _, err := hist.Execute(wb, &command.SetCellInputCommand{
		SheetID: sheetID,
		Ref:     changingRef,
		Raw:     strconv.FormatFloat(rounded, 'g', 12, 64),
	}); err != nil {
		return GoalSeekResult{}, err
	}
	finalTarget := sh.ValueAt(targetRef).Num

	return GoalSeekResult{
		Converged:    converged,
		FoundValue:   rounded,
		TargetResult: finalTarget,
		Iterations:   iters,
	}, nil
}

// EvaluateSparkline extracts numeric data points for a SparklineSpec.
func EvaluateSparkline(sh *workbook.Sheet, sp workbook.SparklineSpec) []float64 {
	n := sp.DataRange.Normalize()
	vals := make([]float64, 0)
	for r := n.Start.Row; r <= n.End.Row; r++ {
		for c := n.Start.Col; c <= n.End.Col; c++ {
			v := sh.ValueAt(coord.CellRef{Row: r, Col: c})
			if v.Kind == value.KindNumber {
				vals = append(vals, v.Num)
			}
		}
	}
	return vals
}

// CellDiff describes one cell difference between two worksheets.
type CellDiff struct {
	Ref      coord.CellRef `json:"ref"`
	Addr     string        `json:"addr"`
	OldValue string        `json:"oldValue"`
	NewValue string        `json:"newValue"`
}

// DiffSheets compares two sheets cell-by-cell and returns all modified/added/removed cells.
func DiffSheets(a, b *workbook.Sheet) []CellDiff {
	visited := make(map[coord.CellRef]struct{})
	var diffs []CellDiff

	check := func(ref coord.CellRef) {
		if _, seen := visited[ref]; seen {
			return
		}
		visited[ref] = struct{}{}
		va := a.ValueAt(ref).DisplayString()
		vb := b.ValueAt(ref).DisplayString()
		if va != vb {
			diffs = append(diffs, CellDiff{
				Ref:      ref,
				Addr:     ref.String(),
				OldValue: va,
				NewValue: vb,
			})
		}
	}

	a.Grid.ForEach(func(ref coord.CellRef, _ storage.CellRecord) bool {
		check(ref)
		return true
	})
	b.Grid.ForEach(func(ref coord.CellRef, _ storage.CellRecord) bool {
		check(ref)
		return true
	})
	return diffs
}
