//go:build windows

package windows

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/cursor"
	displaywindows "github.com/lucideproxy/opendesk/host/internal/display/windows"
	"golang.org/x/sys/windows"
)

const fakeArrow = 99

type fakeWindows struct {
	at         cursorInfo
	failure    error
	unreadable []uintptr
	goneFor    int
	scale      float64
	side       int
	standard   []uintptr
}

func (f *fakeWindows) system() system {
	return system{
		display: func() (displaywindows.Display, error) {
			return displaywindows.Display{X: 100, Width: 3000, Height: 1500, Scale: cmp.Or(f.scale, 1.5)}, nil
		},
		info: func() (cursorInfo, error) { return f.at, f.failure },
		image: func(handle uintptr) (cursorImage, error) {
			if f.goneFor--; f.goneFor >= 0 || slices.Contains(f.unreadable, handle) {
				return cursorImage{}, windows.ERROR_INVALID_CURSOR_HANDLE
			}
			side := cmp.Or(f.side, 48)
			color := pixels{bgra: make([]byte, side*side*4), width: side, height: side}
			color.bgra[3] = 255
			image := cursorImage{mask: color, color: color}
			if handle == fakeArrow {
				image.hotspotX = 3
			}
			return image, nil
		},
		arrow:    func() (uintptr, error) { return fakeArrow, nil },
		standard: func(handle uintptr) bool { return slices.Contains(f.standard, handle) },
	}
}

func firstState(t *testing.T, fake *fakeWindows) (state cursor.State, err error) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		err = (&Watcher{system: fake.system()}).Watch(ctx, func(s cursor.State) {
			state = s
			cancel()
		})
	})
	return state, err
}

func TestPositionsAndWidthsFollowTheScaledDisplay(t *testing.T) {
	shown := cursorInfo{flags: cursorShowing, cursor: 1, screenX: 850, screenY: 750}
	state, err := firstState(t, &fakeWindows{at: shown})
	if err != nil {
		t.Fatal(err)
	}
	if state.X != 0.25 || state.Y != 0.5 || state.DisplayWidth != 2000 || state.Shape == nil || state.Shape.Width != 32 {
		t.Errorf("state %+v", state)
	}
}

func TestAStandardCursorMadeForALargerScaleKeepsItsSize(t *testing.T) {
	shown := cursorInfo{flags: cursorShowing, cursor: 1, screenX: 850, screenY: 750}
	for name, test := range map[string]struct {
		standard []uintptr
		points   float64
	}{
		"standard": {[]uintptr{1}, 32},
		"custom":   {nil, 64},
	} {
		state, err := firstState(t, &fakeWindows{at: shown, scale: 1, side: 64, standard: test.standard})
		if err != nil || state.Shape == nil || state.Shape.Width != test.points || state.DisplayWidth != 3000 {
			t.Errorf("%s: %+v %v", name, state, err)
		}
	}
}

func TestAHiddenOrSuppressedCursorHasNoShape(t *testing.T) {
	for name, info := range map[string]cursorInfo{
		"hidden":     {cursor: 1, screenX: 200},
		"suppressed": {flags: 2, cursor: 1, screenX: 200},
		"no handle":  {flags: cursorShowing, screenX: 200},
		"elsewhere":  {flags: cursorShowing, cursor: 1, screenX: 50},
	} {
		state, err := firstState(t, &fakeWindows{at: info})
		if err != nil || state.Shape != nil || state.DisplayWidth != 2000 {
			t.Errorf("%s: %+v %v", name, state, err)
		}
	}
}

func TestASecureDesktopHidesTheCursorWithoutEndingTheWatch(t *testing.T) {
	denied := fmt.Errorf("read the cursor: %w", windows.ERROR_ACCESS_DENIED)
	state, err := firstState(t, &fakeWindows{failure: denied})
	if err != nil || state.Shape != nil || state.DisplayWidth != 2000 {
		t.Errorf("%+v %v", state, err)
	}
}

func TestACursorThatIsGoneForAMomentIsReadAgain(t *testing.T) {
	shown := cursorInfo{flags: cursorShowing, cursor: 1, screenX: 850, screenY: 750}
	state, err := firstState(t, &fakeWindows{at: shown, goneFor: failuresUntilArrow - 1})
	if err != nil || state.Shape == nil || state.Shape.HotspotX != 0 {
		t.Errorf("%+v %v", state, err)
	}
}

func TestAnUnreadableCursorIsShownAsAnArrow(t *testing.T) {
	shown := cursorInfo{flags: cursorShowing, cursor: 1, screenX: 850, screenY: 750}
	state, err := firstState(t, &fakeWindows{at: shown, unreadable: []uintptr{1}})
	if err != nil || state.Shape == nil || state.Shape.HotspotX != 2 || state.X != 0.25 {
		t.Errorf("%+v %v", state, err)
	}
}

func TestOtherLastingFailuresEndTheWatch(t *testing.T) {
	shown := cursorInfo{flags: cursorShowing, cursor: 1, screenX: 850, screenY: 750}
	for name, fake := range map[string]*fakeWindows{
		"position": {failure: windows.ERROR_INVALID_HANDLE},
		"arrow":    {at: shown, unreadable: []uintptr{1, fakeArrow}},
	} {
		if _, err := firstState(t, fake); !errors.Is(err, cursor.ErrUnavailable) {
			t.Errorf("%s: error %v", name, err)
		}
	}
}
