//go:build darwin

package darwin

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/audio/darwin/samples"
)

func received(t *testing.T, format samples.Format, values []float32) ([]audio.Block, error) {
	t.Helper()
	sample, err := samples.New(format, values)
	if err != nil {
		t.Fatal(err)
	}
	defer sample.Release()
	var blocks []audio.Block
	receiving := newReceiver(func(block audio.Block) { blocks = append(blocks, block) })
	receiving.accept(sample.Reference())
	select {
	case err := <-receiving.stopped:
		return blocks, err
	default:
		return blocks, nil
	}
}

func TestEveryLayoutBecomesInterleavedStereo(t *testing.T) {
	want := []float32{0.1, -0.1, 0.2, -0.2, 0.3, -0.3}
	for name, sample := range map[string]struct {
		format samples.Format
		values []float32
		want   []float32
	}{
		"planar stereo": {
			samples.Format{Channels: 2, SampleRate: audio.SampleRate, IsPlanar: true},
			[]float32{0.1, 0.2, 0.3, -0.1, -0.2, -0.3}, want,
		},
		"interleaved stereo": {samples.Format{Channels: 2, SampleRate: audio.SampleRate}, want, want},
		"mono": {
			samples.Format{Channels: 1, SampleRate: audio.SampleRate},
			[]float32{0.1, 0.2}, []float32{0.1, 0.1, 0.2, 0.2},
		},
	} {
		blocks, err := received(t, sample.format, sample.values)
		if err != nil || len(blocks) != 1 {
			t.Errorf("%s: %d blocks, %v", name, len(blocks), err)
			continue
		}
		if !slices.Equal(blocks[0].Samples, sample.want) {
			t.Errorf("%s: got %v, want %v", name, blocks[0].Samples, sample.want)
		}
		if age := time.Since(blocks[0].EndedAt); age < 0 || age > time.Minute {
			t.Errorf("%s: it ended %v ago", name, age)
		}
	}
}

func TestUnknownFormatsAreRefusedInsteadOfPlayedAsNoise(t *testing.T) {
	for name, format := range map[string]samples.Format{
		"integers":     {Channels: 2, SampleRate: audio.SampleRate, IsInteger: true},
		"another rate": {Channels: 2, SampleRate: 44_100},
	} {
		blocks, err := received(t, format, make([]float32, 8))
		if len(blocks) != 0 || !errors.Is(err, errUnreadable) {
			t.Errorf("%s: %d blocks, %v", name, len(blocks), err)
		}
	}
}

func TestOnlyTheSoundOfTheComputerIsCaptured(t *testing.T) {
	want := settings{
		capturesSound: true, leavesOutThisApp: true, sampleRate: audio.SampleRate, channels: audio.Channels,
		width: 2, height: 2,
	}
	if got := settingsUsed(); got != want {
		t.Fatalf("ScreenCaptureKit was given %+v, want %+v", got, want)
	}
}

func TestCancellationDoesNotWaitForMacOSToAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		startedAt := time.Now()
		ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
		defer cancel()
		waiting := newReceiver(nil)
		if err := waiting.wait(ctx); err != nil || time.Since(startedAt) != time.Millisecond {
			t.Fatalf("%v after %v", err, time.Since(startedAt))
		}
	})
	startedAt := time.Now()
	abandoned := newReceiver(nil)
	abandoned.abandonBeforeTheStart()
	if waited := time.Since(startedAt); waited > time.Second || len(abandoned.started)+len(abandoned.stopped) != 0 {
		t.Fatalf("abandoned after %v", waited)
	}
}

func TestOnlyTheStartIsTimed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		if err := newReceiver(nil).wait(t.Context()); !errors.Is(err, errNoAnswer) {
			t.Fatalf("without an answer: %v", err)
		}
		listening := newReceiver(nil)
		listening.started <- struct{}{}
		time.AfterFunc(time.Hour, func() { listening.stop(errUnreadable) })
		if err := listening.wait(t.Context()); !errors.Is(err, errUnreadable) {
			t.Fatalf("after an hour: %v", err)
		}
	})
}

func TestStoppingOnTheMacOutranksCancellation(t *testing.T) {
	for reported, want := range map[error]error{audio.ErrStopped: audio.ErrStopped, errUnreadable: nil} {
		for range 50 {
			ctx, cancel := context.WithCancel(t.Context())
			receiving := newReceiver(nil)
			receiving.stop(reported)
			cancel()
			if err := receiving.reason(ctx, receiving.wait(ctx)); !errors.Is(err, want) {
				t.Fatalf("%v became %v", reported, err)
			}
		}
	}
}
