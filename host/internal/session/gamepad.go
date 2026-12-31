package session

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/gamepad"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

const (
	gamepadSilence  = 500 * time.Millisecond
	gamepadRetry    = 4 * time.Millisecond
	gamepadPatience = time.Second
	gamepadIdle     = time.Hour
)

var errGamepadWithheld = errors.New("the viewer can't see the screen")

type remoteGamepad struct {
	open    gamepad.Opener
	tell    func(protocol.Message)
	log     *slog.Logger
	changed chan struct{}

	lock      sync.Mutex
	wish      *protocol.Gamepad
	sequence  uint32
	state     gamepad.State
	heardAt   time.Time
	withheld  bool
	unplugged chan struct{}

	layout       protocol.GamepadLayout
	controller   gamepad.Controller
	applied      *gamepad.State
	failingSince time.Time
}

func newRemoteGamepad(open gamepad.Opener, tell func(protocol.Message), log *slog.Logger) *remoteGamepad {
	return &remoteGamepad{open: open, tell: tell, log: log, changed: make(chan struct{}, 1), layout: protocol.GamepadOff}
}

func (g *remoteGamepad) request(message protocol.Gamepad) {
	g.lock.Lock()
	g.wish, g.sequence, g.state = &message, message.Sequence, gamepad.State{}
	g.lock.Unlock()
	g.wake()
}

func (g *remoteGamepad) handle(packet protocol.GamepadPacket) {
	g.lock.Lock()
	newer := !g.withheld && protocol.IsNewer(packet.Sequence, g.sequence)
	if newer {
		g.sequence, g.state, g.heardAt = packet.Sequence, gamepad.State(packet.GamepadState), time.Now()
	}
	g.lock.Unlock()
	if newer {
		g.wake()
	}
}

func (g *remoteGamepad) release() {
	g.lock.Lock()
	g.state = gamepad.State{}
	g.lock.Unlock()
	g.wake()
}

func (g *remoteGamepad) withhold() {
	g.lock.Lock()
	g.withheld, g.state = true, gamepad.State{}
	g.lock.Unlock()
	g.wake()
}

func (g *remoteGamepad) isWithheld() bool {
	g.lock.Lock()
	defer g.lock.Unlock()
	return g.withheld
}

func (g *remoteGamepad) admit(ctx context.Context) error {
	g.lock.Lock()
	defer g.lock.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if g.withheld {
		return errGamepadWithheld
	}
	g.unplugged = make(chan struct{})
	return nil
}

func (g *remoteGamepad) awaitUnplugged() {
	g.lock.Lock()
	unplugged := g.unplugged
	g.lock.Unlock()
	if unplugged != nil {
		<-unplugged
	}
}

func (g *remoteGamepad) noteUnplugged() {
	g.lock.Lock()
	defer g.lock.Unlock()
	if g.unplugged != nil {
		close(g.unplugged)
		g.unplugged = nil
	}
}

func (g *remoteGamepad) wake() {
	select {
	case g.changed <- struct{}{}:
	default:
	}
}

func (g *remoteGamepad) takeWish() *protocol.Gamepad {
	g.lock.Lock()
	defer g.lock.Unlock()
	wish := g.wish
	g.wish = nil
	return wish
}

func (g *remoteGamepad) current() gamepad.State {
	g.lock.Lock()
	defer g.lock.Unlock()
	if time.Since(g.heardAt) >= gamepadSilence {
		g.state = gamepad.State{}
	}
	return g.state
}

func (g *remoteGamepad) run(ctx context.Context) {
	defer g.unplug()
	timer := time.NewTimer(gamepadIdle)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-g.changed:
		case <-timer.C:
		}
		if ctx.Err() != nil {
			return
		}
		if g.controller != nil && g.isWithheld() {
			g.answer(g.layout, protocol.GamepadFailed)
			g.unplug()
		}
		if wish := g.takeWish(); wish != nil {
			g.choose(ctx, wish.Layout)
		}
		timer.Reset(g.apply(ctx, g.current()))
	}
}

func (g *remoteGamepad) choose(ctx context.Context, layout protocol.GamepadLayout) {
	if g.controller == nil || g.layout != layout {
		g.unplug()
		if layout == protocol.GamepadOff {
			return
		}
		if err := g.plugIn(ctx, layout); err != nil {
			g.explain(ctx, layout, err)
			return
		}
	}
	g.answer(layout, protocol.GamepadReady)
}

func (g *remoteGamepad) plugIn(ctx context.Context, layout protocol.GamepadLayout) error {
	if g.open == nil {
		return errors.ErrUnsupported
	}
	if g.isWithheld() {
		return errGamepadWithheld
	}
	wanted := gamepad.Xbox
	if layout == protocol.GamepadPlayStation {
		wanted = gamepad.PlayStation
	}
	controller, err := g.open(ctx, wanted)
	if err != nil {
		return err
	}
	g.controller, g.layout = controller, layout
	if err := g.admit(ctx); err != nil {
		g.unplug()
		return err
	}
	g.log.Info("plugged in a virtual controller", "layout", layout)
	return nil
}

func (g *remoteGamepad) explain(ctx context.Context, layout protocol.GamepadLayout, err error) {
	if ctx.Err() != nil {
		return
	}
	g.log.Warn("a virtual controller is unavailable", "layout", layout, "error", err)
	switch {
	case errors.Is(err, gamepad.ErrDriverMissing):
		g.answer(layout, protocol.GamepadDriverMissing)
	case errors.Is(err, errors.ErrUnsupported):
		g.answer(layout, protocol.GamepadUnsupported)
	default:
		g.answer(layout, protocol.GamepadFailed)
	}
}

func (g *remoteGamepad) answer(layout protocol.GamepadLayout, status protocol.GamepadStatusCode) {
	g.tell(protocol.GamepadStatus{Layout: layout, Status: status})
}

func (g *remoteGamepad) apply(ctx context.Context, state gamepad.State) time.Duration {
	if g.controller == nil || ctx.Err() != nil {
		return gamepadIdle
	}
	if g.applied == nil || *g.applied != state {
		if err := g.controller.Update(ctx, state); err != nil {
			return g.retry(err)
		}
		g.applied, g.failingSince = &state, time.Time{}
	}
	if state == (gamepad.State{}) {
		return gamepadIdle
	}
	return gamepadSilence
}

func (g *remoteGamepad) retry(err error) time.Duration {
	g.applied = nil
	if g.failingSince.IsZero() {
		g.failingSince = time.Now()
	}
	if time.Since(g.failingSince) < gamepadPatience {
		return gamepadRetry
	}
	g.log.Warn("the virtual controller stopped working", "error", err)
	g.answer(g.layout, protocol.GamepadFailed)
	g.unplug()
	return gamepadIdle
}

func (g *remoteGamepad) unplug() {
	if g.controller == nil {
		return
	}
	if err := g.controller.Close(); err != nil {
		g.log.Warn("could not unplug the virtual controller cleanly", "error", err)
	}
	g.controller, g.layout, g.applied, g.failingSince = nil, protocol.GamepadOff, nil, time.Time{}
	g.noteUnplugged()
}
