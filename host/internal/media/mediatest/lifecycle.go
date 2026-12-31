package mediatest

import (
	"context"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

const quietPeriod = 40 * time.Millisecond

func RequireLiveScreen(t testing.TB) {
	t.Helper()
	if os.Getenv("OPENDESK_LIVE_SCREEN") != "1" {
		t.Skip("set OPENDESK_LIVE_SCREEN=1 on a disposable desktop to test live screen capture")
	}
}

func CheckSilenceAfterTheEnd(t *testing.T, open func() media.Source, config media.Config) {
	for name, viaContext := range map[string]bool{"close": false, "cancel": true} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			recorded, source := &Recorder{}, open()
			if err := source.Start(ctx, config, recorded.Deliver); err != nil {
				t.Fatal(err)
			}
			recorded.WaitForCount(t, 5)
			if viaContext {
				cancel()
			}
			MustClose(t, source)
			AssertNoFailure(t, source)
		})
	}
}

func CheckRepeatedStarts(t *testing.T, source media.Source, config media.Config, times int) {
	t.Helper()
	MustClose(t, source)
	for range times {
		checkOneStart(t, source, config)
	}
}

func checkOneStart(t *testing.T, source media.Source, config media.Config) {
	t.Helper()
	var closed atomic.Bool
	var late atomic.Int32
	recorded := &Recorder{}
	err := source.Start(t.Context(), config, func(frame media.Frame) {
		if closed.Load() {
			late.Add(1)
		}
		recorded.Deliver(frame)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := source.Start(t.Context(), config, recorded.Deliver); err == nil {
		t.Fatal("a running source was started again")
	}
	recorded.WaitForCount(t, 3)
	for range 2 {
		MustClose(t, source)
		closed.Store(true)
	}
	source.RequestKeyframe()
	source.SetBitrate(100)
	source.SetFrameRate(10)
	time.Sleep(quietPeriod)
	if late.Load() != 0 {
		t.Fatal("a frame arrived after Close")
	}
}
