package main

import "testing"

func TestTrayQuitAllowsTheWailsWindowToClose(t *testing.T) {
	app := &App{}
	if app.shouldHideOnClose() != traySupported {
		t.Fatal("ordinary window close should hide only when a tray is supported")
	}

	app.requestQuit()
	if app.shouldHideOnClose() {
		t.Fatal("tray quit should allow the Wails window to close")
	}
	if app.shouldHideOnClose() != traySupported {
		t.Fatal("quit approval should be consumed after one close attempt")
	}
}
