//go:build windows

package windows

import (
	"fmt"
	"sync"
	"unsafe"
)

const (
	metricMousePresent = 19

	getMouseKeysAction = 0x0036
	setMouseKeysAction = 0x0037

	mouseKeysOn             = 0x0001
	mouseKeysAvailable      = 0x0002
	mouseKeysReplaceNumbers = 0x0080

	mouseKeysMaxSpeed       = 40
	mouseKeysTimeToMaxSpeed = 3000
)

var systemParametersInfo = user32.NewProc("SystemParametersInfoW")

type mouseKeys struct {
	size           uint32
	flags          uint32
	maxSpeed       uint32
	timeToMaxSpeed uint32
	ctrlSpeed      uint32
	reserved1      uint32
	reserved2      uint32
}

type pointerKeeper struct {
	mu       sync.Mutex
	users    int
	changed  bool
	previous mouseKeys
}

var sharedPointer pointerKeeper

func (k *pointerKeeper) hold(s system) (held bool, err error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.changed {
		k.users++
		return true, nil
	}
	if s.mousePresent() {
		return false, nil
	}
	previous, err := s.mouseKeys()
	if err != nil || previous.flags&mouseKeysOn != 0 {
		return false, err
	}
	enabled := previous
	enabled.flags = previous.flags&^mouseKeysReplaceNumbers | mouseKeysOn | mouseKeysAvailable
	enabled.maxSpeed, enabled.timeToMaxSpeed = mouseKeysMaxSpeed, mouseKeysTimeToMaxSpeed
	if err := s.setMouseKeys(enabled); err != nil {
		return false, err
	}
	k.previous, k.changed, k.users = previous, true, 1
	return true, nil
}

func (k *pointerKeeper) release(s system) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.users--
	if k.users > 0 {
		return nil
	}
	if err := s.setMouseKeys(k.previous); err != nil {
		return err
	}
	k.changed = false
	return nil
}

func readMouseKeys() (mouseKeys, error) {
	current := mouseKeys{size: uint32(unsafe.Sizeof(mouseKeys{}))}
	done, _, err := systemParametersInfo.Call(getMouseKeysAction, unsafe.Sizeof(current),
		uintptr(unsafe.Pointer(&current)), 0)
	if done == 0 {
		return mouseKeys{}, fmt.Errorf("read Mouse Keys: %w", err)
	}
	return current, nil
}

func writeMouseKeys(wanted mouseKeys) error {
	done, _, err := systemParametersInfo.Call(setMouseKeysAction, unsafe.Sizeof(wanted),
		uintptr(unsafe.Pointer(&wanted)), 0)
	if done == 0 {
		return fmt.Errorf("set Mouse Keys: %w", err)
	}
	return nil
}
