package mediatest

import (
	"errors"
	"fmt"
	"time"
)

const (
	leastShare   = 95
	countingSlop = 2
)

var (
	ErrSkipping = errors.New("updates of the screen were skipped")
	ErrTooFast  = errors.New("there were more pictures than the frame rate allows")
	ErrUnsteady = errors.New("the screen did not change often enough to measure this frame rate")
)

type Recording struct {
	From, To   time.Time
	Updates    []Update
	Deliveries []Delivery
}

type Pacing struct {
	Encode, Age, Gap, UpdateGap Spread

	Updates, Reachable, Delivered int
	Stalls                        int
	Wanted                        int
}

func Reaches(hertz, fps int) bool { return hertz*100 >= fps*leastShare }

func (r Recording) Pacing(hertz, fps int) Pacing {
	interval, updates, shown := time.Second/time.Duration(fps), r.updates(), r.shown()
	measured := Pacing{
		UpdateGap: SpreadOf(gaps(updates)), Gap: SpreadOf(gaps(timesOf(shown))),
		Updates: len(updates), Reachable: reachable(updates, interval), Delivered: len(shown),
		Stalls: stalls(updates, timesOf(shown), interval),
		Wanted: int(r.To.Sub(r.From) * time.Duration(min(hertz, fps)) / time.Second),
	}
	var encode, age []time.Duration
	for _, delivery := range shown {
		encode = append(encode, delivery.EncodeTime)
		age = append(age, delivery.ArrivedAt.Sub(delivery.CapturedAt))
	}
	measured.Encode, measured.Age = SpreadOf(encode), SpreadOf(age)
	return measured
}

func (p Pacing) Problem() error {
	var problems []error
	if p.Delivered > p.Reachable+countingSlop {
		problems = append(problems, fmt.Errorf("%w: got %d, want at most %d", ErrTooFast, p.Delivered, p.Reachable))
	}
	if p.Delivered*100 < p.Reachable*leastShare {
		problems = append(problems, fmt.Errorf("%w: got %d of %d", ErrSkipping, p.Delivered, p.Reachable))
	}
	if p.Wanted == 0 || p.Reachable*100 < p.Wanted*leastShare {
		problems = append(problems, fmt.Errorf("%w: it allowed %d of %d pictures", ErrUnsteady, p.Reachable, p.Wanted))
	}
	return errors.Join(problems...)
}

func (r Recording) during(at time.Time) bool { return !at.Before(r.From) && at.Before(r.To) }

func (r Recording) updates() []time.Time {
	var all []time.Time
	for index, update := range r.Updates {
		if index > 0 {
			before := r.Updates[index-1].At
			step := update.At.Sub(before) / time.Duration(update.Missed+1)
			for missed := range update.Missed {
				if at := before.Add(time.Duration(missed+1) * step); r.during(at) {
					all = append(all, at)
				}
			}
		}
		if r.during(update.At) {
			all = append(all, update.At)
		}
	}
	return all
}

func (r Recording) shown() []Delivery {
	var shown []Delivery
	for _, delivery := range r.Deliveries {
		repeated := len(shown) > 0 && shown[len(shown)-1].CapturedAt.Equal(delivery.CapturedAt)
		if !repeated && r.during(delivery.CapturedAt) {
			shown = append(shown, delivery)
		}
	}
	return shown
}

func timesOf(deliveries []Delivery) []time.Time {
	times := make([]time.Time, 0, len(deliveries))
	for _, delivery := range deliveries {
		times = append(times, delivery.CapturedAt)
	}
	return times
}

func gaps(times []time.Time) []time.Duration {
	var between []time.Duration
	for index := 1; index < len(times); index++ {
		between = append(between, times[index].Sub(times[index-1]))
	}
	return between
}

func reachable(updates []time.Time, interval time.Duration) int {
	total, spent := 0, time.Time{}
	for _, at := range updates {
		if at.Before(spent.Add(-interval)) {
			continue
		}
		if at.After(spent) {
			spent = at
		}
		spent = spent.Add(interval)
		total++
	}
	return total
}

func stalls(updates, shown []time.Time, interval time.Duration) int {
	total, next := 0, 0
	for index := 1; index < len(shown); index++ {
		for next < len(updates) && updates[next].Before(shown[index-1].Add(interval)) {
			next++
		}
		if next < len(updates) && updates[next].Before(shown[index]) {
			total++
		}
	}
	return total
}
