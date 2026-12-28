package pipeline

import (
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

func TestFit(t *testing.T) {
	cases := map[string]struct{ native, limit, want media.Size }{
		"no limit":        {media.Size{Width: 1512, Height: 982}, media.Size{}, media.Size{Width: 1512, Height: 982}},
		"never enlarges":  {media.Size{Width: 1280, Height: 720}, media.Size{Width: 1920, Height: 1080}, media.Size{Width: 1280, Height: 720}},
		"height binds":    {media.Size{Width: 3024, Height: 1964}, media.Size{Width: 1920, Height: 1080}, media.Size{Width: 1662, Height: 1080}},
		"portrait":        {media.Size{Width: 1600, Height: 3464}, media.Size{Width: 3840, Height: 2160}, media.Size{Width: 1600, Height: 3464}},
		"turned limit":    {media.Size{Width: 2160, Height: 3840}, media.Size{Width: 1920, Height: 1080}, media.Size{Width: 1080, Height: 1920}},
		"portrait limit":  {media.Size{Width: 2160, Height: 3840}, media.Size{Width: 720, Height: 1280}, media.Size{Width: 720, Height: 1280}},
		"odd size":        {media.Size{Width: 1367, Height: 769}, media.Size{}, media.Size{Width: 1366, Height: 768}},
		"4K fits":         {media.Size{Width: 3840, Height: 2160}, media.Size{}, media.Size{Width: 3840, Height: 2160}},
		"encoder ceiling": {media.Size{Width: 5120, Height: 2880}, media.Size{}, media.Size{Width: 3840, Height: 2160}},
	}
	for name, test := range cases {
		if got := Fit(test.native, test.limit, LargestArea); got != test.want {
			t.Errorf("%s: got %v, want %v", name, got, test.want)
		}
	}
}
