package display

import (
	"testing"
	"time"
)

func withRealDisplay(t *testing.T, check func(t *testing.T, keeper *Keeper, mac *fakeMac)) {
	t.Helper()
	withConfig(t, true, func(config *Config) { config.NeedsSize = true }, check)
}

func TestARealDisplayIsOnlyFittedToASizeSomebodySent(t *testing.T) {
	withRealDisplay(t, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		watching := keeper.NewVisitor(false)
		watching.Fit(portrait)
		watching.Enter()
		if waited := readyAfter(t, watching); waited != 0 {
			t.Errorf("waited %v", waited)
		}
		silent := keeper.NewVisitor(true)
		silent.Enter()
		if waited := readyAfter(t, silent); waited != firstSizeLimit {
			t.Errorf("waited %v", waited)
		}
		time.Sleep(time.Minute)
		mac.expect(t)

		silent.Fit(portrait)
		silent.Ready(t.Context())
		mac.expect(t, "create 390x844")
	})
}

func TestARealDisplayGoesBackWhileSomebodyOnlyWatches(t *testing.T) {
	withRealDisplay(t, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		controlling := enterWith(t, keeper, portrait)
		keeper.NewVisitor(false).Enter()
		controlling.Leave()
		time.Sleep(lingerPeriod - time.Millisecond)
		mac.expect(t, "create 390x844")
		time.Sleep(time.Millisecond)
		mac.expect(t, "remove")
	})
}

func TestALeavingWatcherDoesNotDelayARealDisplay(t *testing.T) {
	withRealDisplay(t, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		controlling := enterWith(t, keeper, portrait)
		watching := keeper.NewVisitor(false)
		watching.Enter()
		controlling.Leave()
		time.Sleep(lingerPeriod / 2)
		mac.expect(t, "create 390x844")
		watching.Leave()
		time.Sleep(lingerPeriod/2 - time.Millisecond)
		mac.expect(t)
		time.Sleep(time.Millisecond)
		mac.expect(t, "remove")
	})
}

func TestWhatWasLeftBehindIsRecoveredBeforeAnybodyVisits(t *testing.T) {
	recovered := 0
	withConfig(t, false, func(config *Config) { config.Recover = func() { recovered++ } },
		func(t *testing.T, keeper *Keeper, mac *fakeMac) {
			mac.expect(t)
			if recovered != 1 {
				t.Errorf("recovered %d times", recovered)
			}
		})
}

func TestTheReasonForAnUnfittedScreenIsTheFittersOwn(t *testing.T) {
	withConfig(t, true, func(config *Config) { config.Unavailable = errRefused },
		func(t *testing.T, keeper *Keeper, mac *fakeMac) {
			mac.change(func() { mac.openErr = errRefused })
			enterWith(t, keeper, portrait)
			mac.expectProblems(t, errRefused)
		})
}

func TestRealModesKeepExactViewportsAndRetryTemporaryFailures(t *testing.T) {
	withRealDisplay(t, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		visitor := enterWith(t, keeper, Size{Width: 3840, Height: 2160})
		mac.expect(t, "create 3840x2160")
		mac.change(func() { mac.resizeErr = errRefused })
		visitor.Fit(Size{Width: 1280, Height: 720})
		time.Sleep(resizeInterval + rearrangeTime + time.Millisecond)
		mac.expect(t, "stuck")
		mac.change(func() { mac.resizeErr = nil })
		time.Sleep(time.Minute)
		mac.expect(t, "resize 1280x720")
		mac.change(func() { mac.resizeErr = errRefused })
		visitor.Fit(Size{Width: 3440, Height: 1440})
		time.Sleep(time.Minute)
		mac.expect(t, "stuck", "stuck", "stuck", "stuck")
	})
}
