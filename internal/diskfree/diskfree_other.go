//go:build !linux && !darwin && !freebsd && !windows

package diskfree

// Free is unknown here.
func Free(string) uint64 { return 0 }

// Total is unknown here.
func Total(string) uint64 { return 0 }
