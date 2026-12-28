//go:build windows

package windows

import (
	"runtime"
	"slices"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"golang.org/x/sys/windows"
)

type pretendShell struct {
	missing bool
	told    []uintptr
	last    notifyIcon
}

func (p *pretendShell) tell(message uintptr, details *notifyIcon) bool {
	p.told, p.last = append(p.told, message), *details
	return !p.missing
}

func (p *pretendShell) expect(t *testing.T, want ...uintptr) {
	t.Helper()
	if !slices.Equal(p.told, want) {
		t.Errorf("the shell was told %v, want %v", p.told, want)
	}
	p.told = nil
}

func newPretendIcon(t *testing.T) (*statusIcon, *pretendShell) {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	window, err := newHostWindow()
	if err != nil {
		t.Fatal(err)
	}
	shared, err := newAppearance()
	if err != nil {
		t.Fatal(err)
	}
	shell, icon := &pretendShell{}, newStatusIcon(window, shared)
	icon.tell = shell.tell
	t.Cleanup(func() {
		icon.remove()
		icon.appearance.release()
		call(destroyWindow, window)
	})
	return icon, shell
}

func TestTheStatusIconFollowsTheState(t *testing.T) {
	icon, shell := newPretendIcon(t)
	ready := panel.Signal{Description: "OpenDesk, Ready"}
	icon.show(ready)
	shell.expect(t, notifyAdd, notifySetVersion)
	if tip := windows.UTF16ToString(shell.last.tip[:]); tip != ready.Description || shell.last.version != currentBehavior {
		t.Errorf("tip %q, version %d", tip, shell.last.version)
	}
	icon.show(ready)
	shell.expect(t)
	first := icon.image
	icon.show(panel.Signal{Kind: panel.SignalConnected, Description: "OpenDesk, someone is connected"})
	shell.expect(t, notifyModify)
	if icon.image == first || shell.last.icon != icon.image {
		t.Error("the picture stays the same")
	}
}

func TestTheStatusIconWaitsForTheTaskbar(t *testing.T) {
	icon, shell := newPretendIcon(t)
	shell.missing = true
	icon.show(panel.Signal{Description: "OpenDesk, Ready"})
	shell.expect(t, notifyAdd, notifyModify)
	icon.tryAgain()
	shell.expect(t, notifyAdd, notifyModify)
	shell.missing = false
	icon.tryAgain()
	shell.expect(t, notifyAdd, notifySetVersion)
	icon.tryAgain()
	shell.expect(t)
}

func TestTheStatusIconComesBackWithExplorer(t *testing.T) {
	icon, shell := newPretendIcon(t)
	icon.show(panel.Signal{Description: "OpenDesk, Ready"})
	shell.expect(t, notifyAdd, notifySetVersion)
	icon.comeBack()
	shell.expect(t, notifyAdd, notifySetVersion)
	icon.remove()
	shell.expect(t, notifyDelete)
}

func TestALongDescriptionStillEndsInTheTip(t *testing.T) {
	icon, shell := newPretendIcon(t)
	long := make([]byte, 300)
	for index := range long {
		long[index] = 'x'
	}
	icon.show(panel.Signal{Description: string(long)})
	if tip := windows.UTF16ToString(shell.last.tip[:]); len(tip) != 127 {
		t.Errorf("the tip has %d characters", len(tip))
	}
}

func TestTheAppAddsItsIconAgainWhenExplorerRestarts(t *testing.T) {
	a, shell := open(t, true, readyState), &pretendShell{}
	a.visit(func() { a.tray.status.tell = shell.tell })
	call(sendMessage, a.host, uintptr(taskbarMessage()), 0, 0)
	a.visit(func() { shell.expect(t, notifyAdd, notifySetVersion) })
}
