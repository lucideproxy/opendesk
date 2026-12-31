//go:build windows

package windows

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/cursor/shapes"
	displaywindows "github.com/lucideproxy/opendesk/host/internal/display/windows"
	"golang.org/x/sys/windows"
)

type system struct {
	display  func() (displaywindows.Display, error)
	info     func() (cursorInfo, error)
	image    func(handle uintptr) (cursorImage, error)
	arrow    func() (uintptr, error)
	standard func(handle uintptr) bool
}

func windowsSystem() system {
	return system{
		display: displaywindows.Primary, info: readCursorInfo, image: readImage,
		arrow: standardArrow, standard: isStandard,
	}
}

func readCursorInfo() (cursorInfo, error) {
	info := cursorInfo{size: uint32(unsafe.Sizeof(cursorInfo{}))}
	if found, _, err := getCursorInfo.Call(uintptr(unsafe.Pointer(&info))); found == 0 {
		return cursorInfo{}, fmt.Errorf("read the cursor: %w", err)
	}
	return info, nil
}

const failuresUntilArrow = 5

type reading struct {
	system   system
	info     cursorInfo
	scale    float64
	failures int
	checked  cursorCheck
}

func (s system) source() shapes.Source {
	r := &reading{system: s, scale: 1}
	return shapes.Source{
		Display:  r.area,
		Location: r.location,
		Visible:  r.visible,
		Look:     r.look,
		Scale:    shapes.Shrink,
	}
}

func (r *reading) area() (shapes.Area, error) {
	shown, err := r.system.display()
	if err != nil {
		return shapes.Area{}, err
	}
	r.scale = shown.Scale
	return shapes.Area{
		X: float64(shown.X), Y: float64(shown.Y),
		Width: float64(shown.Width), Height: float64(shown.Height),
		PointWidth: float64(shown.Width) / shown.Scale,
	}, nil
}

func (r *reading) location() (shapes.Point, error) {
	info, err := r.system.info()
	switch {
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		r.info.flags = 0
	case err != nil:
		return shapes.Point{}, err
	default:
		r.info = info
	}
	return shapes.Point{X: float64(r.info.screenX), Y: float64(r.info.screenY)}, nil
}

func (r *reading) visible() bool { return r.info.flags&cursorShowing != 0 && r.info.cursor != 0 }

func (r *reading) look(into *shapes.Look) error {
	err := r.draw(r.info.cursor, into)
	if err == nil {
		r.failures = 0
		return nil
	}
	if r.failures++; r.failures < failuresUntilArrow {
		return err
	}
	arrow, err := r.system.arrow()
	if err != nil {
		return err
	}
	return r.draw(arrow, into)
}

func (r *reading) draw(handle uintptr, into *shapes.Look) error {
	image, err := r.system.image(handle)
	if err != nil {
		return err
	}
	scale := fittingScale(image.side(), r.scale, func() bool { return r.checked.check(handle, r.system.standard) })
	return image.look(scale, into)
}
