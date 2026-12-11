// Package versions keeps copies of saved files in the config directory so earlier
// versions can be opened, compared and restored ("История версий").
package versions

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DefaultKeep is how many versions are kept per file.
const DefaultKeep = 30

// timeLayout names version files so they sort by time.
const timeLayout = "20060102-150405.000"

// Version is one stored copy of a file.
type Version struct {
	ID      string    `json:"id"`
	SavedAt time.Time `json:"savedAt"`
	Size    int64     `json:"size"`
}

// Store keeps versions under root/<hash of the file path>/.
type Store struct {
	Root string
	Keep int
}

type meta struct {
	Path string `json:"path"`
}

func (s Store) dirOf(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(abs))
	return filepath.Join(s.Root, hex.EncodeToString(sum[:8])), nil
}

// contentHash hashes a saved file. For zip documents (.xlsx, .ods) the parts holding the
// save time (docProps/core.xml, meta.xml) are skipped, so re-saving unchanged data dedupes.
func contentHash(path string) (string, error) {
	h := sha256.New()
	if zr, err := zip.OpenReader(path); err == nil {
		defer func() { _ = zr.Close() }()
		names := make([]string, 0, len(zr.File))
		byName := map[string]*zip.File{}
		for _, f := range zr.File {
			if f.Name == "docProps/core.xml" || f.Name == "meta.xml" {
				continue
			}
			names = append(names, f.Name)
			byName[f.Name] = f
		}
		sort.Strings(names)
		for _, n := range names {
			rc, err := byName[n].Open()
			if err != nil {
				return "", err
			}
			_, _ = io.WriteString(h, n)
			_, err = io.Copy(h, rc)
			_ = rc.Close()
			if err != nil {
				return "", err
			}
		}
		return hex.EncodeToString(h.Sum(nil)), nil
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Add copies the just-saved file at path as a new version (skipped when identical to the last one).
func (s Store) Add(path string, now time.Time) error {
	dir, err := s.dirOf(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	ext := strings.ToLower(filepath.Ext(path))
	list, _ := s.List(path)
	if len(list) > 0 {
		lastPath := filepath.Join(dir, list[0].ID)
		h1, e1 := contentHash(lastPath)
		h2, e2 := contentHash(path)
		if e1 == nil && e2 == nil && h1 == h2 {
			return nil
		}
	}
	name := now.Format(timeLayout) + ext
	if err := copyFile(path, filepath.Join(dir, name)); err != nil {
		return err
	}
	m, _ := json.Marshal(meta{Path: path})
	_ = os.WriteFile(filepath.Join(dir, "meta.json"), m, 0o600)
	return s.trim(path)
}

func (s Store) trim(path string) error {
	keep := s.Keep
	if keep <= 0 {
		keep = DefaultKeep
	}
	list, err := s.List(path)
	if err != nil {
		return err
	}
	dir, _ := s.dirOf(path)
	for _, v := range list[min(keep, len(list)):] {
		if err := os.Remove(filepath.Join(dir, v.ID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// List returns versions of path, newest first.
func (s Store) List(path string) ([]Version, error) {
	dir, err := s.dirOf(path)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Version
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || name == "meta.json" {
			continue
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		t, err := time.ParseInLocation(timeLayout, stem, time.Local)
		if err != nil {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, Version{ID: name, SavedAt: t, Size: info.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SavedAt.After(out[j].SavedAt) })
	return out, nil
}

// PathOf returns the stored file of version id for path, checking id is a plain file name.
func (s Store) PathOf(path, id string) (string, error) {
	if id == "" || id != filepath.Base(id) || strings.HasPrefix(id, ".") || id == "meta.json" {
		return "", fmt.Errorf("неверная версия %q", id)
	}
	dir, err := s.dirOf(path)
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, id)
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("версия не найдена: %s", id)
	}
	return p, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}
