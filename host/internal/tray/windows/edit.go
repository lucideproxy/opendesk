//go:build windows

package windows

import "github.com/lucideproxy/opendesk/host/internal/tray/windows/look"

const wholeSelection = ^uintptr(0)

func (c *control) receiveInEdit(id uint32, wParam, lParam uintptr) uintptr {
	switch {
	case id == wmCharacter && wParam == controlA:
		c.selectAll()
		return 0
	case id == wmCharacter && wParam == controlBackspace:
		return 0
	case (id == wmPaint || id == wmPrintClient) && c.blank:
		answerPaint(c.handle, id, wParam, c.drawHint)
		return 0
	}
	return c.standard(id, wParam, lParam)
}

func (c *control) selectAll() { call(sendMessage, c.handle, editSetSelection, 0, wholeSelection) }

func (c *control) noticeBlank() {
	if blank := call(getWindowTextLength, c.handle) == 0; blank != c.blank {
		c.blank = blank
		redraw(c.handle, 0)
	}
}

func (c *control) drawHint(on *sheet) {
	palette := c.window.appearance.palette
	on.Fill(on.Bounds(), palette.Box)
	on.write(c.part.Hint, on.Bounds(), c.window.fonts().handles[c.part.Font], palette.Ink(look.InkMuted), oneLine)
}
