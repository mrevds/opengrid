package app

import (
	"math"
	"strings"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/eval"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// GetWorkbookMeta returns document metadata, tabs, and undo/redo availability.
func (a *App) GetWorkbookMeta() dto.WorkbookMeta {
	defer a.recoverVoidBinding("GetWorkbookMeta")
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.workbookMetaLocked()
}

// GetViewport returns only the populated cells, styles, merges, and non-default axis sizes
// intersecting req. This keeps Canvas rendering at 60 FPS even on 1M-row sheets.
func (a *App) GetViewport(req dto.ViewportRequest) (resp dto.ViewportResponse, err error) {
	defer a.recoverBinding("GetViewport", &err)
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

	// Include frozen top rows and left columns even when the main viewport has scrolled past them.
	rects := []coord.RangeRef{rect}
	hasFrozenTop := sh.Freeze.Rows > 0 && startRow > 0
	hasFrozenLeft := sh.Freeze.Cols > 0 && startCol > 0
	if hasFrozenTop {
		topEnd := min(sh.Freeze.Rows-1, startRow-1)
		rects = append(rects, coord.RangeRef{
			Start: coord.CellRef{Row: 0, Col: startCol},
			End:   coord.CellRef{Row: topEnd, Col: endCol},
		})
	}
	if hasFrozenLeft {
		leftEnd := min(sh.Freeze.Cols-1, startCol-1)
		rects = append(rects, coord.RangeRef{
			Start: coord.CellRef{Row: startRow, Col: 0},
			End:   coord.CellRef{Row: endRow, Col: leftEnd},
		})
	}
	if hasFrozenTop && hasFrozenLeft {
		topEnd := min(sh.Freeze.Rows-1, startRow-1)
		leftEnd := min(sh.Freeze.Cols-1, startCol-1)
		rects = append(rects, coord.RangeRef{
			Start: coord.CellRef{Row: 0, Col: 0},
			End:   coord.CellRef{Row: topEnd, Col: leftEnd},
		})
	}
	inAnyRect := func(ref coord.CellRef) bool {
		for _, r := range rects {
			if r.Contains(ref) {
				return true
			}
		}
		return false
	}

	if sh.BigData != nil {
		return a.bigDataViewportLocked(sh, rects), nil
	}

	cells := make([]dto.CellDTO, 0, 128)
	styles := make(map[uint32]style.Style)
	cfOverlays := make(map[coord.CellRef]analysis.CFOverlay)
	for _, r := range rects {
		for ref, ov := range analysis.EvaluateCFForViewportWithWorkbook(a.wb, sh, sh.CFRules, r) {
			cfOverlays[ref] = ov
		}
	}
	valRules := sh.Validations
	seenCells := make(map[coord.CellRef]struct{}, 128)

	for _, r := range rects {
		sh.Grid.RangeRect(r, func(ref coord.CellRef, rec storage.CellRecord) bool {
			if _, dup := seenCells[ref]; dup {
				return true
			}
			seenCells[ref] = struct{}{}
			v := sh.Grid.RecordToValue(rec)
			var fmtCode string
			sid := sh.EffectiveStyleID(ref, rec.StyleID)
			if sid != style.DefaultStyleID {
				st := a.wb.Styles.Get(sid)
				styles[sid] = st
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
			fc := numfmt.FormatDetailed(v, fmtCode)
			if fc.Color != "" {
				if cfPtr == nil {
					cfPtr = &analysis.CFOverlay{TextColor: fc.Color}
				} else if cfPtr.TextColor == "" {
					cfPtr.TextColor = fc.Color
				}
			}
			var errHint string
			if v.Kind == value.KindError {
				errHint = eval.ExplainError(a.wb, sh.ID, ref, rawFormula, v.Err)
			}
			displayRaw := rawFormula
			if a.settings.R1C1 && strings.HasPrefix(displayRaw, "=") {
				displayRaw = ast.FormulaA1ToR1C1(displayRaw, ref)
			}
			cellDTO := dto.CellDTO{
				Row:              ref.Row,
				Col:              ref.Col,
				Display:          fc.Text,
				Raw:              displayRaw,
				Kind:             uint8(v.Kind),
				StyleID:          sid,
				Formula:          rec.FormulaID != 0,
				Comment:          sh.Comments[ref],
				Hyperlink:        sh.Hyperlinks[ref],
				CF:               cfPtr,
				Sparkline:        spDTO,
				HasDropdown:      len(analysis.DropdownOptionsForCell(a.wb, sh.ID, valRules, ref)) > 0,
				ErrorExplanation: errHint,
				PadLeft:          fc.PadLeft,
				PadRight:         fc.PadRight,
			}
			applyThreadDTO(&cellDTO, sh.Threads[ref])
			if len(sh.RichTexts) > 0 {
				if runs := sh.RichTextAt(ref, fc.Text); runs != nil {
					cellDTO.Rich = make([]dto.RichRunDTO, len(runs))
					for i, run := range runs {
						cellDTO.Rich[i] = dto.RichRunDTO{Text: run.Text, Font: run.Font}
					}
				}
			}
			if fc.HasSplit {
				cellDTO.AccountingLeft = fc.Left
				cellDTO.AccountingRight = fc.Right
				if fc.FillChar != " " {
					cellDTO.AccountingFill = fc.FillChar
				}
			}
			cells = append(cells, cellDTO)
			return true
		})
	}

	// Empty cells of styled columns/rows show the line style (fill, borders).
	if sh.HasLineStyles() {
		for _, r := range rects {
			if r.Area() > 400_000 {
				continue
			}
			for row := r.Start.Row; row <= r.End.Row; row++ {
				for col := r.Start.Col; col <= r.End.Col; col++ {
					ref := coord.CellRef{Row: row, Col: col}
					if _, ok := seenCells[ref]; ok {
						continue
					}
					sid := sh.LineStyleID(ref)
					if sid == style.DefaultStyleID {
						continue
					}
					seenCells[ref] = struct{}{}
					styles[sid] = a.wb.Styles.Get(sid)
					lineCell := dto.CellDTO{Row: row, Col: col, StyleID: sid,
						Comment: sh.Comments[ref], Hyperlink: sh.Hyperlinks[ref]}
					applyThreadDTO(&lineCell, sh.Threads[ref])
					cells = append(cells, lineCell)
				}
			}
		}
	}

	// Include empty cells carrying comments, threads, or sparklines inside the viewport or frozen strips.
	for ref, cm := range sh.Comments {
		if inAnyRect(ref) {
			if _, ok := seenCells[ref]; !ok {
				seenCells[ref] = struct{}{}
				emptyCell := dto.CellDTO{Row: ref.Row, Col: ref.Col, Comment: cm}
				applyThreadDTO(&emptyCell, sh.Threads[ref])
				cells = append(cells, emptyCell)
			}
		}
	}
	for ref, tc := range sh.Threads {
		if inAnyRect(ref) {
			if _, ok := seenCells[ref]; !ok {
				seenCells[ref] = struct{}{}
				emptyCell := dto.CellDTO{Row: ref.Row, Col: ref.Col}
				applyThreadDTO(&emptyCell, tc)
				cells = append(cells, emptyCell)
			}
		}
	}
	for ref, sp := range sh.Sparklines {
		if inAnyRect(ref) {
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

	// Send all non-default col widths / row heights up to endCol / endRow so frontend
	// object overlays can compute exact scrolled sheet-to-screen pixel offsets.
	colWidths := make(map[int32]float64)
	for c, props := range sh.ColMeta {
		if c <= endCol || c < sh.Freeze.Cols {
			if props.Hidden {
				colWidths[c] = 0
			} else if props.Width > 0 {
				colWidths[c] = props.Width
			}
		}
	}

	rowHeights := make(map[int32]float64)
	for r, props := range sh.RowMeta {
		if r <= endRow || r < sh.Freeze.Rows {
			if props.EffectiveHidden() {
				rowHeights[r] = 0
			} else if props.Height > 0 {
				rowHeights[r] = props.Height
			}
		}
	}

	seenMerges := make(map[coord.RangeRef]struct{})
	merges := make([]dto.MergeDTO, 0)
	for _, r := range rects {
		for _, m := range sh.MergesInRect(r) {
			n := m.Normalize()
			if _, dup := seenMerges[n]; dup {
				continue
			}
			seenMerges[n] = struct{}{}
			merges = append(merges, dto.MergeDTO{R1: n.Start.Row, C1: n.Start.Col, R2: n.End.Row, C2: n.End.Col})
		}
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
func (a *App) GetCellRaw(sheetID string, row, col int32) (res string, err error) {
	defer a.recoverBinding("GetCellRaw", &err)
	a.mu.RLock()
	defer a.mu.RUnlock()

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return "", err
	}
	if sh.BigData != nil {
		if col < 0 || int(col) >= len(sh.BigData.Columns) || row < 0 {
			return "", nil
		}
		if row == 0 {
			return sh.BigData.Columns[col].Name, nil
		}
		return sh.BigData.VisibleValueAt(int64(row-1), int(col)).DisplayString(), nil
	}
	raw := sh.RawInputAt(coord.CellRef{Row: row, Col: col})
	if a.settings.R1C1 && strings.HasPrefix(raw, "=") {
		return ast.FormulaA1ToR1C1(raw, coord.CellRef{Row: row, Col: col}), nil
	}
	return raw, nil
}

// GetSelectionStats computes Count/Sum/Average/Min/Max over the selected range for the status bar.
func (a *App) GetSelectionStats(sheetID string, r1, c1, r2, c2 int32) (res dto.SelectionStats, err error) {
	defer a.recoverBinding("GetSelectionStats", &err)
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

func (a *App) bigDataViewportLocked(sh *workbook.Sheet, rects []coord.RangeRef) dto.ViewportResponse {
	tbl := sh.BigData
	cols := len(tbl.Columns)
	visRows := tbl.VisibleRowCount()
	maxDataRow := min(visRows, int64(coord.MaxRows-1))

	hdrStyle := style.Style{Font: style.Font{Bold: true}, FillColor: "#F1F5F9"}
	styles := map[uint32]style.Style{1: hdrStyle}
	cells := make([]dto.CellDTO, 0, 256)
	seen := make(map[coord.CellRef]struct{})

	for _, r := range rects {
		if int64(r.Start.Row) > maxDataRow || cols == 0 {
			continue
		}
		rEnd := min(int64(r.End.Row), maxDataRow)
		cEnd := min(int(r.End.Col), cols-1)
		for row := int64(r.Start.Row); row <= rEnd; row++ {
			for col := int(r.Start.Col); col <= cEnd; col++ {
				if col < 0 {
					continue
				}
				ref := coord.CellRef{Row: int32(row), Col: int32(col)}
				if _, dup := seen[ref]; dup {
					continue
				}
				seen[ref] = struct{}{}
				if row == 0 {
					cells = append(cells, dto.CellDTO{
						Row:     0,
						Col:     int32(col),
						Display: tbl.Columns[col].Name,
						Kind:    uint8(value.KindString),
						StyleID: 1,
					})
					continue
				}
				v := tbl.VisibleValueAt(row-1, col)
				if v.IsEmpty() {
					continue
				}
				fc := numfmt.FormatDetailed(v, "")
				cells = append(cells, dto.CellDTO{
					Row:     int32(row),
					Col:     int32(col),
					Display: fc.Text,
					Kind:    uint8(v.Kind),
				})
			}
		}
	}

	var usedEndCol int32
	if cols > 0 {
		usedEndCol = int32(cols - 1)
	}
	return dto.ViewportResponse{
		SheetID:    sh.ID,
		Revision:   sh.Revision,
		Cells:      cells,
		Styles:     styles,
		ColWidths:  make(map[int32]float64),
		RowHeights: make(map[int32]float64),
		Merges:     []dto.MergeDTO{},
		Protected:  true,
		FreezeRows: max(1, sh.Freeze.Rows),
		FreezeCols: sh.Freeze.Cols,
		UsedEndRow: int32(maxDataRow),
		UsedEndCol: usedEndCol,
	}
}
