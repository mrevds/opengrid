// Package app orchestrates the spreadsheet engine, undo history, autosave, and Wails IPC bindings.
package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/autosave"
	"opengrid/internal/app/dto"
	"opengrid/internal/app/settings"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/io/xlsxio"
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
	settings     settings.Settings
	settingsSt   *settings.Store
	recent       *settings.Recent
	initialFile  string
	stopAutosave chan struct{}
	nextID       int
	// closeConfirmed is set when the user answered the unsaved-changes prompt on window close, so the
	// recovery snapshot of edits they chose to throw away is not offered again on the next launch.
	closeConfirmed bool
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

	st := settings.NewStore(env)
	prefs, err := st.Load()
	if err != nil {
		logger.Warn("settings: using defaults", "err", err)
	}
	a := &App{
		env:         env,
		logger:      logger,
		wb:          wb,
		history:     command.NewHistory(300),
		engine:      eng,
		autosave:    autosave.NewManager(env),
		settings:    prefs,
		settingsSt:  st,
		recent:      settings.NewRecent(env),
		initialFile: initialFile,
	}
	a.applyNewWorkbookSettingsLocked()
	return a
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

	// Periodic background autosave of unsaved edits, at the interval set in Settings.
	go a.autosaveLoop(stopCh)
}

// HandleOSFileOpen opens a file passed by macOS Finder ("Open With OpenGrid" or double-click).
func (a *App) HandleOSFileOpen(path string) {
	if path == "" {
		return
	}
	a.mu.RLock()
	ctx := a.ctx
	dirty := a.history.Dirty()
	a.mu.RUnlock()
	if ctx == nil {
		a.mu.Lock()
		a.initialFile = path
		a.mu.Unlock()
		return
	}
	if dirty {
		if !a.confirmUnsavedChangesDialog(ctx, "Открыть другой файл") {
			return
		}
	}
	resp, err := a.OpenFile(path)
	if err != nil {
		a.logger.Warn("failed to open OS file", "path", path, "err", err)
		return
	}
	wailsruntime.EventsEmit(ctx, "opengrid:file-opened", resp)
}

// confirmUnsavedChangesDialog offers Save / Don't Save / Cancel when the workbook has unsaved edits.
// Returns true if the caller may proceed (either saved cleanly or user chose Don't Save).
func (a *App) confirmUnsavedChangesDialog(ctx context.Context, action string) bool {
	choice, err := wailsruntime.MessageDialog(ctx, wailsruntime.MessageDialogOptions{
		Type:          wailsruntime.QuestionDialog,
		Title:         "Несохранённые изменения",
		Message:       "В текущей книге есть несохранённые изменения. Сохранить перед тем как «" + action + "»?",
		Buttons:       []string{"Сохранить", "Не сохранять", "Отмена"},
		DefaultButton: "Сохранить",
		CancelButton:  "Отмена",
	})
	if err != nil {
		return false
	}
	switch choice {
	case "Сохранить":
		a.mu.RLock()
		fp := a.wb.FilePath
		a.mu.RUnlock()
		var saveErr error
		if fp != "" {
			_, saveErr = a.SaveFile(fp)
		} else {
			_, saveErr = a.SaveFileDialog()
		}
		if saveErr != nil {
			return false
		}
		a.mu.RLock()
		stillDirty := a.history.Dirty()
		a.mu.RUnlock()
		return !stillDirty
	case "Не сохранять", "No":
		return true
	default:
		return false
	}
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

// BeforeClose prompts the user before closing the window when there are unsaved changes.
func (a *App) BeforeClose(ctx context.Context) (prevent bool) {
	a.mu.RLock()
	dirty := a.history.Dirty()
	a.mu.RUnlock()
	if !dirty {
		return false
	}
	if !a.confirmUnsavedChangesDialog(ctx, "закрыть окно") {
		return true
	}
	a.mu.Lock()
	a.closeConfirmed = true
	a.mu.Unlock()
	return false
}

// Shutdown cleans up background workers and removes temporary recovery snapshots when clean.
func (a *App) Shutdown(_ context.Context) {
	a.mu.Lock()
	if a.stopAutosave != nil {
		close(a.stopAutosave)
		a.stopAutosave = nil
	}
	clean := !a.history.Dirty() || a.closeConfirmed
	key := a.wb.FilePath
	a.mu.Unlock()

	if clean {
		_ = a.autosave.ClearSnapshot(key)
		if key != "" {
			_ = a.autosave.ClearSnapshot("")
		}
	}
}

func (a *App) workbookRevisionLocked() uint64 {
	h := fnv.New64a()
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], uint64(len(a.wb.Sheets)))
	_, _ = h.Write(buf[:])
	for _, sh := range a.wb.Sheets {
		_, _ = h.Write([]byte(sh.ID))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(sh.Name))
		binary.LittleEndian.PutUint64(buf[:], sh.Revision)
		_, _ = h.Write(buf[:])
	}
	return h.Sum64()
}

// autosaveInterval returns the snapshot period from Settings, or 0 when autosave is off.
func (a *App) autosaveInterval() time.Duration {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if !a.settings.AutoSave {
		return 0
	}
	return time.Duration(a.settings.AutoSaveMinutes) * time.Minute
}

