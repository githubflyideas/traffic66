package diskfree

import (
	"syscall"
	"unsafe"
)

func query(dir string) (free, total uint64) {
	k, err := syscall.LoadDLL("kernel32.dll")
	if err != nil {
		return 0, 0
	}
	p, err := k.FindProc("GetDiskFreeSpaceExW")
	if err != nil {
		return 0, 0
	}
	d, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return 0, 0
	}
	if r, _, _ := p.Call(uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), 0); r == 0 {
		return 0, 0
	}
	return free, total
}

// Free is the space a non-privileged process can still write to the disk of dir.
func Free(dir string) uint64 { f, _ := query(dir); return f }

// Total is the size of the disk of dir.
func Total(dir string) uint64 { _, t := query(dir); return t }
