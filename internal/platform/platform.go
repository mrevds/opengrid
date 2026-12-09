// Package platform isolates OS-specific behavior behind small interfaces.
// Ubuntu Linux is the primary target; other platforms can be added via build tags
// without modifying internal/core or internal/app.
package platform

import (
	"fmt"
	"os"
)

// ModifierKey identifies the primary keyboard shortcut modifier on the current OS.
type ModifierKey string

const (
	// ModifierCtrl is used on Linux (Ubuntu) and Windows.
	ModifierCtrl ModifierKey = "Ctrl"
	// ModifierMeta is used on macOS (Command).
	ModifierMeta ModifierKey = "Meta"
)

// Info describes runtime platform properties exposed to the UI.
type Info struct {
	OS              string      `json:"os"`
	Arch            string      `json:"arch"`
	DisplayServer   string      `json:"displayServer"`
	PrimaryModifier ModifierKey `json:"primaryModifier"`
	ConfigDir       string      `json:"configDir"`
	CacheDir        string      `json:"cacheDir"`
	DataDir         string      `json:"dataDir"`
	AutoSaveDir     string      `json:"autoSaveDir"`
}

// Environment provides OS-specific directories and desktop metadata.
type Environment interface {
	ConfigDir() (string, error)
	CacheDir() (string, error)
	DataDir() (string, error)
	AutoSaveDir() (string, error)
	PrimaryModifier() ModifierKey
	DisplayServer() string
	OpenURL(rawURL string) error
	Info() (Info, error)
}

// EnsureDir creates dir (including parents) with private user permissions if absent.
func EnsureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("platform: create dir %q: %w", dir, err)
	}
	return nil
}
