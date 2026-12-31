package matching

import (
	"cmp"
	"math"
	"slices"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

const (
	leastLongSide  = 1024
	leastShortSide = 720
	hertzTolerance = 1

	shapeWeight    = 4
	enlargedWeight = 2
	worthAChange   = 0.15
)

type area struct{ width, height float64 }

func pixels(size display.Size, scale float64) area {
	return area{width: float64(size.Width) * scale, height: float64(size.Height) * scale}
}

func better(wanted area, shown, original Mode, offered []Mode) []Mode {
	limit := misfit(wanted, shown) - worthAChange
	options := []Mode{original}
	for _, mode := range offered {
		if mode.isUseful() && mode.keepsPictureOf(original) {
			options = append(options, mode)
		}
	}
	options = slices.DeleteFunc(options, func(mode Mode) bool { return misfit(wanted, mode) > limit })
	slices.SortStableFunc(options, func(a, b Mode) int {
		return cmp.Or(
			cmp.Compare(misfit(wanted, a), misfit(wanted, b)),
			cmp.Compare(distance(a.Hertz, original.Hertz), distance(b.Hertz, original.Hertz)),
		)
	})
	return options
}

func misfit(wanted area, mode Mode) float64 {
	across, down := wanted.width/float64(mode.Width), wanted.height/float64(mode.Height)
	zoom := min(across, down)
	unused := math.Log(max(across, down) / zoom)
	if zoom > 1 {
		return shapeWeight*unused + enlargedWeight*math.Log(zoom)
	}
	return shapeWeight*unused - math.Log(zoom)
}

func (m Mode) isUseful() bool {
	return max(m.Width, m.Height) >= leastLongSide && min(m.Width, m.Height) >= leastShortSide
}

func (m Mode) keepsPictureOf(original Mode) bool {
	return m.Depth == original.Depth && m.QuarterTurns == original.QuarterTurns &&
		m.Interlaced == original.Interlaced && distance(m.Hertz, original.Hertz) <= hertzTolerance
}

func distance(a, b int) int { return max(a-b, b-a) }
