//go:build windows

package windows

import (
	"errors"
	"fmt"
	"slices"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/display/matching"
)

const (
	scaleSettles = 2 * time.Second
	scalePause   = 50 * time.Millisecond
)

var (
	scalePercents = [...]int{100, 125, 150, 175, 200, 225, 250, 300, 350, 400, 450, 500}

	errNoIdentity   = errors.New("the display can't be identified, so its scale is left alone")
	errOddScale     = errors.New("the display's scale isn't one of the standard sizes")
	errScaleChanged = errors.New("the display's scale was changed by somebody else")
)

type scaleSteps struct {
	lowest, current, highest int32
}

type scaleReading struct {
	source configSource
	steps  scaleSteps
	dpi    uint32
}

func (Screens) ScalePercent(screen matching.Screen) (current, maximum int, err error) {
	read, err := readScale(screen)
	if err != nil {
		return 0, 0, err
	}
	return read.percents()
}

func (Screens) SetScalePercent(screen matching.Screen, expected, percent int) error {
	return changeScale(expected, percent, func() (scaleReading, error) { return readScale(screen) }, writeStep)
}

func changeScale(expected, percent int, read func() (scaleReading, error), write func(configSource, int32) error) error {
	before, err := read()
	if err != nil {
		return err
	}
	current, _, err := before.percents()
	if err != nil {
		return err
	}
	if current != expected {
		return fmt.Errorf("%w: it is %d%%, not %d%%", errScaleChanged, current, expected)
	}
	step, err := before.steps.stepFor(percent)
	if err != nil {
		return err
	}
	if percent == current {
		return nil
	}
	if err := write(before.source, step); err != nil {
		return err
	}
	return awaitScale(percent, read)
}

func awaitScale(percent int, read func() (scaleReading, error)) error {
	for deadline := time.Now().Add(scaleSettles); ; time.Sleep(scalePause) {
		now, err := read()
		current := 0
		if err == nil {
			current, _, err = now.percents()
		}
		if err == nil && current == percent {
			return nil
		}
		if time.Now().Before(deadline) {
			continue
		}
		if err != nil {
			return fmt.Errorf("verify the display's scale after the change: %w", err)
		}
		return fmt.Errorf("the display's scale is %d%% instead of %d%%", current, percent)
	}
}

func (r scaleReading) percents() (current, maximum int, err error) {
	current, maximum, err = r.steps.percents()
	if err != nil {
		return 0, 0, err
	}
	if uint64(r.dpi)*100 != uint64(current)*standardDPI {
		return 0, 0, fmt.Errorf("%w: it shows %d dots per inch at %d%%", errOddScale, r.dpi, current)
	}
	return current, maximum, nil
}

func (s scaleSteps) percents() (current, maximum int, err error) {
	recommended, last := -int64(s.lowest), int64(len(scalePercents)-1)
	if recommended < 0 || recommended > last || s.highest < 0 || recommended+int64(s.highest) > last ||
		s.current < s.lowest || s.current > s.highest {
		return 0, 0, fmt.Errorf("%w: step %d of %d to %d", errOddScale, s.current, s.lowest, s.highest)
	}
	return scalePercents[recommended+int64(s.current)], scalePercents[recommended+int64(s.highest)], nil
}

func (s scaleSteps) stepFor(percent int) (int32, error) {
	_, maximum, err := s.percents()
	if err != nil {
		return 0, err
	}
	index := slices.Index(scalePercents[:], percent)
	if index < 0 || percent > maximum {
		return 0, fmt.Errorf("%w: %d%% isn't offered up to %d%%", errOddScale, percent, maximum)
	}
	return int32(index) + s.lowest, nil
}

func readScale(screen matching.Screen) (scaleReading, error) {
	if screen.Device == "" || screen.Monitor == "" {
		return scaleReading{}, errNoIdentity
	}
	if err := checkSession(); err != nil {
		return scaleReading{}, err
	}
	paths, modes, err := activeConfig()
	if err != nil {
		return scaleReading{}, err
	}
	path, err := pathOf(screen.Device, paths, sourceName)
	if err != nil {
		return scaleReading{}, err
	}
	x, y, err := positionOf(path, modes)
	if err != nil {
		return scaleReading{}, err
	}
	dpi, err := dpiAt(screen.Device, x, y)
	if err != nil {
		return scaleReading{}, err
	}
	steps, err := readSteps(path.source)
	if err != nil {
		return scaleReading{}, err
	}
	if monitorOf(screen.Device) != screen.Monitor {
		return scaleReading{}, fmt.Errorf("%w: %s isn't connected", matching.ErrAway, screen.Device)
	}
	return scaleReading{source: path.source, steps: steps, dpi: dpi}, nil
}

func dpiAt(device string, x, y int32) (uint32, error) {
	const onlyExact = 0
	monitor, _, _ := monitorFromPoint.Call(uintptr(uint32(x))|uintptr(uint32(y))<<32, onlyExact)
	if monitor == 0 {
		return 0, errNoPosition
	}
	info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if found, _, err := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); found == 0 {
		return 0, fmt.Errorf("read the display at %d,%d: %w", x, y, err)
	}
	if name := windows.UTF16ToString(info.device[:]); name != device {
		return 0, fmt.Errorf("%w: %s is where %s was", errNoPosition, name, device)
	}
	var horizontal, vertical uint32
	failure, _, _ := getDpiForMonitor.Call(monitor, effectiveDPI,
		uintptr(unsafe.Pointer(&horizontal)), uintptr(unsafe.Pointer(&vertical)))
	if failure != 0 {
		return 0, fmt.Errorf("read the display's dots per inch: error %#x", uint32(failure))
	}
	if horizontal != vertical {
		return 0, fmt.Errorf("%w: %d by %d dots per inch", errOddScale, horizontal, vertical)
	}
	return horizontal, nil
}
