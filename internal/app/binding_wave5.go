package app

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/query"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/style"
	"opengrid/internal/core/workbook"
)

// ApplyOuterBorder applies an outer box border (thin or thick) around the perimeter of (r1,c1)-(r2,c2).
func (a *App) ApplyOuterBorder(sheetID string, r1, c1, r2, c2 int32, thick bool, color string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if strings.TrimSpace(color) == "" {
		color = "#201f1e"
	}
	line := style.BorderThin
	if thick {
		line = style.BorderThick
	}
	side := style.BorderSide{Line: line, Color: color}
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}.Normalize()
	if err := a.checkRangeEditableLocked(sheetID, rg); err != nil {
		return dto.MutationResponse{}, err
	}

	var cmds []command.Command
	cmds = append(cmds, &command.PatchRangeStyleCommand{
		SheetID: sheetID,
		Range:   coord.RangeRef{Start: rg.Start, End: coord.CellRef{Row: rg.Start.Row, Col: rg.End.Col}},
		Patch:   func(s style.Style) style.Style { s.Borders.Top = side; return s },
	})
	cmds = append(cmds, &command.PatchRangeStyleCommand{
		SheetID: sheetID,
		Range:   coord.RangeRef{Start: coord.CellRef{Row: rg.End.Row, Col: rg.Start.Col}, End: rg.End},
		Patch:   func(s style.Style) style.Style { s.Borders.Bottom = side; return s },
	})
	cmds = append(cmds, &command.PatchRangeStyleCommand{
		SheetID: sheetID,
		Range:   coord.RangeRef{Start: rg.Start, End: coord.CellRef{Row: rg.End.Row, Col: rg.Start.Col}},
		Patch:   func(s style.Style) style.Style { s.Borders.Left = side; return s },
	})
	cmds = append(cmds, &command.PatchRangeStyleCommand{
		SheetID: sheetID,
		Range:   coord.RangeRef{Start: coord.CellRef{Row: rg.Start.Row, Col: rg.End.Col}, End: rg.End},
		Patch:   func(s style.Style) style.Style { s.Borders.Right = side; return s },
	})

	cs, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Outer Border", Commands: cmds})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// MoveRange moves values, formulas (shifted), and styles from (srcR1,srcC1)-(srcR2,srcC2) to (dstR,dstC) as one Undo batch.
