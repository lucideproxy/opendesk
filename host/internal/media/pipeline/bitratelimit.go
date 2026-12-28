package pipeline

import "time"

const (
	lowerAfter       = 2 * time.Second
	raiseAfter       = 5 * time.Second
	raiseMarginTenth = 11
)

type bitrateLimit struct {
	rung    int
	lowerAt time.Time
	raiseAt time.Time
}

func newBitrateLimit(kbps int) bitrateLimit { return bitrateLimit{rung: rungForBitrate(kbps)} }

func (b *bitrateLimit) review(kbps int, now time.Time) {
	lower, raised := rungForBitrate(kbps), rungForBitrate(kbps*10/raiseMarginTenth)
	switch {
	case lower > b.rung:
		b.raiseAt = time.Time{}
		b.moveWhenDue(&b.lowerAt, lowerAfter, lower, now)
	case raised < b.rung:
		b.lowerAt = time.Time{}
		b.moveWhenDue(&b.raiseAt, raiseAfter, raised, now)
	default:
		b.lowerAt, b.raiseAt = time.Time{}, time.Time{}
	}
}

func (b *bitrateLimit) moveWhenDue(due *time.Time, delay time.Duration, target int, now time.Time) {
	if due.IsZero() {
		*due = now.Add(delay)
		return
	}
	if !now.Before(*due) {
		b.rung = target
		*due = time.Time{}
	}
}
