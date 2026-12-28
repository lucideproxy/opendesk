//go:build windows

package windows

import (
	"errors"
	"fmt"
	"math"
	"time"
)

const (
	cursorSettle   = 100 * time.Millisecond
	absoluteExtent = 1 << 16
)

func (a area) contains(p point) bool {
	return int(p.x) >= a.x && int(p.x) < a.x+a.width && int(p.y) >= a.y && int(p.y) < a.y+a.height
}

func (a area) clamp(p point) point {
	return point{
		int32(min(max(int(p.x), a.x), a.x+a.width-1)),
		int32(min(max(int(p.y), a.y), a.y+a.height-1)),
	}
}

func (a area) center() point { return point{int32(a.x + a.width/2), int32(a.y + a.height/2)} }

func (a area) at(x, y float64) point {
	offset := func(fraction float64, side int) int {
		return int(min(max(math.Round(fraction*float64(side)), 0), float64(side-1)))
	}
	return point{int32(a.x + offset(x, a.width)), int32(a.y + offset(y, a.height))}
}

func normalize(pixel, origin, side int) int32 {
	return int32((int64(pixel-origin)*absoluteExtent + absoluteExtent/2) / int64(side))
}

func (i *Injector) MoveTo(x, y float64) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if err := i.ready(); err != nil {
		return err
	}
	if math.IsNaN(x) || math.IsNaN(y) {
		return errors.New("move to: position is not a number")
	}
	screen, err := i.system.display()
	if err != nil {
		return fmt.Errorf("move to: %w", err)
	}
	desktop := i.system.desktop()
	if desktop.width <= 0 || desktop.height <= 0 {
		return errors.New("move to: the desktop has no size")
	}
	target := screen.at(x, y)
	err = i.send(mouseEvent(mouseInput{
		dx:    normalize(int(target.x), desktop.x, desktop.width),
		dy:    normalize(int(target.y), desktop.y, desktop.height),
		flags: mouseMove | mouseAbsolute | mouseVirtualDesk,
	}))
	if err != nil {
		return fmt.Errorf("move to: %w", err)
	}
	i.movedToAt = i.system.now()
	return nil
}

func (i *Injector) MoveBy(dx, dy int) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if err := i.ready(); err != nil {
		return err
	}
	if dx == 0 && dy == 0 {
		return nil
	}
	if err := i.bringOnScreen(); err != nil {
		return fmt.Errorf("move by: %w", err)
	}
	if err := i.send(mouseEvent(mouseInput{dx: int32(dx), dy: int32(dy), flags: mouseMove})); err != nil {
		return fmt.Errorf("move by: %w", err)
	}
	i.movedToAt, i.nudgedAt = time.Time{}, i.system.now()
	if err := i.keepOnScreen(); err != nil {
		return fmt.Errorf("move by: %w", err)
	}
	return nil
}

func (i *Injector) strayed() (screen area, at point, outside bool, err error) {
	if screen, err = i.system.display(); err != nil {
		return screen, at, false, err
	}
	if at, err = i.system.cursor(); err != nil {
		return screen, at, false, err
	}
	return screen, at, !screen.contains(at), nil
}

func (i *Injector) keepOnScreen() error {
	screen, at, outside, err := i.strayed()
	if err != nil || !outside {
		return err
	}
	return i.system.setCursor(screen.clamp(at))
}

func (i *Injector) bringOnScreen() error {
	now := i.system.now()
	if now.Sub(i.movedToAt) < cursorSettle {
		return nil
	}
	if now.Sub(i.nudgedAt) < cursorSettle {
		return i.keepOnScreen()
	}
	screen, _, outside, err := i.strayed()
	if err != nil || !outside {
		return err
	}
	return i.system.setCursor(screen.center())
}
