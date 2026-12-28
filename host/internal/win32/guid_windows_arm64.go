package win32

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

func ByValue(_ *runtime.Pinner, identifier windows.GUID) []uintptr {
	halves := *(*[2]uint64)(unsafe.Pointer(&identifier))
	return []uintptr{uintptr(halves[0]), uintptr(halves[1])}
}
