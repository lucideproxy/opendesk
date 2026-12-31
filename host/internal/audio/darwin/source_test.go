//go:build darwin

package darwin

import (
	"errors"
	"slices"
	"testing"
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
	receiving := &receiver{
		deliver: func(block audio.Block) { blocks = append(blocks, block) }, stopped: make(chan error, 1),
	}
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
