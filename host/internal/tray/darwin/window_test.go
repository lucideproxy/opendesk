//go:build darwin

package darwin

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

const server = "https://desk.example.com"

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
		defer built.Release()
		use(built)
	})
}

func homeWith(state tray.State, form panel.ServerForm) panel.Page {
	return panel.HomePage(words, state, nil, form)
}

func pairingPage(code string) panel.Page {
	return homeWith(tray.State{Server: server, CanChangeServer: true, SignInURL: code}, panel.ServerForm{})
}

func newRecordedTray() (*Tray, *paneltest.Recorder) {
	r, target := paneltest.NewRecorder(), New()
	target.effects = r.Effects(words)
	return target, r
}

func TestTheServerFormKeepsWhatWasTypedWhileChecking(t *testing.T) {
	target, r := newRecordedTray()
	state := tray.State{NeedsServer: true, CanChangeServer: true}
	var empty, checking, refused string
	onWindows(t, target, func(built appWindows) {
		built.home.fill(homeWith(state, panel.ServerForm{}))
		empty = built.home.describe()
		built.home.typeText("desk.exmaple")
		built.home.click("Connect")
		built.home.fill(homeWith(state, panel.ServerForm{Checking: true}))
		checking = built.home.describe()
		built.home.fill(homeWith(state, panel.ServerForm{Failure: "That server didn't answer."}))
		refused = built.home.describe()
	})
	describes(t, empty, "label Connect to your server", "field ", "button Connect [return]")
	describes(t, checking, "field desk.exmaple", "label Connecting…", "button Connect [return] disabled")
	describes(t, refused, "field desk.exmaple", "label That server didn't answer.", "button Connect [return]")
	r.Expect(t, "submit desk.exmaple")
}

func TestChangingTheServerStartsFromTheCurrentAddress(t *testing.T) {
	state := tray.State{Server: server, CanChangeServer: true}
	var got string
	onWindows(t, New(), func(built appWindows) {
		built.home.fill(homeWith(state, panel.ServerForm{Editing: true}))
		built.home.typeText("abandoned")
		built.home.fill(homeWith(state, panel.ServerForm{}))
		built.home.fill(homeWith(state, panel.ServerForm{Editing: true}))
		got = built.home.describe()
	})
	describes(t, got, "field "+server)
}

func TestSignInOpensTheCurrentRequest(t *testing.T) {
	target, r := newRecordedTray()
	var got string
	onWindows(t, target, func(built appWindows) {
		built.home.fill(pairingPage(server + "/add#login=OLD"))
		built.home.fill(pairingPage(server + "/add#login=NEW"))
		got = built.home.describe()
		built.home.click("Sign In")
	})
	describes(t, got, "button Sign In [return]")
	if strings.Contains(got, "login=") || strings.Contains(got, "Copy Code") {
		t.Fatal("sign-in exposed a private link")
	}
	r.Expect(t, "open "+server+"/add#login=NEW")
}

func TestACodeForAnotherAppIsCopiedAndTheButtonSaysSo(t *testing.T) {
	target, r := newRecordedTray()
	state := tray.State{Server: server, CanChangeServer: true, SignInURL: server + "/add#login=ONE"}
	var offered, first, copied, renewed string
	onWindows(t, target, func(built appWindows) {
		show := func() string {
			target.Update(state)
			built.home.fill(homeWith(state, panel.ServerForm{}))
			return built.home.describe()
		}
		offered = show()
		built.home.click("Show Code…")
		state.SignInURL, state.PairingWithApp, state.PairingCode = "", true, paneltest.AppCode
		first = show()
		built.home.click("Copy Code")
		copied = show()
		state.PairingCode = "22222-22222-22222-22222"
		renewed = show()
	})
	describes(t, offered, "button Sign In [return]", "label Pair with another app", "button Show Code…")
	describes(t, first, "label "+paneltest.AppCode, "button Sign In Instead", "button Copy Code [return]")
	describes(t, copied, "button Copied [return]")
	describes(t, renewed, "label 22222-22222-22222-22222", "button Copy Code [return]")
	r.ExpectAnyOrder(t, "copy "+paneltest.AppCode, "pair with app")
	if len(r.Asked) != 1 {
		t.Errorf("asked %+v", r.Asked)
	}
}

func TestSettingsSwitchesAndButtonsWork(t *testing.T) {
	target, r := newRecordedTray()
	state := tray.State{
		Status: tray.StatusReady, Server: server, CanStartAtLogin: true, StartAtLogin: true,
		CanUseVirtualMonitor: true, CanShareSound: true, SoundSharing: true,
		Access: []tray.Access{{ID: "one", Name: "Chrome", Fingerprint: "AB12"}},
	}
	target.Update(state)
	var got string
	onWindows(t, target, func(built appWindows) {
		built.settings.fill(panel.SettingsPage(words, state))
		got = built.settings.describe()
		built.settings.click("Start at login")
		built.settings.click("Virtual monitor")
		built.settings.click("Share sound")
	})
	describes(t, got, "switch Start at login on", "switch Virtual monitor off", "switch Share sound on", "label Chrome", "button Remove…", "button Unpair…")
	r.ExpectAnyOrder(t, "sound sharing false", "start at login false", "virtual monitor true")

	onWindows(t, target, func(built appWindows) {
		built.settings.fill(panel.SettingsPage(words, state))
		built.settings.click("Remove…")
		built.settings.click("Unpair…")
	})
	r.ExpectAnyOrder(t, "remove one", "unpair")
}

