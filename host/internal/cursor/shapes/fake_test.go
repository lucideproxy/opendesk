package shapes

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/cursor"
)

var errNoCursor = errors.New("no cursor")

type fakeSystem struct {
	handover   sync.Mutex
	screen     Area
	at         Point
	hidden     bool
	missing    int
	lookNumber byte
	lookReads  int
}

func newFakeSystem() *fakeSystem {
	return &fakeSystem{
		screen:     Area{Width: 1000, Height: 500, PointWidth: 1000},
		at:         Point{250, 250},
		lookNumber: 1,
	}
}

func (f *fakeSystem) source() Source {
	return Source{
		Display:  func() (Area, error) { return f.screen, nil },
		Location: f.location,
		Visible:  func() bool { return !f.hidden },
		Look:     f.readLook,
		Scale:    Shrink,
	}
}

func (f *fakeSystem) publish() {
	f.handover.Lock()
	defer f.handover.Unlock()
}

func (f *fakeSystem) location() (Point, error) {
	f.publish()
	return f.at, nil
}

func (f *fakeSystem) readLook(into *Look) error {
	f.lookReads++
	if f.missing > 0 {
		f.missing--
		return errNoCursor
	}
	into.Width, into.Height, into.Hotspot = 8, 8, Point{1, 2}
	into.Pixels.Resize(16, 16)
	for index := range into.Pixels.Data {
		into.Pixels.Data[index] = 255
	}
	into.Pixels.Data[0] = f.lookNumber
	return nil
}

type watch struct {
	t      *testing.T
	system *fakeSystem
	states []cursor.State
	cancel context.CancelFunc
	done   chan error
}

func startWatch(t *testing.T, system *fakeSystem) *watch {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	w := &watch{t: t, system: system, cancel: cancel, done: make(chan error, 1)}
	go func() {
		w.done <- Watch(ctx, system.source(), func(state cursor.State) { w.states = append(w.states, state) })
	}()
	synctest.Wait()
	return w
}

func (w *watch) pass(duration time.Duration) {
	w.system.publish()
	time.Sleep(duration)
	synctest.Wait()
}

func (w *watch) take() []cursor.State {
	states := w.states
	w.states = nil
	return states
}

func (w *watch) only() cursor.State {
	w.t.Helper()
	states := w.take()
	if len(states) != 1 {
		w.t.Fatalf("delivered %d states, want 1: %+v", len(states), states)
	}
	return states[0]
}

func (w *watch) stop() {
	w.t.Helper()
	w.cancel()
	synctest.Wait()
	select {
	case err := <-w.done:
		if err != nil {
			w.t.Errorf("cancelled watch returned %v", err)
		}
	default:
		w.t.Fatal("watch kept running after cancellation")
	}
}
