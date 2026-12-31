package app

import (
	"context"
	"errors"
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/audio/tone"
	"github.com/lucideproxy/opendesk/host/internal/autostart"
	"github.com/lucideproxy/opendesk/host/internal/cursor"
	"github.com/lucideproxy/opendesk/host/internal/display"
	"github.com/lucideproxy/opendesk/host/internal/gamepad"
	"github.com/lucideproxy/opendesk/host/internal/input"
	"github.com/lucideproxy/opendesk/host/internal/keystore"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/tray"
)

const waitLimit = 15 * time.Second

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type fakeSystem struct {
	secrets   *fakeSecrets
	tray      *fakeTray
	setting   *fakeSetting
	settingOK error
	monitors  *fakeMonitors
	trayErr   error
	soundErr  error
}

func newFakeSystem() *fakeSystem {
	return &fakeSystem{
		secrets: &fakeSecrets{values: map[string][]byte{}}, setting: &fakeSetting{}, monitors: &fakeMonitors{},
		tray: newFakeTray(),
	}
}

func (f *fakeSystem) Name() string                         { return "macos" }
func (f *fakeSystem) ScreenSource() (media.Source, error)  { return nil, media.ErrPermission }
func (f *fakeSystem) PatternSource() (media.Source, error) { return nil, media.ErrUnavailable }
func (f *fakeSystem) Cursor() (cursor.Watcher, error)      { return nil, cursor.ErrUnavailable }
func (f *fakeSystem) Injector() (input.Injector, error)    { return nil, input.ErrPermission }
func (f *fakeSystem) Gamepad(context.Context, gamepad.Layout) (gamepad.Controller, error) {
	return nil, errors.ErrUnsupported
}
func (f *fakeSystem) Keystore() (keystore.Store, error)     { return f.secrets, nil }
func (f *fakeSystem) Tray() (tray.Tray, error)              { return f.tray, f.trayErr }
func (f *fakeSystem) Autostart() (autostart.Setting, error) { return f.setting, f.settingOK }
func (f *fakeSystem) DisplayFitter(string) (display.Fitter, error) {
	return display.Fitter{
		Open: f.monitors.open, OnByDefault: f.monitors.onByDefault, Unavailable: display.ErrUnavailable,
	}, f.monitors.unsupported
}

func (f *fakeSystem) sound() (audio.Source, error) {
	if f.soundErr != nil {
		return nil, f.soundErr
	}
	return tone.Source{}, nil
}

type fakeMonitors struct {
	unsupported error
	onByDefault bool

	lock    sync.Mutex
	err     error
	opened  int
	present int
}

func (f *fakeMonitors) open(display.Size) (display.Monitor, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.opened++
	if f.err != nil {
		return nil, f.err
	}
	f.present++
	return f, nil
}

func (f *fakeMonitors) Resize(display.Size) error { return nil }

func (f *fakeMonitors) Close() error {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.present--
	return nil
}

func (f *fakeMonitors) count() (opened, present int) {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.opened, f.present
}

type fakeSetting struct {
	lock    sync.Mutex
	enabled bool
	changes int
	err     error
}

func (f *fakeSetting) Enabled() (bool, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.enabled, f.err
}

func (f *fakeSetting) SetEnabled(enabled bool) error {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.changes++
	if f.err != nil {
		return f.err
	}
	f.enabled = enabled
	return nil
}

func (f *fakeSetting) changed() int {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.changes
}

type fakeSecrets struct {
	lock   sync.Mutex
	values map[string][]byte
	err    error
	setErr error

	disowned bool
}

func (f *fakeSecrets) Get(name string) ([]byte, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	value, ok := f.values[name]
	switch {
	case !ok:
		return nil, keystore.ErrNotFound
	case f.disowned:
		return nil, keystore.ErrUnreadable
	}
	return value, nil
}

func (f *fakeSecrets) Set(name string, value []byte) error {
	f.lock.Lock()
	defer f.lock.Unlock()
	if err := errors.Join(f.err, f.setErr); err != nil {
		return err
	}
	f.values[name] = value
	return nil
}

func (f *fakeSecrets) Delete(name string) error {
	f.lock.Lock()
	defer f.lock.Unlock()
	if err := errors.Join(f.err, f.setErr); err != nil {
		return err
	}
	if _, ok := f.values[name]; !ok {
		return keystore.ErrNotFound
	}
	delete(f.values, name)
	f.disowned = false
	return nil
}

func (f *fakeSecrets) snapshot() map[string][]byte {
	f.lock.Lock()
	defer f.lock.Unlock()
	return maps.Clone(f.values)
}

func (f *fakeSecrets) disown() {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.disowned = true
}

func (f *fakeSecrets) lockUp(everything, writes error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.err, f.setErr, f.disowned = everything, writes, false
}

type fakeTray struct {
	lock    sync.Mutex
	state   tray.State
	actions tray.Actions
	ready   chan struct{}
	stopped chan struct{}
}

func newFakeTray() *fakeTray {
	return &fakeTray{ready: make(chan struct{}), stopped: make(chan struct{})}
}

func (f *fakeTray) Run(ctx context.Context, actions tray.Actions) error {
	f.actions = actions
	close(f.ready)
	defer close(f.stopped)
	<-ctx.Done()
	return nil
}

func (f *fakeTray) Update(state tray.State) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.state = state
}

func (f *fakeTray) await(t *testing.T, what string, done func(tray.State) bool) tray.State {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for {
		f.lock.Lock()
		state := f.state
		f.lock.Unlock()
		if done(state) {
			return state
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s, the menu shows %+v", what, state)
		}
		time.Sleep(2 * time.Millisecond)
	}
}
