//go:build windows

package win32

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const rawSMBIOSProvider = 'R'<<24 | 'S'<<16 | 'M'<<8 | 'B'

var getSystemFirmwareTable = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemFirmwareTable")

func SMBIOS() ([]byte, error) {
	if err := getSystemFirmwareTable.Find(); err != nil {
		return nil, fmt.Errorf("find the firmware table reader: %w", err)
	}
	size, _, err := getSystemFirmwareTable.Call(rawSMBIOSProvider, 0, 0, 0)
	if size == 0 {
		return nil, fmt.Errorf("measure the firmware table: %w", err)
	}
	if size > 16<<20 {
		return nil, errors.New("the firmware table is too large")
	}
	table := make([]byte, size)
	written, _, err := getSystemFirmwareTable.Call(
		rawSMBIOSProvider, 0, uintptr(unsafe.Pointer(unsafe.SliceData(table))), size,
	)
	if written == 0 {
		return nil, fmt.Errorf("read the firmware table: %w", err)
	}
	if written > size {
		return nil, errors.New("the firmware table grew while it was read")
	}
	return table[:written], nil
}
