//go:build windows

package windows

import (
	"sync"
	"testing"
	"unsafe"
)

const (
	systemCommand     = 0x0112
	scrollWithBar     = 0xf070 | 7
	removeFromWaiting = 0x0001
)

var peekMessage = user32.NewProc("PeekMessageW")

func waiting(window uintptr, id uintptr) (count int) {
	var next message
	for call(peekMessage, uintptr(unsafe.Pointer(&next)), window, id, id, removeFromWaiting) != 0 {
		count++
	}
	return count
}

func TestManyUpdatesWaitAsOne(t *testing.T) {
	a := open(t, false, readyState)
	a.visit(func() {
		var others sync.WaitGroup
		for range 4 {
			others.Go(func() {
				for range 5000 {
					a.tray.Update(askingState)
				}
			})
		}
		others.Wait()
		if count := waiting(a.host, renderMessage); count != 1 {
			t.Errorf("%d redraws wait for the window", count)
		}
		call(postMessage, a.host, renderMessage, 0, 0)
	})
	expectContent(t, a.home(), "button Connect")
	a.tray.Update(readyState)
	expectContent(t, a.home(), "button Open dashboard")
}

func TestQuittingInterruptsScrolling(t *testing.T) {
	a := open(t, true, crowdedState())
	a.visit(a.tray.views.ShowSettings)
	a.expectVisible(settingsTitle, true)
	corner := frameOf(a.settings()).Max
	call(postMessage, a.settings(), systemCommand, scrollWithBar, pack(corner.X-10, corner.Y-60))
	eventually(t, "the scroll bar is held", func() bool { return threadOf(t, a.host).capture == a.settings() })
	a.end()
}
