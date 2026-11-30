//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"runtime"
	"sync"
	"time"

	"github.com/getlantern/systray"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const traySupported = true

var (
	trayStop     = make(chan struct{})
	trayExited   = make(chan struct{})
	trayStopOnce sync.Once
)

func runTray(ctx context.Context, app *App) {
	// The hidden tray window and its message loop must share an OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(trayExited)
	systray.Run(func() {
		systray.SetIcon(makeTrayIcon())
		systray.SetTitle("OpenCode Hub")
		systray.SetTooltip("OpenCode Hub — local gateway")
		show := systray.AddMenuItem("Open OpenCode Hub", "Show the operations console")
		systray.AddSeparator()
		start := systray.AddMenuItem("Start gateway", "Start the localhost gateway")
		stop := systray.AddMenuItem("Stop gateway", "Stop the localhost gateway")
		systray.AddSeparator()
		quit := systray.AddMenuItem("Quit", "Stop the gateway and exit")
		go func() {
			for {
				select {
				case <-trayStop:
					systray.Quit()
					return
				case <-show.ClickedCh:
					wruntime.WindowShow(ctx)
					wruntime.WindowUnminimise(ctx)
				case <-start.ClickedCh:
					if err := app.StartGateway(); err != nil {
						app.core.ReportError("Could not start gateway")
					}
				case <-stop.ClickedCh:
					_ = app.StopGateway()
				case <-quit.ClickedCh:
					app.requestQuit()
					wruntime.Quit(ctx)
					systray.Quit()
					return
				}
			}
		}()
	}, func() {})
}

func quitTray() {
	// Closing the channel also handles shutdown before systray's ready callback.
	trayStopOnce.Do(func() { close(trayStop) })
	select {
	case <-trayExited:
	case <-time.After(2 * time.Second):
	}
}

func makeTrayIcon() []byte {
	const size = 32
	icon := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(icon, icon.Bounds(), &image.Uniform{C: color.RGBA{R: 17, G: 24, B: 32, A: 255}}, image.Point{}, draw.Src)
	for y := 6; y < 26; y++ {
		for x := 6; x < 26; x++ {
			if x < 10 || x > 21 || y < 10 || y > 21 {
				continue
			}
			icon.Set(x, y, color.RGBA{R: 105, G: 220, B: 151, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, icon); err != nil {
		return nil
	}
	// ICO directory with one PNG-compressed, 32-bit image (Windows Vista+).
	data := make([]byte, 22+buffer.Len())
	binary.LittleEndian.PutUint16(data[2:4], 1)
	binary.LittleEndian.PutUint16(data[4:6], 1)
	data[6], data[7] = size, size
	binary.LittleEndian.PutUint16(data[10:12], 1)
	binary.LittleEndian.PutUint16(data[12:14], 32)
	binary.LittleEndian.PutUint32(data[14:18], uint32(buffer.Len()))
	binary.LittleEndian.PutUint32(data[18:22], 22)
	copy(data[22:], buffer.Bytes())
	return data
}
