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
	"opengrid/internal/core/io/odsio"
	"opengrid/internal/core/io/xlsio"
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
	a.applyNewWorkbookSettingsLocked()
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
	case ".xlsx", ".xlsm":
		loaded, err = xlsxio.ReadFileWithProgress(path, "", func(stage string, pct int) {
			a.emitProgress(true, "Открытие файла: "+fileName, stage, pct)
		})
		if err == nil && ext == ".xlsm" {
			loaded.IsMacroEnabled = true
		}
	case ".xls":
		a.emitProgress(true, "Открытие файла: "+fileName, "Чтение устаревшего формата Excel 97–2003 (.xls)...", 35)
		loaded, err = xlsio.ReadFile(path)
	case ".ods":
		a.emitProgress(true, "Открытие файла: "+fileName, "Чтение OpenDocument (.ods)...", 35)
		loaded, err = odsio.ReadFile(path)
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
	case ".mxl":
		return dto.MutationResponse{}, mxlError()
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
	a.onWorkbookLoadedLocked()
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
	return a.mutationRespLocked(a.wb.ActiveSheetID, false), nil
}

// OpenFileDialog opens a native OS file picker and loads the selected spreadsheet.
func (a *App) OpenFileDialog() (dto.MutationResponse, error) {
	if a.ctx == nil {
		return dto.MutationResponse{}, fmt.Errorf("app: desktop runtime not initialized")
	}
	selected, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		DefaultDirectory: a.dialogDir(),
		Title:            "Открыть таблицу",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "Таблицы (*.xlsx, *.xlsm, *.xls, *.ods, *.csv, *.tsv)", Pattern: "*.xlsx;*.xlsm;*.xls;*.ods;*.csv;*.tsv"},
			{DisplayName: "Книга Excel (*.xlsx, *.xlsm, *.xls)", Pattern: "*.xlsx;*.xlsm;*.xls"},
			{DisplayName: "OpenDocument (*.ods)", Pattern: "*.ods"},
			{DisplayName: "CSV / TSV (*.csv, *.tsv)", Pattern: "*.csv;*.tsv"},
		},
	})
	if err != nil || selected == "" {
		return a.GetWorkbookMetaAsMutation(), err
	}
	return a.OpenFile(selected)
}

// SaveFileDialog opens a native OS save dialog and writes the workbook atomically.
func (a *App) SaveFileDialog() (dto.MutationResponse, error) {
	if a.ctx == nil {
		return dto.MutationResponse{}, fmt.Errorf("app: desktop runtime not initialized")
	}
	a.mu.RLock()
	defaultName := "Untitled.xlsx"
	if a.wb.FilePath != "" {
		defaultName = filepath.Base(a.wb.FilePath)
	}
	sheetCount := len(a.wb.Sheets)
	activeName := a.wb.ActiveSheet().Name
	a.mu.RUnlock()

	selected, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		DefaultDirectory: a.dialogDir(),
		Title:            "Сохранить таблицу",
		DefaultFilename:  defaultName,
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "Книга Excel (*.xlsx)", Pattern: "*.xlsx"},
			{DisplayName: "Книга Excel с макросами (*.xlsm)", Pattern: "*.xlsm"},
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
			Title: "Экспорт только активного листа",
			Message: fmt.Sprintf(
				"Формат %s поддерживает только один лист. Будет экспортирован только активный лист «%s» (остальные %d лист(ов) останутся в текущей книге). Продолжить?",
				strings.ToUpper(strings.TrimPrefix(ext, ".")),
				activeName,
				sheetCount-1,
			),
			Buttons:       []string{"Экспортировать лист", "Отмена"},
			DefaultButton: "Экспортировать лист",
			CancelButton:  "Отмена",
		})
		if dlgErr == nil && choice != "Экспортировать лист" && choice != "Yes" && choice != "Да" {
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
