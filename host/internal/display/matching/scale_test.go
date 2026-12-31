package matching

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

func TestWindowsScaleMatchesTheActualMode(t *testing.T) {
	for _, test := range []struct {
		view                   display.Size
		mode                   Mode
		current, maximum, want int
	}{
		{sameSize, native, 175, 200, 100},
		{display.Size{Width: 1920, Height: 970}, native, 150, 175, 100},
		{display.Size{Width: 1920, Height: 970}, at(2560, 1440, 60), 150, 250, 150},
		{sameSize, at(3840, 2160, 60), 100, 300, 200},
		{sameSize, at(3840, 2160, 60), 125, 150, 150},
		{display.Size{Width: 1080, Height: 1920}, at(1080, 1920, 60), 150, 200, 100},
		{display.Size{Width: 390, Height: 844}, native, 100, 250, 125},
		{display.Size{Width: 1590, Height: 970}, native, 100, 200, 125},
		{display.Size{Width: 1728, Height: 970}, native, 125, 200, 125},
		{display.Size{Width: 1440, Height: 900}, at(1280, 720, 60), 150, 175, 100},
	} {
		if got := scaleFor(test.view, test.mode, test.current, test.maximum); got != test.want {
			t.Errorf("matching %v to %v at %d%% got %d%%, want %d%%", test.mode, test.view, test.current, got, test.want)
		}
	}
}

func TestScaleOnlyChangeIsJournaledAndRestored(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.percent, pc.maximum = 175, 200
		pc.settingScale = func() {
			saved := record{path: pc.path}
			entries, err := saved.load()
			must(t, err)
			if len(entries) != 1 || entries[0].DPI.Original.Percent != 175 || entries[0].DPI.Pending.Percent != 100 {
				t.Fatalf("missing scale-only recovery before write: %+v", entries)
			}
			pc.settingScale = nil
		}
		opened := pc.open(t, sameSize)
		pc.expect(t, native, "scale 100")
		pc.expectRecord(t, true)
		must(t, opened.Resize(display.Size{Width: 1900, Height: 1050}))
		pc.expect(t, native)
		must(t, opened.Resize(display.Size{Width: 1536, Height: 864}))
		pc.expect(t, native, "scale 125")
		must(t, opened.Close())
		pc.expect(t, native, "scale 175")
		pc.expectRecord(t, false)
	})
}

func TestResolutionAndScaleRestoreIndependently(t *testing.T) {
	wide := at(2560, 1661, 60)
	for _, test := range []struct {
		name    string
		manual  Mode
		percent int
		want    Mode
		events  []string
	}{
		{"neither changed", Mode{}, 0, wide, []string{"put back 2560x1661", "scale 150"}},
		{"changed scale", Mode{}, 125, wide, []string{"put back 2560x1661"}},
		{"changed mode", forLaptop, 0, forLaptop, []string{"scale 150"}},
		{"changed both", forLaptop, 125, forLaptop, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			onPC(t, func(t *testing.T, pc *rig) {
				pc.percent, pc.maximum = 150, 200
				pc.shown[desk], pc.saved[desk] = wide, wide
				opened := pc.open(t, sameSize)
				pc.expect(t, native, "show 1920x1080", "scale 100")
				pc.change(func() {
					if test.manual != (Mode{}) {
						pc.shown[desk] = test.manual
					}
					if test.percent != 0 {
						pc.percent = test.percent
					}
				})
				must(t, opened.Close())
				pc.expect(t, test.want, test.events...)
				pc.expectRecord(t, false)
			})
		})
	}
}

func TestManualScaleWinsOverResizingAndClosing(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.percent, pc.maximum = 150, 200
		opened := pc.open(t, sameSize)
		pc.expect(t, native, "scale 100")
		pc.change(func() { pc.percent = 125 })
		must(t, opened.Resize(sameSize))
		must(t, opened.Resize(display.Size{Width: 1900, Height: 1070}))
		must(t, opened.Close())
		pc.expect(t, native)
		pc.expectRecord(t, false)
	})
}

func TestManualScaleWinsEvenWhenItMatchesThePlannedChange(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.percent, pc.maximum = 150, 200
		pc.settingScale = func() {
			pc.percent = 100
			pc.settingScale = nil
		}
		opened := pc.open(t, sameSize)
		must(t, opened.Resize(display.Size{Width: 1536, Height: 864}))
		must(t, opened.Close())
		pc.expect(t, native)
		pc.expectRecord(t, false)
	})
}

