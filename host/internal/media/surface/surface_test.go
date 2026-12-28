package surface

import (
	"errors"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/nv12"
)

const (
	black = 16
	white = 235
)

var (
	small   = media.Size{Width: 64, Height: 32}
	errRead = errors.New("the adapter is gone")
)

type adapter struct {
	reads   int
	failure error
	lost    bool
}

func (a *adapter) Device() any { return a }

func (a *adapter) Lost() bool { return a.lost }

func (a *adapter) Read() (*nv12.Image, error) {
	a.reads++
	if a.failure != nil {
		return nil, a.failure
	}
	return nv12.NewImage(small), nil
}

func fill(shade byte) func(pixels []byte, stride int) {
	return func(pixels []byte, _ int) {
		for index := range pixels {
			pixels[index] = shade
		}
	}
}

func brightness(t *testing.T, shown *Surface) byte {
	t.Helper()
	image, err := shown.Image()
	if err != nil {
		t.Fatal(err)
	}
	return image.Data[0]
}

func TestPicturesOnAnAdapterAreReadOnlyOnce(t *testing.T) {
	hardware := &adapter{}
	shown := OnDevice(small, hardware, func() {})
	if hardware.reads != 0 {
		t.Fatal("the picture was read before anyone needed it")
	}
	for range 2 {
		if _, err := shown.Image(); err != nil {
			t.Fatal(err)
		}
	}
	if hardware.reads != 1 {
		t.Fatalf("the picture was read %d times", hardware.reads)
	}
	if shown.Device() != hardware || shown.Hardware() != hardware {
		t.Fatal("the picture forgot its adapter")
	}
}

func TestUnreadablePicturesSaySo(t *testing.T) {
	shown := OnDevice(small, &adapter{failure: errRead, lost: true}, func() {})
	if _, err := shown.Image(); !errors.Is(err, ErrUnreadable) || !errors.Is(err, errRead) {
		t.Fatalf("got %v", err)
	}
	if !shown.Lost() {
		t.Fatal("the lost adapter went unnoticed")
	}
}

func TestPicturesInMemoryBelongToNoAdapter(t *testing.T) {
	shown := Blank(small)
	if shown.Device() != nil || shown.Lost() || shown.Size() != small {
		t.Fatalf("got a picture of %v on %v", shown.Size(), shown.Device())
	}
	if got := brightness(t, shown); got != black {
		t.Fatalf("a blank picture has brightness %d", got)
	}
	if err := shown.Paint(fill(0xff)); !errors.Is(err, errNotPaintable) {
		t.Fatalf("got %v", err)
	}
}

func TestMemoryIsReusedForTheSameSize(t *testing.T) {
	images := &Images{}
	first, second := images.Take(small), images.Take(small)
	if first == second {
		t.Fatal("one image was given out twice")
	}
	images.Return(first)
	if images.Take(small) != first {
		t.Fatal("the returned image was not used again")
	}
	other := media.Size{Width: 32, Height: 32}
	if got := images.Take(other); got.Size != other {
		t.Fatalf("got an image of %v, want %v", got.Size, other)
	}
	images.Return(second)
	if got := images.Take(other); got.Size != other {
		t.Fatalf("an outdated image of %v came back", got.Size)
	}
}

func TestOnlyAFewUnusedImagesAreKept(t *testing.T) {
	images := &Images{}
	taken := make([]*nv12.Image, 2*mostSpareImages)
	for index := range taken {
		taken[index] = images.Take(small)
	}
	for _, image := range taken {
		images.Return(image)
	}
	if kept := len(images.spare); kept != mostSpareImages {
		t.Fatalf("%d unused images are kept, want %d", kept, mostSpareImages)
	}
}

func TestEveryPaintedCanvasKeepsItsOwnPicture(t *testing.T) {
	pool, err := NewCanvasPool(small)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Release()
	painted := map[byte]*Surface{}
	for _, shade := range []byte{0, 0xff} {
		canvas, err := pool.Take()
		if err != nil {
			t.Fatal(err)
		}
		if err := canvas.Paint(fill(shade)); err != nil {
			t.Fatal(err)
		}
		painted[shade] = canvas
	}
	if dark, bright := brightness(t, painted[0]), brightness(t, painted[0xff]); dark != black || bright != white {
		t.Fatalf("the pictures have brightness %d and %d, want %d and %d", dark, bright, black, white)
	}
	painted[0].Release()
	again, err := pool.Take()
	if err != nil {
		t.Fatal(err)
	}
	if again.image != painted[0].image {
		t.Fatal("the memory of a released canvas was not used again")
	}
}
