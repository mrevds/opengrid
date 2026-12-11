package command

import "opengrid/internal/core/workbook"

// SetRowsFilterHiddenCommand sets RowProps.FilterHidden for a set of rows (Advanced Filter in place)
// and restores the previous flags on Undo.
type SetRowsFilterHiddenCommand struct {
	SheetID string
	Name    string
	Hidden  map[int32]bool // row -> FilterHidden after the command

	prev map[int32]bool
}

// Label returns the undo-menu caption.
func (c *SetRowsFilterHiddenCommand) Label() string { return c.Name }

// Do applies the new FilterHidden flags.
func (c *SetRowsFilterHiddenCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if c.prev == nil {
		c.prev = make(map[int32]bool, len(c.Hidden))
		for r := range c.Hidden {
			c.prev[r] = sh.RowMeta[r].FilterHidden
		}
	}
	setRowsFilterHidden(sh, c.Hidden)
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores the flags captured by the first Do.
func (c *SetRowsFilterHiddenCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	setRowsFilterHidden(sh, c.prev)
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

func setRowsFilterHidden(sh *workbook.Sheet, flags map[int32]bool) {
	if sh.RowMeta == nil {
		sh.RowMeta = map[int32]workbook.RowProps{}
	}
	for r, hidden := range flags {
		props := sh.RowMeta[r]
		props.FilterHidden = hidden
		if props == (workbook.RowProps{}) {
			delete(sh.RowMeta, r)
		} else {
			sh.RowMeta[r] = props
		}
	}
	sh.SyncObjectPositions()
	sh.Touch()
}
