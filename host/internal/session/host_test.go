package session

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/cursor"
	"github.com/lucideproxy/opendesk/host/internal/gamepad"
	"github.com/lucideproxy/opendesk/host/internal/input"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/signaling"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

const testMachine = "machine_0123456789AB"

type testHost struct {
	relay    *relay
	manager  *Manager
	monitors *fakeMonitors
	issuer   trust.SigningKey
	access   *trust.Access
	online   chan struct{}
	sound    *SharedSound
	changes  chan error

	lock        sync.Mutex
	prepare     func() *fakeSource
	openErr     error
	injectorErr error
	gamepadErr  error
	gamepads    []*fakeGamepad
	sources     []*fakeSource
	injectors   []*fakeInjector
	cursorErr   error
	watchers    []*fakeWatcher
	quietCursor bool
	saveAccess  func(trust.AccessRecord) error
	onViewer    func(name string)
	impatient   bool
	names       []string
	problems    map[Problem]error
}

func loopbackOnly(settings *webrtc.SettingEngine) {
	settings.SetIncludeLoopbackCandidate(true)
	settings.SetIPFilter(func(ip net.IP) bool { return ip.IsLoopback() })
	settings.SetInterfaceFilter(func(name string) bool { return strings.HasPrefix(strings.ToLower(name), "lo") })
	settings.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	settings.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
}

func (h *testHost) tuneNetwork(settings *webrtc.SettingEngine) {
	loopbackOnly(settings)
	h.lock.Lock()
	defer h.lock.Unlock()
	if h.impatient {
		settings.SetICETimeouts(500*time.Millisecond, 1500*time.Millisecond, 100*time.Millisecond)
	}
}

func startHost(t *testing.T) *testHost {
	t.Helper()
	return startHostPairedWith(t, protocol.IssuerDevice)
}

func startHostPairedWith(t *testing.T, kind protocol.IssuerKind) *testHost {
	t.Helper()
	return startHostSharing(t, kind, nil)
}

func startHostSharing(t *testing.T, kind protocol.IssuerKind, sound audio.Source) *testHost {
	t.Helper()
	var h *testHost
	hostKey, issuer := trust.NewSigningKey(), trust.NewSigningKey()
	access := trust.NewAccess(trust.AccessRecord{
		Account: kind == protocol.IssuerDevice, Issuers: []trust.Issuer{{Key: issuer.PublicKey(), Kind: kind}},
	}, func(record trust.AccessRecord) error { return h.save(record) })
	h = &testHost{
		relay: newRelay(t, hostKey.PublicKey()), issuer: issuer, access: access,
		monitors: newFakeMonitors(), online: make(chan struct{}, 16), changes: make(chan error, 64), prepare: newFakeSource, problems: map[Problem]error{},
	}
	log := slog.New(slog.DiscardHandler)
	if sound != nil {
		h.sound = NewSharedSound(sound)
	}
	var client *signaling.Client
	h.manager = NewManager(Config{
		Authority: Authority{MachineID: testMachine, Key: hostKey, Access: access},
		Log:       log, Send: func(message protocol.Message) error { return client.Send(message) },
		OpenSource: h.openSource, OpenInjector: h.openInjector, OpenCursor: h.openCursor,
		OpenGamepad: h.openGamepad,
		Monitor:     h.monitors.keeper, TuneNetwork: h.tuneNetwork,
		Sound:    h.sound,
		OnViewer: h.noteViewer, OnAccess: func(err error) { h.changes <- err }, OnProblem: h.noteProblem,
	})
	timing := signaling.DefaultTiming
	timing.FirstRetry, timing.LongestRetry = 50*time.Millisecond, 100*time.Millisecond
	client = signaling.New(signaling.Config{
		Server: h.relay.URL, MachineID: testMachine, Key: hostKey, Timing: timing, Log: log,
		Handle: h.manager.Handle, OnOnline: func() { h.online <- struct{}{} }, OnOffline: func(error) {},
	})
	ctx, stop := context.WithCancel(context.Background())
	var running sync.WaitGroup
	running.Go(func() {
		h.manager.Run(ctx)
		h.monitors.stop()
	})
	running.Go(h.monitors.run)
	running.Go(func() { _ = client.Run(ctx) })
	t.Cleanup(func() {
		stop()
		running.Wait()
		h.expectEverythingStopped(t)
	})
	await(t, h.online, "the host to come online")
	return h
}

func (h *testHost) openSource() (media.Source, error) {
	h.lock.Lock()
	defer h.lock.Unlock()
	if h.openErr != nil {
		return nil, h.openErr
	}
	source := h.prepare()
	h.sources = append(h.sources, source)
	return source, nil
}

