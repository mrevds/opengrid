//go:build !linux && !darwin

package platform

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// nonLinuxEnv provides a clean fallback for local development and tests on macOS/Windows.
// Full macOS/Windows desktop integrations will replace this in Phase 8.
type nonLinuxEnv struct{}

// NewEnvironment returns the fallback non-Linux environment implementation.
func NewEnvironment() Environment {
	return nonLinuxEnv{}
}

func (nonLinuxEnv) ConfigDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("platform: user config dir: %w", err)
	}
	return filepath.Join(base, appDirName), nil
}

func (nonLinuxEnv) CacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("platform: user cache dir: %w", err)
	}
	return filepath.Join(base, appDirName), nil
}

func (e nonLinuxEnv) DataDir() (string, error) {
	cfg, err := e.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "data"), nil
}

func (e nonLinuxEnv) AutoSaveDir() (string, error) {
	cfg, err := e.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "autosave"), nil
}

func (nonLinuxEnv) PrimaryModifier() ModifierKey {
	if runtime.GOOS == "darwin" {
		return ModifierMeta
	}
	return ModifierCtrl
}

func (nonLinuxEnv) DisplayServer() string {
	if runtime.GOOS == "darwin" {
		return "cocoa"
	}
	return runtime.GOOS
}

func (nonLinuxEnv) OpenURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
		return fmt.Errorf("platform: unsupported URL scheme in %q", rawURL)
	}
	if runtime.GOOS == "darwin" {
		return exec.Command("open", rawURL).Start()
	}
	return fmt.Errorf("platform: OpenURL not implemented for %s", runtime.GOOS)
}

func (e nonLinuxEnv) Info() (Info, error) {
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
