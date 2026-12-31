package capture

import (
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

const (
	slackDivisor = 4
	stepDivisor  = 32
)

type limiter struct {
	due    time.Time
	latest time.Time
}

func (l *limiter) taken(shown Update, fps int) {
	interval := pipeline.FrameInterval(fps)
	regular, soonest := l.due.Add(interval), shown.At.Add(interval-interval/slackDivisor)
	inStep := !shown.Skipped && (shown.At.Sub(l.latest)-interval).Abs() < interval/stepDivisor
	l.due, l.latest = regular, shown.At
	if inStep || soonest.After(regular) {
		l.due = soonest
	}
}
