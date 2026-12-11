package app

import (
	"fmt"
	"unicode/utf8"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// Normalize1CReport turns a report opened from 1C (.xls/.xlsx with a title, merged
// multi-line header and totals) into a flat table on a new sheet (one undo step).
func (a *App) Normalize1CReport(req dto.Report1CRequest) (dto.Report1CResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.Report1CResult{}, err
	}
	src, err := a.wb.SheetByID(req.SheetID)
	if err != nil {
		return dto.Report1CResult{}, err
	}
	tb, err := analysis.Normalize1CReport(src, analysis.Report1COptions{
		DropTotals:    req.DropTotals,
		DropEmptyCols: req.DropEmptyCols,
		ConvertText:   req.ConvertText,
	})
	if err != nil {
		return dto.Report1CResult{}, err
	}

	sh := workbook.NewSheet(a.nextSheetIDLocked(), a.uniqueSheetNameLocked(truncRunes(src.Name, 20)+" (таблица)"))
	thin := style.BorderSide{Line: style.BorderThin, Color: "#CBD5E1"}
	all := style.Borders{Top: thin, Bottom: thin, Left: thin, Right: thin}
	hdr := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#E2E8F0", Align: style.Alignment{WrapText: true, Vertical: style.VAlignMiddle}, Borders: all})
	colStyle := make([]uint32, len(tb.NumFmts))
	for c, f := range tb.NumFmts {
		colStyle[c] = a.wb.Styles.Intern(style.Style{NumFmt: f})
	}
	widths := make([]int, len(tb.NumFmts))
	for r, row := range tb.Rows {
		for c, v := range row {
			ref := coord.CellRef{Row: int32(r), Col: int32(c)}
			if !v.IsEmpty() {
				sh.Grid.SetValue(ref, v)
			}
			if r == 0 {
				setCellStyle(sh, ref, hdr)
			} else if !v.IsEmpty() {
				setCellStyle(sh, ref, colStyle[c])
			}
			n := utf8.RuneCountInString(v.DisplayString())
			if v.Kind == value.KindNumber {
				n = 12
			}
			if r == 0 {
				n = min(n, 24)
			}
			widths[c] = max(widths[c], n)
		}
	}
	for c, w := range widths {
		sh.SetColWidth(int32(c), float64(min(max(w, 6), 50))*7.5+12)
	}
	sh.Freeze = workbook.FreezePanes{Rows: 1}
	last := coord.CellRef{Row: int32(len(tb.Rows) - 1), Col: int32(len(tb.NumFmts) - 1)}
	af := coord.RangeRef{Start: coord.CellRef{}, End: last}
	sh.AutoFilterRange = &af

	if _, err := a.history.Execute(a.wb, &command.AddPopulatedSheetCommand{LabelText: "Отчёт 1С → таблица", Sheet: sh}); err != nil {
		return dto.Report1CResult{}, err
	}
	return dto.Report1CResult{
		Mutation:      a.mutationRespLocked(sh.ID, true),
		SheetName:     sh.Name,
		Title:         tb.Title,
		HeaderRow:     tb.HeaderRow + 1,
		HeaderLines:   tb.HeaderLines,
		Rows:          len(tb.Rows) - 1,
		Cols:          len(tb.NumFmts),
		TotalsDropped: tb.TotalsDropped,
		Converted:     tb.Converted,
	}, nil
}

func truncRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// mxlError explains that the 1C internal format must be saved as Excel first.
func mxlError() error {
	return fmt.Errorf("формат .mxl — внутренний формат 1С, его не читает никто, кроме 1С. " +
		"В 1С откройте отчёт и выберите «Сохранить как» → «Лист Excel 2007 (.xlsx)», затем откройте файл здесь " +
		"и нажмите «Данные → Отчёт 1С»")
}
