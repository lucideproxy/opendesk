package pipeline

import "time"

const (
	refineAfter      = 100 * time.Millisecond
	refineFor        = time.Second
	refinePatience   = 3 * time.Second
	settledFor       = 250 * time.Millisecond
	tolerableDebt    = 100 * time.Millisecond
	settledBytes     = 2048
	blurringBytes    = 4096
	touchUpIntervals = 5
)

type refinement struct {
	left      time.Duration
	settled   time.Duration
	deadline  time.Time
	owedUntil time.Time
}

func (r *refinement) wanted(now time.Time) bool { return r.left > 0 && now.Before(r.deadline) }

func (r *refinement) changed(bytes int, rate rate, now time.Time) {
	r.spend(bytes, rate, now)
	r.settled = 0
	left, patience := refineFor, refinePatience
	if bytes < blurringBytes {
		left = touchUpIntervals * FrameInterval(rate.fps)
		patience = refineAfter + 2*left
	}
	r.left = max(r.left, left)
	if deadline := now.Add(patience); deadline.After(r.deadline) {
		r.deadline = deadline
	}
}

func (r *refinement) repeated(bytes int, rate rate, now time.Time) {
	repaying := r.owedUntil.Sub(now) > tolerableDebt
	r.spend(bytes, rate, now)
	if repaying {
		return
	}
	interval := FrameInterval(rate.fps)
	r.left -= interval
	if bytes > settledBytes {
		r.settled = 0
		return
	}
	if r.settled += interval; r.settled >= settledFor {
		r.left = 0
	}
}

func (r *refinement) spend(bytes int, rate rate, now time.Time) {
	if r.owedUntil.Before(now) {
		r.owedUntil = now
	}
	r.owedUntil = r.owedUntil.Add(time.Duration(bytes) * 8 * time.Millisecond / time.Duration(rate.kbps))
	if limit := now.Add(refinePatience); r.owedUntil.After(limit) {
		r.owedUntil = limit
	}
}
