package session

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/gamepad"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

type gatedCapture struct {
	waiting chan struct{}
	verdict chan error
}

func (h *testHost) holdCapture(t *testing.T) *gatedCapture {
	t.Helper()
	gate := &gatedCapture{waiting: make(chan struct{}), verdict: make(chan error, 1)}
	t.Cleanup(func() {
		select {
		case gate.verdict <- nil:
		default:
		}
	})
	h.inspect(func(m *Manager) {
		open := m.config.OpenSource
		m.config.OpenSource = func() (media.Source, error) {
			close(gate.waiting)
			if err := <-gate.verdict; err != nil {
				return nil, err
			}
			return open()
		}
	})
	return gate
}

func (v *testViewer) controlBlindly(t *testing.T, h *testHost, gate *gatedCapture) {
	t.Helper()
	v.connect()
	await(t, gate.waiting, "the capture to be asked for")
	v.sendControl(protocol.Key{Code: "KeyA", Down: true})
	v.sendControl(protocol.Gamepad{Layout: protocol.GamepadXbox})
	v.sendPointer(protocol.AbsolutePointer{Sequence: 1}.Encode())
	v.sendControl(protocol.Ping{ID: 1})
	nextControl[protocol.Pong](v)
	if events := h.injector(t, 0).recorded(); len(events) != 0 {
		t.Fatalf("injected %q before the capture started", events)
	}
	h.configure(func(h *testHost) {
		if len(h.gamepads) != 0 {
			t.Error("plugged in a controller before the capture started")
		}
	})
}

func TestControlWaitsForTheCapture(t *testing.T) {
	h := startHost(t)
	gate := h.holdCapture(t)
	v := h.newViewer(t, "user-1")
	v.controlBlindly(t, h, gate)
	gate.verdict <- nil
	v.awaitVideo()
	if status := nextControl[protocol.GamepadStatus](v); status.Status != protocol.GamepadReady {
		t.Fatalf("answered %+v", status)
	}
	injector := h.injector(t, 0)
	v.sendControl(protocol.Key{Code: "KeyB", Down: true})
	eventually(t, "input to work", func() bool { return injector.saw("key KeyB true") })
	if injector.saw("key KeyA true") {
		t.Fatal("a key pressed before the capture started was replayed")
	}
}

func TestControlIsWithheldWhenTheCaptureIsRefused(t *testing.T) {
	h := startHost(t)
	gate := h.holdCapture(t)
	v := h.newViewer(t, "user-1")
	v.controlBlindly(t, h, gate)
	gate.verdict <- media.ErrPermission
	var refused, noticed bool
	for !refused || !noticed {
		switch message := await(t, v.control, "the refusal").(type) {
		case protocol.GamepadStatus:
			if refused = message.Status == protocol.GamepadFailed; !refused {
				t.Fatalf("answered %+v", message)
			}
		case protocol.Notice:
			if noticed = message.Code == protocol.NoticeScreenPermission; !noticed {
				t.Fatalf("noticed %s", message.Code)
			}
		}
	}
	expectNoControl(t, h, v)
}

func TestLeavingDuringABlockedCaptureClosesInput(t *testing.T) {
	h := startHost(t)
	gate := h.holdCapture(t)
	v := h.newViewer(t, "user-1")
	v.controlBlindly(t, h, gate)
	h.manager.Disconnect()
	eventually(t, "the viewer to be reported gone", func() bool { return slices.Contains(h.viewerNames(), "") })
	if !h.injector(t, 0).isClosed() {
		t.Error("input was still open")
	}
	gate.verdict <- nil
}

type heldGamepad struct {
	fakeGamepad
	closing chan struct{}
	unplug  chan struct{}
}

func (g *heldGamepad) Close() error {
	close(g.closing)
	<-g.unplug
	return g.fakeGamepad.Close()
}

func (h *testHost) useGamepads(open gamepad.Opener) {
	h.inspect(func(m *Manager) { m.config.OpenGamepad = open })
}

func (h *testHost) onGone(check func() bool) <-chan bool {
	gone := make(chan bool, 1)
	h.configure(func(h *testHost) {
		h.onViewer = func(name string) {
			if name == "" {
				gone <- check()
			}
		}
	})
	return gone
}

func TestAHeldControllerIsUnpluggedBeforeTheViewerIsReportedGone(t *testing.T) {
	h := startHost(t)
	held := &heldGamepad{closing: make(chan struct{}), unplug: make(chan struct{})}
	unplug := sync.OnceFunc(func() { close(held.unplug) })
	t.Cleanup(unplug)
	h.useGamepads(func(context.Context, gamepad.Layout) (gamepad.Controller, error) { return held, nil })
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	v.sendControl(protocol.Gamepad{Layout: protocol.GamepadXbox})
	nextControl[protocol.GamepadStatus](v)
	sequence := uint32(0)
	eventually(t, "a held button", func() bool {
		sequence++
		v.sendPointer(pressed(gamepad.ButtonSouth, sequence))
		return slices.Contains(held.received(), gamepad.State{Buttons: gamepad.ButtonSouth})
	})
	gone := h.onGone(held.isClosed)
	h.manager.Disconnect()
	await(t, held.closing, "the controller to be unplugged")
	select {
	case <-gone:
		t.Fatal("the viewer was reported gone while its controller was plugged in")
	case <-time.After(50 * time.Millisecond):
	}
	unplug()
	if unplugged := await(t, gone, "the viewer to be reported gone"); !unplugged {
		t.Fatal("the viewer was reported gone before its controller")
	}
}

func TestAControllerThatIsStillOpeningDoesNotHoldUpDisconnecting(t *testing.T) {
	h := startHost(t)
	opening, opened := make(chan struct{}), make(chan struct{})
	open := sync.OnceFunc(func() { close(opened) })
	t.Cleanup(open)
	late := &fakeGamepad{}
	h.useGamepads(func(context.Context, gamepad.Layout) (gamepad.Controller, error) {
		close(opening)
		<-opened
		return late, nil
	})
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	v.sendControl(protocol.Gamepad{Layout: protocol.GamepadXbox})
	await(t, opening, "the controller to be opened")
	v.sendPointer(pressed(gamepad.ButtonSouth, 1))
	gone := h.onGone(func() bool { return true })
	h.manager.Disconnect()
	await(t, gone, "the viewer to be reported gone")
	open()
	eventually(t, "the late controller to be unplugged", late.isClosed)
	if states := late.received(); len(states) != 0 {
		t.Fatalf("the late controller received %v", states)
	}
}

func TestAControllerThatOpensAfterBeingWithheldIsRefused(t *testing.T) {
	onGamepadBench(t, func(b *gamepadBench) {
		open, opened := b.remote.open, make(chan struct{})
		b.remote.open = func(ctx context.Context, layout gamepad.Layout) (gamepad.Controller, error) {
			<-opened
			return open(ctx, layout)
		}
		b.ask(protocol.GamepadXbox, 0)
		b.remote.withhold()
		close(opened)
		b.press(1, 1)
		if !b.plugged[0].isClosed() {
			t.Fatal("the controller stayed plugged in")
		}
		b.expectButtons(0)
		b.expectAnswers(protocol.GamepadStatus{Layout: protocol.GamepadXbox, Status: protocol.GamepadFailed})
		if err := b.remote.admit(t.Context()); !errors.Is(err, errGamepadWithheld) {
			t.Fatalf("admitted with %v", err)
		}
	})
}
