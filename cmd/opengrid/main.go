// Command opengrid launches the OpenGrid desktop spreadsheet editor.
package main

import (
	"log/slog"
	"os"
	"runtime"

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

	var initialFile string
	if len(os.Args) > 1 {
		initialFile = os.Args[1]
	}

	env := platform.NewEnvironment()
	application := app.New(env, logger, initialFile)

	var appMenu *menu.Menu
	if runtime.GOOS == "darwin" {
		appMenu = menu.NewMenu()
		appMenu.Append(menu.AppMenu())

		fileMenu := appMenu.AddSubmenu("Файл")
		fileMenu.AddText("Создать книгу", keys.CmdOrCtrl("n"), func(_ *menu.CallbackData) {
			application.EmitMenuAction("file:new")
		})
		fileMenu.AddText("Открыть...", keys.CmdOrCtrl("o"), func(_ *menu.CallbackData) {
			application.EmitMenuAction("file:open")
		})
		fileMenu.AddSeparator()
		fileMenu.AddText("Сохранить", keys.CmdOrCtrl("s"), func(_ *menu.CallbackData) {
			application.EmitMenuAction("file:save")
		})
		fileMenu.AddText("Сохранить как...", keys.Combo("s", keys.CmdOrCtrlKey, keys.ShiftKey), func(_ *menu.CallbackData) {
			application.EmitMenuAction("file:saveas")
		})
		fileMenu.AddSeparator()
		fileMenu.AddText("Печать / PDF...", keys.CmdOrCtrl("p"), func(_ *menu.CallbackData) {
			application.EmitMenuAction("file:print")
		})

		appMenu.Append(menu.EditMenu())

		viewMenu := appMenu.AddSubmenu("Вид")
		viewMenu.AddText("Найти и заменить", keys.CmdOrCtrl("f"), func(_ *menu.CallbackData) {
			application.EmitMenuAction("edit:find")
		})
		viewMenu.AddSeparator()
		viewMenu.AddText("Закрепить / открепить области", nil, func(_ *menu.CallbackData) {
			application.EmitMenuAction("view:freeze")
		})
		viewMenu.AddText("Показать формулы", nil, func(_ *menu.CallbackData) {
			application.EmitMenuAction("view:formulas")
		})
		viewMenu.AddSeparator()
		viewMenu.AddText("Светлая / тёмная тема", nil, func(_ *menu.CallbackData) {
			application.EmitMenuAction("view:theme")
		})

		appMenu.Append(menu.WindowMenu())
	}

	err := wails.Run(&options.App{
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
	if err != nil {
		logger.Error("wails runtime exited with error", "err", err)
		os.Exit(1)
	}
}