func TestUpdatesAreCheckedAndInstalledFromSettings(t *testing.T) {
	target, r := newRecordedTray()
	state := tray.State{Status: tray.StatusReady, Server: server, Version: "1.2.3", Update: tray.Update{Offered: true}}
	var checked, found, busy string
	onWindows(t, target, func(built appWindows) {
		show := func() string {
			target.Update(state)
			built.settings.fill(panel.SettingsPage(words, state))
			return built.settings.describe()
		}
		checked = show()
		built.settings.click("Check for Updates")
		built.settings.click("Automatic updates")
		state.Update.Stage, state.Update.Version = tray.UpdateAvailable, "1.3.0"
		found = show()
		built.settings.click("Install Update")
		state.Status = tray.StatusConnected
		busy = show()
		built.settings.click("Install Update")
	})
	describes(t, checked, "label Version 1.2.3", "button Check for Updates", "switch Automatic updates off")
	describes(t, found, "button Install Update")
	describes(t, busy, "button Install Update disabled")
	r.ExpectAnyOrder(t, "automatic updates true", "check for updates", "install update")
}

func TestASwitchShowsTheSettingAndNotTheClick(t *testing.T) {
	target, r := newRecordedTray()
	state := tray.State{Server: server, CanStartAtLogin: true}
	target.Update(state)
	var refused, changed string
	onWindows(t, target, func(built appWindows) {
		built.settings.fill(panel.SettingsPage(words, state))
		built.settings.click("Start at login")
		built.settings.fill(panel.SettingsPage(words, state))
		refused = built.settings.describe()
		state.StartAtLogin = true
		built.settings.fill(panel.SettingsPage(words, state))
		changed = built.settings.describe()
	})
	describes(t, refused, "switch Start at login off")
	describes(t, changed, "switch Start at login on")
	r.Expect(t, "start at login true")
}

func TestTypingContinuesWhereItWasWhenTheWindowChanges(t *testing.T) {
	state := tray.State{NeedsServer: true, CanChangeServer: true}
	var got string
	onWindows(t, New(), func(built appWindows) {
		built.home.fill(homeWith(state, panel.ServerForm{}))
		built.home.typeText("desk.exam")
		built.home.fill(homeWith(state, panel.ServerForm{Failure: "That server didn't answer."}))
		built.home.typeText("ple.com")
		got = built.home.describe()
	})
	describes(t, got, "field desk.example.com")
}

func TestFocusStaysOnTheSameControlWhenTheWindowChanges(t *testing.T) {
	one, two := tray.Access{ID: "one", Name: "Chrome"}, tray.Access{ID: "two", Name: "Safari"}
	state := tray.State{Server: server, CanStartAtLogin: true, Access: []tray.Access{one, two}}
	var got []string
	onWindows(t, New(), func(built appWindows) {
		show := func() { built.settings.fill(panel.SettingsPage(words, state)) }
		see := func() { got = append(got, built.settings.focused()) }
		show()
		built.settings.focus("Remove…")
		see()
		state.Access = []tray.Access{two, one}
		show()
		see()
		state.Access = []tray.Access{two}
		show()
		see()
		built.settings.focus("Start at login")
		see()
		state.StartAtLogin = true
		show()
		see()
	})
	want := []string{"Remove… one", "Remove… one", "Remove… two", " true", " false"}
	if !slices.Equal(got, want) {
		t.Errorf("focused %q instead of %q", got, want)
	}
}

func TestTheAppHasTheUsualMenus(t *testing.T) {
	var got string
	onMain(func() { got = describeMenus() })
	describes(t, got,
		"OpenDesk > Settings… [,] openSettings", "OpenDesk > Hide OpenDesk [h] hide:", "OpenDesk > Quit OpenDesk [q] terminate:",
		"Edit > Cut [x] cut:", "Edit > Copy [c] copy:", "Edit > Paste [v] paste:", "Edit > Select All [a] selectAll:",
		"Edit > Undo [z] undo:", "Window > Close [w] performClose:", "Window > OpenDesk [0] openHome")
}

func TestComingBackToTheAppChecksStartAtLogin(t *testing.T) {
	target, r := newRecordedTray()
	target.becameActive()
	r.Expect(t, "check start at login")
}

func TestAnswersReachTheWindow(t *testing.T) {
	shown := &paneltest.Views{}
	target := New()
	target.guide, target.answers = panel.NewGuide(words, shown), make(chan error, 1)
	target.surface = recordingSurface{make(chan []string, 1)}
	target.access = func() access { return allGranted }
	target.Update(tray.State{NeedsServer: true, CanChangeServer: true})
	pretendRunning(t, target)
	target.answers <- errors.New("no")
	target.render()
	if got := paneltest.Texts(shown.Home); !strings.Contains(strings.Join(got, "\n"), "No.") {
		t.Errorf("page %q", got)
	}
}
