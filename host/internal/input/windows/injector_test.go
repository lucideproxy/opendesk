//go:build windows

package windows

import (
	"errors"
	"math"
	"slices"
	"testing"
	"time"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/input"
)

type fakeWindows struct {
	screen  area
	desk    area
	at      point
	swap    bool
	refuse  bool
	now     time.Time
	sent    []rawInput
	placed  []point
	failure error

	mouse     bool
	keys      mouseKeys
	keysSet   []mouseKeys
	keysError error
	pointer   pointerKeeper
}

func newFake() *fakeWindows {
	return &fakeWindows{
		screen: area{0, 0, 2560, 1440}, desk: area{-1920, -200, 6400, 1640},
		at: point{100, 100}, now: time.Unix(1_000_000, 0), mouse: true,
	}
}

func (f *fakeWindows) system() system {
	return system{
		display: func() (area, error) { return f.screen, nil },
		desktop: func() area { return f.desk },
		cursor:  func() (point, error) { return f.at, f.failure },
		setCursor: func(to point) error {
			f.placed, f.at = append(f.placed, to), to
			return nil
		},
		swapped: func() bool { return f.swap },
		send: func(events []rawInput) (int, error) {
			if f.refuse {
				return 0, errors.New("access denied")
			}
			f.sent = append(f.sent, events...)
			return len(events), nil
		},
		now: func() time.Time { return f.now },

		mousePresent: func() bool { return f.mouse },
		mouseKeys:    func() (mouseKeys, error) { return f.keys, f.keysError },
		setMouseKeys: func(wanted mouseKeys) error {
			if f.keysError != nil {
				return f.keysError
			}
			f.keys, f.keysSet = wanted, append(f.keysSet, wanted)
			return nil
		},
		pointer: &f.pointer,
	}
}

func (f *fakeWindows) take() []rawInput {
	sent := f.sent
	f.sent = nil
	return sent
}

func keyOf(event rawInput) keyboardInput {
	return (*rawKeyboardInput)(unsafe.Pointer(&event)).keyboard
}

func flagsOf(events []rawInput) []uint32 {
	var flags []uint32
	for _, event := range events {
		if event.kind == inputMouse {
			flags = append(flags, event.mouse.flags)
		} else {
			flags = append(flags, keyOf(event).flags)
		}
	}
	return flags
}

func expectFlags(t *testing.T, f *fakeWindows, want ...uint32) {
	t.Helper()
	if got := flagsOf(f.take()); !slices.Equal(got, want) {
		t.Errorf("sent %#x, want %#x", got, want)
	}
}

func TestStructuresMatchTheWindowsLayout(t *testing.T) {
	var mouse mouseInput
	var keyboard keyboardInput
	for name, check := range map[string]struct{ got, want uintptr }{
		"INPUT":                  {unsafe.Sizeof(rawInput{}), 40},
		"INPUT with a keyboard":  {unsafe.Sizeof(rawKeyboardInput{}), 40},
		"INPUT.mi":               {unsafe.Offsetof(rawInput{}.mouse), 8},
		"INPUT.ki":               {unsafe.Offsetof(rawKeyboardInput{}.keyboard), 8},
		"MOUSEINPUT":             {unsafe.Sizeof(mouse), 32},
		"MOUSEINPUT.dwExtraInfo": {unsafe.Offsetof(mouse.extra), 24},
		"KEYBDINPUT":             {unsafe.Sizeof(keyboard), 24},
		"KEYBDINPUT.dwFlags":     {unsafe.Offsetof(keyboard.flags), 4},
		"MOUSEKEYS":              {unsafe.Sizeof(mouseKeys{}), 28},
	} {
		if check.got != check.want {
			t.Errorf("%s is %d, want %d", name, check.got, check.want)
		}
	}
}

