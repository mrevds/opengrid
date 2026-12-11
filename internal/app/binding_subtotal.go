package app

import (
	"fmt"
	"slices"
	"strings"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/workbook"
)

// Data → «Промежуточные итоги» (Excel's Subtotal): a total row after every group of equal values in
// one column, a grand total, and outline groups to collapse the details.

// SubtotalFuncs maps the dialog's operations to SUBTOTAL codes and the label Excel puts on the row.
var subtotalFuncs = map[string]struct {
	code  int
	label string
}{
	"SUM":     {9, "Итог"},
	"COUNT":   {3, "Количество"},
	"AVERAGE": {1, "Среднее"},
	"MAX":     {4, "Максимум"},
	"MIN":     {5, "Минимум"},
}

// SubtotalField describes one column of the selected table for the dialog.
type SubtotalField struct {
	Offset  int32  `json:"offset"`
	Header  string `json:"header"`
	Numeric bool   `json:"numeric"`
}

// SubtotalFields lists the columns of the header+data range for the Subtotal dialog.
func (a *App) SubtotalFields(sheetID string, r1, c1, r2, c2 int32) ([]SubtotalField, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	out := []SubtotalField{}
	for _, p := range analysis.ProfileRange(a.wb, sh, rangeOf(r1, c1, r2, c2)) {
		out = append(out, SubtotalField{Offset: p.Offset, Header: p.Header, Numeric: p.Kind == analysis.ColumnNumber})
	}
	return out, nil
}

// ApplySubtotals inserts subtotal rows for range r1..r2 (r1 = header row). groupCol and totalCols are
// offsets from c1. Rows must already be sorted by the group column, as in Excel. One undo step.
func (a *App) ApplySubtotals(sheetID string, r1, c1, r2, c2, groupCol int32, fn string, totalCols []int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	n := rangeOf(r1, c1, r2, c2).Normalize()
	r1, c1, r2, c2 = n.Start.Row, n.Start.Col, n.End.Row, n.End.Col
	f, ok := subtotalFuncs[strings.ToUpper(fn)]
	if !ok {
		return dto.MutationResponse{}, fmt.Errorf("неизвестная операция %q", fn)
	}
	// Ignore blank rows at the bottom of the selection (a whole-column selection, or rows freed by
	// «Заменить текущие итоги»).
	for r2 > r1 {
		blank := true
		for c := c1; c <= c2 && blank; c++ {
			blank = sh.ValueAt(coord.CellRef{Row: r2, Col: c}).IsEmpty()
		}
		if !blank {
			break
		}
		r2--
	}
	if r2 <= r1 {
		return dto.MutationResponse{}, fmt.Errorf("выделите таблицу с заголовками и хотя бы одной строкой данных")
	}
	if groupCol < 0 || groupCol > c2-c1 {
		return dto.MutationResponse{}, fmt.Errorf("столбец группировки вне таблицы")
	}
	var cols []int32
	for _, tc := range totalCols {
		if tc >= 0 && tc <= c2-c1 && tc != groupCol && !slices.Contains(cols, tc) {
			cols = append(cols, tc)
		}
	}
	if len(cols) == 0 {
		return dto.MutationResponse{}, fmt.Errorf("отметьте хотя бы один столбец, по которому считать итоги")
	}
	slices.Sort(cols)

	// Runs of equal group values (blank keys form their own group, as in Excel).
	type run struct {
		key        string
		start, end int32
	}
	var runs []run
	for r := r1 + 1; r <= r2; r++ {
		k := sh.ValueAt(coord.CellRef{Row: r, Col: c1 + groupCol}).DisplayString()
		if len(runs) > 0 && strings.EqualFold(runs[len(runs)-1].key, k) {
			runs[len(runs)-1].end = r
			continue
		}
		runs = append(runs, run{key: k, start: r, end: r})
	}

	colName := func(off int32) string { return coord.ColToName(c1 + off) }
	formula := func(off, from, to int32) string {
		return fmt.Sprintf("=SUBTOTAL(%d,%s%d:%s%d)", f.code, colName(off), from+1, colName(off), to+1)
	}
	bold := func(row int32) command.Command {
		return &command.PatchRangeStyleCommand{
			SheetID: sheetID,
			Range:   coord.RangeRef{Start: coord.CellRef{Row: row, Col: c1}, End: coord.CellRef{Row: row, Col: c2}},
			Patch:   func(st style.Style) style.Style { st.Font.Bold = true; return st },
			Desc:    "Subtotal style",
		}
	}
	var cmds []command.Command
	// Bottom-up, so inserting a row never moves the groups still to be processed.
	for i := len(runs) - 1; i >= 0; i-- {
		rn := runs[i]
		at := rn.end + 1
		cmds = append(cmds, &command.InsertRowsCommand{SheetID: sheetID, AtRow: at, Count: 1})
		label := strings.TrimSpace(rn.key + " " + f.label)
		cmds = append(cmds, &command.SetCellInputCommand{SheetID: sheetID, Ref: coord.CellRef{Row: at, Col: c1 + groupCol}, Raw: label})
		for _, off := range cols {
			cmds = append(cmds, &command.SetCellInputCommand{SheetID: sheetID, Ref: coord.CellRef{Row: at, Col: c1 + off}, Raw: formula(off, rn.start, rn.end)})
		}
		cmds = append(cmds, bold(at))
	}
	last := r2 + int32(len(runs)) // last subtotal row after all inserts
	grand := last + 1
	cmds = append(cmds, &command.InsertRowsCommand{SheetID: sheetID, AtRow: grand, Count: 1})
	grandLabel := "Общий итог"
	if f.label != "Итог" {
		grandLabel = "Общий " + strings.ToLower(f.label)
		if f.label == "Количество" {
			grandLabel = "Общее количество"
		}
	}
	cmds = append(cmds, &command.SetCellInputCommand{SheetID: sheetID, Ref: coord.CellRef{Row: grand, Col: c1 + groupCol}, Raw: grandLabel})
	for _, off := range cols {
		cmds = append(cmds, &command.SetCellInputCommand{SheetID: sheetID, Ref: coord.CellRef{Row: grand, Col: c1 + off}, Raw: formula(off, r1+1, last)})
	}
	cmds = append(cmds, bold(grand))

	// Outline: one group over everything above the grand total, one per group's detail rows.
	cmds = append(cmds, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Subtotal outline",
		Apply: func(s *workbook.Sheet) error {
			a.nextID++
			s.RowGroups = append(s.RowGroups, workbook.OutlineGroup{ID: fmt.Sprintf("rg-%d", a.nextID), Start: r1 + 1, End: last})
			shift := int32(0)
			for _, rn := range runs {
				a.nextID++
				s.RowGroups = append(s.RowGroups, workbook.OutlineGroup{
					ID: fmt.Sprintf("rg-%d", a.nextID), Start: rn.start + shift, End: rn.end + shift,
				})
				shift++
			}
			return nil
		},
	})
	if _, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Промежуточные итоги", Commands: cmds}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// RemoveSubtotals deletes the subtotal rows (rows holding a SUBTOTAL formula) of the range and the
