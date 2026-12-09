package platform

import (
	"errors"
	"path/filepath"
	"strings"
)

const appDirName = "opengrid"

// xdgPaths resolves XDG Base Directory paths for Linux/Ubuntu.
// Kept OS-agnostic so Ubuntu directory rules are unit-testable on any dev machine.
type xdgPaths struct {
	home       string
	configHome string
	cacheHome  string
	dataHome   string
	stateHome  string
}

func resolveXDG(getenv func(string) string, userHome func() (string, error)) (xdgPaths, error) {
	home, err := userHome()
	if err != nil {
		return xdgPaths{}, err
	}
	if strings.TrimSpace(home) == "" {
		return xdgPaths{}, errors.New("platform: empty home directory")
	}

	return xdgPaths{
		home:       home,
		configHome: cleanAbsOrDefault(getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config")),
		cacheHome:  cleanAbsOrDefault(getenv("XDG_CACHE_HOME"), filepath.Join(home, ".cache")),
		dataHome:   cleanAbsOrDefault(getenv("XDG_DATA_HOME"), filepath.Join(home, ".local", "share")),
		stateHome:  cleanAbsOrDefault(getenv("XDG_STATE_HOME"), filepath.Join(home, ".local", "state")),
	}, nil
}

// cleanAbsOrDefault follows the XDG spec: relative paths in XDG_* env vars must be ignored.
func cleanAbsOrDefault(raw, fallback string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !filepath.IsAbs(trimmed) {
		return fallback
	}
	return filepath.Clean(trimmed)
}

func (x xdgPaths) configDir() string {
	return filepath.Join(x.configHome, appDirName)
}

func (x xdgPaths) cacheDir() string {
	return filepath.Join(x.cacheHome, appDirName)
}

func (x xdgPaths) dataDir() string {
	return filepath.Join(x.dataHome, appDirName)
}

func (x xdgPaths) autoSaveDir() string {
	return filepath.Join(x.stateHome, appDirName, "autosave")
}

func detectLinuxDisplayServer(getenv func(string) string) string {
	if session := strings.ToLower(strings.TrimSpace(getenv("XDG_SESSION_TYPE"))); session != "" {
		return session
	}
	if strings.TrimSpace(getenv("WAYLAND_DISPLAY")) != "" {
		return "wayland"
	}
	if strings.TrimSpace(getenv("DISPLAY")) != "" {
		return "x11"
	}
	return "headless"
}
