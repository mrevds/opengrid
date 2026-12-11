package command

import (
	"fmt"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/query"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/workbook"
)

// SortRangeCommand sorts a rectangular range with full Undo support.
type SortRangeCommand struct {
	SheetID   string
	Range     coord.RangeRef
	Specs     []query.SortSpec
	HasHeader bool

	before           []storage.CellSnapshot
	beforeComments   map[coord.CellRef]string
	beforeHyperlinks map[coord.CellRef]string
	captured         bool
}

// Label describes the sort step.
func (c *SortRangeCommand) Label() string { return "Sort Range" }

// Do snapshots the range, sorts it, and recalculates formulas.
func (c *SortRangeCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	norm := c.Range.Normalize()
	if !c.captured {
		c.beforeComments = make(map[coord.CellRef]string)
		c.beforeHyperlinks = make(map[coord.CellRef]string)
		for r := norm.Start.Row; r <= norm.End.Row; r++ {
			for col := norm.Start.Col; col <= norm.End.Col; col++ {
				ref := coord.CellRef{Row: r, Col: col}
				c.before = append(c.before, storage.CellSnapshot{Ref: ref, Rec: sh.Grid.GetRecord(ref)})
				if cm, ok := sh.Comments[ref]; ok {
					c.beforeComments[ref] = cm
				}
				if hl, ok := sh.Hyperlinks[ref]; ok {
					c.beforeHyperlinks[ref] = hl
				}
			}
		}
		c.captured = true
	}
	query.SortRange(sh, norm, c.Specs, c.HasHeader)
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores the exact pre-sort cell order, comments, and hyperlinks.
func (c *SortRangeCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	for _, snap := range c.before {
		sh.Grid.SetRecord(snap.Ref, snap.Rec)
		if cm, ok := c.beforeComments[snap.Ref]; ok {
			sh.Comments[snap.Ref] = cm
		} else {
			delete(sh.Comments, snap.Ref)
		}
		if hl, ok := c.beforeHyperlinks[snap.Ref]; ok {
			sh.Hyperlinks[snap.Ref] = hl
		} else {
			delete(sh.Hyperlinks, snap.Ref)
		}
	}
	sh.Touch()
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// ToggleMergeCommand merges or unmerges a range reversibly.
type ToggleMergeCommand struct {
	SheetID string
	Range   coord.RangeRef

	prevMerges []coord.RangeRef
	captured   bool
}

// Label describes the merge toggle.
func (c *ToggleMergeCommand) Label() string { return "Merge / Unmerge" }

// Do toggles merged state on Range.
func (c *ToggleMergeCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if !c.captured {
		c.prevMerges = append([]coord.RangeRef(nil), sh.Merges...)
		c.captured = true
	}
	rg := c.Range.Normalize()
	if removed := sh.RemoveMergesIntersecting(rg); len(removed) > 0 {
		return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
	}
	if err := sh.AddMerge(rg); err != nil {
		return ChangeSet{}, err
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores the sheet's previous merges slice.
func (c *ToggleMergeCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	sh.Merges = append([]coord.RangeRef(nil), c.prevMerges...)
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// SetFreezePanesCommand updates frozen header rows/cols reversibly.
type SetFreezePanesCommand struct {
	SheetID    string
	Rows       int32
	Cols       int32
	prevFreeze workbook.FreezePanes
	captured   bool
}

// Label describes freeze panes.
func (c *SetFreezePanesCommand) Label() string { return "Freeze Panes" }

// Do updates FreezePanes.
func (c *SetFreezePanesCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if !c.captured {
		c.prevFreeze = sh.Freeze
		c.captured = true
	}
	sh.Freeze = workbook.FreezePanes{Rows: max(0, c.Rows), Cols: max(0, c.Cols)}
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores previous FreezePanes.
func (c *SetFreezePanesCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	sh.Freeze = c.prevFreeze
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// DuplicateSheetCommand clones a worksheet (cells, formulas, styles, geometry, rules) reversibly.
type DuplicateSheetCommand struct {
	SourceSheetID string
	created       *workbook.Sheet
	prevActiveID  string
}

// Label describes sheet duplication.
func (c *DuplicateSheetCommand) Label() string { return "Duplicate Sheet" }

// Do creates and activates the cloned worksheet.
func (c *DuplicateSheetCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	c.prevActiveID = wb.ActiveSheetID
	if c.created != nil {
		wb.InsertExistingSheet(c.created, len(wb.Sheets))
		wb.ActiveSheetID = c.created.ID
		return ChangeSet{SheetID: c.created.ID, FullViewport: true, SheetsModified: true}, nil
	}
	src, err := wb.SheetByID(c.SourceSheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	baseName := src.Name + " (Copy)"
	if len(baseName) > workbook.MaxSheetNameLen {
		baseName = src.Name[:workbook.MaxSheetNameLen-7] + " (Copy)"
	}
	dst, err := wb.AddSheet(baseName)
	if err != nil {
		dst, err = wb.AddSheet("")
		if err != nil {
			return ChangeSet{}, err
		}
	}

	// Clone cells, formulas, metadata, merges, comments, hyperlinks, and rules.
	src.Grid.ForEach(func(ref coord.CellRef, rec storage.CellRecord) bool {
		nextRec := rec
		if rec.FormulaID != 0 {
			nextRec.FormulaID = dst.InternFormula(src.FormulaByID(rec.FormulaID))
		}
		if rec.Kind == 2 { // value.KindString: intern into destination StringPool
			nextRec.StrID = dst.Grid.Strings().Intern(src.Grid.Strings().Get(rec.StrID))
		}
		dst.Grid.SetRecord(ref, nextRec)
		return true
	})
	for r, p := range src.RowMeta {
		dst.RowMeta[r] = p
	}
	for col, p := range src.ColMeta {
		dst.ColMeta[col] = p
	}
	dst.Merges = append([]coord.RangeRef(nil), src.Merges...)
	dst.Freeze = src.Freeze
	dst.TabColor = src.TabColor
	for ref, cm := range src.Comments {
		dst.Comments[ref] = cm
	}
	for ref, hl := range src.Hyperlinks {
		dst.Hyperlinks[ref] = hl
	}
	dst.CFRules = append([]workbook.CFRule(nil), src.CFRules...)
	dst.Validations = append([]workbook.ValidationRule(nil), src.Validations...)
	dst.Images = append([]workbook.ImageSpec(nil), src.Images...)
	dst.Shapes = append([]workbook.ShapeSpec(nil), src.Shapes...)
	dst.PageHF = src.PageHF
	dst.PageSetup = src.PageSetup.Clone()
	for ref, sp := range src.Sparklines {
		dst.Sparklines[ref] = sp
	}
	for _, ch := range src.Charts {
		ch.SheetID = dst.ID
		dst.Charts = append(dst.Charts, ch)
	}
	dst.Touch()

	c.created = dst
	wb.ActiveSheetID = dst.ID
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: dst.ID, FullViewport: true, SheetsModified: true}, nil
}

// Undo deletes the duplicated sheet.
func (c *DuplicateSheetCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	if c.created == nil {
		return ChangeSet{}, fmt.Errorf("command: duplicate sheet not created")
	}
	if _, _, err := wb.DeleteSheet(c.created.ID); err != nil {
		return ChangeSet{}, err
	}
	wb.ActiveSheetID = c.prevActiveID
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true, SheetsModified: true}, nil
}

// MoveSheetCommand shifts a sheet tab left (-1) or right (+1).
type MoveSheetCommand struct {
	SheetID string
	Delta   int
	fromIdx int
	toIdx   int
}

// Label describes sheet tab reorder.
func (c *MoveSheetCommand) Label() string { return "Move Sheet" }

// Do moves the sheet tab.
func (c *MoveSheetCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	idx := -1
	for i, s := range wb.Sheets {
		if s.ID == c.SheetID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ChangeSet{}, workbook.ErrSheetNotFound
	}
	target := idx + c.Delta
	if target < 0 || target >= len(wb.Sheets) || target == idx {
		c.fromIdx, c.toIdx = idx, idx
		return ChangeSet{SheetID: c.SheetID}, nil
	}
	c.fromIdx, c.toIdx = idx, target
	sh := wb.Sheets[idx]
	wb.Sheets = append(wb.Sheets[:idx], wb.Sheets[idx+1:]...)
	wb.InsertExistingSheet(sh, target)
	return ChangeSet{SheetID: c.SheetID, SheetsModified: true}, nil
}

// Undo moves the sheet tab back to fromIdx.
func (c *MoveSheetCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	if c.fromIdx == c.toIdx || c.toIdx >= len(wb.Sheets) {
		return ChangeSet{SheetID: c.SheetID}, nil
	}
	sh := wb.Sheets[c.toIdx]
	wb.Sheets = append(wb.Sheets[:c.toIdx], wb.Sheets[c.toIdx+1:]...)
	wb.InsertExistingSheet(sh, c.fromIdx)
	return ChangeSet{SheetID: c.SheetID, SheetsModified: true}, nil
}

// DefineNameCommand creates or updates a workbook Named Range reversibly.
type DefineNameCommand struct {
	Name     string
	RefersTo string
	prevVal  string
	hadPrev  bool
	captured bool
}

// Label describes defined name creation/edit.
func (c *DefineNameCommand) Label() string { return "Define Name " + c.Name }

// Do validates and sets the defined name.
func (c *DefineNameCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	if err := workbook.ValidateDefinedName(c.Name); err != nil {
		return ChangeSet{}, err
	}
	if !c.captured {
		c.prevVal, c.hadPrev = wb.ResolveName(c.Name)
		c.captured = true
	}
	if err := wb.DefineName(c.Name, c.RefersTo); err != nil {
		return ChangeSet{}, err
	}
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true}, nil
}

// Undo restores or deletes the defined name.
func (c *DefineNameCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	if c.hadPrev {
		_ = wb.DefineName(c.Name, c.prevVal)
	} else {
		wb.DeleteName(c.Name)
	}
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true}, nil
}

// DeleteNameCommand deletes a workbook Named Range reversibly.
type DeleteNameCommand struct {
	Name     string
	prevVal  string
	hadPrev  bool
	captured bool
}

// Label describes defined name deletion.
func (c *DeleteNameCommand) Label() string { return "Delete Name " + c.Name }

// Do removes the defined name.
func (c *DeleteNameCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	if !c.captured {
		c.prevVal, c.hadPrev = wb.ResolveName(c.Name)
		c.captured = true
	}
	wb.DeleteName(c.Name)
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true}, nil
}

// Undo restores the deleted defined name.
func (c *DeleteNameCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	if c.hadPrev {
		_ = wb.DefineName(c.Name, c.prevVal)
	}
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true}, nil
}
