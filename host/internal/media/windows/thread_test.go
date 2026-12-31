//go:build windows

package windows

import (
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/media/capture"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
)

var getProcessInformation = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessInformation")

func priority(t *testing.T) uint32 {
	t.Helper()
	class, err := windows.GetPriorityClass(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	return class
}

func throttling() (throttlingState, bool) {
	state := throttlingState{version: throttlingVersion}
	known, _, _ := getProcessInformation.Call(uintptr(windows.CurrentProcess()), powerThrottling,
		uintptr(unsafe.Pointer(&state)), unsafe.Sizeof(state))
	return state, known != 0
}

func TestTheProcessIsFasterOnlyWhileItStreams(t *testing.T) {
	usual := priority(t)
	release := boost.Acquire()
	if got := priority(t); got != windows.ABOVE_NORMAL_PRIORITY_CLASS {
		t.Errorf("the priority is %#x while streaming", got)
	}
	state, known := throttling()
	if known && (state.controlled&limitsSpeed == 0 || state.limited != 0) {
		t.Errorf("Windows may still slow the process down: %+v", state)
	}
	release()
	if got := priority(t); got != usual {
		t.Errorf("the priority stayed at %#x, want %#x", got, usual)
	}
	if state, known := throttling(); known && state.controlled != 0 {
		t.Errorf("the power settings stayed changed: %+v", state)
	}
	if !known {
		t.Log("this version of Windows does not tell how it saves power")
	}
}

func TestTheCaptureThreadReturnsToItsDesktop(t *testing.T) {
	mediatest.RequireLiveScreen(t)
	system := &desktop{}
	leave, err := system.Enter()
	if err != nil {
		t.Fatal(err)
	}
	thread := uintptr(windows.GetCurrentThreadId())
	before, _, _ := getThreadDesktop.Call(thread)
	for range 2 {
		if err := system.attach(); err != nil {
			t.Fatal(err)
		}
	}
	if during, _, _ := getThreadDesktop.Call(thread); during != system.attached || during == 0 {
		t.Errorf("the thread uses desktop %#x, want %#x", during, system.attached)
	}
	shown, err := system.Display()
	if err != nil {
		t.Fatal(err)
	}
	if shown.Name == "" || shown.Size.Width <= 0 || shown.Size.Height <= 0 {
		t.Errorf("got the display %+v", shown)
	}
	leave()
	if after, _, _ := getThreadDesktop.Call(thread); after != before {
		t.Errorf("the thread stayed on desktop %#x, want %#x", after, before)
	}
}

func TestTheDesktopCanBeCopiedOrSaysWhyNot(t *testing.T) {
	mediatest.RequireLiveScreen(t)
	system := &desktop{}
	leave, err := system.Enter()
	if err != nil {
		t.Fatal(err)
	}
	defer leave()
	shown, err := system.Display()
	if err != nil {
		t.Fatal(err)
	}
	var grabber capture.Grabber
	if grabber, err = system.Copy(shown, true); err != nil {
		t.Fatal(err)
	}
	defer grabber.Close()
	if grabber.Size() != shown.Size {
		t.Fatalf("the copy is %v, want %v", grabber.Size(), shown.Size)
	}
	_, changed, err := grabber.Next(time.Second)
	if err != nil && runsUnderWine() {
		t.Skipf("this copy of Wine shows no screen: %v", err)
	}
	if err != nil || !changed {
		t.Fatalf("changed is %v and the error %v", changed, err)
	}
}

func TestCaptureTimesComeFromTheSystemCounter(t *testing.T) {
	clock := newCounter()
	cases := map[string]struct{ age, want time.Duration }{
		"now":         {0, 0},
		"a frame ago": {100 * time.Millisecond, 100 * time.Millisecond},
		"long ago":    {10 * time.Second, 0},
		"later":       {-100 * time.Millisecond, 0},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			ticks := clock.now() - int64(test.age.Seconds()*float64(clock.perSecond))
			age := time.Since(clock.timeOf(ticks))
			if difference := age - test.want; difference < 0 || difference > 20*time.Millisecond {
				t.Fatalf("a picture from %v ago is %v old", test.age, age)
			}
		})
	}
}
