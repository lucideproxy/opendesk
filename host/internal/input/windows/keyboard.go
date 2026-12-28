//go:build windows

package windows

import (
	"errors"
	"fmt"
)

const capsLock = "CapsLock"

type keystroke struct {
	virtualKey uint16
	scanCode   uint16
	extended   bool
}

func (k keystroke) event(down bool) rawInput {
	event := keyboardInput{virtualKey: k.virtualKey, scanCode: k.scanCode}
	if k.virtualKey == 0 {
		event.flags = keyScanCode
	}
	if k.extended {
		event.flags |= keyExtended
	}
	if !down {
		event.flags |= keyRelease
	}
	return keyboardEvent(event)
}

func (i *Injector) Key(code string, down bool) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if err := i.ready(); err != nil {
		return err
	}
	stroke, known := keystrokes[code]
	if !known {
		return fmt.Errorf("key code %q: %w", code, errors.ErrUnsupported)
	}
	id := holdID{key: code}
	var err error
	if down {
		repeat := i.indexOf(id) >= 0
		err = i.press(id, stroke.event(true), stroke.event(false))
		if err == nil && code == capsLock && !repeat {
			i.capsLockChanged = !i.capsLockChanged
		}
	} else {
		err = i.letGo(id)
	}
	if err != nil {
		return fmt.Errorf("key %q: %w", code, err)
	}
	return nil
}
