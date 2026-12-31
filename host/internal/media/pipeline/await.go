package pipeline

import "context"

func Await[T any](ctx context.Context, call func() (T, error), abandon func(T, error)) (T, error) {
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
			abandon(value, err)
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

func AwaitDone(ctx context.Context, call func() error, abandon func(error)) error {
	_, err := Await(ctx, func() (struct{}, error) { return struct{}{}, call() }, func(_ struct{}, err error) { abandon(err) })
	return err
}
