package command

import (
	"opengrid/internal/core/workbook"
)

// ReplaceDBConnectionsCommand replaces the workbook's database connection specs reversibly.
type ReplaceDBConnectionsCommand struct {
	Desc     string
	Next     []workbook.DBConnectionSpec
	prev     []workbook.DBConnectionSpec
	captured bool
}

// Label describes the database connection mutation.
func (c *ReplaceDBConnectionsCommand) Label() string {
	if c.Desc != "" {
		return c.Desc
	}
	return "Database Connections"
}

// Do snapshots the current workbook DB connections and installs a clone of Next.
func (c *ReplaceDBConnectionsCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	if !c.captured {
		c.prev = workbook.CloneDBConnections(wb.DBConnections)
		c.captured = true
	}
	wb.DBConnections = workbook.CloneDBConnections(c.Next)
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true}, nil
}

// Undo restores the previously captured workbook DB connections.
func (c *ReplaceDBConnectionsCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	wb.DBConnections = workbook.CloneDBConnections(c.prev)
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true}, nil
}
