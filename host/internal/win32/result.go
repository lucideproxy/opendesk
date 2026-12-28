//go:build windows

package win32

import (
	"fmt"
	"syscall"
	"unicode"

	"golang.org/x/sys/windows"
)

const (
	facilityWin32 = 7
	facilityMask  = 0x1fff
	codeMask      = 0xffff
	failureBit    = 0x80000000
)

type Result uint32

func Check(value uintptr) error {
	if result := Result(uint32(value)); result&failureBit != 0 {
		return result
	}
	return nil
}

func (r Result) Error() string {
	code := windows.Errno(uint32(r))
	if uint32(r)>>16&facilityMask == facilityWin32 {
		code = windows.Errno(uint32(r) & codeMask)
	}
	message := make([]uint16, 256)
	const flags = windows.FORMAT_MESSAGE_FROM_SYSTEM | windows.FORMAT_MESSAGE_IGNORE_INSERTS
	length, err := windows.FormatMessage(flags, 0, uint32(code), 0, message, nil)
	for length > 0 && (unicode.IsSpace(rune(message[length-1])) || message[length-1] == '.') {
		length--
	}
	if err != nil || length == 0 {
		return fmt.Sprintf("Windows error 0x%08x", uint32(r))
	}
	return fmt.Sprintf("%s (0x%08x)", syscall.UTF16ToString(message[:length]), uint32(r))
}
