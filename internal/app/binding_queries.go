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
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// ListPowerQueries returns a copy of all saved Power Query pipelines in the workbook.
func (a *App) ListPowerQueries() []workbook.PowerQuery {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := workbook.ClonePowerQueries(a.wb.Queries)
	if out == nil {
		return []workbook.PowerQuery{}
	}
	return out
}

// SavePowerQuery creates or updates a repeatable Power Query definition (undoable).
func (a *App) SavePowerQuery(q workbook.PowerQuery) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	q.Name = strings.TrimSpace(q.Name)
	if q.Name == "" {
		return dto.MutationResponse{}, fmt.Errorf("power query name is required")
	}
	cloned := workbook.ClonePowerQueries([]workbook.PowerQuery{q})[0]
	cloned.ID = strings.TrimSpace(cloned.ID)
	if cloned.ID == "" {
		for {
			a.nextID++
			candidate := fmt.Sprintf("pq-%d", a.nextID)
			if !slices.ContainsFunc(a.wb.Queries, func(existing workbook.PowerQuery) bool { return existing.ID == candidate }) {
				cloned.ID = candidate
				break
			}
		}
	}

	next := workbook.ClonePowerQueries(a.wb.Queries)
	desc := "Save Power Query"
	idx := slices.IndexFunc(next, func(existing workbook.PowerQuery) bool { return existing.ID == cloned.ID })
	if idx >= 0 {
		next[idx] = cloned
		desc = "Update Power Query"
	} else {
		next = append(next, cloned)
	}

	cs, err := a.history.Execute(a.wb, &command.ReplaceQueriesCommand{
		Desc: desc,
		Next: next,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// DeletePowerQuery removes a saved Power Query definition by ID (undoable).
func (a *App) DeletePowerQuery(id string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := slices.IndexFunc(a.wb.Queries, func(q workbook.PowerQuery) bool { return q.ID == id })
	if idx < 0 {
		return dto.MutationResponse{}, fmt.Errorf("power query %q not found", id)
	}
	next := workbook.ClonePowerQueries(a.wb.Queries)
	next = slices.Delete(next, idx, idx+1)

	cs, err := a.history.Execute(a.wb, &command.ReplaceQueriesCommand{
		Desc: "Delete Power Query",
		Next: next,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// RunPowerQuery executes the saved Power Query with id and materializes its result table onto a sheet (undoable).
func (a *App) RunPowerQuery(id string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := slices.IndexFunc(a.wb.Queries, func(q workbook.PowerQuery) bool { return q.ID == id })
	if idx < 0 {
		return dto.MutationResponse{}, fmt.Errorf("power query %q not found", id)
	}
	cmd, targetID, err := a.buildRunPowerQueryCommandLocked(a.wb.Queries[idx], nil)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if cmd == nil {
		return a.mutationRespLocked(targetID, false), nil
	}
	cs, err := a.history.Execute(a.wb, cmd)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// RefreshAllPowerQueries re-executes every saved Power Query in the workbook in one undo step.
func (a *App) RefreshAllPowerQueries() (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if len(a.wb.Queries) == 0 {
		return a.mutationRespLocked(a.wb.ActiveSheetID, false), nil
	}

	reserved := make(map[string]bool)
	cmds := make([]command.Command, 0, len(a.wb.Queries))
	lastTargetID := a.wb.ActiveSheetID
	for _, q := range a.wb.Queries {
		cmd, tid, err := a.buildRunPowerQueryCommandLocked(q, reserved)
		if err != nil {
			return dto.MutationResponse{}, err
		}
		if tid != "" {
			lastTargetID = tid
		}
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	if len(cmds) == 0 {
		return a.mutationRespLocked(lastTargetID, false), nil
	}
	cs, err := a.history.Execute(a.wb, &command.BatchCommand{
		Name:     "Refresh All Power Queries",
		Commands: cmds,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

func (a *App) buildRunPowerQueryCommandLocked(q workbook.PowerQuery, reserved map[string]bool) (command.Command, string, error) {
	res, err := analysis.RunPowerQuery(a.wb, q)
	if err != nil {
		return nil, "", err
	}
	if len(res.Rows)+1 > int(coord.MaxRows) || len(res.Columns) > int(coord.MaxCols) {
		return nil, "", fmt.Errorf("power query result does not fit on the sheet")
	}

	target := strings.TrimSpace(q.TargetSheet)
	if target != "" {
		if existing, err := a.wb.SheetByName(target); err == nil {
			if err := a.checkSheetEditableLocked(existing.ID); err != nil {
				return nil, "", err
			}
			cmds := make([]command.Command, 0, 1+len(res.Columns)*(len(res.Rows)+2))
			if ub, ok := existing.Grid.UsedBounds(); ok {
				cmds = append(cmds, &command.ClearRangeCommand{
					SheetID:     existing.ID,
					Range:       ub,
					ClearStyles: true,
				})
			}
			hdrStyle := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}})
			for c, colName := range res.Columns {
				ref := coord.CellRef{Row: 0, Col: int32(c)}
				cmds = append(cmds,
					&command.SetCellInputCommand{SheetID: existing.ID, Ref: ref, Raw: literalRaw(colName)},
					&command.SetCellStyleIDCommand{SheetID: existing.ID, Ref: ref, StyleID: hdrStyle},
				)
			}
			for r, row := range res.Rows {
				for c, v := range row {
					if v.IsEmpty() {
						continue
					}
					cmds = append(cmds, &command.SetCellInputCommand{
						SheetID: existing.ID,
						Ref:     coord.CellRef{Row: int32(r + 1), Col: int32(c)},
						Raw:     valueRaw(v),
					})
				}
			}
			if len(cmds) == 0 {
				return nil, existing.ID, nil
			}
			return &command.BatchCommand{
				Name:     "Run Power Query",
				Commands: cmds,
			}, existing.ID, nil
		}
	}

	if err := a.checkWorkbookStructureLocked(); err != nil {
		return nil, "", err
	}
	baseName := target
	if baseName == "" {
		name := strings.TrimSpace(q.Name)
		if name == "" {
			name = q.ID
		}
		baseName = "Query_" + name
	}
	clean := sanitizeCSVSheetName(baseName)
	if clean == "" {
		clean = "Query"
	}
	sheetName := a.uniqueSheetNameWithReservedLocked(clean, reserved)

	return &command.CreateSheetCommand{
		LabelText:      "Run Power Query",
		SheetName:      sheetName,
		RecalcOnChange: true,
		Populate: func(sh *workbook.Sheet) error {
			hdrStyle := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}})
			for c, colName := range res.Columns {
				ref := coord.CellRef{Row: 0, Col: int32(c)}
				sh.Grid.SetValue(ref, value.String(colName))
				setCellStyle(sh, ref, hdrStyle)
			}
			for r, row := range res.Rows {
				for c, v := range row {
					if v.IsEmpty() {
						continue
					}
					sh.Grid.SetValue(coord.CellRef{Row: int32(r + 1), Col: int32(c)}, v)
				}
			}
			autoFitImportedColumns(a.wb, sh, 0, 0, len(res.Rows)+1, len(res.Columns))
			return nil
		},
	}, "", nil
}

func (a *App) uniqueSheetNameWithReservedLocked(base string, reserved map[string]bool) string {
	candidate := a.uniqueSheetNameLocked(base)
	if reserved == nil {
		return candidate
	}
	key := strings.ToLower(candidate)
	if !reserved[key] {
		reserved[key] = true
		return candidate
	}
	for n := 2; ; n++ {
		suffix := fmt.Sprintf(" %d", n)
		prefix := truncRunes(base, workbook.MaxSheetNameLen-len([]rune(suffix)))
		c := prefix + suffix
		ck := strings.ToLower(c)
		if _, err := a.wb.SheetByName(c); err != nil && !reserved[ck] {
			reserved[ck] = true
			return c
		}
	}
}
