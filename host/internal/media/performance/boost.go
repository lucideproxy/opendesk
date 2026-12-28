package performance

import (
	"log/slog"
	"sync"
)

type Step struct {
	Name  string
	Begin func() (end func() error, err error)
}

type Boost struct {
	steps []Step
	lock  sync.Mutex
	users int
	begun []running
}

type running struct {
	name string
	end  func() error
}

func NewBoost(steps ...Step) *Boost { return &Boost{steps: steps} }

func (b *Boost) Acquire() (release func()) {
	b.lock.Lock()
	defer b.lock.Unlock()
	if b.users++; b.users == 1 {
		b.begin()
	}
	return sync.OnceFunc(b.release)
}

func (b *Boost) begin() {
	for _, step := range b.steps {
		end, err := step.Begin()
		if err != nil {
			slog.Debug("sharing the screen without one of its optimizations", "optimization", step.Name, "error", err)
			continue
		}
		b.begun = append(b.begun, running{name: step.Name, end: end})
	}
}

func (b *Boost) release() {
	b.lock.Lock()
	defer b.lock.Unlock()
	if b.users--; b.users > 0 {
		return
	}
	for index := len(b.begun) - 1; index >= 0; index-- {
		if err := b.begun[index].end(); err != nil {
			slog.Debug("could not undo an optimization", "optimization", b.begun[index].name, "error", err)
		}
	}
	b.begun = nil
}
