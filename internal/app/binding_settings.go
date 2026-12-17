package app

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/dto"
	"opengrid/internal/app/settings"
	"opengrid/internal/core/style"
)

// About information shown in File → About.
const (
	appName      = "OpenGrid"
	appDeveloper = "mrevds"
	appRepoURL   = "https://github.com/mrevds/opengrid"
)

// appVersion is set at build time (packaging scripts pass the git tag):
// -ldflags "-X opengrid/internal/app.appVersion=1.2.3". Plain go builds show "dev".
var appVersion = "dev"

// GetSettings returns the current user preferences.
func (a *App) GetSettings() settings.Settings {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.settings
}

// SaveSettings validates, stores and applies preferences; the returned value is what was saved.
// Calculation options apply to the open workbook at once; font and sheet count apply to new workbooks.
func (a *App) SaveSettings(s settings.Settings) (settings.Settings, error) {
	saved, err := a.settingsSt.Save(s)
	if err != nil {
		return a.GetSettings(), err
	}
	a.mu.Lock()
	a.settings = saved
	a.applyCalcSettingsLocked()
	a.mu.Unlock()
	if err := a.recent.Trim(saved.RecentLimit); err != nil {
		a.logger.Warn("recent: trim", "err", err)
	}
	return saved, nil
}

// ApplyExcelLikePreset applies the Excel-like UX preset on top of current preferences and saves it.
func (a *App) ApplyExcelLikePreset() (settings.Settings, error) {
	next := settings.ApplyExcelLikePreset(a.GetSettings())
	return a.SaveSettings(next)
}

// ImportSettingsJSON imports OpenGrid settings JSON or an Excel options/shortcuts profile (JSON or XML) and saves it.
func (a *App) ImportSettingsJSON(payload string) (settings.Settings, error) {
	next, err := settings.ImportSettingsOrExcelProfile([]byte(payload), a.GetSettings())
	if err != nil {
		return a.GetSettings(), err
	}
	return a.SaveSettings(next)
}

// ExportSettingsJSON returns the current user preferences encoded as indented JSON.
func (a *App) ExportSettingsJSON() (string, error) {
	raw, err := settings.ExportJSON(a.GetSettings())
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// GetAbout describes the application and its developer.
func (a *App) GetAbout() dto.AboutInfo {
	return dto.AboutInfo{Name: appName, Version: appVersion, Developer: appDeveloper, RepoURL: appRepoURL}
}

// OpenRepoPage opens the project page on GitHub in the default browser.
func (a *App) OpenRepoPage() error {
	return a.env.OpenURL(appRepoURL)
}

// applyCalcSettingsLocked sets calculation mode and iteration on the current engine;
// switching back to automatic recalculates the workbook like Excel does.
func (a *App) applyCalcSettingsLocked() {
	a.syncPythonGateLocked()
	wasManual := !a.engine.AutoRecalc
	a.engine.AutoRecalc = !a.settings.ManualCalc
	iterChanged := a.engine.Iterative != a.settings.Iterative ||
		a.engine.MaxIter != a.settings.MaxIterations || a.engine.MaxChange != a.settings.MaxChange
	a.engine.Iterative = a.settings.Iterative
	a.engine.MaxIter = a.settings.MaxIterations
	a.engine.MaxChange = a.settings.MaxChange
	if a.engine.AutoRecalc && (wasManual || iterChanged) {
		a.engine.RecalcAll(a.wb)
		a.recomputeDataTablesLocked()
	}
}

// onWorkbookLoadedLocked applies settings to a workbook just read from disk and records it as recent.
func (a *App) onWorkbookLoadedLocked() {
	a.syncPythonGateLocked()
	// The file was just recalculated with engine defaults; only iteration changes results.
	a.engine.AutoRecalc = !a.settings.ManualCalc
	a.engine.MaxIter = a.settings.MaxIterations
	a.engine.MaxChange = a.settings.MaxChange
	if a.settings.Iterative {
		a.engine.Iterative = true
		a.engine.RecalcAll(a.wb)
		a.recomputeDataTablesLocked()
	}
	a.touchRecentLocked(a.wb.FilePath)
}

func (a *App) touchRecentLocked(path string) {
	if path == "" || a.settings.RecentLimit == 0 {
		return
	}
	if err := a.recent.Touch(path, a.settings.RecentLimit, time.Now()); err != nil {
		a.logger.Warn("recent: update", "err", err)
	}
}

// dialogDir is the start folder of Open/Save dialogs: the open file's folder, else the one from Settings.
func (a *App) dialogDir() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.wb.FilePath != "" {
		return filepath.Dir(a.wb.FilePath)
	}
	return a.settings.DefaultFolder
}

// ListRecentFiles returns the File page's recent list, newest first.
func (a *App) ListRecentFiles() []dto.RecentFileDTO { return a.recentDTOs() }

// RemoveRecentFile drops one entry from the recent list.
func (a *App) RemoveRecentFile(path string) error { return a.recent.Remove(path) }

// ClearRecentFiles removes all unpinned files from the recent list.
func (a *App) ClearRecentFiles() error { return a.recent.Trim(0) }

// GetWorkbookInfo describes the open workbook for the File page.
func (a *App) GetWorkbookInfo() dto.WorkbookInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()
	info := dto.WorkbookInfo{
		Path:           a.wb.FilePath,
		Sheets:         len(a.wb.Sheets),
		Creator:        a.wb.Creator,
		LastModifiedBy: a.wb.LastModifiedBy,
		Dirty:          a.history.Dirty(),
	}
	for _, sh := range a.wb.Sheets {
		info.Cells += sh.Grid.Count()
	}
	if a.wb.FilePath != "" {
		info.Name = filepath.Base(a.wb.FilePath)
		if st, err := os.Stat(a.wb.FilePath); err == nil {
			info.SizeBytes = st.Size()
			info.ModifiedAt = st.ModTime().Format(time.RFC3339)
		}
	}
	return info
}

// applyNewWorkbookSettingsLocked gives a new workbook its default font, sheets and calculation options.
func (a *App) applyNewWorkbookSettingsLocked() {
	a.wb.DefaultFont = style.Font{Family: a.settings.FontFamily, Size: a.settings.FontSize}
	a.applyCalcSettingsLocked()
	for len(a.wb.Sheets) < a.settings.NewSheetCount {
		if _, err := a.wb.AddSheet(""); err != nil {
			a.logger.Warn("settings: add sheet to new workbook", "err", err)
			return
		}
	}
}

// ChooseFolder asks for a folder (Settings → default folder); "" means the user cancelled.
func (a *App) ChooseFolder() (string, error) {
	a.mu.RLock()
	ctx := a.ctx
	start := a.settings.DefaultFolder
	a.mu.RUnlock()
	if ctx == nil {
		return "", fmt.Errorf("app: desktop runtime not initialized")
	}
	return wailsruntime.OpenDirectoryDialog(ctx, wailsruntime.OpenDialogOptions{
		Title:            "Default Folder",
		DefaultDirectory: start,
	})
}

// RefreshWorkbookView returns the whole visible state without recalculating (after Settings change values).
func (a *App) RefreshWorkbookView() dto.MutationResponse {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.mutationRespNoRecalcLocked(a.wb.ActiveSheetID, true)
}