func TestAbsoluteCoordinatesSurviveEitherWayWindowsScalesThem(t *testing.T) {
	for _, side := range []int{640, 1366, 1920, 2560, 3840, 6400, 7680, 16384, 32767} {
		for pixel := range side {
			n := int64(normalize(pixel-300, -300, side))
			if truncated := n * int64(side) >> 16; int(truncated) != pixel {
				t.Fatalf("side %d: pixel %d truncates to %d", side, pixel, truncated)
			}
			if rounded := math.Round(float64(n) * float64(side-1) / 65535); int(rounded) != pixel {
				t.Fatalf("side %d: pixel %d rounds to %v", side, pixel, rounded)
			}
		}
	}
}

func TestMoveToSpansTheSharedDisplayWithinTheDesktop(t *testing.T) {
	f := newFake()
	i := newInjector(f.system())
	for _, test := range []struct{ x, y, pixelX, pixelY float64 }{
		{0, 0, 0, 0}, {1, 1, 2559, 1439}, {0.5, 0.5, 1280, 720}, {-4, 9, 0, 1439},
	} {
		must(t, i.MoveTo(test.x, test.y))
		event := f.take()[0].mouse
		x := int(int64(event.dx)*int64(f.desk.width)>>16) + f.desk.x
		y := int(int64(event.dy)*int64(f.desk.height)>>16) + f.desk.y
		if x != int(test.pixelX) || y != int(test.pixelY) || event.flags != mouseMove|mouseAbsolute|mouseVirtualDesk {
			t.Errorf("%v,%v lands on %d,%d flags %#x", test.x, test.y, x, y, event.flags)
		}
	}
	if err := i.MoveTo(math.NaN(), 0); err == nil {
		t.Error("accepted a position that is not a number")
	}
}

func TestAPointerElsewhereStartsFromTheMiddle(t *testing.T) {
	for name, act := range map[string]func(*Injector) error{
		"move":   func(i *Injector) error { return i.MoveBy(1, 1) },
		"button": func(i *Injector) error { return i.Button(input.ButtonLeft, true) },
		"wheel":  func(i *Injector) error { return i.Wheel(0, 100) },
	} {
		f := newFake()
		f.at = point{-500, 100}
		must(t, act(newInjector(f.system())))
		if len(f.placed) == 0 || f.placed[0] != f.screen.center() {
			t.Errorf("%s: placed %v", name, f.placed)
		}
	}
}

func TestARelativeMoveOverTheEdgeIsBroughtBack(t *testing.T) {
	f := newFake()
	i := newInjector(f.system())
	must(t, i.MoveBy(5, 0))
	f.at = point{2600, 50}
	f.now = f.now.Add(cursorSettle / 2)
	must(t, i.MoveBy(5, 0))
	if len(f.placed) == 0 || f.placed[0] != (point{2559, 50}) {
		t.Errorf("placed %v", f.placed)
	}
}

func TestAClickRightAfterAMoveDoesNotTrustAStalePosition(t *testing.T) {
	f := newFake()
	f.at = point{-500, 100}
	i := newInjector(f.system())
	must(t, i.MoveTo(0.5, 0.5))
	must(t, i.Button(input.ButtonLeft, true))
	if len(f.placed) != 0 {
		t.Errorf("placed %v", f.placed)
	}
}

func TestButtonsFollowTheSwapSettingAndReleaseWhatTheyPressed(t *testing.T) {
	f := newFake()
	f.swap = true
	i := newInjector(f.system())
	must(t, i.Button(input.ButtonLeft, true))
	must(t, i.Button(input.ButtonLeft, true))
	f.swap = false
	must(t, i.Button(input.ButtonLeft, false))
	must(t, i.Button(input.ButtonLeft, false))
	expectFlags(t, f, mouseRightDown, mouseRightUp)

	must(t, i.Button(input.ButtonForward, true))
	if event := f.take()[0].mouse; event.flags != mouseXDown || event.data != xButtonForward {
		t.Errorf("forward %+v", event)
	}
	if err := i.Button(input.Button(9), true); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("unknown button: %v", err)
	}
}

