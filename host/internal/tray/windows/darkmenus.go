//go:build windows

package windows

import (
	"syscall"

	"golang.org/x/sys/windows"
)

const (
	firstDarkMenuBuild = 18362
	appModeOrdinal     = 135
	flushMenusOrdinal  = 136
	followSystem       = 1
)

func allowDarkMenus() { callUnnamed(appModeOrdinal, followSystem) }

func recolorMenus() { callUnnamed(flushMenusOrdinal) }

func callUnnamed(ordinal uintptr, arguments ...uintptr) {
	if windowsBuild() < firstDarkMenuBuild || uxtheme.Load() != nil {
		return
	}
	address, err := windows.GetProcAddressByOrdinal(windows.Handle(uxtheme.Handle()), ordinal)
	if err == nil {
		_, _, _ = syscall.SyscallN(address, arguments...)
	}
}
