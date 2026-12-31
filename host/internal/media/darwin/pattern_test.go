//go:build darwin

package darwin

import (
	"slices"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/darwin/decoder"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/timing"
)

var (
	hd     = media.Config{MaxSize: media.Size{Width: 1280, Height: 720}, FPS: 60, BitrateKbps: 6000}
	retina = media.Size{Width: 3326, Height: 2160}
)

func startPattern(t *testing.T, config media.Config) (media.Source, *mediatest.Recorder) {
	t.Helper()
	started := NewPatternSource()
	recorded := mediatest.Start(t, started, config)
	t.Cleanup(func() { mediatest.MustClose(t, started) })
	return started, recorded
}

func TestEncodedPicturesStayOnSchedule(t *testing.T) {
	_, recorded := startPattern(t, hd)
	recorded.WaitForCount(t, 90)
	decoding := decoder.New()
	defer decoding.Close()
	interval := pipeline.FrameInterval(hd.FPS)
	var firstNumber, previous uint32
	var firstCapture time.Time
	for index, frame := range recorded.Since(0) {
		picture, err := decoding.Decode(frame.Data)
		if err != nil {
			t.Fatal(err)
		}
		number := readFrameNumber(picture)
		if index == 0 {
			firstNumber, firstCapture = number, frame.CapturedAt
		} else if number == previous {
			continue
		}
		previous = number
		scheduled := firstCapture.Add(time.Duration(number-firstNumber) * interval)
		if drift := frame.CapturedAt.Sub(scheduled); drift.Abs() >= interval {
			t.Fatalf("frame number %d is %v away from its place in the schedule", number, drift)
		}
	}
}

func TestOnlyTheFirstFrameIsAKeyframe(t *testing.T) {
	for name, profile := range map[string]media.Profile{"high": media.ProfileHigh, "baseline": media.ProfileBaseline} {
		t.Run(name, func(t *testing.T) {
			config := media.Config{FPS: 60, BitrateKbps: 8000, Profile: profile}
			_, recorded := startPattern(t, config)
			recorded.WaitForCount(t, 90)
			frames := recorded.Since(0)
			parameters := mediatest.AssertKeyframe(t, frames[0])
			if parameters.Size != pipeline.PatternSize || frames[0].Size != pipeline.PatternSize {
				t.Fatalf("stream is %v and frame is %v, want %v", parameters.Size, frames[0].Size, pipeline.PatternSize)
			}
			if total := mediatest.Keyframes(frames); total != 1 {
				t.Fatalf("got %d keyframes without asking", total)
			}
			switch {
			case profile == media.ProfileHigh && parameters.Profile != mediatest.ProfileHigh:
				t.Fatalf("profile is %d, want High", parameters.Profile)
			case profile == media.ProfileBaseline &&
				(parameters.Profile != mediatest.ProfileBaseline || parameters.Constraints&mediatest.ConstrainedBaseline == 0):
				t.Fatalf("profile is %d with constraints %#x, want Constrained Baseline",
					parameters.Profile, parameters.Constraints)
			}
		})
	}
}

func TestRequestedKeyframeArrivesPromptly(t *testing.T) {
	for name, profile := range map[string]media.Profile{"high": media.ProfileHigh, "baseline": media.ProfileBaseline} {
		t.Run(name, func(t *testing.T) {
			config := hd
			config.Profile = profile
			source, recorded := startPattern(t, config)
			recorded.WaitForCount(t, 20)
			before := recorded.Count()
			source.RequestKeyframe()
			recorded.WaitForCount(t, before+30)
			frames := recorded.Since(before)
			if total := mediatest.Keyframes(frames); total != 1 {
				t.Fatalf("got %d keyframes for one request", total)
			}
			for index, frame := range frames {
				if !frame.Keyframe {
					continue
				}
				if index > 3 {
					t.Fatalf("keyframe came %d frames late", index)
				}
				mediatest.AssertKeyframe(t, frame)
			}
		})
	}
}

func TestBitrateChangesOutputSize(t *testing.T) {
	config := hd
	config.BitrateKbps = 300
	source, recorded := startPattern(t, config)
	recorded.WaitForCount(t, 60)
	low := mediatest.AverageBytes(recorded.Since(30))
	source.SetBitrate(20000)
	raised := recorded.Count()
	recorded.WaitForCount(t, raised+90)
	high := mediatest.AverageBytes(recorded.Since(raised + 30))
	t.Logf("average frame: %d bytes at 300 kbps, %d bytes at 20000 kbps", low, high)
	if high < 2*low {
		t.Fatalf("raising the bitrate moved the average frame from %d to %d bytes", low, high)
	}
}

func TestTheSizeChangesWhileStreaming(t *testing.T) {
	source, recorded := startPattern(t, hd)
	recorded.WaitForCount(t, 10)
	source.SetMaxSize(media.Size{Width: 1920, Height: 1080}, true)
	source.SetFrameRate(120)
	raised := recorded.Count()
	recorded.WaitForCount(t, raised+60)
	mediatest.AssertNoFailure(t, source)
	decoding := decoder.New()
	defer decoding.Close()
	var sizes []media.Size
	for _, frame := range recorded.Since(0) {
		picture, err := decoding.Decode(frame.Data)
		if err != nil {
			t.Fatal(err)
		}
		if size := (media.Size{Width: picture.Width, Height: picture.Height}); !slices.Contains(sizes, size) {
			sizes = append(sizes, size)
		}
	}
	if want := []media.Size{hd.MaxSize, pipeline.PatternSize}; !slices.Equal(sizes, want) {
		t.Fatalf("the picture was %v, want %v", sizes, want)
	}
}

