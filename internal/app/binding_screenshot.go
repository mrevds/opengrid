package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/png"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/workbook"
)

const maxScreenshotDisplayWidth = 520.0

var captureScreenFunc = captureScreenOS

// CaptureScreenshot hides the app window briefly, captures a region or window screenshot,
// and inserts the resulting PNG into sheetID's image overlay layer (undoable).
func (a *App) CaptureScreenshot(sheetID, mode string) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("CaptureScreenshot", &err)

	normalizedMode := strings.ToLower(strings.TrimSpace(mode))
	if normalizedMode == "" {
		normalizedMode = "region"
	}
	if normalizedMode != "region" && normalizedMode != "window" {
		return dto.MutationResponse{}, fmt.Errorf("unsupported screenshot mode %q", mode)
	}

	a.mu.RLock()
	editErr := a.checkSheetEditableLocked(sheetID)
	ctx := a.ctx
	a.mu.RUnlock()
	if editErr != nil {
		return dto.MutationResponse{}, editErr
	}

	if ctx != nil {
		wailsruntime.WindowHide(ctx)
		defer wailsruntime.WindowShow(ctx)
		time.Sleep(250 * time.Millisecond)
	}

	pngBytes, err := captureScreenFunc(normalizedMode)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if len(pngBytes) == 0 {
		return dto.MutationResponse{}, fmt.Errorf("screenshot cancelled")
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(pngBytes))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		if err == nil {
			err = fmt.Errorf("empty image dimensions")
		}
		return dto.MutationResponse{}, fmt.Errorf("invalid screenshot image: %w", err)
	}

	w := float64(cfg.Width)
	h := float64(cfg.Height)
	if w > maxScreenshotDisplayWidth {
		h *= maxScreenshotDisplayWidth / w
		w = maxScreenshotDisplayWidth
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}

	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)

	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	a.nextID++
	spec := workbook.ImageSpec{
		ID:      fmt.Sprintf("img-%d", a.nextID),
		X:       defaultRichObjectX,
		Y:       defaultRichObjectY,
		Width:   w,
		Height:  h,
		DataURL: dataURL,
		Ext:     ".png",
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Insert Screenshot",
		Apply: func(sh *workbook.Sheet) error {
			sh.SetImageAnchor(&spec)
			sh.Images = append(sh.Images, spec)
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

func captureScreenOS(mode string) ([]byte, error) {
	tmpFile, err := os.CreateTemp("", "opengrid-shot-*.png")
	if err != nil {
		return nil, err
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	defer func() { _ = os.Remove(tmpPath) }()

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		flag := "-i"
		if mode == "window" {
			flag = "-iW"
		}
		cmd = exec.Command("screencapture", flag, tmpPath)
	case "linux":
		cmd, err = linuxScreenshotCmd(mode, tmpPath)
		if err != nil {
			return nil, err
		}
	case "windows":
		psScript := `
Add-Type -AssemblyName System.Windows.Forms,System.Drawing
$b = [System.Windows.Forms.SystemInformation]::VirtualScreen
$bmp = New-Object System.Drawing.Bitmap $b.Width, $b.Height
$g = [System.Drawing.Graphics]::FromImage($bmp)
$g.CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
$bmp.Save($env:OPENGRID_SHOT_PATH, [System.Drawing.Imaging.ImageFormat]::Png)
$g.Dispose()
$bmp.Dispose()
`
		cmd = exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", psScript)
		cmd.Env = append(os.Environ(), "OPENGRID_SHOT_PATH="+tmpPath)
	default:
		return nil, fmt.Errorf("screenshot capture is not supported on %s", runtime.GOOS)
	}

	if err := cmd.Run(); err != nil {
		data, readErr := os.ReadFile(tmpPath)
		if readErr != nil || len(data) == 0 {
			return nil, fmt.Errorf("screenshot cancelled")
		}
		return data, nil
	}

	data, err := os.ReadFile(tmpPath)
	if err != nil || len(data) == 0 {
		return nil, fmt.Errorf("screenshot cancelled")
	}
	return data, nil
}

func linuxScreenshotCmd(mode, outPath string) (*exec.Cmd, error) {
	if _, err := exec.LookPath("gnome-screenshot"); err == nil {
		flag := "-a"
		if mode == "window" {
			flag = "-w"
		}
		return exec.Command("gnome-screenshot", flag, "-f", outPath), nil
	}
	if _, err := exec.LookPath("grim"); err == nil {
		if mode == "region" {
			if _, sErr := exec.LookPath("slurp"); sErr == nil {
				return exec.Command("sh", "-c", `geom="$(slurp)" && grim -g "$geom" "$1"`, "_", outPath), nil
			}
		}
		return exec.Command("grim", outPath), nil
	}
	if _, err := exec.LookPath("xfce4-screenshooter"); err == nil {
		flag := "-r"
		if mode == "window" {
			flag = "-w"
		}
		return exec.Command("xfce4-screenshooter", flag, "-s", outPath), nil
	}
	if _, err := exec.LookPath("import"); err == nil {
		return exec.Command("import", outPath), nil
	}
	return nil, fmt.Errorf("no screenshot utility found (install gnome-screenshot, grim, xfce4-screenshooter, or imagemagick)")
}
