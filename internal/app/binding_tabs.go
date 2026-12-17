package app

import (
	"fmt"
	"path/filepath"
	"slices"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/workbook"
)

type workbookTab struct {
	id      string
	title   string
	wb      *workbook.Workbook
	history *command.History
	engine  *dag.Engine
}

// ListWorkbookTabs returns metadata for all open workbook tabs in display order.
func (a *App) ListWorkbookTabs() []dto.WorkbookTabInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()

	out := make([]dto.WorkbookTabInfo, 0, len(a.tabs))
	for _, tab := range a.tabs {
		title := tab.title
		filePath := ""
		if tab.wb != nil {
			filePath = tab.wb.FilePath
			if filePath != "" {
				title = filepath.Base(filePath)
			}
		}
		dirty := tab.history != nil && tab.history.Dirty()
		out = append(out, dto.WorkbookTabInfo{
			ID:       tab.id,
			Title:    title,
			FilePath: filePath,
			Dirty:    dirty,
			Active:   tab.id == a.activeTabID,
		})
	}
	return out
}

// NewWorkbookTab creates a fresh blank workbook in a new tab and activates it.
func (a *App) NewWorkbookTab() dto.MutationResponse {
	defer a.recoverVoidBinding("NewWorkbookTab")
	a.mu.Lock()
	defer a.mu.Unlock()

	a.createBlankTabLocked()
	return a.mutationRespLocked(a.wb.ActiveSheetID, true)
}

func (a *App) tryActivateTabByPath(cleanPath string) (dto.MutationResponse, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if existing := a.findTabByPathLocked(cleanPath); existing != nil {
		a.activateTabLocked(existing)
		return a.mutationRespNoRecalcLocked(a.wb.ActiveSheetID, true), true
	}
	return dto.MutationResponse{}, false
}

// OpenFileInNewTab opens path in a new tab, or switches to the existing tab if already open.
func (a *App) OpenFileInNewTab(path string) (res dto.MutationResponse, err error) {
	defer a.recoverBinding("OpenFileInNewTab", &err)
	cleanPath := filepath.Clean(path)

	if resp, ok := a.tryActivateTabByPath(cleanPath); ok {
		return resp, nil
	}

	loaded, eng, err := a.loadWorkbookFromPath(cleanPath)
	if err != nil {
		return dto.MutationResponse{}, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if existing := a.findTabByPathLocked(cleanPath); existing != nil {
		a.activateTabLocked(existing)
		return a.mutationRespNoRecalcLocked(a.wb.ActiveSheetID, true), nil
	}
	tab := a.newTabEntryLocked(loaded, command.NewHistory(300), eng)
	a.tabs = append(a.tabs, tab)
	a.activateTabLocked(tab)
	a.onWorkbookLoadedLocked()
	return a.mutationRespLocked(a.wb.ActiveSheetID, true), nil
}

// OpenFileDialogInNewTab opens a native OS file picker and loads the selected file in a new tab.
func (a *App) OpenFileDialogInNewTab() (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("OpenFileDialogInNewTab", &err)
	return a.openDialogAndLoad(a.OpenFileInNewTab)
}

// SwitchWorkbookTab makes the specified workbook tab active.
func (a *App) SwitchWorkbookTab(tabID string) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("SwitchWorkbookTab", &err)
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findTabIndexLocked(tabID)
	if idx < 0 {
		return dto.MutationResponse{}, fmt.Errorf("app: workbook tab %q not found", tabID)
	}
	a.activateTabLocked(a.tabs[idx])
	return a.mutationRespNoRecalcLocked(a.wb.ActiveSheetID, true), nil
}

// CloseWorkbookTab closes the specified workbook tab, activating a neighbor or fresh tab when needed.
func (a *App) CloseWorkbookTab(tabID string) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("CloseWorkbookTab", &err)
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findTabIndexLocked(tabID)
	if idx < 0 {
		return dto.MutationResponse{}, fmt.Errorf("app: workbook tab %q not found", tabID)
	}

	wasActive := a.tabs[idx].id == a.activeTabID
	a.tabs = slices.Delete(a.tabs, idx, idx+1)

	if len(a.tabs) == 0 {
		a.createBlankTabLocked()
		return a.mutationRespLocked(a.wb.ActiveSheetID, true), nil
	}
	if wasActive {
		nextIdx := min(idx, len(a.tabs)-1)
		a.activateTabLocked(a.tabs[nextIdx])
		return a.mutationRespNoRecalcLocked(a.wb.ActiveSheetID, true), nil
	}
	return a.mutationRespNoRecalcLocked(a.wb.ActiveSheetID, false), nil
}

// syncActiveTabLocked keeps the active tab record pointing at a.wb, a.history, and a.engine.
func (a *App) syncActiveTabLocked() {
	for _, tab := range a.tabs {
		if tab.id == a.activeTabID {
			tab.wb = a.wb
			tab.history = a.history
			tab.engine = a.engine
			return
		}
	}
	tab := a.newTabEntryLocked(a.wb, a.history, a.engine)
	a.tabs = append(a.tabs, tab)
	a.activeTabID = tab.id
}

func (a *App) newTabEntryLocked(wb *workbook.Workbook, hist *command.History, eng *dag.Engine) *workbookTab {
	a.tabSeq++
	return &workbookTab{
		id:      fmt.Sprintf("tab-%d", a.tabSeq),
		title:   fmt.Sprintf("Book %d", a.tabSeq),
		wb:      wb,
		history: hist,
		engine:  eng,
	}
}

func (a *App) activateTabLocked(tab *workbookTab) {
	a.activeTabID = tab.id
	a.wb = tab.wb
	a.history = tab.history
	a.engine = tab.engine
	a.syncPythonGateLocked()
}

func (a *App) createBlankTabLocked() *workbookTab {
	wb := workbook.New()
	eng := dag.NewEngine(nil)
	wb.Recalc = eng
	hist := command.NewHistory(300)
	tab := a.newTabEntryLocked(wb, hist, eng)
	a.tabs = append(a.tabs, tab)
	a.activateTabLocked(tab)
	a.applyNewWorkbookSettingsLocked()
	return tab
}

func (a *App) findTabIndexLocked(tabID string) int {
	for i, tab := range a.tabs {
		if tab.id == tabID {
			return i
		}
	}
	return -1
}

func (a *App) findTabByPathLocked(cleanPath string) *workbookTab {
	for _, tab := range a.tabs {
		if tab.wb != nil && tab.wb.FilePath != "" && filepath.Clean(tab.wb.FilePath) == cleanPath {
			return tab
		}
	}
	return nil
}
