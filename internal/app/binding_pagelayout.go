package app

import (
	"fmt"
	"slices"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

// Bindings behind the Page Layout ("Разметка страницы") ribbon tab.

// GetPageSetup returns the print layout of sheetID.
func (a *App) GetPageSetup(sheetID string) (workbook.PageSetup, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return workbook.PageSetup{}, err
	}
	ps := sh.PageSetup.Clone()
	if ps.RowBreaks == nil {
		ps.RowBreaks = []int32{}
	}
	if ps.ColBreaks == nil {
		ps.ColBreaks = []int32{}
	}
	return ps, nil
}

// SetPageSetup replaces the print layout of sheetID (one undo step).
func (a *App) SetPageSetup(sheetID string, ps workbook.PageSetup) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := normalizePageSetup(&ps); err != nil {
		return dto.MutationResponse{}, err
	}
	ps.Custom = true
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Page Setup",
		Apply: func(sh *workbook.Sheet) error {
			sh.PageSetup = ps.Clone()
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, false), nil
}

func normalizePageSetup(ps *workbook.PageSetup) error {
	if ps.Paper == "" {
		ps.Paper = "A4"
	}
	if _, ok := workbook.PaperSizes[ps.Paper]; !ok {
		return fmt.Errorf("неизвестный размер бумаги %q", ps.Paper)
	}
	if ps.Scale != 0 && (ps.Scale < 10 || ps.Scale > 400) {
		return fmt.Errorf("масштаб должен быть от 10%% до 400%%")
	}
	if ps.FitWidth < 0 || ps.FitHeight < 0 || ps.FitWidth > 999 || ps.FitHeight > 999 {
		return fmt.Errorf("число страниц должно быть от 0 до 999")
	}
	m := ps.Margins
	for _, v := range []float64{m.Top, m.Bottom, m.Left, m.Right, m.Header, m.Footer} {
		if v < 0 || v > 10 {
			return fmt.Errorf("поля страницы должны быть от 0 до 25 см")
		}
	}
	if ps.PrintArea != nil {
		n := ps.PrintArea.Normalize()
		if n.Start.Row < 0 || n.Start.Col < 0 || n.End.Row >= coord.MaxRows || n.End.Col >= coord.MaxCols {
			return fmt.Errorf("область печати выходит за пределы листа")
		}
		ps.PrintArea = &n
	}
	fix := func(t *[2]int32, limit int32) (*[2]int32, error) {
		if t == nil {
			return nil, nil
		}
		a, b := min(t[0], t[1]), max(t[0], t[1])
		if a < 0 || b >= limit {
			return nil, fmt.Errorf("сквозные строки или столбцы выходят за пределы листа")
		}
		return &[2]int32{a, b}, nil
	}
	var err error
	if ps.TitleRows, err = fix(ps.TitleRows, coord.MaxRows); err != nil {
		return err
	}
	if ps.TitleCols, err = fix(ps.TitleCols, coord.MaxCols); err != nil {
		return err
	}
	clean := func(in []int32, limit int32) []int32 {
		out := make([]int32, 0, len(in))
		for _, v := range in {
			if v > 0 && v < limit {
				out = append(out, v)
			}
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	ps.RowBreaks = clean(ps.RowBreaks, coord.MaxRows)
	ps.ColBreaks = clean(ps.ColBreaks, coord.MaxCols)
	return nil
}
