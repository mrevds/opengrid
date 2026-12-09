//go:build linux

package platform

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"runtime"
)

type linuxEnv struct{}

// NewEnvironment returns the Ubuntu/Linux platform implementation.
func NewEnvironment() Environment {
	return linuxEnv{}
}

func (linuxEnv) ConfigDir() (string, error) {
	paths, err := resolveXDG(os.Getenv, os.UserHomeDir)
	if err != nil {
		return "", fmt.Errorf("platform: resolve config dir: %w", err)
	}
	return paths.configDir(), nil
}

func (linuxEnv) CacheDir() (string, error) {
	paths, err := resolveXDG(os.Getenv, os.UserHomeDir)
	if err != nil {
		return "", fmt.Errorf("platform: resolve cache dir: %w", err)
	}
	return paths.cacheDir(), nil
}

func (linuxEnv) DataDir() (string, error) {
	paths, err := resolveXDG(os.Getenv, os.UserHomeDir)
	if err != nil {
		return "", fmt.Errorf("platform: resolve data dir: %w", err)
	}
	return paths.dataDir(), nil
}

func (linuxEnv) AutoSaveDir() (string, error) {
	paths, err := resolveXDG(os.Getenv, os.UserHomeDir)
	if err != nil {
		return "", fmt.Errorf("platform: resolve autosave dir: %w", err)
	}
	return paths.autoSaveDir(), nil
}

func (linuxEnv) PrimaryModifier() ModifierKey {
	return ModifierCtrl
}

func (linuxEnv) DisplayServer() string {
	return detectLinuxDisplayServer(os.Getenv)
}

func (linuxEnv) OpenURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
		return fmt.Errorf("platform: unsupported URL scheme in %q", rawURL)
	}
	return exec.Command("xdg-open", rawURL).Start()
}

func (e linuxEnv) Info() (Info, error) {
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
