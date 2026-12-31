package linux

import (
	"errors"
	"fmt"
	"math"

	"github.com/jezek/xgb/xproto"
)

func (i *injector) MoveTo(x, y float64) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.display == nil {
		return errClosed
	}
	if !(x >= 0 && x <= 1 && y >= 0 && y <= 1) {
		return errors.New("invalid pointer position")
	}
	size, err := i.display.Size()
	if err != nil {
		return err
	}
	return i.move(int(x*float64(size.Width)), int(y*float64(size.Height)), size.Width, size.Height)
}

func (i *injector) MoveBy(dx, dy int) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.display == nil {
		return errClosed
	}
	size, err := i.display.Size()
	if err != nil {
		return err
	}
	p, err := xproto.QueryPointer(i.display.Conn, i.display.Root).Reply()
	if err != nil {
		return fmt.Errorf("find the X11 pointer: %w", err)
	}
	return i.move(int(p.RootX)+dx, int(p.RootY)+dy, size.Width, size.Height)
}

func (i *injector) move(x, y, width, height int) error {
	px, py := int16(min(max(x, 0), width-1)), int16(min(max(y, 0), height-1))
	return i.send(xproto.MotionNotify, 0, px, py)
}

func (i *injector) Wheel(dx, dy float64) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.display == nil {
		return errClosed
	}
	if math.IsNaN(dx) || math.IsNaN(dy) || math.IsInf(dx, 0) || math.IsInf(dy, 0) {
		return errors.New("invalid wheel delta")
	}
	if err := i.scroll(&i.scrollY, dy, 4, 5); err != nil {
		return err
	}
	return i.scroll(&i.scrollX, dx, 6, 7)
}

func (i *injector) scroll(remainder *float64, pixels float64, negative, positive byte) error {
	const pixelsPerNotch, maxNotches = 100, 16
	whole, fraction := math.Modf(*remainder + pixels/pixelsPerNotch)
	*remainder = fraction
	button := positive
	if whole < 0 {
		button = negative
	}
	for range int(min(math.Abs(whole), maxNotches)) {
		if err := i.send(xproto.ButtonPress, button, 0, 0); err != nil {
			return err
		}
		if err := i.send(xproto.ButtonRelease, button, 0, 0); err != nil {
			return err
		}
	}
	return nil
}
