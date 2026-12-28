//go:build windows

package windows

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:uintptrescapes
func call(proc *windows.LazyProc, arguments ...uintptr) uintptr {
	result, _, _ := proc.Call(arguments...)
	return result
}

//go:uintptrescapes
func attempt(purpose string, proc *windows.LazyProc, arguments ...uintptr) (uintptr, error) {
	result, _, err := proc.Call(arguments...)
	if result == 0 {
		return 0, fmt.Errorf("%s: %w", purpose, err)
	}
	return result, nil
}

func wide(text string) *uint16 { return unsafe.SliceData(wideText(text)) }

func wideText(text string) []uint16 {
	return windows.StringToUTF16(strings.ReplaceAll(text, "\x00", " "))
}

func low(value uintptr) int { return int(uint16(value)) }

func high(value uintptr) int { return int(uint16(value >> 16)) }

func signedLow(value uintptr) int { return int(int16(value)) }

func signedHigh(value uintptr) int { return int(int16(value >> 16)) }

func pack(lowPart, highPart int) uintptr {
	return uintptr(uint16(lowPart)) | uintptr(uint16(highPart))<<16
}
