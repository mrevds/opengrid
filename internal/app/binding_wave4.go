package app

import (
	"fmt"
	"slices"
	"strings"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/io/xlsxio"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func (a *App) applyPivotPctFormatLocked(sh *workbook.Sheet, res analysis.PivotResult) {
	pctStyle := style.Style{NumFmt: "0.0%"}
	sid := a.wb.Styles.Intern(pctStyle)
	for r, row := range res.Rows {
		for c, v := range row {
			if v.Kind == value.KindNumber {
				ref := coord.CellRef{Row: int32(r) + 1, Col: int32(c)}
				rec := sh.Grid.GetRecord(ref)
				rec.StyleID = sid
				sh.Grid.SetRecord(ref, rec)
			}
		}
	}
}

// CreateTable creates a Structured Table (e.g. Table1) on (r1,c1)-(r2,c2) with banded rows and optional Total Row.
func (a *App) CreateTable(sheetID, name string, r1, c1, r2, c2 int32, hasTotalRow bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}.Normalize()
	cs, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Create Table",
		Recalc:  true,
		Apply: func(sh *workbook.Sheet) error {
			_, err := a.createTableLocked(sh, name, rg, hasTotalRow)
			return err
		},
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// createTableLocked registers a structured table over rg (header in the first row) and returns its name.
func (a *App) createTableLocked(sh *workbook.Sheet, name string, rg coord.RangeRef, hasTotalRow bool) (string, error) {
	if rg.End.Row <= rg.Start.Row {
		return "", fmt.Errorf("select at least 2 rows (header and data) to create a table")
	}
	clean := strings.TrimSpace(name)
	if clean == "" {
		// Excel table names are unique across the workbook; never reuse a name that another table holds.
		for i := 1; ; i++ {
			clean = fmt.Sprintf("Table%d", i)
			if !a.tableNameTakenLocked(clean) {
				break
			}
		}
	}
	for _, other := range a.wb.Sheets {
		if other == sh {
			continue
		}
		for _, t := range other.Tables {
			if strings.EqualFold(t.Name, clean) {
				return "", fmt.Errorf("name %q is already used by a table on sheet %q — table names must be unique across the workbook", clean, other.Name)
			}
		}
	}
	// Replace if same name exists.
	kept := sh.Tables[:0]
	for _, t := range sh.Tables {
		if !strings.EqualFold(t.Name, clean) {
			kept = append(kept, t)
		}
	}
	kept = append(kept, workbook.TableSpec{
		Name:           clean,
		Range:          rg,
		HasHeaderRow:   true,
		HasTotalRow:    hasTotalRow,
		ShowRowStripes: true,
		AccentColor:    "#2563EB",
	})
	sh.Tables = kept
	// Automatically enable AutoFilter on the table range when none is active.
	if sh.AutoFilterRange == nil {
		rgCopy := rg
		sh.AutoFilterRange = &rgCopy
	}
	sh.Touch()
	a.engine.RecalcAll(a.wb)
	return clean, nil
}

func (a *App) tableNameTakenLocked(name string) bool {
	for _, other := range a.wb.Sheets {
		for _, t := range other.Tables {
			if strings.EqualFold(t.Name, name) {
				return true
			}
		}
	}
	return false
}

