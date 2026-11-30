package main

import (
	"context"
	"embed"
	"sync/atomic"

	"github.com/itzsepanta/OpenCodeBypass/internal/desktop"
	"github.com/itzsepanta/OpenCodeBypass/internal/keys"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	core := desktop.NewApp()
	app := &App{core: core}
	if err := wails.Run(&options.App{
		Title: "OpenCode Hub", Width: 1360, Height: 900, MinWidth: 1000, MinHeight: 680,
		HideWindowOnClose: traySupported,
		BackgroundColour:  &options.RGBA{R: 10, G: 14, B: 20, A: 1},
		AssetServer:       &assetserver.Options{Assets: assets},
		OnStartup:         app.startup,
		OnShutdown:        app.shutdown,
		OnBeforeClose: func(ctx context.Context) bool {
			if app.shouldHideOnClose() {
				wruntime.WindowHide(ctx)
				return true
			}
			return false
		},
		Bind: []interface{}{app},
	}); err != nil {
		println("OpenCode Hub:", err.Error())
	}
}

type App struct {
	core          *desktop.App
	quitRequested atomic.Bool
}

func (a *App) requestQuit() {
	a.quitRequested.Store(true)
}

func (a *App) shouldHideOnClose() bool {
	return traySupported && !a.quitRequested.Swap(false)
}

func (a *App) startup(ctx context.Context) {
	a.core.Startup(ctx)
	go runTray(ctx, a)
}

func (a *App) shutdown(ctx context.Context) {
	a.core.Shutdown(ctx)
	quitTray()
}

func (a *App) GetSnapshot() desktop.Snapshot              { return a.core.GetSnapshot() }
func (a *App) AddKey(secret string) (keys.KeyInfo, error) { return a.core.AddKey(secret) }
func (a *App) RemoveKey(id string) error                  { return a.core.RemoveKey(id) }
func (a *App) UpdateSettings(settings desktop.Settings) error {
	return a.core.UpdateSettings(settings)
}
func (a *App) StartGateway() error { return a.core.StartGateway() }
func (a *App) StopGateway() error  { return a.core.StopGateway() }
