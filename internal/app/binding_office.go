package app

import (
	"fmt"
	"strings"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/io/printio"
	"opengrid/internal/core/io/xlsxio"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// AutoSum implements Excel's Alt+= shortcut: scans numeric cells above (or left) of (row, col)
// and inserts =SUM(start:end) automatically.
func (a *App) AutoSum(sheetID string, row, col int32) (dto.MutationResponse, error) {
	a.mu.RLock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		a.mu.RUnlock()
		return dto.MutationResponse{}, err
	}
	// Scan upward for contiguous numeric cells.
	var formula string
	rTop := row - 1
	for rTop >= 0 && sh.ValueAt(coord.CellRef{Row: rTop, Col: col}).Kind == value.KindNumber {
		rTop--
	}
	if rTop < row-1 {
		rg := coord.RangeRef{
			Start: coord.CellRef{Row: rTop + 1, Col: col},
			End:   coord.CellRef{Row: row - 1, Col: col},
		}
		formula = "=SUM(" + rg.String() + ")"
	} else {
		// Fallback: scan leftward.
		cLeft := col - 1
		for cLeft >= 0 && sh.ValueAt(coord.CellRef{Row: row, Col: cLeft}).Kind == value.KindNumber {
			cLeft--
		}
		if cLeft < col-1 {
			rg := coord.RangeRef{
				Start: coord.CellRef{Row: row, Col: cLeft + 1},
				End:   coord.CellRef{Row: row, Col: col - 1},
			}
			formula = "=SUM(" + rg.String() + ")"
		} else {
			formula = "=SUM()"
		}
	}
	a.mu.RUnlock()
	return a.SetCellInput(sheetID, row, col, formula)
}

// FillDown implements Excel's Ctrl+D: fills the top row of selection down (or copies row above if single row).
func (a *App) FillDown(sheetID string, r1, c1, r2, c2 int32) (dto.MutationResponse, error) {
	if r2 == r1 && r1 > 0 {
		return a.AutoFill(sheetID, r1-1, c1, r1-1, c2, r1-1, c1, r1, c2)
	}
	return a.AutoFill(sheetID, r1, c1, r1, c2, r1, c1, r2, c2)
}

// FillRight implements Excel's Ctrl+R: fills the left column of selection right (or copies col left if single col).
func (a *App) FillRight(sheetID string, r1, c1, r2, c2 int32) (dto.MutationResponse, error) {
	if c2 == c1 && c1 > 0 {
		return a.AutoFill(sheetID, r1, c1-1, r2, c1-1, r1, c1-1, r2, c1)
	}
	return a.AutoFill(sheetID, r1, c1, r2, c1, r1, c1, r2, c2)
}

// GetCurrentRegion implements Excel's Ctrl+A: expands from (row, col) to the enclosing contiguous data block.
func (a *App) GetCurrentRegion(sheetID string, row, col int32) (dto.MergeDTO, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MergeDTO{}, err
	}
	hasData := func(r, c int32) bool {
		if r < 0 || r >= coord.MaxRows || c < 0 || c >= coord.MaxCols {
			return false
		}
		rec := sh.Grid.GetRecord(coord.CellRef{Row: r, Col: c})
		return rec.Kind != value.KindEmpty || rec.FormulaID != 0
	}
	if !hasData(row, col) {
		if b, ok := sh.Grid.UsedBounds(); ok {
			return dto.MergeDTO{R1: b.Start.Row, C1: b.Start.Col, R2: b.End.Row, C2: b.End.Col}, nil
		}
		return dto.MergeDTO{R1: 0, C1: 0, R2: 99, C2: 25}, nil
	}

	r1, r2, c1, c2 := row, row, col, col
	expanded := true
	for expanded {
		expanded = false
		if r1 > 0 {
			for c := c1; c <= c2; c++ {
				if hasData(r1-1, c) {
					r1--
					expanded = true
					break
				}
			}
		}
		if r2 < coord.MaxRows-1 {
			for c := c1; c <= c2; c++ {
				if hasData(r2+1, c) {
					r2++
					expanded = true
					break
				}
			}
		}
		if c1 > 0 {
			for r := r1; r <= r2; r++ {
				if hasData(r, c1-1) {
					c1--
					expanded = true
					break
				}
			}
		}
		if c2 < coord.MaxCols-1 {
			for r := r1; r <= r2; r++ {
				if hasData(r, c2+1) {
					c2++
					expanded = true
					break
				}
			}
		}
	}
	return dto.MergeDTO{R1: r1, C1: c1, R2: r2, C2: c2}, nil
}

// RemoveDuplicates deduplicates rows inside (r1,c1)-(r2,c2) and returns the count removed.
func (a *App) RemoveDuplicates(sheetID string, r1, c1, r2, c2 int32, hasHeader bool) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return 0, err
	}
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}
	return analysis.RemoveDuplicates(a.wb, a.history, sheetID, rg, nil, hasHeader)
}

// TextToColumns splits the first column of selection by delimiter into adjacent right columns.
func (a *App) TextToColumns(sheetID string, r1, c1, r2, c2 int32, delimiter string) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return 0, err
	}
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}
	return analysis.TextToColumns(a.wb, a.history, sheetID, rg, delimiter)
}

