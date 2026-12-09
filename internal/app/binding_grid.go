package app

import (
	"math"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
)

// GetWorkbookMeta returns document metadata, tabs, and undo/redo availability.
func (a *App) GetWorkbookMeta() dto.WorkbookMeta {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.workbookMetaLocked()
}

// GetViewport returns only the populated cells, styles, merges, and non-default axis sizes
// intersecting req. This keeps Canvas rendering at 60 FPS even on 1M-row sheets.
func (a *App) GetViewport(req dto.ViewportRequest) (dto.ViewportResponse, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	sh, err := a.wb.SheetByID(req.SheetID)
	if err != nil {
		sh = a.wb.ActiveSheet()
	}

	startRow := clampInt32(req.StartRow, 0, coord.MaxRows-1)
	endRow := clampInt32(req.EndRow, startRow, coord.MaxRows-1)
	startCol := clampInt32(req.StartCol, 0, coord.MaxCols-1)
	endCol := clampInt32(req.EndCol, startCol, coord.MaxCols-1)

	rect := coord.RangeRef{
		Start: coord.CellRef{Row: startRow, Col: startCol},
		End:   coord.CellRef{Row: endRow, Col: endCol},
	}

	cells := make([]dto.CellDTO, 0, 128)
	styles := make(map[uint32]style.Style)
	cfOverlays := analysis.EvaluateCFForViewportWithWorkbook(a.wb, sh, sh.CFRules, rect)
	valRules := sh.Validations
	seenCells := make(map[coord.CellRef]struct{}, 128)

	sh.Grid.RangeRect(rect, func(ref coord.CellRef, rec storage.CellRecord) bool {
		seenCells[ref] = struct{}{}
		v := sh.Grid.RecordToValue(rec)
		var fmtCode string
		if rec.StyleID != style.DefaultStyleID {
			st := a.wb.Styles.Get(rec.StyleID)
			styles[rec.StyleID] = st
			fmtCode = st.NumFmt
		}
		var cfPtr *analysis.CFOverlay
		if ov, has := cfOverlays[ref]; has {
			ovCopy := ov
			cfPtr = &ovCopy
		}
		var rawFormula string
		if rec.FormulaID != 0 {
			rawFormula = sh.FormulaByID(rec.FormulaID)
		}
		var spDTO *dto.SparklineDTO
		if sp, hasSp := sh.Sparklines[ref]; hasSp {
			spDTO = &dto.SparklineDTO{
				Type:   string(sp.Type),
				Color:  sp.Color,
				Values: analysis.EvaluateSparkline(sh, sp),
			}
		}
		displayStr, numColor := numfmt.FormatWithColor(v, fmtCode)
		if numColor != "" {
			if cfPtr == nil {
				cfPtr = &analysis.CFOverlay{TextColor: numColor}
			} else if cfPtr.TextColor == "" {
				cfPtr.TextColor = numColor
			}
		}
		cells = append(cells, dto.CellDTO{
			Row:         ref.Row,
			Col:         ref.Col,
			Display:     displayStr,
			Raw:         rawFormula,
			Kind:        uint8(v.Kind),
			StyleID:     rec.StyleID,
			Formula:     rec.FormulaID != 0,
			Comment:     sh.Comments[ref],
			Hyperlink:   sh.Hyperlinks[ref],
			CF:          cfPtr,
			Sparkline:   spDTO,
			HasDropdown: len(analysis.DropdownOptionsForCell(a.wb, sh.ID, valRules, ref)) > 0,
		})
		return true
	})

	// Include empty cells carrying comments or sparklines inside the viewport.
	for ref, cm := range sh.Comments {
		if rect.Contains(ref) {
			if _, ok := seenCells[ref]; !ok {
				seenCells[ref] = struct{}{}
				cells = append(cells, dto.CellDTO{Row: ref.Row, Col: ref.Col, Comment: cm})
			}
		}
	}
	for ref, sp := range sh.Sparklines {
		if rect.Contains(ref) {
			if _, ok := seenCells[ref]; !ok {
				cells = append(cells, dto.CellDTO{
					Row: ref.Row,
					Col: ref.Col,
					Sparkline: &dto.SparklineDTO{
						Type:   string(sp.Type),
						Color:  sp.Color,
						Values: analysis.EvaluateSparkline(sh, sp),
					},
				})
			}
		}
	}

	colWidths := make(map[int32]float64)
	for c, props := range sh.ColMeta {
		if c >= startCol && c <= endCol || c < sh.Freeze.Cols {
			if props.Hidden {
				colWidths[c] = 0
			} else if props.Width > 0 {
				colWidths[c] = props.Width
			}
		}
	}

	rowHeights := make(map[int32]float64)
	for r, props := range sh.RowMeta {
		if r >= startRow && r <= endRow || r < sh.Freeze.Rows {
			if props.EffectiveHidden() {
				rowHeights[r] = 0
			} else if props.Height > 0 {
				rowHeights[r] = props.Height
			}
		}
	}

	rawMerges := sh.MergesInRect(rect)
	merges := make([]dto.MergeDTO, len(rawMerges))
	for i, m := range rawMerges {
		n := m.Normalize()
		merges[i] = dto.MergeDTO{R1: n.Start.Row, C1: n.Start.Col, R2: n.End.Row, C2: n.End.Col}
	}

	var af *dto.MergeDTO
	if sh.AutoFilterRange != nil {
		n := sh.AutoFilterRange.Normalize()
		af = &dto.MergeDTO{R1: n.Start.Row, C1: n.Start.Col, R2: n.End.Row, C2: n.End.Col}
	}

	var usedEndRow, usedEndCol int32
	if b, ok := sh.Grid.UsedBounds(); ok {
		usedEndRow = b.End.Row
		usedEndCol = b.End.Col
	}

	return dto.ViewportResponse{
		SheetID:    sh.ID,
		Revision:   sh.Revision,
		Cells:      cells,
		Styles:     styles,
		ColWidths:  colWidths,
		RowHeights: rowHeights,
		Merges:     merges,
		AutoFilter: af,
		RowGroups:  sh.RowGroups,
		ColGroups:  sh.ColGroups,
		Tables:     sh.Tables,
		Images:     sh.Images,
		Protected:  sh.Protected,
		FreezeRows: sh.Freeze.Rows,
		FreezeCols: sh.Freeze.Cols,
		UsedEndRow: usedEndRow,
		UsedEndCol: usedEndCol,
	}, nil
}

