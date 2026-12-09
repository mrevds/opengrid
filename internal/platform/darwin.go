//go:build darwin

package platform

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// darwinEnv implements Environment for macOS (Cocoa / WKWebView, ~/Library paths, Cmd modifier).
type darwinEnv struct{}

// NewEnvironment returns the macOS desktop environment implementation.
func NewEnvironment() Environment {
	return darwinEnv{}
}

func (darwinEnv) ConfigDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("platform: macos config dir: %w", err)
	}
	return filepath.Join(base, appDirName), nil
}

func (darwinEnv) CacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("platform: macos cache dir: %w", err)
	}
	return filepath.Join(base, appDirName), nil
}

func (e darwinEnv) DataDir() (string, error) {
	cfg, err := e.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "data"), nil
}

func (e darwinEnv) AutoSaveDir() (string, error) {
	cfg, err := e.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "autosave"), nil
}

func (darwinEnv) PrimaryModifier() ModifierKey { return ModifierMeta }

func (darwinEnv) DisplayServer() string { return "cocoa" }

func (darwinEnv) OpenURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
		return fmt.Errorf("platform: unsupported URL scheme in %q", rawURL)
	}
	return exec.Command("open", rawURL).Start()
}

func (e darwinEnv) Info() (Info, error) {
	cfg, err := e.ConfigDir()
	if err != nil {
		return Info{}, err
	}
	cache, err := e.CacheDir()
	if err != nil {
		return Info{}, err
	}
	data, err := e.DataDir()
	if err != nil {
		return Info{}, err
	}
	autoSave, err := e.AutoSaveDir()
	if err != nil {
		return Info{}, err
	}
	return Info{
		OS:              runtime.GOOS,
		Arch:            runtime.GOARCH,
		DisplayServer:   e.DisplayServer(),
		PrimaryModifier: e.PrimaryModifier(),
		ConfigDir:       cfg,
		CacheDir:        cache,
		DataDir:         data,
		AutoSaveDir:     autoSave,
	}, nil
}