func TestSlowScrollingAddsUp(t *testing.T) {
	f := newFake()
	i := newInjector(f.system())
	var vertical, horizontal int32
	for range 200 {
		must(t, i.Wheel(-0.25, 0.5))
	}
	for _, event := range f.take() {
		switch event.mouse.flags {
		case mouseWheel:
			vertical += int32(event.mouse.data)
		case mouseHWheel:
			horizontal += int32(event.mouse.data)
		}
	}
	if vertical < -120 || vertical > -119 || horizontal < -60 || horizontal > -59 {
		t.Errorf("100 pixels down and 50 left became %d and %d units", vertical, horizontal)
	}
	for _, delta := range []float64{math.NaN(), math.Inf(1)} {
		if err := i.Wheel(0, delta); err == nil {
			t.Error("accepted", delta)
		}
	}
	must(t, i.Wheel(0, -1e9))
	if data := f.take()[0].mouse.data; int32(data) != math.MaxInt16 {
		t.Errorf("a huge scroll became %d", int32(data))
	}
}

func TestKeysRepeatReleaseOnceAndRefuseUnknownCodes(t *testing.T) {
	f := newFake()
	i := newInjector(f.system())
	must(t, i.Key("ArrowLeft", true))
	must(t, i.Key("ArrowLeft", true))
	must(t, i.Key("ArrowLeft", false))
	must(t, i.Key("ArrowLeft", false))
	down := uint32(keyScanCode | keyExtended)
	expectFlags(t, f, down, down, down|keyRelease)
	if err := i.Key("Fn", true); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Fn: %v", err)
	}
}

func TestEveryCodeTheViewerMaySendHasAKeystroke(t *testing.T) {
	for _, code := range []string{
		"KeyA", "KeyZ", "Digit0", "Digit9", "Backquote", "Minus", "Equal", "BracketLeft", "BracketRight",
		"Backslash", "Semicolon", "Quote", "Comma", "Period", "Slash", "IntlBackslash", "IntlRo", "IntlYen",
		"KanaMode", "Lang1", "Lang2", "Convert", "NonConvert", "Enter", "Tab", "Space", "Backspace", "Escape",
		"CapsLock", "ContextMenu", "ShiftLeft", "ShiftRight", "ControlLeft", "ControlRight", "AltLeft",
		"AltRight", "MetaLeft", "MetaRight", "Insert", "Help", "Delete", "Home", "End", "PageUp", "PageDown",
		"ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "F1", "F12", "F13", "F20", "F24", "PrintScreen",
		"ScrollLock", "Pause", "NumLock", "NumpadClear", "Numpad0", "Numpad9", "NumpadDecimal", "NumpadComma",
		"NumpadAdd", "NumpadSubtract", "NumpadMultiply", "NumpadDivide", "NumpadEqual", "NumpadEnter",
		"AudioVolumeUp", "AudioVolumeDown", "AudioVolumeMute", "MediaPlayPause", "MediaTrackNext",
		"MediaTrackPrevious", "MediaStop", "BrowserBack", "BrowserForward", "BrowserRefresh", "BrowserHome",
	} {
		if _, known := keystrokes[code]; !known {
			t.Error("no keystroke for", code)
		}
	}
}

func TestRefusedInputIsAnErrorThatPasses(t *testing.T) {
	f := newFake()
	i := newInjector(f.system())
	must(t, i.Key("ShiftLeft", true))
	must(t, i.Button(input.ButtonLeft, true))
	f.take()
	f.refuse = true
	for _, err := range []error{
		i.Key("ShiftLeft", false), i.Button(input.ButtonLeft, false),
		i.Key("KeyA", true), i.MoveTo(0, 0), i.Text("a"), i.Wheel(0, 100),
	} {
		if !errors.Is(err, errRefused) || errors.Is(err, input.ErrPermission) {
			t.Errorf("error %v", err)
		}
	}
	f.refuse = false
	must(t, i.Key("KeyB", true))
	shift, button := uint32(keyScanCode|keyRelease), uint32(mouseLeftUp)
	expectFlags(t, f, shift, button, keyScanCode)
}

