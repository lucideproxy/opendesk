//go:build windows

package windows

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/display/matching"
)

const (
	scaleSettles = 2 * time.Second
	scalePause   = 50 * time.Millisecond
)

var errNoIdentity = errors.New("the display can't be identified, so its scale is left alone")

type scaleReading struct {
	source configSource
	steps  scaleSteps
	dpi    uint32
}

func (Screens) ReadScale(screen matching.Screen) (current matching.Scale, maximum int, err error) {
	read, err := readScale(screen)
	if err != nil {
		return matching.Scale{}, 0, err
	}
	percent, maximum, err := read.percents()
	return matching.Scale{Percent: percent, Step: read.steps.current, Lowest: read.steps.lowest}, maximum, err
}

func (Screens) SetScalePercent(screen matching.Screen, expected matching.Scale, percent int) error {
	return changeScale(expected, percent, func() (scaleReading, error) { return readScale(screen) }, writeStep)
}

func changeScale(expected matching.Scale, percent int, read func() (scaleReading, error), write func(configSource, int32) error) error {
	before, err := read()
	if err != nil {
		return err
	}
	current, _, err := before.percents()
	if err != nil {
		return err
	}
	if before.steps.lowest != expected.Lowest {
		return fmt.Errorf("%w: the recommended scale is changing", matching.ErrAway)
	}
	if current != expected.Percent || before.steps.current != expected.Step {
		return matching.ErrScaleChanged
	}
	step, err := before.steps.stepFor(percent)
	if err != nil {
		return err
	}
	if step == before.steps.current {
		return nil
	}
	if err := write(before.source, step); err != nil {
		return err
	}
	if err := awaitScale(percent, step, read); err != nil {
		return errors.Join(matching.ErrScalePending, err)
	}
	return nil
}

func awaitScale(percent int, step int32, read func() (scaleReading, error)) error {
	for deadline := time.Now().Add(scaleSettles); ; time.Sleep(scalePause) {
		now, err := read()
		current := 0
		if err == nil {
			current, _, err = now.percents()
		}
		if err == nil && current == percent && now.steps.current == step {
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
		return 0, 0, fmt.Errorf("%w: it shows %d dots per inch at %d%%", errors.Join(errOddScale, matching.ErrCustomScale), r.dpi, current)
	}
	return current, maximum, nil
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
