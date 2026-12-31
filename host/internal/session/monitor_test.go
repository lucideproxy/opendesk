package session

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/display"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

type fakeMonitors struct {
	keeper *display.Keeper
	ctx    context.Context
	stop   context.CancelFunc

	lock    sync.Mutex
	events  []string
	present bool
}

func newFakeMonitors() *fakeMonitors {
	f := &fakeMonitors{}
	f.ctx, f.stop = context.WithCancel(context.Background())
	f.keeper = display.NewKeeper(display.Config{
		Fitter: display.Fitter{Open: f.open, Unavailable: display.ErrUnavailable}, Log: slog.New(slog.DiscardHandler),
		OnProblem: func(err error) { f.note(f.isPresent(), "problem %v", err) },
	})
	return f
}

func (f *fakeMonitors) run() { f.keeper.Run(f.ctx) }

func (f *fakeMonitors) note(present bool, format string, values ...any) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.present = present
	f.events = append(f.events, fmt.Sprintf(format, values...))
}

func (f *fakeMonitors) isPresent() bool {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.present
}

func (f *fakeMonitors) open(size display.Size) (display.Monitor, error) {
	f.note(true, "create %dx%d", size.Width, size.Height)
	return f, nil
}

func (f *fakeMonitors) Resize(size display.Size) error {
	f.note(true, "resize %dx%d", size.Width, size.Height)
	return nil
}

func (f *fakeMonitors) Close() error {
	f.note(false, "remove")
	return nil
}

func (f *fakeMonitors) expect(t *testing.T, want ...string) {
	t.Helper()
	f.lock.Lock()
	defer f.lock.Unlock()
	if !slices.Equal(f.events, want) {
		t.Fatalf("happened %q, want %q", f.events, want)
	}
}

func (f *fakeMonitors) await(t *testing.T, want string) {
	t.Helper()
	eventually(t, want, func() bool {
		f.lock.Lock()
		defer f.lock.Unlock()
		return slices.Contains(f.events, want)
	})
}

func TestTheViewerShapesTheVirtualMonitorBeforeCapture(t *testing.T) {
	h := startHost(t)
	h.monitors.keeper.SetEnabled(true)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.sendControl(protocol.Viewport{Width: 390, Height: 844})
	h.source(t, 0)
	h.monitors.expect(t, "create 800x1732")
	v.sendControl(protocol.Viewport{Width: 844, Height: 390})
	h.monitors.await(t, "resize 1732x800")
	if h.captures() != 1 {
		t.Fatalf("opened %d screen sources", h.captures())
	}
}

func TestAViewerThatNeverSendsItsSizeStillGetsAPicture(t *testing.T) {
	h := startHost(t)
	h.monitors.keeper.SetEnabled(true)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	h.monitors.expect(t, "create 1440x900")
}

func TestViewOnlyViewersCannotShapeTheVirtualMonitor(t *testing.T) {
	h := startHost(t)
	h.monitors.keeper.SetEnabled(true)
	v := h.newViewer(t, "user-1")
	v.grant.Permissions = []trust.Permission{trust.PermissionView}
	v.connect()
	v.sendControl(protocol.Viewport{Width: 390, Height: 844})
	v.sendControl(protocol.Ping{ID: 1})
	nextControl[protocol.Pong](v)
	v.awaitVideo()
	time.Sleep(300 * time.Millisecond)
	h.monitors.expect(t, "create 1440x900")
}

func TestATakeoverKeepsTheVirtualMonitor(t *testing.T) {
	h := startHost(t)
	h.monitors.keeper.SetEnabled(true)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.sendControl(protocol.Viewport{Width: 390, Height: 844})
	v.awaitVideo()
	old := v.peer
	t.Cleanup(func() { _ = old.Close() })
	v.peer = nil
	v.connect()
	v.sendControl(protocol.Viewport{Width: 390, Height: 844})
	v.awaitVideo()
	eventually(t, "the old capture to close", h.source(t, 0).isClosed)
	h.monitors.expect(t, "create 800x1732")
}

func TestTheVirtualMonitorIsLeftAloneWhileTheSettingIsOff(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.sendControl(protocol.Viewport{Width: 390, Height: 844})
	v.awaitVideo()
	h.monitors.expect(t)
	h.monitors.keeper.SetEnabled(true)
	h.monitors.await(t, "create 800x1732")
	h.monitors.keeper.SetEnabled(false)
	h.monitors.await(t, "remove")
}

func TestTheMainScreenIsSharedWhenTheVirtualMonitorCannotBe(t *testing.T) {
	h := startHost(t)
	h.monitors.keeper.SetEnabled(true)
	h.configure(func(h *testHost) {
		h.prepare = func() *fakeSource {
			source := newFakeSource()
			if h.monitors.isPresent() {
				source.startErr = errors.New("the shared display was not found")
			}
			return source
		}
	})
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	h.monitors.expect(t, "create 1440x900", "problem "+display.ErrUnavailable.Error(), "remove")
	if !h.hasProblem(ProblemScreen, nil)() {
		t.Error("reported a screen problem although the main screen is shared")
	}
}

func TestMissingPermissionDoesNotGiveUpTheVirtualMonitor(t *testing.T) {
	h := startHost(t)
	h.monitors.keeper.SetEnabled(true)
	h.configure(func(h *testHost) { h.openErr = media.ErrPermission })
	v := h.newViewer(t, "user-1")
	v.connect()
	if notice := nextControl[protocol.Notice](v); notice.Code != protocol.NoticeScreenPermission {
		t.Fatalf("noticed %s", notice.Code)
	}
	h.monitors.expect(t, "create 1440x900")
}

func TestStoppingScreenSharingAtTheStartDoesNotTryTheMainScreen(t *testing.T) {
	h := startHost(t)
	h.monitors.keeper.SetEnabled(true)
	h.configure(func(h *testHost) {
		h.prepare = func() *fakeSource {
			source := newFakeSource()
			source.startErr = fmt.Errorf("%w: %w", media.ErrUnavailable, media.ErrStoppedByUser)
			return source
		}
	})
	v := h.newViewer(t, "user-1")
	v.connect()
	v.expectEnd(protocol.EndHostStopped)
	h.monitors.expect(t, "create 1440x900")
	if h.captures() != 1 {
		t.Fatalf("opened %d screen sources", h.captures())
	}
}
