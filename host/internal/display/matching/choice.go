package matching

import (
	"cmp"
	"math"
	"slices"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

const (
	leastLongSide   = 1024
	leastShortSide  = 720
	leastViewerSide = 800
	hertzTolerance  = 1
	smoothHertz     = 60

	shapeWeight  = 4
	hertzWeight  = 0.25
	unusualSize  = 0.5
	worthAChange = 0.15
)

var standardSizes = []display.Size{
	{Width: 3840, Height: 2400}, {Width: 3840, Height: 2160}, {Width: 2560, Height: 1600}, {Width: 2560, Height: 1440},
	{Width: 1920, Height: 1200}, {Width: 1920, Height: 1080}, {Width: 1680, Height: 1050}, {Width: 1600, Height: 900},
	{Width: 1440, Height: 900}, {Width: 1280, Height: 800}, {Width: 1280, Height: 720},
}

type area struct{ width, height float64 }

func pixels(size display.Size, scale float64, original Mode) area {
	short, long := float64(min(size.Width, size.Height)), float64(max(size.Width, size.Height))
	scale *= max(1, leastViewerSide/short)
	if original.Width < original.Height {
		return area{width: short * scale, height: long * scale}
	}
	return area{width: long * scale, height: short * scale}
}

func better(wanted area, shown, original Mode, offered []Mode) []Mode {
	cost := func(mode Mode) float64 { return misfit(wanted, mode) + mode.strangeness(original) }
	limit := cost(shown) - worthAChange
	options := []Mode{original}
	for _, mode := range offered {
		if mode.isUseful() && mode.keepsPictureOf(original) {
			options = append(options, mode)
		}
	}
	options = slices.DeleteFunc(options, func(mode Mode) bool { return cost(mode) > limit })
	slices.SortStableFunc(options, func(a, b Mode) int {
		return cmp.Or(
			cmp.Compare(cost(a), cost(b)),
			cmp.Compare(distance(a.Hertz, original.Hertz), distance(b.Hertz, original.Hertz)),
		)
	})
	return options
}

func misfit(wanted area, mode Mode) float64 {
	across, down := wanted.width/float64(mode.Width), wanted.height/float64(mode.Height)
	return shapeWeight*math.Abs(math.Log(across/down)) + math.Abs(math.Log(across*down))/2
}

func (m Mode) strangeness(original Mode) float64 {
	var cost float64
	if m.hasKnownRate() && original.hasKnownRate() && distance(m.Hertz, original.Hertz) > hertzTolerance {
		cost = hertzWeight * math.Abs(math.Log(float64(m.Hertz)/float64(original.Hertz)))
	}
	if !m.isStandard() && !m.LooksLike(original) {
		cost += unusualSize
	}
	return cost
}

func (m Mode) hasKnownRate() bool { return m.Hertz > 1 }

func (m Mode) isStandard() bool {
	return slices.Contains(standardSizes, display.Size{Width: max(m.Width, m.Height), Height: min(m.Width, m.Height)})
}

func (m Mode) isUseful() bool {
	return max(m.Width, m.Height) >= leastLongSide && min(m.Width, m.Height) >= leastShortSide
}

func (m Mode) keepsPictureOf(original Mode) bool {
	return m.Depth == original.Depth && m.QuarterTurns == original.QuarterTurns &&
		m.Interlaced == original.Interlaced && m.Hertz >= min(original.Hertz, smoothHertz)-hertzTolerance
}

func distance(a, b int) int { return max(a-b, b-a) }
