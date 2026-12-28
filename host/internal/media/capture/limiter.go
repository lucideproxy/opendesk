package capture

import (
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

const slackDivisor = 4

type limiter struct{ due time.Time }

func (l *limiter) taken(now time.Time, fps int) {
	interval := pipeline.FrameInterval(fps)
	regular, soonest := l.due.Add(interval), now.Add(interval-interval/slackDivisor)
	l.due = regular
	if soonest.After(regular) {
		l.due = soonest
	}
}
