package capture

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

func TestPicturesFollowTheWantedFrameRate(t *testing.T) {
	const period = 10 * time.Second
	uneven := []time.Duration{0, time.Millisecond, -time.Millisecond, 2 * time.Millisecond, 0}
	cases := map[string]struct {
		refresh     int
		jitter      []time.Duration
		fps         int
		least, most int
		delay       time.Duration
	}{
		"same as the monitor":     {60, nil, 60, 595, 602, 0},
		"uneven monitor":          {60, uneven, 60, 590, 602, 0},
		"faster monitor":          {144, nil, 60, 595, 602, time.Second / 144},
		"slightly faster monitor": {75, nil, 60, 590, 602, time.Second / 75},
		"slower monitor":          {30, nil, 60, 298, 302, 0},
		"half the monitor":        {60, nil, 30, 297, 302, time.Second / 60},
		"monitor below 60 Hz":     {59, uneven, 60, 580, 592, 0},
		"120 fps":                 {120, nil, 120, 1190, 1202, 0},
		"uneven 120 fps":          {120, uneven, 120, 1180, 1202, 0},
		"120 fps from 59 Hz":      {59, nil, 120, 585, 592, 0},
		"121 Hz at 120 fps":       {121, nil, 120, 1195, 1202, 0},
		"123 Hz at 120 fps":       {123, nil, 120, 1195, 1202, 0},
		"uneven 123 Hz":           {123, uneven, 120, 1170, 1202, time.Second / 123},
		"125 Hz at 120 fps":       {125, nil, 120, 1190, 1202, time.Second / 125},
		"144 Hz at 120 fps":       {144, nil, 120, 1190, 1202, time.Second / 144},
		"61 Hz at 60 fps":         {61, nil, 60, 595, 602, 0},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				system := usualSystem()
				system.period, system.jitter = time.Second/time.Duration(test.refresh), test.jitter
				watching := mustWatch(t, system)
				watching.feed.Adjust(pipeline.Demand{FPS: test.fps, Area: pipeline.LargestArea})
				time.Sleep(time.Second)
				watching.forget()
				time.Sleep(period)
				pictures := watching.pictures()
				if len(pictures) < test.least || len(pictures) > test.most {
					t.Fatalf("got %d pictures in %v", len(pictures), period)
				}
				for index := 1; index < len(pictures); index++ {
					if !pictures[index].CapturedAt.After(pictures[index-1].CapturedAt) {
						t.Fatal("the same update was shown twice")
					}
				}
				if watching.oldest() > test.delay {
					t.Fatalf("a picture was %v old, want at most %v", watching.oldest(), test.delay)
				}
				assertRate(t, pictures, test.fps)
				watching.leave(t)
			})
		})
	}
}

func TestPicturesStayFreshAfterAStall(t *testing.T) {
	cases := map[string]struct {
		milliHertz, fps int
		stall           time.Duration
	}{
		"60 Hz":              {60_000, 60, 25 * time.Millisecond},
		"NTSC timing":        {59_940, 60, 25 * time.Millisecond},
		"just above 60 Hz":   {60_050, 60, 0},
		"120 Hz":             {120_000, 120, 13 * time.Millisecond},
		"just above 120 Hz":  {120_100, 120, 0},
		"twice what we want": {120_000, 60, 25 * time.Millisecond},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				system := usualSystem()
				system.period = time.Second * 1000 / time.Duration(test.milliHertz)
				watching := mustWatch(t, system)
				watching.feed.Adjust(pipeline.Demand{FPS: test.fps, Area: pipeline.LargestArea})
				time.Sleep(time.Second)
				system.change(func() { system.stalls = []time.Duration{test.stall} })
				time.Sleep(200 * time.Millisecond)
				watching.forget()
				time.Sleep(time.Minute)
				pictures, allowed := watching.pictures(), time.Duration(0)
				if test.milliHertz > 1100*test.fps {
					allowed = system.period
				}
				if watching.oldest() > allowed {
					t.Errorf("a picture was %v old, want at most %v", watching.oldest(), allowed)
				}
				if got, least := len(pictures), 60*min(test.fps, test.milliHertz/1000)-2; got < least {
					t.Errorf("got %d pictures in a minute, want at least %d", got, least)
				}
				assertRate(t, pictures, test.fps)
				watching.leave(t)
			})
		})
	}
}

