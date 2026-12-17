package app

import (
	"fmt"
	"runtime/debug"
)

func (a *App) recordBindingPanic(action string, recovered any) {
	if a == nil {
		_ = WriteCrashReport(nil, recovered, debug.Stack())
		return
	}
	_ = WriteCrashReport(a.env, recovered, debug.Stack())
	if a.logger != nil {
		a.logger.Error("binding panic recovered", "action", action, "panic", recovered)
	}
}

// recoverBinding recovers from a panic in a Wails binding that returns an error,
// persists a local crash report, logs the panic, and populates *errOut.
// It must be deferred before locking a.mu so the mutex unlocks before recovery runs.
func (a *App) recoverBinding(action string, errOut *error) {
	if r := recover(); r != nil {
		a.recordBindingPanic(action, r)
		if errOut != nil {
			*errOut = fmt.Errorf("unexpected error in %s: %v (crash report saved)", action, r)
		}
	}
}

// recoverVoidBinding recovers from a panic in a Wails binding without an error return,
// persisting a local crash report and logging the panic.
// It must be deferred before locking a.mu so the mutex unlocks before recovery runs.
func (a *App) recoverVoidBinding(action string) {
	if r := recover(); r != nil {
		a.recordBindingPanic(action, r)
	}
}
