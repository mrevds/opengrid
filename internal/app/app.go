// Package app orchestrates the spreadsheet engine, undo history, autosave, and Wails IPC bindings.
package app

import (
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/autosave"
	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/workbook"
	"opengrid/internal/platform"
)

// App is the thread-safe application facade bound to the Wails frontend.
type App struct {
	mu           sync.RWMutex
	ctx          context.Context
	env          platform.Environment
	logger       *slog.Logger
	wb           *workbook.Workbook
	history      *command.History
	engine       *dag.Engine
	autosave     *autosave.Manager
	initialFile  string
	stopAutosave chan struct{}
	nextID       int
}

// New constructs an App ready for Wails binding or headless unit testing.
func New(env platform.Environment, logger *slog.Logger, initialFile string) *App {
	if env == nil {
		env = platform.NewEnvironment()
	}
	if logger == nil {
		logger = slog.Default()
	}
	wb := workbook.New()
	eng := dag.NewEngine(nil)
	wb.Recalc = eng

	return &App{
		env:         env,
		logger:      logger,
		wb:          wb,
		history:     command.NewHistory(300),
		engine:      eng,
		autosave:    autosave.NewManager(env),
		initialFile: initialFile,
	}
}

// Startup is invoked by Wails once the desktop runtime is initialized.
func (a *App) Startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	initial := a.initialFile
	a.stopAutosave = make(chan struct{})
	stopCh := a.stopAutosave
	a.mu.Unlock()

	if initial != "" {
		if _, err := a.OpenFile(initial); err != nil {
			a.logger.Warn("failed to open initial file", "path", initial, "err", err)
		}
	}

	// Periodic background autosave every 30s when workbook has unsaved edits.
	go a.autosaveLoop(stopCh)
}

// HandleOSFileOpen opens a file passed by macOS Finder ("Open With OpenGrid" or double-click).
func (a *App) HandleOSFileOpen(path string) {
	if path == "" {
		return
	}
	a.mu.RLock()
	ctx := a.ctx
	a.mu.RUnlock()
	if ctx == nil {
		a.mu.Lock()
		a.initialFile = path
		a.mu.Unlock()
		return
	}
	resp, err := a.OpenFile(path)
	if err != nil {
		a.logger.Warn("failed to open OS file", "path", path, "err", err)
		return
	}
	wailsruntime.EventsEmit(ctx, "opengrid:file-opened", resp)
}

// ProgressEvent carries live loading/saving status from Go to the frontend progress overlay.
type ProgressEvent struct {
	Active  bool   `json:"active"`
	Title   string `json:"title"`
	Detail  string `json:"detail"`
	Percent int    `json:"percent"`
}

// EmitMenuAction dispatches a native OS menu bar item click to the frontend UI.
func (a *App) EmitMenuAction(action string) {
	a.mu.RLock()
	ctx := a.ctx
	a.mu.RUnlock()
	if ctx != nil {
		wailsruntime.EventsEmit(ctx, "opengrid:menu-action", action)
	}
}

func (a *App) emitProgress(active bool, title, detail string, percent int) {
	a.mu.RLock()
	ctx := a.ctx
	a.mu.RUnlock()
	if ctx != nil {
		wailsruntime.EventsEmit(ctx, "opengrid:progress", ProgressEvent{
			Active:  active,
			Title:   title,
			Detail:  detail,
			Percent: percent,
		})
	}
}

// Shutdown cleans up background workers and removes temporary recovery snapshots when clean.
func (a *App) Shutdown(_ context.Context) {
	a.mu.Lock()
	if a.stopAutosave != nil {
		close(a.stopAutosave)
		a.stopAutosave = nil
	}
	dirty := a.history.Dirty()
	key := a.wb.FilePath
	a.mu.Unlock()

	if !dirty {
		_ = a.autosave.ClearSnapshot(key)
	}
}

func (a *App) autosaveLoop(stopCh <-chan struct{}) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			a.mu.RLock()
			dirty := a.history.Dirty()
			if dirty {
				key := a.wb.FilePath
				if _, err := a.autosave.SaveSnapshot(key, a.wb); err != nil {
					a.logger.Warn("autosave failed", "err", err)
				}
			}
			a.mu.RUnlock()
		}
	}
}

// GetPlatformInfo exposes OS, display server, XDG paths, and shortcut modifier to the UI.
func (a *App) GetPlatformInfo() (platform.Info, error) {
	return a.env.Info()
}

// GetFunctionNames returns all registered built-in Excel function names sorted alphabetically.
func (a *App) GetFunctionNames() []string {
	names := a.engine.Registry().Names()
	names = append(names, "IF", "IFS", "IFERROR", "IFNA", "SWITCH", "ISFORMULA", "LET", "LAMBDA", "MAP", "REDUCE", "SCAN", "OFFSET", "INDIRECT", "SUBTOTAL")
	slices.Sort(names)
	return slices.Compact(names)
}

func (a *App) workbookMetaLocked() dto.WorkbookMeta {
	tabs := make([]dto.SheetTab, len(a.wb.Sheets))
	for i, s := range a.wb.Sheets {
		tabs[i] = dto.SheetTab{
			ID:       s.ID,
			Name:     s.Name,
			TabColor: s.TabColor,
			IsPivot:  s.Pivot != nil,
			Hidden:   s.Hidden,
		}
	}
	fileName := "Untitled.xlsx"
	if a.wb.FilePath != "" {
		fileName = filepath.Base(a.wb.FilePath)
	}
	return dto.WorkbookMeta{
		FilePath:      a.wb.FilePath,
		FileName:      fileName,
		ActiveSheetID: a.wb.ActiveSheetID,
		Sheets:        tabs,
		Dirty:         a.history.Dirty(),
		CanUndo:       a.history.CanUndo(),
		CanRedo:       a.history.CanRedo(),
		UndoLabel:     a.history.UndoLabel(),
		RedoLabel:     a.history.RedoLabel(),
		AutoRecalc:    a.engine.AutoRecalc,
		IterativeCalc: a.engine.Iterative,
	}
}

func (a *App) mutationRespLocked(sheetID string, fullViewport bool) dto.MutationResponse {
	var rev uint64
	if sh, err := a.wb.SheetByID(sheetID); err == nil {
		rev = sh.Revision
	} else if sh := a.wb.ActiveSheet(); sh != nil {
		rev = sh.Revision
	}
	return dto.MutationResponse{
		Meta:         a.workbookMetaLocked(),
		Revision:     rev,
		FullViewport: fullViewport,
	}
}
