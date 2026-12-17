package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/io/csvio"
	"opengrid/internal/core/io/odsio"
	"opengrid/internal/core/io/xlsio"
	"opengrid/internal/core/io/xlsxio"
	"opengrid/internal/core/workbook"
)

// NewWorkbook resets the session to a fresh blank workbook.
func (a *App) NewWorkbook() dto.MutationResponse {
	defer a.recoverVoidBinding("NewWorkbook")
	a.mu.Lock()
	defer a.mu.Unlock()

	a.wb = workbook.New()
	a.engine = dag.NewEngine(nil)
	a.wb.Recalc = a.engine
	a.applyNewWorkbookSettingsLocked()
	a.history.Reset()
	a.syncActiveTabLocked()
	return a.mutationRespLocked(a.wb.ActiveSheetID, true)
}

// loadWorkbookFromPath reads a spreadsheet file from disk and builds its recalculation engine.
func (a *App) loadWorkbookFromPath(path string) (*workbook.Workbook, *dag.Engine, error) {
	fileName := filepath.Base(path)
	a.emitProgress(true, "Opening file: "+fileName, "Preparing...", 5)
	defer a.emitProgress(false, "", "", 100)

	ext := strings.ToLower(filepath.Ext(path))

	var (
		loaded *workbook.Workbook
		err    error
	)
	switch ext {
	case ".xlsx", ".xlsm":
		loaded, err = xlsxio.ReadFileWithProgress(path, "", func(stage string, pct int) {
			a.emitProgress(true, "Opening file: "+fileName, stage, pct)
		})
		if err == nil && ext == ".xlsm" {
			loaded.IsMacroEnabled = true
		}
	case ".xls":
		a.emitProgress(true, "Opening file: "+fileName, "Reading legacy .xls format...", 35)
		loaded, err = xlsio.ReadFile(path)
	case ".ods":
		a.emitProgress(true, "Opening file: "+fileName, "Reading OpenDocument (.ods)...", 35)
		loaded, err = odsio.ReadFile(path)
	case ".csv", ".tsv":
		a.emitProgress(true, "Opening file: "+fileName, "Reading and auto-detecting encoding...", 30)
		f, openErr := os.Open(path)
		if openErr != nil {
			return nil, nil, fmt.Errorf("app: open %q: %w", path, openErr)
		}
		defer func() { _ = f.Close() }()
		var delim rune
		if ext == ".tsv" {
			delim = '\t'
		}
		base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		loaded, err = csvio.Read(f, csvio.ReadOptions{Delimiter: delim, SheetName: base})
		if err == nil {
			loaded.FilePath = path
		}
	case ".mxl":
		return nil, nil, mxlError()
	default:
		return nil, nil, fmt.Errorf("app: unsupported file extension %q", ext)
	}
	if err != nil {
		return nil, nil, err
	}

	a.emitProgress(true, "Opening file: "+fileName, "Building dependency graph and recalculating...", 86)
	eng := dag.NewEngine(nil)
	loaded.Recalc = eng
	if markPythonUntrusted(loaded) {
		// Never run a file's own Python while it is being opened; the user approves it afterwards.
		funcs.SetAllowLocalPython(false)
	}
	eng.RecalcOnOpen(loaded)
	a.emitProgress(true, "Opening file: "+fileName, "Rendering sheet...", 96)
	return loaded, eng, nil
}

// OpenFile loads an .xlsx, .csv, or .tsv file from path and recalculates formulas.
func (a *App) OpenFile(path string) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("OpenFile", &err)
	loaded, eng, err := a.loadWorkbookFromPath(path)
	if err != nil {
		return dto.MutationResponse{}, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	a.wb = loaded
	a.engine = eng
	a.history.Reset()
	a.syncActiveTabLocked()
	a.onWorkbookLoadedLocked()
	return a.mutationRespLocked(a.wb.ActiveSheetID, true), nil
}

// SaveFile writes the current workbook atomically to path (or its existing FilePath when path is empty).
func (a *App) SaveFile(path string) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("SaveFile", &err)
	a.mu.Lock()
	defer a.mu.Unlock()

	target := path
	if target == "" {
		target = a.wb.FilePath
	}
	if target == "" {
		return dto.MutationResponse{}, fmt.Errorf("app: no target file path specified")
	}

	if a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, "opengrid:progress", ProgressEvent{
			Active:  true,
			Title:   "Saving file: " + filepath.Base(target),
			Detail:  "Writing data to disk...",
			Percent: 45,
		})
		defer wailsruntime.EventsEmit(a.ctx, "opengrid:progress", ProgressEvent{Active: false, Percent: 100})
	}

	prevPath := a.wb.FilePath
	ext := strings.ToLower(filepath.Ext(target))
	isCSVExport := ext == ".csv" || ext == ".tsv"
	switch ext {
	case ".csv", ".tsv":
		delim := ','
		if ext == ".tsv" {
			delim = '\t'
		}
		if err := csvio.WriteFileAtomicFormatted(target, a.wb.Styles, a.wb.ActiveSheet(), delim, true); err != nil {
			return dto.MutationResponse{}, err
		}
	case ".ods":
		a.wb.Author = a.settings.UserName
		if err := odsio.WriteFileAtomic(target, a.wb); err != nil {
			return dto.MutationResponse{}, err
		}
	case ".xlsx", ".xlsm":
		a.wb.Author = a.settings.UserName
		if err := xlsxio.WriteFileAtomic(target, a.wb); err != nil {
			return dto.MutationResponse{}, err
		}
	default:
		if ext == ".xls" {
			target = strings.TrimSuffix(target, filepath.Ext(target)) + ".xlsx"
		} else {
			target += ".xlsx"
		}
		a.wb.Author = a.settings.UserName
		if err := xlsxio.WriteFileAtomic(target, a.wb); err != nil {
			return dto.MutationResponse{}, err
		}
	}

	// Exporting a single sheet to CSV/TSV from a multi-sheet workbook must NOT
	// overwrite FilePath or mark the workbook saved — otherwise the remaining
	// sheets would be silently lost on close or subsequent Save.
	if isCSVExport && len(a.wb.Sheets) > 1 {
		return a.mutationRespLocked(a.wb.ActiveSheetID, false), nil
	}

	a.wb.FilePath = target
	a.touchRecentLocked(target)
	if !isCSVExport {
		a.addVersionLocked(target)
	}
	a.history.MarkSaved()
	_ = a.autosave.ClearSnapshot(target)
	if prevPath != target {
		_ = a.autosave.ClearSnapshot(prevPath)
	}
	if prevPath == "" {
		_ = a.autosave.ClearSnapshot("untitled-" + a.activeTabID)
	}
	return a.mutationRespLocked(a.wb.ActiveSheetID, false), nil
}

