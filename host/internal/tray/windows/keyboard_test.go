//go:build windows

package windows

import (
	"image"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

var changingState = tray.State{
	MachineName: "Studio PC", Server: paneltest.Server, CanChangeServer: true, Problem: "The server didn't answer.",
}

func TestTabMovesThroughTheControlsAndAround(t *testing.T) {
	a := open(t, false, changingState)
	a.expectFocus("window OpenDesk")
	for _, want := range []string{"button Try again", "button Change server…", "button Try again"} {
		a.press(keyTab)
		a.expectFocus(want)
	}
	a.visit(func() { a.tray.views.home.step(true) })
	a.expectFocus("button Change server…")
	a.press(keySpace)
	a.expectFocus("field " + paneltest.Server)
	for _, want := range []string{"button Connect", "button Cancel", "field " + paneltest.Server} {
		a.press(keyTab)
		a.expectFocus(want)
	}
}

func TestEnterPressesTheFocusedButtonOrThePrimaryOne(t *testing.T) {
	a := open(t, false, changingState)
	a.expectFocus("window OpenDesk")
	a.press(keyReturn)
	a.Expect(t, "pair")
	a.press(keyTab, keyTab, keyReturn)
	a.expectFocus("field " + paneltest.Server)
	a.press(keyTab, keyTab)
	a.expectFocus("button Cancel")
	a.press(keyReturn)
	expectContent(t, a.home(), "button Change server…")
	a.Expect(t)
}

func TestHoldingEnterPressesOnce(t *testing.T) {
	a := open(t, false, changingState)
	a.expectFocus("window OpenDesk")
	for range 3 {
		call(postMessage, a.focus(), wmKeyDown, keyReturn, repeatedKey|1)
	}
	a.settle()
	a.Expect(t)
}

func TestEscapeClosesTheSettingsAndLeavesTheMainWindowOpen(t *testing.T) {
	a := open(t, false, readyState)
	a.expectFocus("window OpenDesk")
	a.press(keyEscape)
	a.visit(a.tray.views.ShowSettings)
	a.expectFocus("window OpenDesk settings")
	a.press(keyEscape)
	a.expectVisible(settingsTitle, false)
	a.expectVisible(mainTitle, true)
}

func TestTheFocusRingWaitsForTheKeyboard(t *testing.T) {
	a := open(t, false, changingState)
	a.visit(func() { a.tray.views.home.showsFocus = false })
	button := controlIn(t, a.home(), "button Try again")
	call(postMessage, button, wmLeftButtonDown, 1, pack(5, 5))
	call(postMessage, button, leftButtonUp, 0, pack(5, 5))
	a.expectFocus("button Try again")
	a.Expect(t, "pair")
	if a.ringShows(button) {
		t.Error("a click shows the ring")
	}
	a.press(keyTab, keyTab)
	a.expectFocus("button Try again")
	if !a.ringShows(button) {
		t.Error("the ring stays hidden after Tab")
	}
}

func (a *app) ringShows(button uintptr) (shows bool) {
	a.visit(func() {
		home := a.tray.views.home
		drawn := pictureOf(a.t, home.window)
		corner := frameOf(button).Min.Sub(clientOrigin(home.handle)).Add(image.Pt(home.scale.Pixels(20), 0))
		shows = drawn.At(corner.X, corner.Y) == home.appearance.palette.Ring
	})
	return shows
}

func TestControlASelectsTheAddress(t *testing.T) {
	a := open(t, false, askingState)
	a.expectFocus("field ")
	a.write("first\x7f\x01second")
	expectContent(t, a.home(), "field second")
}

func TestFocusReturnsToTheWindowsLastControl(t *testing.T) {
	a := open(t, false, changingState)
	a.expectFocus("window OpenDesk")
	a.press(keyTab, keyTab)
	a.expectFocus("button Change server…")
	a.visit(a.tray.views.ShowSettings)
	a.expectFocus("window OpenDesk settings")
	a.press(keyEscape)
	a.visit(func() { a.tray.views.ShowHome(true) })
	a.expectFocus("button Change server…")
}

func TestAButtonThatWaitsGetsTheFocusBack(t *testing.T) {
	a := open(t, false, askingState)
	a.expectFocus("field ")
	a.write("desk.example.com")
	a.press(keyTab, keySpace)
	a.Expect(t, "submit desk.example.com")
	a.expectFocus("window OpenDesk")
	a.answers <- errAddress
	a.expectFocus("button Connect")
}

func TestAClickBesideTheTextFocusesTheField(t *testing.T) {
	a := open(t, false, askingState)
	home := a.tray.views.home
	var beside, outside image.Point
	a.visit(func() {
		call(setFocus, home.handle)
		area := home.field().part.Area
		beside, outside = area.Min.Sub(image.Pt(5, 5)), area.Min.Sub(image.Pt(5, 40))
	})
	call(sendMessage, a.home(), wmLeftButtonDown, 1, pack(outside.X, outside.Y))
	a.expectFocus("window " + mainTitle)
	call(sendMessage, a.home(), wmLeftButtonDown, 1, pack(beside.X, beside.Y))
	a.expectFocus("field ")
}