// GetCellRaw returns the editable raw text (formula or value) for the Formula Bar / inline editor.
func (a *App) GetCellRaw(sheetID string, row, col int32) (string, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return "", err
	}
	return sh.RawInputAt(coord.CellRef{Row: row, Col: col}), nil
}

// GetSelectionStats computes Count/Sum/Average/Min/Max over the selected range for the status bar.
func (a *App) GetSelectionStats(sheetID string, r1, c1, r2, c2 int32) (dto.SelectionStats, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.SelectionStats{}, err
	}
	rg := coord.RangeRef{
		Start: coord.CellRef{Row: r1, Col: c1},
		End:   coord.CellRef{Row: r2, Col: c2},
	}.Normalize()

	var stats dto.SelectionStats
	minVal := math.Inf(1)
	maxVal := math.Inf(-1)

	sh.Grid.RangeRect(rg, func(_ coord.CellRef, rec storage.CellRecord) bool {
		v := sh.Grid.RecordToValue(rec)
		if v.IsEmpty() {
			return true
		}
		stats.Count++
		if v.Kind == value.KindNumber {
			stats.NumCount++
			stats.Sum += v.Num
			if v.Num < minVal {
				minVal = v.Num
			}
			if v.Num > maxVal {
				maxVal = v.Num
			}
		}
		return true
	})

	if stats.NumCount > 0 {
		stats.Average = stats.Sum / float64(stats.NumCount)
		stats.Min = minVal
		stats.Max = maxVal
	}
	return stats, nil
}

func clampInt32(v, lo, hi int32) int32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
