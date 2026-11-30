//go:build !windows

package main

import "context"

const traySupported = false

func runTray(context.Context, *App) {}
func quitTray()                     {}
