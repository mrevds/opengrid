package command

import (
	"errors"
	"fmt"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/workbook"
)

// ShiftDirection says which way "Insert cells" / "Delete cells" moves the neighbouring cells.
type ShiftDirection string

// Shift directions for ShiftCellsCommand.
const (
	ShiftDown  ShiftDirection = "down"  // insert blank cells, existing cells move down
	ShiftRight ShiftDirection = "right" // insert blank cells, existing cells move right
	ShiftUp    ShiftDirection = "up"    // delete cells, cells below move up
	ShiftLeft  ShiftDirection = "left"  // delete cells, cells to the right move left
)

// ErrShiftSplitsBlock is returned when shifting part of a sheet would cut through a merge or a table.
var ErrShiftSplitsBlock = errors.New("нельзя сдвинуть часть объединённых ячеек или таблицы")

// bandShifter is implemented by recalculation engines that can rewrite formulas for a partial shift.
type bandShifter interface {
	OnBandShift(wb *workbook.Workbook, targetSheetName string, isCol bool, atIndex, delta, bandLo, bandHi int32) []workbook.FormulaBackup
}

// ShiftCellsCommand implements Excel's "Insert cells" (shift down / right) and
// "Delete cells" (shift up / left) for Range: only the rows or columns crossing Range move.
type ShiftCellsCommand struct {
	SheetID   string
	Range     coord.RangeRef
	Direction ShiftDirection

	evicted        []storage.CellSnapshot
	sheetMetaSnap  workbook.SheetMetadataSnapshot
	formulaBackups []workbook.FormulaBackup
}

// Label describes the shift.
func (c *ShiftCellsCommand) Label() string {
	switch c.Direction {
	case ShiftUp, ShiftLeft:
		return "Delete Cells"
	default:
		return "Insert Cells"
	}
}

// geometry translates Direction into (isCol, atIndex, delta, bandLo, bandHi).
func (c *ShiftCellsCommand) geometry() (isCol bool, atIndex, delta, bandLo, bandHi int32, err error) {
	n := c.Range.Normalize()
	rows := n.End.Row - n.Start.Row + 1
	cols := n.End.Col - n.Start.Col + 1
	switch c.Direction {
	case ShiftDown:
		return false, n.Start.Row, rows, n.Start.Col, n.End.Col, nil
	case ShiftUp:
		return false, n.Start.Row, -rows, n.Start.Col, n.End.Col, nil
	case ShiftRight:
		return true, n.Start.Col, cols, n.Start.Row, n.End.Row, nil
	case ShiftLeft:
		return true, n.Start.Col, -cols, n.Start.Row, n.End.Row, nil
	default:
		return false, 0, 0, 0, 0, fmt.Errorf("command: unknown shift direction %q", c.Direction)
	}
}

