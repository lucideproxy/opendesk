package session

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/lucideproxy/opendesk/host/internal/input"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

type remoteInput struct {
	report func(error)
	ctx    context.Context
	cancel context.CancelFunc

	lock     sync.Mutex
	injector input.Injector
	allowed  bool
	stopped  bool
	keys     []string
	buttons  []input.Button
	pointer  pointerProgress
}

type pointerProgress struct {
	started        bool
	sequence       uint32
	totalX, totalY int32
}

func (p *pointerProgress) advance(sequence uint32) bool {
	if p.started && !protocol.IsNewer(sequence, p.sequence) {
		return false
	}
	p.started, p.sequence = true, sequence
	return true
}

func (p *pointerProgress) travel(packet protocol.RelativePointer) (dx, dy int) {
	dx, dy = int(packet.TotalX-p.totalX), int(packet.TotalY-p.totalY)
	p.totalX, p.totalY = packet.TotalX, packet.TotalY
	return dx, dy
}

func newRemoteInput(report func(error)) *remoteInput {
	ctx, cancel := context.WithCancel(context.Background())
	return &remoteInput{report: report, ctx: ctx, cancel: cancel}
}

func (r *remoteInput) attach(injector input.Injector) error {
	r.lock.Lock()
	defer r.lock.Unlock()
	if r.stopped {
		return injector.Close()
	}
	r.injector = injector
	if typist, ok := injector.(input.Interruptible); ok {
		context.AfterFunc(r.ctx, typist.Interrupt)
	}
	return nil
}

func (r *remoteInput) allow() {
	r.lock.Lock()
	defer r.lock.Unlock()
	r.allowed = true
}

func (r *remoteInput) handleControl(message protocol.Message) {
	r.inject(func(injector input.Injector) error {
		switch message := message.(type) {
		case protocol.Key:
			return r.key(injector, message)
		case protocol.Text:
			return injector.Text(message.Text)
		case protocol.Button:
			return r.button(injector, message)
		case protocol.Wheel:
			return injector.Wheel(message.DX, message.DY)
		case protocol.Release:
			return r.letGo(injector)
		default:
			return nil
		}
	})
}

func (r *remoteInput) handlePointer(packet protocol.PointerPacket) {
	if move := r.planMove(packet); move != nil {
		r.inject(move)
	}
}

func (r *remoteInput) planMove(packet protocol.PointerPacket) func(input.Injector) error {
	r.lock.Lock()
	defer r.lock.Unlock()
	if !r.pointer.advance(packet.Order()) {
		return nil
	}
	switch packet := packet.(type) {
	case protocol.AbsolutePointer:
		x, y := packet.Fractions()
		return func(injector input.Injector) error { return injector.MoveTo(x, y) }
	case protocol.RelativePointer:
		dx, dy := r.pointer.travel(packet)
		return func(injector input.Injector) error { return injector.MoveBy(dx, dy) }
	default:
		return nil
	}
}

func (r *remoteInput) release() { r.inject(r.letGo) }

func (r *remoteInput) stop() error {
	r.cancel()
	r.lock.Lock()
	defer r.lock.Unlock()
	if r.stopped {
		return nil
	}
	r.stopped = true
	if r.injector == nil {
		return nil
	}
	err := errors.Join(r.letGo(r.injector), r.injector.Close())
	r.injector = nil
	return err
}

func (r *remoteInput) inject(action func(input.Injector) error) {
	r.lock.Lock()
	if r.injector == nil || !r.allowed || r.ctx.Err() != nil {
		r.lock.Unlock()
		return
	}
	err := action(r.injector)
	r.lock.Unlock()
	r.report(err)
}

func (r *remoteInput) key(injector input.Injector, message protocol.Key) error {
	index := slices.Index(r.keys, message.Code)
	if !message.Down {
		if index < 0 {
			return nil
		}
		r.keys = slices.Delete(r.keys, index, index+1)
		return injector.Key(message.Code, false)
	}
	if err := injector.Key(message.Code, true); err != nil {
		return err
	}
	if index < 0 {
		r.keys = append(r.keys, message.Code)
	}
	return nil
}

func (r *remoteInput) button(injector input.Injector, message protocol.Button) error {
	var moveErr error
	if position, ok := message.Position(); ok {
		moveErr = injector.MoveTo(position.Fractions())
	}
	button := input.Button(message.Button)
	index := slices.Index(r.buttons, button)
	if message.Down == (index >= 0) {
		return moveErr
	}
	if !message.Down {
		r.buttons = slices.Delete(r.buttons, index, index+1)
		return errors.Join(moveErr, injector.Button(button, false))
	}
	if moveErr != nil {
		return moveErr
	}
	if err := injector.Button(button, true); err != nil {
		return err
	}
	r.buttons = append(r.buttons, button)
	return nil
}

func (r *remoteInput) letGo(injector input.Injector) error {
	var failures []error
	for _, button := range slices.Backward(r.buttons) {
		failures = append(failures, injector.Button(button, false))
	}
	for _, code := range slices.Backward(r.keys) {
		failures = append(failures, injector.Key(code, false))
	}
	r.buttons, r.keys = nil, nil
	return errors.Join(failures...)
}