func TestScaleRecoveryAfterCrash(t *testing.T) {
	for _, test := range []struct {
		name    string
		percent int
		events  []string
	}{
		{"before write", 175, nil},
		{"after write", 100, []string{"scale 175"}},
		{"after manual edit", 125, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			onPC(t, func(t *testing.T, pc *rig) {
				pc.percent, pc.maximum = test.percent, 200
				c := change{Screen: desk, Scale: 1.75, Original: native, Shown: native, Saved: native,
					DPI: scaling{Original: Scale{}.at(175), Shown: Scale{}.at(175), Pending: Scale{}.at(100)}}
				must(t, pc.record.save([]change{c}))
				pc.restart()
				pc.Recover()
				pc.expect(t, native, test.events...)
				pc.expectRecord(t, false)
			})
		})
	}
}

func TestScaleFailureLeavesResolutionMatchingAvailable(t *testing.T) {
	for _, test := range []struct {
		name              string
		percent           int
		readErr, writeErr error
	}{
		{"custom scale", 137, nil, nil},
		{"unavailable", 150, errRefused, nil},
		{"write refused", 150, nil, errRefused},
	} {
		t.Run(test.name, func(t *testing.T) {
			onPC(t, func(t *testing.T, pc *rig) {
				pc.percent, pc.maximum = test.percent, 200
				pc.scaleReadErr, pc.scaleWriteErr = test.readErr, test.writeErr
				wide := at(2560, 1661, 60)
				pc.shown[desk], pc.saved[desk] = wide, wide
				opened := pc.open(t, sameSize)
				pc.expect(t, native, "show 1920x1080")
				must(t, opened.Close())
				pc.expect(t, wide, "put back 2560x1661")
				pc.expectRecord(t, false)
			})
		})
	}
}

func TestScaleOnlyChangeNeedsARecoveryFile(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.percent, pc.maximum = 150, 200
		must(t, os.Mkdir(pc.path, 0o700))
		opened := pc.open(t, sameSize)
		must(t, opened.Close())
		pc.expect(t, native)
	})
}

func TestScaleWaitsForTheNewResolution(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.percent, pc.maximum = 150, 200
		wide := at(2560, 1661, 60)
		pc.shown[desk], pc.saved[desk] = wide, wide
		pc.applying = func() {
			pc.applying = func() {}
			pc.scaleReadErr = errRefused
			time.AfterFunc(650*time.Millisecond, func() { pc.change(func() { pc.scaleReadErr = nil }) })
		}
		opened := pc.open(t, sameSize)
		pc.expect(t, native, "show 1920x1080", "scale 100")
		must(t, opened.Close())
		pc.expect(t, wide, "put back 2560x1661", "scale 150")
	})
}

func TestScaleRestoreCanProceedIfRecoveryFileBecomesUnwritable(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.percent, pc.maximum = 150, 200
		opened := pc.open(t, sameSize)
		pc.expect(t, native, "scale 100")
		must(t, os.Remove(pc.path))
		must(t, os.Mkdir(pc.path, 0o700))
		must(t, opened.Close())
		pc.expect(t, native, "scale 150")
	})
}

func TestReturningViewerKeepsTheOriginalScale(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.percent, pc.maximum = 175, 200
		opened := pc.open(t, sameSize)
		pc.change(func() { pc.scaleWriteErr = errRefused })
		if err := opened.Close(); !errors.Is(err, errRefused) {
			t.Fatalf("closed with %v", err)
		}
		pc.expect(t, native, "scale 100")
		pc.expectRecord(t, true)
		pc.change(func() { pc.scaleWriteErr = nil })
		again := pc.open(t, sameSize)
		time.Sleep(time.Minute)
		pc.expect(t, native)
		must(t, again.Close())
		pc.expect(t, native, "scale 175")
		pc.expectRecord(t, false)
	})
}

func TestScaleReadFailsAfterWriteAndDisplayReturns(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.percent, pc.maximum = 150, 200
		pc.settingScale = func() { pc.scaleReadErr = ErrAway; pc.settingScale = nil }
		opened := pc.open(t, sameSize)
		pc.expect(t, native, "scale 100")
		if err := opened.Close(); !errors.Is(err, ErrAway) {
			t.Fatalf("close: %v", err)
		}
		pc.expectRecord(t, true)
		pc.change(func() { pc.scaleReadErr = nil })
		time.Sleep(retryPause * 2)
		pc.expect(t, native, "scale 150")
		pc.expectRecord(t, false)
	})
}

