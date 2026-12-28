//go:build windows

package windows

import (
	"errors"
	"fmt"
	"math"
)

const (
	unitsPerNotch  = 120
	pixelsPerNotch = 100
	maxWheelUnits  = math.MaxInt16
)

func (i *Injector) Wheel(dx, dy float64) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if err := i.ready(); err != nil {
		return err
	}
	if math.IsNaN(dx) || math.IsNaN(dy) || math.IsInf(dx, 0) || math.IsInf(dy, 0) {
		return errors.New("wheel: delta is not finite")
	}
	var events []rawInput
	for _, axis := range []struct {
		remainder *float64
		pixels    float64
		flag      uint32
	}{{&i.wheelRemainderY, -dy, mouseWheel}, {&i.wheelRemainderX, dx, mouseHWheel}} {
		if units := takeWholeUnits(axis.remainder, axis.pixels); units != 0 {
			events = append(events, mouseEvent(mouseInput{data: uint32(units), flags: axis.flag}))
		}
	}
	if len(events) == 0 {
		return nil
	}
	if err := i.bringOnScreen(); err != nil {
		return fmt.Errorf("wheel: %w", err)
	}
	if err := i.send(events...); err != nil {
		return fmt.Errorf("wheel: %w", err)
	}
	return nil
}

func takeWholeUnits(remainder *float64, pixels float64) int32 {
	whole, fraction := math.Modf(*remainder + pixels*unitsPerNotch/pixelsPerNotch)
	*remainder = fraction
	return int32(min(max(whole, -maxWheelUnits), maxWheelUnits))
}
