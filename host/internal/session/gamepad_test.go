package session

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/gamepad"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

type fakeGamepad struct {
	layout gamepad.Layout

	lock   sync.Mutex
	err    error
	states []gamepad.State
	closed bool
}

func (f *fakeGamepad) Update(_ context.Context, state gamepad.State) error {
	f.lock.Lock()
	defer f.lock.Unlock()
	if f.err != nil {
		return f.err
	}
	f.states = append(f.states, state)
	return nil
}

func (f *fakeGamepad) Close() error {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.closed = true
	return nil
}

func (f *fakeGamepad) failWith(err error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.err = err
}

func (f *fakeGamepad) isClosed() bool {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.closed
}

func (f *fakeGamepad) received() []gamepad.State {
	f.lock.Lock()
	defer f.lock.Unlock()
	return slices.Clone(f.states)
}

type gamepadBench struct {
	t       *testing.T
	remote  *remoteGamepad
	plugged []*fakeGamepad
	answers []protocol.GamepadStatus
	openErr error
	stop    context.CancelFunc
}

func onGamepadBench(t *testing.T, try func(*gamepadBench)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		bench := &gamepadBench{t: t}
		open := func(_ context.Context, layout gamepad.Layout) (gamepad.Controller, error) {
			if bench.openErr != nil {
				return nil, bench.openErr
			}
			opened := &fakeGamepad{layout: layout}
			bench.plugged = append(bench.plugged, opened)
			return opened, nil
		}
		tell := func(message protocol.Message) {
			bench.answers = append(bench.answers, message.(protocol.GamepadStatus))
		}
		bench.remote = newRemoteGamepad(open, tell, slog.New(slog.DiscardHandler))
		ctx, stop := context.WithCancel(t.Context())
		bench.stop = stop
		defer stop()
		go bench.remote.run(ctx)
		try(bench)
		stop()
		synctest.Wait()
		for index, controller := range bench.plugged {
			if !controller.isClosed() {
				t.Errorf("virtual controller %d is still plugged in", index)
			}
		}
	})
}

func (b *gamepadBench) ask(layout protocol.GamepadLayout, sequence uint32) {
	b.remote.request(protocol.Gamepad{Layout: layout, Sequence: sequence})
	synctest.Wait()
}

func (b *gamepadBench) press(sequence, buttons uint32) {
	b.remote.handle(protocol.GamepadPacket{Sequence: sequence, GamepadState: protocol.GamepadState{Buttons: buttons}})
	synctest.Wait()
}

func (b *gamepadBench) expectButtons(controller int, want ...uint32) {
	b.t.Helper()
	var got []uint32
	for _, state := range b.plugged[controller].received() {
		got = append(got, state.Buttons)
	}
	if !slices.Equal(got, want) {
		b.t.Fatalf("controller %d received buttons %v, want %v", controller, got, want)
	}
}

func (b *gamepadBench) expectAnswers(want ...protocol.GamepadStatus) {
	b.t.Helper()
	if !slices.Equal(b.answers, want) {
		b.t.Fatalf("answered %v, want %v", b.answers, want)
	}
}

func TestNothingIsPluggedInUntilAViewerAsks(t *testing.T) {
	onGamepadBench(t, func(b *gamepadBench) {
		b.press(1, 1)
		if len(b.plugged) != 0 || len(b.answers) != 0 {
			t.Fatal("a packet alone plugged in a controller")
		}
	})
}

func TestStatesReachTheControllerInOrder(t *testing.T) {
	onGamepadBench(t, func(b *gamepadBench) {
		b.ask(protocol.GamepadPlayStation, 0)
		b.press(1, 1)
		b.press(3, 2)
		b.press(2, 4)
		b.press(4, 2)
		if b.plugged[0].layout != gamepad.PlayStation {
			t.Fatalf("plugged in layout %v", b.plugged[0].layout)
		}
		b.expectButtons(0, 0, 1, 2)
		b.expectAnswers(protocol.GamepadStatus{Layout: protocol.GamepadPlayStation, Status: protocol.GamepadReady})
	})
}

func TestAskingAgainReleasesEverythingAndKeepsTheController(t *testing.T) {
	onGamepadBench(t, func(b *gamepadBench) {
		b.ask(protocol.GamepadXbox, 0)
		b.press(5, 1)
		b.ask(protocol.GamepadXbox, 9)
		b.press(8, 1)
		b.expectButtons(0, 0, 1, 0)
		b.press(10, 2)
		b.expectButtons(0, 0, 1, 0, 2)
		if len(b.plugged) != 1 {
			t.Fatalf("plugged in %d controllers", len(b.plugged))
		}
	})
}

func TestSilenceReleasesEverythingUntilTheNextPacket(t *testing.T) {
	onGamepadBench(t, func(b *gamepadBench) {
		b.ask(protocol.GamepadXbox, 0)
		b.press(1, 1)
		time.Sleep(gamepadSilence / 2)
		b.press(2, 1)
		time.Sleep(gamepadSilence - time.Millisecond)
		synctest.Wait()
		b.expectButtons(0, 0, 1)
		time.Sleep(time.Millisecond)
		synctest.Wait()
		b.expectButtons(0, 0, 1, 0)
		b.press(3, 1)
		b.expectButtons(0, 0, 1, 0, 1)
	})
}

