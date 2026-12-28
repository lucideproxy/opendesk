//go:build windows

package windows

import (
	"cmp"
	"strings"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
)

const (
	childStyle       = 0x40000000 | 0x10000000 | 0x04000000
	tabStop          = 0x00010000
	labelNoPrefix    = 0x0080
	fieldCentered    = 0x0001
	fieldScrolls     = 0x0080
	fieldReadOnly    = 0x0800
	buttonIsDefault  = 0x0001
	buttonIsCheckBox = 0x0002
	bothMargins      = 0x0003
	trackLeaving     = 0x0002
)

type identity struct {
	kind    layout.Kind
	command panel.Command
	number  int
}

type control struct {
	identity
	window   *window
	handle   uintptr
	original uintptr
	part     layout.Part
	caption  string
	name     string
	hovered  bool
	blank    bool
}

func newControl(parent *window, key identity, part layout.Part) (*control, error) {
	class, style := "STATIC", uint32(childStyle|labelNoPrefix)
	switch {
	case key.kind == layout.KindCode:
		class, style = "EDIT", childStyle|fieldCentered|fieldScrolls|fieldReadOnly
	case key.kind == layout.KindField:
		class, style = "EDIT", childStyle|tabStop|fieldScrolls
	case key.kind == layout.KindSwitch:
		class, style = "BUTTON", childStyle|tabStop|buttonIsCheckBox
	case key.kind == layout.KindButton && part.Button.Style == panel.StylePrimary:
		class, style = "BUTTON", childStyle|tabStop|buttonIsDefault
	case key.kind == layout.KindButton:
		class, style = "BUTTON", childStyle|tabStop
	}
	handle, err := blueprint{class: class, style: style, parent: parent.handle}.build()
	if err != nil {
		return nil, err
	}
	made := &control{identity: key, window: parent, handle: handle}
	receivers.Store(handle, made)
	made.original = call(setWindowLongPtr, handle, windowProcedureSlot, procedure)
	if key.kind == layout.KindField {
		setText(handle, part.Text)
		made.blank = part.Text == ""
	}
	return made, nil
}

func (c *control) adopt(part layout.Part) {
	c.part, c.caption = part, part.Text
	switch c.kind {
	case layout.KindLabel:
		c.rename(part.Text)
	case layout.KindCode:
		c.rename(part.Text)
		c.useFont()
	case layout.KindField:
		c.useFont()
	case layout.KindSwitch:
		c.rename(accessKeysOff(part.Text))
		call(sendMessage, c.handle, buttonSetCheck, flag(part.On), 0)
	case layout.KindButton:
		c.rename(accessKeysOff(cmp.Or(part.Name, part.Text)))
		call(enableWindow, c.handle, flag(!part.Button.Disabled))
	}
}

func (c *control) rename(name string) {
	if c.name != name {
		c.name = name
		setText(c.handle, name)
	}
}

func (c *control) useFont() {
	call(sendMessage, c.handle, wmSetFont, c.window.fonts().handles[c.part.Font], 0)
	call(sendMessage, c.handle, editSetMargins, bothMargins, 0)
}

func (c *control) destroy() { call(destroyWindow, c.handle) }

func (c *control) isEdit() bool { return c.kind == layout.KindCode || c.kind == layout.KindField }

func (c *control) canPress() bool {
	return (c.kind == layout.KindButton || c.kind == layout.KindSwitch) && !c.part.Button.Disabled
}

func (c *control) canFocus() bool { return c.kind == layout.KindField || c.canPress() }

func (c *control) hasFocus() bool { return call(getFocus) == c.handle }

func (c *control) touch() look.Touch {
	switch {
	case c.part.Button.Disabled:
		return look.Disabled
	case call(sendMessage, c.handle, buttonGetState, 0, 0)&buttonPushed != 0:
		return look.Pressed
	case c.hovered:
		return look.Hovered
	default:
		return look.Resting
	}
}

func (c *control) receive(handle uintptr, id uint32, wParam, lParam uintptr) uintptr {
	if id == wmSetFocus {
		c.window.awaiting = identity{}
	}
	if c.isEdit() {
		return c.receiveInEdit(id, wParam, lParam)
	}
	switch id {
	case wmPaint, wmPrintClient:
		answerPaint(handle, id, wParam, c.draw)
		return 0
	case wmEraseBackground:
		return 1
	case wmSetText:
		defer redraw(handle, 0)
		return call(defWindowProc, handle, uintptr(id), wParam, lParam)
	case wmEnable:
		c.hovered = false
		redraw(handle, 0)
		return 0
	case wmMouseMove:
		c.hover()
	case wmMouseLeave:
		c.hovered = false
		redraw(handle, 0)
		return 0
	case buttonSetState, buttonSetCheck, wmSetFocus, wmKillFocus, wmUpdateUIState:
		defer redraw(handle, redrawNow)
	}
	return c.standard(id, wParam, lParam)
}

func (c *control) standard(id uint32, wParam, lParam uintptr) uintptr {
	return call(callWindowProc, c.original, c.handle, uintptr(id), wParam, lParam)
}

func (c *control) hover() {
	if c.hovered || !c.canPress() {
		return
	}
	c.hovered = true
	leaving := mouseTracking{size: uint32(unsafe.Sizeof(mouseTracking{})), flags: trackLeaving, window: c.handle}
	call(trackMouseEvent, uintptr(unsafe.Pointer(&leaving)))
	redraw(c.handle, 0)
}

func (c *control) draw(on *sheet) {
	brush, focused := c.window.brush(), c.hasFocus() && c.window.showsFocus
	switch c.kind {
	case layout.KindSwitch:
		brush.Switch(on.Canvas, c.part.On, c.touch(), focused)
	case layout.KindButton:
		color := brush.Button(on.Canvas, c.part.Button.Style, c.touch(), focused)
		on.write(c.caption, on.Bounds(), c.window.fonts().handles[c.part.Font], color, caption)
	default:
		on.Fill(on.Bounds(), brush.Palette.Card)
		on.write(c.caption, on.Bounds(), c.window.fonts().handles[c.part.Font], brush.Palette.Ink(c.part.Ink), paragraph)
	}
}

func accessKeysOff(title string) string { return strings.ReplaceAll(title, "&", "&&") }