// Do moves the cells, their metadata, and every formula reference into them.
func (c *ShiftCellsCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	isCol, atIndex, delta, bandLo, bandHi, err := c.geometry()
	if err != nil {
		return ChangeSet{}, err
	}
	if blocksShift(sh, isCol, atIndex, bandLo, bandHi) {
		return ChangeSet{}, ErrShiftSplitsBlock
	}

	c.sheetMetaSnap = wb.SnapshotSheetMeta(sh)
	sh.ClearSpilledValues()
	if isCol {
		c.evicted = sh.Grid.ShiftColsBand(atIndex, delta, bandLo, bandHi)
	} else {
		c.evicted = sh.Grid.ShiftRowsBand(atIndex, delta, bandLo, bandHi)
	}
	sh.ShiftMetadataBand(isCol, atIndex, delta, bandLo, bandHi)
	sh.Touch()
	if wb.Recalc != nil {
		if bs, ok := wb.Recalc.(bandShifter); ok {
			c.formulaBackups = bs.OnBandShift(wb, sh.Name, isCol, atIndex, delta, bandLo, bandHi)
		}
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo moves the cells back and restores evicted cells, metadata, and original formulas.
func (c *ShiftCellsCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	isCol, atIndex, delta, bandLo, bandHi, err := c.geometry()
	if err != nil {
		return ChangeSet{}, err
	}
	sh.ClearSpilledValues()
	restoreFormulaBackups(wb, c.formulaBackups)
	if isCol {
		sh.Grid.ShiftColsBand(atIndex, -delta, bandLo, bandHi)
	} else {
		sh.Grid.ShiftRowsBand(atIndex, -delta, bandLo, bandHi)
	}
	for _, s := range c.evicted {
		sh.Grid.SetRecord(s.Ref, s.Rec)
	}
	wb.RestoreSheetMeta(sh, c.sheetMetaSnap)
	sh.Touch()
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// blocksShift reports whether a merge or table at or after atIndex straddles the band edge,
// which would tear it apart (Excel refuses these shifts too).
func blocksShift(sh *workbook.Sheet, isCol bool, atIndex, bandLo, bandHi int32) bool {
	straddles := func(rg coord.RangeRef) bool {
		n := rg.Normalize()
		lo, hi, axisEnd := n.Start.Col, n.End.Col, n.End.Row
		if isCol {
			lo, hi, axisEnd = n.Start.Row, n.End.Row, n.End.Col
		}
		if axisEnd < atIndex || hi < bandLo || lo > bandHi {
			return false // entirely before the shift point or outside the band
		}
		return lo < bandLo || hi > bandHi
	}
	for _, m := range sh.Merges {
		if straddles(m) {
			return true
		}
	}
	for _, t := range sh.Tables {
		if straddles(t.Range) {
			return true
		}
	}
	return false
}

// MergeMode selects the variant of Excel's "Merge & Center" menu.
type MergeMode string

// Merge modes for MergeCellsCommand.
const (
	MergeAll    MergeMode = "merge"   // "Объединить ячейки": one block
	MergeAcross MergeMode = "across"  // "Объединить по строкам": one block per row
	MergeNone   MergeMode = "unmerge" // "Отменить объединение"
)

// MergeCellsCommand replaces every merge intersecting Range according to Mode (undoable).
// Cell values are kept, as in the existing merge toggle; only the top-left one is shown.
type MergeCellsCommand struct {
	SheetID string
	Range   coord.RangeRef
	Mode    MergeMode

	prevMerges []coord.RangeRef
	captured   bool
}

// Label describes the merge change.
func (c *MergeCellsCommand) Label() string {
	if c.Mode == MergeNone {
		return "Unmerge Cells"
	}
	return "Merge Cells"
}

// Do applies the merge mode.
func (c *MergeCellsCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if !c.captured {
		c.prevMerges = append([]coord.RangeRef(nil), sh.Merges...)
		c.captured = true
	}
	n := c.Range.Normalize()
	sh.RemoveMergesIntersecting(n)
	switch c.Mode {
	case MergeAll:
		if err := sh.AddMerge(n); err != nil {
			sh.Merges = append([]coord.RangeRef(nil), c.prevMerges...)
			return ChangeSet{}, err
		}
	case MergeAcross:
		for r := n.Start.Row; r <= n.End.Row; r++ {
			row := coord.RangeRef{Start: coord.CellRef{Row: r, Col: n.Start.Col}, End: coord.CellRef{Row: r, Col: n.End.Col}}
			if err := sh.AddMerge(row); err != nil {
				sh.Merges = append([]coord.RangeRef(nil), c.prevMerges...)
				return ChangeSet{}, err
			}
		}
	case MergeNone:
	default:
		sh.Merges = append([]coord.RangeRef(nil), c.prevMerges...)
		return ChangeSet{}, fmt.Errorf("command: unknown merge mode %q", c.Mode)
	}
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores the previous merges.
func (c *MergeCellsCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	sh.Merges = append([]coord.RangeRef(nil), c.prevMerges...)
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// ClearNotesCommand removes comments and/or hyperlinks inside Range ("Очистить → Примечания / Гиперссылки").
type ClearNotesCommand struct {
	SheetID    string
	Range      coord.RangeRef
	Comments   bool
	Hyperlinks bool

	removedComments map[coord.CellRef]string
	removedLinks    map[coord.CellRef]string
}

// Label describes the clear step.
func (c *ClearNotesCommand) Label() string {
	if c.Hyperlinks && !c.Comments {
		return "Clear Hyperlinks"
	}
	return "Clear Comments"
}

// Do deletes the selected overlays and remembers them for Undo.
func (c *ClearNotesCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	n := c.Range.Normalize()
	c.removedComments = make(map[coord.CellRef]string)
	c.removedLinks = make(map[coord.CellRef]string)
	if c.Comments {
		for ref, text := range sh.Comments {
			if n.Contains(ref) {
				c.removedComments[ref] = text
				delete(sh.Comments, ref)
			}
		}
	}
	if c.Hyperlinks {
		for ref, link := range sh.Hyperlinks {
			if n.Contains(ref) {
				c.removedLinks[ref] = link
				delete(sh.Hyperlinks, ref)
			}
		}
	}
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo puts the removed comments and hyperlinks back.
func (c *ClearNotesCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	for ref, text := range c.removedComments {
		sh.Comments[ref] = text
	}
	for ref, link := range c.removedLinks {
		sh.Hyperlinks[ref] = link
	}
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// MaxStyleCopyCells caps "Paste formats" so a stray full-sheet copy cannot exhaust memory.
const MaxStyleCopyCells = 2_000_000

// CopyStylesCommand copies the cell formats of Src (on SrcSheetID) to the same-shaped block starting
// at Dst on SheetID, leaving values and formulas untouched ("Специальная вставка → Форматы").
type CopyStylesCommand struct {
	SheetID    string
	SrcSheetID string
	Src        coord.RangeRef
	Dst        coord.CellRef

	prev []storage.CellSnapshot
}

// Label describes the format paste.
func (c *CopyStylesCommand) Label() string { return "Paste Formats" }

// Do copies the StyleIDs (styles live at workbook level, so they are valid on any sheet).
func (c *CopyStylesCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	dst, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	src, err := wb.SheetByID(c.SrcSheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	n := c.Src.Normalize()
	if n.Area() > MaxStyleCopyCells {
		return ChangeSet{}, fmt.Errorf("слишком большой диапазон для вставки форматов (больше %d ячеек)", MaxStyleCopyCells)
	}
	type styled struct {
		ref     coord.CellRef
		styleID uint32
	}
	// Read the whole source first so overlapping source/destination blocks copy correctly.
	var styles []styled
	for r := n.Start.Row; r <= n.End.Row; r++ {
		for col := n.Start.Col; col <= n.End.Col; col++ {
			target := coord.CellRef{Row: c.Dst.Row + r - n.Start.Row, Col: c.Dst.Col + col - n.Start.Col}
			if !target.Valid() {
				continue
			}
			styles = append(styles, styled{ref: target, styleID: src.Grid.GetRecord(coord.CellRef{Row: r, Col: col}).StyleID})
		}
	}
	c.prev = c.prev[:0]
	for _, s := range styles {
		rec := dst.Grid.GetRecord(s.ref)
		c.prev = append(c.prev, storage.CellSnapshot{Ref: s.ref, Rec: rec})
		rec.StyleID = s.styleID
		dst.Grid.SetRecord(s.ref, rec)
	}
	dst.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores the previous formats of the destination block.
func (c *CopyStylesCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	dst, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	for _, s := range c.prev {
		rec := dst.Grid.GetRecord(s.Ref)
		rec.StyleID = s.Rec.StyleID
		dst.Grid.SetRecord(s.Ref, rec)
	}
	dst.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}