func assertRate(t *testing.T, pictures []picture, fps int) {
	t.Helper()
	interval := pipeline.FrameInterval(fps)
	for _, count := range []int{fps / 4, fps, 10 * fps, 60 * fps} {
		for index := count; index < len(pictures); index++ {
			took := pictures[index].CapturedAt.Sub(pictures[index-count].CapturedAt)
			if least := time.Duration(count-1) * interval; took < least {
				t.Fatalf("%d pictures took only %v, want at least %v", count, took, least)
			}
		}
	}
}

func TestAPointerThatMovesDoesNotRaiseTheFrameRate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := usualSystem()
		system.period, system.restless = time.Second/123, 2*time.Millisecond
		watching := mustWatch(t, system)
		watching.feed.Adjust(pipeline.Demand{FPS: 120, Area: pipeline.LargestArea})
		time.Sleep(time.Second)
		watching.forget()
		time.Sleep(10 * time.Second)
		pictures := watching.pictures()
		if len(pictures) < 1195 || len(pictures) > 1202 || watching.oldest() > 0 {
			t.Fatalf("got %d pictures that were up to %v old", len(pictures), watching.oldest())
		}
		assertRate(t, pictures, 120)
		watching.leave(t)
	})
}

func TestTheLastUpdateIsAlwaysShown(t *testing.T) {
	for _, restless := range []time.Duration{0, 2 * time.Millisecond} {
		withheld := 0
		for updates := 100; updates < 200; updates++ {
			synctest.Test(t, func(t *testing.T) {
				system := usualSystem()
				system.period, system.updates, system.restless = time.Second/123, updates, restless
				watching := mustWatch(t, system)
				watching.feed.Adjust(pipeline.Demand{FPS: 120, Area: pipeline.LargestArea})
				time.Sleep(3 * time.Second)
				pictures := watching.pictures()
				last, want := pictures[len(pictures)-1].CapturedAt, system.opened()[0].updateAt(updates)
				if !last.Equal(want) {
					t.Fatalf("the last of %d updates is missing, the picture is %v older", updates, want.Sub(last))
				}
				if longest := 2 * pipeline.FrameInterval(120); watching.oldest() > longest {
					t.Fatalf("the last of %d updates was shown after %v", updates, watching.oldest())
				}
				if watching.oldest() > 0 {
					withheld++
				}
				watching.leave(t)
			})
		}
		if withheld == 0 {
			t.Fatal("no last update was withheld, so nothing was tested")
		}
	}
}

func TestAStillScreenIsSentOnceAndAgainInANewSize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		watching := mustWatch(t, usualSystem())
		time.Sleep(time.Minute)
		if got := len(watching.pictures()); got != 1 {
			t.Fatalf("got %d pictures of a still screen", got)
		}
		smaller := pipeline.Demand{FPS: 60, Area: pipeline.LargestArea, Limit: media.Size{Width: 960}}
		watching.feed.Adjust(smaller)
		time.Sleep(2 * longestWait)
		if got := watching.pictures(); len(got) != 2 || got[1].Surface.Size() != (media.Size{Width: 960, Height: 540}) {
			t.Fatalf("got %d pictures after the size changed", len(got))
		}
		if age := time.Since(watching.pictures()[1].CapturedAt); age > 2*longestWait {
			t.Fatalf("the resized picture claims to be %v old", age)
		}
		watching.lock.Lock()
		watching.largest = 320 * 180
		watching.lock.Unlock()
		time.Sleep(2 * longestWait)
		if got := watching.pictures(); len(got) != 3 || got[2].Surface.Size() != (media.Size{Width: 320, Height: 180}) {
			t.Fatalf("got %d pictures after the encoder refused the size", len(got))
		}
		watching.leave(t)
	})
}

