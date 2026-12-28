//go:build darwin

package darwin

/*
#include <ApplicationServices/ApplicationServices.h>
#include <IOKit/hidsystem/IOLLEvent.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"slices"
)

var modifierFlags = map[string]uint64{
	"ShiftLeft":    C.kCGEventFlagMaskShift | C.NX_DEVICELSHIFTKEYMASK,
	"ShiftRight":   C.kCGEventFlagMaskShift | C.NX_DEVICERSHIFTKEYMASK,
	"ControlLeft":  C.kCGEventFlagMaskControl | C.NX_DEVICELCTLKEYMASK,
	"ControlRight": C.kCGEventFlagMaskControl | C.NX_DEVICERCTLKEYMASK,
	"AltLeft":      C.kCGEventFlagMaskAlternate | C.NX_DEVICELALTKEYMASK,
	"AltRight":     C.kCGEventFlagMaskAlternate | C.NX_DEVICERALTKEYMASK,
	"MetaLeft":     C.kCGEventFlagMaskCommand | C.NX_DEVICELCMDKEYMASK,
	"MetaRight":    C.kCGEventFlagMaskCommand | C.NX_DEVICERCMDKEYMASK,
	"Fn":           C.kCGEventFlagMaskSecondaryFn,
}

const capsLockFlag uint64 = C.kCGEventFlagMaskAlphaShift

func (i *Injector) Key(code string, down bool) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if !down {
		return i.letGo(func() error { return i.key(code, false) })
	}
	if err := i.ready(); err != nil {
		return err
	}
	return i.key(code, true)
}

func (i *Injector) key(code string, down bool) error {
	virtualKey, isKeyboard := virtualKeys[code]
	mediaKey, isMedia := mediaKeys[code]
	if !isKeyboard && !isMedia {
		return fmt.Errorf("key code %q: %w", code, errors.ErrUnsupported)
	}

	index := slices.Index(i.heldKeys, code)
	held := index >= 0
	if !down && !held {
		return nil
	}
	repeat := down && held
	switch {
	case !down:
		i.heldKeys = slices.Delete(i.heldKeys, index, index+1)
	case !held:
		i.heldKeys = append(i.heldKeys, code)
		if code == "CapsLock" {
			i.capsLock = !i.capsLock
		}
	}

	var event eventRef
	var err error
	if isMedia {
		event, err = mediaKeyEvent(mediaKey, down, repeat)
	} else {
		_, isModifier := modifierFlags[code]
		event, err = i.source.keyboard(virtualKey, down, repeat, i.flags(), isModifier)
	}
	if err := i.post(event, err); err != nil {
		return fmt.Errorf("key %q: %w", code, err)
	}
	return nil
}

func (i *Injector) Text(text string) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if err := i.ready(); err != nil {
		return err
	}
	for _, units := range textChunks(text) {
		for _, down := range []bool{true, false} {
			if err := i.post(i.source.text(units, down)); err != nil {
				return fmt.Errorf("text: %w", err)
			}
		}
	}
	return nil
}

func (i *Injector) flags() uint64 {
	var flags uint64
	if i.capsLock {
		flags = capsLockFlag
	}
	for _, code := range i.heldKeys {
		flags |= modifierFlags[code]
	}
	return flags
}
