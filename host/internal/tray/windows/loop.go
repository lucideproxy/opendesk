//go:build windows

package windows

import (
	"fmt"
	"unsafe"
)

const (
	rootWindow  = 2
	readFailure = -1
)

type loop struct {
	ended   bool
	failure error
}

func (l *loop) run(open func() bool) {
	for !l.ended && open() {
		var next message
		got, _, err := getMessage.Call(uintptr(unsafe.Pointer(&next)), 0, 0, 0)
		if int32(got) == readFailure {
			l.failure = fmt.Errorf("read what happens in the window: %w", err)
		}
		if int32(got) <= 0 {
			l.ended = true
			return
		}
		if takenAsKey(&next) {
			continue
		}
		call(translateMessage, uintptr(unsafe.Pointer(&next)))
		call(dispatchMessage, uintptr(unsafe.Pointer(&next)))
	}
}

func (l *loop) end() {
	l.ended = true
	call(endMenu)
}

func takenAsKey(next *message) bool {
	if next.id != wmKeyDown {
		return false
	}
	target, _ := receivers.Load(call(getAncestor, next.window, rootWindow))
	shown, isWindow := target.(*window)
	return isWindow && shown.takesKey(next)
}
