package encoding

import (
	"errors"
	"log/slog"
	"time"
)

const longestCall = 5 * time.Second

var errStuck = errors.New("the video encoder stopped responding")

type thread struct {
	calls chan func()
	ended chan struct{}
	stuck bool
}

func startThread(enter func() (leave func(), err error)) (*thread, error) {
	started := &thread{calls: make(chan func(), 1), ended: make(chan struct{})}
	entered := make(chan error, 1)
	go func() {
		defer close(started.ended)
		leave, err := enter()
		entered <- err
		if err != nil {
			return
		}
		defer leave()
		for call := range started.calls {
			call()
		}
	}()
	return started, <-entered
}

func on[T any](t *thread, call func() (T, error), abandon func(T)) (T, error) {
	type outcome struct {
		value T
		err   error
	}
	var none T
	if t.stuck {
		return none, errStuck
	}
	outcomes, abandoned := make(chan outcome), make(chan struct{})
	t.calls <- func() {
		value, err := call()
		select {
		case outcomes <- outcome{value: value, err: err}:
		case <-abandoned:
			if err == nil {
				abandon(value)
			}
		}
	}
	patience := time.NewTimer(longestCall)
	defer patience.Stop()
	select {
	case finished := <-outcomes:
		return finished.value, finished.err
	case <-patience.C:
		t.stuck = true
		close(abandoned)
		return none, errStuck
	}
}

func (t *thread) do(call func() error) error {
	_, err := on(t, func() (struct{}, error) { return struct{}{}, call() }, func(struct{}) {})
	return err
}

func (t *thread) finish(last func()) {
	t.calls <- last
	close(t.calls)
	if t.stuck {
		return
	}
	select {
	case <-t.ended:
	case <-time.After(longestCall):
		slog.Warn("not waiting for the video encoder to stop")
	}
}
