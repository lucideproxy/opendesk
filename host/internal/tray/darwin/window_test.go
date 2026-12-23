//go:build darwin

package darwin

import (
	"errors"
	"strings"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

func describes(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, line := range want {
		if !strings.Contains("\n"+got+"\n", "\n"+line+"\n") {
			t.Errorf("window lacks %q:\n%s", line, got)
		}
	}
}

func pretendRunning(t *testing.T, target *Tray) {
	t.Helper()
	target.setRunning(true)
	t.Cleanup(func() { target.setRunning(false) })
}

func onWindows(t *testing.T, target *Tray, use func(appWindows)) {
	t.Helper()
	onMain(func() {
		built := newAppWindows(target.handle)
		defer built.release()
		use(built)
	})
}

func newRecordedTray() (*Tray, *recorder) {
	r, target := newRecorder(), New()
	target.effects = r.effects()
	return target, r
}

func TestTheServerFormKeepsWhatWasTypedWhileChecking(t *testing.T) {
	target, r := newRecordedTray()
	state := tray.State{NeedsServer: true, CanChangeServer: true}
	var empty, checking, refused string
	onWindows(t, target, func(built appWindows) {
		built.home.fill(homePage(state, allGranted, serverForm{}))
		empty = built.home.describe()
		built.home.typeText("desk.exmaple")
		built.home.click("Connect")
		built.home.fill(homePage(state, allGranted, serverForm{checking: true}))
		checking = built.home.describe()
		built.home.fill(homePage(state, allGranted, serverForm{failure: "That server didn't answer."}))
		refused = built.home.describe()
	})
	describes(t, empty, "label Connect to your server", "field ", "button Connect [return]")
	describes(t, checking, "field desk.exmaple", "label Connecting…", "button Connect [return] disabled")
	describes(t, refused, "field desk.exmaple", "label That server didn't answer.", "button Connect [return]")
	r.expect(t, "submit desk.exmaple")
}

func TestChangingTheServerStartsFromTheCurrentAddress(t *testing.T) {
	state := tray.State{Server: server, CanChangeServer: true}
	var got string
	onWindows(t, New(), func(built appWindows) {
		built.home.fill(homePage(state, allGranted, serverForm{editing: true}))
		built.home.typeText("abandoned")
		built.home.fill(homePage(state, allGranted, serverForm{}))
		built.home.fill(homePage(state, allGranted, serverForm{editing: true}))
		got = built.home.describe()
	})
	describes(t, got, "field "+server)
}

func TestTheCodeIsCopiedAndTheButtonSaysSo(t *testing.T) {
	target, r := newRecordedTray()
	var first, copied, renewed string
	onWindows(t, target, func(built appWindows) {
		built.home.fill(home(unpaired("ABCDE-FGHJK-MNPQR-STVWX")))
		first = built.home.describe()
		built.home.click("Copy Code")
		built.home.fill(home(unpaired("ABCDE-FGHJK-MNPQR-STVWX")))
		copied = built.home.describe()
		built.home.fill(home(unpaired("22222-22222-22222-22222")))
		renewed = built.home.describe()
	})
	describes(t, first, "label ABCDE-FGHJK-MNPQR-STVWX", "button Copy Code", "button Open Page [return]")
	describes(t, copied, "button Copied")
	describes(t, renewed, "label 22222-22222-22222-22222", "button Copy Code")
	r.expect(t, "copy ABCDE-FGHJK-MNPQR-STVWX")
}

func TestTheRecoveryCodeIsShownCopiedAndSaved(t *testing.T) {
	const code = "01234-56789-ABCDE-FGHJK-MNPQR-S"
	target, r := newRecordedTray()
	var got string
	onWindows(t, target, func(built appWindows) {
		built.home.fill(home(paired(tray.StatusReady, code)))
		got = built.home.describe()
		built.home.click("Copy Code")
		built.home.click("I've Saved It")
	})
	describes(t, got, "label Save your recovery code", "label "+code)
	r.expect(t, "copy "+code, "saved")
}

func TestSettingsSwitchesAndButtonsWork(t *testing.T) {
	target, r := newRecordedTray()
	state := tray.State{
		Status: tray.StatusReady, Server: server, CanStartAtLogin: true, StartAtLogin: true, CanRenewRecoveryCode: true,
		CanUseVirtualMonitor: true,
		Access:               []tray.Access{{ID: "one", Name: "Chrome", Fingerprint: "AB12"}},
	}
	target.Update(state)
	var got string
	onWindows(t, target, func(built appWindows) {
		built.settings.fill(settingsPage(state))
		got = built.settings.describe()
		built.settings.click("Start at login")
		built.settings.click("Virtual monitor")
	})
	describes(t, got, "switch Start at login on", "switch Virtual monitor off", "label Chrome", "button Remove…", "button New Code…")
	r.expectAnyOrder(t, "start at login false", "virtual monitor true")

	onWindows(t, target, func(built appWindows) {
		built.settings.fill(settingsPage(state))
		built.settings.click("Remove…")
		built.settings.click("New Code…")
	})
	r.expectAnyOrder(t, "remove one", "renew")
}

func TestTheAppHasTheUsualMenus(t *testing.T) {
	var got string
	onMain(func() { got = describeMenus() })
	describes(t, got,
		"Dididesk > Settings… [,] openSettings", "Dididesk > Hide Dididesk [h] hide:", "Dididesk > Quit Dididesk [q] terminate:",
		"Edit > Cut [x] cut:", "Edit > Copy [c] copy:", "Edit > Paste [v] paste:", "Edit > Select All [a] selectAll:",
		"Edit > Undo [z] undo:", "Window > Close [w] performClose:", "Window > Dididesk [0] openHome")
}

func TestAnswersReachTheWindow(t *testing.T) {
	shown := &recordingWindows{}
	target := New()
	target.guide, target.answers = newGuide(shown), make(chan error, 1)
	target.surface = recordingSurface{make(chan []string, 1)}
	target.access = func() access { return allGranted }
	target.Update(tray.State{NeedsServer: true, CanChangeServer: true})
	pretendRunning(t, target)
	target.answers <- errors.New("no")
	target.render()
	if got := textsOf(shown.home); !strings.Contains(strings.Join(got, "\n"), "No.") {
		t.Errorf("page %q", got)
	}
}