func (h *testHost) openInjector() (input.Injector, error) {
	h.lock.Lock()
	defer h.lock.Unlock()
	if h.injectorErr != nil {
		return nil, h.injectorErr
	}
	injector := &fakeInjector{}
	h.injectors = append(h.injectors, injector)
	return injector, nil
}

func (h *testHost) openGamepad(_ context.Context, layout gamepad.Layout) (gamepad.Controller, error) {
	h.lock.Lock()
	defer h.lock.Unlock()
	if h.gamepadErr != nil {
		return nil, h.gamepadErr
	}
	opened := &fakeGamepad{layout: layout}
	h.gamepads = append(h.gamepads, opened)
	return opened, nil
}

func (h *testHost) openCursor() (cursor.Watcher, error) {
	h.lock.Lock()
	defer h.lock.Unlock()
	if h.cursorErr != nil {
		return nil, h.cursorErr
	}
	watcher := newFakeWatcher()
	if !h.quietCursor {
		watcher.states <- cursor.State{Shape: arrow, X: 0.5, Y: 0.25, DisplayWidth: 1440}
	}
	h.watchers = append(h.watchers, watcher)
	return watcher, nil
}

func (h *testHost) watcher(t *testing.T, index int) *fakeWatcher {
	t.Helper()
	var watcher *fakeWatcher
	eventually(t, "the cursor to be watched", func() bool {
		h.lock.Lock()
		defer h.lock.Unlock()
		if len(h.watchers) <= index {
			return false
		}
		watcher = h.watchers[index]
		return true
	})
	return watcher
}

func (h *testHost) noteViewer(name string) {
	h.lock.Lock()
	defer h.lock.Unlock()
	h.names = append(h.names, name)
	if h.onViewer != nil {
		h.onViewer(name)
	}
}

func (h *testHost) save(record trust.AccessRecord) error {
	h.lock.Lock()
	save := h.saveAccess
	h.lock.Unlock()
	if save == nil {
		return nil
	}
	return save(record)
}

func (h *testHost) inspect(read func(*Manager)) {
	done := make(chan struct{})
	h.manager.post(func() {
		defer close(done)
		read(h.manager)
	})
	<-done
}

func (h *testHost) noteProblem(problem Problem, err error) {
	h.lock.Lock()
	defer h.lock.Unlock()
	h.problems[problem] = err
}

func (h *testHost) configure(change func(*testHost)) {
	h.lock.Lock()
	defer h.lock.Unlock()
	change(h)
}

func (h *testHost) hasProblem(problem Problem, want error) func() bool {
	return func() bool {
		h.lock.Lock()
		defer h.lock.Unlock()
		return errors.Is(h.problems[problem], want)
	}
}

func (h *testHost) viewerNames() []string {
	h.lock.Lock()
	defer h.lock.Unlock()
	return slices.Clone(h.names)
}

func (h *testHost) source(t *testing.T, index int) *fakeSource {
	t.Helper()
	var source *fakeSource
	eventually(t, "capture to start", func() bool {
		h.lock.Lock()
		defer h.lock.Unlock()
		if len(h.sources) <= index || !h.sources[index].isStarted() {
			return false
		}
		source = h.sources[index]
		return true
	})
	return source
}

func (h *testHost) injector(t *testing.T, index int) *fakeInjector {
	t.Helper()
	var injector *fakeInjector
	eventually(t, "input to open", func() bool {
		h.lock.Lock()
		defer h.lock.Unlock()
		if len(h.injectors) <= index {
			return false
		}
		injector = h.injectors[index]
		return true
	})
	return injector
}

func (h *testHost) captures() int {
	h.lock.Lock()
	defer h.lock.Unlock()
	return len(h.sources)
}

func (h *testHost) expectEverythingStopped(t *testing.T) {
	h.lock.Lock()
	defer h.lock.Unlock()
	for index, source := range h.sources {
		if !source.isClosed() {
			t.Errorf("source %d is still open", index)
		}
	}
	for index, watcher := range h.watchers {
		select {
		case <-watcher.stopped:
		default:
			t.Errorf("watcher %d is still running", index)
		}
	}
	if h.monitors.isPresent() {
		t.Error("a virtual monitor was left behind")
	}
	for index, controller := range h.gamepads {
		if !controller.isClosed() {
			t.Errorf("virtual controller %d is still plugged in", index)
		}
	}
	for index, injector := range h.injectors {
		if !injector.isClosed() {
			t.Errorf("injector %d is still open", index)
		}
	}
}
