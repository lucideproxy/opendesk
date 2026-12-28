package capture

import "time"

const (
	duplicationGrace = 2 * time.Second
	shortestCopying  = 5 * time.Second
	longestCopying   = time.Minute
)

type route struct {
	worked       bool
	failingSince time.Time
	copyFor      time.Duration
	copyUntil    time.Time
}

func (r *route) copies(now time.Time) bool { return now.Before(r.copyUntil) }

func (r *route) delivered() { *r = route{worked: true} }

func (r *route) interrupted() { r.failingSince = time.Time{} }

func (r *route) failed(now time.Time) {
	if r.failingSince.IsZero() {
		r.failingSince = now
	}
	if !r.worked || now.Sub(r.failingSince) >= duplicationGrace {
		r.detour(now)
	}
}

func (r *route) detour(now time.Time) {
	r.failingSince = time.Time{}
	r.copyFor = min(max(2*r.copyFor, shortestCopying), longestCopying)
	r.copyUntil = now.Add(r.copyFor)
}