func TestReleaseLetsGoOfTheController(t *testing.T) {
	onGamepadBench(t, func(b *gamepadBench) {
		b.ask(protocol.GamepadXbox, 0)
		b.press(1, 1)
		b.remote.release()
		synctest.Wait()
		b.expectButtons(0, 0, 1, 0)
	})
}

func TestChangingTheLayoutAndTurningItOff(t *testing.T) {
	onGamepadBench(t, func(b *gamepadBench) {
		b.ask(protocol.GamepadXbox, 0)
		b.ask(protocol.GamepadPlayStation, 0)
		if len(b.plugged) != 2 || !b.plugged[0].isClosed() || b.plugged[1].isClosed() {
			t.Fatal("the first controller was not replaced")
		}
		b.ask(protocol.GamepadOff, 0)
		if !b.plugged[1].isClosed() {
			t.Fatal("the controller stayed plugged in")
		}
		b.press(1, 1)
		b.expectButtons(1, 0)
		b.expectAnswers(
			protocol.GamepadStatus{Layout: protocol.GamepadXbox, Status: protocol.GamepadReady},
			protocol.GamepadStatus{Layout: protocol.GamepadPlayStation, Status: protocol.GamepadReady})
	})
}

func TestTheViewerHearsWhyThereIsNoController(t *testing.T) {
	for want, err := range map[protocol.GamepadStatusCode]error{
		protocol.GamepadDriverMissing: gamepad.ErrDriverMissing,
		protocol.GamepadUnsupported:   errors.ErrUnsupported,
		protocol.GamepadFailed:        errors.New("broken"),
	} {
		onGamepadBench(t, func(b *gamepadBench) {
			b.openErr = err
			b.ask(protocol.GamepadXbox, 0)
			b.press(1, 1)
			b.expectAnswers(protocol.GamepadStatus{Layout: protocol.GamepadXbox, Status: want})
		})
	}
}

func TestARefusedUpdateIsTriedAgain(t *testing.T) {
	onGamepadBench(t, func(b *gamepadBench) {
		b.ask(protocol.GamepadXbox, 0)
		b.plugged[0].failWith(errors.New("not reading"))
		b.press(1, 1)
		b.plugged[0].failWith(nil)
		time.Sleep(gamepadRetry)
		synctest.Wait()
		b.expectButtons(0, 0, 1)
	})
}

func TestABrokenControllerIsGivenUp(t *testing.T) {
	onGamepadBench(t, func(b *gamepadBench) {
		b.ask(protocol.GamepadXbox, 0)
		b.plugged[0].failWith(errors.New("gone"))
		b.press(1, 1)
		time.Sleep(gamepadPatience + gamepadRetry)
		synctest.Wait()
		if !b.plugged[0].isClosed() {
			t.Fatal("the broken controller stayed plugged in")
		}
		b.expectAnswers(
			protocol.GamepadStatus{Layout: protocol.GamepadXbox, Status: protocol.GamepadReady},
			protocol.GamepadStatus{Layout: protocol.GamepadXbox, Status: protocol.GamepadFailed})
		b.ask(protocol.GamepadXbox, 1)
		b.expectButtons(1, 0)
	})
}

func (h *testHost) gamepad(t *testing.T, index int) *fakeGamepad {
	t.Helper()
	var controller *fakeGamepad
	eventually(t, "a virtual controller", func() bool {
		h.lock.Lock()
		defer h.lock.Unlock()
		if len(h.gamepads) <= index {
			return false
		}
		controller = h.gamepads[index]
		return true
	})
	return controller
}

func pressed(buttons, sequence uint32) []byte {
	return protocol.GamepadPacket{Sequence: sequence, GamepadState: protocol.GamepadState{Buttons: buttons}}.Encode()
}

func TestAControllingViewerDrivesAVirtualController(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	v.sendControl(protocol.Gamepad{Layout: protocol.GamepadXbox})
	if status := nextControl[protocol.GamepadStatus](v); status.Status != protocol.GamepadReady {
		t.Fatalf("answered %+v", status)
	}
	controller, sequence := h.gamepad(t, 0), uint32(0)
	eventually(t, "a button", func() bool {
		sequence++
		v.sendPointer(pressed(gamepad.ButtonSouth, sequence))
		return slices.Contains(controller.received(), gamepad.State{Buttons: gamepad.ButtonSouth})
	})
	v.leave()
	eventually(t, "the controller to be unplugged", controller.isClosed)
}

func TestAWatchingViewerGetsNoVirtualController(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.grant.Permissions = []trust.Permission{trust.PermissionView}
	v.connect()
	v.awaitVideo()
	v.sendControl(protocol.Gamepad{Layout: protocol.GamepadXbox})
	v.sendPointer(pressed(gamepad.ButtonSouth, 1))
	v.sendControl(protocol.Ping{ID: 1})
	nextControl[protocol.Pong](v)
	nextControl[protocol.Stats](v)
	h.configure(func(h *testHost) {
		if len(h.gamepads) != 0 {
			t.Error("a view only session plugged in a controller")
		}
	})
}