// DeleteTable removes a Structured Table definition by name (keeping cell values intact).
func (a *App) DeleteTable(sheetID, name string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	cs, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Delete Table",
		Recalc:  true,
		Apply: func(sh *workbook.Sheet) error {
			kept := make([]workbook.TableSpec, 0, len(sh.Tables))
			for _, t := range sh.Tables {
				if !strings.EqualFold(t.Name, strings.TrimSpace(name)) {
					kept = append(kept, t)
				}
			}
			sh.Tables = kept
			return nil
		},
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// AddColGroup creates a collapsible column outline group (+/- in column header margin).
func (a *App) AddColGroup(sheetID string, c1, c2 int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	id := fmt.Sprintf("cg-%d-%d", c1, c2)
	for _, g := range sh.ColGroups {
		if g.ID == id {
			return a.mutationRespLocked(sheetID, false), nil
		}
	}
	sh.ColGroups = append(sh.ColGroups, workbook.OutlineGroup{
		ID:    id,
		Start: c1,
		End:   c2,
	})
	sh.Touch()
	return a.mutationRespLocked(sheetID, true), nil
}

// ToggleColGroup collapses or expands a column outline group.
func (a *App) ToggleColGroup(sheetID, groupID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	for i := range sh.ColGroups {
		if sh.ColGroups[i].ID == groupID {
			sh.ColGroups[i].Collapsed = !sh.ColGroups[i].Collapsed
			hide := sh.ColGroups[i].Collapsed
			for c := sh.ColGroups[i].Start; c <= sh.ColGroups[i].End; c++ {
				props := sh.ColMeta[c]
				props.Hidden = hide
				if props == (workbook.ColProps{}) {
					delete(sh.ColMeta, c)
				} else {
					sh.ColMeta[c] = props
				}
			}
			sh.SyncObjectPositions()
			sh.Touch()
			return a.mutationRespLocked(sheetID, true), nil
		}
	}
	return a.mutationRespLocked(sheetID, false), nil
}

// SetHyperlink sets or clears an external URL hyperlink on cell (row, col) (Ctrl+K).
func (a *App) SetHyperlink(sheetID string, row, col int32, url string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetActionLocked(sheetID, "insertHyperlinks"); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	ref := coord.CellRef{Row: row, Col: col}
	clean := strings.TrimSpace(url)
	if clean == "" {
		delete(sh.Hyperlinks, ref)
	} else {
		sh.Hyperlinks[ref] = clean
		if sh.ValueAt(ref).IsEmpty() {
			sh.Grid.SetValue(ref, value.String(clean))
		}
	}
	sh.Touch()
	return a.mutationRespLocked(sheetID, true), nil
}

// AddImage embeds a PNG/JPG/GIF image overlay onto sheetID (also persisted in .xlsx, undoable).
func (a *App) AddImage(sheetID string, anchorRow, anchorCol int32, dataURL, ext string, x, y, w, h float64) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if w < 40 {
		w = 240
	}
	if h < 40 {
		h = 160
	}
	a.nextID++
	spec := workbook.ImageSpec{
		ID:      fmt.Sprintf("img-%d", a.nextID),
		Anchor:  coord.CellRef{Row: max(0, anchorRow), Col: max(0, anchorCol)},
		X:       x,
		Y:       y,
		Width:   w,
		Height:  h,
		DataURL: dataURL,
		Ext:     ext,
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Insert Picture",
		Apply: func(sh *workbook.Sheet) error {
			sh.SetImageAnchor(&spec)
			sh.Images = append(sh.Images, spec)
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// UpdateImageGeometry persists position and dimensions after dragging or resizing an embedded image.
func (a *App) UpdateImageGeometry(sheetID, imageID string, x, y, w, h float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return
	}
	for i := range sh.Images {
		if sh.Images[i].ID == imageID {
			sh.Images[i].X = max(0, x)
			sh.Images[i].Y = max(0, y)
			sh.Images[i].Width = max(48, w)
			sh.Images[i].Height = max(48, h)
			sh.SetImageAnchor(&sh.Images[i])
			sh.Touch()
			return
		}
	}
}

// DeleteImage removes an embedded image overlay by ID (undoable).
func (a *App) DeleteImage(sheetID, imageID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Delete Picture",
		Apply: func(sh *workbook.Sheet) error {
			sh.Images = slices.DeleteFunc(sh.Images, func(img workbook.ImageSpec) bool { return img.ID == imageID })
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// SetIterativeCalc enables or disables Excel-compatible iterative calculation for circular financial models.
func (a *App) SetIterativeCalc(enabled bool, maxIter int, maxChange float64) dto.MutationResponse {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.engine.Iterative = enabled
	if maxIter > 0 {
		a.engine.MaxIter = maxIter
	}
	if maxChange > 0 {
		a.engine.MaxChange = maxChange
	}
	a.engine.RecalcAll(a.wb)
	return a.mutationRespLocked(a.wb.ActiveSheetID, true)
}

// UnpivotToNewSheet runs ETL Unpivot on (r1,c1)-(r2,c2) and writes the normalized table to a new sheet.
func (a *App) UnpivotToNewSheet(sheetID string, r1, c1, r2, c2, idCols int32) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}
	rows, err := analysis.UnpivotRange(a.wb, sheetID, rg, idCols)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	dst, err := a.wb.AddSheet(fmt.Sprintf("Unpivot_%d", len(a.wb.Sheets)+1))
	if err != nil {
		dst, err = a.wb.AddSheet("")
		if err != nil {
			return dto.MutationResponse{}, err
		}
	}
	for r, row := range rows {
		for c, v := range row {
			dst.Grid.SetValue(coord.CellRef{Row: int32(r), Col: int32(c)}, v)
		}
	}
	dst.Touch()
	a.wb.ActiveSheetID = dst.ID
	return a.mutationRespLocked(dst.ID, true), nil
}

// JoinSheetsToNew executes an INNER or LEFT JOIN between two sheets and writes the output to a new sheet.
func (a *App) JoinSheetsToNew(leftSheetID, rightSheetID, leftKey, rightKey, joinType string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	res, err := analysis.JoinSheets(a.wb, leftSheetID, rightSheetID, leftKey, rightKey, joinType)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	dst, err := a.wb.AddSheet(fmt.Sprintf("Join_%d", len(a.wb.Sheets)+1))
	if err != nil {
		dst, err = a.wb.AddSheet("")
		if err != nil {
			return dto.MutationResponse{}, err
		}
	}
	for c, colName := range res.Columns {
		dst.Grid.SetValue(coord.CellRef{Row: 0, Col: int32(c)}, value.String(colName))
	}
	for r, row := range res.Rows {
		for c, v := range row {
			dst.Grid.SetValue(coord.CellRef{Row: int32(r) + 1, Col: int32(c)}, v)
		}
	}
	dst.Touch()
	a.wb.ActiveSheetID = dst.ID
	return a.mutationRespLocked(dst.ID, true), nil
}

// DiffWithSheet compares two sheets cell-by-cell and returns up to 500 differences for the Diff drawer.
func (a *App) DiffWithSheet(sheetA, sheetB string) ([]dto.CellDiffDTO, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	shA, err := a.wb.SheetByID(sheetA)
	if err != nil {
		return nil, err
	}
	shB, err := a.wb.SheetByID(sheetB)
	if err != nil {
		return nil, err
	}
	diffs := analysis.DiffSheets(shA, shB)
	limit := min(len(diffs), 500)
	out := make([]dto.CellDiffDTO, limit)
	for i := 0; i < limit; i++ {
		d := diffs[i]
		out[i] = dto.CellDiffDTO{
			Addr:     d.Addr,
			Row:      d.Ref.Row,
			Col:      d.Ref.Col,
			LeftVal:  d.OldValue,
			RightVal: d.NewValue,
		}
	}
	return out, nil
}

// SaveEncryptedDialog opens a native Save File dialog and writes a password-encrypted .xlsx workbook.
func (a *App) SaveEncryptedDialog(password string) (dto.MutationResponse, error) {
	if strings.TrimSpace(password) == "" {
		return dto.MutationResponse{}, fmt.Errorf("app: password must not be empty")
	}
	if a.ctx == nil {
		return dto.MutationResponse{}, fmt.Errorf("app: runtime context not ready")
	}
	path, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		DefaultDirectory: a.dialogDir(),
		Title:            "Save Encrypted Workbook",
		DefaultFilename:  "protected.xlsx",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "Workbook (*.xlsx)", Pattern: "*.xlsx"},
		},
	})
	if err != nil || path == "" {
		return a.GetWorkbookMetaAsMutation(), err
	}
	if !strings.HasSuffix(strings.ToLower(path), ".xlsx") {
		path += ".xlsx"
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.wb.Author = a.settings.UserName
	if err := xlsxio.WriteFileAtomicWithPassword(path, a.wb, password); err != nil {
		return dto.MutationResponse{}, err
	}
	a.wb.FilePath = path
	a.touchRecentLocked(path)
	a.history.MarkSaved()
	return a.mutationRespLocked(a.wb.ActiveSheetID, false), nil
}

