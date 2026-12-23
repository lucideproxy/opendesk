//go:build darwin

package darwin

import (
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

type demand struct {
	fps   int
	area  int
	limit media.Size
}

type sizer struct {
	rate    rate
	limit   sizeLimit
	bitrate bitrateLimit
	load    loadLimit
}

func newSizer(initial rate, limit sizeLimit) *sizer {
	return &sizer{rate: initial, limit: limit, bitrate: newBitrateLimit(initial.kbps)}
}

func (s *sizer) demand() demand {
	wanted := demand{fps: s.rate.fps, area: largestArea, limit: s.limit.size}
	if !s.limit.keep {
		wanted.area = ladder[max(rungForFrameRate(s.rate.fps), s.bitrate.rung, s.load.rung)].area
	}
	return wanted
}

func (s *sizer) setRate(latest rate) { s.rate = latest }

func (s *sizer) setLimit(latest sizeLimit) { s.limit = latest }

func (s *sizer) review(now time.Time) { s.bitrate.review(s.rate.kbps, now) }

func (s *sizer) encoded(area int, took time.Duration, now time.Time) {
	if s.limit.keep {
		return
	}
	s.load.encoded(area, took, frameInterval(s.rate.fps), now)
}

func (s *sizer) encoderReplaced() { s.load.forgetSamples() }