func TestClosingReleasesButtonsThenKeysAndEndsInput(t *testing.T) {
	f := newFake()
	i := newInjector(f.system())
	must(t, i.Key("ControlLeft", true))
	must(t, i.Button(input.ButtonLeft, true))
	must(t, i.Key("KeyA", true))
	f.take()
	must(t, i.Close())
	released := f.take()
	if len(released) != 3 || released[0].mouse.flags != mouseLeftUp ||
		keyOf(released[1]).scanCode != 0x1e || keyOf(released[2]).scanCode != 0x1d {
		t.Errorf("released %#x", flagsOf(released))
	}
	must(t, i.Close())
	if err := i.Key("KeyA", true); !errors.Is(err, errClosed) {
		t.Errorf("after closing: %v", err)
	}
}

func TestClosingLeavesCapsLockAsItWas(t *testing.T) {
	for _, test := range []struct {
		name string
		keys []bool
		want []uint32
	}{
		{"never pressed", nil, nil},
		{"pressed once", []bool{true, false}, []uint32{keyScanCode, keyScanCode | keyRelease}},
		{"pressed twice", []bool{true, false, true, false}, nil},
		{"held down", []bool{true, true, true, false}, []uint32{keyScanCode, keyScanCode | keyRelease}},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFake()
			i := newInjector(f.system())
			for _, down := range test.keys {
				must(t, i.Key("CapsLock", down))
			}
			f.take()
			must(t, i.Close())
			must(t, i.Close())
			expectFlags(t, f, test.want...)
		})
	}
}

func TestTextIsSentAsUnitsWithRealEnterAndTab(t *testing.T) {
	var got []uint16
	for _, event := range typed("a😀\r\n\t") {
		if key := keyOf(event); key.flags&keyRelease == 0 {
			got = append(got, key.scanCode)
		}
	}
	if want := []uint16{'a', 0xd83d, 0xde00, 0x1c, 0x0f}; !slices.Equal(got, want) {
		t.Errorf("typed %#x", got)
	}
}

func TestAPCWithoutAMouseGetsMouseKeysUntilControlEnds(t *testing.T) {
	f := newFake()
	f.mouse = false
	before := mouseKeys{size: 28, flags: mouseKeysReplaceNumbers | 0x10, maxSpeed: 80, timeToMaxSpeed: 1000}
	f.keys = before
	first := newInjector(f.system())
	if f.keys.flags != mouseKeysOn|mouseKeysAvailable|0x10 ||
		f.keys.maxSpeed != mouseKeysMaxSpeed || f.keys.timeToMaxSpeed != mouseKeysTimeToMaxSpeed {
		t.Fatalf("set %+v", f.keys)
	}
	second := newInjector(f.system())
	must(t, first.Close())
	must(t, first.Close())
	if f.keys.flags&mouseKeysOn == 0 {
		t.Fatal("turned off while someone else still controls")
	}
	must(t, second.Close())
	if f.keys != before || len(f.keysSet) != 2 {
		t.Errorf("left %+v after %d changes", f.keys, len(f.keysSet))
	}
}

func TestMouseKeysAreLeftAlone(t *testing.T) {
	for name, prepare := range map[string]func(*fakeWindows){
		"with a mouse":    func(f *fakeWindows) {},
		"already on":      func(f *fakeWindows) { f.mouse, f.keys.flags = false, mouseKeysOn },
		"when unreadable": func(f *fakeWindows) { f.mouse, f.keysError = false, errors.New("no") },
	} {
		f := newFake()
		prepare(f)
		i := newInjector(f.system())
		must(t, i.Key("KeyA", true))
		must(t, i.Close())
		if len(f.keysSet) != 0 {
			t.Errorf("%s: set %+v", name, f.keysSet)
		}
	}
}

func TestAFailedRestoreIsTriedAgainByTheNextController(t *testing.T) {
	f := newFake()
	f.mouse = false
	first := newInjector(f.system())
	f.keysError = errors.New("locked")
	if err := first.Close(); err == nil {
		t.Error("the failure was not reported")
	}
	f.keysError = nil
	must(t, newInjector(f.system()).Close())
	if f.keys.flags != 0 {
		t.Errorf("left %+v", f.keys)
	}
}
