//go:build windows

package win32

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	inProcessServer    = 1
	alreadyInitialized = windows.Errno(1)
)

var (
	ole32            = windows.NewLazySystemDLL("ole32.dll")
	coCreateInstance = ole32.NewProc("CoCreateInstance")
)

func EnterApartment() (leave func(), err error) {
	runtime.LockOSThread()
	err = windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED|windows.COINIT_DISABLE_OLE1DDE)
	if err != nil && !errors.Is(err, alreadyInitialized) {
		runtime.UnlockOSThread()
		return nil, fmt.Errorf("start COM on this thread: %w", err)
	}
	return func() {
		windows.CoUninitialize()
		runtime.UnlockOSThread()
	}, nil
}

func Create(class, identifier *windows.GUID) (*Object, error) {
	var created *Object
	result, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(class)), 0, inProcessServer,
		uintptr(unsafe.Pointer(identifier)), uintptr(unsafe.Pointer(&created)))
	if err := Check(result); err != nil {
		return nil, fmt.Errorf("create %s: %w", class, err)
	}
	return created, nil
}