// outline groups inside it — Excel's «Убрать все». One undo step.
func (a *App) RemoveSubtotals(sheetID string, r1, c1, r2, c2 int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	n := rangeOf(r1, c1, r2, c2).Normalize()
	var rows []int32
	for r := n.Start.Row; r <= n.End.Row; r++ {
		for c := n.Start.Col; c <= n.End.Col; c++ {
			rec := sh.Grid.GetRecord(coord.CellRef{Row: r, Col: c})
			if rec.FormulaID != 0 && strings.Contains(strings.ToUpper(sh.FormulaByID(rec.FormulaID)), "SUBTOTAL(") {
				rows = append(rows, r)
				break
			}
		}
	}
	if len(rows) == 0 {
		return dto.MutationResponse{}, fmt.Errorf("в выделенной таблице нет промежуточных итогов")
	}
	var cmds []command.Command
	cmds = append(cmds, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Remove subtotal outline",
		Apply: func(s *workbook.Sheet) error {
			s.RowGroups = slices.DeleteFunc(s.RowGroups, func(g workbook.OutlineGroup) bool {
				return g.Start >= n.Start.Row && g.End <= n.End.Row
			})
			for r := n.Start.Row; r <= n.End.Row; r++ {
				if p, has := s.RowMeta[r]; has && p.Hidden {
					p.Hidden = false
					if p == (workbook.RowProps{}) {
						delete(s.RowMeta, r)
					} else {
						s.RowMeta[r] = p
					}
				}
			}
			return nil
		},
	})
	for i := len(rows) - 1; i >= 0; i-- {
		cmds = append(cmds, &command.DeleteRowsCommand{SheetID: sheetID, AtRow: rows[i], Count: 1})
	}
	if _, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Убрать промежуточные итоги", Commands: cmds}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}
