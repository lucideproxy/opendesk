package pipeline

import "time"

const (
	RetryDelay     = 250 * time.Millisecond
	RecoveryWindow = 10 * time.Second
)

type Recovery struct {
	brokenSince time.Time
}

func (r *Recovery) Exhausted() bool {
	if r.brokenSince.IsZero() {
		r.brokenSince = time.Now()
	}
	return time.Since(r.brokenSince) >= RecoveryWindow
}

func (r *Recovery) Succeeded() { r.brokenSince = time.Time{} }
