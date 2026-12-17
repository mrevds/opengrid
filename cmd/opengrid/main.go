// Command opengrid launches the OpenGrid desktop spreadsheet editor.
package main

import (
	"log/slog"
	"os"
	"runtime"
	"runtime/debug"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"

	"opengrid/frontend"
	"opengrid/internal/app"
	"opengrid/internal/platform"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	if err := run(logger); err != nil {
		logger.Error("wails runtime exited with error", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	var initialFile string
	if len(os.Args) > 1 {
		initialFile = os.Args[1]
	}

	env := platform.NewEnvironment()
	defer func() {
		if r := recover(); r != nil {
			stack := debug.Stack()
			if wErr := app.WriteCrashReport(env, r, stack); wErr != nil {
				logger.Error("failed to write crash report", "err", wErr)
			}
			panic(r)
		}
	}()
	application := app.New(env, logger, initialFile)

	var appMenu *menu.Menu
	if runtime.GOOS == "darwin" {
		appMenu = menu.NewMenu()
		appMenu.Append(menu.AppMenu())

		fileMenu := appMenu.AddSubmenu("File")
		fileMenu.AddText("New Workbook", keys.CmdOrCtrl("n"), func(_ *menu.CallbackData) {
			application.EmitMenuAction("file:new")
		})
		fileMenu.AddText("Open...", keys.CmdOrCtrl("o"), func(_ *menu.CallbackData) {
			application.EmitMenuAction("file:open")
		})
		fileMenu.AddSeparator()
		fileMenu.AddText("Save", keys.CmdOrCtrl("s"), func(_ *menu.CallbackData) {
			application.EmitMenuAction("file:save")
		})
		fileMenu.AddText("Save As...", keys.Combo("s", keys.CmdOrCtrlKey, keys.ShiftKey), func(_ *menu.CallbackData) {
			application.EmitMenuAction("file:saveas")
		})
		fileMenu.AddSeparator()
		fileMenu.AddText("Print / PDF...", keys.CmdOrCtrl("p"), func(_ *menu.CallbackData) {
			application.EmitMenuAction("file:print")
		})

		appMenu.Append(menu.EditMenu())

		viewMenu := appMenu.AddSubmenu("View")
		viewMenu.AddText("Find & Replace", keys.CmdOrCtrl("f"), func(_ *menu.CallbackData) {
			application.EmitMenuAction("edit:find")
		})
		viewMenu.AddSeparator()
		viewMenu.AddText("Freeze / Unfreeze Panes", nil, func(_ *menu.CallbackData) {
			application.EmitMenuAction("view:freeze")
		})
		viewMenu.AddText("Show Formulas", nil, func(_ *menu.CallbackData) {
			application.EmitMenuAction("view:formulas")
		})
		viewMenu.AddSeparator()
		viewMenu.AddText("Light / Dark Theme", nil, func(_ *menu.CallbackData) {
			application.EmitMenuAction("view:theme")
		})

		appMenu.Append(menu.WindowMenu())
	}

	return wails.Run(&options.App{
		Title:            "OpenGrid",
		Width:            1360,
		Height:           860,
		MinWidth:         900,
		MinHeight:        600,
		BackgroundColour: &options.RGBA{R: 255, G: 255, B: 255, A: 1},
		Menu:             appMenu,
		AssetServer: &assetserver.Options{
			Assets: frontend.Assets,
		},
		OnStartup:     application.Startup,
		OnBeforeClose: application.BeforeClose,
		OnShutdown:    application.Shutdown,
		Bind: []any{
			application,
		},
		Linux: &linux.Options{
			WindowIsTranslucent: false,
			WebviewGpuPolicy:    linux.WebviewGpuPolicyOnDemand,
			ProgramName:         "opengrid",
		},
		Mac: &mac.Options{
			TitleBar:                     mac.TitleBarDefault(),
			DisableEscapeExitsFullscreen: true,
			About: &mac.AboutInfo{
				Title:   "OpenGrid",
				Message: "Fast, clean open-source desktop spreadsheet editor\nGo + Wails v2 + HTML5 Canvas",
			},
			OnFileOpen: application.HandleOSFileOpen,
		},
	})
}