func (a *App) autosaveLoop(stopCh <-chan struct{}) {
	// Settings are re-read on every tick, so a change applies from the next period.
	const idleCheck = 30 * time.Second
	timer := time.NewTimer(idleCheck)
	defer timer.Stop()

	var (
		lastSaved    bool
		lastRev      uint64
		lastFilePath string
	)
	for {
		select {
		case <-stopCh:
			return
		case <-timer.C:
			interval := a.autosaveInterval()
			if interval == 0 {
				timer.Reset(idleCheck)
				continue
			}
			timer.Reset(interval)
			var (
				buf     bytes.Buffer
				docKey  string
				curRev  uint64
				writeOK bool
			)
			a.mu.RLock()
			if a.history.Dirty() {
				curRev = a.workbookRevisionLocked()
				docKey = a.wb.FilePath
				if !lastSaved || curRev != lastRev || docKey != lastFilePath {
					if err := xlsxio.Write(&buf, a.wb); err != nil {
						a.logger.Warn("autosave serialize failed", "err", err)
					} else {
						writeOK = true
					}
				}
			} else {
				lastSaved = false
			}
			a.mu.RUnlock()

			// Perform atomic disk write + fsync completely outside the mutex.
			if writeOK {
				if _, err := a.autosave.SaveSnapshotBytes(docKey, buf.Bytes()); err != nil {
					a.logger.Warn("autosave failed", "err", err)
				} else {
					lastSaved = true
					lastRev = curRev
					lastFilePath = docKey
				}
			}
		}
	}
}

// GetPlatformInfo exposes OS, display server, XDG paths, and shortcut modifier to the UI.
func (a *App) GetPlatformInfo() (platform.Info, error) {
	return a.env.Info()
}

var (
	cachedFontsOnce sync.Once
	cachedFonts     []string
)

// GetFontFamilies returns Office compatibility fonts plus all installed OS system fonts.
func (a *App) GetFontFamilies() []string {
	cachedFontsOnce.Do(func() {
		cachedFonts = platform.ListSystemFonts()
	})
	out := make([]string, len(cachedFonts))
	copy(out, cachedFonts)
	return out
}

// GetFunctionNames returns all registered built-in Excel function names sorted alphabetically.
func (a *App) GetFunctionNames() []string {
	names := a.engine.Registry().Names()
	names = append(names, "IF", "IFS", "IFERROR", "IFNA", "SWITCH", "ISFORMULA", "FORMULATEXT", "SHEET", "SHEETS", "LET", "LAMBDA", "MAP", "REDUCE", "SCAN", "OFFSET", "INDIRECT", "SUBTOTAL")
	slices.Sort(names)
	return slices.Compact(names)
}

// checkSheetEditableLocked rejects whole-sheet mutations when sheet protection is active.
func (a *App) checkSheetEditableLocked(sheetID string) error {
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return err
	}
	if sh.Protected {
		return fmt.Errorf("лист «%s» защищён от изменений", sh.Name)
	}
	return nil
}

// checkRangeEditableLocked rejects range mutations on protected sheets when any target cell is locked.
func (a *App) checkRangeEditableLocked(sheetID string, rg coord.RangeRef) error {
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return err
	}
	if !sh.Protected {
		return nil
	}
	n := rg.Normalize()
	if (n.End.Row-n.Start.Row+1)*(n.End.Col-n.Start.Col+1) > 10_000 {
		return fmt.Errorf("лист «%s» защищён от изменений", sh.Name)
	}
	for r := n.Start.Row; r <= n.End.Row; r++ {
		for c := n.Start.Col; c <= n.End.Col; c++ {
			ref := coord.CellRef{Row: r, Col: c}
			if !sh.UnlockedCells[ref] {
				return fmt.Errorf("лист «%s» защищён: ячейка %s заблокирована", sh.Name, ref)
			}
		}
	}
	return nil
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
	th := a.wb.Theme.Effective()
	return dto.WorkbookMeta{
		FilePath:          a.wb.FilePath,
		FileName:          fileName,
		ActiveSheetID:     a.wb.ActiveSheetID,
		Sheets:            tabs,
		Dirty:             a.history.Dirty(),
		CanUndo:           a.history.CanUndo(),
		CanRedo:           a.history.CanRedo(),
		UndoLabel:         a.history.UndoLabel(),
		RedoLabel:         a.history.RedoLabel(),
		AutoRecalc:        a.engine.AutoRecalc,
		IterativeCalc:     a.engine.Iterative,
		WorkbookProtected: a.wb.ProtectStructure,
		Theme:             &th,

		DefaultFontFamily: a.wb.DefaultFont.Family,
		DefaultFontSize:   a.wb.DefaultFont.Size,
	}
}

func (a *App) mutationRespLocked(sheetID string, fullViewport bool) dto.MutationResponse {
	a.recomputeDataTablesLocked()
	return a.mutationRespNoRecalcLocked(sheetID, fullViewport)
}

// mutationRespNoRecalcLocked builds the response without refreshing data tables (read-lock safe).
func (a *App) mutationRespNoRecalcLocked(sheetID string, fullViewport bool) dto.MutationResponse {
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
