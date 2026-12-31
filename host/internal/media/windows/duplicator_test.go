//go:build windows

package windows

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/media/capture"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	soon          = 10 * time.Millisecond
	pointerWidth  = 12
	pointerHeight = 20
)

var small = media.Size{Width: 320, Height: 180}

func duplicate(
	t *testing.T, device *graphics.Device, fake *fakeDuplication, turns int, hideCursor bool,
) *duplicator {
	t.Helper()
	described := &graphics.Duplication{Object: fake.Become(duplicationMethods), QuarterTurns: turns}
	started := newDuplicator(device, described, small, hideCursor)
	if runsUnderWine() {
		started.conversion = &bestConversion{conversion: newMemoryConversion(device, turns), device: device, turns: turns}
	}
	t.Cleanup(func() {
		started.Close()
		fake.assertEnded(t)
	})
	return started
}

func turnedScreen(t *testing.T, device *graphics.Device, upright bgra.Bitmap, turns int) *graphics.Texture {
	t.Helper()
	frame := bgra.New(bgra.Turned(upright.Size, -turns))
	upright.Turn(frame, -turns)
	return desktopShowing(t, device, frame)
}

func arrow() *pointerShape {
	layout := bgra.PointerLayout{
		Kind: bgra.PointerColor, Width: pointerWidth, Height: pointerHeight, Stride: pointerWidth * bgra.PixelBytes,
	}
	shape := bgra.New(media.Size{Width: pointerWidth, Height: pointerHeight})
	for y := range pointerHeight {
		for x := range shape.Row(y) {
			if x <= y {
				shape.Row(y)[x] = 0xff000000
			}
		}
	}
	return &pointerShape{layout: layout, pixels: shape.Pixels}
}

func withPointer(t *testing.T, screen bgra.Bitmap, shape *pointerShape, x, y int) bgra.Bitmap {
	t.Helper()
	drawn, err := bgra.NewPointer(shape.layout, shape.pixels)
	if err != nil {
		t.Fatal(err)
	}
	copied := bgra.New(screen.Size)
	screen.CopyTo(copied)
	drawn.Draw(copied, x, y)
	return copied
}

func assertNext(t *testing.T, running *duplicator, want bool) {
	t.Helper()
	shown, changed, err := running.Next(soon)
	if err != nil {
		t.Fatal(err)
	}
	if changed != want {
		t.Fatalf("changed is %v, want %v", changed, want)
	}
	if age := time.Since(shown.At); changed && (age < 0 || age > 200*time.Millisecond) {
		t.Fatalf("the picture is %v old", age)
	}
}

func assertPicture(t *testing.T, running *duplicator, want bgra.Bitmap) {
	t.Helper()
	taken, err := running.Picture(want.Size)
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Release()
	assertShows(t, taken, want)
}

func TestTheSharedScreenIsUpright(t *testing.T) {
	device := openDevice(t)
	upright := scene(small)
	for turns := range 4 {
		t.Run(fmt.Sprint(turns), func(t *testing.T) {
			fake := newFakeDuplication(update{screen: turnedScreen(t, device, upright, turns), presented: true})
			running := duplicate(t, device, fake, turns, true)
			assertNext(t, running, true)
			if running.Size() != upright.Size {
				t.Fatalf("the screen is %v, want %v", running.Size(), upright.Size)
			}
			assertPicture(t, running, upright)
			assertNext(t, running, false)
		})
	}
}

func TestAHiddenPointerNeverReachesThePicture(t *testing.T) {
	device := openDevice(t)
	upright := scene(small)
	screen := desktopShowing(t, device, upright)
	fake := newFakeDuplication(
		update{screen: screen, presented: true, pointer: &pointerPlace{40, 40, true}, shape: arrow()},
		update{pointer: &pointerPlace{100, 60, true}},
		update{pointer: &pointerPlace{100, 60, false}},
		update{presented: true, pointer: &pointerPlace{200, 90, true}, shape: arrow()},
	)
	running := duplicate(t, device, fake, 0, true)
	for _, changed := range []bool{true, false, false, true} {
		assertNext(t, running, changed)
		assertPicture(t, running, upright)
	}
}

func TestTheDrawnPointerFollowsTheRealOne(t *testing.T) {
	device := openDevice(t)
	upright, shape := scene(small), arrow()
	for turns := range 4 {
		t.Run(fmt.Sprint(turns), func(t *testing.T) {
			fake := newFakeDuplication(
				update{
					screen: turnedScreen(t, device, upright, turns), presented: true,
					pointer: &pointerPlace{40, 40, true}, shape: shape,
				},
				update{pointer: &pointerPlace{290, 150, true}},
				update{pointer: &pointerPlace{290, 150, true}},
				update{pointer: &pointerPlace{-6, -4, true}},
				update{pointer: &pointerPlace{small.Width - 5, small.Height - 7, true}},
				update{pointer: &pointerPlace{small.Width + 5, 0, true}},
				update{pointer: &pointerPlace{60, 60, false}},
			)
			running := duplicate(t, device, fake, turns, false)
			steps := []struct {
				changed bool
				x, y    int
			}{
				{true, 40, 40},
				{true, 290, 150},
				{false, 290, 150},
				{true, -6, -4},
				{true, small.Width - 5, small.Height - 7},
			}
			for _, step := range steps {
				assertNext(t, running, step.changed)
				assertPicture(t, running, withPointer(t, upright, shape, step.x, step.y))
			}
			for range 2 {
				assertNext(t, running, true)
				assertPicture(t, running, upright)
			}
		})
	}
}

