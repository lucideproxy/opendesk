package capture

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/media/nv12"
)

const (
	copyWait     = 100 * time.Millisecond
	pointerShade = 200
)

var smallDesk = Display{Name: "desk", X: 7, Y: 9, Size: media.Size{Width: 64, Height: 32}}

type fakeScreen struct {
	shade        byte
	pointer      int
	copies       int
	desktopError error
	copyError    error
	pointerError error
	noRoomAfter  int
	canvases     []*fakeCanvas
}

type fakeCanvas struct {
	screen  *fakeScreen
	content bgra.Bitmap
	closed  int
}

func (f *fakeScreen) newCanvas(size media.Size) (Canvas, error) {
	if f.noRoomAfter > 0 && len(f.canvases) == f.noRoomAfter {
		return nil, errUnsupported
	}
	made := &fakeCanvas{screen: f, content: bgra.New(size)}
	f.canvases = append(f.canvases, made)
	return made, nil
}

func (f *fakeScreen) followDesktop() error { return f.desktopError }

func (f *fakeScreen) copier(t *testing.T, hideCursor bool) Grabber {
	t.Helper()
	made, err := NewCopier(smallDesk, hideCursor, f.newCanvas, f.followDesktop)
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func (f *fakeCanvas) Content() bgra.Bitmap { return f.content }

func (f *fakeCanvas) CopyScreen(left, top int) error {
	f.screen.copies++
	if f.screen.copyError != nil {
		return f.screen.copyError
	}
	if left != smallDesk.X || top != smallDesk.Y {
		return errors.New("copied another part of the desktop")
	}
	for index := range f.content.Pixels {
		f.content.Pixels[index] = f.screen.shade
	}
	return nil
}

func (f *fakeCanvas) DrawPointer(left, top int) error {
	if f.screen.pointerError != nil {
		return f.screen.pointerError
	}
	if left != smallDesk.X || top != smallDesk.Y {
		return errors.New("drew the pointer on another part of the desktop")
	}
	for index := range bgra.PixelBytes {
		f.content.Pixels[f.screen.pointer*bgra.PixelBytes+index] = pointerShade
	}
	return nil
}

func (f *fakeCanvas) Close() { f.closed++ }

func mustGrab(t *testing.T, from Grabber) (changed bool) {
	t.Helper()
	began := time.Now()
	shownAt, changed, err := from.Next(copyWait)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > copyWait {
		t.Fatalf("waited %v", took)
	}
	if changed && !shownAt.Equal(time.Now()) {
		t.Fatalf("the copy claims to be from %v", shownAt)
	}
	return changed
}

func brightness(t *testing.T, from Grabber, size media.Size) byte {
	t.Helper()
	taken, err := from.Picture(size)
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Release()
	if taken.Size() != size {
		t.Fatalf("got a picture of %v, want %v", taken.Size(), size)
	}
	image, err := taken.Image()
	if err != nil {
		t.Fatal(err)
	}
	return image.Data[len(image.Data)/3]
}

func gray(shade byte) byte {
	size := media.Size{Width: 2, Height: 2}
	from, to := bgra.New(size), nv12.NewImage(size)
	for index := range from.Pixels {
		from.Pixels[index] = shade
	}
	nv12.NewConverter(size, size).Convert(to, from)
	return to.Data[0]
}

func TestCopiesAreOnlyReportedWhenTheScreenChanged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen := &fakeScreen{shade: 40}
		copying := screen.copier(t, true)
		defer copying.Close()
		if !mustGrab(t, copying) {
			t.Fatal("the first copy was not reported")
		}
		for range 10 {
			if mustGrab(t, copying) {
				t.Fatal("a still screen was reported again")
			}
		}
		screen.shade = 90
		if !mustGrab(t, copying) {
			t.Fatal("the change was missed")
		}
		for _, size := range []media.Size{smallDesk.Size, {Width: 32, Height: 16}} {
			if got, want := brightness(t, copying, size), gray(90); got != want {
				t.Fatalf("the picture has the shade %d, want %d", got, want)
			}
		}
	})
}

