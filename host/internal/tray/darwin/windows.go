//go:build darwin

package darwin

/*
#include <stdlib.h>
#include "app.h"
#include "window.h"
*/
import "C"

import (
	"encoding/json"
	"reflect"
	"runtime/cgo"
	"unsafe"
)

type appWindow struct {
	ref   unsafe.Pointer
	shown *page
}

type appWindows struct{ home, settings *appWindow }

var _ windows = appWindows{}

func newAppWindows(handle cgo.Handle) appWindows {
	return appWindows{home: newAppWindow(handle, "Dididesk", true), settings: newAppWindow(handle, "Settings", false)}
}

func newAppWindow(handle cgo.Handle, title string, isMain bool) *appWindow {
	created := &appWindow{}
	withCString(title, func(name *C.char) {
		created.ref = C.trayWindowCreate(C.uintptr_t(handle), name, C.bool(isMain))
	})
	return created
}

func (w appWindows) fill(home, settings page) {
	w.home.fill(home)
	w.settings.fill(settings)
}

func (w appWindows) showHome(takeFocus bool) { C.trayWindowShow(w.home.ref, C.bool(takeFocus)) }

func (w appWindows) showSettings() { C.trayWindowShow(w.settings.ref, true) }

func (w appWindows) release() {
	C.trayWindowRelease(w.home.ref)
	C.trayWindowRelease(w.settings.ref)
}

func (w *appWindow) fill(content page) {
	if w.shown != nil && reflect.DeepEqual(*w.shown, content) {
		return
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		return
	}
	w.shown = &content
	withCString(string(encoded), func(value *C.char) { C.trayWindowFill(w.ref, value) })
}

func (w *appWindow) describe() string { return takeString(C.trayWindowDescribe(w.ref)) }

func (w *appWindow) typeText(text string) {
	withCString(text, func(value *C.char) { C.trayWindowType(w.ref, value) })
}

func (w *appWindow) click(button string) {
	withCString(button, func(title *C.char) { C.trayWindowClick(w.ref, title) })
}

func hasPicture(name string) (found bool) {
	withCString(name, func(value *C.char) { found = bool(C.trayHasPicture(value)) })
	return found
}

func becomeApp(handle cgo.Handle) {
	C.trayBecomeApp(C.uintptr_t(handle), C.int(commandShowHome), C.int(commandShowSettings))
}

func describeMenus() string { return takeString(C.trayDescribeMenus()) }
