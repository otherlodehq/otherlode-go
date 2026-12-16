package seam

import (
	"net/http"
	"unsafe"
)

func otherlodeWords(h http.Handler) (pc uintptr, typ unsafe.Pointer) {
	if f, ok := h.(http.HandlerFunc); ok {
		if fv := *(*unsafe.Pointer)(unsafe.Pointer(&f)); fv != nil {
			pc = *(*uintptr)(fv)
		}
		return pc, nil
	}
	var e interface{} = h
	return 0, (*[2]unsafe.Pointer)(unsafe.Pointer(&e))[0]
}
