package platform

import (
	"path/filepath"
	"testing"
)

func TestResolveXDGDefaults(t *testing.T) {
	env := map[string]string{}
	paths, err := resolveXDG(
		func(k string) string { return env[k] },
		func() (string, error) { return "/home/ubuntu", nil },
	)
	if err != nil {
		t.Fatalf("resolveXDG() unexpected error: %v", err)
	}

	tests := []struct {
		name string
		got  string
		want string
	}{
		{"config", paths.configDir(), filepath.Join("/home/ubuntu", ".config", "opengrid")},
		{"cache", paths.cacheDir(), filepath.Join("/home/ubuntu", ".cache", "opengrid")},
		{"data", paths.dataDir(), filepath.Join("/home/ubuntu", ".local", "share", "opengrid")},
		{"autosave", paths.autoSaveDir(), filepath.Join("/home/ubuntu", ".local", "state", "opengrid", "autosave")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Errorf("got %q, want %q", tc.got, tc.want)
			}
		})
	}
}

func TestResolveXDGCustomAndIgnoresRelative(t *testing.T) {
	env := map[string]string{
		"XDG_CONFIG_HOME": "/etc/custom-cfg/",
		"XDG_CACHE_HOME":  "relative/path/must-be-ignored",
		"XDG_STATE_HOME":  "/var/lib/state",
	}
	paths, err := resolveXDG(
		func(k string) string { return env[k] },
		func() (string, error) { return "/home/ubuntu", nil },
	)
	if err != nil {
		t.Fatalf("resolveXDG() unexpected error: %v", err)
	}

	if got, want := paths.configDir(), "/etc/custom-cfg/opengrid"; got != want {
		t.Errorf("configDir = %q, want %q", got, want)
	}
	if got, want := paths.cacheDir(), "/home/ubuntu/.cache/opengrid"; got != want {
		t.Errorf("cacheDir = %q, want %q (relative XDG must be ignored)", got, want)
	}
	if got, want := paths.autoSaveDir(), "/var/lib/state/opengrid/autosave"; got != want {
		t.Errorf("autoSaveDir = %q, want %q", got, want)
	}
}

func TestDetectLinuxDisplayServer(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"wayland via session", map[string]string{"XDG_SESSION_TYPE": "wayland"}, "wayland"},
		{"x11 via session", map[string]string{"XDG_SESSION_TYPE": "X11"}, "x11"},
		{"wayland fallback", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, "wayland"},
		{"x11 fallback", map[string]string{"DISPLAY": ":0"}, "x11"},
		{"headless", map[string]string{}, "headless"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := detectLinuxDisplayServer(func(k string) string { return tc.env[k] })
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNewEnvironmentInfo(t *testing.T) {
	info, err := NewEnvironment().Info()
	if err != nil {
		t.Fatalf("Info() unexpected error: %v", err)
	}
	if info.OS == "" || info.ConfigDir == "" || info.AutoSaveDir == "" {
		t.Errorf("incomplete platform info: %+v", info)
	}
}
