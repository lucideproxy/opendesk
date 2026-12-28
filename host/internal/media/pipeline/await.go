package pipeline

import "context"

func Await[T any](ctx context.Context, call func() (T, error), abandon func(T)) (T, error) {
	type outcome struct {
		value T
		err   error
	}
	outcomes := make(chan outcome)
	go func() {
		value, err := call()
		select {
		case outcomes <- outcome{value: value, err: err}:
		case <-ctx.Done():
			if err == nil {
				abandon(value)
			}
		}
	}()
	select {
	case finished := <-outcomes:
		return finished.value, finished.err
	case <-ctx.Done():
		var none T
		return none, ctx.Err()
	}
}

func AwaitDone(ctx context.Context, call func() error) error {
	_, err := Await(ctx, func() (struct{}, error) { return struct{}{}, call() }, func(struct{}) {})
	return err
}
