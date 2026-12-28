//go:build windows

package windows

import (
	"image"
	"reflect"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
)

const (
	usualPageHeight = 560
	cascade         = 32
)

type pageWindow struct {
	*window
	content panel.Page
	filled  bool
	opened  bool
}

func newPageWindow(shared *appearance, title string, isMain bool, press func(panel.Command, string)) (*pageWindow, error) {
	made := &pageWindow{}
	opened, err := newWindow(shared, purpose{
		title: title, style: pageStyle, closesOnEscape: !isMain, press: press,
		arrange: func(grid layout.Grid) layout.Plan { return layout.Page(made.content, grid) },
		close:   func() { call(showWindow, made.handle, hidden) },
	}, 0)
	if err != nil {
		return nil, err
	}
	made.window = opened
	return made, nil
}

func (p *pageWindow) fill(content panel.Page) {
	if p.filled && reflect.DeepEqual(p.content, content) {
		return
	}
	p.content, p.filled = content, true
	p.refresh()
}

func (p *pageWindow) show(takeFocus bool, over image.Rectangle) {
	if !isVisible(p.handle) {
		p.comeInto(over)
	}
	if !takeFocus {
		call(showWindow, p.handle, shownInactive)
		return
	}
	call(showWindow, p.handle, shownRestored)
	call(setForegroundWindow, p.handle)
}

func (p *pageWindow) comeInto(area image.Rectangle) {
	if p.opened {
		p.moveInside(frameOf(p.handle).Min)
	} else {
		p.opened = true
		p.centerIn(area, usualPageHeight)
	}
}
