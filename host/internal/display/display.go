package display

import "errors"

var ErrUnavailable = errors.New("the virtual monitor isn't working, so your main screen is shared")

type Monitor interface {
	Resize(size Size) error
	Close() error
}

type Opener func(size Size) (Monitor, error)

type Fitter struct {
	Open        Opener
	Recover     func()
	NeedsSize   bool
	OnByDefault bool
	Unavailable error
}
