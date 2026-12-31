package matching

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

var (
	errRefused = errors.New("refused")
	desk       = Screen{Device: `\\.\DISPLAY1`, Monitor: "desk"}
	projector  = Screen{Device: `\\.\DISPLAY2`, Monitor: "projector"}

	laptop   = display.Size{Width: 1440, Height: 900}
	tablet   = display.Size{Width: 1024, Height: 768}
	sameSize = display.Size{Width: 1920, Height: 1080}

	native    = at(1920, 1080, 60)
	forLaptop = at(1440, 900, 60)
	forTablet = at(1024, 768, 60)
)

func at(width, height, hertz int) Mode {
	return Mode{Width: width, Height: height, Hertz: hertz, Depth: 32}
}

type fakePC struct {
	lock                        sync.Mutex
	shared                      Screen
	shown                       map[Screen]Mode
	saved                       map[Screen]Mode
	offered                     []Mode
	failure                     error
	away                        error
	unusable                    []Mode
	becomes                     map[Mode]Mode
	percent, maximum            int
	lowest                      int32
	scaleReadErr, scaleWriteErr error
	settingScale                func()
	events                      []string
	applying                    func()
}

func newFakePC() *fakePC {
	return &fakePC{
		shared:  desk,
		shown:   map[Screen]Mode{desk: native, projector: native},
		saved:   map[Screen]Mode{desk: native, projector: native},
		offered: []Mode{forTablet, at(1280, 720, 60), forLaptop, at(1600, 900, 60), native},
		becomes: map[Mode]Mode{}, applying: func() {},
	}
}

func (f *fakePC) Shared() (Screen, float64, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.shared, float64(max(f.percent, 100)) / 100, f.away
}

func (f *fakePC) ReadScale(screen Screen) (Scale, int, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	if f.away != nil || screen != desk {
		return Scale{}, 0, ErrAway
	}
	if f.percent == 0 {
		return Scale{}, 0, errRefused
	}
	return (Scale{Lowest: f.lowest}).at(f.percent), f.maximum, f.scaleReadErr
}

func (f *fakePC) SetScalePercent(screen Screen, expected Scale, percent int) error {
	f.lock.Lock()
	defer f.lock.Unlock()
	if f.away != nil || screen != desk || percent > f.maximum {
		return errRefused
	}
	if f.settingScale != nil {
		f.settingScale()
	}
	if expected != (Scale{Lowest: f.lowest}).at(f.percent) {
		return ErrScaleChanged
	}
	if f.scaleWriteErr != nil {
		return f.scaleWriteErr
	}
	f.events = append(f.events, fmt.Sprintf("scale %d", percent))
	f.percent = percent
	return nil
}

func (f *fakePC) Current(screen Screen) (Mode, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.shown[screen], f.away
}

func (f *fakePC) Saved(screen Screen) (Mode, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	mode, found := f.saved[screen]
	if !found {
		return Mode{}, errRefused
	}
	return mode, nil
}

func (f *fakePC) Modes(Screen) ([]Mode, error) { return f.offered, nil }

func (f *fakePC) Check(_ Screen, mode Mode) error {
	if slices.Contains(f.unusable, mode) {
		return errRefused
	}
	return nil
}

func (f *fakePC) Show(screen Screen, mode Mode) error { return f.apply("show", screen, mode) }

func (f *fakePC) PutBack(screen Screen, mode Mode) error { return f.apply("put back", screen, mode) }

func (f *fakePC) apply(what string, screen Screen, mode Mode) error {
	f.lock.Lock()
	defer f.lock.Unlock()
	if failure := errors.Join(f.away, f.failure); failure != nil {
		return failure
	}
	f.applying()
	f.events = append(f.events, fmt.Sprintf("%s %dx%d", what, mode.Width, mode.Height))
	if other, replaced := f.becomes[mode]; replaced {
		mode = other
	}
	f.shown[screen] = mode
	return nil
}

func (f *fakePC) change(update func()) {
	f.lock.Lock()
	defer f.lock.Unlock()
	update()
}

func (f *fakePC) expect(t *testing.T, shown Mode, events ...string) {
	t.Helper()
	synctest.Wait()
	f.lock.Lock()
	defer f.lock.Unlock()
	if !slices.Equal(f.events, events) {
		t.Fatalf("happened %q, want %q", f.events, events)
	}
	if f.shown[desk] != shown {
		t.Fatalf("the desk shows %v, want %v", f.shown[desk], shown)
	}
	if f.shown[projector] != native {
		t.Fatalf("the projector shows %v", f.shown[projector])
	}
	f.events = nil
}

type rig struct {
	*fakePC
	*Matcher
	path string
}

func onPC(t *testing.T, check func(t *testing.T, pc *rig)) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "display.json")
	synctest.Test(t, func(t *testing.T) {
		pc := &rig{fakePC: newFakePC(), path: path}
		pc.restart()
		check(t, pc)
	})
}

func (r *rig) restart() { r.Matcher = New(r.fakePC, r.path, slog.New(slog.DiscardHandler)) }

func (r *rig) open(t *testing.T, size display.Size) display.Monitor {
	t.Helper()
	opened, err := r.Open(size)
	if err != nil {
		t.Fatal(err)
	}
	return opened
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
