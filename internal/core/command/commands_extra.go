package command

import (
	"fmt"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/workbook"
)

// InsertColsCommand inserts Count blank columns at AtCol and rewrites affected formulas.
type InsertColsCommand struct {
	SheetID string
	AtCol   int32
	Count   int32

	evicted        []storage.CellSnapshot
	evictedMeta    map[int32]workbook.ColProps
	sheetMetaSnap  workbook.SheetMetadataSnapshot
	formulaBackups []workbook.FormulaBackup
}

// Label describes column insertion.
func (c *InsertColsCommand) Label() string {
	return fmt.Sprintf("Insert %d Column(s)", c.Count)
}

// Do shifts columns right and rewrites references and sheet metadata across all sheets.
func (c *InsertColsCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	c.sheetMetaSnap = wb.SnapshotSheetMeta(sh)
	sh.ClearSpilledValues()
	c.evicted = sh.Grid.ShiftCols(c.AtCol, c.Count)
	c.evictedMeta = sh.ShiftColMeta(c.AtCol, c.Count)
	sh.ShiftMetadata(true, c.AtCol, c.Count)
	sh.Touch()
	if wb.Recalc != nil {
		c.formulaBackups = wb.Recalc.OnStructuralEdit(wb, sh.Name, true, c.AtCol, c.Count)
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo shifts columns back left and restores evicted cells, metadata, and original formulas.
func (c *InsertColsCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	sh.ClearSpilledValues()
	restoreFormulaBackups(wb, c.formulaBackups)
	sh.Grid.ShiftCols(c.AtCol, -c.Count)
	sh.ShiftColMeta(c.AtCol, -c.Count)
	for _, s := range c.evicted {
		sh.Grid.SetRecord(s.Ref, s.Rec)
	}
	for col, p := range c.evictedMeta {
		sh.ColMeta[col] = p
	}
	wb.RestoreSheetMeta(sh, c.sheetMetaSnap)
	sh.Touch()
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// DeleteColsCommand deletes Count columns starting at AtCol and turns dangling refs into #REF!.
type DeleteColsCommand struct {
	SheetID string
	AtCol   int32
	Count   int32

	removed        []storage.CellSnapshot
	removedMeta    map[int32]workbook.ColProps
	sheetMetaSnap  workbook.SheetMetadataSnapshot
	formulaBackups []workbook.FormulaBackup
}

// Label describes column deletion.
func (c *DeleteColsCommand) Label() string {
	return fmt.Sprintf("Delete %d Column(s)", c.Count)
}

// Do removes columns and rewrites formula references and sheet metadata across the workbook.
func (c *DeleteColsCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	c.sheetMetaSnap = wb.SnapshotSheetMeta(sh)
	sh.ClearSpilledValues()
	c.removed = sh.Grid.ShiftCols(c.AtCol, -c.Count)
	c.removedMeta = sh.ShiftColMeta(c.AtCol, -c.Count)
	sh.ShiftMetadata(true, c.AtCol, -c.Count)
	sh.Touch()
	if wb.Recalc != nil {
		c.formulaBackups = wb.Recalc.OnStructuralEdit(wb, sh.Name, true, c.AtCol, -c.Count)
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo re-inserts deleted columns and restores cells, widths, metadata, and formulas.
func (c *DeleteColsCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	sh.ClearSpilledValues()
	restoreFormulaBackups(wb, c.formulaBackups)
	sh.Grid.ShiftCols(c.AtCol, c.Count)
	sh.ShiftColMeta(c.AtCol, c.Count)
	for _, s := range c.removed {
		sh.Grid.SetRecord(s.Ref, s.Rec)
	}
	for col, p := range c.removedMeta {
		sh.ColMeta[col] = p
	}
	wb.RestoreSheetMeta(sh, c.sheetMetaSnap)
	sh.Touch()
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// SetCommentCommand attaches, updates, or clears a note/comment on a cell.
type SetCommentCommand struct {
	SheetID  string
	Ref      coord.CellRef
	Text     string
	prevText string
	hadPrev  bool
	captured bool
}

// Label describes the comment mutation.
func (c *SetCommentCommand) Label() string { return fmt.Sprintf("Comment %s", c.Ref) }

// Do writes or clears the comment.
func (c *SetCommentCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if !c.captured {
		c.prevText, c.hadPrev = sh.Comments[c.Ref]
		c.captured = true
	}
	if c.Text == "" {
		delete(sh.Comments, c.Ref)
	} else {
		sh.Comments[c.Ref] = c.Text
	}
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores the previous comment.
func (c *SetCommentCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if c.hadPrev {
		sh.Comments[c.Ref] = c.prevText
	} else {
		delete(sh.Comments, c.Ref)
	}
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// SetRowHiddenCommand hides or shows a row manually.
type SetRowHiddenCommand struct {
	SheetID    string
	Row        int32
	Hidden     bool
	prevHidden bool
	captured   bool
}

// Label describes row hide/unhide.
func (c *SetRowHiddenCommand) Label() string {
	if c.Hidden {
		return fmt.Sprintf("Hide Row %d", c.Row+1)
	}
	return fmt.Sprintf("Unhide Row %d", c.Row+1)
}

// Do updates RowProps.Hidden.
func (c *SetRowHiddenCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	props := sh.RowMeta[c.Row]
	if !c.captured {
		c.prevHidden = props.Hidden
		c.captured = true
	}
	props.Hidden = c.Hidden
	if props == (workbook.RowProps{}) {
		delete(sh.RowMeta, c.Row)
	} else {
		sh.RowMeta[c.Row] = props
	}
	sh.SyncObjectPositions()
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores RowProps.Hidden.
func (c *SetRowHiddenCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	props := sh.RowMeta[c.Row]
	props.Hidden = c.prevHidden
	if props == (workbook.RowProps{}) {
		delete(sh.RowMeta, c.Row)
	} else {
		sh.RowMeta[c.Row] = props
	}
	sh.SyncObjectPositions()
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// SetColHiddenCommand hides or shows a column manually.
type SetColHiddenCommand struct {
	SheetID    string
	Col        int32
	Hidden     bool
	prevHidden bool
	captured   bool
}

// Label describes column hide/unhide.
func (c *SetColHiddenCommand) Label() string {
	if c.Hidden {
		return fmt.Sprintf("Hide Column %s", coord.ColToName(c.Col))
	}
	return fmt.Sprintf("Unhide Column %s", coord.ColToName(c.Col))
}

// Do updates ColProps.Hidden.
func (c *SetColHiddenCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	props := sh.ColMeta[c.Col]
	if !c.captured {
		c.prevHidden = props.Hidden
		c.captured = true
	}
	props.Hidden = c.Hidden
	if props == (workbook.ColProps{}) {
		delete(sh.ColMeta, c.Col)
	} else {
		sh.ColMeta[c.Col] = props
	}
	sh.SyncObjectPositions()
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores ColProps.Hidden.
func (c *SetColHiddenCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	props := sh.ColMeta[c.Col]
	props.Hidden = c.prevHidden
	if props == (workbook.ColProps{}) {
		delete(sh.ColMeta, c.Col)
	} else {
		sh.ColMeta[c.Col] = props
	}
	sh.SyncObjectPositions()
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

func restoreFormulaBackups(wb *workbook.Workbook, backups []workbook.FormulaBackup) {
	for _, b := range backups {
		sh, err := wb.SheetByID(b.SheetID)
		if err != nil {
			continue
		}
		rec := sh.Grid.GetRecord(b.Ref)
		if b.OldFormula == "" {
			rec.FormulaID = 0
		} else {
			rec.FormulaID = sh.InternFormula(b.OldFormula)
		}
		sh.Grid.SetRecord(b.Ref, rec)
		sh.Touch()
	}
}
