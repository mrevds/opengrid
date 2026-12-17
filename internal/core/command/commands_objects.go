package command

import (
	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

// sheetObjects is a deep copy of a sheet's floating and table layer (charts, pictures, shapes, slicers, tables, autofilter, print header/footer).
type sheetObjects struct {
	charts          []workbook.ChartSpec
	images          []workbook.ImageSpec
	shapes          []workbook.ShapeSpec
	slicers         []workbook.SlicerSpec
	equations       []workbook.EquationSpec
	smartArts       []workbook.SmartArtSpec
	embeddedObjects []workbook.EmbeddedObjectSpec
	tables          []workbook.TableSpec
	autoFilter      *coord.RangeRef
	pageHF          workbook.PageHeaderFooter
	pageSetup       workbook.PageSetup
	background      string
	backgroundExt   string
	rowGroups       []workbook.OutlineGroup
	dataTables      []workbook.DataTable
	scenarios       []workbook.Scenario
}

func captureObjects(sh *workbook.Sheet) *sheetObjects {
	var afCopy *coord.RangeRef
	if sh.AutoFilterRange != nil {
		rg := *sh.AutoFilterRange
		afCopy = &rg
	}
	return &sheetObjects{
		charts:          append([]workbook.ChartSpec(nil), sh.Charts...),
		images:          append([]workbook.ImageSpec(nil), sh.Images...),
		shapes:          append([]workbook.ShapeSpec(nil), sh.Shapes...),
		slicers:         append([]workbook.SlicerSpec(nil), sh.Slicers...),
		equations:       workbook.CloneEquations(sh.Equations),
		smartArts:       workbook.CloneSmartArts(sh.SmartArts),
		embeddedObjects: workbook.CloneEmbeddedObjects(sh.EmbeddedObjects),
		tables:          append([]workbook.TableSpec(nil), sh.Tables...),
		autoFilter:      afCopy,
		pageHF:          sh.PageHF,
		pageSetup:       sh.PageSetup.Clone(),
		background:      sh.Background,
		backgroundExt:   sh.BackgroundExt,
		rowGroups:       append([]workbook.OutlineGroup(nil), sh.RowGroups...),
		dataTables:      workbook.CloneDataTables(sh.DataTables),
		scenarios:       workbook.CloneScenarios(sh.Scenarios),
	}
}

func (o *sheetObjects) restore(sh *workbook.Sheet) {
	sh.Charts = append([]workbook.ChartSpec(nil), o.charts...)
	sh.Images = append([]workbook.ImageSpec(nil), o.images...)
	sh.Shapes = append([]workbook.ShapeSpec(nil), o.shapes...)
	sh.Slicers = append([]workbook.SlicerSpec(nil), o.slicers...)
	sh.Equations = workbook.CloneEquations(o.equations)
	sh.SmartArts = workbook.CloneSmartArts(o.smartArts)
	sh.EmbeddedObjects = workbook.CloneEmbeddedObjects(o.embeddedObjects)
	sh.Tables = append([]workbook.TableSpec(nil), o.tables...)
	if o.autoFilter != nil {
		rg := *o.autoFilter
		sh.AutoFilterRange = &rg
	} else {
		sh.AutoFilterRange = nil
	}
	sh.PageHF = o.pageHF
	sh.PageSetup = o.pageSetup.Clone()
	sh.Background = o.background
	sh.BackgroundExt = o.backgroundExt
	sh.RowGroups = append([]workbook.OutlineGroup(nil), o.rowGroups...)
	sh.DataTables = workbook.CloneDataTables(o.dataTables)
	sh.Scenarios = workbook.CloneScenarios(o.scenarios)
	sh.Touch()
}

// ObjectsCommand applies an edit to a sheet's floating objects or tables (insert/delete chart, picture,
// shape, slicer, table, header/footer) and undoes it by restoring the previous layer.
// Apply runs once; Redo restores the layer it produced, so Apply need not be idempotent.
type ObjectsCommand struct {
	SheetID string
	Name    string
	Recalc  bool
	Apply   func(sh *workbook.Sheet) error

	before *sheetObjects
	after  *sheetObjects
}

// Label returns the undo-menu caption.
func (c *ObjectsCommand) Label() string { return c.Name }

// Do runs Apply the first time and replays its result on Redo.
func (c *ObjectsCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if c.after != nil {
		c.after.restore(sh)
		if c.Recalc && wb.Recalc != nil {
			wb.Recalc.RecalcAll(wb)
		}
		return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
	}
	before := captureObjects(sh)
	if err := c.Apply(sh); err != nil {
		before.restore(sh)
		return ChangeSet{}, err
	}
	c.before = before
	c.after = captureObjects(sh)
	sh.Touch()
	if c.Recalc && wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// Undo restores the object layer captured before Apply.
func (c *ObjectsCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	sh, err := wb.SheetByID(c.SheetID)
	if err != nil {
		return ChangeSet{}, err
	}
	if c.before != nil {
		c.before.restore(sh)
		if c.Recalc && wb.Recalc != nil {
			wb.Recalc.RecalcAll(wb)
		}
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}

// CreateSheetCommand creates a new worksheet, populates its cells/objects via Populate, and activates it.
// Undo deletes the created sheet and restores the previous active sheet; Redo re-inserts the same sheet.
type CreateSheetCommand struct {
	LabelText      string
	SheetName      string
	Populate       func(sh *workbook.Sheet) error
	RecalcOnChange bool
	created        *workbook.Sheet
	prevActiveID   string
}

// Label returns the undo-menu caption.
func (c *CreateSheetCommand) Label() string {
	if c.LabelText != "" {
		return c.LabelText
	}
	return "Create Sheet"
}

// Do creates and populates the sheet (or re-inserts it on Redo).
func (c *CreateSheetCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	c.prevActiveID = wb.ActiveSheetID
	if c.created != nil {
		wb.InsertExistingSheet(c.created, len(wb.Sheets))
		wb.ActiveSheetID = c.created.ID
		if c.RecalcOnChange && wb.Recalc != nil {
			wb.Recalc.RecalcAll(wb)
		}
		return ChangeSet{SheetID: c.created.ID, FullViewport: true, SheetsModified: true}, nil
	}
	sh, err := wb.AddSheet(c.SheetName)
	if err != nil {
		sh, err = wb.AddSheet("")
		if err != nil {
			return ChangeSet{}, err
		}
	}
	if c.Populate != nil {
		if err := c.Populate(sh); err != nil {
			_, _, _ = wb.DeleteSheet(sh.ID)
			wb.ActiveSheetID = c.prevActiveID
			return ChangeSet{}, err
		}
	}
	c.created = sh
	wb.ActiveSheetID = sh.ID
	if c.RecalcOnChange && wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: sh.ID, FullViewport: true, SheetsModified: true}, nil
}

// Undo removes the created worksheet and restores the previously active sheet.
func (c *CreateSheetCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	if c.created == nil {
		return ChangeSet{}, nil
	}
	if _, _, err := wb.DeleteSheet(c.created.ID); err != nil {
		return ChangeSet{}, err
	}
	wb.ActiveSheetID = c.prevActiveID
	if c.RecalcOnChange && wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true, SheetsModified: true}, nil
}

// SetWorkbookProtectedCommand toggles workbook structure protection (undoable).
type SetWorkbookProtectedCommand struct {
	Protected bool
	prev      bool
	captured  bool
}

// Label returns the undo caption.
func (c *SetWorkbookProtectedCommand) Label() string {
	if c.Protected {
		return "Protect Workbook"
	}
	return "Unprotect Workbook"
}

// Do applies the requested workbook protection flag.
func (c *SetWorkbookProtectedCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	if !c.captured {
		c.prev = wb.ProtectStructure
		c.captured = true
	}
	wb.ProtectStructure = c.Protected
	return ChangeSet{SheetID: wb.ActiveSheetID}, nil
}

// Undo restores the previous workbook protection flag.
func (c *SetWorkbookProtectedCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	wb.ProtectStructure = c.prev
	return ChangeSet{SheetID: wb.ActiveSheetID}, nil
}

// SetWorkbookThemeCommand updates the workbook's theme (colors + default font family) in one undo step.
type SetWorkbookThemeCommand struct {
	Theme     workbook.Theme
	prevTheme workbook.Theme
	prevFont  string
	captured  bool
}

// Label returns the undo caption.
func (c *SetWorkbookThemeCommand) Label() string {
	return "Theme"
}

// Do applies the new theme and updates the workbook's default font family.
func (c *SetWorkbookThemeCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	if !c.captured {
		c.prevTheme = wb.Theme.Clone()
		c.prevFont = wb.DefaultFont.Family
		c.captured = true
	}
	wb.Theme = c.Theme.Clone()
	if c.Theme.MinorFont != "" {
		wb.DefaultFont.Family = c.Theme.MinorFont
	}
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true}, nil
}

