//go:build windows

package windows

import (
	"fmt"
	"image"
	"testing"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

func crowdedState() tray.State {
	crowded := accessState
	crowded.Access = nil
	for index := range 12 {
		crowded.Access = append(crowded.Access, tray.Access{ID: fmt.Sprint(index), Name: fmt.Sprintf("Browser %d", index+1)})
	}
	return crowded
}

func at(x, y int) image.Rectangle { return image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x, y)} }

func (a *app) moveToMonitor(window *pageWindow, dpi int) (suggested image.Rectangle) {
	a.visit(func() {
		wanted := point{x: 1, y: 1}
		answered := call(sendMessage, window.handle, wmGetScaledSize, uintptr(dpi), uintptr(unsafe.Pointer(&wanted)))
		if answered == 0 {
			a.t.Error("the window leaves its new size to Windows")
		}
		corner := image.Pt(20, 10)
		suggested = image.Rectangle{Min: corner, Max: corner.Add(image.Pt(int(wanted.x), int(wanted.y)))}
		area := toRect(suggested)
		call(sendMessage, window.handle, wmDpiChanged, pack(dpi, dpi), uintptr(unsafe.Pointer(&area)))
	})
	return suggested
}

func TestMovingToASharperMonitorScalesTheWindow(t *testing.T) {
	a := open(t, false, readyState)
	home := a.tray.views.home
	for _, dpi := range []int{144, 120, 96} {
		suggested := a.moveToMonitor(home, dpi)
		a.visit(func() {
			if got := frameOf(home.handle); got != suggested {
				t.Errorf("at %d dpi the window is at %v, Windows was told %v", dpi, got, suggested)
			}
			if got := home.plan.Size.X; got != 420*dpi/96 || home.fonts() != home.appearance.at(scaleFor(dpi)).fonts {
				t.Errorf("at %d dpi the page is %d pixels wide", dpi, got)
			}
		})
	}
}

func TestTheWindowGrowsDownAndStaysOnTheScreen(t *testing.T) {
	a := open(t, false, readyState)
	home := a.tray.views.home
	var room, before, after image.Rectangle
	a.visit(func() {
		room = workAreaAround(home.handle)
		before = frameOf(home.handle)
	})
	a.tray.Update(askingState)
	expectContent(t, a.home(), "button Connect")
	a.visit(func() { after = frameOf(home.handle) })
	if after.Min != before.Min || after.Dy() <= before.Dy() {
		t.Errorf("the window went from %v to %v", before, after)
	}
	a.visit(func() {
		moveTo(home.handle, 0, at(0, room.Max.Y-before.Dy()), keepOrder|keepSize)
	})
	a.tray.Update(readyState)
	expectContent(t, a.home(), "button Open dashboard")
	a.tray.Update(askingState)
	expectContent(t, a.home(), "button Connect")
	a.visit(func() { after = frameOf(home.handle) })
	if after.Max.Y != room.Max.Y {
		t.Errorf("the window ends at %d, the screen at %d", after.Max.Y, room.Max.Y)
	}
}

func TestALongListScrolls(t *testing.T) {
	a := open(t, true, crowdedState())
	a.visit(a.tray.views.ShowSettings)
	settings := a.tray.views.settings
	last := controlIn(t, a.settings(), "button Unpair…, Unpair this PC")
	visible := func() (area image.Rectangle, inside bool) {
		a.visit(func() {
			area = frameOf(last).Sub(clientOrigin(settings.handle))
			inside = area.In(image.Rectangle{Max: clientSize(settings.handle)})
		})
		return area, inside
	}
	if area, inside := visible(); inside {
		t.Fatalf("the last button shows without scrolling: %v", area)
	}
	a.visit(func() {
		if room := workAreaAround(settings.handle); frameOf(settings.handle).Dy() != room.Dy() {
			t.Errorf("the window is %v on a screen of %v", frameOf(settings.handle), room)
		}
		if got := clientSize(settings.handle).X; got != settings.plan.Size.X {
			t.Errorf("the scroll bar leaves %d pixels for a page of %d", got, settings.plan.Size.X)
		}
	})
	call(postMessage, a.settings(), wmMouseWheel, pack(0, -120*40), 0)
	if area, inside := visible(); !inside {
		t.Errorf("the wheel stops at %v", area)
	}
	call(postMessage, a.settings(), wmVerticalScroll, scrolledToTop, 0)
	if _, inside := visible(); inside {
		t.Error("the scroll bar can't go back up")
	}
	a.visit(func() { settings.step(true) })
	if area, inside := visible(); !inside {
		t.Errorf("Shift+Tab goes to a button that isn't shown: %v", area)
	}
	a.visit(func() { settings.scrollTo(0) })
	shorter := accessState
	a.tray.Update(shorter)
	a.settle()
	if area, inside := visible(); !inside {
		t.Errorf("the short list still scrolls: %v", area)
	}
}

func TestAWindowLostWithItsMonitorComesBack(t *testing.T) {
	a := open(t, false, readyState)
	home := a.tray.views.home
	a.visit(func() {
		moveTo(home.handle, 0, at(5000, 4000), keepOrder|keepSize)
	})
	call(sendMessage, a.host, wmDisplayChange, 32, pack(1024, 768))
	a.visit(func() {
		if room := workAreaAround(home.handle); !frameOf(home.handle).In(room) {
			t.Errorf("the window is at %v, the screen ends at %v", frameOf(home.handle), room)
		}
	})
}

func TestAMinimizedWindowCatchesUp(t *testing.T) {
	const minimize, restore = 6, 9
	a := open(t, false, readyState)
	home := a.tray.views.home
	a.visit(func() { call(showWindow, home.handle, minimize) })
	a.tray.Update(askingState)
	expectContent(t, a.home(), "button Connect")
	a.visit(func() { call(showWindow, home.handle, restore) })
	a.visit(func() {
		if got := clientSize(home.handle); got != home.plan.Size {
			t.Errorf("the window has room for %v, the page takes %v", got, home.plan.Size)
		}
	})
}
