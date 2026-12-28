//go:build windows

package windows

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

const secondProcess = "OPENDESK_TRAY_SECOND_PROCESS"

func runAsSecondProcess() (code int) {
	if ShowRunning() {
		return 0
	}
	return 3
}

func startSecondProcess(t *testing.T) (code int) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	second := exec.CommandContext(t.Context(), "./windows.test.exe")
	second.Dir, second.Env = filepath.Dir(executable), append(os.Environ(), secondProcess+"=1")
	output, err := second.CombinedOutput()
	if second.ProcessState == nil {
		t.Fatalf("start a second process: %v", err)
	}
	if text := strings.TrimSpace(string(output)); text != "" {
		t.Errorf("the second process says %s", text)
	}
	return second.ProcessState.ExitCode()
}

func TestOpeningTheAppAgainShowsTheRunningOne(t *testing.T) {
	a := open(t, true, readyState)
	a.expectVisible(mainTitle, false)
	if code := startSecondProcess(t); code != 0 {
		t.Fatalf("the second process ended with %d", code)
	}
	a.expectVisible(mainTitle, true)
	call(postMessage, a.home(), wmClose, 0, 0)
	a.expectVisible(mainTitle, false)
}

func TestNothingIsShownWhenTheAppDoesntRun(t *testing.T) {
	if code := startSecondProcess(t); code != 3 {
		t.Errorf("the second process ended with %d", code)
	}
}

func TestTheInstallerQuitsTheAppThroughItsHiddenWindow(t *testing.T) {
	a := open(t, false, readyState)
	found := call(findWindow, uintptr(unsafe.Pointer(wide(WindowClass))), 0)
	if found != a.host || isVisible(found) {
		t.Errorf("found window %#x, visible %t", found, isVisible(found))
	}
	call(sendMessage, found, wmClose, 0, 0)
	a.Expect(t, "quit")
	if !windows.IsWindow(windows.HWND(found)) {
		t.Error("closing the hidden window destroys it before the app has quit")
	}
}

func TestSigningOutStopsTheHostBeforeTheProcessEnds(t *testing.T) {
	a := open(t, false, readyState)
	stopped := false
	a.visit(func() { a.tray.effects.Actions.Stop = func() { stopped = true } })
	if call(sendMessage, a.host, wmQueryEndSession, 0, 0) == 0 {
		t.Error("the app refuses to let Windows shut down")
	}
	call(sendMessage, a.host, wmEndSession, 0, 0)
	if stopped {
		t.Error("a cancelled shutdown stops the host")
	}
	call(sendMessage, a.host, wmEndSession, 1, 0)
	if !stopped {
		t.Error("the host still runs after the shutdown message")
	}
}
