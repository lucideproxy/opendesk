package windows

import (
	"errors"
	"fmt"

	"github.com/lucideproxy/opendesk/host/internal/cursor/shapes"
)

var errUnreadable = errors.New("the system cursor image could not be read")

type pixels struct {
	bgra          []byte
	width, height int
}

type cursorImage struct {
	mask               pixels
	color              pixels
	hotspotX, hotspotY int
}

type painted uint8

const (
	clearPixel painted = iota
	inkPixel
	invertingPixel
)

type rgba [shapes.BytesPerPixel]byte

var (
	black = rgba{0, 0, 0, 255}
	white = rgba{255, 255, 255, 255}
)

type canvas struct {
	colors        []rgba
	kinds         []painted
	width, height int
}

func (c cursorImage) paint() (canvas, error) {
	switch {
	case c.color.bgra == nil:
		if c.mask.height%2 != 0 {
			return canvas{}, fmt.Errorf("%w: its mask is %d rows high", errUnreadable, c.mask.height)
		}
		return c.paintMonochrome(), nil
	case c.color.width != c.mask.width || c.color.height > c.mask.height:
		return canvas{}, fmt.Errorf("%w: its mask and colors differ in size", errUnreadable)
	case c.color.hasAlpha():
		return c.paintAlpha(), nil
	default:
		return c.paintMasked(), nil
	}
}

func (c cursorImage) side() int {
	if c.color.bgra == nil {
		return max(c.mask.width, c.mask.height/2)
	}
	return max(c.color.width, c.color.height)
}

func (p pixels) set(at int) bool { return p.bgra[at*shapes.BytesPerPixel] >= 128 }

func (p pixels) rgb(at int) (r, g, b byte) {
	offset := at * shapes.BytesPerPixel
	return p.bgra[offset+2], p.bgra[offset+1], p.bgra[offset]
}

func (p pixels) hasAlpha() bool {
	for offset := 3; offset < len(p.bgra); offset += shapes.BytesPerPixel {
		if p.bgra[offset] != 0 {
			return true
		}
	}
	return false
}

func newCanvas(width, height int) canvas {
	return canvas{
		colors: make([]rgba, width*height), kinds: make([]painted, width*height),
		width: width, height: height,
	}
}

func (c canvas) put(at int, kind painted, color rgba) { c.kinds[at], c.colors[at] = kind, color }

func (c cursorImage) paintMonochrome() canvas {
	painting := newCanvas(c.mask.width, c.mask.height/2)
	size := painting.width * painting.height
	for at := range size {
		keeps, flips := c.mask.set(at), c.mask.set(size+at)
		switch {
		case keeps && flips:
			painting.put(at, invertingPixel, black)
		case flips:
			painting.put(at, inkPixel, white)
		case !keeps:
			painting.put(at, inkPixel, black)
		}
	}
	return painting
}

func (c cursorImage) paintAlpha() canvas {
	painting := newCanvas(c.color.width, c.color.height)
	for at := range painting.kinds {
		alpha := c.color.bgra[at*shapes.BytesPerPixel+3]
		if alpha == 0 {
			continue
		}
		r, g, b := c.color.rgb(at)
		premultiply := func(channel byte) byte { return byte((int(channel)*int(alpha) + 127) / 255) }
		painting.put(at, inkPixel, rgba{premultiply(r), premultiply(g), premultiply(b), alpha})
	}
	return painting
}

func (c cursorImage) paintMasked() canvas {
	painting := newCanvas(c.color.width, c.color.height)
	for at := range painting.kinds {
		r, g, b := c.color.rgb(at)
		switch {
		case !c.mask.set(at):
			painting.put(at, inkPixel, rgba{r, g, b, 255})
		case r|g|b != 0:
			painting.put(at, invertingPixel, black)
		}
	}
	return painting
}

func (c canvas) inverts() bool {
	for _, kind := range c.kinds {
		if kind == invertingPixel {
			return true
		}
	}
	return false
}

func (c canvas) outlined() (canvas, int) {
	if !c.inverts() {
		return c, 0
	}
	const margin = 1
	outlined := newCanvas(c.width+2*margin, c.height+2*margin)
	for y := range c.height {
		for x := range c.width {
			from, to := y*c.width+x, (y+margin)*outlined.width+x+margin
			outlined.put(to, c.kinds[from], c.colors[from])
		}
	}
	for y := range outlined.height {
		for x := range outlined.width {
			at := y*outlined.width + x
			if outlined.kinds[at] == clearPixel && outlined.touchesInverting(x, y) {
				outlined.put(at, inkPixel, white)
			}
		}
	}
	return outlined, margin
}

func (c canvas) touchesInverting(x, y int) bool {
	for row := max(y-1, 0); row <= min(y+1, c.height-1); row++ {
		for column := max(x-1, 0); column <= min(x+1, c.width-1); column++ {
			if c.kinds[row*c.width+column] == invertingPixel {
				return true
			}
		}
	}
	return false
}

func pointScale(largerSide int, displayScale float64) float64 {
	if largerSide <= standardSide {
		return 1
	}
	return displayScale
}

func (c cursorImage) look(scale float64, into *shapes.Look) error {
	painting, err := c.paint()
	if err != nil {
		return err
	}
	scale = pointScale(max(painting.width, painting.height), scale)
	painting, margin := painting.outlined()
	if painting.width > shapes.MaxPixelSide || painting.height > shapes.MaxPixelSide {
		return fmt.Errorf("%w: it is %d by %d pixels", errUnreadable, painting.width, painting.height)
	}
	into.Width, into.Height = float64(painting.width)/scale, float64(painting.height)/scale
	into.Hotspot = shapes.Point{X: float64(c.hotspotX+margin) / scale, Y: float64(c.hotspotY+margin) / scale}
	into.Pixels.Resize(painting.width, painting.height)
	for at, color := range painting.colors {
		copy(into.Pixels.Data[at*shapes.BytesPerPixel:], color[:])
	}
	return nil
}
