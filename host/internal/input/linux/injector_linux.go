package linux

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"sync"

	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"

	"github.com/lucideproxy/opendesk/host/internal/input"
	"github.com/lucideproxy/opendesk/host/internal/x11"
)

var errClosed = errors.New("the X11 injector is closed")

type injector struct {
	mu               sync.Mutex
	display          *x11.Display
	held             []press
	scrollX, scrollY float64
	typing           context.Context
	stopTyping       context.CancelFunc
}

var _ input.Interruptible = (*injector)(nil)

type press struct{ kind, detail byte }

func New() (input.Injector, error) {
	display, err := x11.Open()
	if err != nil {
		return nil, err
	}
	if err := xtest.Init(display.Conn); err != nil {
		display.Close()
		return nil, fmt.Errorf("%w: enable XTEST: %w", input.ErrPermission, err)
	}
	if _, err := exec.LookPath("xdotool"); err != nil {
		display.Close()
		return nil, fmt.Errorf("find xdotool for text input: %w", err)
	}
	typing, stopTyping := context.WithCancel(context.Background())
	return &injector{display: display, typing: typing, stopTyping: stopTyping}, nil
}

func (i *injector) send(kind, detail byte, x, y int16) error {
	err := xtest.FakeInputChecked(i.display.Conn, kind, detail, 0, i.display.Root, x, y, 0).Check()
	if err != nil {
		return fmt.Errorf("%w: send an XTEST event: %w", input.ErrPermission, err)
	}
	return nil
}

func (i *injector) Button(button input.Button, down bool) error {
	buttons := [...]byte{1, 2, 3, 8, 9}
	if button < 0 || int(button) >= len(buttons) {
		return errors.New("unknown mouse button")
	}
	return i.change(press{xproto.ButtonPress, buttons[button]}, down)
}

func (i *injector) Key(code string, down bool) error {
	const firstKeycode = 8
	number, ok := evdev[code]
	if !ok {
		return errors.New("unknown physical key")
	}
	return i.change(press{xproto.KeyPress, number + firstKeycode}, down)
}

func (i *injector) change(event press, down bool) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.display == nil {
		return errClosed
	}
	index := slices.Index(i.held, event)
	if down {
		if err := i.send(event.kind, event.detail, 0, 0); err != nil {
			return err
		}
		if index < 0 {
			i.held = append(i.held, event)
		}
	} else if index >= 0 {
		if err := i.release(event); err != nil {
			return err
		}
		i.held = slices.Delete(i.held, index, index+1)
	}
	return nil
}

func (i *injector) release(event press) error {
	kind := byte(xproto.ButtonRelease)
	if event.kind == xproto.KeyPress {
		kind = xproto.KeyRelease
	}
	return i.send(kind, event.detail, 0, 0)
}

func (i *injector) Close() error {
	i.stopTyping()
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.display == nil {
		return nil
	}
	var err error
	for _, event := range slices.Backward(i.held) {
		err = errors.Join(err, i.release(event))
	}
	i.display.Close()
	i.display, i.held = nil, nil
	return err
}
