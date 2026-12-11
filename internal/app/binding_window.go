package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"opengrid/internal/app/dto"
)

// OpenInNewWindow starts another OpenGrid window (a separate process) with path, or empty.
func (a *App) OpenInNewWindow(path string) error {
	if path != "" {
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("файл не найден: %s", path)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := newWindowCommand(exe, path)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("не удалось открыть новое окно: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func newWindowCommand(exe, path string) *exec.Cmd {
	var args []string
	if path != "" {
		args = append(args, path)
	}
	if runtime.GOOS == "darwin" {
		// Inside a bundle, "open -n" starts a second instance the macOS way.
		if i := strings.Index(exe, ".app/Contents/MacOS/"); i > 0 {
			bundle := exe[:i+len(".app")]
			return exec.Command("open", append([]string{"-n", "-a", bundle, "--args"}, args...)...)
		}
	}
	return exec.Command(exe, args...)
}

// SetRecentPinned pins or unpins a file in the File page's recent list.
func (a *App) SetRecentPinned(path string, pinned bool) error {
	return a.recent.SetPinned(path, pinned)
}

// recentDTOs converts the recent list for the UI.
func (a *App) recentDTOs() []dto.RecentFileDTO {
	list := a.recent.List()
	out := make([]dto.RecentFileDTO, 0, len(list))
	for _, e := range list {
		_, err := os.Stat(e.Path)
		out = append(out, dto.RecentFileDTO{
			Path:     e.Path,
			Name:     filepath.Base(e.Path),
			Folder:   filepath.Dir(e.Path),
			OpenedAt: e.OpenedAt.Format(time.RFC3339),
			Missing:  err != nil,
			Pinned:   e.Pinned,
		})
	}
	return out
}
