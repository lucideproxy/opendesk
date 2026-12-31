//go:build windows

package windows

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	activeMonitor  = 0x00000001
	interfaceNames = 0x00000001
)

var enumDisplayDevices = user32.NewProc("EnumDisplayDevicesW")

type displayDevice struct {
	size        uint32
	name        [deviceNameLength]uint16
	description [128]uint16
	flags       uint32
	identifier  [128]uint16
	key         [128]uint16
}

func monitorOf(device string) string {
	name, err := windows.UTF16PtrFromString(device)
	if err != nil {
		return ""
	}
	for index := uintptr(0); ; index++ {
		found := displayDevice{size: uint32(unsafe.Sizeof(displayDevice{}))}
		done, _, _ := enumDisplayDevices.Call(uintptr(unsafe.Pointer(name)), index,
			uintptr(unsafe.Pointer(&found)), interfaceNames)
		if done == 0 {
			return ""
		}
		if found.flags&activeMonitor != 0 {
			return windows.UTF16ToString(found.identifier[:])
		}
	}
}
