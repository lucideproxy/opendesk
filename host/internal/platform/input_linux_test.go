package platform_test

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/jezek/xgb/xproto"

	"github.com/lucideproxy/opendesk/host/internal/cursor"
	"github.com/lucideproxy/opendesk/host/internal/input"
	"github.com/lucideproxy/opendesk/host/internal/platform"
	"github.com/lucideproxy/opendesk/host/internal/x11"
)

func TestXvfbInputAndCursor(t *testing.T) {
	display := privateDesktop(t)
	system := platform.New()
	injector, err := system.Injector()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := injector.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := injector.MoveTo(math.NaN(), 0); err == nil {
		t.Fatal("accepted invalid motion")
	}
	if err := injector.Key("NoSuchKey", true); err == nil {
		t.Fatal("accepted unknown key")
	}
	if err := injector.MoveTo(.25, .5); err != nil {
		t.Fatal(err)
	}
	watcher, err := system.Cursor()
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	states, done := make(chan cursor.State, 4), make(chan error, 1)
	go func() {
		done <- watcher.Watch(ctx, func(state cursor.State) {
			select {
			case states <- state:
			case <-ctx.Done():
			}
		})
	}()
	next := func() cursor.State {
		t.Helper()
		select {
		case state := <-states:
			return state
		case err := <-done:
			t.Fatalf("cursor watcher ended early: %v", err)
		case <-time.After(2 * time.Second):
			t.Fatal("cursor timed out")
		}
		return cursor.State{}
	}
	first := next()
	if first.Shape == nil || first.DisplayWidth != 800 || first.X != .25 || first.Y != .5 {
		t.Fatalf("unexpected initial cursor: %+v", first)
	}
	if _, err := png.Decode(bytes.NewReader(first.Shape.PNG)); err != nil {
		t.Fatal(err)
	}
	if err := injector.MoveBy(200, -150); err != nil {
		t.Fatal(err)
	}
	if moved := next(); moved.Shape != first.Shape || moved.X != .5 || moved.Y != .25 {
		t.Fatalf("after moving: %+v", moved)
	}
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	checkKeysAndButtons(t, display, injector)
}

func checkKeysAndButtons(t *testing.T, display *x11.Display, injector input.Injector) {
	t.Helper()
	mask := []uint32{xproto.EventMaskButtonPress | xproto.EventMaskKeyPress}
	if err := xproto.ChangeWindowAttributesChecked(display.Conn, display.Root, xproto.CwEventMask, mask).Check(); err != nil {
		t.Fatal(err)
	}
	if err := xproto.SetInputFocusChecked(display.Conn, xproto.InputFocusPointerRoot, display.Root, 0).Check(); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(injector.Wheel(0, 60), injector.Wheel(-100, 40), injector.Text("a")); err != nil {
		t.Fatal(err)
	}
	display.Sync()
	var buttons, keys []byte
	for {
		event, err := display.PollForEvent()
		if err != nil {
			t.Fatal(err)
		}
		if event == nil {
			break
		}
		switch value := event.(type) {
		case xproto.ButtonPressEvent:
			buttons = append(buttons, byte(value.Detail))
		case xproto.KeyPressEvent:
			keys = append(keys, byte(value.Detail))
		}
	}
	if !slices.Equal(buttons, []byte{5, 6}) || !slices.Contains(keys, 38) {
		t.Fatalf("wheel %v, text keycodes %v", buttons, keys)
	}
	if err := errors.Join(injector.Key("ShiftLeft", true), injector.Button(input.ButtonLeft, true)); err != nil {
		t.Fatal(err)
	}
	const held = xproto.ModMaskShift | xproto.ButtonMask1
	query := func() uint16 {
		p, err := xproto.QueryPointer(display.Conn, display.Root).Reply()
		if err != nil {
			t.Fatal(err)
		}
		return p.Mask & held
	}
	if query() != held {
		t.Fatal("the modifier and button are not held")
	}
	if err := injector.Close(); err != nil {
		t.Fatal(err)
	}
	if query() != 0 {
		t.Fatal("input stayed pressed after closing")
	}
	if err := injector.MoveTo(0, 0); err == nil {
		t.Fatal("closed injector moved the pointer")
	}
}
