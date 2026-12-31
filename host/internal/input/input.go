package input

import "errors"

var ErrPermission = errors.New("input permission is missing")

type Button int

const (
	ButtonLeft Button = iota
	ButtonMiddle
	ButtonRight
	ButtonBack
	ButtonForward
)

type Injector interface {
	MoveTo(x, y float64) error
	MoveBy(dx, dy int) error
	Button(button Button, down bool) error
	Wheel(dx, dy float64) error
	Key(code string, down bool) error
	Text(text string) error
	Close() error
}

type Interruptible interface {
	Interrupt()
}
