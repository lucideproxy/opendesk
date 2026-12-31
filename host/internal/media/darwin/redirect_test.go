//go:build darwin

package darwin

import (
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

const rearrangeTime = 270 * time.Millisecond

func (f *fakeMac) replaceDisplay(size media.Size) {
	f.change(func() { f.changing, f.display = true, size })
	time.Sleep(rearrangeTime)
	f.change(func() {
		f.changing = false
		f.replaced++
	})
}

func TestReplacingTheDisplayNeverEndsTheSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		source, _ := startScreen(t, t.Context(), mac)
		defer mediatest.MustClose(t, source)
		const changes = 200
		for step := range changes {
			mac.replaceDisplay(media.Size{Width: 1600 + 2*step, Height: 3464})
			time.Sleep(2 * displayCheckInterval)
		}
		mediatest.AssertNoFailure(t, source)
		if starts := mac.count("start"); starts != changes+1 {
			t.Fatalf("started %d times for %d changes", starts, changes)
		}
	})
}

func TestCaptureWaitsUntilTheDisplayIsReplaced(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		source, _ := startScreen(t, t.Context(), mac)
		defer mediatest.MustClose(t, source)
		mac.change(func() { mac.changing, mac.restless = true, true })
		mac.endCapture(errTemporary)
		time.Sleep(time.Second)
		if mac.count("start") != 1 {
			t.Fatal("captured a display that was being rearranged")
		}
		mac.change(func() { mac.changing, mac.restless = false, false })
		time.Sleep(displayCheckInterval)
		synctest.Wait()
		if mac.count("start") != 2 {
			t.Fatal("capture did not continue")
		}
		mediatest.AssertNoFailure(t, source)
	})
}

func TestARemovedDisplayMovesTheCaptureInsteadOfEndingIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		source, _ := startScreen(t, t.Context(), mac)
		defer mediatest.MustClose(t, source)
		mac.change(func() { mac.replaced++ })
		mac.endCapture(errTemporary)
		time.Sleep(time.Second)
		mediatest.AssertNoFailure(t, source)
		assertHistory(t, mac, "wake", "hold", "start", "stop", "wake", "start")
	})
}

func TestStoppingWhileTheDisplayIsReplacedIsFinal(t *testing.T) {
	for name, disturb := range map[string]func(mac *fakeMac){
		"changing": func(mac *fakeMac) { mac.changing, mac.restless = true, true },
		"replaced": func(mac *fakeMac) { mac.replaced++ },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				mac := newFakeMac()
				source, _ := startScreen(t, t.Context(), mac)
				defer mediatest.MustClose(t, source)
				mac.change(func() { disturb(mac) })
				mac.endCapture(fmt.Errorf("the stream ended: %w", errStoppedByUser))
				time.Sleep(time.Second)
				mac.change(func() { mac.changing, mac.restless = false, false })
				time.Sleep(time.Second)
				mediatest.AssertFailure(t, source, media.ErrStoppedByUser)
				assertHistory(t, mac, "wake", "hold", "start", "stop", "release")
			})
		})
	}
}

func TestAReplacedDisplayThatCannotBeCapturedIsGivenUpOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		source, _ := startScreen(t, t.Context(), mac)
		defer mediatest.MustClose(t, source)
		mac.change(func() { mac.startFails = func() error { return errNoDisplay } })
		mac.replaceDisplay(retina)
		time.Sleep(pipeline.RecoveryWindow / 2)
		mediatest.AssertNoFailure(t, source)
		time.Sleep(pipeline.RecoveryWindow)
		mediatest.AssertFailure(t, source, errNoDisplay)
	})
}
