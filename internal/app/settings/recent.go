package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"opengrid/internal/platform"
)

const recentFileName = "recent.json"

// RecentFile is one entry of the File page's recent list.
type RecentFile struct {
	Path     string    `json:"path"`
	OpenedAt time.Time `json:"openedAt"`
	// Pinned files stay on top and are not removed by the limit or "Clear".
	Pinned bool `json:"pinned,omitempty"`
}

// Recent keeps the most recently opened or saved files in recent.json, newest first.
type Recent struct {
	env platform.Environment
}

// NewRecent creates a Recent list in env's config directory.
func NewRecent(env platform.Environment) *Recent { return &Recent{env: env} }

func (r *Recent) path() (string, error) {
	dir, err := r.env.ConfigDir()
	if err != nil {
		return "", fmt.Errorf("recent: config dir: %w", err)
	}
	return filepath.Join(dir, recentFileName), nil
}

// List returns the saved entries (newest first); a missing or broken file gives an empty list.
func (r *Recent) List() []RecentFile {
	p, err := r.path()
	if err != nil {
		return nil
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var out []RecentFile
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

// Touch moves path to the top of the list and keeps at most limit entries.
func (r *Recent) Touch(path string, limit int, now time.Time) error {
	if path == "" {
		return nil
	}
	abs, err := filepath.Abs(path)
	if err == nil {
		path = abs
	}
	top := RecentFile{Path: path, OpenedAt: now}
	list := []RecentFile{}
	for _, e := range r.List() {
		if e.Path != path {
			list = append(list, e)
		} else {
			top.Pinned = e.Pinned
		}
	}
	return r.write(append([]RecentFile{top}, list...), limit)
}

// SetPinned pins or unpins path.
func (r *Recent) SetPinned(path string, pinned bool) error {
	list := r.List()
	for i := range list {
		if list[i].Path == path {
			list[i].Pinned = pinned
			return r.write(list, MaxRecentFiles)
		}
	}
	return fmt.Errorf("file not in recent list: %s", path)
}

// Remove drops path from the list.
func (r *Recent) Remove(path string) error {
	var list []RecentFile
	for _, e := range r.List() {
		if e.Path != path {
			list = append(list, e)
		}
	}
	return r.write(list, MaxRecentFiles)
}

// Trim keeps pinned files and at most limit others (0 clears the unpinned ones).
func (r *Recent) Trim(limit int) error {
	return r.write(r.List(), limit)
}

func (r *Recent) write(all []RecentFile, limit int) error {
	if limit < 0 {
		limit = 0
	}
	// Pinned first (in their order), then the newest unpinned up to limit.
	var list, rest []RecentFile
	for _, e := range all {
		if e.Pinned {
			list = append(list, e)
		} else {
			rest = append(rest, e)
		}
	}
	if len(rest) > limit {
		rest = rest[:limit]
	}
	list = append(list, rest...)
	p, err := r.path()
	if err != nil {
		return err
	}
	if len(list) == 0 {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("recent: clear: %w", err)
		}
		return nil
	}
	if err := platform.EnsureDir(filepath.Dir(p)); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return fmt.Errorf("recent: encode: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("recent: write: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("recent: replace: %w", err)
	}
	return nil
}
