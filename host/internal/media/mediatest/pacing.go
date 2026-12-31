package mediatest

import (
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

type Spread struct{ Median, P95, P99, Worst time.Duration }

func SpreadOf(samples []time.Duration) Spread {
	if len(samples) == 0 {
		return Spread{}
	}
	sorted := slices.Sorted(slices.Values(samples))
	at := func(percent int) time.Duration { return sorted[(len(sorted)-1)*percent/100] }
	return Spread{Median: at(50), P95: at(95), P99: at(99), Worst: at(100)}
}

func (s Spread) String() string {
	return fmt.Sprintf("median %.2f ms, p95 %.2f ms, p99 %.2f ms, worst %.2f ms",
		Milliseconds(s.Median), Milliseconds(s.P95), Milliseconds(s.P99), Milliseconds(s.Worst))
}

func Milliseconds(duration time.Duration) float64 {
	return float64(duration) / float64(time.Millisecond)
}

type Delivery struct {
	CapturedAt time.Time
	ArrivedAt  time.Time
	EncodeTime time.Duration
	Size       media.Size
}

type Stopwatch struct {
	lock       sync.Mutex
	deliveries []Delivery
}

func (s *Stopwatch) Deliver(frame media.Frame) {
	arrived := time.Now()
	s.lock.Lock()
	defer s.lock.Unlock()
	s.deliveries = append(s.deliveries, Delivery{
		CapturedAt: frame.CapturedAt, ArrivedAt: arrived, EncodeTime: frame.EncodeTime, Size: frame.Size,
	})
}

func (s *Stopwatch) Take() []Delivery {
	s.lock.Lock()
	defer s.lock.Unlock()
	taken := s.deliveries
	s.deliveries = nil
	return taken
}

type Pacing struct {
	Encode, Age, Gap Spread
	Skipped          int
}

func PacingOf(deliveries []Delivery) Pacing {
	var encode, age, gaps []time.Duration
	for index, delivery := range deliveries {
		encode = append(encode, delivery.EncodeTime)
		age = append(age, delivery.ArrivedAt.Sub(delivery.CapturedAt))
		if index > 0 {
			gaps = append(gaps, delivery.CapturedAt.Sub(deliveries[index-1].CapturedAt))
		}
	}
	measured := Pacing{Encode: SpreadOf(encode), Age: SpreadOf(age), Gap: SpreadOf(gaps)}
	if usual := measured.Gap.Median; usual > 0 {
		for _, gap := range gaps {
			measured.Skipped += max(int((gap+usual/2)/usual)-1, 0)
		}
	}
	return measured
}
