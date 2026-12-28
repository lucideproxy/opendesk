//go:build darwin

package darwin

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/input"
)

const (
	cursorSettle = 100 * time.Millisecond
	clickSlop    = 4.0
)

type buttonEvents struct {
	down, up, dragged mouseKind
	number            int
}

var buttons = map[input.Button]buttonEvents{
	input.ButtonLeft:    {leftDown, leftUp, leftDragged, 0},
	input.ButtonRight:   {rightDown, rightUp, rightDragged, 1},
	input.ButtonMiddle:  {otherDown, otherUp, otherDragged, 2},
	input.ButtonBack:    {otherDown, otherUp, otherDragged, 3},
	input.ButtonForward: {otherDown, otherUp, otherDragged, 4},
}

var dragPriority = []input.Button{
	input.ButtonLeft, input.ButtonRight, input.ButtonMiddle, input.ButtonBack, input.ButtonForward,
}

type click struct {
	button input.Button
	at     point
	when   time.Time
	count  int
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
	screen, from, err := i.pointerState()
	if err != nil {
		return fmt.Errorf("move to: %w", err)
	}
	target := screen.clamp(point{screen.origin.x + x*screen.width, screen.origin.y + y*screen.height})
	return i.move(target, int(math.Round(target.x-from.x)), int(math.Round(target.y-from.y)))
}

func (i *Injector) MoveBy(dx, dy int) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if err := i.ready(); err != nil {
		return err
	}
	screen, from, err := i.pointerState()
	if err != nil {
		return fmt.Errorf("move by: %w", err)
	}
	return i.move(screen.clamp(point{from.x + float64(dx), from.y + float64(dy)}), dx, dy)
}

func (d display) clamp(p point) point {
	pixel := 1 / d.scale
	return point{
		min(max(p.x, d.origin.x), d.origin.x+d.width-pixel),
		min(max(p.y, d.origin.y), d.origin.y+d.height-pixel),
	}
}

func (d display) contains(p point) bool {
	return p.x >= d.origin.x && p.x < d.origin.x+d.width &&
		p.y >= d.origin.y && p.y < d.origin.y+d.height
}

func (d display) center() point { return point{d.origin.x + d.width/2, d.origin.y + d.height/2} }

func (i *Injector) pointerState() (display, point, error) {
	screen, err := i.system.sharedDisplay()
	if err != nil {
		return display{}, point{}, err
	}
	from, err := i.pointer()
	if err == nil && !screen.contains(from) {
		from = screen.center()
	}
	return screen, from, err
}

func (i *Injector) pointer() (point, error) {
	if i.system.now().Sub(i.movedAt) < cursorSettle {
		return i.position, nil
	}
	return i.system.cursor()
}

func (i *Injector) pointerOnScreen() (point, error) {
	if _, at, err := i.pointerState(); err == nil {
		return at, nil
	}
	return i.pointer()
}

func (i *Injector) move(target point, deltaX, deltaY int) error {
	moved := mouseEvent{kind: mouseMoved, at: target, deltaX: deltaX, deltaY: deltaY, flags: i.flags()}
	for _, button := range dragPriority {
		if count, held := i.heldButtons[button]; held {
			moved.kind, moved.button, moved.clickCount = buttons[button].dragged, buttons[button].number, count
			break
		}
	}
	return i.postMouse(moved)
}

func (i *Injector) postMouse(m mouseEvent) error {
	event, err := i.source.mouse(m)
	if err := i.post(event, err); err != nil {
		return fmt.Errorf("mouse event: %w", err)
	}
	i.position, i.movedAt = m.at, i.system.now()
	return nil
}

func (i *Injector) Button(button input.Button, down bool) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if !down {
		return i.letGo(func() error { return i.button(button, false) })
	}
	if err := i.ready(); err != nil {
		return err
	}
	return i.button(button, true)
}

func (i *Injector) button(button input.Button, down bool) error {
	events, known := buttons[button]
	if !known {
		return fmt.Errorf("mouse button %d: %w", button, errors.ErrUnsupported)
	}
	count, held := i.heldButtons[button]
	if down == held {
		return nil
	}
	at, err := i.pointerOnScreen()
	if err != nil {
		return fmt.Errorf("mouse button %d: %w", button, err)
	}
	kind := events.up
	if down {
		kind = events.down
		count = i.countClick(button, at)
		i.heldButtons[button] = count
	} else {
		delete(i.heldButtons, button)
	}
	return i.postMouse(mouseEvent{kind: kind, at: at, button: events.number, clickCount: count, flags: i.flags()})
}

func (i *Injector) countClick(button input.Button, at point) int {
	now := i.system.now()
	previous := i.lastClick
	count := 1
	if previous.count > 0 && previous.button == button &&
		now.Sub(previous.when) <= i.system.doubleClickInterval &&
		math.Hypot(at.x-previous.at.x, at.y-previous.at.y) <= clickSlop {
		count = previous.count + 1
	}
	i.lastClick = click{button: button, at: at, when: now, count: count}
	return count
}
