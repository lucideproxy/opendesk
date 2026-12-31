package session

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/pion/webrtc/v4"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

func TestInputStopsBeforeTheViewerIsReportedGone(t *testing.T) {
	for name, end := range map[string]func(*testHost, *testViewer){
		"disconnected here":       func(h *testHost, _ *testViewer) { h.manager.Disconnect() },
		"access removed":          func(h *testHost, _ *testViewer) { h.manager.RemoveAccess(h.issuer.PublicKey()) },
		"disconnected by a site":  func(h *testHost, _ *testViewer) { h.manager.Handle(protocol.ServerDisconnect{}) },
		"the viewer left":         func(_ *testHost, v *testViewer) { v.leave() },
		"screen sharing was lost": func(h *testHost, _ *testViewer) { h.sources[0].failed <- media.ErrPermission },
	} {
		t.Run(name, func(t *testing.T) {
			h := startHost(t)
			v := h.newViewer(t, "user-1")
			v.connect()
			v.awaitVideo()
			injector := h.injector(t, 0)
			typing := injector.typeSlowly(t)
			gone := make(chan bool, 1)
			h.configure(func(h *testHost) {
				h.onViewer = func(name string) {
					if name == "" {
						gone <- injector.isClosed()
					}
				}
			})
			v.sendControl(protocol.Text{Text: "a long text"})
			v.sendControl(protocol.Key{Code: "KeyB", Down: true})
			await(t, typing.started, "typing to start")
			end(h, v)
			await(t, typing.interrupted, "typing to be interrupted")
			if len(gone) != 0 {
				t.Fatal("the viewer was reported gone while its text was being typed")
			}
			typing.finish()
			if closed := await(t, gone, "the viewer to be reported gone"); !closed {
				t.Fatal("the viewer was reported gone while its input still worked")
			}
			if injector.saw("key KeyB true") {
				t.Fatal("a key was pressed after the session ended")
			}
		})
	}
}

func TestTypingDoesNotHoldUpDisconnectingALostViewer(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	injector := h.injector(t, 0)
	typing := injector.typeSlowly(t)
	v.sendControl(protocol.Text{Text: "a long text"})
	await(t, typing.started, "typing to start")
	h.manager.post(func() { h.manager.connectionChanged(h.manager.active, webrtc.PeerConnectionStateDisconnected) })
	h.manager.Disconnect()
	await(t, typing.interrupted, "typing to be interrupted")
	typing.finish()
	v.expectEnd(protocol.EndHostStopped)
}

func loseTheConnection(t *testing.T, h *testHost) *testViewer {
	t.Helper()
	h.configure(func(h *testHost) { h.impatient = true })
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	v.closePeer()
	eventually(t, "the lost session to be dropped", func() bool { return slices.Contains(h.viewerNames(), "") })
	return v
}

func (v *testViewer) renewKey() {
	v.key = trust.NewSigningKey()
	v.grant.ViewerKey = v.key.PublicKey()
}

func TestDisconnectingALostViewerKeepsItOut(t *testing.T) {
	h := startHost(t)
	v := loseTheConnection(t, h)
	h.manager.Disconnect()
	h.expectNoAttempts(t)
	v = v.comeBack()
	v.expectEnd(protocol.EndHostStopped)
	v.renewKey()
	v = v.comeBack()
	v.answer(v.offered())
	v.awaitVideo()
}

func TestDisconnectingEndsTheReconnectOfALostViewer(t *testing.T) {
	h := startHost(t)
	v := loseTheConnection(t, h).comeBack()
	v.offered()
	h.manager.Disconnect()
	v.expectEnd(protocol.EndHostStopped)
	h.expectNoAttempts(t)
}

func TestDisconnectingEndsAReconnectNextToTheSessionItReplaces(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	again := h.newViewer(t, "user-1")
	again.key, again.grant = v.key, v.grant
	again.request()
	again.offered()
	h.manager.Disconnect()
	v.expectEnd(protocol.EndHostStopped)
	again.expectEnd(protocol.EndHostStopped)
	h.expectNoAttempts(t)
}

