//go:build windows && screencapture

package windows

import (
	"slices"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
)

func TestLiveScreenCapture(t *testing.T) {
	for name, profile := range profiles {
		t.Run(name, func(t *testing.T) {
			config := hd
			config.Profile = profile
			source := NewScreenSource()
			recorded := mediatest.Start(t, source, config)
			recorded.WaitForCount(t, 1)
			source.RequestKeyframe()
			recorded.WaitForCount(t, 2)
			time.Sleep(3 * time.Second)
			mediatest.MustClose(t, source)
			mediatest.AssertNoFailure(t, source)
			frames := recorded.Since(0)
			parameters := mediatest.AssertKeyframe(t, frames[0])
			if parameters.Size != frames[0].Size {
				t.Fatalf("stream is %v and frame is %v", parameters.Size, frames[0].Size)
			}
			if total := mediatest.Keyframes(frames); total < 2 {
				t.Fatalf("the requested keyframe is missing, got %d", total)
			}
			reportTimes(t, frames)
		})
	}
}

func reportTimes(t *testing.T, frames []media.Frame) {
	t.Helper()
	times := make([]time.Duration, 0, len(frames))
	for _, frame := range frames {
		times = append(times, frame.EncodeTime)
	}
	slices.Sort(times)
	t.Logf("%d frames of %v, encoded in %v at the median and %v at worst",
		len(frames), frames[0].Size, times[len(times)/2], times[len(times)-1])
}
