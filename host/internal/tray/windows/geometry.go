//go:build windows

package windows

import (
	"image"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
	"golang.org/x/sys/windows"
)

const verticalBar = 1

func (w *window) fit() {
	if w.minimized {
		return
	}
	before, room := frameOf(w.handle), workAreaAround(w.handle)
	size, scrolls := w.outerSize(w.plan.Size, w.scale, room.Dy())
	area := image.Rectangle{Min: before.Min, Max: before.Min.Add(size)}
	if size.Y != before.Dy() {
		area = area.Add(image.Pt(0, min(0, max(room.Max.Y-area.Max.Y, room.Min.Y-area.Min.Y))))
	}
	call(showScrollBar, w.handle, verticalBar, flag(scrolls))
	moveTo(w.handle, 0, area, keepOrder)
	w.scrollTo(w.scroll)
}

func (w *window) outerSize(content image.Point, scale layout.Scale, room int) (outer image.Point, scrolls bool) {
	frame := windows.Rect{Right: int32(content.X), Bottom: int32(content.Y)}
	call(adjustWindowRect, uintptr(unsafe.Pointer(&frame)), uintptr(w.style), 0, uintptr(w.extended), dpiOf(scale))
	outer = fromRect(frame).Size()
	if outer.Y > room {
		outer.X, outer.Y, scrolls = outer.X+systemMetric(metricScrollBarWidth, scale), room, true
	}
	return outer, scrolls
}

func (w *window) centerIn(area image.Rectangle, usualHeight float64) {
	w.moveInside(area.Min)
	taken := frameOf(w.handle).Size()
	taken.Y = max(taken.Y, w.scale.Pixels(usualHeight))
	w.moveInside(area.Min.Add(area.Size().Sub(taken).Div(2)))
}

func (w *window) moveInside(corner image.Point) {
	moveTo(w.handle, 0, image.Rectangle{Min: corner, Max: corner}, keepOrder|keepSize)
	if scale := scaleOf(w.handle); scale != w.scale {
		w.scale = scale
		w.restyle()
	}
	size, room := frameOf(w.handle).Size(), workAreaAround(w.handle)
	corner.X = max(min(corner.X, room.Max.X-size.X), room.Min.X)
	corner.Y = max(min(corner.Y, room.Max.Y-size.Y), room.Min.Y)
	moveTo(w.handle, 0, image.Rectangle{Min: corner, Max: corner}, keepOrder|keepSize)
}

func (w *window) resized(minimized bool) {
	restored := w.minimized && !minimized
	w.minimized = minimized
	if restored {
		w.fit()
	}
}

func (w *window) answerScaledSize(scale layout.Scale, answer uintptr) {
	size, _ := w.outerSize(w.arrange(w.appearance.grid(scale)).Size, scale, workAreaAround(w.handle).Dy())
	**(**point)(unsafe.Pointer(&answer)) = point{x: int32(size.X), y: int32(size.Y)}
}

func (w *window) rescaled(scale layout.Scale, suggested uintptr) {
	w.scale = scale
	moveTo(w.handle, 0, fromRect(**(**windows.Rect)(unsafe.Pointer(&suggested))), keepOrder)
	w.restyle()
}
