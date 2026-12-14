// Command gos is Go's — a little space for Go: a local, offline desktop
// playground for writing, running and experimenting with Go programs.
package main

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"

	"gos/internal/core"
	"gos/internal/desktop"
	"gos/internal/settings"
	"gos/internal/storage"
)

//go:embed all:frontend/dist
var frontend embed.FS

//go:embed build/appicon.png
var icon []byte

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Go's:", err)
		os.Exit(1)
	}
}

func run() error {
	paths, err := storage.DefaultPaths()
	if err != nil {
		return err
	}
	// GOS_DATA_DIR keeps everything under one directory (portable mode,
	// tests, screenshots) instead of the XDG locations.
	if root := os.Getenv("GOS_DATA_DIR"); root != "" {
		paths = storage.UnderRoot(root)
	}

	if len(os.Args) == 2 && os.Args[1] == "--learnharness-status" {
		prefs, err := settings.Open(paths.Config)
		if err != nil {
			return err
		}
		fmt.Printf("gos-learnharness-v1 %t\n", prefs.Get().LearnHarness)
		return nil
	}

	app := desktop.NewApp()
	if err := app.Init(core.Options{Paths: paths}); err != nil {
		return err
	}
	app.QueueLearnHarness(os.Args[1:])

	logFile := filepath.Join(paths.State, "gos.log")
	return wails.Run(&options.App{
		Title:            "Go's",
		Width:            1280,
		Height:           820,
		MinWidth:         760,
		MinHeight:        520,
		BackgroundColour: &options.RGBA{R: 0x25, G: 0x17, B: 0x27, A: 255},
		AssetServer:      &assetserver.Options{Assets: frontend},
		OnStartup:        app.Startup,
		OnDomReady:       app.DomReady,
		OnBeforeClose:    app.BeforeClose,
		OnShutdown:       app.Shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "98adb299-3380-4a58-a586-c095559abaa2",
			OnSecondInstanceLaunch: func(data options.SecondInstanceData) { app.QueueLearnHarness(data.Args) },
		},
		Bind:                     []any{app},
		Logger:                   logger.NewFileLogger(logFile),
		LogLevel:                 logger.WARNING,
		EnableDefaultContextMenu: false,
		Linux: &linux.Options{
			Icon:             icon,
			ProgramName:      "gos",
			WebviewGpuPolicy: linux.WebviewGpuPolicyOnDemand,
		},
	})
}
