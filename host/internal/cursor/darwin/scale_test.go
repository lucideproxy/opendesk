//go:build darwin

package darwin

import (
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/cursor/shapes"
)

func TestScalingKeepsTheTopAtTheTop(t *testing.T) {
	source := shapes.NewBitmap(40, 40)
	for index := range 40 * 20 * shapes.BytesPerPixel {
		source.Data[index] = 255
	}
	scaled, err := scalePixels(source, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if top, bottom := scaled.Data[3], scaled.Data[len(scaled.Data)-1]; top < 250 || bottom > 5 {
		t.Errorf("alpha at the top %d, at the bottom %d", top, bottom)
	}
}
