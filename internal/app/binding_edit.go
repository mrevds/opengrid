package app

import (
	"fmt"
	"strings"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/io/clipio"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/query"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// SetCellInput updates a single cell (value or formula) through the Undo/Redo history,
// enforcing any active Data Validation rules on the target cell.
func (a *App) SetCellInput(sheetID string, row, col int32, raw string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	ref := coord.CellRef{Row: row, Col: col}
	if sh, err := a.wb.SheetByID(sheetID); err == nil {
		if sh.Protected && !sh.UnlockedCells[ref] {
			return dto.MutationResponse{}, fmt.Errorf("sheet %q is protected: cell %s is locked", sh.Name, ref)
		}
		if sh.DataTableAt(ref) >= 0 {
			return dto.MutationResponse{}, fmt.Errorf("нельзя изменить часть таблицы данных")
		}
		if err := analysis.ValidateInput(a.wb, sheetID, sh.Validations, ref, raw); err != nil {
			return dto.MutationResponse{}, err
		}
		// Text format "@": keep input as typed ("007", ИНН, "=A1"), like Excel.
		if raw != "" && !strings.HasPrefix(raw, "'") && a.wb.Styles.Get(sh.Grid.GetRecord(ref).StyleID).NumFmt == "@" {
			raw = "'" + raw
		}
	}

	cs, err := a.history.Execute(a.wb, &command.SetCellInputCommand{
		SheetID: sheetID,
		Ref:     ref,
		Raw:     raw,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// ClearRange clears values and formulas in the specified rectangle.
func (a *App) ClearRange(sheetID string, r1, c1, r2, c2 int32, clearStyles bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}
	if err := a.checkRangeEditableLocked(sheetID, rg); err != nil {
		return dto.MutationResponse{}, err
	}
	var clearCmd command.Command = &command.ClearRangeCommand{
		SheetID:     sheetID,
		Range:       rg,
		ClearStyles: clearStyles,
	}
	if sh, err := a.wb.SheetByID(sheetID); err == nil && len(sh.DataTables) > 0 {
		drop, err := dataTableEditGuard(sh, rg)
		if err != nil {
			return dto.MutationResponse{}, err
		}
		if len(drop) > 0 {
			clearCmd = &command.BatchCommand{Name: "Clear", Commands: []command.Command{
				removeDataTablesCommand(sheetID, drop), clearCmd,
			}}
		}
	}

	cs, err := a.history.Execute(a.wb, clearCmd)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// ApplyStylePatch applies partial style updates to a cell range as one reversible Undo step.
func (a *App) ApplyStylePatch(sheetID string, r1, c1, r2, c2 int32, patch dto.StylePatch) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}
	if err := a.checkRangeEditableLocked(sheetID, rg); err != nil {
		return dto.MutationResponse{}, err
	}

	cs, err := a.history.Execute(a.wb, &command.PatchRangeStyleCommand{
		SheetID: sheetID,
		Range:   rg,
		Desc:    "Format Cells",
		Patch: func(s style.Style) style.Style {
			if patch.FontFamily != nil {
				s.Font.Family = *patch.FontFamily
			}
			if patch.Bold != nil {
				s.Font.Bold = *patch.Bold
			}
			if patch.Italic != nil {
				s.Font.Italic = *patch.Italic
			}
			if patch.UnderlineStyle != nil {
				switch *patch.UnderlineStyle {
				case style.UnderlineSingle, style.UnderlineDouble, style.UnderlineSingleAccounting, style.UnderlineDoubleAccounting:
					s.Font.UnderlineStyle = *patch.UnderlineStyle
					s.Font.Underline = true
				default:
					s.Font.UnderlineStyle = style.UnderlineNone
					s.Font.Underline = false
				}
			} else if patch.Underline != nil {
				s.Font.Underline = *patch.Underline
				if *patch.Underline {
					if s.Font.UnderlineStyle == style.UnderlineNone {
						s.Font.UnderlineStyle = style.UnderlineSingle
					}
				} else {
					s.Font.UnderlineStyle = style.UnderlineNone
				}
			}
			if patch.Strikethrough != nil {
				s.Font.Strikethrough = *patch.Strikethrough
			}
			if patch.FontColor != nil {
				s.Font.Color = *patch.FontColor
			}
			if patch.FillColor != nil {
				s.FillColor = *patch.FillColor
			}
			if patch.FontSize != nil {
				s.Font.Size = *patch.FontSize
			}
			if patch.HAlign != nil {
				s.Align.Horizontal = style.HAlign(*patch.HAlign)
			}
			if patch.VAlign != nil {
				s.Align.Vertical = style.VAlign(*patch.VAlign)
			}
			if patch.Rotation != nil {
				rot := *patch.Rotation
				if rot < -90 {
					rot = -90
				} else if rot > 90 {
					rot = 90
				}
				s.Align.Rotation = rot
			}
			if patch.Indent != nil {
				s.Align.Indent = *patch.Indent
			}
			if patch.WrapText != nil {
				s.Align.WrapText = *patch.WrapText
			}
			if patch.NumFmt != nil {
				s.NumFmt = *patch.NumFmt
			}
			if patch.BorderAll != nil && *patch.BorderAll {
				side := style.BorderSide{Line: style.BorderThin, Color: "#475569"}
				s.Borders = style.Borders{Top: side, Right: side, Bottom: side, Left: side}
			}
			if patch.ClearBorders != nil && *patch.ClearBorders {
				s.Borders = style.Borders{}
			}
			if patch.BorderMode != nil {
				bCol := "#334155"
				if patch.BorderColor != nil && *patch.BorderColor != "" {
					bCol = *patch.BorderColor
				}
				thin := style.BorderSide{Line: style.BorderThin, Color: bCol}
				switch *patch.BorderMode {
				case "all":
					s.Borders = style.Borders{Top: thin, Right: thin, Bottom: thin, Left: thin}
				case "bottom":
					s.Borders.Bottom = thin
				case "bottom_double":
					s.Borders.Bottom = style.BorderSide{Line: style.BorderDouble, Color: bCol}
				case "top":
					s.Borders.Top = thin
				case "left":
					s.Borders.Left = thin
				case "right":
					s.Borders.Right = thin
				case "dashed":
					d := style.BorderSide{Line: style.BorderDashed, Color: bCol}
					s.Borders = style.Borders{Top: d, Right: d, Bottom: d, Left: d}
				case "none":
					s.Borders = style.Borders{}
				}
			}
			return s
		},
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// CopyRange serializes a range into TSV (display values for external apps),
// RawTSV (formulas for internal paste), and HTML table formats for clipboard interop.
func (a *App) CopyRange(sheetID string, r1, c1, r2, c2 int32) (dto.ClipboardPayload, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.ClipboardPayload{}, err
	}
	n := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}.Normalize()
	rowCount := n.End.Row - n.Start.Row + 1
	colCount := n.End.Col - n.Start.Col + 1
	displayRows := make([][]string, 0, rowCount)
	rawRows := make([][]string, 0, rowCount)
	for r := n.Start.Row; r <= n.End.Row; r++ {
		dRow := make([]string, 0, colCount)
		rRow := make([]string, 0, colCount)
		for c := n.Start.Col; c <= n.End.Col; c++ {
			ref := coord.CellRef{Row: r, Col: c}
			rec := sh.Grid.GetRecord(ref)
			v := sh.Grid.RecordToValue(rec)
			disp := v.DisplayString()
			if rec.StyleID != style.DefaultStyleID {
				st := a.wb.Styles.Get(rec.StyleID)
				if st.NumFmt != "" && !strings.EqualFold(st.NumFmt, "General") {
					disp = numfmt.Format(v, st.NumFmt)
				}
			}
			dRow = append(dRow, disp)
			rRow = append(rRow, sh.RawInputAt(ref))
		}
		displayRows = append(displayRows, dRow)
		rawRows = append(rawRows, rRow)
	}
	return dto.ClipboardPayload{
		TSV:    clipio.EncodeTSV(displayRows),
		RawTSV: clipio.EncodeTSV(rawRows),
		HTML:   clipio.EncodeHTML(displayRows),
	}, nil
}

// PasteTSV pastes TSV text at (startRow, startCol) as a single Undo batch,
// optionally shifting relative formulas when pasted from an internal copy origin.
func (a *App) PasteTSV(sheetID string, startRow, startCol int32, tsv string, srcRow, srcCol int32, shiftFormulas bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	matrix := clipio.DecodeTSV(tsv)
	if len(matrix) == 0 {
		return a.mutationRespLocked(sheetID, false), nil
	}

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	dRow := startRow - srcRow
	dCol := startCol - srcCol
	cmds := make([]command.Command, 0, len(matrix)*len(matrix[0]))
	for rOff, row := range matrix {
		for cOff, raw := range row {
			ref := coord.CellRef{Row: startRow + int32(rOff), Col: startCol + int32(cOff)}
			if !ref.Valid() {
				continue
			}
			if sh.Protected && !sh.UnlockedCells[ref] {
				return dto.MutationResponse{}, fmt.Errorf("лист «%s» защищён: ячейка %s заблокирована", sh.Name, ref)
			}
			cellRaw := raw
			if shiftFormulas && strings.HasPrefix(raw, "=") {
				cellRaw = dag.ShiftFormula(raw, dRow, dCol)
			}
			if vErr := analysis.ValidateInput(a.wb, sheetID, sh.Validations, ref, cellRaw); vErr != nil {
				return dto.MutationResponse{}, vErr
			}
			cmds = append(cmds, &command.SetCellInputCommand{
				SheetID: sheetID,
				Ref:     ref,
				Raw:     cellRaw,
			})
		}
	}

	cs, err := a.history.Execute(a.wb, &command.BatchCommand{
		Name:     "Paste",
		Commands: cmds,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// AutoFill fills target range from source range, shifting relative formulas or extending numeric series.
func (a *App) AutoFill(sheetID string, srcR1, srcC1, srcR2, srcC2, dstR1, dstC1, dstR2, dstC2 int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	src := coord.RangeRef{Start: coord.CellRef{Row: srcR1, Col: srcC1}, End: coord.CellRef{Row: srcR2, Col: srcC2}}.Normalize()
	dst := coord.RangeRef{Start: coord.CellRef{Row: dstR1, Col: dstC1}, End: coord.CellRef{Row: dstR2, Col: dstC2}}.Normalize()
	if err := a.checkRangeEditableLocked(sheetID, dst); err != nil {
		return dto.MutationResponse{}, err
	}

	srcRows := src.End.Row - src.Start.Row + 1
	srcCols := src.End.Col - src.Start.Col + 1

	var cmds []command.Command
	for r := dst.Start.Row; r <= dst.End.Row; r++ {
		for c := dst.Start.Col; c <= dst.End.Col; c++ {
			target := coord.CellRef{Row: r, Col: c}
			if src.Contains(target) {
				continue
			}
			sr := src.Start.Row + modInt32(r-src.Start.Row, srcRows)
			sc := src.Start.Col + modInt32(c-src.Start.Col, srcCols)
			srcRef := coord.CellRef{Row: sr, Col: sc}
			raw := sh.RawInputAt(srcRef)

			switch {
			case strings.HasPrefix(raw, "="):
				raw = dag.ShiftFormula(raw, r-sr, c-sc)
			case srcRows == 1 && srcCols == 1:
				if nextSeq, ok := extendTextSeries(raw, int((r-sr)+(c-sc))); ok {
					raw = nextSeq
				}
			case srcRows >= 2 && dst.Start.Col == src.Start.Col && dst.End.Col == src.End.Col:
				// Linear numeric series extrapolation down a column (e.g. 1, 2 -> 3, 4, 5).
				v0 := sh.ValueAt(coord.CellRef{Row: src.Start.Row, Col: c})
				v1 := sh.ValueAt(coord.CellRef{Row: src.Start.Row + 1, Col: c})
				if v0.Kind == value.KindNumber && v1.Kind == value.KindNumber {
					step := v1.Num - v0.Num
					nextVal := v0.Num + step*float64(r-src.Start.Row)
					raw = value.Number(nextVal).DisplayString()
				}
			}

			cmds = append(cmds, &command.SetCellInputCommand{
				SheetID: sheetID,
				Ref:     target,
				Raw:     raw,
			})
		}
	}

	if len(cmds) == 0 {
		return a.mutationRespLocked(sheetID, false), nil
	}
	cs, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "AutoFill", Commands: cmds})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// Undo reverts the last command.
func (a *App) Undo() (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cs, err := a.history.Undo(a.wb)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// Redo re-applies the last undone command.
func (a *App) Redo() (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cs, err := a.history.Redo(a.wb)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// ResizeCol sets a custom width for col.
func (a *App) ResizeCol(sheetID string, col int32, width float64) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cs, err := a.history.Execute(a.wb, &command.ResizeColCommand{SheetID: sheetID, Col: col, NewWidth: width})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// ResizeRow sets a custom height for row.
func (a *App) ResizeRow(sheetID string, row int32, height float64) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cs, err := a.history.Execute(a.wb, &command.ResizeRowCommand{SheetID: sheetID, Row: row, NewHeight: height})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// InsertRows inserts count blank rows at atRow.
func (a *App) InsertRows(sheetID string, atRow, count int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	cs, err := a.history.Execute(a.wb, &command.InsertRowsCommand{SheetID: sheetID, AtRow: atRow, Count: count})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// DeleteRows deletes count rows starting at atRow.
func (a *App) DeleteRows(sheetID string, atRow, count int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	cs, err := a.history.Execute(a.wb, &command.DeleteRowsCommand{SheetID: sheetID, AtRow: atRow, Count: count})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// ToggleMerge merges the range if unmerged, or unmerges any overlapping merges (undoable).
func (a *App) ToggleMerge(sheetID string, r1, c1, r2, c2 int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}
	if err := a.checkRangeEditableLocked(sheetID, rg); err != nil {
		return dto.MutationResponse{}, err
	}
	cs, err := a.history.Execute(a.wb, &command.ToggleMergeCommand{
		SheetID: sheetID,
		Range:   rg,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// SetFreezePanes freezes the first rows and cols on sheetID (undoable).
func (a *App) SetFreezePanes(sheetID string, rows, cols int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cs, err := a.history.Execute(a.wb, &command.SetFreezePanesCommand{
		SheetID: sheetID,
		Rows:    rows,
		Cols:    cols,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// SortRange sorts rows within (r1,c1)-(r2,c2) by sortCol (undoable).
func (a *App) SortRange(sheetID string, r1, c1, r2, c2, sortCol int32, desc, hasHeader bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	cs, err := a.history.Execute(a.wb, &command.SortRangeCommand{
		SheetID:   sheetID,
		Range:     coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}},
		Specs:     []query.SortSpec{{Col: sortCol, Desc: desc}},
		HasHeader: hasHeader,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// ApplyAutoFilter filters rows within (r1,c1)-(r2,c2) where filterCol matches criteria (e.g. ">100").
func (a *App) ApplyAutoFilter(sheetID string, r1, c1, r2, c2, filterCol int32, criteria string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}
	query.ApplyAutoFilter(sh, rg, []query.ColumnFilter{{Col: filterCol, Criteria: value.String(criteria)}})
	sh.SyncObjectPositions()
	return a.mutationRespLocked(sheetID, true), nil
}

// ClearAutoFilter restores all rows hidden by AutoFilter.
func (a *App) ClearAutoFilter(sheetID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	query.ClearAutoFilter(sh)
	sh.SyncObjectPositions()
	return a.mutationRespLocked(sheetID, true), nil
}

// FindInSheet searches for text across the active sheet.
func (a *App) FindInSheet(sheetID, queryText string, matchCase, wholeCell bool) ([]dto.FindMatchDTO, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	hits := query.FindInSheet(sh, query.FindOptions{
		Query:     queryText,
		MatchCase: matchCase,
		WholeCell: wholeCell,
	})
	out := make([]dto.FindMatchDTO, len(hits))
	for i, h := range hits {
		out[i] = dto.FindMatchDTO{SheetID: h.SheetID, Ref: h.Ref, Addr: h.Ref.String(), Text: h.Text}
	}
	return out, nil
}

// CreatePivot builds a Pivot Table from req and writes it onto a newly created sheet (undoable).
func (a *App) CreatePivot(req dto.PivotRequest) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	res, err := analysis.BuildPivot(a.wb, pivotSpecOf(req))
	if err != nil {
		return dto.MutationResponse{}, err
	}
	pivotName := fmt.Sprintf("Pivot_%d", len(a.wb.Sheets)+1)
	cs, err := a.history.Execute(a.wb, &command.CreateSheetCommand{
		LabelText: "Create Pivot Table",
		SheetName: pivotName,
		Populate: func(sh *workbook.Sheet) error {
			a.populatePivotSheetLocked(sh, req, res)
			return nil
		},
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// pivotSpecOf converts a PivotRequest DTO into an analysis.PivotSpec.
func pivotSpecOf(req dto.PivotRequest) analysis.PivotSpec {
	return analysis.PivotSpec{
		SourceSheetID:  req.SourceSheetID,
		SourceRange:    coord.RangeRef{Start: coord.CellRef{Row: req.R1, Col: req.C1}, End: coord.CellRef{Row: req.R2, Col: req.C2}},
		RowFieldCol:    req.RowFieldCol,
		HasSubRow:      req.SubRowFieldCol >= 0,
		SubRowFieldCol: req.SubRowFieldCol,
		ColFieldCol:    req.ColFieldCol,
		ValueFieldCol:  req.ValueFieldCol,
		FilterFieldCol: req.FilterFieldCol,
		FilterValue:    req.FilterValue,
		Agg:            analysis.AggFunc(strings.ToUpper(req.Agg)),
		ShowAs:         req.ShowAs,
		DateGroup:      req.DateGroup,
	}
}

func (a *App) populatePivotSheetLocked(sh *workbook.Sheet, req dto.PivotRequest, res analysis.PivotResult) {
	analysis.WritePivotToSheet(sh, coord.CellRef{Row: 0, Col: 0}, res)
	if res.IsPct {
		a.applyPivotPctFormatLocked(sh, res)
	}
	sh.Pivot = &workbook.PivotMeta{
		SourceSheetID:  req.SourceSheetID,
		SourceRange:    coord.RangeRef{Start: coord.CellRef{Row: req.R1, Col: req.C1}, End: coord.CellRef{Row: req.R2, Col: req.C2}},
		RowFieldCol:    req.RowFieldCol,
		SubRowFieldCol: req.SubRowFieldCol,
		ColFieldCol:    req.ColFieldCol,
		ValueFieldCol:  req.ValueFieldCol,
		FilterFieldCol: req.FilterFieldCol,
		FilterValue:    req.FilterValue,
		Agg:            strings.ToUpper(req.Agg),
		ShowAs:         req.ShowAs,
		DateGroup:      req.DateGroup,
	}
}

// AddSheet adds a new tab and activates it.
func (a *App) AddSheet(name string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.MutationResponse{}, err
	}
	cs, err := a.history.Execute(a.wb, &command.AddSheetCommand{Name: name})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// SwitchSheet activates the sheet with sheetID.
func (a *App) SwitchSheet(sheetID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := a.wb.SheetByID(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	a.wb.ActiveSheetID = sheetID
	return a.mutationRespLocked(sheetID, true), nil
}

// RenameSheet renames sheetID to newName.
func (a *App) RenameSheet(sheetID, newName string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.MutationResponse{}, err
	}
	cs, err := a.history.Execute(a.wb, &command.RenameSheetCommand{SheetID: sheetID, NewName: newName})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, false), nil
}

// DeleteSheet deletes sheetID (unless it is the last sheet).
func (a *App) DeleteSheet(sheetID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.MutationResponse{}, err
	}
	cs, err := a.history.Execute(a.wb, &command.DeleteSheetCommand{SheetID: sheetID})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

func modInt32(a, m int32) int32 {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func extendTextSeries(seed string, step int) (string, bool) {
	lists := [][]string{
		{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"},
		{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"},
		{"Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс"},
		{"Понедельник", "Вторник", "Среда", "Четверг", "Пятница", "Суббота", "Воскресенье"},
		{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
		{"Янв", "Фев", "Мар", "Апр", "Май", "Июн", "Июл", "Авг", "Сен", "Окт", "Ноя", "Дек"},
		{"Q1", "Q2", "Q3", "Q4"},
	}
	trimmed := strings.TrimSpace(seed)
	for _, list := range lists {
		for idx, item := range list {
			if strings.EqualFold(item, trimmed) {
				n := len(list)
				target := ((idx+step)%n + n) % n
				return list[target], true
			}
		}
	}
	return "", false
}
