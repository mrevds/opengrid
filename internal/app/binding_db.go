package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/io/dbio"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

const dbQueryTimeout = 30 * time.Second

// sessionDBPasswords holds volatile, session-only database passwords keyed by *App -> connection ID.
// Passwords are never persisted to workbook state, undo history, settings, or .xlsx files.
var (
	sessionDBPasswordsMu sync.Mutex
	sessionDBPasswords   = make(map[*App]map[string]string)
)

func (a *App) setDBPassword(id, password string) {
	if id == "" || password == "" {
		return
	}
	sessionDBPasswordsMu.Lock()
	defer sessionDBPasswordsMu.Unlock()
	m := sessionDBPasswords[a]
	if m == nil {
		m = make(map[string]string)
		sessionDBPasswords[a] = m
	}
	m[id] = password
}

func (a *App) getDBPassword(id string) string {
	if id == "" {
		return ""
	}
	sessionDBPasswordsMu.Lock()
	defer sessionDBPasswordsMu.Unlock()
	return sessionDBPasswords[a][id]
}

func (a *App) deleteDBPassword(id string) {
	if id == "" {
		return
	}
	sessionDBPasswordsMu.Lock()
	defer sessionDBPasswordsMu.Unlock()
	if m := sessionDBPasswords[a]; m != nil {
		delete(m, id)
		if len(m) == 0 {
			delete(sessionDBPasswords, a)
		}
	}
}

func validDBDriver(driver string) bool {
	switch driver {
	case "sqlite", "postgres", "mysql", "clickhouse", "mssql":
		return true
	default:
		return false
	}
}

// ListDBConnections returns a copy of all saved external database connection specs (without passwords).
func (a *App) ListDBConnections() []workbook.DBConnectionSpec {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := workbook.CloneDBConnections(a.wb.DBConnections)
	if out == nil {
		return []workbook.DBConnectionSpec{}
	}
	return out
}

