//go:build windows

package windows

import (
	"context"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

const visitMessage = wmApp + 100

type visitor struct {
	*Tray
	visits chan func()
}

func (v visitor) receive(window uintptr, id uint32, wParam, lParam uintptr) uintptr {
	if id != visitMessage {
		return v.Tray.receive(window, id, wParam, lParam)
	}
	(<-v.visits)()
	return 0
}

type app struct {
	*paneltest.Recorder
	t        *testing.T
	tray     *Tray
	host     uintptr
	visits   chan func()
	answers  chan error
	cancel   context.CancelFunc
	returned chan error
}

func open(t *testing.T, startedAtLogin bool, state tray.State) *app {
	t.Helper()
	a := &app{
		Recorder: paneltest.NewRecorder(), t: t, tray: New(startedAtLogin),
		visits: make(chan func(), 1), answers: make(chan error), returned: make(chan error, 1),
	}
	a.tray.effects.OpenURL = func(address string) { a.Record("open " + address) }
	a.tray.Update(state)
	actions := a.Effects(words).Actions
	actions.Stop = func() { a.Record("stop") }
	actions.SetServer = func(address string) error {
		a.Record("submit " + address)
		return <-a.answers
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	go func() { a.returned <- a.tray.Run(ctx, actions) }()
	eventually(t, "the tray starts", func() bool {
		_, a.host = a.tray.current()
		return a.host != 0
	})
	receivers.Store(a.host, visitor{a.tray, a.visits})
	a.settle()
	t.Cleanup(a.end)
	return a
}

func (a *app) end() {
	a.t.Helper()
	a.cancel()
	select {
	case err := <-a.returned:
		a.returned <- err
		if err != nil {
			a.t.Error(err)
		}
	case <-time.After(patience):
		a.t.Error("the tray keeps running")
	}
}

func (a *app) visit(work func()) {
	a.t.Helper()
	done := make(chan struct{})
	a.visits <- func() {
		defer close(done)
		work()
	}
	call(postMessage, a.host, visitMessage, 0, 0)
	select {
	case <-done:
	case <-time.After(patience):
		a.t.Fatal("the window thread is stuck")
	}
}

func (a *app) settle() {
	a.t.Helper()
	a.visit(func() {})
}

func (a *app) window(title string) uintptr {
	a.t.Helper()
	found := uintptr(0)
	eventually(a.t, "there is a window titled "+title, func() bool {
		found = windowTitled(title)
		return found != 0
	})
	return found
}

func (a *app) home() uintptr { return a.window(mainTitle) }

func (a *app) settings() uintptr { return a.window(settingsTitle) }

func (a *app) click(window uintptr, description string) {
	a.t.Helper()
	call(postMessage, controlIn(a.t, window, description), buttonClick, 0, 0)
}

func (a *app) expectVisible(title string, want bool) {
	a.t.Helper()
	eventually(a.t, title+" shows or hides", func() bool { return isVisible(a.window(title)) == want })
}

func (a *app) focus() uintptr { return threadOf(a.t, a.host).focus }

func (a *app) expectFocus(want string) {
	a.t.Helper()
	got := ""
	for deadline := time.Now().Add(patience); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if got = describe(a.focus()); got == want {
			return
		}
	}
	a.t.Fatalf("the focus is on %q, want %q", got, want)
}

func (a *app) press(keys ...uintptr) {
	a.t.Helper()
	for _, key := range keys {
		pressKey(a.focus(), key)
		a.settle()
	}
}

func (a *app) write(text string) {
	a.t.Helper()
	typeText(a.focus(), text)
	a.settle()
}
