//go:build darwin

package darwin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

var errTemporary = errors.New("temporary trouble")

type fakeMac struct {
	mutex      sync.Mutex
	events     []string
	denied     bool
	sleeping   bool
	stuck      bool
	display    media.Size
	startFails func() error
	capture    *fakeCapture
	mailbox    mailbox
	config     media.Config
	wanted     pipeline.Demand
	hangs      string
	unhang     chan struct{}
	restless   bool
	replaced   int
	changing   bool
	lastWords  error
	refusal    error
}

type fakeCapture struct {
	mac    *fakeMac
	shown  media.Size
	pixels media.Size
	number int
	ended  chan error
}

func (f *fakeMac) log(event string) { f.events = append(f.events, event) }

func (f *fakeMac) change(update func()) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	update()
}

func (f *fakeMac) history() []string {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return slices.Clone(f.events)
}

func (f *fakeMac) count(event string) int {
	total := 0
	for _, seen := range f.history() {
		if seen == event {
			total++
		}
	}
	return total
}

func (f *fakeMac) permitted() bool {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return !f.denied
}

func (f *fakeMac) declareActivity() error {
	f.change(func() {
		f.log("wake")
		if !f.stuck {
			time.AfterFunc(time.Second, func() { f.change(func() { f.sleeping = false }) })
		}
	})
	return nil
}

func (f *fakeMac) asleep() bool {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.sleeping
}

func (f *fakeMac) isChanging() bool {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.changing
}

func (f *fakeMac) keepAwake() (func(), error) {
	f.change(func() { f.log("hold") })
	return func() { f.change(func() { f.log("release") }) }, nil
}

func (f *fakeMac) start(waiting mailbox, config media.Config, wanted pipeline.Demand) (displayCapture, error) {
	f.hang("start")
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if f.sleeping {
		return nil, errors.New("captured a sleeping display")
	}
	if f.startFails != nil {
		if err := f.startFails(); err != nil {
			f.log("start failed")
			return nil, err
		}
	}
	f.log("start")
	f.config, f.wanted = config, wanted
	f.mailbox = waiting
	f.capture = &fakeCapture{
		mac: f, shown: f.display, pixels: pipeline.Fit(f.display, wanted.Limit, wanted.Area), number: f.replaced,
		ended: make(chan error, 1),
	}
	return f.capture, nil
}

func (f *fakeMac) show(t *testing.T) { f.showPainted(t, func([]byte, int) {}) }

func (f *fakeMac) showPainted(t *testing.T, draw func(pixels []byte, stride int)) {
	t.Helper()
	f.mutex.Lock()
	defer f.mutex.Unlock()
	pool, err := newSurfacePool(f.capture.pixels)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Release()
	shown, err := pool.Take()
	if err != nil {
		t.Fatal(err)
	}
	if err := shown.Paint(draw); err != nil {
		t.Fatal(err)
	}
	f.mailbox.Put(picture{Surface: shown, CapturedAt: time.Now()})
}

func (f *fakeMac) endCapture(err error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.capture.ended <- err
}

func (c *fakeCapture) size() media.Size { return c.pixels }

func (c *fakeCapture) stopped() <-chan error { return c.ended }

func (c *fakeCapture) change() displayChange {
	c.mac.mutex.Lock()
	defer c.mac.mutex.Unlock()
	switch {
	case c.mac.replaced != c.number:
		return displayReplaced
	case c.mac.restless || c.mac.display != c.shown:
		return displayDisturbed
	default:
		return displaySteady
	}
}

func (c *fakeCapture) reconfigure(ctx context.Context, wanted pipeline.Demand, abandon func(error)) error {
	return pipeline.AwaitDone(ctx, func() error {
		c.mac.hang("reconfigure")
		var refusal error
		c.mac.change(func() {
			if refusal = c.mac.refusal; refusal != nil {
				return
			}
			c.mac.wanted = wanted
			c.pixels = pipeline.Fit(c.shown, wanted.Limit, wanted.Area)
		})
		return refusal
	}, abandon)
}

func (c *fakeCapture) detach() {
	c.mac.change(func() {
		c.mac.log("stop")
		if c.mac.lastWords != nil {
			c.ended <- c.mac.lastWords
		}
	})
}

func (c *fakeCapture) finish() { c.mac.hang("finish") }

func (f *fakeMac) hang(call string) {
	f.mutex.Lock()
	hangs := f.hangs == call
	f.mutex.Unlock()
	if hangs {
		<-f.unhang
	}
}

type fakeEncoder struct{}

