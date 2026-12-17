package app

import (
	"fmt"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func pivotExtent(anchor coord.CellRef, res analysis.PivotResult) coord.RangeRef {
	cols := int32(len(res.Headers))
	if cols < 1 {
		cols = 1
	}
	return coord.RangeRef{
		Start: anchor,
		End:   coord.CellRef{Row: anchor.Row + int32(len(res.Rows)), Col: anchor.Col + cols - 1},
	}
}

func rangesIntersect(a, b coord.RangeRef) bool {
	a, b = a.Normalize(), b.Normalize()
	return a.Start.Row <= b.End.Row && b.Start.Row <= a.End.Row &&
		a.Start.Col <= b.End.Col && b.Start.Col <= a.End.Col
}

func unionRange(a, b coord.RangeRef) coord.RangeRef {
	a, b = a.Normalize(), b.Normalize()
	return coord.RangeRef{
		Start: coord.CellRef{Row: min(a.Start.Row, b.Start.Row), Col: min(a.Start.Col, b.Start.Col)},
		End:   coord.CellRef{Row: max(a.End.Row, b.End.Row), Col: max(a.End.Col, b.End.Col)},
	}
}

// writeEmbeddedPivot clears old output (if any) and writes res at anchor, applying % formats.
func (a *App) writeEmbeddedPivot(sh *workbook.Sheet, old *coord.RangeRef, anchor coord.CellRef, res analysis.PivotResult) {
	if old != nil {
		for r := old.Start.Row; r <= old.End.Row; r++ {
			for c := old.Start.Col; c <= old.End.Col; c++ {
				sh.Grid.SetValue(coord.CellRef{Row: r, Col: c}, value.Empty())
			}
		}
	}
	analysis.WritePivotToSheet(sh, anchor, res)
	if res.IsPct {
		sid := a.wb.Styles.Intern(style.Style{NumFmt: "0.0%"})
		for r, row := range res.Rows {
			for c, v := range row {
				if v.Kind == value.KindNumber {
					ref := coord.CellRef{Row: anchor.Row + int32(r) + 1, Col: anchor.Col + int32(c)}
					rec := sh.Grid.GetRecord(ref)
					rec.StyleID = sid
					sh.Grid.SetRecord(ref, rec)
				}
			}
		}
	}
}

// CreatePivotAt builds a PivotTable on an existing worksheet with its top-left corner at (row, col) (undoable).
func (a *App) CreatePivotAt(req dto.PivotRequest, sheetID string, row, col int32) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("CreatePivotAt", &err)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	dst, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if dst.Pivot != nil {
		return dto.MutationResponse{}, fmt.Errorf("sheet %q is a PivotTable sheet; choose another worksheet", dst.Name)
	}
	res, err := analysis.BuildPivot(a.wb, pivotSpecOf(req))
	if err != nil {
		return dto.MutationResponse{}, err
	}
	anchor := coord.CellRef{Row: row, Col: col}
	ext := pivotExtent(anchor, res)
	for _, p := range dst.EmbeddedPivots {
		if rangesIntersect(p.Extent, ext) {
			return dto.MutationResponse{}, fmt.Errorf("a PivotTable report cannot overlap another PivotTable report")
		}
	}
	meta := pivotMetaOf(req)
	id := fmt.Sprintf("pivot_%d_%d_%d", row, col, len(dst.EmbeddedPivots)+1)
	cs, err := a.history.Execute(a.wb, &command.PlacePivotCommand{
		SheetID: sheetID,
		Name:    "Create Pivot Table",
		Rect:    ext,
		Apply: func(sh *workbook.Sheet) error {
			a.writeEmbeddedPivot(sh, nil, anchor, res)
			sh.EmbeddedPivots = append(sh.EmbeddedPivots, workbook.EmbeddedPivot{ID: id, Anchor: anchor, Extent: ext, Meta: meta})
			return nil
		},
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// RefreshEmbeddedPivots rebuilds every PivotTable placed on sheetID (undoable). It returns an error when
// the sheet has none.
func (a *App) RefreshEmbeddedPivots(sheetID string) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("RefreshEmbeddedPivots", &err)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	dst, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if len(dst.EmbeddedPivots) == 0 {
		return dto.MutationResponse{}, fmt.Errorf("no PivotTable on sheet %q", dst.Name)
	}
	type plan struct {
		res analysis.PivotResult
		ext coord.RangeRef
	}
	plans := make([]plan, len(dst.EmbeddedPivots))
	rect := dst.EmbeddedPivots[0].Extent
	for i, p := range dst.EmbeddedPivots {
		meta := p.Meta
		res, err := analysis.BuildPivot(a.wb, pivotSpecFromMeta(&meta))
		if err != nil {
			return dto.MutationResponse{}, err
		}
		plans[i] = plan{res: res, ext: pivotExtent(p.Anchor, res)}
		rect = unionRange(rect, unionRange(p.Extent, plans[i].ext))
	}
	for i := range plans {
		for j := i + 1; j < len(plans); j++ {
			if rangesIntersect(plans[i].ext, plans[j].ext) {
				return dto.MutationResponse{}, fmt.Errorf("a PivotTable report cannot overlap another PivotTable report")
			}
		}
	}
	cs, err := a.history.Execute(a.wb, &command.PlacePivotCommand{
		SheetID: sheetID,
		Name:    "Refresh Pivot Table",
		Rect:    rect,
		Apply: func(sh *workbook.Sheet) error {
			for i := range sh.EmbeddedPivots {
				old := sh.EmbeddedPivots[i].Extent
				a.writeEmbeddedPivot(sh, &old, sh.EmbeddedPivots[i].Anchor, analysis.PivotResult{})
			}
			for i := range sh.EmbeddedPivots {
				p := &sh.EmbeddedPivots[i]
				a.writeEmbeddedPivot(sh, nil, p.Anchor, plans[i].res)
				p.Extent = plans[i].ext
			}
			return nil
		},
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// EmbeddedPivotAt reports whether cell (row, col) of sheetID belongs to a PivotTable placed on that sheet.
func (a *App) EmbeddedPivotAt(sheetID string, row, col int32) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return false
	}
	ref := coord.CellRef{Row: row, Col: col}
	for _, p := range sh.EmbeddedPivots {
		if rangesIntersect(p.Extent, coord.RangeRef{Start: ref, End: ref}) {
			return true
		}
	}
	return false
}
