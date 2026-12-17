package command

import (
	"opengrid/internal/core/workbook"
)

// ReplaceQueriesCommand replaces the workbook's Power Query definitions reversibly.
type ReplaceQueriesCommand struct {
	Desc     string
	Next     []workbook.PowerQuery
	prev     []workbook.PowerQuery
	captured bool
}

// Label describes the Power Query mutation.
func (c *ReplaceQueriesCommand) Label() string {
	if c.Desc != "" {
		return c.Desc
	}
	return "Power Query"
}

// Do snapshots the current workbook queries and installs a deep clone of Next.
func (c *ReplaceQueriesCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	if !c.captured {
		c.prev = workbook.ClonePowerQueries(wb.Queries)
		c.captured = true
	}
	wb.Queries = workbook.ClonePowerQueries(c.Next)
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true}, nil
}

// Undo restores the previously captured workbook queries.
func (c *ReplaceQueriesCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	wb.Queries = workbook.ClonePowerQueries(c.prev)
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true}, nil
}

// ReplaceKPICardsCommand replaces a dashboard sheet's KPI cards reversibly.
type ReplaceKPICardsCommand struct {
	SheetID  string
	Desc     string
	Next     []workbook.KPICardSpec
	prev     []workbook.KPICardSpec
	captured bool
}

// Label describes the KPI cards mutation.
func (c *ReplaceKPICardsCommand) Label() string {
	if c.Desc != "" {
		return c.Desc
	}
	return "KPI Cards"
}

// Do snapshots the sheet's current KPI cards and installs a clone of Next.
func (c *ReplaceKPICardsCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if !c.captured {
		c.prev = workbook.CloneKPICards(sh.KPICards)
		c.captured = true
	}
	sh.KPICards = workbook.CloneKPICards(c.Next)
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores the previously captured KPI cards on the sheet.
func (c *ReplaceKPICardsCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	sh.KPICards = workbook.CloneKPICards(c.prev)
	sh.Touch()
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}
