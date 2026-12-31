//go:build windows

package windows

import (
	"errors"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const cursorSettings = `Control Panel\Cursors`

var standardCursors = map[uintptr]standardCursor{
	32512: {"Arrow", "aero_arrow.cur"},
	32513: {"IBeam", ""},
	32514: {"Wait", "aero_busy.ani"},
	32515: {"Crosshair", ""},
	32516: {"UpArrow", "aero_up.cur"},
	32642: {"SizeNWSE", "aero_nwse.cur"},
	32643: {"SizeNESW", "aero_nesw.cur"},
	32644: {"SizeWE", "aero_ew.cur"},
	32645: {"SizeNS", "aero_ns.cur"},
	32646: {"SizeAll", "aero_move.cur"},
	32648: {"No", "aero_unavail.cur"},
	32649: {"Hand", "aero_link.cur"},
	32650: {"AppStarting", "aero_working.ani"},
	32651: {"Help", "aero_helpsel.cur"},
}

func isStandard(handle uintptr) bool {
	for identifier, standard := range standardCursors {
		if shared, _, _ := loadCursor.Call(0, identifier); shared != 0 && shared == handle {
			return keepsDefaultLook(standard)
		}
	}
	return false
}

func keepsDefaultLook(standard standardCursor) bool {
	settings, err := registry.OpenKey(registry.CURRENT_USER, cursorSettings, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer func() { _ = settings.Close() }()
	baseSize, _, err := settings.GetIntegerValue("CursorBaseSize")
	if errors.Is(err, registry.ErrNotExist) {
		baseSize = standardSide
	} else if err != nil {
		return false
	}
	path, _, err := settings.GetStringValue(standard.setting)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return false
	}
	if path, err = registry.ExpandString(path); err != nil {
		return false
	}
	folder, err := windows.GetSystemWindowsDirectory()
	return err == nil && standard.looksDefault(baseSize, path, folder)
}
