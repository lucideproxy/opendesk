//go:build windows

package foundation

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	version       = 0x00020070
	withoutSocket = 1
)

var ErrMissing = errors.New("this edition of Windows needs the Media Feature Pack to encode video")

var (
	library             = windows.NewLazySystemDLL("mfplat.dll")
	startup             = library.NewProc("MFStartup")
	shutdown            = library.NewProc("MFShutdown")
	createAttributes    = library.NewProc("MFCreateAttributes")
	createMediaType     = library.NewProc("MFCreateMediaType")
	createSample        = library.NewProc("MFCreateSample")
	createTrackedSample = library.NewProc("MFCreateTrackedSample")
	createMemoryBuffer  = library.NewProc("MFCreateAlignedMemoryBuffer")
	createSurfaceBuffer = library.NewProc("MFCreateDXGISurfaceBuffer")
	createDeviceManager = library.NewProc("MFCreateDXGIDeviceManager")
	enumerate           = library.NewProc("MFTEnumEx")
	enumerateOnAdapter  = library.NewProc("MFTEnum2")
)

func Start() (stop func(), err error) {
	if err := startup.Find(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMissing, err)
	}
	if err := call(startup, version, withoutSocket); err != nil {
		return nil, fmt.Errorf("start Media Foundation: %w", err)
	}
	return func() { _, _, _ = shutdown.Call() }, nil
}

//go:uintptrescapes
func call(procedure *windows.LazyProc, arguments ...uintptr) error {
	if err := procedure.Find(); err != nil {
		return err
	}
	result, _, _ := procedure.Call(arguments...)
	return win32.Check(result)
}

func create(procedure *windows.LazyProc, purpose string) (*win32.Object, error) {
	var created *win32.Object
	if err := call(procedure, uintptr(unsafe.Pointer(&created))); err != nil {
		return nil, fmt.Errorf("create a %s: %w", purpose, err)
	}
	return created, nil
}
