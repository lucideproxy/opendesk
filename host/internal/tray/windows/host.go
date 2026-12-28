//go:build windows

package windows

import (
	"image"
	"sync"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

const (
	WindowClass = "OpenDesk.Host"

	hostStyle         = 0x80000000
	hostExtendedStyle = 0x00000080
	allowMessages     = 1
	workAreaChanged   = 0x002f

	renderMessage = wmApp + 1
	choiceMessage = wmApp + 2
	stopMessage   = wmApp + 3
	statusMessage = wmApp + 4
)

var (
	registerHost   = classRegistration(WindowClass)
	showMessage    = sharedMessage("OpenDesk.Show")
	taskbarMessage = sharedMessage("TaskbarCreated")
)

func sharedMessage(name string) func() uint32 {
	return sync.OnceValue(func() uint32 {
		return uint32(call(registerWindowMessage, uintptr(unsafe.Pointer(wide(name)))))
	})
}

func newHostWindow() (uintptr, error) {
	if err := registerHost(); err != nil {
		return 0, err
	}
	window, err := blueprint{class: WindowClass, title: appName, style: hostStyle, extended: hostExtendedStyle}.build()
	if err != nil {
		return 0, err
	}
	for _, id := range []uint32{showMessage(), taskbarMessage()} {
		call(allowMessage, window, uintptr(id), allowMessages, 0)
	}
	return window, nil
}

func (t *Tray) post(id uint32) {
	if _, window := t.current(); window != 0 {
		call(postMessage, window, uintptr(id), 0, 0)
	}
}

func (t *Tray) receive(window uintptr, id uint32, wParam, lParam uintptr) uintptr {
	switch id {
	case renderMessage:
		t.renderAsked()
	case choiceMessage:
		t.performChoices()
	case stopMessage:
		t.loop.end()
		t.views.letGo()
	case showMessage():
		t.views.ShowHome(true)
	case statusMessage:
		t.statusTouched(low(lParam), image.Pt(signedLow(wParam), signedHigh(wParam)))
	case taskbarMessage():
		t.status.comeBack()
	case wmTimer:
		t.status.tryAgain()
	case wmClose:
		t.choose(panel.CommandQuit, "")
	case wmQueryEndSession:
		return 1
	case wmEndSession:
		if wParam != 0 {
			t.stop()
		}
	case wmSettingChange, wmThemeChanged, wmSystemColorChange, wmDisplayChange:
		t.surroundingsChanged(id == wmDisplayChange || wParam == workAreaChanged)
	default:
		return call(defWindowProc, window, uintptr(id), wParam, lParam)
	}
	return 0
}

func (t *Tray) statusTouched(event int, at image.Point) {
	switch event {
	case notifySelect, notifyKeySelect:
		t.choose(panel.CommandShowHome, "")
	case wmContextMenu:
		t.openMenu(at)
	}
}

func (t *Tray) surroundingsChanged(moved bool) {
	if moved {
		t.views.keepOnScreen()
	}
	if t.views.restyle() {
		t.status.redraw()
	}
}
