package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/io/csvio"
	"opengrid/internal/core/io/xlsxio"
	"opengrid/internal/core/workbook"
)

// NewWorkbook resets the session to a fresh blank workbook.
func (a *App) NewWorkbook() dto.MutationResponse {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.wb = workbook.New()
	a.engine = dag.NewEngine(nil)
	a.wb.Recalc = a.engine
	a.history.Reset()
	return a.mutationRespLocked(a.wb.ActiveSheetID, true)
}

// OpenFile loads an .xlsx, .csv, or .tsv file from path and recalculates formulas.
func (a *App) OpenFile(path string) (dto.MutationResponse, error) {
	fileName := filepath.Base(path)
	a.emitProgress(true, "Открытие файла: "+fileName, "Подготовка...", 5)
	defer a.emitProgress(false, "", "", 100)

	ext := strings.ToLower(filepath.Ext(path))

	var (
		loaded *workbook.Workbook
		err    error
	)
	switch ext {
	case ".xlsx":
		loaded, err = xlsxio.ReadFileWithProgress(path, "", func(stage string, pct int) {
			a.emitProgress(true, "Открытие файла: "+fileName, stage, pct)
		})
	case ".csv", ".tsv":
		a.emitProgress(true, "Открытие файла: "+fileName, "Чтение и автоопределение кодировки...", 30)
		f, openErr := os.Open(path)
		if openErr != nil {
			return dto.MutationResponse{}, fmt.Errorf("app: open %q: %w", path, openErr)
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
	default:
		return dto.MutationResponse{}, fmt.Errorf("app: unsupported file extension %q", ext)
	}
	if err != nil {
		return dto.MutationResponse{}, err
	}

	a.emitProgress(true, "Открытие файла: "+fileName, "Построение графа и пересчёт формул...", 86)
	eng := dag.NewEngine(nil)
	loaded.Recalc = eng
	eng.RecalcAll(loaded)

	a.emitProgress(true, "Открытие файла: "+fileName, "Отрисовка таблицы...", 96)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.wb = loaded
	a.engine = eng
	a.history.Reset()
	return a.mutationRespLocked(a.wb.ActiveSheetID, true), nil
}

// SaveFile writes the current workbook atomically to path (or its existing FilePath when path is empty).
func (a *App) SaveFile(path string) (dto.MutationResponse, error) {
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
			Title:   "Сохранение файла: " + filepath.Base(target),
			Detail:  "Запись данных на диск...",
			Percent: 45,
		})
		defer wailsruntime.EventsEmit(a.ctx, "opengrid:progress", ProgressEvent{Active: false, Percent: 100})
	}

	ext := strings.ToLower(filepath.Ext(target))
	switch ext {
	case ".csv", ".tsv":
		f, err := os.Create(target)
		if err != nil {
			return dto.MutationResponse{}, fmt.Errorf("app: create %q: %w", target, err)
		}
		delim := ','
		if ext == ".tsv" {
			delim = '\t'
		}
		writeErr := csvio.Write(f, a.wb.ActiveSheet(), delim)
		closeErr := f.Close()
		if writeErr != nil {
			return dto.MutationResponse{}, writeErr
		}
		if closeErr != nil {
			return dto.MutationResponse{}, closeErr
		}
	default:
		if ext != ".xlsx" {
			target += ".xlsx"
		}
		if err := xlsxio.WriteFileAtomic(target, a.wb); err != nil {
			return dto.MutationResponse{}, err
		}
	}

	a.wb.FilePath = target
	a.history.MarkSaved()
	_ = a.autosave.ClearSnapshot(target)
	return a.mutationRespLocked(a.wb.ActiveSheetID, false), nil
}

// OpenFileDialog opens a native Ubuntu GTK file picker and loads the selected spreadsheet.
func (a *App) OpenFileDialog() (dto.MutationResponse, error) {
	if a.ctx == nil {
		return dto.MutationResponse{}, fmt.Errorf("app: desktop runtime not initialized")
	}
	selected, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "Open Spreadsheet",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "Spreadsheets (*.xlsx, *.csv, *.tsv)", Pattern: "*.xlsx;*.csv;*.tsv"},
			{DisplayName: "Excel Workbook (*.xlsx)", Pattern: "*.xlsx"},
			{DisplayName: "CSV / TSV (*.csv, *.tsv)", Pattern: "*.csv;*.tsv"},
		},
	})
	if err != nil || selected == "" {
		return a.GetWorkbookMetaAsMutation(), err
	}
	return a.OpenFile(selected)
}

// SaveFileDialog opens a native Ubuntu GTK save dialog and writes the workbook atomically.
func (a *App) SaveFileDialog() (dto.MutationResponse, error) {
	if a.ctx == nil {
		return dto.MutationResponse{}, fmt.Errorf("app: desktop runtime not initialized")
	}
	a.mu.RLock()
	defaultName := "Untitled.xlsx"
	if a.wb.FilePath != "" {
		defaultName = filepath.Base(a.wb.FilePath)
	}
	a.mu.RUnlock()

	selected, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:           "Save Spreadsheet",
		DefaultFilename: defaultName,
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "Excel Workbook (*.xlsx)", Pattern: "*.xlsx"},
			{DisplayName: "CSV (*.csv)", Pattern: "*.csv"},
			{DisplayName: "TSV (*.tsv)", Pattern: "*.tsv"},
		},
	})
	if err != nil || selected == "" {
		return a.GetWorkbookMetaAsMutation(), err
	}
	return a.SaveFile(selected)
}

// GetWorkbookMetaAsMutation returns current metadata wrapped as a no-op MutationResponse.
func (a *App) GetWorkbookMetaAsMutation() dto.MutationResponse {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.mutationRespLocked(a.wb.ActiveSheetID, false)
}
