//go:build darwin

package darwin

import (
	"errors"
	"slices"
	"sync"
	"time"

	displaydarwin "github.com/lucideproxy/opendesk/host/internal/display/darwin"
	"github.com/lucideproxy/opendesk/host/internal/input"
)

var errClosed = errors.New("injector is closed")

type Injector struct {
	mu     sync.Mutex
	system system
	source eventSource
	closed bool

	heldKeys []string
	capsLock bool

	heldButtons map[input.Button]int
	lastClick   click
	position    point
	movedAt     time.Time

	releases []func() error

	scrollRemainderX float64
	scrollRemainderY float64
}

var _ input.Injector = (*Injector)(nil)

func New(shared *displaydarwin.Shared) (*Injector, error) { return newInjector(macSystem(shared)) }

func newInjector(s system) (*Injector, error) {
	if !s.trusted() {
		return nil, input.ErrPermission
	}
	source, err := newEventSource()
	if err != nil {
		return nil, err
	}
	return &Injector{system: s, source: source, heldButtons: map[input.Button]int{}}, nil
}

func (i *Injector) ready() error {
	if i.closed {
		return errClosed
	}
	if !i.system.trusted() {
		return input.ErrPermission
	}
	i.releases = slices.DeleteFunc(i.releases, func(release func() error) bool { return release() == nil })
	return nil
}

func (i *Injector) letGo(release func() error) error {
	err := i.ready()
	if err == nil {
		return release()
	}
	if errors.Is(err, input.ErrPermission) {
		i.releases = append(i.releases, release)
	}
	return err
}

func (i *Injector) post(event eventRef, err error) error {
	if err != nil {
		return err
	}
	defer releaseEvent(event)
	i.system.post(event)
	return nil
}

func (i *Injector) Close() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.closed {
		return nil
	}
	i.closed = true
	defer i.source.release()

	var failures []error
	if (len(i.heldButtons) > 0 || len(i.heldKeys) > 0) && !i.system.trusted() {
		failures = append(failures, input.ErrPermission)
	}
	for _, button := range dragPriority {
		if _, held := i.heldButtons[button]; held {
			failures = append(failures, i.button(button, false))
		}
	}
	for index := len(i.heldKeys) - 1; index >= 0; index-- {
		failures = append(failures, i.key(i.heldKeys[index], false))
	}
	return errors.Join(failures...)
}
