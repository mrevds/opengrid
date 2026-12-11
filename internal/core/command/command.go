// Package command implements reversible workbook mutations (Command pattern + Undo/Redo history).
package command

import (
	"errors"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

var (
	// ErrNothingToUndo is returned when Undo is invoked on an empty undo stack.
	ErrNothingToUndo = errors.New("command: nothing to undo")
	// ErrNothingToRedo is returned when Redo is invoked on an empty redo stack.
	ErrNothingToRedo = errors.New("command: nothing to redo")
)

// ChangeSet summarizes what changed after a Command executed or rolled back.
type ChangeSet struct {
	SheetID        string
	AffectedCells  []coord.CellRef
	FullViewport   bool
	SheetsModified bool
}

// Command is an atomic, reversible operation on a Workbook.
type Command interface {
	Label() string
	Do(wb *workbook.Workbook) (ChangeSet, error)
	Undo(wb *workbook.Workbook) (ChangeSet, error)
}

// History manages bounded Undo/Redo stacks and tracks dirty state relative to the last save.
type History struct {
	undoStack  []Command
	redoStack  []Command
	maxDepth   int
	savedDepth int // -1 when saved state was evicted or diverged
}

// NewHistory creates a History with maxDepth (defaults to 200 when <= 0).
func NewHistory(maxDepth int) *History {
	if maxDepth <= 0 {
		maxDepth = 200
	}
	return &History{
		maxDepth:   maxDepth,
		savedDepth: 0,
	}
}

// Execute runs cmd on wb, pushes it onto the undo stack, and clears the redo stack.
func (h *History) Execute(wb *workbook.Workbook, cmd Command) (ChangeSet, error) {
	cs, err := cmd.Do(wb)
	if err != nil {
		return ChangeSet{}, err
	}
	h.redoStack = h.redoStack[:0]
	if h.savedDepth > len(h.undoStack) {
		h.savedDepth = -1
	}
	h.undoStack = append(h.undoStack, cmd)
	if len(h.undoStack) > h.maxDepth {
		excess := len(h.undoStack) - h.maxDepth
		copy(h.undoStack, h.undoStack[excess:])
		h.undoStack = h.undoStack[:h.maxDepth]
		if h.savedDepth >= 0 {
			h.savedDepth -= excess
			if h.savedDepth < 0 {
				h.savedDepth = -1
			}
		}
	}
	return cs, nil
}

// Undo reverts the most recent command.
func (h *History) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	if len(h.undoStack) == 0 {
		return ChangeSet{}, ErrNothingToUndo
	}
	last := len(h.undoStack) - 1
	cmd := h.undoStack[last]
	cs, err := cmd.Undo(wb)
	if err != nil {
		return ChangeSet{}, err
	}
	h.undoStack = h.undoStack[:last]
	h.redoStack = append(h.redoStack, cmd)
	return cs, nil
}

// Redo re-applies the most recently undone command.
func (h *History) Redo(wb *workbook.Workbook) (ChangeSet, error) {
	if len(h.redoStack) == 0 {
		return ChangeSet{}, ErrNothingToRedo
	}
	last := len(h.redoStack) - 1
	cmd := h.redoStack[last]
	cs, err := cmd.Do(wb)
	if err != nil {
		return ChangeSet{}, err
	}
	h.redoStack = h.redoStack[:last]
	h.undoStack = append(h.undoStack, cmd)
	return cs, nil
}

// CanUndo reports whether at least one command can be undone.
func (h *History) CanUndo() bool { return len(h.undoStack) > 0 }

// CanRedo reports whether at least one command can be redone.
func (h *History) CanRedo() bool { return len(h.redoStack) > 0 }

// UndoLabel returns the label of the next command to undo, or "".
func (h *History) UndoLabel() string {
	if len(h.undoStack) == 0 {
		return ""
	}
	return h.undoStack[len(h.undoStack)-1].Label()
}

// RedoLabel returns the label of the next command to redo, or "".
func (h *History) RedoLabel() string {
	if len(h.redoStack) == 0 {
		return ""
	}
	return h.redoStack[len(h.redoStack)-1].Label()
}

// MarkSaved records the current undo depth as the clean saved point.
func (h *History) MarkSaved() {
	h.savedDepth = len(h.undoStack)
}

// MarkUnsaved forces the workbook to count as modified (e.g. a restored older version).
func (h *History) MarkUnsaved() {
	h.savedDepth = -1
}

// Dirty reports whether the workbook has unsaved modifications.
func (h *History) Dirty() bool {
	return h.savedDepth != len(h.undoStack)
}

// Reset clears all undo/redo stacks (e.g. after opening a new file).
func (h *History) Reset() {
	h.undoStack = h.undoStack[:0]
	h.redoStack = h.redoStack[:0]
	h.savedDepth = 0
}