func TestWindowsRecommendsADifferentScaleAfterAResolutionChange(t *testing.T) {
	for _, crash := range []bool{false, true} {
		onPC(t, func(t *testing.T, pc *rig) {
			pc.lowest, pc.percent, pc.maximum = -2, 150, 200
			pc.offered = []Mode{native, forLaptop}
			opened := pc.open(t, display.Size{Width: 1536, Height: 864})
			pc.expect(t, native, "scale 125")
			pc.applying = func() {
				if pc.shown[desk] == native {
					pc.lowest, pc.percent = -1, 100
				} else {
					pc.lowest, pc.percent = -2, 125
				}
			}
			must(t, opened.Resize(laptop))
			pc.expect(t, forLaptop, "show 1440x900")
			pc.expectRecord(t, true)
			if crash {
				pc.restart()
				pc.Recover()
			} else {
				must(t, opened.Close())
			}
			pc.expect(t, native, "put back 1920x1080", "scale 150")
			pc.expectRecord(t, false)
		})
	}
}

func TestScaleCanArriveAfterWindowsTimesOut(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.percent, pc.maximum = 150, 200
		pc.settingScale = func() {
			pc.scaleWriteErr, pc.settingScale = ErrScalePending, nil
			time.AfterFunc(time.Second, func() {
				pc.change(func() { pc.percent, pc.scaleWriteErr = 100, nil })
			})
		}
		opened := pc.open(t, sameSize)
		pc.expectRecord(t, true)
		must(t, opened.Close())
		pc.expect(t, native, "scale 150")
		pc.expectRecord(t, false)
	})
}

func TestUserChoosingCustomScaleStopsRecovery(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.percent, pc.maximum = 150, 200
		opened := pc.open(t, sameSize)
		pc.expect(t, native, "scale 100")
		pc.change(func() { pc.scaleReadErr = ErrCustomScale })
		must(t, opened.Close())
		pc.expect(t, native)
		pc.expectRecord(t, false)
	})
}

func TestResolutionMatchingContinuesWithAnUnreachableScale(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.percent, pc.maximum = 150, 200
		opened := pc.open(t, sameSize)
		pc.expect(t, native, "scale 100")
		pc.change(func() { pc.scaleReadErr = ErrAway })
		if err := opened.Close(); !errors.Is(err, ErrAway) {
			t.Fatal(err)
		}
		pc.expect(t, native)
		pc.change(func() { pc.shown[desk] = forLaptop })
		again := pc.open(t, sameSize)
		pc.expect(t, native, "show 1920x1080")
		pc.expectRecord(t, true)
		pc.change(func() { pc.scaleReadErr = nil })
		must(t, again.Close())
		time.Sleep(retryPause)
		pc.expect(t, forLaptop, "put back 1440x900", "scale 150")
		pc.expectRecord(t, false)
	})
}

func TestManualScaleIsDetectedBeforeWindowsRecalculatesIt(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		wide := at(2560, 1661, 60)
		pc.shown[desk], pc.saved[desk] = wide, wide
		pc.lowest, pc.percent, pc.maximum = 0, 150, 200
		pc.applying = func() {
			if pc.shown[desk] == wide {
				pc.lowest, pc.percent = -1, 175
			} else {
				pc.lowest, pc.percent = 0, 100
			}
		}
		opened := pc.open(t, sameSize)
		pc.expect(t, native, "show 1920x1080", "scale 100")
		pc.change(func() { pc.percent = 125 })
		must(t, opened.Close())
		pc.expect(t, wide, "put back 2560x1661")
		pc.expectRecord(t, false)
	})
}

func TestManualResolutionAndSamePercentageKeepTheNewScaleStep(t *testing.T) {
	onPC(t, func(t *testing.T, pc *rig) {
		pc.lowest, pc.percent, pc.maximum = -2, 150, 200
		opened := pc.open(t, sameSize)
		pc.expect(t, native, "scale 100")
		pc.change(func() {
			pc.shown[desk] = forLaptop
			pc.lowest, pc.percent = -1, 100
		})
		must(t, opened.Close())
		pc.expect(t, forLaptop)
		pc.expectRecord(t, false)
	})
}
