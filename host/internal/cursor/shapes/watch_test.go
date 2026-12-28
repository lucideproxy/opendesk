package shapes

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/cursor"
)

const settle = 200 * time.Millisecond

func withWatch(t *testing.T, system *fakeSystem, check func(*testing.T, *watch)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		w := startWatch(t, system)
		check(t, w)
		w.stop()
	})
}

func TestTheFirstStateArrivesAtOnceAndOnlyChangesFollow(t *testing.T) {
	system := newFakeSystem()
	withWatch(t, system, func(t *testing.T, w *watch) {
		first := w.only()
		if first.X != 0.25 || first.Y != 0.5 || first.DisplayWidth != 1000 || first.Shape == nil {
			t.Fatalf("first state %+v", first)
		}
		if shape := first.Shape; shape.Width != 8 || shape.Height != 8 || shape.HotspotX != 1 || shape.HotspotY != 2 {
			t.Errorf("shape %+v", shape)
		}
		w.pass(time.Second)
		if repeated := w.take(); len(repeated) != 0 {
			t.Errorf("an unchanged cursor was delivered again: %+v", repeated)
		}
		system.at = Point{500, 250}
		w.pass(settle)
		if moved := w.only(); moved.X != 0.5 || moved.Shape != first.Shape {
			t.Errorf("after moving: %+v, first %+v", moved, first)
		}
	})
}

func TestAResizedDisplayReportsItsNewWidth(t *testing.T) {
	system := newFakeSystem()
	withWatch(t, system, func(t *testing.T, w *watch) {
		shape := w.only().Shape
		system.screen.Width, system.screen.PointWidth = 2000, 2000
		w.pass(settle)
		if resized := w.only(); resized.DisplayWidth != 2000 || resized.X != 0.125 || resized.Shape != shape {
			t.Errorf("after resizing: %+v", resized)
		}
	})
}

func TestANewLookGetsANewShapeAndAFamiliarOneItsOldShape(t *testing.T) {
	system := newFakeSystem()
	withWatch(t, system, func(t *testing.T, w *watch) {
		arrow := w.only().Shape
		system.lookNumber = 2
		w.pass(settle)
		beam := w.only().Shape
		if beam == nil || beam == arrow {
			t.Fatal("a different look kept the same shape")
		}
		system.lookNumber = 1
		w.pass(settle)
		if again := w.only().Shape; again != arrow {
			t.Error("a familiar look was encoded again")
		}
	})
}

func TestAHiddenCursorHasNoShape(t *testing.T) {
	system := newFakeSystem()
	withWatch(t, system, func(t *testing.T, w *watch) {
		shape := w.only().Shape
		system.hidden = true
		w.pass(settle)
		if hidden := w.only(); hidden.Shape != nil || hidden.X != 0.25 {
			t.Errorf("hidden state %+v", hidden)
		}
		system.hidden = false
		w.pass(settle)
		if shown := w.only(); shown.Shape != shape {
			t.Error("showing the cursor again changed its shape")
		}
	})
}

func TestACursorOnAnotherDisplayHasNoShape(t *testing.T) {
	system := newFakeSystem()
	withWatch(t, system, func(t *testing.T, w *watch) {
		w.take()
		for _, step := range []struct {
			at      Point
			x, y    float64
			visible bool
		}{
			{Point{1000, 250}, 1, 0.5, false},
			{Point{999, 250}, 0.999, 0.5, true},
			{Point{-300, 250}, 0, 0.5, false},
			{Point{0, 0}, 0, 0, true},
			{Point{500, 700}, 0.5, 1, false},
		} {
			system.at = step.at
			w.pass(settle)
			if got := w.only(); (got.Shape != nil) != step.visible || got.X != step.x || got.Y != step.y {
				t.Errorf("at %+v: %+v", step.at, got)
			}
		}
	})
}

func TestPositionsFollowAChangedDisplay(t *testing.T) {
	system := newFakeSystem()
	withWatch(t, system, func(t *testing.T, w *watch) {
		w.take()
		system.screen = Area{X: -250, Width: 2000, Height: 1000, PointWidth: 2000}
		w.pass(settle)
		if got := w.only(); got.X != 0.25 || got.Y != 0.25 {
			t.Errorf("state %+v", got)
		}
	})
}

func TestAnOddMissingReadIsIgnored(t *testing.T) {
	system := newFakeSystem()
	system.missing = failuresUntilStopped - 1
	withWatch(t, system, func(t *testing.T, w *watch) {
		if early := w.take(); len(early) != 0 {
			t.Fatalf("delivered %+v without a cursor", early)
		}
		w.pass(settle)
		if w.only().Shape == nil {
			t.Error("the cursor did not come back")
		}
		system.missing = failuresUntilStopped - 1
		w.pass(time.Second)
		if len(w.take()) != 0 || system.missing != 0 {
			t.Errorf("a short gap was reported, %d reads left", system.missing)
		}
	})
}

func TestALastingAbsenceEndsTheWatch(t *testing.T) {
	for name, healthyFirst := range map[string]bool{"at the start": false, "later": true} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				system := newFakeSystem()
				if !healthyFirst {
					system.missing = 1 << 30
				}
				w := startWatch(t, system)
				if delivered := len(w.take()) == 1; delivered != healthyFirst {
					t.Fatalf("first state delivered: %v", delivered)
				}
				system.missing = 1 << 30
				system.publish()
				select {
				case err := <-w.done:
					if !errors.Is(err, cursor.ErrUnavailable) || !errors.Is(err, errNoCursor) {
						t.Errorf("error %v", err)
					}
				case <-time.After(time.Second):
					t.Error("watch kept running without a cursor")
				}
				w.cancel()
			})
		})
	}
}

func TestACancelledWatchReportsNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Watch(ctx, newFakeSystem().source(), func(cursor.State) { t.Error("state after cancellation") }); err != nil {
		t.Error(err)
	}
}

func TestARestingCursorIsReadLessOften(t *testing.T) {
	system := newFakeSystem()
	withWatch(t, system, func(t *testing.T, w *watch) {
		system.lookReads = 0
		w.pass(time.Second)
		if system.lookReads < 5 || system.lookReads > 15 {
			t.Errorf("read a resting cursor's image %d times a second", system.lookReads)
		}
		w.take()
		for range 60 {
			system.at.X++
			w.pass(readInterval)
		}
		if moves := len(w.take()); moves < 58 || moves > 61 {
			t.Errorf("delivered %d positions in a second of movement", moves)
		}
	})
}
