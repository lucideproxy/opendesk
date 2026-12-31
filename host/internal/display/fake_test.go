package display

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

const rearrangeTime = 270 * time.Millisecond

var (
	errRefused = errors.New("refused")
	discard    = slog.New(slog.DiscardHandler)
)

type fakeMac struct {
	lock       sync.Mutex
	events     []string
	problems   []error
	openErr    error
	resizeErr  error
	present    int
	rearranged int
}

type fakeMonitor struct{ mac *fakeMac }

func (f *fakeMac) log(format string, values ...any) {
	f.events = append(f.events, fmt.Sprintf(format, values...))
}

func (f *fakeMac) open(size Size) (Monitor, error) {
	time.Sleep(rearrangeTime)
	f.lock.Lock()
	defer f.lock.Unlock()
	if f.openErr != nil {
		f.log("refuse")
		return nil, f.openErr
	}
	f.present++
	f.rearranged++
	f.log("create %dx%d", size.Width, size.Height)
	return &fakeMonitor{mac: f}, nil
}

func (m *fakeMonitor) Resize(size Size) error {
	time.Sleep(rearrangeTime)
	m.mac.lock.Lock()
	defer m.mac.lock.Unlock()
	if m.mac.resizeErr != nil {
		m.mac.log("stuck")
		return m.mac.resizeErr
	}
	m.mac.rearranged++
	m.mac.log("resize %dx%d", size.Width, size.Height)
	return nil
}

func (m *fakeMonitor) Close() error {
	m.mac.lock.Lock()
	defer m.mac.lock.Unlock()
	m.mac.present--
	m.mac.log("remove")
	return nil
}

func (f *fakeMac) note(err error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.problems = append(f.problems, err)
}

func (f *fakeMac) change(update func()) {
	f.lock.Lock()
	defer f.lock.Unlock()
	update()
}

func (f *fakeMac) expect(t *testing.T, want ...string) {
	t.Helper()
	synctest.Wait()
	f.lock.Lock()
	defer f.lock.Unlock()
	if !slices.Equal(f.events, want) {
		t.Fatalf("happened %q, want %q", f.events, want)
	}
	if f.present > 1 {
		t.Fatalf("%d monitors at once", f.present)
	}
	f.events = nil
}

func (f *fakeMac) expectProblems(t *testing.T, want ...error) {
	t.Helper()
	synctest.Wait()
	f.lock.Lock()
	defer f.lock.Unlock()
	if !slices.Equal(f.problems, want) {
		t.Fatalf("reported %v, want %v", f.problems, want)
	}
	f.problems = nil
}

func (f *fakeMac) config() Config {
	return Config{Fitter: Fitter{Open: f.open, Unavailable: ErrUnavailable}, Log: discard, OnProblem: f.note}
}

func withKeeper(t *testing.T, enabled bool, check func(t *testing.T, keeper *Keeper, mac *fakeMac)) {
	t.Helper()
	withConfig(t, enabled, func(*Config) {}, check)
}

func withConfig(
	t *testing.T, enabled bool, adjust func(*Config), check func(t *testing.T, keeper *Keeper, mac *fakeMac),
) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		mac := &fakeMac{}
		config := mac.config()
		adjust(&config)
		keeper := NewKeeper(config)
		if enabled {
			keeper.SetEnabled(true)
		}
		ctx, stop := context.WithCancel(t.Context())
		stopped := make(chan struct{})
		go func() {
			defer close(stopped)
			keeper.Run(ctx)
		}()
		check(t, keeper, mac)
		stop()
		<-stopped
		if mac.present != 0 {
			t.Error("a monitor was left behind")
		}
	})
}

func readyAfter(t *testing.T, visitor *Visitor) time.Duration {
	t.Helper()
	began := time.Now()
	visitor.Ready(t.Context())
	return time.Since(began)
}
