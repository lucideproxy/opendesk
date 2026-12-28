//go:build darwin

package darwin

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework ApplicationServices
#include <stdlib.h>
#include "menu.h"
*/
import "C"

import (
	"runtime/cgo"
	"strings"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

const generalPasteboard = ""

type menuView struct{ ref unsafe.Pointer }

func newMenuView(handle cgo.Handle) menuView {
	return menuView{ref: C.trayViewCreate(C.uintptr_t(handle))}
}

func (v menuView) release() { C.trayViewRelease(v.ref) }

func (v menuView) show() { C.trayViewShowStatusItem(v.ref) }

func (v menuView) render(items []panel.Item, image icon) {
	C.trayViewClear(v.ref)
	for _, entry := range items {
		if entry.Separator {
			C.trayMenuAddSeparator(v.root())
			continue
		}
		withCString(entry.Title, func(title *C.char) {
			C.trayMenuAddItem(v.ref, title, C.int(entry.Command))
		})
	}
	v.setIcon(image)
}

func (v menuView) setIcon(image icon) (found bool) {
	withCString(image.asset, func(asset *C.char) {
		withCString(image.symbol, func(symbol *C.char) {
			withCString(image.title, func(title *C.char) {
				withCString(image.description, func(description *C.char) {
					found = bool(C.trayViewSetIcon(v.ref, asset, symbol, title, description, C.bool(image.dimmed)))
				})
			})
		})
	})
	return found
}

func (v menuView) iconSize() (width, scales int) {
	return int(C.trayViewIconWidth(v.ref)), int(C.trayViewIconScales(v.ref))
}

func (v menuView) open() { C.trayViewOpenMenu(v.ref) }

func (v menuView) root() unsafe.Pointer { return C.trayViewMenu(v.ref) }

func titlesOf(target unsafe.Pointer) []string {
	titles := make([]string, C.trayMenuItemCount(target))
	for index := range titles {
		titles[index] = takeString(C.trayMenuItemTitle(target, C.int(index)))
	}
	return titles
}

func chooseIn(target unsafe.Pointer, index int) { C.trayMenuChooseItem(target, C.int(index)) }

func copyText(pasteboard, text string) {
	withCString(pasteboard, func(name *C.char) {
		withCString(text, func(value *C.char) { C.trayCopyText(name, value) })
	})
}

func takePasteboardText(pasteboard string) (text string) {
	withCString(pasteboard, func(name *C.char) { text = takeString(C.trayTakeText(name)) })
	return text
}

func openURL(url string) {
	withCString(url, func(value *C.char) { C.trayOpenURL(value) })
}

func systemAccess() access {
	return access{
		screenRecording: bool(C.trayScreenRecordingGranted()),
		accessibility:   bool(C.trayAccessibilityGranted()),
	}
}

func bundleIdentifier() string { return takeString(C.trayBundleIdentifier()) }

func requestScreenRecording() { C.trayRequestScreenRecording() }

func requestAccessibility() { C.trayRequestAccessibility() }

func confirmWithUser(asked panel.Confirmation) (confirmed bool) {
	withConfirmation(asked, func(question, detail, action *C.char) {
		confirmed = bool(C.trayConfirm(question, detail, action))
	})
	return confirmed
}

func describeConfirmation(asked panel.Confirmation) (description string) {
	withConfirmation(asked, func(question, detail, action *C.char) {
		description = takeString(C.trayDescribeConfirmation(question, detail, action))
	})
	return description
}

func withConfirmation(asked panel.Confirmation, use func(question, detail, action *C.char)) {
	withCString(asked.Question, func(question *C.char) {
		withCString(asked.Detail, func(detail *C.char) {
			withCString(asked.Action, func(action *C.char) { use(question, detail, action) })
		})
	})
}

func onMainThread() bool { return bool(C.trayOnMainThread()) }

func runLoop() { C.trayRunLoop() }

func stopRunLoop() { C.trayStopRunLoop() }

func renderOnMainThread(handle cgo.Handle) { C.trayRenderOnMainThread(C.uintptr_t(handle)) }

func withCString(text string, use func(*C.char)) {
	value := C.CString(strings.ToValidUTF8(text, "\uFFFD"))
	defer C.free(unsafe.Pointer(value))
	use(value)
}

func takeString(value *C.char) string {
	defer C.free(unsafe.Pointer(value))
	return C.GoString(value)
}
