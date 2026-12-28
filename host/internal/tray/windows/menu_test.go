//go:build windows

package windows

import (
	"fmt"
	"slices"
	"testing"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"golang.org/x/sys/windows"
)

const (
	byPosition = 0x0400
	keyDown    = 0x28
	keyUpward  = 0x26
)

var (
	getMenuItemCount   = user32.NewProc("GetMenuItemCount")
	getMenuString      = user32.NewProc("GetMenuStringW")
	getMenuState       = user32.NewProc("GetMenuState")
	getMenuDefaultItem = user32.NewProc("GetMenuDefaultItem")
)

func itemsOf(menu uintptr) (items []string) {
	chosen := call(getMenuDefaultItem, menu, 1, 0)
	for index := range call(getMenuItemCount, menu) {
		title := make([]uint16, 128)
		call(getMenuString, menu, index, uintptr(unsafe.Pointer(unsafe.SliceData(title))), uintptr(len(title)), byPosition)
		shown, state := windows.UTF16ToString(title), call(getMenuState, menu, index, byPosition)
		switch {
		case state&itemSeparator != 0:
			shown = "-"
		case state&itemDisabled != 0:
			shown = fmt.Sprintf("(%s)", shown)
		case index == chosen:
			shown = "*" + shown
		}
		items = append(items, shown)
	}
	return items
}

func TestTheMenuLooksLikeOtherMenus(t *testing.T) {
	menu := buildMenu(panel.Menu(tray.State{Status: tray.StatusConnected, ViewerName: "Tom & Ann"}, nil))
	defer call(destroyMenu, menu)
	want := []string{"(Tom && Ann is connected)", "Disconnect", "-", "*Open OpenDesk", "Settings…", "-", "Quit OpenDesk"}
	if got := itemsOf(menu); !slices.Equal(got, want) {
		t.Errorf("menu %q, want %q", got, want)
	}
}

func TestTheIconOpensTheWindowAndTheMenu(t *testing.T) {
	a := open(t, true, readyState)
	call(postMessage, a.host, statusMessage, pack(10, 10), pack(notifySelect, statusIconID))
	a.expectVisible(mainTitle, true)

	call(postMessage, a.host, statusMessage, pack(40, 40), pack(wmContextMenu, statusIconID))
	eventually(t, "the menu opens", func() bool { return threadOf(t, a.host).menu != 0 })
	pressKey(a.host, keyUpward)
	pressKey(a.host, keyReturn)
	a.Expect(t, "quit")
	if threadOf(t, a.host).menu != 0 {
		t.Error("the menu stays open")
	}
}

func TestQuittingClosesAnOpenMenu(t *testing.T) {
	a := open(t, true, readyState)
	call(postMessage, a.host, statusMessage, pack(40, 40), pack(wmContextMenu, statusIconID))
	eventually(t, "the menu opens", func() bool { return threadOf(t, a.host).menu != 0 })
	a.end()
	a.Expect(t)
}