// GoalSeek solves for changingA1 so that formula cell targetA1 equals goalVal.
func (a *App) GoalSeek(sheetID, targetA1, changingA1 string, goalVal float64) (analysis.GoalSeekResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	tRef, err := coord.ParseA1(targetA1)
	if err != nil {
		return analysis.GoalSeekResult{}, fmt.Errorf("invalid target cell %q", targetA1)
	}
	cRef, err := coord.ParseA1(changingA1)
	if err != nil {
		return analysis.GoalSeekResult{}, fmt.Errorf("invalid changing cell %q", changingA1)
	}
	if err := a.checkRangeEditableLocked(sheetID, coord.RangeRef{Start: cRef, End: cRef}); err != nil {
		return analysis.GoalSeekResult{}, err
	}
	return analysis.GoalSeek(a.wb, a.history, sheetID, tRef, cRef, goalVal)
}

// AddRowGroup creates a collapsible outline group over rows [r1, r2].
func (a *App) AddRowGroup(sheetID string, r1, r2 int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	a.nextID++
	sh.RowGroups = append(sh.RowGroups, workbook.OutlineGroup{
		ID:    fmt.Sprintf("rg-%d", a.nextID),
		Start: r1,
		End:   r2,
	})
	sh.Touch()
	return a.mutationRespLocked(sheetID, true), nil
}

// ToggleRowGroup collapses or expands an outline row group by ID.
func (a *App) ToggleRowGroup(sheetID, groupID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	for i := range sh.RowGroups {
		if sh.RowGroups[i].ID == groupID {
			sh.RowGroups[i].Collapsed = !sh.RowGroups[i].Collapsed
			hide := sh.RowGroups[i].Collapsed
			for r := sh.RowGroups[i].Start; r <= sh.RowGroups[i].End; r++ {
				p := sh.RowMeta[r]
				p.Hidden = hide
				if p == (workbook.RowProps{}) {
					delete(sh.RowMeta, r)
				} else {
					sh.RowMeta[r] = p
				}
			}
			sh.SyncObjectPositions()
			sh.Touch()
			break
		}
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// SetSheetProtected locks or unlocks sheetID against accidental formula edits.
func (a *App) SetSheetProtected(sheetID string, protected bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	sh.Protected = protected
	sh.Touch()
	return a.mutationRespLocked(sheetID, true), nil
}

// SetRangeUnlocked marks cells in (r1,c1)-(r2,c2) as editable even when the sheet is protected.
func (a *App) SetRangeUnlocked(sheetID string, r1, c1, r2, c2 int32, unlocked bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	n := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}.Normalize()
	for r := n.Start.Row; r <= n.End.Row; r++ {
		for c := n.Start.Col; c <= n.End.Col; c++ {
			ref := coord.CellRef{Row: r, Col: c}
			if unlocked {
				sh.UnlockedCells[ref] = true
			} else {
				delete(sh.UnlockedCells, ref)
			}
		}
	}
	sh.Touch()
	return a.mutationRespLocked(sheetID, true), nil
}

// AddSparkline attaches an in-cell mini chart to (targetRow, targetCol) bound to (r1,c1)-(r2,c2).
func (a *App) AddSparkline(sheetID string, targetRow, targetCol, r1, c1, r2, c2 int32, sparkType, color string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	ref := coord.CellRef{Row: targetRow, Col: targetCol}
	spec := workbook.SparklineSpec{
		Cell:      ref,
		DataRange: coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}.Normalize(),
		Type:      workbook.SparklineType(strings.ToLower(sparkType)),
		Color:     color,
	}
	if len(analysis.EvaluateSparkline(sh, spec)) == 0 {
		return dto.MutationResponse{}, fmt.Errorf("в выбранном диапазоне нет числовых значений для спарклайна")
	}
	sh.Sparklines[ref] = spec
	sh.Touch()
	return a.mutationRespLocked(sheetID, true), nil
}

// OpenCellHyperlink opens the URL attached to (row, col) using the OS browser (xdg-open on Ubuntu).
func (a *App) OpenCellHyperlink(sheetID string, row, col int32) error {
	a.mu.RLock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		a.mu.RUnlock()
		return err
	}
	link := sh.Hyperlinks[coord.CellRef{Row: row, Col: col}]
	a.mu.RUnlock()
	if link == "" {
		return nil
	}
	return a.env.OpenURL(link)
}

// OpenFileWithPassword opens a password-encrypted .xlsx workbook.
func (a *App) OpenFileWithPassword(path, password string) (dto.MutationResponse, error) {
	loaded, err := xlsxio.ReadFileWithPassword(path, password)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	eng := dag.NewEngine(nil)
	loaded.Recalc = eng
	eng.RecalcAll(loaded)

	a.mu.Lock()
	defer a.mu.Unlock()
	a.wb = loaded
	a.engine = eng
	a.history.Reset()
	a.onWorkbookLoadedLocked()
	return a.mutationRespLocked(a.wb.ActiveSheetID, true), nil
}

// SaveFileWithPassword writes the workbook encrypted with password.
func (a *App) SaveFileWithPassword(path, password string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	target := path
	if target == "" {
		target = a.wb.FilePath
	}
	if target == "" {
		return dto.MutationResponse{}, fmt.Errorf("app: no target path specified")
	}
	a.wb.Author = a.settings.UserName
	if err := xlsxio.WriteFileAtomicWithPassword(target, a.wb, password); err != nil {
		return dto.MutationResponse{}, err
	}
	a.wb.FilePath = target
	a.touchRecentLocked(target)
	a.history.MarkSaved()
	return a.mutationRespLocked(a.wb.ActiveSheetID, false), nil
}

// ExportPrintHTMLWithOptions renders sheetID for Print/PDF with custom page setup.
func (a *App) ExportPrintHTMLWithOptions(sheetID string, opts printio.PrintOptions) (string, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return "", err
	}
	return printio.RenderSheetHTMLWithOptions(a.wb, sh, opts), nil
}
