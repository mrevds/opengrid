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
	"strings"
	"sync"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/autosave"
	"opengrid/internal/app/dto"
	"opengrid/internal/app/settings"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/formula/funcs"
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
	tabs         []*workbookTab
	activeTabID  string
	tabSeq       int
	// closeConfirmed is set when the user answered the unsaved-changes prompt on window close, so the
	// recovery snapshot of edits they chose to throw away is not offered again on the next launch.
	closeConfirmed bool
	macroRecording bool
	macroSteps     []string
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
	hist := command.NewHistory(300)

	st := settings.NewStore(env)
	prefs, err := st.Load()
	if err != nil {
		logger.Warn("settings: using defaults", "err", err)
	}
	a := &App{
		env:         env,
		logger:      logger,
		wb:          wb,
		history:     hist,
		engine:      eng,
		autosave:    autosave.NewManager(env),
		settings:    prefs,
		settingsSt:  st,
		recent:      settings.NewRecent(env),
		initialFile: initialFile,
		tabSeq:      1,
	}
	initialTab := &workbookTab{
		id:      "tab-1",
		title:   "Book 1",
		wb:      wb,
		history: hist,
		engine:  eng,
	}
	a.tabs = []*workbookTab{initialTab}
	a.activeTabID = initialTab.id
	a.applyNewWorkbookSettingsLocked()
	funcs.SetAllowLocalPython(prefs.AllowLocalPython)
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
		if !a.confirmUnsavedChangesDialog(ctx, "open another file") {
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

// activeWorkbookTitleLocked returns the display name of the active workbook for user prompts.
func (a *App) activeWorkbookTitleLocked() string {
	if a.wb != nil && a.wb.FilePath != "" {
		return filepath.Base(a.wb.FilePath)
	}
	for _, tab := range a.tabs {
		if tab.id == a.activeTabID && strings.TrimSpace(tab.title) != "" {
			return tab.title
		}
	}
	return "Untitled"
}

func unsavedChangesMessage(title, action string) string {
	if strings.TrimSpace(title) == "" {
		title = "Untitled"
	}
	if action == "close" || action == "close the window" {
		return fmt.Sprintf("Save changes to %q before closing?", title)
	}
	return fmt.Sprintf("Save changes to %q before %s?", title, action)
}

// confirmUnsavedChangesDialog offers Save / Don't Save / Cancel when the workbook has unsaved edits.
// Returns true if the caller may proceed (either saved cleanly or user chose Don't Save).
func (a *App) confirmUnsavedChangesDialog(ctx context.Context, action string) bool {
	a.mu.RLock()
	title := a.activeWorkbookTitleLocked()
	a.mu.RUnlock()
	choice, err := wailsruntime.MessageDialog(ctx, wailsruntime.MessageDialogOptions{
		Type:          wailsruntime.QuestionDialog,
		Title:         "Unsaved Changes",
		Message:       unsavedChangesMessage(title, action),
		Buttons:       []string{"Save", "Don't Save", "Cancel"},
		DefaultButton: "Save",
		CancelButton:  "Cancel",
	})
	if err != nil {
		return false
	}
	switch choice {
	case "Save":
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
	case "Don't Save", "No":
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

// BeforeClose prompts the user before closing the window when any open workbook tab has unsaved changes.
// Every dirty tab is offered Save / Don't Save / Cancel in turn; Cancel keeps the window open and
// restores the tab that was active before the prompts.
func (a *App) BeforeClose(ctx context.Context) (prevent bool) {
	a.mu.Lock()
	a.syncActiveTabLocked()
	origID := a.activeTabID
	var dirtyIDs []string
	for _, tab := range a.tabs {
		if tab.history != nil && tab.history.Dirty() {
			dirtyIDs = append(dirtyIDs, tab.id)
		}
	}
	a.mu.Unlock()
	if len(dirtyIDs) == 0 {
		return false
	}
	restore := func() {
		a.mu.Lock()
		if idx := a.findTabIndexLocked(origID); idx >= 0 {
			a.activateTabLocked(a.tabs[idx])
		}
		a.mu.Unlock()
	}
	for _, id := range dirtyIDs {
		a.mu.Lock()
		idx := a.findTabIndexLocked(id)
		if idx < 0 {
			a.mu.Unlock()
			continue
		}
		a.activateTabLocked(a.tabs[idx])
		a.mu.Unlock()
		if !a.confirmUnsavedChangesDialog(ctx, "close the window") {
			restore()
			return true
		}
	}
	restore()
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
	a.syncActiveTabLocked()
	var keys []string
	for _, tab := range a.tabs {
		if tab.history != nil && tab.history.Dirty() && !a.closeConfirmed {
			continue
		}
		keys = append(keys, a.tabSnapshotKeyLocked(tab))
	}
	a.mu.Unlock()

	for _, key := range keys {
		_ = a.autosave.ClearSnapshot(key)
		if key != "" && !strings.HasPrefix(key, "untitled-") {
			_ = a.autosave.ClearSnapshot("")
		}
	}
}

// tabSnapshotKeyLocked returns the recovery-snapshot key of tab: its file path, "" for the first
// untitled workbook (kept for compatibility), or a per-tab key so untitled tabs never overwrite each other.
func (a *App) tabSnapshotKeyLocked(tab *workbookTab) string {
	if tab.wb != nil && tab.wb.FilePath != "" {
		return tab.wb.FilePath
	}
	if tab.id == "tab-1" {
		return ""
	}
	return "untitled-" + tab.id
}

func workbookRevision(wb *workbook.Workbook) uint64 {
	h := fnv.New64a()
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], uint64(len(wb.Sheets)))
	_, _ = h.Write(buf[:])
	for _, sh := range wb.Sheets {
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

	type snapState struct {
		rev uint64
		key string
	}
	lastSaved := map[string]snapState{} // by tab ID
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

			type pending struct {
				tabID string
				key   string
				rev   uint64
				data  []byte
			}
			var todo []pending

			a.mu.RLock()
			live := make(map[string]bool, len(a.tabs))
			for _, tab := range a.tabs {
				live[tab.id] = true
				wb, hist := tab.wb, tab.history
				if tab.id == a.activeTabID {
					wb, hist = a.wb, a.history
				}
				if wb == nil || hist == nil || !hist.Dirty() {
					delete(lastSaved, tab.id)
					continue
				}
				rev := workbookRevision(wb)
				key := a.tabSnapshotKeyLocked(&workbookTab{id: tab.id, wb: wb})
				if prev, ok := lastSaved[tab.id]; ok && prev.rev == rev && prev.key == key {
					continue
				}
				var buf bytes.Buffer
				if err := xlsxio.Write(&buf, wb); err != nil {
					a.logger.Warn("autosave serialize failed", "err", err)
					continue
				}
				todo = append(todo, pending{tab.id, key, rev, buf.Bytes()})
			}
			for id := range lastSaved {
				if !live[id] {
					delete(lastSaved, id)
				}
			}
			a.mu.RUnlock()

			// Perform atomic disk writes + fsync completely outside the mutex.
			for _, p := range todo {
				if _, err := a.autosave.SaveSnapshotBytes(p.key, p.data); err != nil {
					a.logger.Warn("autosave failed", "err", err)
				} else {
					lastSaved[p.tabID] = snapState{rev: p.rev, key: p.key}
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
	names = append(names,
		"IF", "IFS", "IFERROR", "IFNA", "SWITCH",
		"ISFORMULA", "FORMULATEXT", "SHEET", "SHEETS",
		"LET", "LAMBDA", "MAP", "REDUCE", "SCAN",
		"BYROW", "BYCOL", "MAKEARRAY", "ISOMITTED", "TRIMRANGE", "GROUPBY", "PIVOTBY",
		"OFFSET", "INDIRECT", "SUBTOTAL",
		"CELL", "INFO", "ISREF", "AREAS", "GETPIVOTDATA",
	)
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
		return fmt.Errorf("sheet %q is protected", sh.Name)
	}
	return nil
}

// checkSheetActionLocked rejects a structural action (insertRows, sort, autoFilter, ...) on a
// protected sheet unless the Protect Sheet options allow it.
func (a *App) checkSheetActionLocked(sheetID, action string) error {
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return err
	}
	if sh.Protected && !sh.Protection.Allows(action) {
		return fmt.Errorf("sheet %q is protected", sh.Name)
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
		return fmt.Errorf("sheet %q is protected", sh.Name)
	}
	for r := n.Start.Row; r <= n.End.Row; r++ {
		for c := n.Start.Col; c <= n.End.Col; c++ {
			ref := coord.CellRef{Row: r, Col: c}
			if !sh.UnlockedCells[ref] {
				return fmt.Errorf("sheet %q is protected: cell %s is locked", sh.Name, ref)
			}
		}
	}
	return nil
}

func (a *App) workbookMetaLocked() dto.WorkbookMeta {
	tabs := make([]dto.SheetTab, len(a.wb.Sheets))
	for i, s := range a.wb.Sheets {
		tabs[i] = dto.SheetTab{
			ID:        s.ID,
			Name:      s.Name,
			TabColor:  s.TabColor,
			IsPivot:   s.Pivot != nil,
			IsBigData: s.BigData != nil,
			Hidden:    s.Hidden,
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
		PythonBlocked:     a.settings.AllowLocalPython && pythonBlocked(a.wb),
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
