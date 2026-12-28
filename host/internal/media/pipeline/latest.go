package pipeline

type Latest[T any] chan T

func NewLatest[T any]() Latest[T] { return make(Latest[T], 1) }

func (l Latest[T]) Set(value T) {
	select {
	case <-l:
	default:
	}
	l <- value
}
