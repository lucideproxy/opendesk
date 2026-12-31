//go:build darwin

package darwin

import (
	"reflect"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

func TestStreamConfigurationFollowsTheConfig(t *testing.T) {
	size := media.Size{Width: 1662, Height: 1080}
	for _, hidden := range []bool{false, true} {
		want := media.Config{MaxSize: size, FPS: 48, HideCursor: hidden}
		if got := appliedConfiguration(size, want); !reflect.DeepEqual(got, want) {
			t.Errorf("ScreenCaptureKit was given %+v, want %+v", got, want)
		}
	}
}

func TestAnUnchangedOutputSkipsScreenCaptureKit(t *testing.T) {
	size := media.Size{Width: 1920, Height: 1080}
	capture := screenCapture{display: size, applied: nativeSettings(size, 120, true)}
	wanted := pipeline.Demand{Limit: retina, Area: pipeline.LargestArea, FPS: 120}
	if err := capture.reconfigure(t.Context(), wanted, func(error) {}); err != nil {
		t.Fatal(err)
	}
}
