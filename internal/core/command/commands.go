package command

import (
	"fmt"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// BatchCommand executes a sequence of commands as a single atomic Undo/Redo step.
type BatchCommand struct {
	Name     string
	Commands []Command
}

// Label returns the human-readable description of the batch.
func (b *BatchCommand) Label() string { return b.Name }

type batchRecalcController interface {
	SetAutoRecalc(enabled bool) bool
	RecalcAll(wb *workbook.Workbook)
	OnCellsChanged(wb *workbook.Workbook, sheetID string, refs []coord.CellRef) []coord.CellRef
}

// Do executes all sub-commands in order; suppresses redundant per-cell recalculations
// during batches and runs a single partial topological recalculation over all touched cells
// (avoiding both O(N^2) paste and full-workbook RecalcAll on small multi-cell edits).
func (b *BatchCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	var ctrl batchRecalcController
	prevAuto := false
	if len(b.Commands) > 1 {
		if c, ok := wb.Recalc.(batchRecalcController); ok {
			ctrl = c
			prevAuto = ctrl.SetAutoRecalc(false)
		}
	}
	var merged ChangeSet
	touchedBySheet := make(map[string][]coord.CellRef)
	for i, cmd := range b.Commands {
		cs, err := cmd.Do(wb)
		if err != nil {
			for j := i - 1; j >= 0; j-- {
				_, _ = b.Commands[j].Undo(wb)
			}
			if ctrl != nil {
				ctrl.SetAutoRecalc(prevAuto)
				if prevAuto {
					ctrl.RecalcAll(wb)
				}
			}
			return ChangeSet{}, err
		}
		if merged.SheetID == "" {
			merged.SheetID = cs.SheetID
		}
		if cs.SheetID != "" && len(cs.AffectedCells) > 0 {
			touchedBySheet[cs.SheetID] = append(touchedBySheet[cs.SheetID], cs.AffectedCells...)
		}
		merged.AffectedCells = append(merged.AffectedCells, cs.AffectedCells...)
		merged.FullViewport = merged.FullViewport || cs.FullViewport
		merged.SheetsModified = merged.SheetsModified || cs.SheetsModified
	}
	if ctrl != nil {
		ctrl.SetAutoRecalc(prevAuto)
		if prevAuto {
			if merged.SheetsModified || len(touchedBySheet) == 0 {
				ctrl.RecalcAll(wb)
				merged.FullViewport = true
			} else {
				for sid, refs := range touchedBySheet {
					recalced := ctrl.OnCellsChanged(wb, sid, refs)
					if sid == merged.SheetID {
						merged.AffectedCells = append(merged.AffectedCells, recalced...)
					}
				}
			}
		}
	}
	return merged, nil
}

// Undo reverts all sub-commands in reverse order with a single partial recalculation.
func (b *BatchCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	var ctrl batchRecalcController
	prevAuto := false
	if len(b.Commands) > 1 {
		if c, ok := wb.Recalc.(batchRecalcController); ok {
			ctrl = c
			prevAuto = ctrl.SetAutoRecalc(false)
		}
	}
	var merged ChangeSet
	touchedBySheet := make(map[string][]coord.CellRef)
	for i := len(b.Commands) - 1; i >= 0; i-- {
		cs, err := b.Commands[i].Undo(wb)
		if err != nil {
			if ctrl != nil {
				ctrl.SetAutoRecalc(prevAuto)
			}
			return ChangeSet{}, err
		}
		if merged.SheetID == "" {
			merged.SheetID = cs.SheetID
		}
		if cs.SheetID != "" && len(cs.AffectedCells) > 0 {
			touchedBySheet[cs.SheetID] = append(touchedBySheet[cs.SheetID], cs.AffectedCells...)
		}
		merged.AffectedCells = append(merged.AffectedCells, cs.AffectedCells...)
		merged.FullViewport = merged.FullViewport || cs.FullViewport
		merged.SheetsModified = merged.SheetsModified || cs.SheetsModified
	}
	if ctrl != nil {
		ctrl.SetAutoRecalc(prevAuto)
		if prevAuto {
			if merged.SheetsModified || len(touchedBySheet) == 0 {
				ctrl.RecalcAll(wb)
				merged.FullViewport = true
			} else {
				for sid, refs := range touchedBySheet {
					recalced := ctrl.OnCellsChanged(wb, sid, refs)
					if sid == merged.SheetID {
						merged.AffectedCells = append(merged.AffectedCells, recalced...)
					}
				}
			}
		}
	}
	return merged, nil
}

// SetCellInputCommand sets raw user input (value or formula) into a single cell.
type SetCellInputCommand struct {
	SheetID string
	Ref     coord.CellRef
	Raw     string

	prevRecord storage.CellRecord
	captured   bool
}

// Label describes the cell edit.
func (c *SetCellInputCommand) Label() string {
	return fmt.Sprintf("Edit %s", c.Ref.String())
}

// Do parses Raw, updates the cell record, and triggers formula recalculation if attached.
func (c *SetCellInputCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if !c.Ref.Valid() {
		return ChangeSet{}, coord.ErrOutOfBounds
	}

	if !c.captured {
		c.prevRecord = sh.Grid.GetRecord(c.Ref)
		c.captured = true
	}

	parsed := value.ParseUserInput(c.Raw)
	rec := c.prevRecord // preserve existing StyleID
	rec.FormulaID = 0
	rec.Spilled = false
	if parsed.IsFormula {
		rec.FormulaID = sh.InternFormula(parsed.FormulaRaw)
		sh.Grid.ApplyValue(&rec, value.Empty())
	} else {
		sh.Grid.ApplyValue(&rec, parsed.Value)
		if parsed.IsPercent {
			st := wb.Styles.Get(rec.StyleID)
			if st.NumFmt == "" {
				st.NumFmt = "0%"
				rec.StyleID = wb.Styles.Intern(st)
			}
		} else if parsed.IsDate || parsed.NumFmt != "" {
			st := wb.Styles.Get(rec.StyleID)
			if st.NumFmt == "" {
				st.NumFmt = parsed.DateFormat
				if parsed.NumFmt != "" {
					st.NumFmt = parsed.NumFmt
				}
				rec.StyleID = wb.Styles.Intern(st)
			}
		}
	}

	sh.Grid.SetRecord(c.Ref, rec)
	sh.Touch()

	affected := []coord.CellRef{c.Ref}
	if wb.Recalc != nil {
		affected = append(affected, wb.Recalc.OnCellChanged(wb, c.SheetID, c.Ref)...)
	}
	return ChangeSet{
		SheetID:       c.SheetID,
		AffectedCells: affected,
	}, nil
}

// Undo restores the cell's previous record and recalculates dependents.
func (c *SetCellInputCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	sh.Grid.SetRecord(c.Ref, c.prevRecord)
	sh.Touch()

	affected := []coord.CellRef{c.Ref}
	if wb.Recalc != nil {
		affected = append(affected, wb.Recalc.OnCellChanged(wb, c.SheetID, c.Ref)...)
	}
	return ChangeSet{
		SheetID:       c.SheetID,
		AffectedCells: affected,
	}, nil
}

// ClearRangeCommand clears values and formulas (preserving styles unless ClearStyles is true) in Range.
type ClearRangeCommand struct {
	SheetID     string
	Range       coord.RangeRef
	ClearStyles bool

	snapshots []storage.CellSnapshot
	captured  bool
}

// Label describes the clear operation.
func (c *ClearRangeCommand) Label() string {
	return fmt.Sprintf("Clear %s", c.Range.Normalize().String())
}

// Do clears all populated cells in Range.
func (c *ClearRangeCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	norm := c.Range.Normalize()
	if !norm.Valid() {
		return ChangeSet{}, coord.ErrOutOfBounds
	}

	if !c.captured {
		sh.Grid.RangeRect(norm, func(ref coord.CellRef, rec storage.CellRecord) bool {
			c.snapshots = append(c.snapshots, storage.CellSnapshot{Ref: ref, Rec: rec})
			return true
		})
		c.captured = true
	}

	affected := make([]coord.CellRef, 0, len(c.snapshots))
	for _, snap := range c.snapshots {
		var next storage.CellRecord
		if !c.ClearStyles {
			next.StyleID = snap.Rec.StyleID
		}
		sh.Grid.SetRecord(snap.Ref, next)
		affected = append(affected, snap.Ref)
	}
	if len(c.snapshots) > 0 {
		sh.Touch()
		if wb.Recalc != nil {
			wb.Recalc.RecalcAll(wb)
		}
	}
	return ChangeSet{
		SheetID:       c.SheetID,
		AffectedCells: affected,
		FullViewport:  len(affected) > 64,
	}, nil
}

// Undo restores all cleared cells.
func (c *ClearRangeCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	affected := make([]coord.CellRef, 0, len(c.snapshots))
	for _, snap := range c.snapshots {
		sh.Grid.SetRecord(snap.Ref, snap.Rec)
		affected = append(affected, snap.Ref)
	}
	if len(c.snapshots) > 0 {
		sh.Touch()
		if wb.Recalc != nil {
			wb.Recalc.RecalcAll(wb)
		}
	}
	return ChangeSet{
		SheetID:       c.SheetID,
		AffectedCells: affected,
		FullViewport:  len(affected) > 64,
	}, nil
}

// StylePatchFunc transforms an existing Style into a new Style.
type StylePatchFunc func(style.Style) style.Style

// PatchRangeStyleCommand applies a style transformation to every cell in Range.
type PatchRangeStyleCommand struct {
	SheetID string
	Range   coord.RangeRef
	Patch   StylePatchFunc
	Desc    string

	prev     []storage.CellSnapshot
	prevCols map[int32]workbook.ColProps
	prevRows map[int32]workbook.RowProps
	captured bool
}

// Label describes the formatting command.
func (c *PatchRangeStyleCommand) Label() string {
	if c.Desc != "" {
		return c.Desc
	}
	return fmt.Sprintf("Format %s", c.Range.Normalize().String())
}

// fullCols reports whether the range spans whole columns; fullRows whether it spans whole rows.
func fullLines(n coord.RangeRef) (fullCols, fullRows bool) {
	fullCols = n.Start.Row == 0 && n.End.Row == coord.MaxRows-1
	fullRows = n.Start.Col == 0 && n.End.Col == coord.MaxCols-1
	return fullCols, fullRows
}

// Do applies Patch to every cell inside Range. Whole columns or rows get a line style
// instead of a record per cell, so formatting column A does not create a million cells.
func (c *PatchRangeStyleCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	norm := c.Range.Normalize()
	if !norm.Valid() {
		return ChangeSet{}, coord.ErrOutOfBounds
	}
	fullCols, fullRows := fullLines(norm)

	if !c.captured {
		switch {
		case fullCols || fullRows:
			// Existing records only (sparse), plus the line properties.
			sh.Grid.RangeRect(norm, func(ref coord.CellRef, rec storage.CellRecord) bool {
				c.prev = append(c.prev, storage.CellSnapshot{Ref: ref, Rec: rec})
				return true
			})
			if fullCols {
				c.prevCols = make(map[int32]workbook.ColProps)
				for col := norm.Start.Col; col <= norm.End.Col; col++ {
					c.prevCols[col] = sh.ColMeta[col]
				}
			} else {
				c.prevRows = make(map[int32]workbook.RowProps)
				for r := norm.Start.Row; r <= norm.End.Row; r++ {
					c.prevRows[r] = sh.RowMeta[r]
				}
			}
		default:
			c.prev = make([]storage.CellSnapshot, 0, norm.Area())
			for r := norm.Start.Row; r <= norm.End.Row; r++ {
				for col := norm.Start.Col; col <= norm.End.Col; col++ {
					ref := coord.CellRef{Row: r, Col: col}
					c.prev = append(c.prev, storage.CellSnapshot{Ref: ref, Rec: sh.Grid.GetRecord(ref)})
				}
			}
		}
		c.captured = true
	}

	// Cell bases are read before line styles change, so relative patches apply once.
	next := make([]storage.CellSnapshot, len(c.prev))
	for i, snap := range c.prev {
		rec := snap.Rec
		// An unstyled cell starts from its row/column style, not from the default.
		base := sh.EffectiveStyleID(snap.Ref, rec.StyleID)
		rec.StyleID = wb.Styles.Intern(c.Patch(wb.Styles.Get(base)))
		next[i] = storage.CellSnapshot{Ref: snap.Ref, Rec: rec}
	}
	for col, p := range c.prevCols {
		p.StyleID = wb.Styles.Intern(c.Patch(wb.Styles.Get(p.StyleID)))
		setColProps(sh, col, p)
	}
	for r, p := range c.prevRows {
		p.StyleID = wb.Styles.Intern(c.Patch(wb.Styles.Get(p.StyleID)))
		setRowProps(sh, r, p)
	}
	for _, snap := range next {
		sh.Grid.SetRecord(snap.Ref, snap.Rec)
	}
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores previous cell and line styles.
func (c *PatchRangeStyleCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	for _, snap := range c.prev {
		sh.Grid.SetRecord(snap.Ref, snap.Rec)
	}
	for col, p := range c.prevCols {
		setColProps(sh, col, p)
	}
	for r, p := range c.prevRows {
		setRowProps(sh, r, p)
	}
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

func setColProps(sh *workbook.Sheet, col int32, p workbook.ColProps) {
	if p == (workbook.ColProps{}) {
		delete(sh.ColMeta, col)
	} else {
		sh.ColMeta[col] = p
	}
}

func setRowProps(sh *workbook.Sheet, row int32, p workbook.RowProps) {
	if p == (workbook.RowProps{}) {
		delete(sh.RowMeta, row)
	} else {
		sh.RowMeta[row] = p
	}
}

// ResizeColCommand changes the width of a column.
type ResizeColCommand struct {
	SheetID   string
	Col       int32
	NewWidth  float64
	prevWidth float64
	captured  bool
}

// Label describes the column resize.
func (c *ResizeColCommand) Label() string {
	return fmt.Sprintf("Resize Column %s", coord.ColToName(c.Col))
}

// Do updates the column width.
func (c *ResizeColCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if !c.captured {
		c.prevWidth = sh.ColWidth(c.Col)
		c.captured = true
	}
	sh.SetColWidth(c.Col, c.NewWidth)
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores the previous column width.
func (c *ResizeColCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	sh.SetColWidth(c.Col, c.prevWidth)
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// ResizeRowCommand changes the height of a row.
type ResizeRowCommand struct {
	SheetID    string
	Row        int32
	NewHeight  float64
	prevHeight float64
	captured   bool
}

// Label describes the row resize.
func (c *ResizeRowCommand) Label() string {
	return fmt.Sprintf("Resize Row %d", c.Row+1)
}

// Do updates the row height.
func (c *ResizeRowCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if !c.captured {
		c.prevHeight = sh.RowHeight(c.Row)
		c.captured = true
	}
	sh.SetRowHeight(c.Row, c.NewHeight)
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores the previous row height.
func (c *ResizeRowCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	sh.SetRowHeight(c.Row, c.prevHeight)
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// SetCellStyleIDCommand sets a cell's StyleID directly with Undo support.
type SetCellStyleIDCommand struct {
	SheetID     string
	Ref         coord.CellRef
	StyleID     uint32
	prevStyleID uint32
	captured    bool
}

// Label describes the style assignment.
func (c *SetCellStyleIDCommand) Label() string { return "Set Style" }

// Do assigns StyleID to Ref.
func (c *SetCellStyleIDCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	rec := sh.Grid.GetRecord(c.Ref)
	if !c.captured {
		c.prevStyleID = rec.StyleID
		c.captured = true
	}
	rec.StyleID = c.StyleID
	sh.Grid.SetRecord(c.Ref, rec)
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, AffectedCells: []coord.CellRef{c.Ref}}, nil
}

// Undo restores the previous StyleID on Ref.
func (c *SetCellStyleIDCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	rec := sh.Grid.GetRecord(c.Ref)
	rec.StyleID = c.prevStyleID
	sh.Grid.SetRecord(c.Ref, rec)
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, AffectedCells: []coord.CellRef{c.Ref}}, nil
}

// InsertRowsCommand inserts Count blank rows at AtRow.
type InsertRowsCommand struct {
	SheetID string
	AtRow   int32
	Count   int32

	evicted        []storage.CellSnapshot
	evictedMeta    map[int32]workbook.RowProps
	sheetMetaSnap  workbook.SheetMetadataSnapshot
	formulaBackups []workbook.FormulaBackup
}

// Label describes row insertion.
func (c *InsertRowsCommand) Label() string {
	return fmt.Sprintf("Insert %d Row(s)", c.Count)
}

// Do shifts rows downward and rewrites formula references, sheet metadata, and Named Ranges across all sheets.
func (c *InsertRowsCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	c.sheetMetaSnap = wb.SnapshotSheetMeta(sh)
	sh.ClearSpilledValues()
	c.evicted = sh.Grid.ShiftRows(c.AtRow, c.Count)
	c.evictedMeta = sh.ShiftRowMeta(c.AtRow, c.Count)
	sh.ShiftMetadata(false, c.AtRow, c.Count)
	sh.Touch()
	if wb.Recalc != nil {
		c.formulaBackups = wb.Recalc.OnStructuralEdit(wb, sh.Name, false, c.AtRow, c.Count)
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo shifts rows back up and restores any evicted cells, metadata, and original formulas.
func (c *InsertRowsCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	sh.ClearSpilledValues()
	restoreFormulaBackups(wb, c.formulaBackups)
	sh.Grid.ShiftRows(c.AtRow, -c.Count)
	sh.ShiftRowMeta(c.AtRow, -c.Count)
	for _, s := range c.evicted {
		sh.Grid.SetRecord(s.Ref, s.Rec)
	}
	for r, p := range c.evictedMeta {
		sh.RowMeta[r] = p
	}
	wb.RestoreSheetMeta(sh, c.sheetMetaSnap)
	sh.Touch()
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// DeleteRowsCommand deletes Count rows starting at AtRow.
type DeleteRowsCommand struct {
	SheetID string
	AtRow   int32
	Count   int32

	removed        []storage.CellSnapshot
	removedMeta    map[int32]workbook.RowProps
	sheetMetaSnap  workbook.SheetMetadataSnapshot
	formulaBackups []workbook.FormulaBackup
}

// Label describes row deletion.
func (c *DeleteRowsCommand) Label() string {
	return fmt.Sprintf("Delete %d Row(s)", c.Count)
}

// Do deletes the rows, shifts subsequent rows up, and rewrites formula references and sheet metadata.
func (c *DeleteRowsCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	c.sheetMetaSnap = wb.SnapshotSheetMeta(sh)
	sh.ClearSpilledValues()
	c.removed = sh.Grid.ShiftRows(c.AtRow, -c.Count)
	c.removedMeta = sh.ShiftRowMeta(c.AtRow, -c.Count)
	sh.ShiftMetadata(false, c.AtRow, -c.Count)
	sh.Touch()
	if wb.Recalc != nil {
		c.formulaBackups = wb.Recalc.OnStructuralEdit(wb, sh.Name, false, c.AtRow, -c.Count)
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo re-inserts the deleted rows and restores their cells, heights, metadata, and original formulas.
func (c *DeleteRowsCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	sh.ClearSpilledValues()
	restoreFormulaBackups(wb, c.formulaBackups)
	sh.Grid.ShiftRows(c.AtRow, c.Count)
	sh.ShiftRowMeta(c.AtRow, c.Count)
	for _, s := range c.removed {
		sh.Grid.SetRecord(s.Ref, s.Rec)
	}
	for r, p := range c.removedMeta {
		sh.RowMeta[r] = p
	}
	wb.RestoreSheetMeta(sh, c.sheetMetaSnap)
	sh.Touch()
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// AddSheetCommand adds a new worksheet and switches to it.
type AddSheetCommand struct {
	Name           string
	created        *workbook.Sheet
	prevActiveID   string
	createdSheetID string
}

// Label describes sheet creation.
func (c *AddSheetCommand) Label() string { return "Add Sheet" }

// Do adds the sheet.
func (c *AddSheetCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	c.prevActiveID = wb.ActiveSheetID
	if c.created != nil {
		wb.InsertExistingSheet(c.created, len(wb.Sheets))
		wb.ActiveSheetID = c.created.ID
		return ChangeSet{SheetID: c.created.ID, FullViewport: true, SheetsModified: true}, nil
	}
	sh, err := wb.AddSheet(c.Name)
	if err != nil {
		return ChangeSet{}, err
	}
	c.created = sh
	c.createdSheetID = sh.ID
	wb.ActiveSheetID = sh.ID
	return ChangeSet{SheetID: sh.ID, FullViewport: true, SheetsModified: true}, nil
}

// Undo removes the added sheet.
func (c *AddSheetCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	if _, _, err := wb.DeleteSheet(c.createdSheetID); err != nil {
		return ChangeSet{}, err
	}
	wb.ActiveSheetID = c.prevActiveID
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true, SheetsModified: true}, nil
}

// RenameSheetCommand renames an existing worksheet.
type RenameSheetCommand struct {
	SheetID string
	NewName string
	oldName string
}

// Label describes sheet renaming.
func (c *RenameSheetCommand) Label() string { return "Rename Sheet" }

// Do renames the worksheet and rewrites cross-sheet formula references across the workbook.
func (c *RenameSheetCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	old, err := wb.RenameSheet(c.SheetID, c.NewName)
	if err != nil {
		return ChangeSet{}, err
	}
	c.oldName = old
	if hook, ok := wb.Recalc.(interface {
		OnSheetRenamed(*workbook.Workbook, string, string)
	}); ok {
		hook.OnSheetRenamed(wb, old, c.NewName)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true, SheetsModified: true}, nil
}

// Undo restores the previous sheet name and rewrites cross-sheet formula references back.
func (c *RenameSheetCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	if _, err := wb.RenameSheet(c.SheetID, c.oldName); err != nil {
		return ChangeSet{}, err
	}
	if hook, ok := wb.Recalc.(interface {
		OnSheetRenamed(*workbook.Workbook, string, string)
	}); ok {
		hook.OnSheetRenamed(wb, c.NewName, c.oldName)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true, SheetsModified: true}, nil
}

// DeleteSheetCommand removes a worksheet while keeping it recoverable on Undo.
type DeleteSheetCommand struct {
	SheetID      string
	removed      *workbook.Sheet
	removedIdx   int
	prevActiveID string
}

// Label describes sheet deletion.
func (c *DeleteSheetCommand) Label() string { return "Delete Sheet" }

// Do deletes the worksheet and recalculates remaining sheets so dangling cross-sheet refs become #REF!.
func (c *DeleteSheetCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	c.prevActiveID = wb.ActiveSheetID
	sh, idx, err := wb.DeleteSheet(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	c.removed = sh
	c.removedIdx = idx
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true, SheetsModified: true}, nil
}

// Undo re-inserts the deleted worksheet at its original tab index and recalculates formulas.
func (c *DeleteSheetCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	wb.InsertExistingSheet(c.removed, c.removedIdx)
	wb.ActiveSheetID = c.prevActiveID
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true, SheetsModified: true}, nil
}
