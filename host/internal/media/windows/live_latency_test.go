//go:build windows && screencapture

package windows

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	displaywindows "github.com/lucideproxy/opendesk/host/internal/display/windows"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/capture"
	"github.com/lucideproxy/opendesk/host/internal/media/encoding"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	usualWait    = 100 * time.Millisecond
	settlingTime = 2 * time.Second
	measuredTime = 10 * time.Second
	drainingTime = 500 * time.Millisecond
)

type watchedDesktop struct {
	desktop
	watch  *mediatest.Stopwatch
	copied atomic.Bool
}

type watchedGrabber struct {
	capture.Grabber
	watch *mediatest.Stopwatch
}

func (w *watchedDesktop) Duplicate(shown capture.Display, hideCursor bool) (capture.Grabber, error) {
	made, err := w.desktop.Duplicate(shown, hideCursor)
	if err != nil {
		return nil, err
	}
	return &watchedGrabber{Grabber: made, watch: w.watch}, nil
}

func (w *watchedDesktop) Copy(shown capture.Display, hideCursor bool) (capture.Grabber, error) {
	w.copied.Store(true)
	return w.desktop.Copy(shown, hideCursor)
}

func (w *watchedGrabber) Next(wait time.Duration) (capture.Update, bool, error) {
	shown, changed, err := w.Grabber.Next(wait)
	if changed && err == nil {
		w.watch.Show(mediatest.Update{At: shown.At, Missed: shown.Missed})
	}
	return shown, changed, err
}

func refreshRate(t *testing.T) int {
	t.Helper()
	const lowestReal = 2
	var screens displaywindows.Screens
	shared, _, err := screens.Shared()
	if err != nil {
		t.Fatal(err)
	}
	mode, err := screens.Current(shared)
	if err != nil {
		t.Fatal(err)
	}
	if mode.Hertz < lowestReal {
		t.Fatal("Windows does not tell how often the monitor refreshes")
	}
	return mode.Hertz
}

func TestLiveFramePacing(t *testing.T) {
	mediatest.RequireLiveScreen(t)
	for _, fps := range []int{60, 120} {
		t.Run(fmt.Sprintf("%d fps", fps), func(t *testing.T) {
			hertz, watch := refreshRate(t), &mediatest.Stopwatch{}
			ceiling, watched := encoding.NewCeiling(), &watchedDesktop{watch: watch}
			source := newSource(capture.Open(watched, ceiling.Area), ceiling)
			config := media.Config{
				MaxSize: fullHD.Size, KeepSize: true, FPS: fps, BitrateKbps: 20000, HideCursor: true,
			}
			if err := source.Start(t.Context(), config, watch.Deliver); err != nil {
				t.Fatal(err)
			}
			time.Sleep(settlingTime)
			from := time.Now()
			time.Sleep(measuredTime)
			to := time.Now()
			time.Sleep(drainingTime)
			mediatest.MustClose(t, source)
			mediatest.AssertNoFailure(t, source)
			if watched.copied.Load() {
				t.Fatal("the screen was copied, so its updates are unknown")
			}
			reportPacing(t, watch.Between(from, to).Pacing(hertz, fps), hertz, fps)
		})
	}
}

func reportPacing(t *testing.T, measured mediatest.Pacing, hertz, fps int) {
	t.Helper()
	t.Logf("the monitor refreshes at %d Hz and the limit is %d fps", hertz, fps)
	t.Logf("in %v the screen changed %d times, which allows %d pictures, and %d arrived",
		measuredTime, measured.Updates, measured.Reachable, measured.Delivered)
	t.Logf("between updates of the screen: %v", measured.UpdateGap)
	t.Logf("between pictures: %v, %d of them passed over an update that was due", measured.Gap, measured.Stalls)
	t.Logf("encoding: %v", measured.Encode)
	t.Logf("from the screen to the network: %v", measured.Age)
	if err := measured.Problem(); err != nil {
		t.Fatalf("%v, play something that changes with every refresh", err)
	}
	if !mediatest.Reaches(hertz, fps) {
		t.Skipf("the monitor is too slow to say anything about %d fps", fps)
	}
}

type watcher func(ctx context.Context, device *graphics.Device, duplication *graphics.Duplication) error

func BenchmarkEncodingBesideTheCapture(b *testing.B) {
	mediatest.RequireLiveScreen(b)
	bench := newHardwareBench(b)
	shown, err := displaywindows.Primary()
	if err != nil {
		b.Fatal(err)
	}
	captures := []struct {
		name  string
		watch watcher
	}{{"no capture", nil}, {"capture holds the device", holdTheDevice}, {"capture yields", yieldTheDevice}}
	for _, codec := range bench.codecs {
		for _, capture := range captures {
			runOnEncoderThread(b, codec.Name()+"/"+capture.name, func(b *testing.B) {
				if capture.watch != nil {
					watchWhile(b, bench.device, shown.Device, capture.watch)
				}
				bench.measure(b, codec, 60)
			})
		}
	}
}

func watchWhile(b *testing.B, device *graphics.Device, display string, watch watcher) {
	b.Helper()
	duplication, err := device.Duplicate(display)
	if err != nil {
		b.Fatal(err)
	}
	ctx, cancel := context.WithCancel(b.Context())
	ended := make(chan error, 1)
	go func() {
		leave, err := win32.EnterApartment()
		if err != nil {
			duplication.Release()
			ended <- err
			return
		}
		defer leave()
		defer hurryThread()()
		ended <- watch(ctx, device, duplication)
	}()
	b.Cleanup(func() {
		cancel()
		if err := <-ended; err != nil {
			b.Errorf("watch the screen: %v", err)
		}
	})
}

func holdTheDevice(ctx context.Context, _ *graphics.Device, duplication *graphics.Duplication) error {
	defer duplication.Release()
	for ctx.Err() == nil {
		frame, err := duplication.Acquire(usualWait)
		if errors.Is(err, graphics.ErrTimeout) {
			continue
		}
		if err != nil {
			return err
		}
		frame.Desktop.Release()
		if err := duplication.ReleaseFrame(); err != nil {
			return err
		}
	}
	return nil
}

func yieldTheDevice(ctx context.Context, device *graphics.Device, duplication *graphics.Duplication) error {
	watching := newDuplicator(device, duplication, fullHD.Size, true)
	defer watching.Close()
	for ctx.Err() == nil {
		if _, _, err := watching.Next(usualWait); err != nil {
			return err
		}
	}
	return nil
}