func (fakeEncoder) Encode(_ *surface, forced bool) (pipeline.AccessUnit, error) {
	return pipeline.AccessUnit{Data: []byte{1}, Keyframe: forced}, nil
}

func (fakeEncoder) SetRate(int, int) error { return nil }

func (fakeEncoder) Close() {}

func workingEncoder(pipeline.EncoderSettings) (videoEncoder, error) { return fakeEncoder{}, nil }

func newFakeMac() *fakeMac {
	return &fakeMac{display: media.Size{Width: 3024, Height: 1964}, unhang: make(chan struct{})}
}

func (f *fakeMac) source() media.Source { return f.sourceWith(workingEncoder) }

func (f *fakeMac) sourceWith(factory encoderFactory) media.Source {
	return newScreenSource(captureSystem{
		permitted: f.permitted, power: f, isChanging: f.isChanging, start: f.start,
	}, factory)
}

func startScreen(t *testing.T, ctx context.Context, mac *fakeMac) (media.Source, *mediatest.Recorder) {
	t.Helper()
	recorded := &mediatest.Recorder{}
	started := mac.source()
	if err := started.Start(ctx, hd, recorded.Deliver); err != nil {
		t.Fatal(err)
	}
	return started, recorded
}

func startScreenWith(t *testing.T, mac *fakeMac, config media.Config) (media.Source, *mediatest.Recorder) {
	t.Helper()
	recorded := &mediatest.Recorder{}
	started := mac.source()
	if err := started.Start(t.Context(), config, recorded.Deliver); err != nil {
		t.Fatal(err)
	}
	return started, recorded
}

func assertHistory(t *testing.T, mac *fakeMac, want ...string) {
	t.Helper()
	if got := mac.history(); !slices.Equal(got, want) {
		t.Fatalf("history is %q, want %q", got, want)
	}
}

func TestMissingPermissionNeverTouchesTheDisplay(t *testing.T) {
	mac := newFakeMac()
	mac.denied = true
	err := mac.source().Start(t.Context(), hd, func(media.Frame) { t.Error("frame without permission") })
	if !errors.Is(err, media.ErrPermission) {
		t.Fatalf("got %v, want ErrPermission", err)
	}
	assertHistory(t, mac)
}

func TestScreenWakesTheDisplayBeforeCapturing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		mac.sleeping = true
		source, _ := startScreen(t, t.Context(), mac)
		assertHistory(t, mac, "wake", "hold", "start")
		mediatest.MustClose(t, source)
		assertHistory(t, mac, "wake", "hold", "start", "stop", "release")
		mediatest.AssertNoFailure(t, source)
	})
}

func TestDisplayThatStaysAsleepFailsAfterABoundedWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		mac.sleeping, mac.stuck = true, true
		began := time.Now()
		err := mac.source().Start(t.Context(), hd, func(media.Frame) {})
		if !errors.Is(err, media.ErrUnavailable) {
			t.Fatalf("got %v, want ErrUnavailable", err)
		}
		if waited := time.Since(began); waited != displayWakeTimeout {
			t.Fatalf("waited %v", waited)
		}
		assertHistory(t, mac, "wake")
	})
}

func TestStartWaitsForTheDisplayToBeListed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		attempts := 0
		mac.startFails = func() error {
			if attempts++; attempts < 3 {
				return errNoDisplay
			}
			return nil
		}
		source, _ := startScreen(t, t.Context(), mac)
		defer mediatest.MustClose(t, source)
		if mac.count("hold") != 1 || mac.count("start") != 1 {
			t.Fatalf("history is %q", mac.history())
		}
	})
}

func TestFailedStartReleasesTheDisplay(t *testing.T) {
	mac := newFakeMac()
	mac.startFails = func() error { return errTemporary }
	if err := mac.source().Start(t.Context(), hd, func(media.Frame) {}); !errors.Is(err, errTemporary) {
		t.Fatalf("got %v", err)
	}
	assertHistory(t, mac, "wake", "hold", "start failed", "release")
}

func TestCancellationReleasesTheDisplaySilently(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		ctx, cancel := context.WithCancel(t.Context())
		source, _ := startScreen(t, ctx, mac)
		cancel()
		synctest.Wait()
		assertHistory(t, mac, "wake", "hold", "start", "stop", "release")
		mediatest.AssertNoFailure(t, source)
		mediatest.MustClose(t, source)
	})
}

func TestScreenRecoversWhenTheDisplaySleeps(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		source, recorded := startScreen(t, t.Context(), mac)
		defer mediatest.MustClose(t, source)
		mac.change(func() { mac.sleeping = true })
		time.Sleep(3 * time.Second)
		assertHistory(t, mac, "wake", "hold", "start", "stop", "wake", "start")
		mac.show(t)
		synctest.Wait()
		if recorded.Count() != 1 {
			t.Fatal("no picture after the display woke up")
		}
		mediatest.AssertNoFailure(t, source)
	})
}

func TestScreenFollowsAResolutionChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		source, recorded := startScreen(t, t.Context(), mac)
		defer mediatest.MustClose(t, source)
		mac.show(t)
		synctest.Wait()
		mac.change(func() { mac.display = media.Size{Width: 1920, Height: 1080} })
		time.Sleep(time.Second)
		before := recorded.Count()
		mac.show(t)
		synctest.Wait()
		first, changed := recorded.Since(0)[0], recorded.Since(before)
		if want := (media.Size{Width: 1108, Height: 720}); first.Size != want {
			t.Fatalf("first frame is %v, want %v", first.Size, want)
		}
		if want := (media.Size{Width: 1280, Height: 720}); len(changed) != 1 || changed[0].Size != want || !changed[0].Keyframe {
			t.Fatalf("got %d frames after the change, want one keyframe of %v", len(changed), want)
		}
		mediatest.AssertNoFailure(t, source)
	})
}

func TestScreenSizeFollowsTheBitrate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		mac.display = retina
		source, recorded := startScreenWith(t, mac, media.Config{FPS: 60, BitrateKbps: 6000})
		defer mediatest.MustClose(t, source)
		for _, step := range []struct {
			kbps    int
			settle  time.Duration
			want    media.Size
			resized bool
		}{
			{6000, 0, media.Size{Width: 1786, Height: 1160}, false},
			{2000, 3 * time.Second, media.Size{Width: 1518, Height: 986}, true},
			{10000, 6 * time.Second, media.Size{Width: 2526, Height: 1640}, true},
		} {
			source.SetBitrate(step.kbps)
			time.Sleep(step.settle)
			before := recorded.Count()
			mac.show(t)
			synctest.Wait()
			if got := recorded.Since(before)[0]; got.Size != step.want || got.Keyframe != step.resized {
				t.Fatalf("at %d kbps got %v, keyframe %v", step.kbps, got.Size, got.Keyframe)
			}
		}
		if mac.count("start") != 1 {
			t.Fatal("resizing restarted the capture")
		}
	})
}

func TestRevokedPermissionFailsOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		source, _ := startScreen(t, t.Context(), mac)
		mac.change(func() { mac.denied = true })
		mac.endCapture(errTemporary)
		time.Sleep(time.Second)
		mediatest.AssertFailure(t, source, media.ErrPermission)
		assertHistory(t, mac, "wake", "hold", "start", "stop", "release")
		mediatest.MustClose(t, source)
		mediatest.AssertNoFailure(t, source)
	})
}

func TestStoppingFromTheMenuBarIsFinal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		source, _ := startScreen(t, t.Context(), mac)
		defer mediatest.MustClose(t, source)
		mac.endCapture(errStoppedByUser)
		time.Sleep(time.Second)
		mediatest.AssertFailure(t, source, errStoppedByUser)
		if mac.count("start") != 1 {
			t.Fatal("capture restarted against the user's wish")
		}
	})
}

func TestStoppingOutranksEverythingThatEndsACapture(t *testing.T) {
	wrapped := fmt.Errorf("the stream ended: %w", errStoppedByUser)
	for name, interrupt := range map[string]func(mac *fakeMac, cancel func()){
		"cancellation":        func(_ *fakeMac, cancel func()) { cancel() },
		"replaced display":    func(mac *fakeMac, _ func()) { mac.change(func() { mac.replaced++ }) },
		"disturbed display":   func(mac *fakeMac, _ func()) { mac.change(func() { mac.restless = true }) },
		"sleeping display":    func(mac *fakeMac, _ func()) { mac.change(func() { mac.sleeping = true }) },
		"temporary trouble":   func(mac *fakeMac, _ func()) { mac.endCapture(errTemporary) },
		"trouble while moved": func(mac *fakeMac, _ func()) { mac.change(func() { mac.replaced++ }); mac.endCapture(errTemporary) },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				mac := newFakeMac()
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				source, _ := startScreen(t, ctx, mac)
				defer mediatest.MustClose(t, source)
				mac.change(func() { mac.lastWords = wrapped })
				interrupt(mac, cancel)
				time.Sleep(time.Second)
				mediatest.AssertFailure(t, source, media.ErrStoppedByUser)
				assertHistory(t, mac, "wake", "hold", "start", "stop", "release")
			})
		})
	}
}

