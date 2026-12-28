//go:build windows

package windows

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/input"
	"golang.org/x/sys/windows"
)

var (
	registerClass       = user32.NewProc("RegisterClassExW")
	createWindow        = user32.NewProc("CreateWindowExW")
	destroyWindow       = user32.NewProc("DestroyWindow")
	defWindowProc       = user32.NewProc("DefWindowProcW")
	peekMessage         = user32.NewProc("PeekMessageW")
	translateMessage    = user32.NewProc("TranslateMessage")
	dispatchMessage     = user32.NewProc("DispatchMessageW")
	setForegroundWindow = user32.NewProc("SetForegroundWindow")
	setFocus            = user32.NewProc("SetFocus")
	getRawInputData     = user32.NewProc("GetRawInputData")
	registerRawDevices  = user32.NewProc("RegisterRawInputDevices")
)

const liveVariable = "OPENDESK_LIVE_INPUT"

const (
	wmInput       = 0x00ff
	wmKeyDown     = 0x0100
	wmKeyUp       = 0x0101
	wmChar        = 0x0102
	wmSysKeyDown  = 0x0104
	wmSysKeyUp    = 0x0105
	wmMouseMove   = 0x0200
	wmLeftDown    = 0x0201
	wmLeftUp      = 0x0202
	wmRightDown   = 0x0204
	wmRightUp     = 0x0205
	wmMiddleDown  = 0x0207
	wmMiddleUp    = 0x0208
	wmWheel       = 0x020a
	wmXDown       = 0x020b
	wmXUp         = 0x020c
	wmHWheel      = 0x020e
	popupVisible  = 0x90000000
	topmost       = 0x00000008
	removeMessage = 1
)

type windowClass struct {
	size                               uint32
	style                              uint32
	procedure                          uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
	smallIcon                          uintptr
}

type message struct {
	window  uintptr
	id      uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	at      point
	private uint32
}

type rawMotion struct {
	flags  uint16
	dx, dy int32
}

type recording struct {
	messages []message
	motions  []rawMotion
}

var record recording

func procedure(window, id, wParam, lParam uintptr) uintptr {
	switch {
	case id == wmInput:
		var data struct {
			kind, size      uint32
			device, wParam  uintptr
			flags, _        uint16
			buttons         uint32
			raw             uint32
			lastX, lastY    int32
			extraInfo, more uint32
		}
		size := uint32(unsafe.Sizeof(data))
		header := unsafe.Sizeof(data.kind)*2 + unsafe.Sizeof(data.device)*2
		_, _, _ = getRawInputData.Call(lParam, 0x10000003, uintptr(unsafe.Pointer(&data)),
			uintptr(unsafe.Pointer(&size)), header)
		if data.kind == 0 {
			record.motions = append(record.motions, rawMotion{data.flags, data.lastX, data.lastY})
		}
	case id >= wmKeyDown && id <= wmSysKeyUp+1, id >= wmMouseMove && id <= wmHWheel:
		record.messages = append(record.messages, message{id: uint32(id), wParam: wParam, lParam: lParam})
	}
	result, _, _ := defWindowProc.Call(window, id, wParam, lParam)
	return result
}

var className = windows.StringToUTF16Ptr("opendesk-input-test")

var registered bool

func pump() {
	deadline := time.Now().Add(60 * time.Millisecond)
	for time.Now().Before(deadline) {
		var next message
		if found, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&next)), 0, 0, 0, removeMessage); found == 0 {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		_, _, _ = translateMessage.Call(uintptr(unsafe.Pointer(&next)))
		_, _, _ = dispatchMessage.Call(uintptr(unsafe.Pointer(&next)))
	}
}

func openWindow(t *testing.T) *Injector {
	t.Helper()
	if os.Getenv(liveVariable) == "" {
		t.Skipf("set %s=1 to press real keys and move the real mouse", liveVariable)
	}
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	if !registered {
		class := windowClass{
			size: uint32(unsafe.Sizeof(windowClass{})), procedure: windows.NewCallback(procedure), className: className,
		}
		if atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
			t.Fatal(err)
		}
		registered = true
	}
	injector, err := New()
	if err != nil {
		t.Fatal(err)
	}
	screen := virtualDesktop()
	window, _, err := createWindow.Call(topmost, uintptr(unsafe.Pointer(className)), 0, popupVisible,
		uintptr(screen.x), uintptr(screen.y), uintptr(screen.width), uintptr(screen.height), 0, 0, 0, 0)
	if window == 0 {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := injector.Close(); err != nil {
			t.Error(err)
		}
		pump()
		_, _, _ = destroyWindow.Call(window)
	})
	_, _, _ = setForegroundWindow.Call(window)
	_, _, _ = setFocus.Call(window)
	devices := struct {
		page, usage uint16
		flags       uint32
		target      uintptr
	}{1, 2, 0, window}
	if done, _, err := registerRawDevices.Call(uintptr(unsafe.Pointer(&devices)), 1, unsafe.Sizeof(devices)); done == 0 {
		t.Fatal(err)
	}
	pump()
	record = recording{}
	return injector
}

