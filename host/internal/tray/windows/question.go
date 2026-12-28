//go:build windows

package windows

import (
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
)

const (
	acceptCommand     = panel.FirstSystemCommand
	frameAttributes   = 1
	captionAndIconOff = 0x1 | 0x2
)

type frameOptions struct{ flags, mask uint32 }

func (v *views) ask(asked panel.Confirmation) (accepted bool) {
	waiting := true
	answer := func(chosen panel.Command, _ string) { accepted, waiting = chosen == acceptCommand, false }
	answers := []panel.Button{
		{Title: sentenceCase(asked.Action), Command: acceptCommand, Style: panel.StyleDanger},
		{Title: "Cancel", Command: panel.CommandNone, Style: panel.StylePlain},
	}
	owner := v.home
	if isVisible(v.settings.handle) && (v.settings.active || !isVisible(v.home.handle)) {
		owner = v.settings
	}
	opened, err := newWindow(v.appearance, purpose{
		title: asked.Question, style: questionStyle, extended: extendedDialogFrame, isQuestion: true, closesOnEscape: true,
		arrange: func(grid layout.Grid) layout.Plan { return layout.Question(asked, answers, grid) },
		press:   answer, close: func() { waiting = false },
	}, owner.handle)
	if err != nil {
		return false
	}
	v.question = opened
	defer func() {
		v.question = nil
		v.allowInput(true)
		opened.destroy()
	}()
	opened.hideTitle()
	opened.refresh()
	opened.awaiting = identity{kind: layout.KindButton, command: panel.CommandNone, number: 1}
	opened.centerIn(frameOf(owner.handle), 0)
	opened.showsFocus = owner.showsFocus
	v.allowInput(false)
	call(showWindow, opened.handle, shownRestored)
	call(setForegroundWindow, opened.handle)
	v.loop.run(func() bool { return waiting })
	return accepted
}

func (v *views) allowInput(allowed bool) {
	call(enableWindow, v.home.handle, flag(allowed))
	call(enableWindow, v.settings.handle, flag(allowed))
}

func (w *window) hideTitle() {
	options := frameOptions{flags: captionAndIconOff, mask: captionAndIconOff}
	call(setThemeAttributes, w.handle, frameAttributes, uintptr(unsafe.Pointer(&options)), unsafe.Sizeof(options))
}
