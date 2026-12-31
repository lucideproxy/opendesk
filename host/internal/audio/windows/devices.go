//go:build windows

package windows

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	methodDefaultDevice = 4

	methodActivate   = 3
	methodIdentifier = 5

	playbackDevices = 0
	systemSounds    = 0
	anyServer       = 0x17
)

var (
	deviceEnumeratorClass = win32.Identifier("bcde0395-e52f-467c-8e3d-c4579291692e")
	deviceEnumerator      = win32.Identifier("a95664d2-9614-4f35-a746-de8db63617e6")
	audioClient           = win32.Identifier("1cb9ad4c-dbfa-4c32-b178-c2f568a703b2")
)

type devices struct{ enumerator *win32.Object }

type device struct {
	object     *win32.Object
	identifier string
}

func findDevices() (*devices, error) {
	enumerator, err := win32.Create(&deviceEnumeratorClass, &deviceEnumerator)
	if err != nil {
		return nil, fmt.Errorf("list sound devices: %w", err)
	}
	return &devices{enumerator: enumerator}, nil
}

func (d *devices) output() (*device, error) {
	var found *win32.Object
	err := d.enumerator.Call(methodDefaultDevice, playbackDevices, systemSounds, uintptr(unsafe.Pointer(&found)))
	if err != nil {
		return nil, fmt.Errorf("find the computer's speakers: %w", err)
	}
	var name *uint16
	if err := found.Call(methodIdentifier, uintptr(unsafe.Pointer(&name))); err != nil {
		found.Release()
		return nil, fmt.Errorf("identify the computer's speakers: %w", err)
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(name))
	return &device{object: found, identifier: windows.UTF16PtrToString(name)}, nil
}

func (d *devices) release() { d.enumerator.Release() }

func (d *device) client() (*win32.Object, error) {
	var client *win32.Object
	err := d.object.Call(methodActivate,
		uintptr(unsafe.Pointer(&audioClient)), anyServer, 0, uintptr(unsafe.Pointer(&client)))
	if err != nil {
		return nil, fmt.Errorf("open the sound device: %w", err)
	}
	return client, nil
}

func (d *device) release() { d.object.Release() }
