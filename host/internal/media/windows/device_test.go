//go:build windows

package windows

import (
	"testing"

	displaywindows "github.com/lucideproxy/opendesk/host/internal/display/windows"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/media/nv12"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

func enterApartment(t *testing.T) {
	t.Helper()
	leave, err := win32.EnterApartment()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(leave)
}

func openDevice(t *testing.T) *graphics.Device {
	t.Helper()
	enterApartment(t)
	shown, err := displaywindows.Primary()
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := graphics.AdapterShowing(shown.Device)
	if err != nil {
		t.Fatal(err)
	}
	device, err := graphics.Open(adapter)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(device.Close)
	return device
}

func openVideoDevice(t *testing.T) *graphics.Device {
	t.Helper()
	device := openDevice(t)
	if !device.CanProcessVideo() {
		t.Skip("this graphics adapter has no video processor")
	}
	return device
}

func scene(size media.Size) bgra.Bitmap {
	made := bgra.New(size)
	corners := [4]uint32{0xffe02020, 0xff20c040, 0xff2040e0, 0xffe0e0e0}
	for y := range size.Height {
		for x := range made.Row(y) {
			corner := 0
			if 2*x >= size.Width {
				corner++
			}
			if 2*y >= size.Height {
				corner += 2
			}
			made.Row(y)[x] = corners[corner]
		}
	}
	return made
}

func desktopShowing(t *testing.T, device *graphics.Device, content bgra.Bitmap) *graphics.Texture {
	t.Helper()
	made, err := device.NewDesktop(content.Size)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(made.Release)
	device.WriteArea(made, bgra.Area{Size: content.Size}, content)
	return made
}

func assertShows(t *testing.T, taken *surface.Surface, want bgra.Bitmap) {
	t.Helper()
	got, err := taken.Image()
	if err != nil {
		t.Fatal(err)
	}
	size := taken.Size()
	reference := nv12.NewImage(size)
	nv12.NewConverter(want.Size, size).Convert(reference, want)
	if len(got.Data) != len(reference.Data) {
		t.Fatalf("the picture has %d bytes, want %d", len(got.Data), len(reference.Data))
	}
	pixels, edges := size.Width*size.Height, size.Width+size.Height
	blurredPixels := 0
	if want.Size != size {
		blurredPixels = 2 * edges
	}
	if wrong := different(got.Data[:pixels], reference.Data[:pixels]); wrong > blurredPixels {
		t.Fatalf("%d of %d pixels have another brightness", wrong, pixels)
	}
	if wrong := different(got.Data[pixels:], reference.Data[pixels:]); wrong > edges {
		t.Fatalf("%d of %d values have another color", wrong, len(got.Data)-pixels)
	}
}

func different(got, want []byte) int {
	const tolerance = 5
	total := 0
	for index, shade := range want {
		if difference := int(got[index]) - int(shade); max(difference, -difference) > tolerance {
			total++
		}
	}
	return total
}