// OpenFileDialog opens a native OS file picker and loads the selected spreadsheet.
func (a *App) OpenFileDialog() (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("OpenFileDialog", &err)
	return a.openDialogAndLoad(a.OpenFile)
}

func (a *App) openDialogAndLoad(load func(string) (dto.MutationResponse, error)) (dto.MutationResponse, error) {
	a.mu.RLock()
	ctx := a.ctx
	a.mu.RUnlock()
	if ctx == nil {
		return dto.MutationResponse{}, fmt.Errorf("app: desktop runtime not initialized")
	}
	selected, err := wailsruntime.OpenFileDialog(ctx, wailsruntime.OpenDialogOptions{
		DefaultDirectory: a.dialogDir(),
		Title:            "Open Spreadsheet",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "Spreadsheets (*.xlsx, *.xlsm, *.xls, *.ods, *.csv, *.tsv)", Pattern: "*.xlsx;*.xlsm;*.xls;*.ods;*.csv;*.tsv"},
			{DisplayName: "Workbook (*.xlsx, *.xlsm, *.xls)", Pattern: "*.xlsx;*.xlsm;*.xls"},
			{DisplayName: "OpenDocument (*.ods)", Pattern: "*.ods"},
			{DisplayName: "CSV / TSV (*.csv, *.tsv)", Pattern: "*.csv;*.tsv"},
		},
	})
	if err != nil || selected == "" {
		return a.GetWorkbookMetaAsMutation(), err
	}
	return load(selected)
}

// SaveFileDialog opens a native OS save dialog and writes the workbook atomically.
func (a *App) SaveFileDialog() (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("SaveFileDialog", &err)
	if a.ctx == nil {
		return dto.MutationResponse{}, fmt.Errorf("app: desktop runtime not initialized")
	}
	defaultName, sheetCount, activeName := func() (string, int, string) {
		a.mu.RLock()
		defer a.mu.RUnlock()
		name := "Untitled.xlsx"
		if a.wb.FilePath != "" {
			name = filepath.Base(a.wb.FilePath)
		}
		var actName string
		if sh := a.wb.ActiveSheet(); sh != nil {
			actName = sh.Name
		}
		return name, len(a.wb.Sheets), actName
	}()

	selected, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		DefaultDirectory: a.dialogDir(),
		Title:            "Save Spreadsheet",
		DefaultFilename:  defaultName,
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "Workbook (*.xlsx)", Pattern: "*.xlsx"},
			{DisplayName: "Macro-Enabled Workbook (*.xlsm)", Pattern: "*.xlsm"},
			{DisplayName: "OpenDocument (*.ods)", Pattern: "*.ods"},
			{DisplayName: "CSV UTF-8 (*.csv)", Pattern: "*.csv"},
			{DisplayName: "TSV UTF-8 (*.tsv)", Pattern: "*.tsv"},
		},
	})
	if err != nil || selected == "" {
		return a.GetWorkbookMetaAsMutation(), err
	}

	ext := strings.ToLower(filepath.Ext(selected))
	if (ext == ".csv" || ext == ".tsv") && sheetCount > 1 {
		choice, dlgErr := wailsruntime.MessageDialog(a.ctx, wailsruntime.MessageDialogOptions{
			Type:  wailsruntime.QuestionDialog,
			Title: "Export Active Sheet Only",
			Message: fmt.Sprintf(
				"Format %s supports only one sheet. Only active sheet %q will be exported (%d other sheet(s) remain in the current workbook). Continue?",
				strings.ToUpper(strings.TrimPrefix(ext, ".")),
				activeName,
				sheetCount-1,
			),
			Buttons:       []string{"Export Sheet", "Cancel"},
			DefaultButton: "Export Sheet",
			CancelButton:  "Cancel",
		})
		if dlgErr == nil && choice != "Export Sheet" && choice != "Yes" {
			return a.GetWorkbookMetaAsMutation(), nil
		}
	}
	return a.SaveFile(selected)
}

// GetWorkbookMetaAsMutation returns current metadata wrapped as a no-op MutationResponse.
func (a *App) GetWorkbookMetaAsMutation() dto.MutationResponse {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.mutationRespNoRecalcLocked(a.wb.ActiveSheetID, false)
}