func TestStoppingWhileTheSettingsChangeIsFinal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		source, _ := startScreen(t, t.Context(), mac)
		defer mediatest.MustClose(t, source)
		mac.change(func() { mac.refusal = fmt.Errorf("change the settings: %w", errStoppedByUser) })
		source.SetFrameRate(10)
		time.Sleep(time.Second)
		mediatest.AssertFailure(t, source, media.ErrStoppedByUser)
		assertHistory(t, mac, "wake", "hold", "start", "stop", "release")
	})
}

func TestStoppingWhileTheDisplayIsMissingIsFinal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		mac.startFails = func() error { return errors.Join(errNoDisplay, errStoppedByUser) }
		err := mac.source().Start(t.Context(), hd, func(media.Frame) {})
		if !errors.Is(err, media.ErrStoppedByUser) || mac.count("start failed") != 1 {
			t.Fatalf("got %v after %q", err, mac.history())
		}
	})
}

func TestScreenRecoversFromAShortOutageButNotALongOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		source, _ := startScreen(t, t.Context(), mac)
		defer mediatest.MustClose(t, source)
		mac.change(func() { mac.startFails = func() error { return errTemporary } })
		mac.endCapture(errTemporary)
		time.Sleep(pipeline.RecoveryWindow / 2)
		mediatest.AssertNoFailure(t, source)
		mac.change(func() { mac.startFails = nil })
		time.Sleep(time.Minute)
		mediatest.AssertNoFailure(t, source)
		mac.change(func() { mac.startFails = func() error { return errTemporary } })
		mac.endCapture(errTemporary)
		time.Sleep(pipeline.RecoveryWindow / 2)
		mediatest.AssertNoFailure(t, source)
		time.Sleep(pipeline.RecoveryWindow)
		mediatest.AssertFailure(t, source, errTemporary)
	})
}

func TestRestartedCaptureKeepsTheLatestSettings(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		source := mac.source()
		config := hd
		config.HideCursor = true
		if err := source.Start(t.Context(), config, func(media.Frame) {}); err != nil {
			t.Fatal(err)
		}
		source.SetFrameRate(24)
		source.SetMaxSize(media.Size{Width: 1920, Height: 1080}, true)
		synctest.Wait()
		mac.endCapture(errTemporary)
		time.Sleep(time.Second)
		mediatest.MustClose(t, source)
		if mac.count("start") != 2 || !mac.config.HideCursor || mac.wanted.FPS != 24 {
			t.Fatalf("restarted %d times with %+v and %+v", mac.count("start")-1, mac.config, mac.wanted)
		}
		if want := (media.Size{Width: 1662, Height: 1080}); mac.capture.pixels != want {
			t.Fatalf("restarted at %v, want %v", mac.capture.pixels, want)
		}
	})
}

func TestAnUnsettledDisplayIsGivenUpOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		source, _ := startScreen(t, t.Context(), mac)
		defer mediatest.MustClose(t, source)
		mac.change(func() { mac.restless = true })
		time.Sleep(pipeline.RecoveryWindow / 2)
		mediatest.AssertNoFailure(t, source)
		time.Sleep(pipeline.RecoveryWindow)
		mediatest.AssertFailure(t, source, errDisplayUnsettled)
	})
}

func TestCloseDoesNotWaitForAHangingCaptureService(t *testing.T) {
	for _, call := range []string{"finish", "reconfigure"} {
		t.Run(call, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				mac := newFakeMac()
				source, _ := startScreen(t, t.Context(), mac)
				mac.change(func() { mac.hangs = call })
				source.SetFrameRate(10)
				synctest.Wait()
				began := time.Now()
				mediatest.MustClose(t, source)
				if waited := time.Since(began); waited != 0 {
					t.Fatalf("Close took %v", waited)
				}
				assertHistory(t, mac, "wake", "hold", "start", "stop", "release")
				close(mac.unhang)
			})
		})
	}
}

func TestCloseInterruptsAHangingStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		mac.hangs = "start"
		source := mac.source()
		started := make(chan error, 1)
		go func() { started <- source.Start(t.Context(), hd, func(media.Frame) {}) }()
		time.Sleep(time.Second)
		began := time.Now()
		mediatest.MustClose(t, source)
		if err := <-started; !errors.Is(err, context.Canceled) || time.Since(began) != 0 {
			t.Fatalf("Start returned %v after %v", err, time.Since(began))
		}
		assertHistory(t, mac, "wake", "hold", "release")
		close(mac.unhang)
		synctest.Wait()
		assertHistory(t, mac, "wake", "hold", "release", "start", "stop")
	})
}
