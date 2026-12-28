package encoding

import (
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

type Event int

const (
	NoEvent Event = iota
	NeedsInput
	HasOutput
	OtherEvent
)

type asynchronous struct {
	Transform
	next    func() (Event, error)
	inputs  int
	outputs int
}

func Asynchronous(transform Transform, next func() (Event, error)) Transform {
	return &asynchronous{Transform: transform, next: next}
}

func (a *asynchronous) Ready() (input, output bool, err error) {
	for {
		event, err := a.next()
		if err != nil {
			return false, false, err
		}
		switch event {
		case NoEvent:
			return a.inputs > 0, a.outputs > 0, nil
		case NeedsInput:
			a.inputs++
		case HasOutput:
			a.outputs++
		}
	}
}

func (a *asynchronous) Put(shown *surface.Surface, at, duration time.Duration) error {
	a.inputs--
	return a.Transform.Put(shown, at, duration)
}

func (a *asynchronous) Take() (Encoded, error) {
	a.outputs--
	return a.Transform.Take()
}
