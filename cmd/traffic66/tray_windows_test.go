//go:build windows

package main

import "testing"

// The embedded icon loads at the tray's size on this machine.
func TestTrayIcon(t *testing.T) {
	if trayIcon() == 0 {
		t.Fatal("no icon made from tray.ico")
	}
}
