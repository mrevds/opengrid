package command

import (
	"opengrid/internal/core/workbook"
)

// sheetObjects is a deep copy of a sheet's floating layer (charts, pictures, shapes, slicers, print header/footer).
type sheetObjects struct {
	charts  []workbook.ChartSpec
	images  []workbook.ImageSpec
	shapes  []workbook.ShapeSpec
	slicers []workbook.SlicerSpec
	pageHF  workbook.PageHeaderFooter
}

func captureObjects(sh *workbook.Sheet) *sheetObjects {
	return &sheetObjects{
		charts:  append([]workbook.ChartSpec(nil), sh.Charts...),
		images:  append([]workbook.ImageSpec(nil), sh.Images...),
		shapes:  append([]workbook.ShapeSpec(nil), sh.Shapes...),
		slicers: append([]workbook.SlicerSpec(nil), sh.Slicers...),
		pageHF:  sh.PageHF,
	}
}

func (o *sheetObjects) restore(sh *workbook.Sheet) {
	sh.Charts = append([]workbook.ChartSpec(nil), o.charts...)
	sh.Images = append([]workbook.ImageSpec(nil), o.images...)
	sh.Shapes = append([]workbook.ShapeSpec(nil), o.shapes...)
	sh.Slicers = append([]workbook.SlicerSpec(nil), o.slicers...)
	sh.PageHF = o.pageHF
	sh.Touch()
}

// ObjectsCommand applies an edit to a sheet's floating objects (insert/delete chart, picture,
// shape, slicer, header/footer) and undoes it by restoring the previous object layer.
// Apply runs once; Redo restores the layer it produced, so Apply need not be idempotent.
type ObjectsCommand struct {
	SheetID string
	Name    string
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
	}
	return ChangeSet{SheetID: c.SheetID, FullViewport: true}, nil
}
