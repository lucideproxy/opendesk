//go:build darwin

package darwin

import (
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/darwin/decoder"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
)

func TestStillTextBecomesSharp(t *testing.T) {
	for name, profile := range map[string]media.Profile{"high": media.ProfileHigh, "baseline": media.ProfileBaseline} {
		t.Run(name, func(t *testing.T) {
			mac := newFakeMac()
			mac.display = media.Size{Width: 1920, Height: 1080}
			started := mac.sourceWith(newEncoder)
			recorded := mediatest.Start(t, started, media.Config{FPS: 60, BitrateKbps: 6000, Profile: profile})
			want, draw := mediatest.TextPicture(mac.display)
			mac.showPainted(t, draw)
			time.Sleep(4 * time.Second)
			settled := recorded.Count()
			time.Sleep(time.Second)
			mediatest.MustClose(t, started)
			if recorded.Count() != settled {
				t.Fatal("refining did not stop")
			}
			decoding := decoder.New()
			defer decoding.Close()
			var first, last float64
			for index, frame := range recorded.Since(0) {
				picture, err := decoding.Decode(frame.Data)
				if err != nil {
					t.Fatal(err)
				}
				last = mediatest.SignalToNoise(want, picture.Luma)
				if index == 0 {
					first = last
				}
			}
			t.Logf("%.1f dB at first, %.1f dB after %d frames", first, last, settled)
			if last < first+6 || last < 36 {
				t.Fatalf("text went from %.1f dB to only %.1f dB", first, last)
			}
		})
	}
}
