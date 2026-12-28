//go:build darwin

package darwin

import (
	"errors"
	"sync"
	"testing"

	displaydarwin "github.com/lucideproxy/opendesk/host/internal/display/darwin"
	"github.com/lucideproxy/opendesk/host/internal/input"
)

func TestWithoutPermissionThereIsNoInjector(t *testing.T) {
	mac := newFakeMac()
	mac.trusted = false
	if _, err := newInjector(mac.system()); !errors.Is(err, input.ErrPermission) {
		t.Errorf("error %v", err)
	}
}

func TestLosingPermissionStopsEveryOperation(t *testing.T) {
	mac := newFakeMac()
	injector, err := newInjector(mac.system())
	must(t, err)
	must(t, injector.Key("KeyA", true))
	mac.take()
	mac.trusted = false
	for _, operation := range []struct {
		name string
		run  func() error
	}{
		{"MoveTo", func() error { return injector.MoveTo(0, 0) }},
		{"MoveBy", func() error { return injector.MoveBy(1, 1) }},
		{"Button", func() error { return injector.Button(input.ButtonLeft, true) }},
		{"Wheel", func() error { return injector.Wheel(0, 1) }},
		{"Key", func() error { return injector.Key("KeyB", true) }},
		{"Close", injector.Close},
	} {
		if err := operation.run(); !errors.Is(err, input.ErrPermission) {
			t.Errorf("%s error %v", operation.name, err)
		}
	}
}

func TestReleasesWithoutPermissionHappenOnceItReturns(t *testing.T) {
	injector, mac := newTestInjector(t)
	must(t, injector.Key("MetaLeft", true))
	must(t, injector.Button(input.ButtonLeft, true))
	mac.take()
	mac.trusted = false
	for range 2 {
		if err := injector.Button(input.ButtonLeft, false); !errors.Is(err, input.ErrPermission) {
			t.Errorf("button error %v", err)
		}
		if err := injector.Key("MetaLeft", false); !errors.Is(err, input.ErrPermission) {
			t.Errorf("key error %v", err)
		}
	}
	if posted := mac.take(); len(posted) != 0 {
		t.Fatalf("posted %+v without permission", posted)
	}

	mac.trusted = true
	must(t, injector.MoveTo(0.5, 0.5))
	posted := mac.take()
	if len(posted) != 3 || posted[0].kind != leftUp || posted[1].keyCode != 55 || posted[1].flags != 0 {
		t.Fatalf("released as %+v", posted)
	}
	if posted[2].kind != mouseMoved || posted[2].flags != 0 {
		t.Errorf("moved as %+v", posted[2])
	}
	must(t, injector.Key("KeyQ", true))
	if pressed := only(t, mac); pressed.keyCode != 12 || pressed.flags != 0 {
		t.Errorf("pressed as %+v", pressed)
	}
}

func TestCloseReleasesEverythingHeld(t *testing.T) {
	mac := newFakeMac()
	injector, err := newInjector(mac.system())
	must(t, err)
	must(t, injector.Key("MetaLeft", true))
	must(t, injector.Key("ShiftLeft", true))
	must(t, injector.Key("Digit4", true))
	must(t, injector.Key("AudioVolumeUp", true))
	must(t, injector.Button(input.ButtonLeft, true))
	must(t, injector.Button(input.ButtonBack, true))
	mac.take()

	must(t, injector.Close())
	posted := mac.take()
	if len(posted) != 6 {
		t.Fatalf("close posted %d events: %+v", len(posted), posted)
	}
	if posted[0].kind != leftUp || posted[1].kind != otherUp || posted[1].button != 3 {
		t.Errorf("buttons released as %+v", posted[:2])
	}
	if posted[2].media != 0x00000b00 {
		t.Errorf("volume key released as %+v", posted[2])
	}
	if posted[3].keyCode != 21 || int(posted[3].kind) != keyUp {
		t.Errorf("digit released as %+v", posted[3])
	}
	if posted[4].keyCode != 56 || posted[4].flags != command|leftCommand {
		t.Errorf("shift released as %+v", posted[4])
	}
	if posted[5].keyCode != 55 || posted[5].flags != 0 {
		t.Errorf("command released as %+v", posted[5])
	}

	must(t, injector.Close())
	if err := injector.Key("KeyA", true); !errors.Is(err, errClosed) {
		t.Errorf("key after close: %v", err)
	}
	if len(mac.take()) != 0 {
		t.Error("a closed injector posted events")
	}
}

func TestConcurrentUseIsSafe(t *testing.T) {
	injector, _ := newTestInjector(t)
	var group sync.WaitGroup
	for _, operation := range []func() error{
		func() error { return injector.MoveBy(1, 1) },
		func() error { return injector.Key("ShiftLeft", true) },
		func() error { return injector.Button(input.ButtonLeft, true) },
		func() error { return injector.Wheel(0, 3) },
	} {
		group.Go(func() {
			for range 100 {
				if err := operation(); err != nil {
					t.Error(err)
				}
			}
		})
	}
	group.Wait()
}

func TestTheRealDisplayAndCursorAreReadable(t *testing.T) {
	mac := macSystem(displaydarwin.NewShared())
	screen, err := mac.sharedDisplay()
	if err != nil {
		t.Fatal(err)
	}
	if screen.scale < 1 || screen.width < 1 || screen.height < 1 {
		t.Errorf("display %+v", screen)
	}
	if _, err := mac.cursor(); err != nil {
		t.Error(err)
	}
	if mac.doubleClickInterval <= 0 {
		t.Errorf("double click interval %v", mac.doubleClickInterval)
	}
}
