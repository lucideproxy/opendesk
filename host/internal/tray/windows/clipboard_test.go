//go:build windows

package windows

import (
	"os"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getClipboardData = user32.NewProc("GetClipboardData")

func clipboardText(t *testing.T) (text string) {
	t.Helper()
	readClipboard(t, func() {
		if memory := call(getClipboardData, unicodeText); memory != 0 {
			locked := call(globalLock, memory)
			text = windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&locked)))
			call(globalUnlock, memory)
		}
	})
	return text
}

func readClipboard(t *testing.T, read func()) {
	t.Helper()
	eventually(t, "the clipboard opens", func() bool { return call(openClipboard, 0) != 0 })
	defer call(closeClipboard)
	read()
}

func TestACopiedCodeStaysOutOfTheHistory(t *testing.T) {
	if os.Getenv("OPENDESK_LIVE_CLIPBOARD") != "1" {
		t.Skip("set OPENDESK_LIVE_CLIPBOARD=1 on a disposable desktop to replace the system clipboard")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	owner, err := newHostWindow()
	if err != nil {
		t.Fatal(err)
	}
	defer call(destroyWindow, owner)
	copyText(owner, "ABCDE")
	if got := clipboardText(t); got != "ABCDE" {
		t.Errorf("copied %q", got)
	}
	readClipboard(t, func() {
		for _, name := range privateFormats {
			format := call(registerClipboard, uintptr(unsafe.Pointer(wide(name))))
			memory := call(getClipboardData, format)
			if memory == 0 {
				t.Errorf("%s is missing", name)
				continue
			}
			locked := call(globalLock, memory)
			if value := **(**uint32)(unsafe.Pointer(&locked)); value != 0 {
				t.Errorf("%s is %d", name, value)
			}
			call(globalUnlock, memory)
		}
	})
}
