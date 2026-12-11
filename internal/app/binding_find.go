package app

import (
	"fmt"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/io/clipio"
	"opengrid/internal/core/query"
	"opengrid/internal/core/style"
	"opengrid/internal/core/workbook"
)

// maxFindHits caps results so a "." regex over a big workbook stays responsive.
const maxFindHits = 10_000

func (a *App) findSheetsLocked(req dto.FindRequest) ([]*workbook.Sheet, error) {
	if !req.AllSheets {
		sh, err := a.wb.SheetByID(req.SheetID)
		if err != nil {
			return nil, err
		}
		return []*workbook.Sheet{sh}, nil
	}
	out := make([]*workbook.Sheet, 0, len(a.wb.Sheets))
	// Active sheet first, then the rest in tab order (as Excel's "Within: Workbook").
	if sh, err := a.wb.SheetByID(req.SheetID); err == nil {
		out = append(out, sh)
	}
	for _, sh := range a.wb.Sheets {
		if sh.ID != req.SheetID && !sh.Hidden {
			out = append(out, sh)
		}
	}
	return out, nil
}

// FindAll searches the active sheet or the whole workbook, optionally with a regular expression.
func (a *App) FindAll(req dto.FindRequest) ([]dto.FindMatchDTO, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sheets, err := a.findSheetsLocked(req)
	if err != nil {
		return nil, err
	}
	opts := query.FindOptions{Query: req.Query, MatchCase: req.MatchCase, WholeCell: req.WholeCell,
		Regex: req.Regex, SearchFormula: req.LookIn == "formulas"}
	out := make([]dto.FindMatchDTO, 0)
	for _, sh := range sheets {
		hits, err := query.Find(sh, opts)
		if err != nil {
			return nil, err
		}
		for _, h := range hits {
			if len(out) >= maxFindHits {
				return out, nil
			}
			out = append(out, dto.FindMatchDTO{SheetID: sh.ID, SheetName: sh.Name, Ref: h.Ref, Addr: h.Ref.String(), Text: h.Text})
		}
	}
	return out, nil
}

// ReplaceAll replaces matches in what was typed into cells (constants and formulas), as one undo step.
func (a *App) ReplaceAll(req dto.FindRequest) (dto.ReplaceResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if req.Query == "" {
		return dto.ReplaceResult{}, fmt.Errorf("введите, что искать")
	}
	sheets, err := a.findSheetsLocked(req)
	if err != nil {
		return dto.ReplaceResult{}, err
	}
	m, err := query.NewMatcher(query.FindOptions{Query: req.Query, MatchCase: req.MatchCase,
		WholeCell: req.WholeCell, Regex: req.Regex})
	if err != nil {
		return dto.ReplaceResult{}, err
	}
	var cmds []command.Command
	for _, sh := range sheets {
		hits, _ := query.Find(sh, query.FindOptions{Query: req.Query, MatchCase: req.MatchCase,
			WholeCell: req.WholeCell, Regex: req.Regex, SearchFormula: true})
		for _, h := range hits {
			if req.OnlyCell != nil && (sh.ID != req.SheetID || h.Ref != *req.OnlyCell) {
				continue
			}
			orig := sh.RawInputAt(h.Ref)
			next := m.Replace(orig, req.Replace)
			if next == orig {
				continue
			}
			if sh.Protected && !sh.UnlockedCells[h.Ref] {
				return dto.ReplaceResult{}, fmt.Errorf("лист «%s» защищён: ячейка %s заблокирована", sh.Name, h.Ref)
			}
			if vErr := analysis.ValidateInput(a.wb, sh.ID, sh.Validations, h.Ref, next); vErr != nil {
				return dto.ReplaceResult{}, vErr
			}
			cmds = append(cmds, &command.SetCellInputCommand{SheetID: sh.ID, Ref: h.Ref, Raw: next})
		}
	}
	if len(cmds) == 0 {
		return dto.ReplaceResult{Mutation: a.mutationRespLocked(req.SheetID, false)}, nil
	}
	if _, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Replace All", Commands: cmds}); err != nil {
		return dto.ReplaceResult{}, err
	}
	return dto.ReplaceResult{Mutation: a.mutationRespLocked(req.SheetID, true), Count: len(cmds)}, nil
}

// PasteHTML pastes the first table of clipboard HTML (Excel, Google Sheets, web pages) with its
// formatting and merged cells, as one undo step. Returns handled=false when the HTML has no table.
func (a *App) PasteHTML(sheetID string, startRow, startCol int32, htmlText string) (dto.PasteHTMLResult, error) {
	tb, ok, err := clipio.ParseHTMLTable(htmlText)
	if err != nil {
		return dto.PasteHTMLResult{}, err
	}
	if !ok || len(tb.Cells) == 0 {
		return dto.PasteHTMLResult{}, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.PasteHTMLResult{}, err
	}
	var cmds []command.Command
	for r, row := range tb.Cells {
		for c, cell := range row {
			if cell == nil {
				continue
			}
			ref := coord.CellRef{Row: startRow + int32(r), Col: startCol + int32(c)}
			if !ref.Valid() {
				continue
			}
			if sh.Protected && !sh.UnlockedCells[ref] {
				return dto.PasteHTMLResult{}, fmt.Errorf("лист «%s» защищён: ячейка %s заблокирована", sh.Name, ref)
			}
			if vErr := analysis.ValidateInput(a.wb, sheetID, sh.Validations, ref, cell.Raw); vErr != nil {
				return dto.PasteHTMLResult{}, vErr
			}
			cmds = append(cmds, &command.SetCellInputCommand{SheetID: sheetID, Ref: ref, Raw: cell.Raw})
			st := cell.Style
			cmds = append(cmds, &command.PatchRangeStyleCommand{SheetID: sheetID, Desc: "Paste Formats",
				Range: coord.RangeRef{Start: ref, End: ref}, Patch: func(style.Style) style.Style { return st }})
		}
	}
	for _, m := range tb.Merges {
		rg := coord.RangeRef{
			Start: coord.CellRef{Row: startRow + int32(m[0]), Col: startCol + int32(m[1])},
			End:   coord.CellRef{Row: startRow + int32(m[0]+m[2]-1), Col: startCol + int32(m[1]+m[3]-1)},
		}
		if rg.Start.Valid() && rg.End.Valid() {
			cmds = append(cmds, &command.MergeCellsCommand{SheetID: sheetID, Range: rg, Mode: command.MergeAll})
		}
	}
	if len(cmds) == 0 {
		return dto.PasteHTMLResult{}, nil
	}
	cs, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Paste", Commands: cmds})
	if err != nil {
		return dto.PasteHTMLResult{}, err
	}
	rows := int32(len(tb.Cells))
	var cols int32
	for _, row := range tb.Cells {
		cols = max(cols, int32(len(row)))
	}
	return dto.PasteHTMLResult{Handled: true, Rows: rows, Cols: cols, Mutation: a.mutationRespLocked(cs.SheetID, true)}, nil
}