// Undo restores the previous theme and default font family.
func (c *SetWorkbookThemeCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	wb.Theme = c.prevTheme.Clone()
	wb.DefaultFont.Family = c.prevFont
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true}, nil
}

// AddPopulatedSheetCommand adds a pre-built worksheet to the workbook in one undoable step.
type AddPopulatedSheetCommand struct {
	LabelText  string
	Sheet      *workbook.Sheet
	prevActive string
	addedSheet *workbook.Sheet
}

// Label returns the undo caption.
func (c *AddPopulatedSheetCommand) Label() string {
	if c.LabelText != "" {
		return c.LabelText
	}
	return "Insert Sheet"
}

// Do appends Sheet, activates it, and recalculates formulas.
func (c *AddPopulatedSheetCommand) Do(wb *workbook.Workbook) (ChangeSet, error) {
	if c.addedSheet == nil {
		c.prevActive = wb.ActiveSheetID
		c.addedSheet = c.Sheet
	}
	wb.Sheets = append(wb.Sheets, c.addedSheet)
	wb.ActiveSheetID = c.addedSheet.ID
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: c.addedSheet.ID, FullViewport: true, SheetsModified: true}, nil
}

// Undo removes the added sheet and restores the previously active sheet.
func (c *AddPopulatedSheetCommand) Undo(wb *workbook.Workbook) (ChangeSet, error) {
	for i, s := range wb.Sheets {
		if s.ID == c.addedSheet.ID {
			wb.Sheets = append(wb.Sheets[:i], wb.Sheets[i+1:]...)
			break
		}
	}
	if c.prevActive != "" {
		wb.ActiveSheetID = c.prevActive
	} else if len(wb.Sheets) > 0 {
		wb.ActiveSheetID = wb.Sheets[0].ID
	}
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return ChangeSet{SheetID: wb.ActiveSheetID, FullViewport: true, SheetsModified: true}, nil
}