func TestAnotherPointerShapeIsShownAtOnce(t *testing.T) {
	device := openDevice(t)
	upright, first := scene(small), arrow()
	bar := &pointerShape{layout: first.layout, pixels: make([]byte, len(first.pixels))}
	for index := range bar.pixels {
		bar.pixels[index] = 0xff
	}
	fake := newFakeDuplication(
		update{
			screen: desktopShowing(t, device, upright), presented: true,
			pointer: &pointerPlace{40, 40, true}, shape: first,
		},
		update{shape: bar},
	)
	running := duplicate(t, device, fake, 0, false)
	assertNext(t, running, true)
	assertNext(t, running, true)
	assertPicture(t, running, withPointer(t, upright, bar, 40, 40))
}

func TestAStillScreenIsShownAfterAMoment(t *testing.T) {
	device := openDevice(t)
	upright := scene(small)
	for name, hideCursor := range map[string]bool{"hidden pointer": true, "drawn pointer": false} {
		t.Run(name, func(t *testing.T) {
			fake := newFakeDuplication(
				update{screen: desktopShowing(t, device, upright), shape: arrow()},
				update{pointer: &pointerPlace{10, 10, true}},
				update{pointer: &pointerPlace{10, 10, false}},
			)
			running := duplicate(t, device, fake, 0, hideCursor)
			for range 4 {
				assertNext(t, running, false)
			}
			time.Sleep(firstPictureDelay)
			assertNext(t, running, true)
			assertPicture(t, running, upright)
			assertNext(t, running, false)
		})
	}
}

func TestTheDuplicatorFollowsAnotherResolution(t *testing.T) {
	device := openDevice(t)
	before, after := scene(small), bgra.New(media.Size{Width: 400, Height: 300})
	scene(after.Size).Turn(after, 2)
	fake := newFakeDuplication(
		update{screen: desktopShowing(t, device, before), presented: true},
		update{screen: desktopShowing(t, device, after), presented: true},
	)
	running := duplicate(t, device, fake, 0, false)
	assertNext(t, running, true)
	assertPicture(t, running, before)
	assertNext(t, running, true)
	if running.Size() != after.Size {
		t.Fatalf("the screen is %v, want %v", running.Size(), after.Size)
	}
	assertPicture(t, running, after)
}

func TestSkippedUpdatesAreNoticed(t *testing.T) {
	device := openDevice(t)
	screen := desktopShowing(t, device, scene(small))
	fake := newFakeDuplication(
		update{screen: screen, presented: true, accumulated: 1},
		update{screen: screen, presented: true, accumulated: 3},
	)
	running := duplicate(t, device, fake, 0, true)
	for _, want := range []bool{false, true} {
		if shown, changed, err := running.Next(soon); err != nil || !changed || shown.Skipped != want {
			t.Fatalf("got %+v, changed is %v and the error %v", shown, changed, err)
		}
	}
}

func TestTheScreenIsNotAwaitedWhileTheEncoderWorks(t *testing.T) {
	device := openDevice(t)
	fake := newFakeDuplication()
	running := duplicate(t, device, fake, 0, true)
	longest := func() time.Duration {
		fake.waits = nil
		assertNext(t, running, false)
		return slices.Max(fake.waits)
	}
	if longest() == 0 {
		t.Fatal("the screen is polled although nothing else needs the graphics device")
	}
	encoded := device.Encoder.Claim()
	if got := longest(); got != 0 {
		t.Fatalf("the graphics device was held for %v while the encoder worked", got)
	}
	encoded()
	if longest() == 0 {
		t.Fatal("the screen is still polled after the encoder finished")
	}
}

func TestLosingTheScreenIsReportedForWhatItIs(t *testing.T) {
	device := openDevice(t)
	cases := map[string]struct {
		failure win32.Result
		want    error
	}{
		"locked screen or elevation prompt": {graphics.ErrAccessDenied, capture.ErrLocked},
		"disconnected session":              {graphics.ErrSessionDisconnected, capture.ErrLocked},
		"another mode":                      {graphics.ErrAccessLost, capture.ErrChanged},
		"driver reset":                      {graphics.ErrDeviceRemoved, graphics.ErrDeviceRemoved},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			fake := newFakeDuplication(
				update{screen: desktopShowing(t, device, scene(small)), presented: true},
				update{failure: test.failure},
			)
			running := duplicate(t, device, fake, 0, true)
			assertNext(t, running, true)
			_, changed, err := running.Next(soon)
			if changed || !errors.Is(err, test.want) || !errors.Is(err, test.failure) {
				t.Fatalf("changed is %v and the error %v, want %v", changed, err, test.want)
			}
		})
	}
}
