package tone

import (
	"context"
	"math"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/audio"
)

const (
	LeftHz  = 440
	RightHz = 660

	loudness = 0.2
	interval = 10 * time.Millisecond
)

type Source struct{}

var _ audio.Source = Source{}

func (Source) Capture(ctx context.Context, deliver func(audio.Block)) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	startedAt, played := time.Now(), 0
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		now := time.Now()
		due := audio.MomentsIn(now.Sub(startedAt))
		deliver(audio.Block{Samples: Samples(played, due-played), EndedAt: now})
		played = due
	}
}

func Samples(from, count int) []float32 {
	samples := make([]float32, 0, count*audio.Channels)
	for moment := from; moment < from+count; moment++ {
		samples = append(samples, wave(LeftHz, moment), wave(RightHz, moment))
	}
	return samples
}

func wave(hertz, moment int) float32 {
	phase := float64(moment*hertz%audio.SampleRate) / audio.SampleRate
	return float32(loudness * math.Sin(2*math.Pi*phase))
}
