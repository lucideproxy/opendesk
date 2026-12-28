//go:build darwin

package darwin

import (
	"bytes"
	"context"
	"image/png"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/cursor"
	"github.com/lucideproxy/opendesk/host/internal/cursor/shapes"
	displaydarwin "github.com/lucideproxy/opendesk/host/internal/display/darwin"
)

func TestTheRealCursorIsReadable(t *testing.T) {
	l := shapes.NewLook()
	if err := readLook(l); err != nil {
		t.Fatal(err)
	}
	shape, err := shapes.Encode(l, scalePixels)
	if err != nil {
		t.Fatal(err)
	}
	picture, err := png.Decode(bytes.NewReader(shape.PNG))
	if err != nil {
		t.Fatal(err)
	}
	size := picture.Bounds().Size()
	if float64(size.X) > 2*shape.Width || float64(size.Y) > 2*shape.Height || size.X < 1 || size.Y < 1 {
		t.Errorf("%v pixels for %vx%v points", size, shape.Width, shape.Height)
	}
	if shape.HotspotX > shape.Width || shape.HotspotY > shape.Height {
		t.Errorf("hotspot %v,%v outside %vx%v", shape.HotspotX, shape.HotspotY, shape.Width, shape.Height)
	}
}

func TestWatchingTheRealCursorDeliversItsState(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	delivered := 0
	if err := New(displaydarwin.NewShared()).Watch(ctx, func(state cursor.State) {
		delivered++
		if state.X < 0 || state.X > 1 || state.Y < 0 || state.Y > 1 {
			t.Errorf("state %+v", state)
		}
		cancel()
	}); err != nil {
		t.Fatal(err)
	}
	if delivered != 1 {
		t.Errorf("delivered %d states", delivered)
	}
}
