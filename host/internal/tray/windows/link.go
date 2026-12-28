//go:build windows

package windows

import (
	"net/url"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	waitForLaunch = 0x00000100
	noErrorBoxes  = 0x00000400
	shownNormal   = 1
)

type launch struct {
	size, flags                       uint32
	window                            uintptr
	verb, file, parameters, directory *uint16
	show                              int32
	instance, items                   uintptr
	class                             *uint16
	classKey                          uintptr
	hotKey                            uint32
	icon, process                     uintptr
}

func openLink(address string) {
	if isWebAddress(address) {
		go launchBrowser(address)
	}
}

func isWebAddress(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != ""
}

func launchBrowser(address string) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
		defer windows.CoUninitialize()
	}
	request := launch{
		size: uint32(unsafe.Sizeof(launch{})), flags: waitForLaunch | noErrorBoxes,
		verb: wide("open"), file: wide(address), show: shownNormal,
	}
	call(shellExecute, uintptr(unsafe.Pointer(&request)))
}
