//go:build darwin

package darwin

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/darwin/decoder"
	"github.com/lucideproxy/opendesk/host/internal/timing"
)

var hd = media.Config{MaxSize: media.Size{Width: 1280, Height: 720}, FPS: 60, BitrateKbps: 6000}

func TestPatternPaintsExactlyTheConfiguredFrameRate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		recorded := &recorder{}
		source := newSource(openPattern, workingEncoder)
		if err := source.Start(t.Context(), hd, recorded.deliver); err != nil {
			t.Fatal(err)
		}
		defer mustClose(t, source)
		time.Sleep(time.Second - frameInterval(60)/2)
		assertSpacing(t, recorded.since(0), 60, frameInterval(60))
		source.SetFrameRate(30)
		time.Sleep(time.Second)
		assertSpacing(t, recorded.since(60), 30, frameInterval(30))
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

func TestEncodedPicturesStayOnSchedule(t *testing.T) {
	_, recorded := startPattern(t, hd)
	recorded.waitForCount(t, 90)
	decoding := decoder.New()
	defer decoding.Close()
	interval := frameInterval(hd.FPS)
	var firstNumber, previous uint32
	var firstCapture time.Time
	for index, frame := range recorded.since(0) {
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
			recorded.waitForCount(t, 90)
			frames := recorded.since(0)
			parameters := assertKeyframe(t, frames[0])
			if parameters.size != patternSize || frames[0].Size != patternSize {
				t.Fatalf("stream is %v and frame is %v, want %v", parameters.size, frames[0].Size, patternSize)
			}
			if total := keyframes(frames); total != 1 {
				t.Fatalf("got %d keyframes without asking", total)
			}
			const constrained = 0x40
			switch {
			case profile == media.ProfileHigh && parameters.profile != profileHigh:
				t.Fatalf("profile is %d, want High", parameters.profile)
			case profile == media.ProfileBaseline &&
				(parameters.profile != profileBaseline || parameters.constraints&constrained == 0):
				t.Fatalf("profile is %d with constraints %#x, want Constrained Baseline",
					parameters.profile, parameters.constraints)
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
			recorded.waitForCount(t, 20)
			before := recorded.count()
			source.RequestKeyframe()
			recorded.waitForCount(t, before+30)
			frames := recorded.since(before)
			if total := keyframes(frames); total != 1 {
				t.Fatalf("got %d keyframes for one request", total)
			}
			for index, frame := range frames {
				if !frame.Keyframe {
					continue
				}
				if index > 3 {
					t.Fatalf("keyframe came %d frames late", index)
				}
				assertKeyframe(t, frame)
			}
		})
	}
}

func TestBitrateChangesOutputSize(t *testing.T) {
	config := hd
	config.BitrateKbps = 300
	source, recorded := startPattern(t, config)
	recorded.waitForCount(t, 60)
	low := averageBytes(recorded.since(30))
	source.SetBitrate(20000)
	raised := recorded.count()
	recorded.waitForCount(t, raised+90)
	high := averageBytes(recorded.since(raised + 30))
	t.Logf("average frame: %d bytes at 300 kbps, %d bytes at 20000 kbps", low, high)
	if high < 2*low {
		t.Fatalf("raising the bitrate moved the average frame from %d to %d bytes", low, high)
	}
}

func TestTheSizeChangesWhileStreaming(t *testing.T) {
	source, recorded := startPattern(t, hd)
	recorded.waitForCount(t, 10)
	source.SetMaxSize(media.Size{Width: 1920, Height: 1080}, true)
	source.SetFrameRate(120)
	raised := recorded.count()
	recorded.waitForCount(t, raised+60)
	assertNoFailure(t, source)
	decoding := decoder.New()
	defer decoding.Close()
	var sizes []media.Size
	for _, frame := range recorded.since(0) {
		picture, err := decoding.Decode(frame.Data)
		if err != nil {
			t.Fatal(err)
		}
		if size := (media.Size{Width: picture.Width, Height: picture.Height}); !slices.Contains(sizes, size) {
			sizes = append(sizes, size)
		}
	}
	if want := []media.Size{hd.MaxSize, patternSize}; !slices.Equal(sizes, want) {
		t.Fatalf("the picture was %v, want %v", sizes, want)
	}
}

func TestTheEncoderAcceptsEverySizeAtEveryFrameRate(t *testing.T) {
	for _, profile := range []media.Profile{media.ProfileHigh, media.ProfileBaseline} {
		for _, native := range []media.Size{{Width: 8000, Height: 8000}, {Width: 9000, Height: 3000}, {Width: 3840, Height: 2160}, retina, patternSize} {
			size := fit(native, media.Size{}, largestArea)
			encoder, err := newEncoder(encoderSettings{size: size, fps: 30, kbps: 20000, profile: profile})
			if err != nil {
				t.Fatal(err)
			}
			pool, err := newSurfacePool(size)
			if err != nil {
				t.Fatal(err)
			}
			for _, fps := range []int{120, 240} {
				if err := encoder.setRate(20000, fps); err != nil {
					t.Fatal(err)
				}
				shown, err := pool.take()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := encoder.encode(shown, true); err != nil {
					t.Errorf("%v at %d fps with profile %d: %v", size, fps, profile, err)
				}
				shown.release()
			}
			encoder.close()
			pool.release()
		}
	}
}

func TestDecodedPicturesCarryTheirTimingCode(t *testing.T) {
	for name, profile := range map[string]media.Profile{"high": media.ProfileHigh, "baseline": media.ProfileBaseline} {
		t.Run(name, func(t *testing.T) {
			config := media.Config{FPS: 60, BitrateKbps: 8000, Profile: profile}
			source, recorded := startPattern(t, config)
			recorded.waitForCount(t, 30)
			source.RequestKeyframe()
			recorded.waitForCount(t, 60)
			decoding := decoder.New()
			defer decoding.Close()
			previous := -1
			var shown [timing.Cells]bool
			for index, frame := range recorded.since(0) {
				picture, err := decoding.Decode(frame.Data)
				if err != nil {
					t.Fatalf("frame %d: %v", index, err)
				}
				if picture.Width != patternSize.Width || picture.Height != patternSize.Height {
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
	mustClose(t, source)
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
		b.Run(name, func(b *testing.B) { measureLatency(b, profile) })
	}
}
