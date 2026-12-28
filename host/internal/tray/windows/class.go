//go:build windows

package windows

import (
	"image"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const arrowCursor = 32512

type receiver interface {
	receive(handle uintptr, id uint32, wParam, lParam uintptr) uintptr
}

var (
	receivers sync.Map
	procedure = windows.NewCallback(func(handle, id, wParam, lParam uintptr) uintptr {
		target, found := receivers.Load(handle)
		if !found {
			return call(defWindowProc, handle, id, wParam, lParam)
		}
		if uint32(id) == wmDestroyed {
			defer receivers.Delete(handle)
		}
		return target.(receiver).receive(handle, uint32(id), wParam, lParam)
	})
)

func classRegistration(name string) func() error {
	return sync.OnceValue(func() error {
		class := windowClass{
			size: uint32(unsafe.Sizeof(windowClass{})), procedure: procedure, instance: thisModule(),
			cursor: call(loadCursor, 0, arrowCursor), className: wide(name),
		}
		_, err := attempt("register the window class "+name, registerClass, uintptr(unsafe.Pointer(&class)))
		return err
	})
}

type blueprint struct {
	class, title    string
	style, extended uint32
	area            image.Rectangle
	parent          uintptr
}

func (b blueprint) build() (uintptr, error) {
	return attempt("create a window of the class "+b.class, createWindow,
		uintptr(b.extended), uintptr(unsafe.Pointer(wide(b.class))), uintptr(unsafe.Pointer(wide(b.title))), uintptr(b.style),
		uintptr(b.area.Min.X), uintptr(b.area.Min.Y), uintptr(b.area.Dx()), uintptr(b.area.Dy()), b.parent, 0, thisModule(), 0)
}

func thisModule() uintptr {
	var module windows.Handle
	const borrowed = windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT
	if err := windows.GetModuleHandleEx(borrowed, nil, &module); err != nil {
		return 0
	}
	return uintptr(module)
}
