//go:build windows

package windows

import (
	"image"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

const (
	itemDisabled  = 0x0001 | 0x0002
	itemSeparator = 0x0800

	menuReturnsChoice = 0x0100
	menuSilent        = 0x0080
	menuBothButtons   = 0x0002
	menuOpensLeft     = 0x0008
)

func pickFromMenu(window uintptr, items []panel.Item, at image.Point) (chosen panel.Command, picked bool) {
	menu := buildMenu(items)
	defer func() { call(destroyMenu, menu) }()
	flags := uintptr(menuReturnsChoice | menuSilent | menuBothButtons)
	if systemMetric(metricMenusOpenLeft, 1) != 0 {
		flags |= menuOpensLeft
	}
	call(setForegroundWindow, window)
	number := int(call(trackPopupMenu, menu, flags, uintptr(at.X), uintptr(at.Y), window, 0))
	call(postMessage, window, wmNull, 0, 0)
	if number < 1 || number > len(items) {
		return panel.CommandNone, false
	}
	return items[number-1].Command, true
}

func buildMenu(items []panel.Item) (menu uintptr) {
	menu = call(createPopupMenu)
	for index, item := range items {
		flags, number := uintptr(0), uintptr(index+1)
		switch {
		case item.Separator:
			flags = itemSeparator
		case item.Command == panel.CommandNone:
			flags = itemDisabled
		}
		call(appendMenu, menu, flags, number, uintptr(unsafe.Pointer(wide(accessKeysOff(item.Title)))))
		if item.Command == panel.CommandShowHome {
			call(setDefaultItem, menu, number, 0)
		}
	}
	return menu
}
