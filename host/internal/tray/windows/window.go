//go:build windows

package windows

import (
	"image"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/draw"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
)

const (
	windowClassName = "OpenDesk.Window"

	styleCaption        = 0x00c00000
	styleSystemMenu     = 0x00080000
	styleMinimize       = 0x00020000
	stylePopup          = 0x80000000
	styleClipsChildren  = 0x02000000
	extendedDialogFrame = 0x00000001

	pageStyle     = styleCaption | styleSystemMenu | styleMinimize | styleClipsChildren
	questionStyle = stylePopup | styleCaption | styleSystemMenu | styleClipsChildren
)

var registerWindows = classRegistration(windowClassName)

type purpose struct {
	title           string
	style, extended uint32
	arrange         func(layout.Grid) layout.Plan
	press           func(chosen panel.Command, payload string)
	close           func()
	closesOnEscape  bool
	isQuestion      bool
}

type window struct {
	purpose
	appearance *appearance
	handle     uintptr
	scale      layout.Scale
	plan       layout.Plan
	controls   []*control
	awaiting   identity

	active     bool
	minimized  bool
	showsFocus bool
	scroll     int
	wheelRest  int
}

func newWindow(shared *appearance, reason purpose, owner uintptr) (*window, error) {
	if err := registerWindows(); err != nil {
		return nil, err
	}
	handle, err := blueprint{
		class: windowClassName, title: reason.title, style: reason.style, extended: reason.extended, parent: owner,
	}.build()
	if err != nil {
		return nil, err
	}
	made := &window{
		appearance: shared, purpose: reason, handle: handle, scale: scaleOf(handle), showsFocus: alwaysShowsFocus(),
	}
	receivers.Store(handle, made)
	made.dress()
	return made, nil
}

func (w *window) destroy() { call(destroyWindow, w.handle) }

func (w *window) fonts() *fontSet { return w.appearance.at(w.scale).fonts }

func (w *window) brush() draw.Brush { return w.appearance.brush(w.scale) }

func (w *window) ground() raster.Color {
	if w.isQuestion {
		return w.appearance.palette.Card
	}
	return w.appearance.palette.Background
}

func (w *window) receive(handle uintptr, id uint32, wParam, lParam uintptr) uintptr {
	switch id {
	case wmPaint, wmPrintClient:
		answerPaint(handle, id, wParam, w.draw)
	case wmEraseBackground:
		return 1
	case wmControlColorEdit, wmControlColorStatic:
		return w.colorEdit(wParam)
	case wmCommand:
		w.notified(high(wParam), lParam)
	case wmActivate:
		w.activated(low(wParam) != 0 && high(wParam) == 0)
	case wmLeftButtonDown:
		w.clicked(image.Pt(signedLow(lParam), signedHigh(lParam)))
	case wmMouseWheel:
		w.wheel(signedHigh(wParam))
	case wmVerticalScroll:
		w.scrollBarMoved(low(wParam))
	case wmSize:
		w.resized(wParam == sizeMinimized)
	case wmGetScaledSize:
		w.answerScaledSize(scaleFor(int(wParam)), lParam)
		return 1
	case wmDpiChanged:
		w.rescaled(scaleFor(high(wParam)), lParam)
	case wmClose:
		w.close()
	default:
		return call(defWindowProc, handle, uintptr(id), wParam, lParam)
	}
	return 0
}

func (w *window) draw(on *sheet) {
	field := w.field()
	w.brush().Backdrop(on.Canvas, draw.Backdrop{
		Parts: w.plan.Parts, Ground: w.ground(), Scroll: w.scroll, Typing: field != nil && field.hasFocus(),
	})
}

func (w *window) refresh() {
	w.plan = w.arrange(w.appearance.grid(w.scale))
	w.populate()
	w.fit()
	w.refocus()
}

func (w *window) restyle() {
	w.dress()
	repaintTitleBar(w.handle, w.active)
	w.refresh()
}

func (w *window) dress() {
	look := w.appearance.at(w.scale)
	call(sendMessage, w.handle, wmSetIcon, 0, look.smallIcon)
	call(sendMessage, w.handle, wmSetIcon, 1, look.bigIcon)
	dressTitleBar(w.handle, w.appearance.theme, w.ground(), w.active)
	dressScrollBar(w.handle, w.appearance.theme)
}