func TestDisconnectingALostViewerLeavesFreshSessionsAlone(t *testing.T) {
	h := startHost(t)
	lost := loseTheConnection(t, h)
	fresh := h.newViewer(t, "user-1")
	fresh.request()
	offer := fresh.offered()
	h.manager.Disconnect()
	lost.comeBack().expectEnd(protocol.EndHostStopped)
	fresh.answer(offer)
	fresh.awaitVideo()
}

func TestDisconnectingBeforeAnyoneConnectedDoesNothing(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.request()
	offer := v.offered()
	h.manager.Disconnect()
	v.answer(offer)
	v.awaitVideo()
}

func expectNoControl(t *testing.T, h *testHost, v *testViewer) {
	t.Helper()
	injector := h.injector(t, 0)
	eventually(t, "input to close", injector.isClosed)
	before := injector.recorded()
	v.sendControl(protocol.Key{Code: "KeyA", Down: true})
	v.sendPointer(protocol.AbsolutePointer{Sequence: 1}.Encode())
	v.sendControl(protocol.Gamepad{Layout: protocol.GamepadPlayStation})
	want := protocol.GamepadStatus{Layout: protocol.GamepadPlayStation, Status: protocol.GamepadFailed}
	if status := nextControl[protocol.GamepadStatus](v); status != want {
		t.Fatalf("answered %+v", status)
	}
	v.expectAlive()
	if after := injector.recorded(); !slices.Equal(after, before) {
		t.Fatalf("injected %q", after)
	}
}

func TestAViewerWithoutAPictureCannotControl(t *testing.T) {
	h := startHost(t)
	h.configure(func(h *testHost) { h.openErr = media.ErrPermission })
	v := h.newViewer(t, "user-1")
	v.connect()
	if notice := nextControl[protocol.Notice](v); notice.Code != protocol.NoticeScreenPermission {
		t.Fatalf("noticed %s", notice.Code)
	}
	expectNoControl(t, h, v)

	h.configure(func(h *testHost) { h.openErr = nil })
	v.connect()
	v.awaitVideo()
	v.sendControl(protocol.Key{Code: "KeyA", Down: true})
	injector := h.injector(t, 1)
	eventually(t, "input to work again", func() bool { return injector.saw("key KeyA true") })
}

func TestAViewerThatLosesThePictureLosesControl(t *testing.T) {
	h := startHost(t)
	h.configure(func(h *testHost) {
		h.prepare = func() *fakeSource {
			source := newFakeSource()
			if len(h.sources) > 0 {
				source.startErr = fmt.Errorf("restart: %w", media.ErrPermission)
			}
			return source
		}
	})
	v := h.newViewer(t, "user-1")
	v.cursor = protocol.CursorLocal
	v.connect()
	v.awaitVideo()
	injector := h.injector(t, 0)
	v.sendControl(protocol.Key{Code: "ShiftLeft", Down: true})
	eventually(t, "a held key", func() bool { return injector.saw("key ShiftLeft true") })
	v.sendControl(protocol.Gamepad{Layout: protocol.GamepadXbox})
	if status := nextControl[protocol.GamepadStatus](v); status.Status != protocol.GamepadReady {
		t.Fatalf("answered %+v", status)
	}
	h.watcher(t, 0).fail <- errors.New("the cursor is gone")
	if status := nextControl[protocol.GamepadStatus](v); status.Status != protocol.GamepadFailed {
		t.Fatalf("answered %+v", status)
	}
	eventually(t, "the controller to be unplugged", h.gamepad(t, 0).isClosed)
	expectNoControl(t, h, v)
	if !injector.saw("key ShiftLeft false") {
		t.Fatal("a held key survived the loss of the picture")
	}
}
