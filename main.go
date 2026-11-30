package main

import (
	"context"
	"embed"
	"sync/atomic"

	"github.com/itzsepanta/OpenCodeBypass/internal/desktop"
	"github.com/itzsepanta/OpenCodeBypass/internal/keys"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := &App{}
	app.core = desktop.NewAppWithSnapshotEmitter(func(snapshot desktop.Snapshot) {
		app.native.Event.Emit(desktop.SnapshotEvent, snapshot)
	})
	application.RegisterEvent[desktop.Snapshot](desktop.SnapshotEvent)
	app.native = application.New(application.Options{
		Name:     "OpenCode Hub",
		Services: []application.Service{application.NewService(app)},
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(assets),
		},
	})
	app.window = app.native.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "OpenCode Hub", Width: 1360, Height: 900, MinWidth: 1000, MinHeight: 680,
		BackgroundColour: application.NewRGB(10, 14, 20),
		URL:              "/",
	})
	app.window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if app.shouldHideOnClose() {
			event.Cancel()
			app.window.Hide()
		}
	})
	if err := app.native.Run(); err != nil {
		println("OpenCode Hub:", err.Error())
	}
}

type App struct {
	core          *desktop.App
	native        *application.App
	window        *application.WebviewWindow
	quitRequested atomic.Bool
}

func (a *App) requestQuit() {
	a.quitRequested.Store(true)
}

func (a *App) shouldHideOnClose() bool {
	return traySupported && !a.quitRequested.Swap(false)
}

func (a *App) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	a.core.Startup(ctx)
	go runTray(ctx, a)
	return nil
}

func (a *App) ServiceShutdown() error {
	a.core.Shutdown(context.Background())
	quitTray()
	return nil
}

func (a *App) GetSnapshot() desktop.Snapshot              { return a.core.GetSnapshot() }
func (a *App) AddKey(secret string) (keys.KeyInfo, error) { return a.core.AddKey(secret) }
func (a *App) RemoveKey(id string) error                  { return a.core.RemoveKey(id) }
func (a *App) UpdateSettings(settings desktop.Settings) error {
	return a.core.UpdateSettings(settings)
}
func (a *App) StartGateway() error { return a.core.StartGateway() }
func (a *App) StopGateway() error  { return a.core.StopGateway() }
