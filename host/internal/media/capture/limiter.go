package capture

import (
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

const (
	slackDivisor = 4
	stepDivisor  = 32
	graceDivisor = 2
)

type limiter struct {
	interval time.Duration
	due      time.Time
	latest   time.Time
	spent    time.Time
	withheld time.Time
}

func (l *limiter) allows(shown Update, fps int) bool {
	l.follow(fps)
	return !shown.At.Before(l.spent.Add(-l.interval))
}

func (l *limiter) withhold(shown Update) {
	l.withheld, l.latest = shown.At, shown.At
	l.due = l.soonest(shown)
}

func (l *limiter) taken(shown Update, fps int) {
	l.follow(fps)
	regular, soonest := l.due.Add(l.interval), l.soonest(shown)
	inStep := shown.Missed == 0 && (shown.At.Sub(l.latest)-l.interval).Abs() < l.interval/stepDivisor
	l.due, l.latest = regular, shown.At
	if inStep || soonest.After(regular) {
		l.due = soonest
	}
	if shown.At.After(l.spent) {
		l.spent = shown.At
	}
	l.spent = l.spent.Add(l.interval)
	l.forget()
}

func (l *limiter) follow(fps int) {
	if interval := pipeline.FrameInterval(fps); interval != l.interval {
		l.interval, l.spent = interval, time.Time{}
	}
}

func (l *limiter) soonest(shown Update) time.Time {
	return shown.At.Add(l.interval - l.interval/slackDivisor)
}

func (l *limiter) forget() { l.withheld = time.Time{} }

func (l *limiter) overdue() bool { return !l.withheld.IsZero() && l.patience() == 0 }

func (l *limiter) patience() time.Duration {
	if l.withheld.IsZero() {
		return longestWait
	}
	return max(time.Until(l.withheld.Add(l.interval+l.interval/graceDivisor)), 0)
}
