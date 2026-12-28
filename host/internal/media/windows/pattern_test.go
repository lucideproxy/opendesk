//go:build windows

package windows

import (
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

var (
	hd       = media.Config{MaxSize: media.Size{Width: 1280, Height: 720}, FPS: 60, BitrateKbps: 6000}
	profiles = map[string]media.Profile{"high": media.ProfileHigh, "baseline": media.ProfileBaseline}
)

func startPattern(t *testing.T, config media.Config) (media.Source, *mediatest.Recorder) {
	t.Helper()
	requireEncoder(t, config)
	started := NewPatternSource()
	recorded := mediatest.Start(t, started, config)
	t.Cleanup(func() { mediatest.MustClose(t, started) })
	return started, recorded
}

func TestOnlyTheFirstFrameIsAKeyframe(t *testing.T) {
	for name, profile := range profiles {
		t.Run(name, func(t *testing.T) {
			config := hd
			config.Profile = profile
			source, recorded := startPattern(t, config)
			recorded.WaitForCount(t, 60)
			frames := recorded.Since(0)
			parameters := mediatest.AssertKeyframe(t, frames[0])
			if parameters.Size != hd.MaxSize || frames[0].Size != hd.MaxSize {
				t.Fatalf("stream is %v and frame is %v, want %v", parameters.Size, frames[0].Size, hd.MaxSize)
			}
			if total := mediatest.Keyframes(frames); total != 1 {
				t.Fatalf("got %d keyframes without asking", total)
			}
			if ordering := parameters.Reordering; ordering == nil || ordering.Reordered != 0 {
				t.Fatalf("browsers would hold pictures back: %+v", ordering)
			}
			if want := (mediatest.ColorLabel{Primaries: 1, Transfer: 13, Matrix: 1}); parameters.Color != want {
				t.Fatalf("colors are labelled %+v, want %+v", parameters.Color, want)
			}
			if profile == media.ProfileBaseline && (parameters.Profile != mediatest.ProfileBaseline ||
				parameters.Constraints&mediatest.ConstrainedBaseline == 0) {
				t.Fatalf("profile is %d with constraints %#x, want Constrained Baseline",
					parameters.Profile, parameters.Constraints)
			}
			mediatest.AssertNoFailure(t, source)
		})
	}
}

func TestRequestedKeyframeArrivesPromptly(t *testing.T) {
	source, recorded := startPattern(t, hd)
	recorded.WaitForCount(t, 20)
	before := recorded.Count()
	source.RequestKeyframe()
	recorded.WaitForCount(t, before+30)
	frames := recorded.Since(before)
	if total := mediatest.Keyframes(frames); total != 1 {
		t.Fatalf("got %d keyframes for one request", total)
	}
	for index, frame := range frames[:4] {
		if frame.Keyframe {
			mediatest.AssertKeyframe(t, frame)
			t.Logf("the keyframe came after %d frames", index)
			return
		}
	}
	t.Fatal("the keyframe came more than 3 frames late")
}

func TestBitrateChangesOutputSize(t *testing.T) {
	if runsUnderWine() {
		t.Skip("Wine ignores the bitrate")
	}
	config := hd
	config.BitrateKbps = 300
	source, recorded := startPattern(t, config)
	recorded.WaitForCount(t, 60)
	low := mediatest.AverageBytes(recorded.Since(30))
	source.SetBitrate(20000)
	raised := recorded.Count()
	recorded.WaitForCount(t, raised+90)
	if high := mediatest.AverageBytes(recorded.Since(raised + 30)); high < 2*low {
		t.Fatalf("raising the bitrate moved the average frame from %d to %d bytes", low, high)
	}
}

func TestTheSizeChangesWhileStreaming(t *testing.T) {
	source, recorded := startPattern(t, hd)
	recorded.WaitForCount(t, 10)
	source.SetMaxSize(pipeline.PatternSize, true)
	source.SetFrameRate(30)
	raised := recorded.Count()
	recorded.WaitForCount(t, raised+30)
	mediatest.AssertNoFailure(t, source)
	last := hd.MaxSize
	for _, frame := range recorded.Since(raised) {
		if frame.Size != last {
			if parameters := mediatest.AssertKeyframe(t, frame); parameters.Size != frame.Size {
				t.Fatalf("stream is %v and frame is %v", parameters.Size, frame.Size)
			}
		}
		last = frame.Size
	}
	if last != pipeline.PatternSize {
		t.Fatalf("the picture ended at %v, want %v", last, pipeline.PatternSize)
	}
}

func TestPatternIsSilentAfterCloseAndCancellation(t *testing.T) {
	requireEncoder(t, hd)
	mediatest.CheckSilenceAfterTheEnd(t, NewPatternSource, hd)
}

func TestSourceCanBeClosedAndStartedRepeatedly(t *testing.T) {
	requireEncoder(t, hd)
	mediatest.CheckRepeatedStarts(t, NewPatternSource(), hd, 3)
}

func TestFramesKeepTheirPace(t *testing.T) {
	_, recorded := startPattern(t, hd)
	recorded.WaitForCount(t, 30)
	first := recorded.Count()
	time.Sleep(2 * time.Second)
	if got := recorded.Count() - first; got < 100 || got > 125 {
		t.Fatalf("%d frames in two seconds, want about 120", got)
	}
}
