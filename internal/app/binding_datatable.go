package app

import (
	"fmt"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// CreateDataTable implements Data → What-If Analysis → Data Table. r1..c2 is the whole table
// (substituted values in the first row and/or column, formulas next to them); rowInput and colInput
// are A1 cells on the same sheet, at least one of them set. The result cells stay live: they are
// recomputed after every change of the workbook.
func (a *App) CreateDataTable(sheetID string, r1, c1, r2, c2 int32, rowInput, colInput string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}.Normalize()
	if err := a.checkRangeEditableLocked(sheetID, rg); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if rg.End.Row == rg.Start.Row || rg.End.Col == rg.Start.Col {
		return dto.MutationResponse{}, fmt.Errorf("выделите таблицу целиком: значения подстановки, формулы и место для результатов (минимум 2×2)")
	}
	dt := workbook.DataTable{Ref: rg}
	parseInput := func(text, what string) (*coord.CellRef, error) {
		if text == "" {
			return nil, nil
		}
		in, inRg, err := a.parseSheetRangeLocked(sheetID, text)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", what, err)
		}
		if in.ID != sheetID {
			return nil, fmt.Errorf("%s должна быть на том же листе, что и таблица", what)
		}
		if inRg.Start != inRg.End {
			return nil, fmt.Errorf("%s — это одна ячейка, а не диапазон", what)
		}
		if rg.Contains(inRg.Start) {
			return nil, fmt.Errorf("%s не может находиться внутри таблицы", what)
		}
		ref := inRg.Start
		return &ref, nil
	}
	if dt.RowInput, err = parseInput(rowInput, "ячейка ввода значений по строке"); err != nil {
		return dto.MutationResponse{}, err
	}
	if dt.ColInput, err = parseInput(colInput, "ячейка ввода значений по столбцу"); err != nil {
		return dto.MutationResponse{}, err
	}
	if dt.RowInput == nil && dt.ColInput == nil {
		return dto.MutationResponse{}, fmt.Errorf("укажите ячейку ввода по строке, по столбцу или обе")
	}
	for _, other := range sh.DataTables {
		if other.Ref.Normalize().Intersects(rg) {
			return dto.MutationResponse{}, fmt.Errorf("таблица пересекается с другой таблицей данных")
		}
	}

	cmds := []command.Command{
		&command.ClearRangeCommand{SheetID: sheetID, Range: dt.Body()},
		&command.ObjectsCommand{SheetID: sheetID, Name: "Data Table", Apply: func(sh *workbook.Sheet) error {
			sh.DataTables = append(sh.DataTables, dt.Clone())
			return nil
		}},
	}
	create := &clearBodyOnUndo{
		inner:   &command.BatchCommand{Name: "Data Table", Commands: cmds},
		sheetID: sheetID,
		body:    dt.Body(),
	}
	if _, err := a.history.Execute(a.wb, create); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// clearBodyOnUndo wraps table creation: computed results are written outside the history, so Undo
// first empties the body and then lets the inner commands restore what was there before.
type clearBodyOnUndo struct {
	inner   command.Command
	sheetID string
	body    coord.RangeRef
}

func (c *clearBodyOnUndo) Label() string { return c.inner.Label() }

func (c *clearBodyOnUndo) Do(wb *workbook.Workbook) (command.ChangeSet, error) { return c.inner.Do(wb) }

func (c *clearBodyOnUndo) Undo(wb *workbook.Workbook) (command.ChangeSet, error) {
	if sh, err := wb.SheetByID(c.sheetID); err == nil {
		for r := c.body.Start.Row; r <= c.body.End.Row; r++ {
			for col := c.body.Start.Col; col <= c.body.End.Col; col++ {
				sh.Grid.SetValue(coord.CellRef{Row: r, Col: col}, value.Empty())
			}
		}
		if wb.Recalc != nil {
			defer wb.Recalc.RecalcAll(wb) // dependents of the emptied results
		}
	}
	return c.inner.Undo(wb)
}

// dataTableEditGuard rejects edits of part of a data table's results. Clearing all results
// of a table deletes the table (as in Excel): deleteIdx lists such tables.
func dataTableEditGuard(sh *workbook.Sheet, rg coord.RangeRef) (deleteIdx []int, err error) {
	rg = rg.Normalize()
	for i, dt := range sh.DataTables {
		body := dt.Body().Normalize()
		if !body.Intersects(rg) {
			continue
		}
		if rg.Contains(body.Start) && rg.Contains(body.End) {
			deleteIdx = append(deleteIdx, i)
			continue
		}
		return nil, fmt.Errorf("нельзя изменить часть таблицы данных: выделите все её результаты, чтобы удалить таблицу")
	}
	return deleteIdx, nil
}

