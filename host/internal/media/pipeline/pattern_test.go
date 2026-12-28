package pipeline

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
)

func TestPatternPaintsExactlyTheConfiguredFrameRate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		source, _ := newPattern(workingEncoder)
		recorded := mediatest.Start(t, source, hd)
		defer mediatest.MustClose(t, source)
		time.Sleep(time.Second - FrameInterval(60)/2)
		assertSpacing(t, recorded.Since(0), 60, FrameInterval(60))
		source.SetFrameRate(30)
		time.Sleep(time.Second)
		assertSpacing(t, recorded.Since(60), 30, FrameInterval(30))
	})
}

func assertSpacing(t *testing.T, frames []media.Frame, count int, interval time.Duration) {
	t.Helper()
	if len(frames) != count {
		t.Fatalf("got %d frames in a second, want %d", len(frames), count)
	}
	for index := 1; index < count; index++ {
		if gap := frames[index].CapturedAt.Sub(frames[index-1].CapturedAt); gap != interval {
			t.Fatalf("frame %d came after %v, want %v", index, gap, interval)
		}
	}
}

func TestPatternFollowsTheChosenSize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		source, taken := newPattern(workingEncoder)
		recorded := mediatest.Start(t, source, hd)
		time.Sleep(time.Second)
		source.SetMaxSize(PatternSize, true)
		time.Sleep(time.Second)
		mediatest.MustClose(t, source)
		frames := recorded.Since(0)
		resized := slices.IndexFunc(frames, func(frame media.Frame) bool { return frame.Size == PatternSize })
		if frames[0].Size != hd.MaxSize || resized < 0 || !frames[resized].Keyframe {
			t.Fatalf("began at %v and reached the full size at frame %d", frames[0].Size, resized)
		}
		assertReleasedOnce(t, *taken)
	})
}
