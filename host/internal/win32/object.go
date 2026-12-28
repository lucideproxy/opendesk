//go:build windows

package win32

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	methodQueryInterface = 0
	methodRelease        = 2
	vtableSize           = 256
)

type Object struct{ methods *[vtableSize]uintptr }

//go:uintptrescapes
func (o *Object) Call(method int, arguments ...uintptr) error {
	return Check(o.Value(method, arguments...))
}

//go:uintptrescapes
func (o *Object) Value(method int, arguments ...uintptr) uintptr {
	all := append([]uintptr{uintptr(unsafe.Pointer(o))}, arguments...)
	result, _, _ := syscall.SyscallN(o.methods[method], all...)
	return result
}

func (o *Object) As(identifier *windows.GUID) (*Object, error) {
	var found *Object
	err := o.Call(methodQueryInterface, uintptr(unsafe.Pointer(identifier)), uintptr(unsafe.Pointer(&found)))
	if err != nil {
		return nil, fmt.Errorf("find interface %s: %w", identifier, err)
	}
	return found, nil
}

func (o *Object) Release() {
	if o != nil {
		o.Value(methodRelease)
	}
}
