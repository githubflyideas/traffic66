//go:build !windows

package main

// Services are Windows only here; elsewhere systemd and launchd stop
// traffic66 with a signal.

func runService(func()) bool { return false }
