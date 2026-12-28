package pipeline

import (
	"slices"
	"time"
)

const (
	loadSamples       = 32
	sustainedGap      = 100 * time.Millisecond
	overloadPercent   = 75
	comfortPercent    = 60
	firstRetryDelay   = 10 * time.Second
	longestRetryDelay = 5 * time.Minute
	provenAfter       = time.Minute
)

type loadLimit struct {
	rung       int
	samples    []time.Duration
	previous   time.Time
	raisedAt   time.Time
	retryAt    time.Time
	retryDelay time.Duration
}

func (l *loadLimit) encoded(area int, took, interval time.Duration, now time.Time) {
	if now.Sub(l.previous) > sustainedGap+took {
		l.forgetSamples()
	}
	l.previous = now
	l.samples = append(l.samples, took)
	if len(l.samples) < loadSamples {
		return
	}
	slices.Sort(l.samples)
	median := l.samples[loadSamples/2]
	l.forgetSamples()
	switch {
	case median > interval*overloadPercent/100:
		l.lower(area, now)
	case median < interval*comfortPercent/100:
		l.raise(now)
	}
}

func (l *loadLimit) lower(area int, now time.Time) {
	recentlyRaised := !l.raisedAt.IsZero() && now.Sub(l.raisedAt) < provenAfter
	if recentlyRaised {
		l.retryDelay = min(2*l.retryDelay, longestRetryDelay)
	} else {
		l.retryDelay = firstRetryDelay
	}
	l.rung = max(l.rung, rungBelow(area))
	l.retryAt = now.Add(l.retryDelay)
}

func (l *loadLimit) raise(now time.Time) {
	if l.rung == 0 || now.Before(l.retryAt) {
		return
	}
	l.rung--
	l.raisedAt = now
	l.retryAt = now.Add(l.retryDelay)
}

func (l *loadLimit) forgetSamples() { l.samples = l.samples[:0] }