// SaveDBConnection creates or updates a passwordless DB connection spec in the workbook (undoable)
// and caches any non-empty password in volatile session memory only.
func (a *App) SaveDBConnection(spec workbook.DBConnectionSpec, password string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	spec.Name = strings.TrimSpace(spec.Name)
	if spec.Name == "" {
		return dto.MutationResponse{}, fmt.Errorf("database connection name is required")
	}
	spec.Driver = strings.ToLower(strings.TrimSpace(spec.Driver))
	if !validDBDriver(spec.Driver) {
		return dto.MutationResponse{}, fmt.Errorf("unsupported database driver %q", spec.Driver)
	}

	spec.ID = strings.TrimSpace(spec.ID)
	if spec.ID == "" {
		for {
			a.nextID++
			candidate := fmt.Sprintf("db-%d", a.nextID)
			if !slices.ContainsFunc(a.wb.DBConnections, func(existing workbook.DBConnectionSpec) bool { return existing.ID == candidate }) {
				spec.ID = candidate
				break
			}
		}
	}

	next := workbook.CloneDBConnections(a.wb.DBConnections)
	desc := "Save Database Connection"
	idx := slices.IndexFunc(next, func(existing workbook.DBConnectionSpec) bool { return existing.ID == spec.ID })
	if idx >= 0 {
		next[idx] = spec
		desc = "Update Database Connection"
	} else {
		next = append(next, spec)
	}

	cs, err := a.history.Execute(a.wb, &command.ReplaceDBConnectionsCommand{
		Desc: desc,
		Next: next,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if password != "" {
		a.setDBPassword(spec.ID, password)
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// DeleteDBConnection removes a saved database connection spec by ID (undoable)
// and deletes any cached session password.
func (a *App) DeleteDBConnection(id string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := slices.IndexFunc(a.wb.DBConnections, func(c workbook.DBConnectionSpec) bool { return c.ID == id })
	if idx < 0 {
		return dto.MutationResponse{}, fmt.Errorf("database connection %q not found", id)
	}
	next := workbook.CloneDBConnections(a.wb.DBConnections)
	next = slices.Delete(next, idx, idx+1)

	cs, err := a.history.Execute(a.wb, &command.ReplaceDBConnectionsCommand{
		Desc: "Delete Database Connection",
		Next: next,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	a.deleteDBPassword(id)
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// TestDBConnection tests connectivity for spec, falling back to the cached session password when omitted.
func (a *App) TestDBConnection(spec workbook.DBConnectionSpec, password string) error {
	if password == "" && strings.TrimSpace(spec.ID) != "" {
		password = a.getDBPassword(strings.TrimSpace(spec.ID))
	}
	ctx, cancel := context.WithTimeout(context.Background(), dbQueryTimeout)
	defer cancel()
	return dbio.TestConnection(ctx, spec, password)
}

// RunDBConnection executes the saved SQL query for connection id and materializes the result
// onto TargetSheet (if present) or a new sheet named "DB_<Name>" (undoable).
func (a *App) RunDBConnection(id string, password string) (dto.MutationResponse, error) {
	a.mu.RLock()
	idx := slices.IndexFunc(a.wb.DBConnections, func(c workbook.DBConnectionSpec) bool { return c.ID == id })
	if idx < 0 {
		a.mu.RUnlock()
		return dto.MutationResponse{}, fmt.Errorf("database connection %q not found", id)
	}
	spec := a.wb.DBConnections[idx]
	a.mu.RUnlock()

	pw := password
	if pw == "" {
		pw = a.getDBPassword(id)
	}

	ctx, cancel := context.WithTimeout(context.Background(), dbQueryTimeout)
	defer cancel()
	headers, rows, err := dbio.QueryDatabase(ctx, spec, pw, spec.SavedQuery, 0)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if password != "" {
		a.setDBPassword(id, password)
	}
	if len(rows)+1 > int(coord.MaxRows) || len(headers) > int(coord.MaxCols) {
		return dto.MutationResponse{}, fmt.Errorf("database query result does not fit on the sheet")
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	cmd, targetID, err := a.buildRunDBConnectionCommandLocked(spec, headers, rows)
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

func (a *App) buildRunDBConnectionCommandLocked(spec workbook.DBConnectionSpec, headers []string, rows [][]value.Value) (command.Command, string, error) {
	target := strings.TrimSpace(spec.TargetSheet)
	if target != "" {
		if existing, err := a.wb.SheetByName(target); err == nil {
			if err := a.checkSheetEditableLocked(existing.ID); err != nil {
				return nil, "", err
			}
			cmds := make([]command.Command, 0, 1+len(headers)*(len(rows)+2))
			if ub, ok := existing.Grid.UsedBounds(); ok {
				cmds = append(cmds, &command.ClearRangeCommand{
					SheetID:     existing.ID,
					Range:       ub,
					ClearStyles: true,
				})
			}
			hdrStyle := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}})
			for c, colName := range headers {
				ref := coord.CellRef{Row: 0, Col: int32(c)}
				cmds = append(cmds,
					&command.SetCellInputCommand{SheetID: existing.ID, Ref: ref, Raw: literalRaw(colName)},
					&command.SetCellStyleIDCommand{SheetID: existing.ID, Ref: ref, StyleID: hdrStyle},
				)
			}
			for r, row := range rows {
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
				Name:     "Run Database Query",
				Commands: cmds,
			}, existing.ID, nil
		}
	}

	if err := a.checkWorkbookStructureLocked(); err != nil {
		return nil, "", err
	}
	baseName := target
	if baseName == "" {
		name := strings.TrimSpace(spec.Name)
		if name == "" {
			name = spec.ID
		}
		baseName = "DB_" + name
	}
	clean := sanitizeCSVSheetName(baseName)
	if clean == "" {
		clean = "DB"
	}
	sheetName := a.uniqueSheetNameLocked(clean)

	return &command.CreateSheetCommand{
		LabelText:      "Run Database Query",
		SheetName:      sheetName,
		RecalcOnChange: true,
		Populate: func(sh *workbook.Sheet) error {
			hdrStyle := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}})
			for c, colName := range headers {
				ref := coord.CellRef{Row: 0, Col: int32(c)}
				sh.Grid.SetValue(ref, value.String(colName))
				setCellStyle(sh, ref, hdrStyle)
			}
			for r, row := range rows {
				for c, v := range row {
					if v.IsEmpty() {
						continue
					}
					sh.Grid.SetValue(coord.CellRef{Row: int32(r + 1), Col: int32(c)}, v)
				}
			}
			autoFitImportedColumns(a.wb, sh, 0, 0, len(rows)+1, len(headers))
			return nil
		},
	}, "", nil
}
