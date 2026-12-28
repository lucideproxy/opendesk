//go:build windows

package windows

import (
	"image"
	"slices"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
)

const brushOfColor = 18

func (w *window) populate() {
	before, hadField := w.controls, w.field() != nil
	counted := make(map[identity]int)
	w.controls = nil
	for _, part := range w.plan.Parts {
		if !part.Kind.IsControl() {
			continue
		}
		key := identity{kind: part.Kind, command: part.Button.Command}
		counted[key]++
		key.number = counted[key]
		if shown := w.reuse(&before, key, part); shown != nil {
			w.controls = append(w.controls, shown)
		}
	}
	for _, gone := range before {
		w.takeFocusFrom(gone)
		gone.destroy()
	}
	if field := w.field(); field != nil && !hadField {
		w.awaiting = field.identity
	}
}

func (w *window) reuse(before *[]*control, key identity, part layout.Part) *control {
	at := slices.IndexFunc(*before, func(c *control) bool { return c.identity == key })
	if at < 0 {
		made, err := newControl(w, key, part)
		if err != nil {
			return nil
		}
		made.adopt(part)
		return made
	}
	kept := (*before)[at]
	*before = slices.Delete(*before, at, at+1)
	if part.Button.Disabled {
		w.takeFocusFrom(kept)
	}
	kept.adopt(part)
	return kept
}

func (w *window) placeControls() {
	above, ring := uintptr(0), w.brush().RingRoom()
	for _, shown := range w.controls {
		area := shown.part.Area.Sub(image.Pt(0, w.scroll))
		if shown.kind == layout.KindButton || shown.kind == layout.KindSwitch {
			area = area.Inset(-ring)
		}
		moveTo(shown.handle, above, area, keepPicture|dropPicture)
		above = shown.handle
	}
	redraw(w.handle, 0)
}

func (w *window) find(matches func(*control) bool) *control {
	if at := slices.IndexFunc(w.controls, matches); at >= 0 {
		return w.controls[at]
	}
	return nil
}

func (w *window) field() *control {
	return w.find(func(c *control) bool { return c.kind == layout.KindField })
}

func (w *window) focused() *control {
	handle := call(getFocus)
	return w.find(func(c *control) bool { return c.handle == handle })
}

func (w *window) notified(code int, from uintptr) {
	source := w.find(func(c *control) bool { return c.handle == from })
	switch {
	case source == nil:
	case code == buttonClicked && source.canPress():
		w.trigger(source)
	case code == editChanged:
		source.noticeBlank()
	case code == editTakesFocus || code == editLosesFocus:
		redraw(w.handle, 0)
	}
}

func (w *window) trigger(source *control) {
	chosen, payload := source.part.Button, source.part.Button.Payload
	if field := w.field(); chosen.Submits && field != nil {
		payload = textOf(field.handle)
	}
	if chosen.Feedback != "" {
		source.caption = chosen.Feedback
		source.rename(chosen.Feedback)
	}
	w.press(chosen.Command, payload)
}

func (w *window) clicked(at image.Point) {
	field := w.field()
	if field == nil {
		return
	}
	at.Y += w.scroll
	if slices.ContainsFunc(w.plan.Parts, func(part layout.Part) bool {
		return part.Kind == layout.KindBox && at.In(part.Area) && field.part.Area.In(part.Area)
	}) {
		call(setFocus, field.handle)
	}
}

func (w *window) colorEdit(dc uintptr) uintptr {
	palette := w.appearance.palette
	call(setTextColor, dc, systemColor(palette.Ink(look.InkText)))
	call(setBackgroundColor, dc, systemColor(palette.Box))
	call(setBrushColor, dc, systemColor(palette.Box))
	return call(getStockObject, brushOfColor)
}
