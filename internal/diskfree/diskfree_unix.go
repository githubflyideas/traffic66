//go:build linux || darwin || freebsd

package diskfree

import "syscall"

// Free is the space a non-privileged process can still write to the disk of dir.
func Free(dir string) uint64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0
	}
	return uint64(st.Bavail) * uint64(st.Bsize)
}

// Total is the size of the disk of dir.
func Total(dir string) uint64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0
	}
	return uint64(st.Blocks) * uint64(st.Bsize)
}