func received(ids ...uint32) []message {
	pump()
	var found []message
	for _, m := range record.messages {
		for _, id := range ids {
			if m.id == id {
				found = append(found, m)
			}
		}
	}
	record.messages = nil
	return found
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func describe(messages []message) string {
	var described []string
	for _, m := range messages {
		described = append(described, fmt.Sprintf("%04x/%x", m.id, m.wParam))
	}
	return strings.Join(described, " ")
}

func TestEveryKeyReachesAWindowWithItsOwnCodes(t *testing.T) {
	i := openWindow(t)
	for code, stroke := range keystrokes {
		must(t, i.Key(code, true))
		must(t, i.Key(code, false))
		got := received(wmKeyDown, wmKeyUp, wmSysKeyDown, wmSysKeyUp)
		if len(got) != 2 {
			t.Errorf("%s: %s", code, describe(got))
			continue
		}
		for _, m := range got {
			scanCode, extended := uint16(m.lParam>>16&0xff), m.lParam>>24&1 == 1
			if stroke.scanCode != 0 && (scanCode != stroke.scanCode || extended != stroke.extended) {
				t.Errorf("%s: scan code %#x extended %t", code, scanCode, extended)
			}
			if stroke.virtualKey != 0 && uint16(m.wParam) != stroke.virtualKey {
				t.Errorf("%s: virtual key %#x", code, m.wParam)
			}
		}
	}
}

func TestLettersTakeTheirCharacterFromTheLayout(t *testing.T) {
	i := openWindow(t)
	for _, step := range []struct {
		code string
		down bool
	}{{"ShiftLeft", true}, {"KeyA", true}, {"KeyA", true}, {"KeyA", false}, {"ShiftLeft", false}} {
		must(t, i.Key(step.code, step.down))
	}
	if got := describe(received(wmChar)); got != "0102/41 0102/41" {
		t.Errorf("characters %s", got)
	}
}

func TestTextArrivesAsCharactersAndRealKeys(t *testing.T) {
	i := openWindow(t)
	must(t, i.Text("é€😀\r\n\t"))
	var units []uint16
	for _, m := range received(wmChar) {
		units = append(units, uint16(m.wParam))
	}
	if got := string(utf16.Decode(units)); got != "é€😀\r\t" {
		t.Errorf("typed %q", got)
	}
}

func TestAbsoluteMovesLandOnTheExactPixel(t *testing.T) {
	i := openWindow(t)
	screen, err := sharedDisplay()
	must(t, err)
	for _, fraction := range []float64{0, 0.1, 0.25, 0.333, 0.5, 0.75, 0.999, 1} {
		must(t, i.MoveTo(fraction, 1-fraction))
		pump()
		at, err := cursorPosition()
		must(t, err)
		if want := screen.at(fraction, 1-fraction); at != want {
			t.Errorf("%v: at %v, want %v", fraction, at, want)
		}
	}
	for x := 0; x < screen.width; x += 7 {
		must(t, i.MoveTo(float64(x)/float64(screen.width), 0))
		at, err := cursorPosition()
		must(t, err)
		if int(at.x) != screen.x+x {
			t.Fatalf("asked for column %d, got %d", x, at.x)
		}
	}
}

func TestRelativeMovesAreSeenAsRawMotionAndStayOnTheDisplay(t *testing.T) {
	i := openWindow(t)
	screen, err := sharedDisplay()
	must(t, err)
	must(t, i.MoveTo(0.5, 0.5))
	pump()
	record = recording{}
	must(t, i.MoveBy(3, -2))
	pump()
	if len(record.motions) != 1 || record.motions[0].flags&1 != 0 {
		t.Fatalf("raw motions %+v", record.motions)
	}
	if motion := record.motions[0]; math.Signbit(float64(motion.dx)) || !math.Signbit(float64(motion.dy)) {
		t.Errorf("raw motion %+v", motion)
	}
	must(t, i.MoveBy(100000, 100000))
	at, err := cursorPosition()
	must(t, err)
	if !screen.contains(at) {
		t.Errorf("left the display at %v", at)
	}
}

func TestButtonsAndWheelsReachAWindow(t *testing.T) {
	i := openWindow(t)
	must(t, i.MoveTo(0.5, 0.5))
	pump()
	record = recording{}
	for _, button := range []input.Button{
		input.ButtonLeft, input.ButtonMiddle, input.ButtonRight, input.ButtonBack, input.ButtonForward,
	} {
		must(t, i.Button(button, true))
		must(t, i.Button(button, false))
	}
	got := describe(received(wmLeftDown, wmLeftUp, wmMiddleDown, wmMiddleUp, wmRightDown, wmRightUp, wmXDown, wmXUp))
	want := "0201/1 0202/0 0207/10 0208/0 0204/2 0205/0 020b/10020 020c/10000 020b/20040 020c/20000"
	if got != want {
		t.Errorf("buttons %s", got)
	}
	must(t, i.Wheel(50, 100))
	if got := describe(received(wmWheel, wmHWheel)); got != "020a/ff880000 020e/3c0000" {
		t.Errorf("wheel %s", got)
	}
}

func TestClosingReleasesWhatIsHeld(t *testing.T) {
	i := openWindow(t)
	must(t, i.MoveTo(0.5, 0.5))
	must(t, i.Key("ShiftLeft", true))
	must(t, i.Button(input.ButtonLeft, true))
	pump()
	record = recording{}
	must(t, i.Close())
	if got := describe(received(wmLeftUp, wmKeyUp)); got != "0202/4 0101/10" {
		t.Errorf("released %s", got)
	}
}

func TestMouseKeysCanBeRead(t *testing.T) {
	current, err := readMouseKeys()
	if err != nil {
		t.Skip(err)
	}
	t.Logf("mouse present %t, %+v", windowsSystem().mousePresent(), current)
	t.Log(writeMouseKeys(current))
}
