// Package autosave persists crash-recovery snapshots into the OS state directory ($XDG_STATE_HOME/opengrid/autosave on Ubuntu).
package autosave

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"opengrid/internal/core/io/xlsxio"
	"opengrid/internal/core/workbook"
	"opengrid/internal/platform"
)

const recoveryExt = ".ogrec.xlsx"

// Manager handles writing, listing, and cleaning crash-recovery snapshots.
type Manager struct {
	env platform.Environment
}

// NewManager creates an autosave Manager backed by env.
func NewManager(env platform.Environment) *Manager {
	return &Manager{env: env}
}

// SaveSnapshot writes wb atomically to the recovery folder under docKey.
func (m *Manager) SaveSnapshot(docKey string, wb *workbook.Workbook) (string, error) {
	dir, err := m.env.AutoSaveDir()
	if err != nil {
		return "", err
	}
	if err := platform.EnsureDir(dir); err != nil {
		return "", err
	}
	safeKey := sanitizeKey(docKey)
	target := filepath.Join(dir, safeKey+recoveryExt)
	if err := xlsxio.WriteFileAtomic(target, wb); err != nil {
		return "", fmt.Errorf("autosave: snapshot %q: %w", safeKey, err)
	}
	return target, nil
}

// ClearSnapshot deletes the recovery snapshot for docKey after a normal save or close.
func (m *Manager) ClearSnapshot(docKey string) error {
	dir, err := m.env.AutoSaveDir()
	if err != nil {
		return err
	}
	target := filepath.Join(dir, sanitizeKey(docKey)+recoveryExt)
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// PendingSnapshots returns paths of any uncleaned recovery files left after a crash.
func (m *Manager) PendingSnapshots() ([]string, error) {
	dir, err := m.env.AutoSaveDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return []string{}, err
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), recoveryExt) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out, nil
}

func sanitizeKey(raw string) string {
	if raw == "" {
		return "untitled"
	}
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			b.WriteByte(ch)
		} else {
			b.WriteByte('_')
		}
	}
	res := b.String()
	if len(res) > 64 {
		res = res[len(res)-64:]
	}
	return res
}
