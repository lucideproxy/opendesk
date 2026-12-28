//go:build windows

package foundation

import (
	"fmt"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const methodResetDevice = 7

type DeviceManager struct{ *win32.Object }

func NewDeviceManager(device *win32.Object) (DeviceManager, error) {
	var token uint32
	var created *win32.Object
	err := call(createDeviceManager, uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&created)))
	if err != nil {
		return DeviceManager{}, fmt.Errorf("prepare the graphics device for the encoder: %w", err)
	}
	if err := created.Call(methodResetDevice, uintptr(unsafe.Pointer(device)), uintptr(token)); err != nil {
		created.Release()
		return DeviceManager{}, fmt.Errorf("share the graphics device with the encoder: %w", err)
	}
	return DeviceManager{created}, nil
}
