package linux

import (
	"bufio"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
)

func TestEncoderRateChanges(t *testing.T) {
	var e encoder
	e.running.Kbps, e.running.FPS = 10000, 60
	for _, step := range []struct {
		kbps, fps, age int
		restart        bool
	}{
		{10500, 60, 2, false}, {11000, 60, 5, false}, {9500, 60, 10, false},
		{8500, 60, 1, false}, {8500, 60, 4, true}, {7500, 60, 0, true},
		{14000, 60, 3, false}, {14000, 60, 6, true}, {10000, 30, 0, true},
	} {
		e.started = time.Now().Add(-time.Duration(step.age) * time.Second)
		if err := e.SetRate(step.kbps, step.fps); err != nil {
			t.Fatal(err)
		}
		if e.needsRestart() != step.restart {
			t.Errorf("unexpected restart decision for %+v", step)
		}
	}
}

func TestFrameBoundaries(t *testing.T) {
	lines := bufio.NewScanner(strings.NewReader("#tb 0: 1/30\n0, 0, 0, 1,  3145, 0x1234, S=1\n0, 1, 1, 1, 93, 0x2345\n"))
	for _, want := range []int{3145, 93} {
		if got, err := packetSize(lines); err != nil || got != want {
			t.Fatalf("packet length %d, want %d: %v", got, want, err)
		}
	}
	for _, bad := range []string{"", "#header\n", "0,1", "0,0,0,1,0,0", "0,0,0,1,-1,0", "0,0,0,1,999999999,0", "1,0,0,1,10,0"} {
		if _, err := packetSize(bufio.NewScanner(strings.NewReader(bad))); err == nil {
			t.Fatalf("accepted malformed packet %q", bad)
		}
	}
}

func TestMissingFFmpegFailsAtStart(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	source := NewPatternSource()
	err := source.Start(t.Context(), patternConfig(), func(media.Frame) { t.Error("unexpected frame") })
	if !errors.Is(err, media.ErrUnavailable) {
		t.Fatalf("missing encoder returned %v", err)
	}
	mediatest.MustClose(t, source)
	mediatest.AssertNoFailure(t, source)
}

func patternConfig() media.Config {
	return media.Config{MaxSize: media.Size{Width: 640, Height: 360}, FPS: 30, BitrateKbps: 1500}
}

func requireFFmpeg(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("needs FFmpeg with libx264")
	}
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
}

func TestPatternProfilesAndControls(t *testing.T) {
	requireFFmpeg(t)
	for name, profile := range map[string]media.Profile{"high": media.ProfileHigh, "baseline": media.ProfileBaseline} {
		t.Run(name, func(t *testing.T) {
			cfg := patternConfig()
			cfg.Profile = profile
			source := NewPatternSource()
			recorded := mediatest.Start(t, source, cfg)
			defer mediatest.MustClose(t, source)
			recorded.WaitForCount(t, 5)
			initial := recorded.Since(0)
			params := mediatest.AssertKeyframe(t, initial[0])
			if params.Size != cfg.MaxSize || mediatest.Keyframes(initial) != 1 || initial[0].EncodeTime <= 0 {
				t.Fatalf("wrong size, frame type or encode time: %+v", params)
			}
			if profile == media.ProfileHigh && params.Profile != mediatest.ProfileHigh ||
				profile == media.ProfileBaseline && (params.Profile != mediatest.ProfileBaseline || params.Constraints&mediatest.ConstrainedBaseline == 0) {
				t.Fatalf("wrong profile: %+v", params)
			}
			source.RequestKeyframe()
			recorded.WaitForCount(t, len(initial)+5)
			if mediatest.Keyframes(recorded.Since(len(initial))) == 0 {
				t.Fatal("the requested keyframe did not arrive")
			}
			target := media.Size{Width: 320, Height: 180}
			before := recorded.Count()
			source.SetMaxSize(target, true)
			source.SetFrameRate(20)
			source.SetBitrate(700)
			recorded.WaitForCount(t, before+6)
			for _, frame := range recorded.Since(before) {
				if frame.Size == target {
					if mediatest.AssertKeyframe(t, frame).Size != target {
						t.Fatal("the sequence did not resize")
					}
					mediatest.AssertNoFailure(t, source)
					return
				}
			}
			t.Fatal("the pattern did not resize")
		})
	}
}

func TestPatternLifecycle(t *testing.T) {
	requireFFmpeg(t)
	mediatest.CheckSilenceAfterTheEnd(t, NewPatternSource, patternConfig())
	mediatest.CheckRepeatedStarts(t, NewPatternSource(), patternConfig(), 2)
}
