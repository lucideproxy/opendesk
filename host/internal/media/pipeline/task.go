package pipeline

import (
	"context"
	"sync"
)

type Task struct {
	cancel  context.CancelFunc
	running sync.WaitGroup
}

func Launch(ctx context.Context, run func(context.Context)) *Task {
	launched := &Task{}
	ctx, launched.cancel = context.WithCancel(ctx)
	launched.running.Go(func() { run(ctx) })
	return launched
}

func (t *Task) Stop() {
	t.cancel()
	t.running.Wait()
}
