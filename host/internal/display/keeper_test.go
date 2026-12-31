package display

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

var (
	portrait  = Size{Width: 390, Height: 844}
	landscape = Size{Width: 844, Height: 390}
	square    = Size{Width: 1000, Height: 1000}
)

func TestTheFirstSizeShapesTheMonitorBeforeCapture(t *testing.T) {
	withKeeper(t, true, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		visitor := keeper.NewVisitor(true)
		visitor.Enter()
		time.AfterFunc(100*time.Millisecond, func() { visitor.Fit(portrait) })
		if waited := readyAfter(t, visitor); waited != 100*time.Millisecond+rearrangeTime {
			t.Errorf("waited %v", waited)
		}
		mac.expect(t, "create 800x1732")
	})
}

func TestASizeThatArrivesEarlyIsNotWaitedFor(t *testing.T) {
	withKeeper(t, true, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		visitor := keeper.NewVisitor(true)
		visitor.Fit(landscape)
		visitor.Enter()
		if waited := readyAfter(t, visitor); waited != rearrangeTime {
			t.Errorf("waited %v", waited)
		}
		mac.expect(t, "create 1732x800")
	})
}

func TestAMissingSizeIsWaitedForOnlyBriefly(t *testing.T) {
	withKeeper(t, true, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		visitor := keeper.NewVisitor(true)
		visitor.Enter()
		if waited := readyAfter(t, visitor); waited != firstSizeLimit+rearrangeTime {
			t.Errorf("waited %v", waited)
		}
		mac.expect(t, "create 1440x900")
	})
}

func TestNothingHappensWhileTheSettingIsOff(t *testing.T) {
	withKeeper(t, false, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		visitor := keeper.NewVisitor(true)
		visitor.Enter()
		if waited := readyAfter(t, visitor); waited != 0 {
			t.Errorf("waited %v", waited)
		}
		visitor.Fit(portrait)
		time.Sleep(time.Minute)
		mac.expect(t)

		keeper.SetEnabled(true)
		time.Sleep(time.Second)
		mac.expect(t, "create 800x1732")
		keeper.SetEnabled(false)
		mac.expect(t, "remove")
	})
}

func TestTheMonitorOutlivesAShortAbsence(t *testing.T) {
	withKeeper(t, true, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		first := keeper.NewVisitor(true)
		first.Fit(portrait)
		first.Enter()
		first.Ready(t.Context())
		first.Leave()
		time.Sleep(lingerPeriod - time.Second)
		mac.expect(t, "create 800x1732")

		second := keeper.NewVisitor(true)
		second.Fit(portrait)
		second.Enter()
		if waited := readyAfter(t, second); waited != 0 {
			t.Errorf("waited %v", waited)
		}
		time.Sleep(time.Minute)
		mac.expect(t)

		second.Leave()
		second.Leave()
		time.Sleep(lingerPeriod - time.Millisecond)
		mac.expect(t)
		time.Sleep(time.Millisecond)
		mac.expect(t, "remove")

		third := keeper.NewVisitor(false)
		third.Enter()
		third.Ready(t.Context())
		mac.expect(t, "create 800x1732")
	})
}

func TestATakeoverKeepsTheMonitor(t *testing.T) {
	withKeeper(t, true, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		old, next := keeper.NewVisitor(true), keeper.NewVisitor(true)
		old.Fit(portrait)
		old.Enter()
		old.Ready(t.Context())
		next.Enter()
		old.Leave()
		old.Fit(square)
		next.Fit(portrait)
		time.Sleep(time.Minute)
		mac.expect(t, "create 800x1732")
	})
}

func TestTurningTheSettingOffRemovesALingeringMonitor(t *testing.T) {
	withKeeper(t, true, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		visitor := keeper.NewVisitor(false)
		visitor.Enter()
		visitor.Ready(t.Context())
		visitor.Leave()
		keeper.SetEnabled(false)
		mac.expect(t, "create 1440x900", "remove")
	})
}

func TestTurningTheSettingOffDuringCreationRemovesTheMonitor(t *testing.T) {
	withKeeper(t, true, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		visitor := keeper.NewVisitor(false)
		visitor.Enter()
		time.Sleep(rearrangeTime / 2)
		keeper.SetEnabled(false)
		visitor.Ready(t.Context())
		mac.expect(t, "create 1440x900", "remove")
	})
}

func TestOnlyViewersWithControlResize(t *testing.T) {
	withKeeper(t, true, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		watching := keeper.NewVisitor(false)
		watching.Fit(portrait)
		watching.Enter()
		if waited := readyAfter(t, watching); waited != rearrangeTime {
			t.Errorf("waited %v", waited)
		}
		watching.Fit(landscape)
		time.Sleep(time.Minute)
		mac.expect(t, "create 1440x900")
	})
}

func TestStoppingRemovesTheMonitor(t *testing.T) {
	withKeeper(t, true, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		visitor := keeper.NewVisitor(false)
		visitor.Enter()
		visitor.Ready(t.Context())
	})
}

func TestARefusedMonitorIsReportedAndTriedAgainNextTime(t *testing.T) {
	withKeeper(t, true, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		mac.openErr = errRefused
		first := keeper.NewVisitor(true)
		first.Fit(portrait)
		first.Enter()
		if waited := readyAfter(t, first); waited != rearrangeTime {
			t.Errorf("waited %v", waited)
		}
		first.Fit(landscape)
		time.Sleep(time.Minute)
		mac.expect(t, "refuse")
		mac.expectProblems(t, ErrUnavailable)
		if first.GiveUp(errRefused) {
			t.Error("gave up on a monitor that was never there")
		}

		mac.change(func() { mac.openErr = nil })
		second := keeper.NewVisitor(true)
		second.Enter()
		second.Ready(t.Context())
		mac.expect(t, "create 1732x800")
		mac.expectProblems(t, nil)
	})
}

func TestTurningTheSettingOffClearsTheProblem(t *testing.T) {
	withKeeper(t, true, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		mac.openErr = errRefused
		visitor := keeper.NewVisitor(false)
		visitor.Enter()
		visitor.Ready(t.Context())
		keeper.SetEnabled(false)
		keeper.SetEnabled(false)
		mac.expectProblems(t, ErrUnavailable, nil)
	})
}

func TestAMonitorThatCannotBeSharedIsGivenUp(t *testing.T) {
	withKeeper(t, true, func(t *testing.T, keeper *Keeper, mac *fakeMac) {
		visitor := keeper.NewVisitor(false)
		visitor.Enter()
		visitor.Ready(t.Context())
		if !visitor.GiveUp(errRefused) {
			t.Error("did not give up")
		}
		visitor.Ready(t.Context())
		time.Sleep(time.Minute)
		mac.expect(t, "create 1440x900", "remove")
		mac.expectProblems(t, ErrUnavailable)
	})
}

func TestReadyIsBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := &fakeMac{}
		visitor := NewKeeper(mac.config()).NewVisitor(true)
		visitor.Enter()
		if waited := readyAfter(t, visitor); waited != readyLimit {
			t.Errorf("waited %v", waited)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		visitor.Ready(ctx)
	})
}
