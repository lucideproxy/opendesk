package pipeline

import (
	"testing"
	"time"
)

func TestLateWakeUpsDoNotShiftTheSchedule(t *testing.T) {
	start := time.Now()
	schedule := newPacer(start, 50)
	now := start
	for _, late := range []time.Duration{0, 19, 3, 12, 0, 19} {
		frame := schedule.frameAt(now)
		now = schedule.deadline(frame + 1).Add(late * time.Millisecond)
	}
	if frame := schedule.frameAt(now); frame != 6 {
		t.Fatalf("late wake-ups moved the sixth frame to %d", frame)
	}
	if deadline := schedule.deadline(6); deadline != start.Add(120*time.Millisecond) {
		t.Fatalf("sixth deadline is %v after the start", deadline.Sub(start))
	}
}

func TestMissedDeadlinesAreSkipped(t *testing.T) {
	start := time.Now()
	schedule := newPacer(start, 50)
	frame := schedule.frameAt(start.Add(107 * time.Millisecond))
	if frame != 5 || schedule.deadline(frame+1) != start.Add(120*time.Millisecond) {
		t.Fatalf("a wake-up after 107 ms painted frame %d", frame)
	}
}

func TestRateChangeKeepsNumbersIncreasing(t *testing.T) {
	start := time.Now()
	schedule := newPacer(start, 50)
	schedule.changeRate(10, 4)
	if deadline := schedule.deadline(5); deadline != start.Add(180*time.Millisecond) {
		t.Fatalf("next deadline is %v after the start", deadline.Sub(start))
	}
	if frame := schedule.frameAt(start.Add(380 * time.Millisecond)); frame != 7 {
		t.Fatalf("got frame %d", frame)
	}
}