func (a *App) MoveRange(sheetID string, srcR1, srcC1, srcR2, srcC2, dstR, dstC int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	src := coord.RangeRef{Start: coord.CellRef{Row: srcR1, Col: srcC1}, End: coord.CellRef{Row: srcR2, Col: srcC2}}.Normalize()
	dRow := dstR - src.Start.Row
	dCol := dstC - src.Start.Col
	if dRow == 0 && dCol == 0 {
		return a.mutationRespLocked(sheetID, false), nil
	}

	type snap struct {
		dstRef coord.CellRef
		raw    string
		st     style.Style
	}
	rows := int(src.End.Row - src.Start.Row + 1)
	cols := int(src.End.Col - src.Start.Col + 1)
	snaps := make([]snap, 0, rows*cols)
	dstRange := coord.RangeRef{
		Start: coord.CellRef{Row: dstR, Col: dstC},
		End:   coord.CellRef{Row: dstR + int32(rows) - 1, Col: dstC + int32(cols) - 1},
	}
	if err := a.checkRangeEditableLocked(sheetID, src); err != nil {
		return dto.MutationResponse{}, err
	}
	if err := a.checkRangeEditableLocked(sheetID, dstRange); err != nil {
		return dto.MutationResponse{}, err
	}

	for r := src.Start.Row; r <= src.End.Row; r++ {
		for c := src.Start.Col; c <= src.End.Col; c++ {
			ref := coord.CellRef{Row: r, Col: c}
			target := coord.CellRef{Row: r + dRow, Col: c + dCol}
			if !target.Valid() {
				continue
			}
			raw := sh.RawInputAt(ref)
			if strings.HasPrefix(raw, "=") {
				raw = dag.ShiftFormula(raw, dRow, dCol)
			}
			rec := sh.Grid.GetRecord(ref)
			snaps = append(snaps, snap{
				dstRef: target,
				raw:    raw,
				st:     a.wb.Styles.Get(rec.StyleID),
			})
		}
	}

	var cmds []command.Command
	// Clear source cells that are outside the destination rectangle.
	for r := src.Start.Row; r <= src.End.Row; r++ {
		for c := src.Start.Col; c <= src.End.Col; c++ {
			ref := coord.CellRef{Row: r, Col: c}
			if !dstRange.Contains(ref) {
				cmds = append(cmds, &command.ClearRangeCommand{
					SheetID:     sheetID,
					Range:       coord.RangeRef{Start: ref, End: ref},
					ClearStyles: true,
				})
			}
		}
	}
	for _, sp := range snaps {
		cmds = append(cmds, &command.SetCellInputCommand{
			SheetID: sheetID,
			Ref:     sp.dstRef,
			Raw:     sp.raw,
		})
		stCopy := sp.st
		cmds = append(cmds, &command.PatchRangeStyleCommand{
			SheetID: sheetID,
			Range:   coord.RangeRef{Start: sp.dstRef, End: sp.dstRef},
			Patch:   func(_ style.Style) style.Style { return stCopy },
		})
	}

	cs, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Move Cells", Commands: cmds})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// AutoFitRow computes comfortable pixel height for row based on wrapped text lines and font sizes.
func (a *App) AutoFitRow(sheetID string, row int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetActionLocked(sheetID, "formatRows"); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	bestH := workbook.DefaultRowHeight
	if b, ok := sh.Grid.UsedBounds(); ok {
		rg := coord.RangeRef{
			Start: coord.CellRef{Row: row, Col: b.Start.Col},
			End:   coord.CellRef{Row: row, Col: b.End.Col},
		}
		sh.Grid.RangeRect(rg, func(ref coord.CellRef, rec storage.CellRecord) bool {
			text := sh.Grid.RecordToValue(rec).DisplayString()
			if text == "" {
				return true
			}
			st := a.wb.Styles.Get(rec.StyleID)
			fontSize := float64(st.Font.Size)
			if fontSize <= 0 {
				fontSize = 11
			}
			lineH := math.Round(fontSize*1.2) + 5
			lines := strings.Count(text, "\n") + 1
			if st.Align.WrapText {
				colW := sh.ColWidth(ref.Col)
				charsPerLine := max(4, int((colW-12)/math.Max(6, fontSize*0.65)))
				wrapped := 0
				for _, para := range strings.Split(text, "\n") {
					n := utf8.RuneCountInString(para)
					if n == 0 {
						wrapped++
					} else {
						wrapped += (n + charsPerLine - 1) / charsPerLine
					}
				}
				if wrapped > lines {
					lines = wrapped
				}
			}
			h := math.Min(320, math.Max(workbook.DefaultRowHeight, float64(lines)*lineH+6))
			if h > bestH {
				bestH = h
			}
			return true
		})
	}
	cs, err := a.history.Execute(a.wb, &command.ResizeRowCommand{SheetID: sheetID, Row: row, NewHeight: math.Round(bestH)})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// SortRangeMulti performs stable multi-level sorting across (r1,c1)-(r2,c2) as one Undo step.
func (a *App) SortRangeMulti(sheetID string, r1, c1, r2, c2 int32, keys []dto.SortKeyDTO, hasHeader bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetActionLocked(sheetID, "sort"); err != nil {
		return dto.MutationResponse{}, err
	}
	if len(keys) == 0 {
		return a.mutationRespLocked(sheetID, false), nil
	}
	specs := make([]query.SortSpec, len(keys))
	for i, k := range keys {
		specs[i] = query.SortSpec{Col: k.Col, Desc: k.Desc}
	}
	cs, err := a.history.Execute(a.wb, &command.SortRangeCommand{
		SheetID:   sheetID,
		Range:     coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}},
		Specs:     specs,
		HasHeader: hasHeader,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// SetSheetHidden hides or reveals a worksheet tab (refusing to hide the last visible sheet).
func (a *App) SetSheetHidden(sheetID string, hidden bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if hidden {
		visibleCount := 0
		var fallbackID string
		for _, s := range a.wb.Sheets {
			if !s.Hidden && s.ID != sheetID {
				visibleCount++
				if fallbackID == "" {
					fallbackID = s.ID
				}
			}
		}
		if visibleCount == 0 {
			return dto.MutationResponse{}, fmt.Errorf("cannot hide the last visible sheet")
		}
		sh.Hidden = true
		if a.wb.ActiveSheetID == sheetID {
			a.wb.ActiveSheetID = fallbackID
		}
	} else {
		sh.Hidden = false
		a.wb.ActiveSheetID = sheetID
	}
	sh.Touch()
	return a.mutationRespLocked(a.wb.ActiveSheetID, true), nil
}

func sortCFRulesByPriority(rules []workbook.CFRule) []workbook.CFRule {
	type indexed struct {
		rule workbook.CFRule
		prio int
		idx  int
	}
	items := make([]indexed, len(rules))
	for i, r := range rules {
		p := r.Priority
		if p <= 0 {
			p = 1_000_000 + i
		}
		items[i] = indexed{rule: r, prio: p, idx: i}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].prio != items[j].prio {
			return items[i].prio < items[j].prio
		}
		return items[i].idx < items[j].idx
	})
	out := make([]workbook.CFRule, len(items))
	for i := range items {
		out[i] = items[i].rule
	}
	return out
}

// ListCFRules returns all active conditional formatting rules on sheetID for the CF Rules Manager.
func (a *App) ListCFRules(sheetID string) []workbook.CFRule {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil || len(sh.CFRules) == 0 {
		return []workbook.CFRule{}
	}
	return sortCFRulesByPriority(sh.CFRules)
}

// RemoveCFRule deletes one conditional formatting rule by ID from sheetID.
func (a *App) RemoveCFRule(sheetID, ruleID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	sorted := sortCFRulesByPriority(sh.CFRules)
	kept := make([]workbook.CFRule, 0, len(sorted))
	removed := false
	for _, r := range sorted {
		if r.ID == ruleID {
			removed = true
			continue
		}
		kept = append(kept, r)
	}
	if !removed {
		return a.mutationRespLocked(sheetID, false), nil
	}
	for i := range kept {
		kept[i].Priority = i + 1
	}
	cs, err := a.history.Execute(a.wb, &command.ReplaceCFRulesCommand{
		SheetID: sheetID,
		Desc:    "Remove Conditional Formatting Rule",
		Next:    kept,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// MoveCFRule changes a conditional formatting rule's priority order by delta (-1 up, +1 down).
func (a *App) MoveCFRule(sheetID, ruleID string, delta int) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	rules := sortCFRulesByPriority(sh.CFRules)
	idx := -1
	for i := range rules {
		if rules[i].ID == ruleID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return a.mutationRespLocked(sheetID, false), nil
	}
	target := idx + delta
	if target < 0 {
		target = 0
	}
	if target >= len(rules) {
		target = len(rules) - 1
	}
	if target == idx {
		return a.mutationRespLocked(sheetID, false), nil
	}
	rules[idx], rules[target] = rules[target], rules[idx]
	for i := range rules {
		rules[i].Priority = i + 1
	}
	cs, err := a.history.Execute(a.wb, &command.ReplaceCFRulesCommand{
		SheetID: sheetID,
		Desc:    "Reorder Conditional Formatting",
		Next:    rules,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// UpdateCFRuleOptions updates stop-if-true on an existing conditional formatting rule.
func (a *App) UpdateCFRuleOptions(sheetID, ruleID string, stopIfTrue bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	next := make([]workbook.CFRule, len(sh.CFRules))
	copy(next, sh.CFRules)
	found := false
	for i := range next {
		if next[i].ID == ruleID {
			next[i].StopIfTrue = stopIfTrue
			found = true
			break
		}
	}
	if !found {
		return a.mutationRespLocked(sheetID, false), nil
	}
	cs, err := a.history.Execute(a.wb, &command.ReplaceCFRulesCommand{
		SheetID: sheetID,
		Desc:    "Update Conditional Formatting",
		Next:    next,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// GetRangeHeaders returns the display strings of row r1 across c1..c2 for the visual Pivot Table Builder.
func (a *App) GetRangeHeaders(sheetID string, r1, c1, r2, c2 int32) []string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return []string{}
	}
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}.Normalize()
	cols := int(rg.End.Col - rg.Start.Col + 1)
	if cols <= 0 || cols > 200 {
		return []string{}
	}
	out := make([]string, cols)
	for i := 0; i < cols; i++ {
		c := rg.Start.Col + int32(i)
		h := strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: rg.Start.Row, Col: c}).DisplayString())
		if h == "" {
			h = fmt.Sprintf("Column %s", coord.ColToName(c))
		}
		out[i] = h
	}
	return out
}