// OpenEncryptedDialog opens a native Open File dialog and decrypts a password-protected .xlsx file.
func (a *App) OpenEncryptedDialog(password string) (dto.MutationResponse, error) {
	if a.ctx == nil {
		return dto.MutationResponse{}, fmt.Errorf("app: runtime context not ready")
	}
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		DefaultDirectory: a.dialogDir(),
		Title:            "Open Encrypted Workbook",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "Workbook (*.xlsx)", Pattern: "*.xlsx"},
		},
	})
	if err != nil || path == "" {
		return a.GetWorkbookMetaAsMutation(), err
	}
	a.emitProgress(true, "Opening encrypted workbook...", "Decrypting and reading sheets...", 20)
	defer a.emitProgress(false, "", "", 100)
	loaded, err := xlsxio.ReadFileWithProgress(path, password, func(stage string, pct int) {
		a.emitProgress(true, "Opening encrypted workbook...", stage, pct)
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	a.emitProgress(true, "Opening encrypted workbook...", "Recalculating formulas...", 88)
	eng := dag.NewEngine(nil)
	loaded.Recalc = eng
	eng.RecalcAll(loaded)

	a.mu.Lock()
	defer a.mu.Unlock()
	a.wb = loaded
	a.engine = eng
	a.history.Reset()
	a.onWorkbookLoadedLocked()
	return a.mutationRespLocked(a.wb.ActiveSheetID, true), nil
}
