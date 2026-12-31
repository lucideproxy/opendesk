package performance

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

const (
	deviceCall  = 100 * time.Microsecond
	captureWait = 100 * time.Millisecond
	slack       = time.Millisecond
)

type sharedDevice struct {
	Precedence
	held  chan struct{}
	turns int
}

func newSharedDevice() *sharedDevice { return &sharedDevice{held: make(chan struct{}, 1)} }

func (d *sharedDevice) hold(duration time.Duration) {
	d.held <- struct{}{}
	time.Sleep(duration)
	<-d.held
}

func (d *sharedDevice) encode(work time.Duration) (took time.Duration) {
	defer d.Claim()()
	started := time.Now()
	d.hold(deviceCall)
	time.Sleep(work)
	d.hold(deviceCall)
	return time.Since(started)
}

type monitor struct {
	*sharedDevice
	next   time.Time
	period time.Duration
}

func (m *monitor) await(longest time.Duration) (updatedAt time.Time, updated bool) {
	m.Yield(longest, func(turn time.Duration) bool {
		m.turns++
		left := time.Until(m.next)
		updated = m.period > 0 && left <= turn
		if !updated {
			m.hold(turn)
			return false
		}
		m.hold(left)
		for updatedAt = m.next; !m.next.After(time.Now()); {
			updatedAt, m.next = m.next, m.next.Add(m.period)
		}
		return true
	})
	return updatedAt, updated
}

func (m *monitor) watch(ctx context.Context, pause time.Duration, show func(updatedAt time.Time)) {
	for ctx.Err() == nil {
		if updatedAt, updated := m.await(captureWait); updated {
			show(updatedAt)
			time.Sleep(pause)
		}
	}
}

func TestEncodingDoesNotWaitForTheNextUpdateOfTheScreen(t *testing.T) {
	cases := map[string]struct {
		refresh, fps int
		work         time.Duration
	}{
		"slow encoder at 60 fps":               {59, 60, 14 * time.Millisecond},
		"fast encoder at 60 fps":               {60, 60, 2 * time.Millisecond},
		"120 fps wanted from a 59 Hz monitor":  {59, 120, 8 * time.Millisecond},
		"120 fps wanted from a 120 Hz monitor": {120, 120, 7 * time.Millisecond},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				screen := &monitor{sharedDevice: newSharedDevice(), next: time.Now(), period: time.Second / time.Duration(test.refresh)}
				ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
				defer cancel()
				updates := make(chan time.Time, 1)
				go func() {
					defer close(updates)
					screen.watch(ctx, time.Second/time.Duration(test.fps)*3/4, func(at time.Time) { updates <- at })
				}()
				encoded, oldest, slowest := 0, time.Duration(0), time.Duration(0)
				for updatedAt := range updates {
					oldest = max(oldest, time.Since(updatedAt))
					slowest = max(slowest, screen.encode(test.work))
					encoded++
				}
				if oldest > slack {
					t.Errorf("a picture was %v old before it was encoded", oldest)
				}
				if slowest > test.work+2*deviceCall+slack {
					t.Errorf("a picture took %v, want about %v", slowest, test.work)
				}
				if want := 10*test.refresh - 2; encoded < want {
					t.Errorf("encoded %d pictures, want at least %d", encoded, want)
				}
			})
		})
	}
}

func TestAStillScreenGivesWayToTheEncoder(t *testing.T) {
	const work = 3 * time.Millisecond
	synctest.Test(t, func(t *testing.T) {
		screen := &monitor{sharedDevice: newSharedDevice()}
		ctx, cancel := context.WithCancel(t.Context())
		watched := make(chan struct{})
		go func() {
			defer close(watched)
			screen.watch(ctx, 0, func(time.Time) {})
		}()
		defer func() {
			cancel()
			<-watched
		}()
		for round := range 20 {
			time.Sleep(calmAfter + time.Duration(round)*time.Millisecond)
			if took := screen.encode(work); took > longTurn+work+slack {
				t.Fatalf("the first picture of round %d took %v", round, took)
			}
			for repeat := range 10 {
				time.Sleep(time.Second/60 - work)
				if took := screen.encode(work); took > shortTurn+work+slack {
					t.Fatalf("repeat %d of round %d took %v", repeat, round, took)
				}
			}
		}
	})
}

func TestAStillScreenIsRarelyChecked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen := &monitor{sharedDevice: newSharedDevice()}
		screen.encode(time.Millisecond)
		time.Sleep(calmAfter)
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		screen.watch(ctx, 0, func(time.Time) {})
		if most := int(11 * time.Second / longTurn); screen.turns > most {
			t.Fatalf("checked %d times in ten seconds, want at most %d", screen.turns, most)
		}
	})
}

func TestUpdatesAreSeenWhileTheEncoderWorks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen := &monitor{sharedDevice: newSharedDevice(), next: time.Now().Add(7 * time.Millisecond), period: time.Hour}
		first, second := screen.Claim(), screen.Claim()
		first()
		first()
		updatedAt, updated := screen.await(captureWait)
		if late := time.Since(updatedAt); !updated || late > pauseBetweenTurns {
			t.Fatalf("updated is %v and the update was seen %v late", updated, late)
		}
		second()
	})
}

func TestWaitingEndsOnTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen := &monitor{sharedDevice: newSharedDevice()}
		for _, longest := range []time.Duration{0, 10 * time.Millisecond, captureWait} {
			started := time.Now()
			if _, updated := screen.await(longest); updated {
				t.Fatal("a still screen was updated")
			}
			if took := time.Since(started); took < longest || took > longest+slack {
				t.Fatalf("waited %v, want %v", took, longest)
			}
		}
	})
}
