//go:build darwin

package darwin

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
)

type lateStops chan error

func (l lateStops) config() media.Config {
	config := hd
	config.OnLateStop = func(err error) { l <- err }
	return config
}

func (l lateStops) expect(t *testing.T, want int) {
	t.Helper()
	if len(l) != want {
		t.Fatalf("reported %d late stops, want %d", len(l), want)
	}
	for range want {
		if err := <-l; !errors.Is(err, media.ErrStoppedByUser) {
			t.Fatalf("reported %v", err)
		}
	}
}

func beginStart(ctx context.Context, source media.Source, config media.Config) <-chan error {
	started := make(chan error, 1)
	go func() { started <- source.Start(ctx, config, func(media.Frame) {}) }()
	return started
}

func hangTheFirstStart(t *testing.T, ctx context.Context, mac *fakeMac, source media.Source, config media.Config) {
	mac.hangs = "start"
	started := beginStart(ctx, source, config)
	t.Cleanup(func() {
		if err := <-started; !errors.Is(err, context.Canceled) {
			t.Errorf("Start returned %v", err)
		}
	})
}

func hangARestart(t *testing.T, ctx context.Context, mac *fakeMac, source media.Source, config media.Config) {
	t.Helper()
	if err := source.Start(ctx, config, func(media.Frame) {}); err != nil {
		t.Fatal(err)
	}
	mac.change(func() { mac.hangs = "start" })
	mac.endCapture(errTemporary)
}

func abandonAtOnce(t *testing.T, mac *fakeMac, source media.Source, interrupt func()) {
	t.Helper()
	attempts, began := mac.count("wake"), time.Now()
	interrupt()
	mediatest.MustClose(t, source)
	if waited := time.Since(began); waited != 0 {
		t.Fatalf("stopping took %v", waited)
	}
	if mac.count("wake") != attempts || mac.count("release") != 1 {
		t.Fatalf("started again or kept the display awake for a viewer that left: %q", mac.history())
	}
}

func TestAStartAbandonedByTheViewerStillReportsTheUsersStop(t *testing.T) {
	wrapped := fmt.Errorf("the stream ended: %w", errStoppedByUser)
	moments := map[string]func(*testing.T, context.Context, *fakeMac, media.Source, media.Config){
		"first start": hangTheFirstStart, "restart": hangARestart,
	}
	interruptions := map[string]func(*testing.T, media.Source, func()){
		"closed":   func(t *testing.T, source media.Source, _ func()) { mediatest.MustClose(t, source) },
		"canceled": func(_ *testing.T, _ media.Source, cancel func()) { cancel() },
	}
	outcomes := map[string]struct {
		prepare func(*fakeMac)
		reports int
	}{
		"refused":            {func(mac *fakeMac) { mac.startFails = func() error { return wrapped } }, 1},
		"started and ended":  {func(mac *fakeMac) { mac.lastWords = wrapped }, 1},
		"failed":             {func(mac *fakeMac) { mac.startFails = func() error { return errTemporary } }, 0},
		"started and failed": {func(mac *fakeMac) { mac.lastWords = errTemporary }, 0},
		"started":            {func(*fakeMac) {}, 0},
	}
	for moment, hang := range moments {
		for interruption, interrupt := range interruptions {
			for outcome, late := range outcomes {
				t.Run(moment+"/"+interruption+"/"+outcome, func(t *testing.T) {
					synctest.Test(t, func(t *testing.T) {
						mac, stops := newFakeMac(), make(lateStops, 4)
						ctx, cancel := context.WithCancel(t.Context())
						defer cancel()
						source := mac.source()
						hang(t, ctx, mac, source, stops.config())
						time.Sleep(time.Second)
						abandonAtOnce(t, mac, source, func() { interrupt(t, source, cancel) })
						stops.expect(t, 0)
						mac.change(func() { late.prepare(mac) })
						close(mac.unhang)
						synctest.Wait()
						stops.expect(t, late.reports)
						mediatest.AssertNoFailure(t, source)
						if mac.count("start") != mac.count("stop") {
							t.Fatalf("a capture was left running: %q", mac.history())
						}
					})
				})
			}
		}
	}
}

func TestARefusalRacingWithTheCancellationIsReportedOnce(t *testing.T) {
	for range 200 {
		synctest.Test(t, func(t *testing.T) {
			mac, stops := newFakeMac(), make(lateStops, 4)
			mac.hangs = "start"
			mac.startFails = func() error { return errStoppedByUser }
			ctx, cancel := context.WithCancel(t.Context())
			started := beginStart(ctx, mac.source(), stops.config())
			synctest.Wait()
			go cancel()
			go close(mac.unhang)
			err := <-started
			synctest.Wait()
			if errors.Is(err, media.ErrStoppedByUser) {
				stops.expect(t, 0)
				return
			}
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("Start returned %v", err)
			}
			stops.expect(t, 1)
		})
	}
}

func TestASettingsChangeAbandonedByTheViewerStillReportsTheUsersStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac, stops := newFakeMac(), make(lateStops, 4)
		source := mac.source()
		if err := source.Start(t.Context(), stops.config(), func(media.Frame) {}); err != nil {
			t.Fatal(err)
		}
		mac.change(func() { mac.hangs = "reconfigure" })
		source.SetFrameRate(10)
		synctest.Wait()
		mediatest.MustClose(t, source)
		stops.expect(t, 0)
		mac.change(func() { mac.refusal = fmt.Errorf("change the settings: %w", errStoppedByUser) })
		close(mac.unhang)
		synctest.Wait()
		stops.expect(t, 1)
		mediatest.AssertNoFailure(t, source)
	})
}
