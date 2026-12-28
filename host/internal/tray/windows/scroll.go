//go:build windows

package windows

import (
	"image"
	"unsafe"
)

const (
	lineUp          = 0
	lineDown        = 1
	pageUp          = 2
	pageDown        = 3
	thumbReleased   = 4
	thumbMoving     = 5
	scrolledToTop   = 6
	scrolledToEnd   = 7
	scrollRange     = 0x0001 | 0x0002 | 0x0004
	scrollTracking  = 0x0010
	wheelStep       = 120
	wheelWholePage  = 0xffffffff
	readWheelLines  = 0x0068
	usualWheelLines = 3
	lineHeight      = 24
	scrollMargin    = 16
)

var scrollKeys = map[uintptr]int{
	0x21: pageUp, 0x22: pageDown, 0x23: scrolledToEnd, 0x24: scrolledToTop, 0x26: lineUp, 0x28: lineDown,
}

func (w *window) scrollTo(position int) {
	visible := clientSize(w.handle).Y
	w.scroll = max(0, min(position, w.plan.Size.Y-visible))
	bar := scrollInfo{
		size: uint32(unsafe.Sizeof(scrollInfo{})), mask: scrollRange,
		most: int32(w.plan.Size.Y - 1), page: uint32(visible), position: int32(w.scroll),
	}
	if w.plan.Size.Y > visible {
		call(setScrollInfo, w.handle, verticalBar, uintptr(unsafe.Pointer(&bar)), 1)
	}
	w.placeControls()
}

func (w *window) scrollBarMoved(action int) {
	page, line := clientSize(w.handle).Y, w.scale.Pixels(lineHeight)
	switch action {
	case lineUp:
		w.scrollTo(w.scroll - line)
	case lineDown:
		w.scrollTo(w.scroll + line)
	case pageUp:
		w.scrollTo(w.scroll - page + line)
	case pageDown:
		w.scrollTo(w.scroll + page - line)
	case scrolledToTop:
		w.scrollTo(0)
	case scrolledToEnd:
		w.scrollTo(w.plan.Size.Y)
	case thumbReleased, thumbMoving:
		bar := scrollInfo{size: uint32(unsafe.Sizeof(scrollInfo{})), mask: scrollTracking}
		call(getScrollInfo, w.handle, verticalBar, uintptr(unsafe.Pointer(&bar)))
		w.scrollTo(int(bar.tracking))
	}
}

func (w *window) scrollsWith(key uintptr) bool {
	action, found := scrollKeys[key]
	focused := w.focused()
	if !found || w.plan.Size.Y <= clientSize(w.handle).Y || focused != nil && focused.isEdit() {
		return false
	}
	w.scrollBarMoved(action)
	return true
}

func (w *window) wheel(turned int) {
	lines := uint32(usualWheelLines)
	call(systemParametersInfo, readWheelLines, 0, uintptr(unsafe.Pointer(&lines)), 0)
	step := int(lines) * w.scale.Pixels(lineHeight)
	if lines == wheelWholePage {
		step = clientSize(w.handle).Y
	}
	w.wheelRest += turned * step
	moved := w.wheelRest / wheelStep
	w.wheelRest -= moved * wheelStep
	w.scrollTo(w.scroll - moved)
}

func (w *window) reveal(area image.Rectangle) {
	margin, visible := w.scale.Pixels(scrollMargin), clientSize(w.handle).Y
	switch {
	case area.Min.Y-margin < w.scroll:
		w.scrollTo(area.Min.Y - margin)
	case area.Max.Y+margin > w.scroll+visible:
		w.scrollTo(area.Max.Y + margin - visible)
	}
}