// removeDataTablesCommand drops the listed data tables in one undoable step.
func removeDataTablesCommand(sheetID string, idx []int) command.Command {
	drop := map[int]bool{}
	for _, i := range idx {
		drop[i] = true
	}
	return &command.ObjectsCommand{SheetID: sheetID, Name: "Delete Data Table", Apply: func(sh *workbook.Sheet) error {
		next := sh.DataTables[:0:0]
		for i, dt := range sh.DataTables {
			if !drop[i] {
				next = append(next, dt)
			}
		}
		sh.DataTables = next
		return nil
	}}
}

// recomputeDataTablesLocked refreshes the results of every data table: each substituted value is
// put into the input cell(s), dependents are recalculated, the formula results are read back, and
// the inputs are restored. Skipped in manual calculation mode (F9 recalculates them).
func (a *App) recomputeDataTablesLocked() {
	if !a.engine.AutoRecalc {
		return
	}
	for _, sh := range a.wb.Sheets {
		if len(sh.DataTables) == 0 {
			continue
		}
		var changed []coord.CellRef
		for _, dt := range sh.DataTables {
			changed = append(changed, a.computeDataTableLocked(sh, dt)...)
		}
		if len(changed) > 0 {
			a.engine.OnCellsChanged(a.wb, sh.ID, changed)
			sh.Touch()
		}
	}
}

// computeDataTableLocked writes fresh results into dt's body and returns the cells that changed.
func (a *App) computeDataTableLocked(sh *workbook.Sheet, dt workbook.DataTable) []coord.CellRef {
	n := dt.Ref.Normalize()
	body := dt.Body()
	type sub = cellSub
	evalWith := func(subs []sub, formulas []coord.CellRef) []value.Value {
		out := make([]value.Value, len(formulas))
		a.withSubstitutionsLocked(sh, subs, func() {
			for i, f := range formulas {
				out[i] = sh.ValueAt(f)
			}
		})
		return out
	}

	results := map[coord.CellRef]value.Value{}
	switch {
	case dt.RowInput != nil && dt.ColInput != nil:
		corner := []coord.CellRef{n.Start}
		for r := body.Start.Row; r <= body.End.Row; r++ {
			for c := body.Start.Col; c <= body.End.Col; c++ {
				v := evalWith([]sub{
					{*dt.RowInput, sh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: c})},
					{*dt.ColInput, sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col})},
				}, corner)
				results[coord.CellRef{Row: r, Col: c}] = v[0]
			}
		}
	case dt.ColInput != nil:
		var formulas []coord.CellRef
		for c := body.Start.Col; c <= body.End.Col; c++ {
			formulas = append(formulas, coord.CellRef{Row: n.Start.Row, Col: c})
		}
		for r := body.Start.Row; r <= body.End.Row; r++ {
			vals := evalWith([]sub{{*dt.ColInput, sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col})}}, formulas)
			for i, f := range formulas {
				results[coord.CellRef{Row: r, Col: f.Col}] = vals[i]
			}
		}
	default:
		var formulas []coord.CellRef
		for r := body.Start.Row; r <= body.End.Row; r++ {
			formulas = append(formulas, coord.CellRef{Row: r, Col: n.Start.Col})
		}
		for c := body.Start.Col; c <= body.End.Col; c++ {
			vals := evalWith([]sub{{*dt.RowInput, sh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: c})}}, formulas)
			for i, f := range formulas {
				results[coord.CellRef{Row: f.Row, Col: c}] = vals[i]
			}
		}
	}

	var changed []coord.CellRef
	for ref, v := range results {
		rec := sh.Grid.GetRecord(ref)
		if rec.FormulaID == 0 && !rec.Spilled && sh.Grid.RecordToValue(rec) == v {
			continue
		}
		rec.FormulaID = 0
		rec.Spilled = false
		sh.Grid.ApplyValue(&rec, v)
		sh.Grid.SetRecord(ref, rec)
		changed = append(changed, ref)
	}
	return changed
}

// cellSub is a temporary value for one cell.
type cellSub struct {
	ref coord.CellRef
	val value.Value
}

// withSubstitutionsLocked puts the values into their cells, recalculates the dependents, runs read,
// then restores the original cells (formulas included) and recalculates again.
func (a *App) withSubstitutionsLocked(sh *workbook.Sheet, subs []cellSub, read func()) {
	saved := make([]storage.CellRecord, len(subs))
	for i, s := range subs {
		saved[i] = sh.Grid.GetRecord(s.ref)
		rec := saved[i]
		rec.FormulaID = 0
		rec.Spilled = false
		sh.Grid.ApplyValue(&rec, s.val)
		sh.Grid.SetRecord(s.ref, rec)
		a.engine.OnCellChanged(a.wb, sh.ID, s.ref)
	}
	read()
	for i := len(subs) - 1; i >= 0; i-- {
		sh.Grid.SetRecord(subs[i].ref, saved[i])
		a.engine.OnCellChanged(a.wb, sh.ID, subs[i].ref)
	}
}
