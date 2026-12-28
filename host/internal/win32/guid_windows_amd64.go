package win32

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

func ByValue(pinner *runtime.Pinner, identifier windows.GUID) []uintptr {
	pinner.Pin(&identifier)
	return []uintptr{uintptr(unsafe.Pointer(&identifier))}
}
