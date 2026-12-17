package main

import "encoding/binary"

// icoImage is the image in an .ico file that suits an icon of size
// pixels: the smallest at least that large, else the largest there is.
func icoImage(ico []byte, size int) ([]byte, bool) {
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[2:]) != 1 {
		return nil, false
	}
	n := int(binary.LittleEndian.Uint16(ico[4:]))
	best, bestW := -1, 0
	for i := 0; i < n; i++ {
		e := 6 + 16*i
		if e+16 > len(ico) {
			return nil, false
		}
		w := int(ico[e])
		if w == 0 {
			w = 256
		}
		better := best < 0 ||
			(w >= size && (bestW < size || w < bestW)) ||
			(w < size && bestW < size && w > bestW)
		if better {
			best, bestW = e, w
		}
	}
	if best < 0 {
		return nil, false
	}
	ln := int(binary.LittleEndian.Uint32(ico[best+8:]))
	off := int(binary.LittleEndian.Uint32(ico[best+12:]))
	if ln <= 0 || off < 0 || off > len(ico) || ln > len(ico)-off {
		return nil, false
	}
	return ico[off : off+ln], true
}
