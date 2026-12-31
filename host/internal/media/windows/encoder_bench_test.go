//go:build windows

package windows

import (
	"errors"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/media/encoding"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
	"github.com/lucideproxy/opendesk/host/internal/media/pattern"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
)

const (
	benchmarkKbps  = 20000
	warmupPictures = 30
	fastestRate    = 120
	paintedScreens = 8
)

type movingScreen struct {
	device     *graphics.Device
	painted    []*graphics.Texture
	shown      *graphics.Texture
	conversion *bestConversion
}

func newMovingScreen(b *testing.B, device *graphics.Device, size media.Size) *movingScreen {
	b.Helper()
	made := &movingScreen{
		device: device, shown: desktopShowing(b, device, bgra.New(size)), conversion: newConversion(device, 0),
	}
	b.Cleanup(made.conversion.close)
	painter, canvas := pattern.New(size), bgra.New(size)
	for index := range paintedScreens {
		painter.Paint(canvas.Pixels, canvas.Stride, uint32(index), time.Now())
		made.painted = append(made.painted, desktopShowing(b, device, canvas))
	}
	return made
}

func (m *movingScreen) picture(index int) (*surface.Surface, error) {
	m.device.Copy(m.shown, m.painted[index%len(m.painted)].Object)
	return m.conversion.take(m.shown, m.shown.Size)
}

type hardwareBench struct {
	device *graphics.Device
	codecs []encoding.Codec
}

func newHardwareBench(b *testing.B) *hardwareBench {
	b.Helper()
	leave, err := mediaFoundation{}.EnterThread()
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(leave)
	made := &hardwareBench{device: openVideoDevice(b)}
	b.Cleanup(boost.Acquire())
	found, err := mediaFoundation{}.Codecs(made.device)
	if err != nil {
		b.Fatal(err)
	}
	for _, candidate := range found {
		b.Cleanup(candidate.Release)
		if candidate.(*codec).device != nil {
			made.codecs = append(made.codecs, candidate)
		}
	}
	if len(made.codecs) == 0 {
		b.Skip("this graphics adapter has no video encoder")
	}
	return made
}

func runOnEncoderThread(b *testing.B, name string, run func(b *testing.B)) {
	b.Helper()
	b.Run(name, func(b *testing.B) {
		leave, err := mediaFoundation{}.EnterThread()
		if err != nil {
			b.Fatal(err)
		}
		b.Cleanup(leave)
		run(b)
	})
}

func (h *hardwareBench) measure(b *testing.B, codec encoding.Codec, fps int) {
	b.Helper()
	settings := pipeline.EncoderSettings{
		Size: fullHD.Size, FPS: fastestRate, Kbps: benchmarkKbps, Profile: media.ProfileHigh,
	}
	if fps > 0 {
		settings.FPS = fps
	}
	session, err := codec.Open(settings)
	if err != nil {
		b.Fatal(err)
	}
	defer session.Close()
	screen := newMovingScreen(b, h.device, settings.Size)
	var submits, encodes, totals []time.Duration
	dropped, late := 0, 0
	began := time.Now()
	for index := range warmupPictures + b.N {
		if fps > 0 {
			time.Sleep(time.Until(began.Add(time.Duration(index) * pipeline.FrameInterval(fps))))
		}
		if index == warmupPictures {
			b.ResetTimer()
		}
		started := time.Now()
		shown, err := screen.picture(index)
		if err != nil {
			b.Fatal(err)
		}
		submitted := time.Now()
		unit, err := session.Encode(shown)
		ended := time.Now()
		shown.Release()
		if err != nil {
			b.Fatal(err)
		}
		if index < warmupPictures {
			continue
		}
		submits = append(submits, submitted.Sub(started))
		encodes = append(encodes, ended.Sub(submitted))
		totals = append(totals, ended.Sub(started))
		if unit.Dropped() {
			dropped++
		}
		if ended.Sub(started) > pipeline.FrameInterval(settings.FPS) {
			late++
		}
	}
	b.StopTimer()
	reportSpread(b, "submit", mediatest.SpreadOf(submits))
	reportSpread(b, "encode", mediatest.SpreadOf(encodes))
	reportSpread(b, "total", mediatest.SpreadOf(totals))
	b.ReportMetric(float64(late)*100/float64(b.N), "late-%")
	b.ReportMetric(float64(dropped), "dropped")
}

func reportSpread(b *testing.B, name string, spread mediatest.Spread) {
	b.Helper()
	b.ReportMetric(mediatest.Milliseconds(spread.Median), name+"-median-ms")
	b.ReportMetric(mediatest.Milliseconds(spread.P95), name+"-p95-ms")
	b.ReportMetric(mediatest.Milliseconds(spread.P99), name+"-p99-ms")
	b.ReportMetric(mediatest.Milliseconds(spread.Worst), name+"-worst-ms")
}

func BenchmarkHardwareEncoders(b *testing.B) {
	bench := newHardwareBench(b)
	paces := []struct {
		name string
		fps  int
	}{{"60 fps", 60}, {"120 fps", 120}, {"without pauses", 0}}
	for _, codec := range bench.codecs {
		for _, pace := range paces {
			runOnEncoderThread(b, codec.Name()+"/"+pace.name, func(b *testing.B) { bench.measure(b, codec, pace.fps) })
		}
	}
}

func BenchmarkConversion(b *testing.B) {
	device := openVideoDevice(b)
	b.Cleanup(boost.Acquire())
	runOnEncoderThread(b, "desktop to video", func(b *testing.B) {
		screen := newMovingScreen(b, device, fullHD.Size)
		var converting, reading []time.Duration
		for index := range warmupPictures + b.N {
			if index == warmupPictures {
				b.ResetTimer()
			}
			started := time.Now()
			shown, err := screen.picture(index)
			if err != nil {
				b.Fatal(err)
			}
			finished := readBack(b, shown)
			again := readBack(b, shown)
			shown.Release()
			if index >= warmupPictures {
				converting = append(converting, finished.Sub(started)-again.Sub(finished))
				reading = append(reading, again.Sub(finished))
			}
		}
		b.StopTimer()
		reportSpread(b, "convert", mediatest.SpreadOf(converting))
		reportSpread(b, "read", mediatest.SpreadOf(reading))
	})
}

func readBack(b *testing.B, shown *surface.Surface) (finished time.Time) {
	b.Helper()
	if shown.Hardware() == nil {
		b.Fatal("the picture was converted without the graphics adapter")
	}
	if _, err := shown.Hardware().Read(); err != nil {
		b.Fatal(err)
	}
	return time.Now()
}

func TestEveryBenchmarkEntersItsOwnThread(t *testing.T) {
	const alreadyEntered = windows.Errno(1)
	runs := 0
	result := testing.Benchmark(func(b *testing.B) {
		enterApartment(b)
		runOnEncoderThread(b, "nested", func(b *testing.B) {
			runs++
			err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED|windows.COINIT_DISABLE_OLE1DDE)
			if err == nil || errors.Is(err, alreadyEntered) {
				windows.CoUninitialize()
			}
			if !errors.Is(err, alreadyEntered) {
				t.Errorf("the thread of the benchmark was not prepared: %v", err)
			}
		})
	})
	if runs == 0 {
		t.Fatalf("no benchmark ran: %v", result)
	}
}
