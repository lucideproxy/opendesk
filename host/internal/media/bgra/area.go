package bgra

import "github.com/lucideproxy/opendesk/host/internal/media"

type Area struct {
	X, Y int
	Size media.Size
}

func (a Area) Empty() bool { return a.Size.Width <= 0 || a.Size.Height <= 0 }

func (a Area) Within(bounds media.Size) Area {
	left, top := max(a.X, 0), max(a.Y, 0)
	right, bottom := min(a.X+a.Size.Width, bounds.Width), min(a.Y+a.Size.Height, bounds.Height)
	return Area{X: left, Y: top, Size: media.Size{Width: max(right-left, 0), Height: max(bottom-top, 0)}}
}

func (a Area) Turned(bounds media.Size, quarterTurns int) Area {
	turned := Area{X: a.X, Y: a.Y, Size: Turned(a.Size, quarterTurns)}
	switch normalized(quarterTurns) {
	case 1:
		turned.X, turned.Y = bounds.Height-a.Y-a.Size.Height, a.X
	case 2:
		turned.X, turned.Y = bounds.Width-a.X-a.Size.Width, bounds.Height-a.Y-a.Size.Height
	case 3:
		turned.X, turned.Y = a.Y, bounds.Width-a.X-a.Size.Width
	}
	return turned
}
