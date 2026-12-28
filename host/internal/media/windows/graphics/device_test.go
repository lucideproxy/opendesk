//go:build windows

package graphics

import (
	"slices"
	"testing"

	displaywindows "github.com/lucideproxy/opendesk/host/internal/display/windows"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

func openDevice(t *testing.T) *Device {
	t.Helper()
	leave, err := win32.EnterApartment()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(leave)
	shown, err := displaywindows.Primary()
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := AdapterShowing(shown.Device)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := Open(adapter)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(opened.Close)
	return opened
}

func numbered(size media.Size) bgra.Bitmap {
	made := bgra.New(size)
	for y := range size.Height {
		for x := range made.Row(y) {
			made.Row(y)[x] = 0xff000000 | uint32(y)<<16 | uint32(x)
		}
	}
	return made
}

func mustDesktop(t *testing.T, device *Device, content bgra.Bitmap) *Texture {
	t.Helper()
	made, err := device.NewDesktop(content.Size)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(made.Release)
	device.WriteArea(made, bgra.Area{Size: content.Size}, content)
	return made
}

func readBack(t *testing.T, device *Device, from *Texture, area bgra.Area) bgra.Bitmap {
	t.Helper()
	reader, err := device.NewDesktopReader(from.Size)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Release()
	device.CopyArea(reader, from, area)
	content := bgra.New(area.Size)
	err = device.Read(reader, area.Size.Height, func(pixels []byte, stride int) {
		bgra.Bitmap{Size: area.Size, Stride: stride, Pixels: pixels}.CopyTo(content)
	})
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func assertSame(t *testing.T, got, want bgra.Bitmap) {
	t.Helper()
	for y := range want.Size.Height {
		if !slices.Equal(got.Row(y), want.Row(y)) {
			t.Fatalf("row %d begins with %08x, want %08x", y, got.Row(y)[:4], want.Row(y)[:4])
		}
	}
}

func TestTexturesKeepTheirPixels(t *testing.T) {
	device := openDevice(t)
	content := numbered(media.Size{Width: 130, Height: 70})
	texture := mustDesktop(t, device, content)
	whole := bgra.Area{Size: content.Size}
	assertSame(t, readBack(t, device, texture, whole), content)

	area := bgra.Area{X: 33, Y: 21, Size: media.Size{Width: 40, Height: 9}}
	part := bgra.New(area.Size)
	for y := range area.Size.Height {
		copy(part.Row(y), content.Row(area.Y + y)[area.X:])
	}
	assertSame(t, readBack(t, device, texture, area), part)

	for y := range area.Size.Height {
		for x := range part.Row(y) {
			part.Row(y)[x] = 0xffabcdef
			content.Row(area.Y + y)[area.X+x] = 0xffabcdef
		}
	}
	device.WriteArea(texture, area, part)
	assertSame(t, readBack(t, device, texture, whole), content)

	second, err := device.NewDesktop(content.Size)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Release()
	device.Copy(second, texture.Object)
	assertSame(t, readBack(t, device, second, whole), content)
	if got := sizeOf(texture.Object); got != content.Size {
		t.Fatalf("the texture says it is %v, want %v", got, content.Size)
	}
}

func TestTexturesKnowTheirUsers(t *testing.T) {
	device := openDevice(t)
	texture := mustDesktop(t, device, numbered(media.Size{Width: 64, Height: 64}))
	alone := texture.Users()
	user, err := texture.As(&interfaceTexture)
	if err != nil {
		t.Fatal(err)
	}
	if got := texture.Users(); got != alone+1 {
		t.Fatalf("%d users, want %d", got, alone+1)
	}
	user.Release()
	if got := texture.Users(); got != alone {
		t.Fatalf("%d users after one left, want %d", got, alone)
	}
}

func TestAWorkingDeviceIsNotLost(t *testing.T) {
	device := openDevice(t)
	if err := device.Lost(); err != nil {
		t.Fatal(err)
	}
	if device.Adapter.Name == "" || device.Adapter.Vendor == 0 {
		t.Fatalf("got %+v", device.Adapter)
	}
}

func TestUnknownDisplaysHaveNoAdapter(t *testing.T) {
	if adapter, err := AdapterShowing(`\\.\DISPLAY99`); err == nil {
		t.Fatalf("got %+v", adapter)
	}
}
