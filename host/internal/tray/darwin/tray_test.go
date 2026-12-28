//go:build darwin

package darwin

import (
	"context"
	"errors"
	"runtime/cgo"
	"slices"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

type recordingSurface struct{ rendered chan []string }

func (recordingSurface) show() {}

func (s recordingSurface) render(items []panel.Item, _ icon) { s.rendered <- paneltest.Titles(items) }

func (recordingSurface) release() {}

func newHiddenTray() (*Tray, chan []string, *paneltest.Views) {
	rendered, shown := make(chan []string, 16), &paneltest.Views{}
	target := newTray(
		func(cgo.Handle) surface { return recordingSurface{rendered} },
		func(cgo.Handle) panel.Views { return shown },
	)
	return target, rendered, shown
}

func TestASlowServerCheckLeavesTheMenuResponsive(t *testing.T) {
	target, rendered, shown := newHiddenTray()
	target.Update(tray.State{NeedsServer: true})
	submit := make(chan string, 1)
	target.access = func() access {
		select {
		case address := <-submit:
			target.submitServer(address)
		default:
		}
		return allGranted
	}

	asked, answer := make(chan string, 1), make(chan error)
	actions := tray.Actions{SetServer: func(address string) error {
		asked <- address
		return <-answer
	}}
	ctx, cancel := context.WithCancel(t.Context())
	returned := make(chan error, 1)
	mainThreadWork <- func() { returned <- target.Run(ctx, actions) }

	paneltest.Receive(t, rendered)
	submit <- "  desk.example.com \n"
	target.Update(tray.State{Status: tray.StatusOffline, NeedsServer: true})
	if address := paneltest.Receive(t, asked); address != "desk.example.com" {
		t.Errorf("asked for %q", address)
	}
	if menu := paneltest.Receive(t, rendered); !slices.Contains(menu, "OpenDesk: Offline") {
		t.Errorf("menu %q", menu)
	}

	answer <- errors.New("that isn't an address")
	paneltest.Receive(t, rendered)
	cancel()
	if err := paneltest.Receive(t, returned); err != nil {
		t.Error(err)
	}
	if texts := paneltest.Texts(shown.Home); !slices.Contains(texts, "That isn't an address.") {
		t.Errorf("page %q", texts)
	}
	shown.Expect(t, "release")
}

func TestRunRendersUpdatesUntilCancelled(t *testing.T) {
	for range 2 {
		target, rendered, _ := newHiddenTray()
		target.Update(tray.State{Status: tray.StatusOffline})
		ctx, cancel := context.WithCancel(t.Context())
		returned := make(chan error, 1)
		mainThreadWork <- func() { returned <- target.Run(ctx, tray.Actions{}) }

		if first := paneltest.Receive(t, rendered); !slices.Contains(first, "OpenDesk: Offline") {
			t.Errorf("first render %q", first)
		}
		target.Update(tray.State{Status: tray.StatusReady})
		if second := paneltest.Receive(t, rendered); !slices.Contains(second, "OpenDesk: Ready") {
			t.Errorf("second render %q", second)
		}
		target.Update(tray.State{Status: tray.StatusConnected})
		if third := paneltest.Receive(t, rendered); !slices.Contains(third, "Someone is connected") {
			t.Errorf("third render %q", third)
		}

		cancel()
		if err := paneltest.Receive(t, returned); err != nil {
			t.Error(err)
		}
		target.Update(tray.State{})
	}
}

func TestRunReturnsWhenAlreadyCancelled(t *testing.T) {
	target, _, _ := newHiddenTray()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	returned := make(chan error, 1)
	mainThreadWork <- func() { returned <- target.Run(ctx, tray.Actions{}) }
	if err := paneltest.Receive(t, returned); err != nil {
		t.Error(err)
	}
}

func TestRunRefusesToStartOffTheMainThread(t *testing.T) {
	target, rendered, _ := newHiddenTray()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := target.Run(ctx, tray.Actions{}); err == nil {
		t.Error("ran away from the main thread")
	}
	if len(rendered) != 0 {
		t.Error("built a menu away from the main thread")
	}
}
