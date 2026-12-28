//go:build darwin

package darwin

import (
	"bytes"
	"errors"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

func TestReplaceLengthsWithStartCodes(t *testing.T) {
	units := []byte{0, 0, 0, 2, 0x65, 9, 0, 0, 0, 1, 0x41}
	if err := replaceLengthsWithStartCodes(units); err != nil {
		t.Fatal(err)
	}
	if want := []byte{0, 0, 0, 1, 0x65, 9, 0, 0, 0, 1, 0x41}; !bytes.Equal(units, want) {
		t.Fatalf("got %v", units)
	}
	for _, malformed := range [][]byte{{0, 0, 0}, {0, 0, 0, 0}, {0, 0, 0, 5, 1}, {255, 255, 255, 255, 1}} {
		if err := replaceLengthsWithStartCodes(malformed); !errors.Is(err, errMalformedUnits) {
			t.Fatalf("%v returned %v", malformed, err)
		}
	}
}

func TestEncoderAcceptsTheLargestPictures(t *testing.T) {
	for _, native := range []media.Size{{Width: 5120, Height: 2880}, {Width: 3840, Height: 2400}, {Width: 8192, Height: 4096}, {Width: 2160, Height: 5120}} {
		size := pipeline.Fit(native, media.Size{}, pipeline.LargestArea)
		encoder, err := newEncoder(pipeline.EncoderSettings{Size: size, FPS: 60, Kbps: 20000})
		if err != nil {
			t.Fatal(err)
		}
		pool, err := newSurfacePool(size)
		if err != nil {
			t.Fatal(err)
		}
		blank, err := pool.Take()
		if err != nil {
			t.Fatal(err)
		}
		unit, err := encoder.Encode(blank, true)
		if err != nil || unit.Dropped() || !unit.Keyframe {
			t.Errorf("%v: dropped %v, error %v", size, unit.Dropped(), err)
		}
		blank.Release()
		pool.Release()
		encoder.Close()
	}
}

func TestPicturesAreLabeledSRGB(t *testing.T) {
	const bt709, srgb = 1, 13
	size := media.Size{Width: 1280, Height: 720}
	for _, profile := range []media.Profile{media.ProfileHigh, media.ProfileBaseline} {
		encoder, err := newEncoder(pipeline.EncoderSettings{Size: size, FPS: 60, Kbps: 8000, Profile: profile})
		if err != nil {
			t.Fatal(err)
		}
		pool, err := newSurfacePool(size)
		if err != nil {
			t.Fatal(err)
		}
		blank, err := pool.Take()
		if err != nil {
			t.Fatal(err)
		}
		unit, err := encoder.Encode(blank, true)
		if err != nil || unit.Dropped() {
			t.Fatalf("profile %v: dropped %v, error %v", profile, unit.Dropped(), err)
		}
		got := mediatest.ParseSequenceParameters(t, mediatest.SplitUnits(unit.Data)[0]).Color
		if want := (mediatest.ColorLabel{Primaries: bt709, Transfer: srgb, Matrix: bt709}); got != want {
			t.Errorf("profile %v: labeled %+v, want %+v", profile, got, want)
		}
		blank.Release()
		pool.Release()
		encoder.Close()
	}
}
