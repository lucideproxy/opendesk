package gamepad

import (
	"context"
	"errors"
)

var ErrDriverMissing = errors.New("no virtual controller driver is installed")

type Layout int

const (
	Xbox Layout = iota
	PlayStation
)

const (
	ButtonSouth uint32 = 1 << iota
	ButtonEast
	ButtonWest
	ButtonNorth
	ButtonLeftShoulder
	ButtonRightShoulder
	_
	_
	ButtonSelect
	ButtonStart
	ButtonLeftStick
	ButtonRightStick
	ButtonUp
	ButtonDown
	ButtonLeft
	ButtonRight
	ButtonHome
	ButtonTouchpad
)

type State struct {
	Buttons      uint32
	LeftTrigger  uint8
	RightTrigger uint8
	LeftX        int16
	LeftY        int16
	RightX       int16
	RightY       int16
}

type Controller interface {
	Update(ctx context.Context, state State) error
	Close() error
}

type Opener func(ctx context.Context, layout Layout) (Controller, error)
