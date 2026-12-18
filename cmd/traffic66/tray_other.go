//go:build !windows

package main

// The tray is Windows only; elsewhere a start from a terminal is all
// there is.

func runTray(func()) bool { return false }

func trayLog(string) {}

func trayReady(string) bool { return false }

func trayFatal(string) bool { return false }
