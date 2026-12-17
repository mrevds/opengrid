package command

import (
	"opengrid/internal/core/coord"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/workbook"
)

// PlacePivotCommand writes or refreshes a PivotTable that lives on an existing worksheet.
// Apply mutates cells and sh.EmbeddedPivots; Rect must cover every cell Apply may touch
// (old and new output), so undo can restore exactly that rectangle.
type PlacePivotCommand struct {
	SheetID string
	Name    string
	Rect    coord.RangeRef
	Apply   func(sh *workbook.Sheet) error

	before, after []storage.CellSnapshot
	pivBefore     []workbook.EmbeddedPivot
	pivAfter      []workbook.EmbeddedPivot
	done          bool
}

// Label returns the undo-menu caption.
func (c *PlacePivotCommand) Label() string { return c.Name }

func snapshotRect(sh *workbook.Sheet, r coord.RangeRef) []storage.CellSnapshot {
	var out []storage.CellSnapshot
	sh.Grid.RangeRect(r.Normalize(), func(ref coord.CellRef, rec storage.CellRecord) bool {
		out = append(out, storage.CellSnapshot{Ref: ref, Rec: rec})
		return true
	})
	return out
}

func restoreRect(sh *workbook.Sheet, r coord.RangeRef, snaps []storage.CellSnapshot) {
	for _, cur := range snapshotRect(sh, r) {
		sh.Grid.SetRecord(cur.Ref, storage.CellRecord{})
	}
	for _, s := range snaps {
		sh.Grid.SetRecord(s.Ref, s.Rec)
	}
	sh.Touch()
}

// Do runs Apply once and replays the captured result on redo.
func (c *PlacePivotCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if c.done {
		restoreRect(sh, c.Rect, c.after)
		sh.EmbeddedPivots = workbook.ClonePivots(c.pivAfter)
	} else {
		c.before = snapshotRect(sh, c.Rect)
		c.pivBefore = workbook.ClonePivots(sh.EmbeddedPivots)
		if err := c.Apply(sh); err != nil {
			restoreRect(sh, c.Rect, c.before)
			sh.EmbeddedPivots = workbook.ClonePivots(c.pivBefore)
			return ChangeSet{}, err
		}
		c.after = snapshotRect(sh, c.Rect)
		c.pivAfter = workbook.ClonePivots(sh.EmbeddedPivots)
		c.done = true
	}
	sh.Touch()
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores the rectangle and pivot list captured before Apply.
func (c *PlacePivotCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	restoreRect(sh, c.Rect, c.before)
	sh.EmbeddedPivots = workbook.ClonePivots(c.pivBefore)
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}
