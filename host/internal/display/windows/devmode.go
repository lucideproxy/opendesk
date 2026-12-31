//go:build windows

package windows

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/display/matching"
)

const (
	currentSettings = 0xffffffff
	savedSettings   = 0xfffffffe

	depthField      = 0x00040000
	widthField      = 0x00080000
	heightField     = 0x00100000
	pictureField    = 0x00200000
	hertzField      = 0x00400000
	interlacedFlag  = 0x00000002
	dynamically     = 0x00000000
	onlyTest        = 0x00000002
	changeSucceeded = 0
)

var (
	enumDisplaySettings   = user32.NewProc("EnumDisplaySettingsExW")
	changeDisplaySettings = user32.NewProc("ChangeDisplaySettingsExW")
)

type deviceMode struct {
	deviceName    [deviceNameLength]uint16
	specVersion   uint16
	driverVersion uint16
	size          uint16
	driverExtra   uint16
	fields        uint32
	x, y          int32
	quarterTurns  uint32
	fixedOutput   uint32
	color         int16
	duplex        int16
	yResolution   int16
	trueType      int16
	collate       int16
	formName      [32]uint16
	logicalPixels uint16
	depth         uint32
	width         uint32
	height        uint32
	pictureFlags  uint32
	hertz         uint32
	reserved      [8]uint32
}

func readMode(device string, index uint32) (mode matching.Mode, found bool) {
	name, err := windows.UTF16PtrFromString(device)
	if err != nil {
		return matching.Mode{}, false
	}
	read := deviceMode{size: uint16(unsafe.Sizeof(deviceMode{}))}
	const sameOrientation = 0
	done, _, _ := enumDisplaySettings.Call(uintptr(unsafe.Pointer(name)), uintptr(index),
		uintptr(unsafe.Pointer(&read)), sameOrientation)
	if done == 0 || read.width == 0 || read.height == 0 {
		return matching.Mode{}, false
	}
	return matching.Mode{
		Width: int(read.width), Height: int(read.height), Hertz: int(read.hertz), Depth: int(read.depth),
		QuarterTurns: int(read.quarterTurns), Interlaced: read.pictureFlags&interlacedFlag != 0,
	}, true
}

func applyMode(device string, mode matching.Mode, flags uintptr) error {
	wanted := deviceMode{
		size:   uint16(unsafe.Sizeof(deviceMode{})),
		fields: depthField | widthField | heightField | pictureField | hertzField,
		width:  uint32(mode.Width), height: uint32(mode.Height), hertz: uint32(mode.Hertz), depth: uint32(mode.Depth),
	}
	if mode.Interlaced {
		wanted.pictureFlags = interlacedFlag
	}
	return changeSettings(device, &wanted, flags)
}

func applySaved(device string) error { return changeSettings(device, nil, dynamically) }

func changeSettings(device string, wanted *deviceMode, flags uintptr) error {
	name, err := windows.UTF16PtrFromString(device)
	if err != nil {
		return fmt.Errorf("name the display %q: %w", device, err)
	}
	answer, _, _ := changeDisplaySettings.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(wanted)), 0, flags, 0)
	if code := int32(answer); code != changeSucceeded {
		return fmt.Errorf("the display driver answered %d", code)
	}
	return nil
}
