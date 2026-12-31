package capture

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

var (
	errUnsupported = errors.New("duplication is not supported")
	errNoDisplay   = errors.New("no display")
	desk           = Display{Name: "desk", Size: media.Size{Width: 1920, Height: 1080}}
	usualDemand    = pipeline.Demand{FPS: 60, Area: pipeline.LargestArea}
)

type fakeSystem struct {
	lock         sync.Mutex
	display      Display
	displayError error
	locked       bool
	entryError   error
	duplicable   error
	copyable     error
	breaks       error
	period       time.Duration
	jitter       []time.Duration
	stalls       []time.Duration
	silence      time.Duration
	restless     time.Duration
	updates      int
	hang         chan struct{}

	entered, left int
	grabbers      []*fakeGrabber
	outstanding   int
}

type fakeGrabber struct {
	system  *fakeSystem
	copying bool
	size    media.Size
	origin  time.Time
	updates int
	started bool
	closed  int
	hidden  bool
}

func (f *fakeSystem) change(edit func()) {
	f.lock.Lock()
	defer f.lock.Unlock()
	edit()
}

func (f *fakeSystem) opened() []*fakeGrabber {
	f.lock.Lock()
	defer f.lock.Unlock()
	return slices.Clone(f.grabbers)
}

func (f *fakeSystem) Enter() (func(), error) {
	if f.entryError != nil {
		return nil, f.entryError
	}
	f.change(func() { f.entered++ })
	return func() { f.change(func() { f.left++ }) }, nil
}

func (f *fakeSystem) Display() (Display, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.display, f.displayError
}

func (f *fakeSystem) Duplicate(shown Display, hideCursor bool) (Grabber, error) {
	return f.open(shown, hideCursor, false)
}

func (f *fakeSystem) Copy(shown Display, hideCursor bool) (Grabber, error) {
	return f.open(shown, hideCursor, true)
}

func (f *fakeSystem) open(shown Display, hideCursor, copying bool) (Grabber, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	switch {
	case f.locked:
		return nil, ErrLocked
	case copying && f.copyable != nil:
		return nil, f.copyable
	case !copying && f.duplicable != nil:
		return nil, f.duplicable
	}
	opened := &fakeGrabber{system: f, copying: copying, size: shown.Size, origin: time.Now(), hidden: hideCursor}
	f.grabbers = append(f.grabbers, opened)
	return opened, nil
}

func (g *fakeGrabber) Size() media.Size { return g.size }

func (g *fakeGrabber) trouble() error {
	g.system.lock.Lock()
	defer g.system.lock.Unlock()
	switch {
	case g.system.locked && g.copying:
		return ErrLocked
	case g.system.locked:
		return ErrChanged
	case !g.copying:
		return g.system.breaks
	}
	return nil
}

func (g *fakeGrabber) Next(wait time.Duration) (Update, bool, error) {
	if g.system.hang != nil {
		<-g.system.hang
	}
	if err := g.trouble(); err != nil {
		return Update{}, false, err
	}
	if !g.started {
		if quiet := g.system.silence - time.Since(g.origin); quiet > 0 {
			time.Sleep(min(quiet, wait))
			return Update{}, false, nil
		}
		g.started = true
		return Update{At: time.Now()}, true, nil
	}
	if g.system.period == 0 {
		time.Sleep(wait)
		return Update{}, false, g.trouble()
	}
	seen := g.updates
	for g.changesAgain() && !g.updateAt(g.updates+1).After(time.Now()) {
		g.updates++
	}
	if g.updates == seen {
		if g.system.restless > 0 {
			wait = min(wait, g.system.restless)
		}
		next := time.Until(g.updateAt(seen + 1))
		if !g.changesAgain() {
			next = wait + 1
		}
		time.Sleep(min(next, wait))
		if next > wait {
			return Update{}, false, nil
		}
		g.updates++
	}
	return Update{At: g.updateAt(g.updates), Missed: g.updates - seen - 1}, true, nil
}

func (g *fakeGrabber) changesAgain() bool {
	return g.system.updates == 0 || g.updates < g.system.updates
}

func (g *fakeGrabber) updateAt(index int) time.Time {
	at := g.origin.Add(time.Duration(index) * g.system.period)
	if len(g.system.jitter) > 0 {
		at = at.Add(g.system.jitter[index%len(g.system.jitter)])
	}
	return at
}

func (g *fakeGrabber) Picture(size media.Size) (*surface.Surface, error) {
	if !g.started {
		return nil, errors.New("asked for a picture before there was one")
	}
	var stall time.Duration
	g.system.change(func() {
		g.system.outstanding++
		if len(g.system.stalls) > 0 {
			stall, g.system.stalls = g.system.stalls[0], g.system.stalls[1:]
		}
	})
	time.Sleep(stall)
	return surface.OnDevice(size, nil, func() { g.system.change(func() { g.system.outstanding-- }) }), nil
}

func (g *fakeGrabber) Close() { g.closed++ }

type viewer struct {
	*fakeSystem
	feed    pipeline.Feed[*surface.Surface]
	largest int
	lock    sync.Mutex
	shown   []picture
	delay   time.Duration
	stop    context.CancelFunc
	done    chan struct{}
}

func (v *viewer) Largest() int {
	v.lock.Lock()
	defer v.lock.Unlock()
	return v.largest
}

func usualSystem() *fakeSystem { return &fakeSystem{display: desk} }

func mustWatch(t *testing.T, system *fakeSystem) *viewer {
	t.Helper()
	watching := &viewer{fakeSystem: system, largest: pipeline.LargestArea, done: make(chan struct{})}
	feed, err := Open(system, watching.Largest)(t.Context(), media.Config{}, usualDemand)
	if err != nil {
		t.Fatal(err)
	}
	watching.feed = feed
	ctx, cancel := context.WithCancel(t.Context())
	watching.stop = cancel
	go func() {
		defer close(watching.done)
		for {
			select {
			case <-ctx.Done():
				return
			case next := <-feed.Pictures():
				watching.lock.Lock()
				watching.shown = append(watching.shown, next)
				watching.delay = max(watching.delay, time.Since(next.CapturedAt))
				watching.lock.Unlock()
				next.Surface.Release()
			}
		}
	}()
	return watching
}

func (v *viewer) pictures() []picture {
	v.lock.Lock()
	defer v.lock.Unlock()
	return slices.Clone(v.shown)
}

func (v *viewer) oldest() time.Duration {
	v.lock.Lock()
	defer v.lock.Unlock()
	return v.delay
}

func (v *viewer) forget() {
	v.lock.Lock()
	defer v.lock.Unlock()
	v.shown, v.delay = nil, 0
}

func (v *viewer) mustNotFail(t *testing.T) {
	t.Helper()
	select {
	case err := <-v.feed.Failed():
		t.Fatalf("sharing the screen failed: %v", err)
	default:
	}
}

func (v *viewer) leave(t *testing.T) {
	t.Helper()
	v.feed.Close()
	v.stop()
	<-v.done
	v.assertTidy(t)
}

func (f *fakeSystem) assertTidy(t *testing.T) {
	t.Helper()
	synctest.Wait()
	f.lock.Lock()
	defer f.lock.Unlock()
	if f.entered != f.left {
		t.Errorf("entered %d threads and left %d", f.entered, f.left)
	}
	if f.outstanding != 0 {
		t.Errorf("%d pictures were not released", f.outstanding)
	}
	for index, grabber := range f.grabbers {
		if grabber.closed != 1 {
			t.Errorf("grabber %d was closed %d times", index, grabber.closed)
		}
	}
}
