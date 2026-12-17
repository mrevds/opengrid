package app

import (
	"strings"
	"sync"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/workbook"
)

// A workbook opened from disk that already contains PY() formulas is untrusted: its Python code must
// not run until the user approves it for that workbook. Formulas the user types themselves are trusted.
var (
	pyBlockedMu sync.Mutex
	pyBlocked   = map[*workbook.Workbook]bool{}
)

func workbookHasPY(wb *workbook.Workbook) bool {
	found := false
	for _, sh := range wb.Sheets {
		sh.Grid.ForEach(func(_ coord.CellRef, rec storage.CellRecord) bool {
			if rec.FormulaID != 0 && strings.Contains(strings.ToUpper(sh.FormulaByID(rec.FormulaID)), "PY(") {
				found = true
				return false
			}
			return true
		})
		if found {
			return true
		}
	}
	return false
}

// markPythonUntrusted records a freshly loaded workbook that contains PY() formulas.
func markPythonUntrusted(wb *workbook.Workbook) bool {
	if !workbookHasPY(wb) {
		return false
	}
	pyBlockedMu.Lock()
	pyBlocked[wb] = true
	pyBlockedMu.Unlock()
	return true
}

func pythonBlocked(wb *workbook.Workbook) bool {
	pyBlockedMu.Lock()
	defer pyBlockedMu.Unlock()
	return pyBlocked[wb]
}

// syncPythonGateLocked enables PY() only when Settings allow it and the active workbook is trusted.
func (a *App) syncPythonGateLocked() {
	blocked := pythonBlocked(a.wb)
	funcs.SetPythonBlockedForFile(blocked)
	funcs.SetAllowLocalPython(a.settings.AllowLocalPython && !blocked)
}

// ApprovePythonForWorkbook lets the active workbook's own PY() formulas run (after the user confirmed
// it) and recalculates them.
func (a *App) ApprovePythonForWorkbook() dto.MutationResponse {
	a.mu.Lock()
	defer a.mu.Unlock()
	pyBlockedMu.Lock()
	delete(pyBlocked, a.wb)
	pyBlockedMu.Unlock()
	a.syncPythonGateLocked()
	a.engine.RecalcAll(a.wb)
	return a.mutationRespLocked(a.wb.ActiveSheetID, true)
}
