//go:build windows

package windows

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/input"
)

var (
	errClosed  = errors.New("injector is closed")
	errRefused = errors.New("the input was refused by Windows")
)

type Injector struct {
	mu     sync.Mutex
	system system
	closed bool
	held   []hold

	capsLockChanged bool

	showingPointer bool

	movedToAt time.Time
	nudgedAt  time.Time

	wheelRemainderX float64
	wheelRemainderY float64
}

type hold struct {
	id        holdID
	release   rawInput
	releasing bool
}

type holdID struct {
	key    string
	button input.Button
}

var _ input.Injector = (*Injector)(nil)

func New() (*Injector, error) {
	for _, call := range []interface{ Find() error }{sendInput, getCursorPos, setCursorPos, getSystemMetrics, systemParametersInfo} {
		if err := call.Find(); err != nil {
			return nil, fmt.Errorf("prepare input: %w", err)
		}
	}
	return newInjector(windowsSystem()), nil
}

func newInjector(s system) *Injector {
	showing, err := s.pointer.hold(s)
	if err != nil {
		slog.Warn("the pointer may stay hidden on a computer without a mouse", "error", err)
	}
	return &Injector{system: s, showingPointer: showing}
}

func (i *Injector) ready() error {
	if i.closed {
		return errClosed
	}
	i.held = slices.DeleteFunc(i.held, func(h hold) bool { return h.releasing && i.send(h.release) == nil })
	return nil
}

func (i *Injector) send(events ...rawInput) error {
	sent, err := i.system.send(events)
	if sent == len(events) {
		return nil
	}
	if errno := syscall.Errno(0); errors.As(err, &errno) && errno != 0 {
		return fmt.Errorf("%w: %w", errRefused, err)
	}
	return errRefused
}

func (i *Injector) indexOf(id holdID) int {
	return slices.IndexFunc(i.held, func(h hold) bool { return h.id == id })
}

func (i *Injector) press(id holdID, press, release rawInput) error {
	if err := i.send(press); err != nil {
		return err
	}
	pressed := hold{id: id, release: release}
	if index := i.indexOf(id); index >= 0 {
		i.held[index] = pressed
	} else {
		i.held = append(i.held, pressed)
	}
	return nil
}

func (i *Injector) letGo(id holdID) error {
	index := i.indexOf(id)
	if index < 0 {
		return nil
	}
	if err := i.send(i.held[index].release); err != nil {
		i.held[index].releasing = true
		return err
	}
	i.held = slices.Delete(i.held, index, index+1)
	return nil
}

func (i *Injector) Close() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.closed {
		return nil
	}
	i.closed = true
	var failures []error
	for _, buttons := range []bool{true, false} {
		for _, h := range slices.Backward(i.held) {
			if (h.id.key == "") == buttons {
				failures = append(failures, i.send(h.release))
			}
		}
	}
	i.held = nil
	if i.capsLockChanged {
		stroke := keystrokes[capsLock]
		failures = append(failures, i.send(stroke.event(true), stroke.event(false)))
	}
	if i.showingPointer {
		failures = append(failures, i.system.pointer.release(i.system))
	}
	if err := errors.Join(failures...); err != nil {
		return fmt.Errorf("close input: %w", err)
	}
	return nil
}
