package command

import (
	"fmt"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

// SetThreadCommentCommand creates, updates, or deletes an Excel 365 threaded comment on a cell.
type SetThreadCommentCommand struct {
	SheetID  string
	Ref      coord.CellRef
	Next     *workbook.ThreadComment
	prev     *workbook.ThreadComment
	hadPrev  bool
	captured bool
	Name     string
}

// Label describes the threaded comment mutation.
func (c *SetThreadCommentCommand) Label() string {
	if c.Name != "" {
		return c.Name
	}
	return fmt.Sprintf("Thread Comment %s", c.Ref)
}

// Do snapshots the previous thread and applies Next (or deletes when Next is nil).
func (c *SetThreadCommentCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if !c.captured {
		prev, ok := sh.Threads[c.Ref]
		c.hadPrev = ok && prev != nil
		if c.hadPrev {
			c.prev = prev.Clone()
		} else {
			c.prev = nil
		}
		c.captured = true
	}
	if c.Next == nil {
		delete(sh.Threads, c.Ref)
	} else {
		if sh.Threads == nil {
			sh.Threads = make(map[coord.CellRef]*workbook.ThreadComment)
		}
		sh.Threads[c.Ref] = c.Next.Clone()
	}
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores the previous threaded comment state on Ref.
func (c *SetThreadCommentCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if c.hadPrev && c.prev != nil {
		if sh.Threads == nil {
			sh.Threads = make(map[coord.CellRef]*workbook.ThreadComment)
		}
		sh.Threads[c.Ref] = c.prev.Clone()
	} else {
		delete(sh.Threads, c.Ref)
	}
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// ReplaceCFRulesCommand replaces a sheet's conditional formatting rules reversibly.
type ReplaceCFRulesCommand struct {
	SheetID  string
	Desc     string
	Next     []workbook.CFRule
	prev     []workbook.CFRule
	captured bool
}

// Label describes the conditional formatting mutation.
func (c *ReplaceCFRulesCommand) Label() string {
	if c.Desc != "" {
		return c.Desc
	}
	return "Conditional Formatting"
}

// Do snapshots the current CF rules and installs a clone of Next.
func (c *ReplaceCFRulesCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if !c.captured {
		c.prev = cloneCFRules(sh.CFRules)
		c.captured = true
	}
	sh.CFRules = cloneCFRules(c.Next)
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores the previously captured CF rules.
func (c *ReplaceCFRulesCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	sh.CFRules = cloneCFRules(c.prev)
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

func cloneCFRules(src []workbook.CFRule) []workbook.CFRule {
	if src == nil {
		return nil
	}
	out := make([]workbook.CFRule, len(src))
	copy(out, src)
	return out
}

// ReplaceCellStylesCommand replaces the workbook's custom cell styles reversibly.
type ReplaceCellStylesCommand struct {
	Desc     string
	Next     []workbook.NamedCellStyle
	prev     []workbook.NamedCellStyle
	captured bool
}

// Label describes the cell styles mutation.
func (c *ReplaceCellStylesCommand) Label() string {
	if c.Desc != "" {
		return c.Desc
	}
	return "Cell Styles"
}

// Do snapshots the current workbook cell styles and installs a clone of Next.
func (c *ReplaceCellStylesCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	if !c.captured {
		c.prev = cloneNamedCellStyles(wb.CellStyles)
		c.captured = true
	}
	wb.CellStyles = cloneNamedCellStyles(c.Next)
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true}, nil
}

// Undo restores the previously captured workbook cell styles.
func (c *ReplaceCellStylesCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	wb.CellStyles = cloneNamedCellStyles(c.prev)
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true}, nil
}

func cloneNamedCellStyles(src []workbook.NamedCellStyle) []workbook.NamedCellStyle {
	if src == nil {
		return nil
	}
	out := make([]workbook.NamedCellStyle, len(src))
	copy(out, src)
	return out
}
