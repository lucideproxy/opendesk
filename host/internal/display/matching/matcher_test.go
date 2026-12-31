package matching

import (
	"errors"
	"io/fs"
	"os"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

func (r *rig) expectRecord(t *testing.T, want bool) {
	t.Helper()
	if _, err := os.Stat(r.path); (err == nil) != want || err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a record exists: %v, want %v", err == nil, want)
	}
}

func TestTheDisplayFollowsTheViewerAndGoesBack(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		opened := pc.open(t, laptop)
		pc.expect(t, forLaptop, "show 1440x900")
		pc.expectRecord(t, true)
		must(t, opened.Resize(laptop))
		pc.expect(t, forLaptop)
		must(t, opened.Resize(tablet))
		pc.expect(t, forTablet, "show 1024x768")
		must(t, opened.Close())
		pc.expect(t, native, "put back 1920x1080")
		pc.expectRecord(t, false)
	})
}

func TestADisplayThatFitsIsNotTouched(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		opened := pc.open(t, sameSize)
		must(t, opened.Resize(display.Size{Width: 1900, Height: 1060}))
		must(t, opened.Close())
		pc.expect(t, native)
		pc.expectRecord(t, false)
	})
}

func TestGoingBackToTheOriginalSizeLeavesNothingToUndo(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		opened := pc.open(t, laptop)
		must(t, opened.Resize(sameSize))
		pc.expect(t, native, "show 1440x900", "put back 1920x1080")
		pc.expectRecord(t, false)
		must(t, opened.Close())
		pc.expect(t, native)
	})
}

func TestAModeTheDriverRefusesIsSkipped(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.unusable = []Mode{forLaptop}
		pc.offered = append(pc.offered, at(1280, 800, 60))
		opened := pc.open(t, laptop)
		pc.expect(t, at(1280, 800, 60), "show 1280x800")
		must(t, opened.Close())
	})
}

func TestAFailedChangeIsReportedAndLeavesNothingBehind(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.failure = errRefused
		if _, err := pc.Open(laptop); !errors.Is(err, errRefused) {
			t.Fatalf("failed with %v", err)
		}
		pc.expect(t, native)
		pc.expectRecord(t, false)

		pc.failure = nil
		pc.becomes[forLaptop] = at(800, 600, 60)
		if _, err := pc.Open(laptop); err == nil {
			t.Fatal("another resolution than the one asked for is fine")
		}
		pc.expect(t, native, "show 1440x900", "put back 1920x1080")
		pc.expectRecord(t, false)
	})
}

func TestAFailedResizeKeepsTheResolutionWithoutFlicker(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		opened := pc.open(t, laptop)
		pc.change(func() { pc.failure = errRefused })
		if err := opened.Resize(tablet); !errors.Is(err, errRefused) {
			t.Fatalf("resize: %v", err)
		}
		pc.expect(t, forLaptop, "show 1440x900")
		pc.change(func() { pc.failure = nil })
		must(t, opened.Close())
		pc.expect(t, native, "put back 1920x1080")
	})
}

func TestARoundedRefreshRateIsNotMistakenForAChangeByHand(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.becomes[forLaptop] = at(1440, 900, 59)
		opened := pc.open(t, laptop)
		pc.change(func() { pc.shown[desk] = at(1440, 900, 48) })
		must(t, opened.Close())
		pc.expect(t, native, "show 1440x900", "put back 1920x1080")
	})
}

func TestAChangeByHandWins(t *testing.T) {
	chosen := at(1600, 900, 60)
	for name, choose := range map[string]func(*fakePC){
		"another resolution": func(pc *fakePC) { pc.shown[desk], pc.saved[desk] = chosen, chosen },
		"the same one, kept": func(pc *fakePC) { pc.saved[desk] = forLaptop },
	} {
		t.Run(name, func(t *testing.T) {
			onPC(t, func(t *testing.T, pc *rig) {
				opened := pc.open(t, laptop)
				pc.change(func() { choose(pc.fakePC) })
				kept := pc.shown[desk]
				must(t, opened.Resize(tablet))
				must(t, opened.Resize(laptop))
				must(t, opened.Close())
				pc.expect(t, kept, "show 1440x900")
				pc.expectRecord(t, false)
			})
		})
	}
}

func TestAnotherMainDisplayIsNotTouchedMidSession(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		opened := pc.open(t, laptop)
		pc.change(func() { pc.shared = projector })
		must(t, opened.Resize(tablet))
		pc.expect(t, forLaptop, "show 1440x900")
		must(t, opened.Close())
		pc.expect(t, native, "put back 1920x1080")
	})
}

func TestAnUnreadableSavedModeDoesNotPreventGoingBack(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		delete(pc.saved, desk)
		opened := pc.open(t, laptop)
		pc.change(func() { pc.saved[desk] = native })
		must(t, opened.Close())
		pc.expect(t, native, "show 1440x900", "put back 1920x1080")
	})
}

