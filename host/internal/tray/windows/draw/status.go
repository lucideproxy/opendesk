package draw

import (
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
)

const (
	solid = 0xff000000
	faint = 0x80000000
)

type StatusColors struct{ Mark, Good, Warn raster.Color }

func StatusIcon(size int, signal panel.Signal, colors StatusColors) (pixels []uint32) {
	drawn, times := gridFor(size)
	margin, shown := (size-drawn.size()*times)/2, drawn.badgeFor(signal)
	mark, note := uint32(colors.Mark)|solid, uint32(colors.Good)|solid
	if signal.Dimmed {
		mark = uint32(colors.Mark) | faint
	}
	if signal.NewAccess || signal.Kind == panel.SignalAttention {
		note = uint32(colors.Warn) | solid
	}
	pixels = make([]uint32, size*size)
	for index := range pixels {
		x, y := index%size-margin, index/size-margin
		if x < 0 || y < 0 {
			continue
		}
		x, y = x/times, y/times
		switch {
		case shown.marks(x, y):
			pixels[index] = note
		case drawn.marks(x, y) && !shown.covers(x, y):
			pixels[index] = mark
		}
	}
	return pixels
}

func gridFor(size int) (drawn grid, times int) {
	drawn, times = grids[0], 1
	for _, candidate := range grids {
		if fits := size / candidate.size(); fits*candidate.size() > times*drawn.size() {
			drawn, times = candidate, fits
		}
	}
	return drawn, times
}

func (g grid) badgeFor(signal panel.Signal) badge {
	switch {
	case signal.Kind == panel.SignalConnected:
		return g.person
	case signal.Kind == panel.SignalAttention || signal.NewAccess:
		return g.alert
	default:
		return badge{}
	}
}
