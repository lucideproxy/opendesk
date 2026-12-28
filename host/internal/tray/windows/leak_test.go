//go:build windows

package windows

import (
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
	"golang.org/x/sys/windows"
)

const enoughToFillGaps = 2000

var getGuiResources = user32.NewProc("GetGuiResources")

func openHandles() (drawing, window int) {
	process := uintptr(windows.CurrentProcess())
	if drawing = int(call(getGuiResources, process, 0)); drawing > 0 {
		return drawing, int(call(getGuiResources, process, 1))
	}
	return lastPlaceTaken(createCompatibleDC, deleteDC), lastPlaceTaken(createPopupMenu, destroyMenu)
}

func lastPlaceTaken(create, destroy *windows.LazyProc) (last int) {
	made := make([]uintptr, enoughToFillGaps)
	for index := range made {
		made[index] = call(create, 0)
		last = max(last, low(made[index]))
	}
	for _, handle := range made {
		call(destroy, handle)
	}
	return last
}

func TestShowingEveryStateLeavesNoHandlesBehind(t *testing.T) {
	const rounds, tolerance = 5, 20
	a := open(t, false, readyState)
	round := func() {
		for _, sample := range paneltest.Samples() {
			a.tray.Update(sample.State)
			a.visit(func() {
				a.tray.views.ShowSettings()
				a.tray.views.home.fill(sample.Page(words))
				pictureOf(t, a.tray.views.home.window)
				a.tray.status.redraw()
				call(destroyMenu, buildMenu(panel.Menu(sample.State, nil)))
			})
		}
		a.tray.Update(readyState)
	}
	round()
	round()
	var drawing, window, nowDrawing, nowWindow int
	a.visit(func() { drawing, window = openHandles() })
	for range rounds {
		round()
	}
	a.visit(func() { nowDrawing, nowWindow = openHandles() })
	if nowDrawing > drawing+tolerance || nowWindow > window+tolerance {
		t.Errorf("%d drawing and %d window handles became %d and %d", drawing, window, nowDrawing, nowWindow)
	}
}
