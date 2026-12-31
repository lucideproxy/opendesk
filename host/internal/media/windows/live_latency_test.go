//go:build windows && screencapture

package windows

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	displaywindows "github.com/lucideproxy/opendesk/host/internal/display/windows"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	usualWait      = 100 * time.Millisecond
	settlingTime   = 2 * time.Second
	measuredTime   = 10 * time.Second
	leastLiveRate  = 20
	shareOfUpdates = 95
)

func TestLiveFramePacing(t *testing.T) {
	for _, fps := range []int{60, 120} {
		t.Run(fmt.Sprintf("%d fps", fps), func(t *testing.T) {
			source, watch := NewScreenSource(), &mediatest.Stopwatch{}
			config := media.Config{
				MaxSize: fullHD.Size, KeepSize: true, FPS: fps, BitrateKbps: 20000, HideCursor: true,
			}
			if err := source.Start(t.Context(), config, watch.Deliver); err != nil {
				t.Fatal(err)
			}
			time.Sleep(settlingTime)
			watch.Take()
			time.Sleep(measuredTime)
			deliveries := watch.Take()
			mediatest.MustClose(t, source)
			mediatest.AssertNoFailure(t, source)
			if least := leastLiveRate * int(measuredTime/time.Second); len(deliveries) < least {
				t.Fatalf("got %d pictures in %v, play something that moves all the time", len(deliveries), measuredTime)
			}
			measured := mediatest.PacingOf(deliveries)
			t.Logf("%.1f pictures a second of %v, %d skipped",
				float64(len(deliveries))/measuredTime.Seconds(), deliveries[0].Size, measured.Skipped)
			t.Logf("encoding: %v", measured.Encode)
			t.Logf("from the screen to the network: %v", measured.Age)
			t.Logf("between pictures: %v", measured.Gap)
			if wanted := len(deliveries) + measured.Skipped; len(deliveries)*100 < wanted*shareOfUpdates {
				t.Errorf("%d of %d updates were skipped", measured.Skipped, wanted)
			}
		})
	}
}

type watcher func(ctx context.Context, device *graphics.Device, duplication *graphics.Duplication) error

func BenchmarkEncodingBesideTheCapture(b *testing.B) {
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
			b.Run(codec.Name()+"/"+capture.name, func(b *testing.B) {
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
