//go:build windows

package windows

import (
	"time"
	"unsafe"
)

const (
	unicodeText      = 13
	movableMemory    = 0x0002
	clipboardRetries = 10
	clipboardDelay   = 10 * time.Millisecond
)

var privateFormats = []string{
	"ExcludeClipboardContentFromMonitorProcessing", "CanIncludeInClipboardHistory", "CanUploadToCloudClipboard",
}

func copyText(window uintptr, text string) {
	for range clipboardRetries {
		if call(openClipboard, window) != 0 {
			defer call(closeClipboard)
			call(emptyClipboard)
			keepOutOfHistory()
			putOnClipboard(unicodeText, wideText(text))
			return
		}
		time.Sleep(clipboardDelay)
	}
}

func keepOutOfHistory() {
	for _, name := range privateFormats {
		putOnClipboard(call(registerClipboard, uintptr(unsafe.Pointer(wide(name)))), []uint16{0, 0})
	}
}

func putOnClipboard(format uintptr, content []uint16) {
	size := uintptr(len(content)) * unsafe.Sizeof(content[0])
	memory := call(globalAlloc, movableMemory, size)
	if memory == 0 {
		return
	}
	target := call(globalLock, memory)
	call(moveMemory, target, uintptr(unsafe.Pointer(unsafe.SliceData(content))), size)
	call(globalUnlock, memory)
	if call(setClipboardData, format, memory) == 0 {
		call(globalFree, memory)
	}
}