func TestTheStreamSurvivesALockedScreen(t *testing.T) {
	kinds := map[string]error{"duplicated": nil, "copied": errUnsupported}
	for name, duplicable := range kinds {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				system := usualSystem()
				system.duplicable, system.period = duplicable, time.Second/60
				watching := mustWatch(t, system)
				time.Sleep(time.Second)
				system.change(func() { system.locked = true })
				time.Sleep(time.Second)
				watching.forget()
				time.Sleep(8 * time.Hour)
				if got := len(watching.pictures()); got != 0 {
					t.Fatalf("got %d pictures of a locked screen", got)
				}
				system.change(func() { system.locked = false })
				time.Sleep(time.Second)
				if got := len(watching.pictures()); got < 30 {
					t.Fatalf("got %d pictures after unlocking", got)
				}
				watching.mustNotFail(t)
				watching.leave(t)
			})
		})
	}
}

func TestALockedScreenIsBlackAtFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := usualSystem()
		system.locked = true
		watching := mustWatch(t, system)
		if got := watching.feed.Size(); got != desk.Size {
			t.Fatalf("started with %v", got)
		}
		time.Sleep(time.Hour)
		if got := len(watching.pictures()); got != 1 {
			t.Fatalf("got %d pictures of a locked screen", got)
		}
		image, err := watching.pictures()[0].Surface.Image()
		if err != nil || image.Data[0] != 16 || image.Data[len(image.Data)-1] != 128 {
			t.Fatalf("the locked screen is not black: %v", err)
		}
		system.change(func() { system.locked = false })
		time.Sleep(time.Second)
		if got := len(watching.pictures()); got != 2 {
			t.Fatalf("got %d pictures after unlocking", got)
		}
		watching.leave(t)
	})
}

func TestTheScreenIsOpenedAgainWhenItChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := usualSystem()
		watching := mustWatch(t, system)
		time.Sleep(time.Second)
		turned := Display{Name: "desk", Size: media.Size{Width: 1080, Height: 1920}}
		system.change(func() { system.display = turned })
		time.Sleep(time.Second)
		if got := watching.pictures(); len(got) != 2 || got[1].Surface.Size() != turned.Size {
			t.Fatalf("got %d pictures after turning the screen", len(got))
		}
		system.change(func() { system.breaks = ErrChanged })
		time.Sleep(longestWait)
		system.change(func() { system.breaks = nil })
		time.Sleep(pipeline.RetryDelay + longestWait)
		if got := len(watching.pictures()); got != 3 {
			t.Fatalf("got %d pictures after losing access for a moment", got)
		}
		for _, grabber := range system.opened() {
			if grabber.copying {
				t.Fatal("the screen was copied after a harmless change")
			}
		}
		watching.mustNotFail(t)
		watching.leave(t)
	})
}

func TestASmallHiccupAfterUnlockingDoesNotLeadToCopies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := usualSystem()
		watching := mustWatch(t, system)
		time.Sleep(time.Second)
		system.change(func() { system.locked = true })
		time.Sleep(time.Hour)
		system.change(func() { system.locked, system.duplicable = false, errUnsupported })
		time.Sleep(duplicationGrace / 2)
		system.change(func() { system.duplicable = nil })
		time.Sleep(time.Second)
		if got := system.opened(); len(got) != 2 || got[1].copying {
			t.Fatalf("opened %d grabbers", len(got))
		}
		watching.leave(t)
	})
}

func TestNothingIsSentBeforeThereIsAPicture(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := usualSystem()
		system.silence = 500 * time.Millisecond
		watching := mustWatch(t, system)
		time.Sleep(150 * time.Millisecond)
		watching.feed.Adjust(pipeline.Demand{FPS: 60, Area: pipeline.LargestArea, Limit: media.Size{Width: 960}})
		time.Sleep(time.Second)
		if got := watching.pictures(); len(got) != 1 || got[0].Surface.Size().Width != 960 || len(system.opened()) != 1 {
			t.Fatalf("got %d pictures from %d grabbers", len(got), len(system.opened()))
		}
		watching.leave(t)
	})
}

