package matching

import (
	"errors"
	"fmt"
)

var (
	ErrUnavailable  = errors.New("this PC's resolution can't be changed right now, so your screen is shared as it is")
	ErrAway         = errors.New("the display is out of reach")
	ErrScalePending = errors.New("Windows hasn't confirmed the new scale yet")
	ErrCustomScale  = errors.New("the effective DPI differs from the scale step")
	ErrScaleChanged = errors.New("the display's scale was changed by somebody else")
)

type Screen struct {
	Device  string `json:"device"`
	Monitor string `json:"monitor"`
}

type Mode struct {
	Width        int  `json:"width"`
	Height       int  `json:"height"`
	Hertz        int  `json:"hertz"`
	Depth        int  `json:"depth"`
	QuarterTurns int  `json:"quarterTurns"`
	Interlaced   bool `json:"interlaced"`
}

type System interface {
	Shared() (screen Screen, scale float64, err error)
	Current(screen Screen) (Mode, error)
	Saved(screen Screen) (Mode, error)
	Modes(screen Screen) ([]Mode, error)
	Check(screen Screen, mode Mode) error
	Show(screen Screen, mode Mode) error
	PutBack(screen Screen, mode Mode) error
	ReadScale(screen Screen) (current Scale, maximum int, err error)
	SetScalePercent(screen Screen, expected Scale, percent int) error
}

func (m Mode) LooksLike(other Mode) bool {
	m.Hertz = other.Hertz
	return m == other
}

func (m Mode) Matches(other Mode) bool {
	return m.LooksLike(other) && distance(m.Hertz, other.Hertz) <= hertzTolerance
}

func (m Mode) String() string { return fmt.Sprintf("%dx%d at %d Hz", m.Width, m.Height, m.Hertz) }
