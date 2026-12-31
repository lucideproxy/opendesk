//go:build darwin

package darwin

import (
	"slices"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

func measureLatency(b *testing.B, profile media.Profile, fps int) {
	const warmup = 30
	frames := make(chan [2]time.Duration, 1)
	source := NewPatternSource()
	config := media.Config{FPS: fps, BitrateKbps: 8000, Profile: profile}
	err := source.Start(b.Context(), config, func(frame media.Frame) {
		select {
		case frames <- [2]time.Duration{frame.EncodeTime, time.Since(frame.CapturedAt)}:
		case <-b.Context().Done():
		}
	})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		go func() {
			for range frames {
			}
		}()
		if err := source.Close(); err != nil {
			b.Error(err)
		}
		close(frames)
	})
	next := func() [2]time.Duration {
		select {
		case sample := <-frames:
			return sample
		case failure := <-source.Failed():
			b.Fatal(failure)
		case <-time.After(5 * time.Second):
			b.Fatal("no frame in five seconds")
		}
		return [2]time.Duration{}
	}
	for range warmup {
		next()
	}
	encode, total := make([]time.Duration, 0, b.N), make([]time.Duration, 0, b.N)
	b.ResetTimer()
	started := time.Now()
	for range b.N {
		sample := next()
		encode = append(encode, sample[0])
		total = append(total, sample[1])
	}
	elapsed := time.Since(started)
	b.StopTimer()
	b.ReportMetric(float64(b.N)/elapsed.Seconds(), "delivered-fps")
	report(b, "encode", encode)
	report(b, "capture-to-deliver", total)
}

func report(b *testing.B, name string, samples []time.Duration) {
	slices.Sort(samples)
	milliseconds := func(index int) float64 { return float64(samples[index].Microseconds()) / 1000 }
	b.ReportMetric(milliseconds(len(samples)/2), name+"-median-ms")
	b.ReportMetric(milliseconds(len(samples)*95/100), name+"-p95-ms")
}
