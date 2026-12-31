//go:build windows

package gdi

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
)

const (
	grey         = 0x808080
	colorBits    = 0x00ffffff
	arrowPointer = 32512
	pointerReach = 64
)

var (
	loadPointer    = user.NewProc("LoadCursorW")
	countResources = user.NewProc("GetGuiResources")
)

func openCanvas(t *testing.T, size media.Size, color func(x, y int) uint32) *Canvas {
	t.Helper()
	made, err := NewCanvas(size)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(made.Close)
	paint(made.Content(), color)
	return made
}

func paint(target bgra.Bitmap, color func(x, y int) uint32) {
	for y := range target.Size.Height {
		for x := range target.Row(y) {
			target.Row(y)[x] = color(x, y)
		}
	}
}

func numbered(x, y int) uint32 { return uint32(y)<<16 | uint32(x) }

func plain(int, int) uint32 { return grey }

func systemArrow(t *testing.T) uintptr {
	t.Helper()
	shape, _, err := loadPointer.Call(0, arrowPointer)
	if shape == 0 {
		t.Fatal(err)
	}
	return shape
}

func changedPixels(content bgra.Bitmap) map[[2]int]uint32 {
	changed := map[[2]int]uint32{}
	for y := range content.Size.Height {
		for x, pixel := range content.Row(y) {
			if pixel&colorBits != grey {
				changed[[2]int{x, y}] = pixel & colorBits
			}
		}
	}
	return changed
}

func TestACopyShowsTheRightPartTheRightWayUp(t *testing.T) {
	screen := openCanvas(t, media.Size{Width: 200, Height: 120}, numbered)
	copied := openCanvas(t, media.Size{Width: 90, Height: 50}, plain)
	if err := copied.copyFrom(screen.context, 60, 40); err != nil {
		t.Fatal(err)
	}
	for y := range copied.Content().Size.Height {
		for x, pixel := range copied.Content().Row(y) {
			if want := numbered(x+60, y+40); pixel&colorBits != want {
				t.Fatalf("pixel %d,%d is %06x, want %06x", x, y, pixel&colorBits, want)
			}
		}
	}
}

func TestThePointerIsDrawnAtItsHotSpot(t *testing.T) {
	shape, size := systemArrow(t), media.Size{Width: 200, Height: 120}
	first, second := openCanvas(t, size, plain), openCanvas(t, size, plain)
	if err := first.drawPointerShape(shape, 50, 40); err != nil {
		t.Fatal(err)
	}
	if err := second.drawPointerShape(shape, 57, 43); err != nil {
		t.Fatal(err)
	}
	drawn := changedPixels(first.Content())
	if len(drawn) < 20 {
		t.Fatalf("the pointer has only %d pixels", len(drawn))
	}
	for at := range drawn {
		if at[0] < 50-1 || at[1] < 40-1 || at[0] > 50+pointerReach || at[1] > 40+pointerReach {
			t.Fatalf("the pointer reaches %v", at)
		}
	}
	moved := changedPixels(second.Content())
	if len(moved) != len(drawn) {
		t.Fatalf("the moved pointer has %d pixels, want %d", len(moved), len(drawn))
	}
	for at, color := range drawn {
		if got := moved[[2]int{at[0] + 7, at[1] + 3}]; got != color {
			t.Fatalf("the moved pointer differs at %v: %06x, want %06x", at, got, color)
		}
	}
}

func TestLongSessionsLeakNothing(t *testing.T) {
	const drawingObjects = 0
	shape := systemArrow(t)
	count := func() uintptr {
		total, _, _ := countResources.Call(uintptr(windows.CurrentProcess()), drawingObjects)
		return total
	}
	use := func() {
		canvas, err := NewCanvas(media.Size{Width: 64, Height: 64})
		if err != nil {
			t.Fatal(err)
		}
		defer canvas.Close()
		if err := canvas.drawPointerShape(shape, 10, 10); err != nil {
			t.Fatal(err)
		}
	}
	use()
	before := count()
	for range 50 {
		use()
	}
	if after := count(); after > before {
		t.Fatalf("%d drawing objects became %d", before, after)
	}
}

func TestTheScreenCanBeCopied(t *testing.T) {
	mediatest.RequireLiveScreen(t)
	canvas := openCanvas(t, media.Size{Width: 64, Height: 64}, plain)
	err := canvas.CopyScreen(0, 0)
	if errors.Is(err, errRefused) {
		t.Skipf("this copy of Wine shows no screen: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := canvas.DrawPointer(0, 0); err != nil {
		t.Fatal(err)
	}
}
