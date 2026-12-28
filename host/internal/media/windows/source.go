//go:build windows

package windows

import (
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/capture"
	"github.com/lucideproxy/opendesk/host/internal/media/encoding"
	"github.com/lucideproxy/opendesk/host/internal/media/performance"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

var (
	history = encoding.NewHistory()
	boost   = performance.NewBoost(fullSpeed, higherPriority, preciseClock)
)

func NewScreenSource() media.Source {
	ceiling := encoding.NewCeiling()
	return newSource(capture.Open(&desktop{}, ceiling.Area), ceiling)
}

func NewPatternSource() media.Source {
	return newSource(pipeline.OpenPattern(surface.NewCanvasPool), encoding.NewCeiling())
}

func newSource(open pipeline.FeedOpener[*surface.Surface], ceiling *encoding.Ceiling) media.Source {
	return pipeline.NewSource(performance.WhileOpen(boost, open),
		encoding.NewFactory(mediaFoundation{}, history, ceiling))
}
