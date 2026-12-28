//go:build windows

package graphics

import (
	"errors"
	"fmt"
	"testing"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
)

func quadrants(size media.Size) bgra.Bitmap {
	made := bgra.New(size)
	colors := [4]uint32{0xffff0000, 0xff00ff00, 0xff0000ff, 0xffffffff}
	for y := range size.Height {
		for x := range made.Row(y) {
			corner := 0
			if 2*x >= size.Width {
				corner++
			}
			if 2*y >= size.Height {
				corner += 2
			}
			made.Row(y)[x] = colors[corner]
		}
	}
	return made
}

func center(of bgra.Bitmap, corner int) uint32 {
	x, y := of.Size.Width/4, of.Size.Height/4
	if corner%2 == 1 {
		x += of.Size.Width / 2
	}
	if corner >= 2 {
		y += of.Size.Height / 2
	}
	return of.Row(y)[x]
}

func keepColors(s *Scaler) {
	unchanged := uint32(legacyScreen)
	s.set(methodSetOutputColors, uintptr(unsafe.Pointer(&unchanged)))
	if s.video.colors != nil {
		s.video.colors.Value(methodSetOutputColorSpace1, uintptr(unsafe.Pointer(s.processor)), screenColors)
	}
}

func TestTheVideoProcessorTurnsAndScales(t *testing.T) {
	device := openDevice(t)
	if !device.CanProcessVideo() {
		t.Skip("this graphics adapter has no video processor")
	}
	upright := quadrants(media.Size{Width: 640, Height: 360})
	for turns := range 4 {
		frame := bgra.New(bgra.Turned(upright.Size, -turns))
		upright.Turn(frame, -turns)
		desktop := mustDesktop(t, device, frame)
		for _, size := range []media.Size{upright.Size, {Width: 320, Height: 180}} {
			t.Run(fmt.Sprintf("%d turns, %d wide", turns, size.Width), func(t *testing.T) {
				scaler, err := device.NewScaler(desktop, size, turns)
				if errors.Is(err, errCannotConvert) || errors.Is(err, ErrNotImplemented) {
					t.Skip(err)
				}
				if err != nil {
					t.Fatal(err)
				}
				defer scaler.Close()
				keepColors(scaler)
				picture, err := device.NewDesktop(size)
				if err != nil {
					t.Fatal(err)
				}
				defer picture.Release()
				view, err := scaler.View(picture)
				if err != nil {
					t.Fatal(err)
				}
				defer view.Release()
				if err := scaler.Convert(view); err != nil {
					t.Fatal(err)
				}
				got := readBack(t, device, picture, bgra.Area{Size: size})
				for corner := range 4 {
					if pixel, want := center(got, corner), center(upright, corner); pixel != want {
						t.Errorf("corner %d is %08x, want %08x", corner, pixel, want)
					}
				}
			})
		}
	}
}