func TestTheEncoderAcceptsEverySizeAtEveryFrameRate(t *testing.T) {
	for _, profile := range []media.Profile{media.ProfileHigh, media.ProfileBaseline} {
		for _, native := range []media.Size{{Width: 8000, Height: 8000}, {Width: 9000, Height: 3000}, {Width: 3840, Height: 2160}, retina, pipeline.PatternSize} {
			size := pipeline.Fit(native, media.Size{}, pipeline.LargestArea)
			encoder, err := newEncoder(pipeline.EncoderSettings{Size: size, FPS: 30, Kbps: 20000, Profile: profile})
			if err != nil {
				t.Fatal(err)
			}
			pool, err := newSurfacePool(size)
			if err != nil {
				t.Fatal(err)
			}
			for _, fps := range []int{120, 240} {
				if err := encoder.SetRate(20000, fps); err != nil {
					t.Fatal(err)
				}
				shown, err := pool.Take()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := encoder.Encode(shown, true); err != nil {
					t.Errorf("%v at %d fps with profile %d: %v", size, fps, profile, err)
				}
				shown.Release()
			}
			encoder.Close()
			pool.Release()
		}
	}
}

func TestDecodedPicturesCarryTheirTimingCode(t *testing.T) {
	for name, profile := range map[string]media.Profile{"high": media.ProfileHigh, "baseline": media.ProfileBaseline} {
		t.Run(name, func(t *testing.T) {
			config := media.Config{FPS: 60, BitrateKbps: 8000, Profile: profile}
			source, recorded := startPattern(t, config)
			recorded.WaitForCount(t, 30)
			source.RequestKeyframe()
			recorded.WaitForCount(t, 60)
			decoding := decoder.New()
			defer decoding.Close()
			previous := -1
			var shown [timing.Cells]bool
			for index, frame := range recorded.Since(0) {
				picture, err := decoding.Decode(frame.Data)
				if err != nil {
					t.Fatalf("frame %d: %v", index, err)
				}
				if picture.Width != pipeline.PatternSize.Width || picture.Height != pipeline.PatternSize.Height {
					t.Fatalf("decoded %dx%d", picture.Width, picture.Height)
				}
				cells, number := readCells(picture), readFrameNumber(picture)
				repeated := int(number) == previous && frame.Keyframe
				if int(number) <= previous && !repeated {
					t.Fatalf("frame number %d followed %d", number, previous)
				}
				if !repeated {
					shown = timing.Encode(number, frame.CapturedAt)
				}
				if cells != shown {
					t.Fatalf("frame %d shows different timing cells", index)
				}
				previous = int(number)
			}
		})
	}
}

func readCells(picture decoder.Picture) [timing.Cells]bool {
	const middleGrey = 126
	cell := timing.CellSize(picture.Width)
	var bits [timing.Cells]bool
	for index := range bits {
		bits[index] = picture.Luma[cell/2*picture.Width+index*cell+cell/2] > middleGrey
	}
	return bits
}

func readFrameNumber(picture decoder.Picture) uint32 {
	var number uint32
	for index, bit := range readCells(picture) {
		if bit && index < 32 {
			number |= 1 << index
		}
	}
	return number
}

func TestSlowConsumerSkipsPictures(t *testing.T) {
	const pause = 100 * time.Millisecond
	received := make(chan media.Frame, 100)
	source := NewPatternSource()
	err := source.Start(t.Context(), hd, func(frame media.Frame) {
		received <- frame
		time.Sleep(pause)
	})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	mediatest.MustClose(t, source)
	close(received)
	decoding := decoder.New()
	defer decoding.Close()
	var last uint32
	total := 0
	for frame := range received {
		picture, err := decoding.Decode(frame.Data)
		if err != nil {
			t.Fatal(err)
		}
		last = readFrameNumber(picture)
		total++
	}
	if total > 11 {
		t.Fatalf("%d frames reached a consumer that takes 10 per second", total)
	}
	if last < 40 {
		t.Fatalf("the consumer is %d pictures in after a second, so old pictures queued up", last)
	}
}

func BenchmarkEncodeLatency(b *testing.B) {
	for name, profile := range map[string]media.Profile{"high": media.ProfileHigh, "baseline": media.ProfileBaseline} {
		b.Run(name, func(b *testing.B) { measureLatency(b, profile, 60) })
	}
}

func BenchmarkHighRefreshLatency(b *testing.B) {
	measureLatency(b, media.ProfileHigh, 120)
}

func TestPatternIsSilentAfterCloseAndCancellation(t *testing.T) {
	mediatest.CheckSilenceAfterTheEnd(t, NewPatternSource, hd)
}

func TestSourceCanBeClosedAndStartedRepeatedly(t *testing.T) {
	mediatest.CheckRepeatedStarts(t, NewPatternSource(), hd, 10)
}
