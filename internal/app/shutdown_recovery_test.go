package app

import (
	"context"
	"testing"
)

// After the user answers "Не сохранять" on close, the next launch must not offer to restore those edits.
func TestShutdownDropsSnapshotAfterConfirmedClose(t *testing.T) {
	for _, tc := range []struct {
		name      string
		confirmed bool
		wantKept  bool
	}{
		{"crash or plain quit keeps recovery", false, true},
		{"confirmed close drops recovery", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := New(testEnv{dir: t.TempDir()}, nil, "")
			sid := a.GetWorkbookMeta().ActiveSheetID
			if _, err := a.SetCellInput(sid, 0, 0, "Альфа"); err != nil {
				t.Fatal(err)
			}
			if _, err := a.autosave.SaveSnapshot("", a.wb); err != nil {
				t.Fatal(err)
			}
			a.closeConfirmed = tc.confirmed
			a.Shutdown(context.Background())
			pending, err := a.autosave.PendingSnapshots()
			if err != nil {
				t.Fatal(err)
			}
			if got := len(pending) > 0; got != tc.wantKept {
				t.Fatalf("snapshot kept = %v, want %v", got, tc.wantKept)
			}
		})
	}
}