func TestTheScreenIsCopiedThirtyTimesPerSecond(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen := &fakeScreen{}
		copying := screen.copier(t, true)
		defer copying.Close()
		for began := time.Now(); time.Since(began) < 10*time.Second; {
			screen.shade++
			mustGrab(t, copying)
		}
		if screen.copies < 295 || screen.copies > 302 {
			t.Fatalf("copied %d times in 10 seconds", screen.copies)
		}
	})
}

func TestShortWaitsAreRespected(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen := &fakeScreen{}
		copying := screen.copier(t, true)
		defer copying.Close()
		mustGrab(t, copying)
		began := time.Now()
		if _, changed, err := copying.Next(5 * time.Millisecond); changed || err != nil {
			t.Fatalf("got %v and %v", changed, err)
		}
		if took := time.Since(began); took != 5*time.Millisecond || screen.copies != 1 {
			t.Fatalf("waited %v and copied %d times", took, screen.copies)
		}
	})
}

func TestThePointerIsOnlyCopiedWhenWanted(t *testing.T) {
	for name, hidden := range map[string]bool{"hidden": true, "shown": false} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				screen := &fakeScreen{shade: 10}
				copying := screen.copier(t, hidden)
				defer copying.Close()
				mustGrab(t, copying)
				screen.pointer = 5
				if changed := mustGrab(t, copying); changed == hidden {
					t.Fatalf("a moved pointer counted as a change: %v", changed)
				}
				for _, canvas := range screen.canvases {
					for _, shade := range canvas.content.Pixels {
						if hidden && shade == pointerShade {
							t.Fatal("the pointer is in the picture")
						}
					}
				}
			})
		})
	}
}

func TestAMissingPointerDoesNotStopTheCopies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen := &fakeScreen{pointerError: errUnsupported}
		copying := screen.copier(t, false)
		defer copying.Close()
		if !mustGrab(t, copying) {
			t.Fatal("nothing was copied")
		}
	})
}

func TestCopyingNoticesThatTheScreenIsLocked(t *testing.T) {
	cases := map[string]struct {
		copyError error
		desktop   error
		want      error
		within    time.Duration
	}{
		"a refused copy":             {errUnsupported, ErrLocked, ErrLocked, copyInterval},
		"copies of the old desktop":  {nil, ErrLocked, ErrLocked, desktopCheckInterval + copyInterval},
		"a failure without the lock": {errUnsupported, nil, errUnsupported, copyInterval},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				screen := &fakeScreen{}
				copying := screen.copier(t, true)
				defer copying.Close()
				mustGrab(t, copying)
				screen.copyError, screen.desktopError = test.copyError, test.desktop
				began := time.Now()
				var err error
				for err == nil && time.Since(began) < time.Second {
					_, _, err = copying.Next(copyWait)
				}
				if !errors.Is(err, test.want) || errors.Is(err, ErrLocked) != errors.Is(test.want, ErrLocked) {
					t.Fatalf("got %v, want %v", err, test.want)
				}
				if took := time.Since(began); took > test.within {
					t.Fatalf("noticed after %v, want %v", took, test.within)
				}
			})
		})
	}
}

func TestCanvasesAreClosed(t *testing.T) {
	screen := &fakeScreen{}
	screen.copier(t, true).Close()
	cramped := &fakeScreen{noRoomAfter: 1}
	if _, err := NewCopier(smallDesk, true, cramped.newCanvas, cramped.followDesktop); !errors.Is(err, errUnsupported) {
		t.Fatalf("got %v", err)
	}
	for _, canvas := range append(screen.canvases, cramped.canvases...) {
		if canvas.closed != 1 {
			t.Fatalf("a canvas was closed %d times", canvas.closed)
		}
	}
	if len(screen.canvases) != 2 || len(cramped.canvases) != 1 {
		t.Fatalf("made %d and %d canvases", len(screen.canvases), len(cramped.canvases))
	}
}
