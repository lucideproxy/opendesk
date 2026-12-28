//go:build windows

package windows

import (
	"image"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/draw"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
)

const drawWholeIcon = 0x0003

var drawIcon = user32.NewProc("DrawIconEx")

func drawnIcon(t *testing.T, icon uintptr, size int, ground raster.Color) raster.Canvas {
	t.Helper()
	paper, err := newSheet(image.Pt(size, size))
	if err != nil {
		t.Fatal(err)
	}
	defer paper.release()
	paper.Fill(paper.Bounds(), ground)
	call(drawIcon, paper.dc, 0, 0, icon, uintptr(size), uintptr(size), 0, 0, drawWholeIcon)
	call(flushDrawing)
	copied := raster.New(paper.Size)
	copy(copied.Pixels, paper.Pixels)
	return copied
}

func TestStatusIconsKeepTheirPixels(t *testing.T) {
	const ground = 0x204060
	for _, size := range []int{16, 20, 24, 28, 32, 40, 48} {
		for _, light := range []bool{true, false} {
			colors := themeFor(light, light).status
			wanted := draw.StatusIcon(size, panel.Signal{Kind: panel.SignalConnected}, colors)
			icon, err := makeIcon(size, wanted)
			if err != nil {
				t.Fatal(err)
			}
			shown := drawnIcon(t, icon, size, ground)
			call(destroyIcon, icon)
			for index, pixel := range wanted {
				want := raster.Color(ground)
				if pixel != 0 {
					want = raster.Color(pixel & 0xffffff)
				}
				if got := shown.At(index%size, index/size) & 0xffffff; got != want {
					t.Fatalf("%d pixels: %d,%d is %06x, want %06x", size, index%size, index/size, got, want)
				}
			}
		}
	}
}

func TestTheAppIconLoadsInEverySize(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		for _, metric := range []uintptr{metricBigIcon, metricSmallIcon} {
			icon := loadAppIcon(metric, scaleFor(int(scale*standardDpi)))
			if icon == 0 {
				t.Errorf("no icon for metric %d at %v", metric, scale)
			}
			call(destroyIcon, icon)
		}
	}
}
