package mediatest

import (
	"fmt"
	"slices"
	"time"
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
