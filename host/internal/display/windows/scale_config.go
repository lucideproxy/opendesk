//go:build windows

package windows

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/display/matching"
)

const (
	onlyActivePaths  = 0x00000002
	sourceModeKind   = 1
	sourceNameQuery  = 1
	scaleStepsQuery  = -3
	scaleStepRequest = -4
	configAttempts   = 3
)

var (
	displayConfigSizes = user32.NewProc("GetDisplayConfigBufferSizes")
	queryDisplayConfig = user32.NewProc("QueryDisplayConfig")
	getConfigInfo      = user32.NewProc("DisplayConfigGetDeviceInfo")
	setConfigInfo      = user32.NewProc("DisplayConfigSetDeviceInfo")

	errSharedSource = fmt.Errorf("%w: the display is duplicated, so its scale can't be told apart", matching.ErrAway)
	errNoPosition   = errors.New("the display has no position on the desktop")
)

type configSource struct {
	adapter windows.LUID
	id      uint32
}

type configPath struct {
	source       configSource
	sourceMode   uint32
	sourceStatus uint32
	target       [48]byte
	flags        uint32
}

type configMode struct {
	kind          uint32
	id            uint32
	adapter       windows.LUID
	width, height uint32
	pixelFormat   uint32
	x, y          int32
	rest          [28]byte
}

type configHeader struct {
	kind   int32
	size   uint32
	source configSource
}

type configSourceName struct {
	header configHeader
	device [deviceNameLength]uint16
}

type configScale struct {
	header configHeader
	steps  scaleSteps
}

type configScaleRequest struct {
	header configHeader
	step   int32
}

func activeConfig() ([]configPath, []configMode, error) {
	var failure error
	for range configAttempts {
		var pathCount, modeCount uint32
		if err := configResult(displayConfigSizes.Call(onlyActivePaths,
			uintptr(unsafe.Pointer(&pathCount)), uintptr(unsafe.Pointer(&modeCount)))); err != nil {
			return nil, nil, fmt.Errorf("count the active displays: %w", err)
		}
		if pathCount == 0 || modeCount == 0 {
			return nil, nil, fmt.Errorf("%w: no display is active", matching.ErrAway)
		}
		paths, modes := make([]configPath, pathCount), make([]configMode, modeCount)
		failure = configResult(queryDisplayConfig.Call(onlyActivePaths,
			uintptr(unsafe.Pointer(&pathCount)), uintptr(unsafe.Pointer(&paths[0])),
			uintptr(unsafe.Pointer(&modeCount)), uintptr(unsafe.Pointer(&modes[0])), 0))
		if failure == nil {
			return paths[:pathCount], modes[:modeCount], nil
		}
		if !errors.Is(failure, windows.ERROR_INSUFFICIENT_BUFFER) {
			break
		}
	}
	return nil, nil, fmt.Errorf("list the active displays: %w", failure)
}

func pathOf(device string, paths []configPath, nameOf func(configSource) (string, error)) (configPath, error) {
	var found []configPath
	for _, path := range paths {
		name, err := nameOf(path.source)
		if err != nil {
			return configPath{}, err
		}
		if name == device {
			found = append(found, path)
		}
	}
	switch len(found) {
	case 0:
		return configPath{}, fmt.Errorf("%w: %s isn't active", matching.ErrAway, device)
	case 1:
		return found[0], nil
	default:
		return configPath{}, errSharedSource
	}
}

func positionOf(path configPath, modes []configMode) (x, y int32, err error) {
	if uint64(path.sourceMode) >= uint64(len(modes)) {
		return 0, 0, errNoPosition
	}
	mode := modes[path.sourceMode]
	if mode.kind != sourceModeKind || (configSource{adapter: mode.adapter, id: mode.id}) != path.source {
		return 0, 0, errNoPosition
	}
	return mode.x, mode.y, nil
}

func sourceName(source configSource) (string, error) {
	read := configSourceName{header: configHeader{
		kind: sourceNameQuery, size: uint32(unsafe.Sizeof(configSourceName{})), source: source,
	}}
	if err := configResult(getConfigInfo.Call(uintptr(unsafe.Pointer(&read)))); err != nil {
		return "", fmt.Errorf("name an active display: %w", err)
	}
	return windows.UTF16ToString(read.device[:]), nil
}

func readSteps(source configSource) (scaleSteps, error) {
	read := configScale{header: configHeader{
		kind: scaleStepsQuery, size: uint32(unsafe.Sizeof(configScale{})), source: source,
	}}
	if err := configResult(getConfigInfo.Call(uintptr(unsafe.Pointer(&read)))); err != nil {
		return scaleSteps{}, fmt.Errorf("read the display's scale: %w", err)
	}
	return read.steps, nil
}

func writeStep(source configSource, step int32) error {
	wanted := configScaleRequest{header: configHeader{
		kind: scaleStepRequest, size: uint32(unsafe.Sizeof(configScaleRequest{})), source: source,
	}, step: step}
	if err := configResult(setConfigInfo.Call(uintptr(unsafe.Pointer(&wanted)))); err != nil {
		return fmt.Errorf("change the display's scale: %w", err)
	}
	return nil
}

func configResult(answer, _ uintptr, _ error) error {
	if code := syscall.Errno(uint32(answer)); code != 0 {
		return code
	}
	return nil
}
