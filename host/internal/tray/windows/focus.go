//go:build windows

package windows

import (
	"slices"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
)

const readKeyboardCues = 0x100a

func (w *window) activated(active bool) {
	if focused := w.focused(); !active && focused != nil {
		w.awaiting = focused.identity
	}
	w.active = active
	dressTitleBar(w.handle, w.appearance.theme, w.ground(), active)
	if active {
		call(setFocus, w.handle)
		w.refocus()
	}
}

func (w *window) refocus() {
	if !w.active {
		return
	}
	wanted := w.find(func(c *control) bool { return c.identity == w.awaiting && c.canFocus() })
	if wanted != nil {
		wanted.focus()
	}
}

func (w *window) takeFocusFrom(losing *control) {
	if losing.hasFocus() {
		w.awaiting = losing.identity
		call(setFocus, w.handle)
	}
}

func alwaysShowsFocus() bool {
	var shown int32
	call(systemParametersInfo, readKeyboardCues, 0, uintptr(unsafe.Pointer(&shown)), 0)
	return shown != 0
}

func (c *control) focus() {
	call(setFocus, c.handle)
	if c.isEdit() {
		c.selectAll()
	}
}

func (w *window) takesKey(pressed *message) bool {
	if pressed.id != wmKeyDown {
		return false
	}
	again := pressed.lParam&repeatedKey != 0
	switch pressed.wParam {
	case keyTab:
		w.step(isDown(keyShift))
	case keyReturn:
		if !again {
			w.confirm()
		}
	case keyEscape:
		if !again {
			w.cancel()
		}
	default:
		return w.scrollsWith(pressed.wParam)
	}
	return true
}

func isDown(key uintptr) bool { return int16(call(getKeyState, key)) < 0 }

func (w *window) step(backwards bool) {
	w.showsFocus = true
	stops := slices.DeleteFunc(slices.Clone(w.controls), func(c *control) bool { return !c.canFocus() })
	if len(stops) == 0 {
		return
	}
	at, focused := -1, w.focused()
	if focused != nil {
		at = slices.Index(stops, focused)
	}
	switch {
	case !backwards:
		at = (at + 1) % len(stops)
	case at <= 0:
		at = len(stops) - 1
	default:
		at--
	}
	stops[at].focus()
	redraw(stops[at].handle, 0)
	w.reveal(stops[at].part.Area)
}

func (w *window) confirm() {
	target := w.focused()
	if target == nil || !target.canPress() {
		target = w.find(func(c *control) bool { return c.canPress() && c.part.Button.Style == panel.StylePrimary })
	}
	if target != nil {
		w.trigger(target)
	}
}

func (w *window) cancel() {
	back := w.find(func(c *control) bool { return c.kind == layout.KindButton && c.command == panel.CommandCancelServer })
	switch {
	case back != nil && back.canPress():
		w.trigger(back)
	case back == nil && w.closesOnEscape:
		w.close()
	}
}
