//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestTrayIconCanBeLoadedByWindows(t *testing.T) {
	iconPath := filepath.Join(t.TempDir(), "tray.ico")
	if err := os.WriteFile(iconPath, makeTrayIcon(), 0600); err != nil {
		t.Fatal(err)
	}
	widePath, err := windows.UTF16PtrFromString(iconPath)
	if err != nil {
		t.Fatal(err)
	}
	user32 := windows.NewLazySystemDLL("user32.dll")
	const (
		imageIcon      = 1
		loadFromFile   = 0x10
		useDefaultSize = 0x40
	)
	icon, _, loadErr := user32.NewProc("LoadImageW").Call(0, uintptr(unsafe.Pointer(widePath)), imageIcon, 0, 0, loadFromFile|useDefaultSize)
	if icon == 0 {
		t.Fatalf("Windows could not load the generated tray icon: %v", loadErr)
	}
	defer user32.NewProc("DestroyIcon").Call(icon)
}