func TestADisplaySomebodyElseUsesIsPutBackOnceItReturns(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		opened := pc.open(t, laptop)
		pc.change(func() { pc.away = ErrAway })
		if err := opened.Resize(tablet); !errors.Is(err, ErrAway) {
			t.Fatalf("resize: %v", err)
		}
		began := time.Now()
		if err := opened.Close(); !errors.Is(err, ErrAway) {
			t.Fatalf("closed with %v", err)
		}
		if waited := time.Since(began); waited != 0 {
			t.Errorf("waited %v for somebody else", waited)
		}
		if _, err := pc.Open(laptop); !errors.Is(err, ErrAway) {
			t.Fatalf("opened with %v", err)
		}
		time.Sleep(time.Hour)
		pc.expect(t, forLaptop, "show 1440x900")
		pc.expectRecord(t, true)
		pc.change(func() { pc.away = nil })
		time.Sleep(retryPause)
		pc.expect(t, native, "put back 1920x1080")
		pc.expectRecord(t, false)
	})
}

func TestADriverHiccupIsRetriedBeforeClosing(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		opened := pc.open(t, laptop)
		pc.change(func() { pc.failure = errRefused })
		time.AfterFunc(2*closePause+time.Millisecond, func() { pc.change(func() { pc.failure = nil }) })
		must(t, opened.Close())
		pc.expect(t, native, "show 1440x900", "put back 1920x1080")
	})
}

func TestAReturningViewerKeepsTheTrueOriginal(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		opened := pc.open(t, laptop)
		pc.change(func() { pc.failure = errRefused })
		if err := opened.Close(); !errors.Is(err, errRefused) {
			t.Fatalf("closed with %v", err)
		}
		pc.expect(t, forLaptop, "show 1440x900")
		pc.change(func() { pc.failure = nil })
		again := pc.open(t, laptop)
		time.Sleep(time.Minute)
		pc.expect(t, forLaptop)
		must(t, again.Close())
		pc.expect(t, native, "put back 1920x1080")
	})
}

func TestACrashIsRepairedAtTheNextStart(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.open(t, laptop)
		pc.expect(t, forLaptop, "show 1440x900")
		pc.restart()
		pc.Recover()
		pc.expect(t, native, "put back 1920x1080")
		pc.expectRecord(t, false)

		pc.restart()
		pc.Recover()
		pc.expect(t, native)
	})
}

func TestTheRecordIsWrittenBeforeTheDisplayChanges(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.applying = func() { pc.expectRecord(t, true) }
		opened := pc.open(t, laptop)
		pc.expect(t, forLaptop, "show 1440x900")
		must(t, opened.Close())
		pc.expect(t, native, "put back 1920x1080")
		pc.expectRecord(t, false)
	})
}

func TestCannotSwitchWithoutSavingTheOriginal(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		must(t, os.Mkdir(pc.path, 0o700))
		for range 2 {
			if _, err := pc.Open(laptop); err == nil {
				t.Fatal("changed the display without saving the original mode")
			}
			pc.expect(t, native)
		}
		must(t, os.Remove(pc.path))
		opened := pc.open(t, laptop)
		pc.expectRecord(t, true)
		must(t, opened.Close())
		pc.expectRecord(t, false)
	})
}

func TestARecordFromBeforeARestartChangesNothing(t *testing.T) {
	chosen := at(1600, 900, 60)
	for name, now := range map[string]Mode{"back to the original": native, "chosen by hand": chosen} {
		t.Run(name, func(t *testing.T) {
			onPC(t, func(t *testing.T, pc *rig) {
				pc.open(t, laptop)
				pc.expect(t, forLaptop, "show 1440x900")
				pc.change(func() { pc.shown[desk] = now })
				pc.restart()
				pc.Recover()
				pc.expect(t, now)
				pc.expectRecord(t, false)
			})
		})
	}
}

func TestADamagedRecordDoesNotStopMatching(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		must(t, os.WriteFile(pc.path, []byte("{"), 0o600))
		pc.Recover()
		opened := pc.open(t, laptop)
		must(t, opened.Close())
		pc.expect(t, native, "show 1440x900", "put back 1920x1080")
		pc.expectRecord(t, false)
	})
}

func TestRecoveryDuringASecondSwitch(t *testing.T) {
	for _, after := range []bool{false, true} {
		onPC(t, func(t *testing.T, pc *rig) {
			pc.open(t, laptop)
			pc.changes[desk].Pending = forTablet
			must(t, pc.persist())
			if after {
				pc.shown[desk] = forTablet
			}
			pc.restart()
			pc.Recover()
			pc.expect(t, native, "show 1440x900", "put back 1920x1080")
			pc.expectRecord(t, false)
		})
	}
}

func TestUnconfirmedRestoreKeepsTheRecord(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		opened := pc.open(t, laptop)
		pc.applying = func() { pc.away = ErrAway }
		if err := opened.Close(); !errors.Is(err, ErrAway) {
			t.Fatalf("close: %v", err)
		}
		pc.expectRecord(t, true)
		pc.change(func() { pc.away = nil })
		time.Sleep(2 * retryPause)
		pc.expect(t, native, "show 1440x900", "put back 1920x1080")
		pc.expectRecord(t, false)
	})
}

func TestARefreshRateChangeIsNotConfirmed(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.becomes[forLaptop] = at(1440, 900, 30)
		if _, err := pc.Open(laptop); err == nil {
			t.Fatal("accepted a move to half the refresh rate")
		}
		pc.expect(t, native, "show 1440x900", "put back 1920x1080")
		pc.expectRecord(t, false)
	})
}
