package app

import (
	"fmt"
	"slices"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func pivotSpecFromMeta(meta *workbook.PivotMeta) analysis.PivotSpec {
	if meta == nil {
		return analysis.PivotSpec{}
	}
	var sf map[int32]map[string]struct{}
	if len(meta.SlicerFilters) > 0 {
		sf = make(map[int32]map[string]struct{}, len(meta.SlicerFilters))
		for colOff, vals := range meta.SlicerFilters {
			if len(vals) == 0 {
				continue
			}
			m := make(map[string]struct{}, len(vals))
			for _, v := range vals {
				m[v] = struct{}{}
			}
			sf[colOff] = m
		}
	}
	return analysis.PivotSpec{
		SourceSheetID:  meta.SourceSheetID,
		SourceRange:    meta.SourceRange,
		SourceTable:    meta.SourceTable,
		RowFieldCol:    meta.RowFieldCol,
		HasSubRow:      meta.SubRowFieldCol >= 0,
		SubRowFieldCol: meta.SubRowFieldCol,
		ColFieldCol:    meta.ColFieldCol,
		ValueFieldCol:  meta.ValueFieldCol,
		RowFieldCols:   slices.Clone(meta.RowFieldCols),
		ColFieldCols:   slices.Clone(meta.ColFieldCols),
		ValueFields:    slices.Clone(meta.ValueFields),
		CalcFields:     slices.Clone(meta.CalcFields),
		SortByCol:      meta.SortByCol,
		SortDesc:       meta.SortDesc,
		FilterFieldCol: meta.FilterFieldCol,
		FilterValue:    meta.FilterValue,
		Agg:            analysis.AggFunc(meta.Agg),
		ShowAs:         meta.ShowAs,
		DateGroup:      meta.DateGroup,
		SlicerFilters:  sf,
	}
}

// DrillDownPivot extracts the source records behind a pivot cell (row, col) into a new sheet (undoable).
func (a *App) DrillDownPivot(sheetID string, row, col int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if sh.Pivot == nil {
		return dto.MutationResponse{}, fmt.Errorf("sheet %q is not a pivot table", sh.Name)
	}

	headers, rows, ok := analysis.BuildPivotDrillDown(a.wb, pivotSpecFromMeta(sh.Pivot), row, col)
	if !ok {
		return dto.MutationResponse{}, fmt.Errorf("cannot drill down pivot cell at row %d, col %d", row+1, col+1)
	}

	drillName := a.uniqueSheetNameLocked(fmt.Sprintf("DrillDown_%d", len(a.wb.Sheets)+1))
	cs, err := a.history.Execute(a.wb, &command.CreateSheetCommand{
		LabelText: "Drill Down Pivot",
		SheetName: drillName,
		Populate: func(dst *workbook.Sheet) error {
			hdrStyle := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}})
			for c, h := range headers {
				ref := coord.CellRef{Row: 0, Col: int32(c)}
				dst.Grid.SetValue(ref, value.String(h))
				setCellStyle(dst, ref, hdrStyle)
			}
			for r, rowVals := range rows {
				for c, v := range rowVals {
					if v.IsEmpty() {
						continue
					}
					dst.Grid.SetValue(coord.CellRef{Row: int32(r + 1), Col: int32(c)}, v)
				}
			}
			autoFitImportedColumns(a.wb, dst, 0, 0, len(rows)+1, len(headers))
			return nil
		},
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}