func TestTheScreenIsCopiedWhileItCannotBeDuplicated(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := usualSystem()
		system.duplicable, system.period = errUnsupported, time.Second/60
		watching := mustWatch(t, system)
		time.Sleep(3 * time.Minute)
		watching.mustNotFail(t)
		if got := len(system.opened()); got != 1 || !system.opened()[0].copying {
			t.Fatalf("opened %d grabbers", got)
		}
		system.change(func() { system.duplicable = nil })
		time.Sleep(longestCopying + time.Second)
		if got := len(system.opened()); got != 2 || system.opened()[1].copying {
			t.Fatalf("opened %d grabbers after duplication became possible", got)
		}
		watching.forget()
		time.Sleep(time.Second)
		if got := len(watching.pictures()); got < 58 {
			t.Fatalf("got %d pictures from the duplicate", got)
		}
		watching.leave(t)
	})
}

func TestADuplicateThatKeepsBreakingIsReplacedByCopies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := usualSystem()
		system.period = time.Second / 60
		watching := mustWatch(t, system)
		time.Sleep(time.Second)
		system.change(func() { system.breaks = ErrChanged })
		time.Sleep(duplicationGrace + time.Second)
		watching.forget()
		time.Sleep(10 * time.Minute)
		if got := len(watching.pictures()); got < 10*60*60*9/10 {
			t.Fatalf("got only %d pictures in ten minutes", got)
		}
		watching.mustNotFail(t)
		watching.leave(t)
	})
}

func TestScreensThatStayAwayEndTheStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := usualSystem()
		watching := mustWatch(t, system)
		time.Sleep(time.Second)
		system.change(func() { system.displayError = errNoDisplay })
		time.Sleep(pipeline.RecoveryWindow - time.Second)
		watching.mustNotFail(t)
		system.change(func() { system.displayError = nil })
		time.Sleep(time.Second)
		if got := len(watching.pictures()); got != 2 {
			t.Fatalf("got %d pictures after the screen returned", got)
		}
		system.change(func() { system.displayError = errNoDisplay })
		time.Sleep(pipeline.RecoveryWindow + time.Second)
		select {
		case err := <-watching.feed.Failed():
			if !errors.Is(err, media.ErrUnavailable) || !errors.Is(err, errNoDisplay) {
				t.Fatalf("got %v", err)
			}
		default:
			t.Fatal("the stream goes on without a screen")
		}
		watching.leave(t)
	})
}

func TestStartingReportsWhyItFails(t *testing.T) {
	cases := map[string]func(*fakeSystem){
		"no thread": func(f *fakeSystem) { f.entryError = errUnsupported },
		"no way to see the screen": func(f *fakeSystem) {
			f.duplicable, f.copyable = errNoDisplay, errUnsupported
		},
	}
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				system := usualSystem()
				prepare(system)
				_, err := Open(system, func() int { return pipeline.LargestArea })(t.Context(), media.Config{}, usualDemand)
				if !errors.Is(err, media.ErrUnavailable) || !errors.Is(err, errUnsupported) {
					t.Fatalf("got %v", err)
				}
				system.assertTidy(t)
			})
		})
	}
}

func TestStartingCanBeCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := usualSystem()
		system.displayError = errNoDisplay
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		started := time.Now()
		_, err := Open(system, func() int { return pipeline.LargestArea })(ctx, media.Config{}, usualDemand)
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(started) > 1100*time.Millisecond {
			t.Fatalf("got %v after %v", err, time.Since(started))
		}
		system.assertTidy(t)
	})
}

func TestClosingDoesNotWaitForeverForTheScreen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := usualSystem()
		system.hang = make(chan struct{})
		watching := mustWatch(t, system)
		started := time.Now()
		watching.feed.Close()
		if took := time.Since(started); took > longestStop+time.Second {
			t.Fatalf("closing took %v", took)
		}
		close(system.hang)
		watching.stop()
		<-watching.done
		system.assertTidy(t)
	})
}

func TestThePointerSettingReachesEveryGrabber(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, hidden := range []bool{true, false} {
			for _, duplicable := range []error{nil, errUnsupported} {
				system := usualSystem()
				system.duplicable = duplicable
				feed, err := Open(system, func() int { return pipeline.LargestArea })(
					t.Context(), media.Config{HideCursor: hidden}, usualDemand)
				if err != nil {
					t.Fatal(err)
				}
				feed.Close()
				if system.opened()[0].hidden != hidden {
					t.Fatalf("hidden is %v, want %v", system.opened()[0].hidden, hidden)
				}
			}
		}
	})
}
