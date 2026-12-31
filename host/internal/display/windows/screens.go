//go:build windows

package windows

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/display/matching"
)

const remoteSession = 0x1000

var (
	getSystemMetrics = user32.NewProc("GetSystemMetrics")

	errNoSavedMode = errors.New("Windows has no saved resolution for the display")
	errNoModes     = errors.New("Windows lists no resolutions for the display")
)

type Screens struct{}

var _ matching.System = Screens{}

func (Screens) Shared() (matching.Screen, float64, error) {
	if err := checkSession(); err != nil {
		return matching.Screen{}, 0, err
	}
	shown, err := Primary()
	if err != nil {
		return matching.Screen{}, 0, err
	}
	return matching.Screen{Device: shown.Device, Monitor: monitorOf(shown.Device)}, shown.Scale, nil
}

func (Screens) Current(screen matching.Screen) (matching.Mode, error) {
	if err := checkSession(); err != nil {
		return matching.Mode{}, err
	}
	mode, found := readMode(screen.Device, currentSettings)
	if !found || monitorOf(screen.Device) != screen.Monitor {
		return matching.Mode{}, fmt.Errorf("%w: %s isn't connected", matching.ErrAway, screen.Device)
	}
	return mode, nil
}

func (Screens) Saved(screen matching.Screen) (matching.Mode, error) {
	mode, found := readMode(screen.Device, savedSettings)
	if !found {
		return matching.Mode{}, errNoSavedMode
	}
	return mode, nil
}

func (Screens) Modes(screen matching.Screen) ([]matching.Mode, error) {
	var modes []matching.Mode
	for index := uint32(0); ; index++ {
		mode, found := readMode(screen.Device, index)
		if !found {
			break
		}
		modes = append(modes, mode)
	}
	if len(modes) == 0 {
		return nil, errNoModes
	}
	return modes, nil
}

func (Screens) Check(screen matching.Screen, mode matching.Mode) error {
	return applyMode(screen.Device, mode, onlyTest)
}

func (Screens) Show(screen matching.Screen, mode matching.Mode) error {
	return applyMode(screen.Device, mode, dynamically)
}

func (s Screens) PutBack(screen matching.Screen, mode matching.Mode) error {
	if saved, err := s.Saved(screen); err == nil && saved.LooksLike(mode) {
		if err := applySaved(screen.Device); err == nil {
			if now, err := s.Current(screen); err == nil && now.LooksLike(mode) {
				return nil
			}
		}
	}
	return applyMode(screen.Device, mode, dynamically)
}

func checkSession() error {
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil {
		return fmt.Errorf("find this sign-in session: %w", err)
	}
	remote, _, _ := getSystemMetrics.Call(remoteSession)
	if remote != 0 || session != windows.WTSGetActiveConsoleSessionId() {
		return fmt.Errorf("%w: another account or a remote desktop is using it", matching.ErrAway)
	}
	return nil
}
