//go:build windows

package windows

import (
	"errors"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

var (
	readyState  = tray.State{Status: tray.StatusReady, MachineName: "Studio PC", Server: paneltest.Server}
	askingState = tray.State{MachineName: "Studio PC", NeedsServer: true, CanChangeServer: true}
	codeState   = tray.State{
		MachineName: "Studio PC", Server: paneltest.Server, CanChangeServer: true, SignInURL: paneltest.SignInURL,
	}
	accessState = tray.State{
		Status: tray.StatusReady, MachineName: "Studio PC", Server: paneltest.Server,
		CanStartAtLogin: true, StartAtLogin: true, CanUseVirtualMonitor: true, CanShareSound: true,
		Access: []tray.Access{{ID: "one", Name: "Tom & Ann's phone", Fingerprint: "AB12"}, {ID: "two", Name: "Laptop"}},
	}
)

var errAddress = errors.New("that isn't an address")

func TestOpeningTheAppShowsTheMainWindow(t *testing.T) {
	a := open(t, false, readyState)
	a.expectVisible(mainTitle, true)
	a.expectVisible(settingsTitle, false)
	expectContent(t, a.home(), "label Studio PC", "label Ready to connect", "button Open dashboard")
	a.click(a.home(), "button Open dashboard")
	a.Expect(t, "open https://desk.example.com/machines")
}

func TestStartingWithWindowsStaysQuietUntilSetupIsNeeded(t *testing.T) {
	a := open(t, true, readyState)
	a.expectVisible(mainTitle, false)
	a.tray.Update(askingState)
	a.expectVisible(mainTitle, true)
	a.expectFocus("field ")
}

func TestTheServerFormKeepsWhatWasTypedWhileChecking(t *testing.T) {
	a := open(t, false, askingState)
	a.expectFocus("field ")
	a.write("desk.exmaple")
	a.press(keyReturn)
	a.Expect(t, "submit desk.exmaple")
	expectContent(t, a.home(), "field desk.exmaple", "label Connecting…", "button Connect (disabled)")
	a.press(keyReturn)
	a.answers <- errors.New("that server didn't answer")
	expectContent(t, a.home(), "field desk.exmaple", "label That server didn't answer.", "button Connect")
	a.expectFocus("field desk.exmaple")
	a.Expect(t)
}

func TestChangingTheServerStartsFromTheCurrentAddress(t *testing.T) {
	asked := codeState
	asked.SignInURL, asked.Problem = "", "The server didn't answer."
	a := open(t, false, asked)
	a.click(a.home(), "button Change server…")
	a.expectFocus("field " + paneltest.Server)
	a.write("abandoned")
	expectContent(t, a.home(), "field abandoned")
	a.press(keyEscape)
	a.click(a.home(), "button Change server…")
	expectContent(t, a.home(), "field "+paneltest.Server)
	a.Expect(t)
}

func TestSignInOpensTheCurrentRequest(t *testing.T) {
	a := open(t, false, codeState)
	a.click(a.home(), "button Sign in")
	a.Expect(t, "open "+paneltest.SignInURL)
	renewed := codeState
	renewed.SignInURL = paneltest.Server + "/add#login=OTHER.secret"
	a.tray.Update(renewed)
	a.settle()
	a.click(a.home(), "button Sign in")
	a.Expect(t, "open "+renewed.SignInURL)
}

func TestACodeForAnotherAppIsShownOnlyAfterAQuestion(t *testing.T) {
	const question = "Pair with another app?"
	a := open(t, false, codeState)
	for answer, want := range map[string][]string{"button Cancel": nil, "button Show code": {"pair with app"}} {
		a.click(a.home(), "button Show code…, Pair with another app")
		a.click(a.window(question), answer)
		eventually(t, "the question closes", func() bool { return windowTitled(question) == 0 })
		a.Expect(t, want...)
	}
	coded := codeState
	coded.SignInURL, coded.PairingWithApp, coded.PairingCode = "", true, paneltest.AppCode
	a.tray.Update(coded)
	expectContent(t, a.home(), "code "+paneltest.AppCode, "button Copy code", "button Sign in instead")
	a.click(a.home(), "button Sign in instead")
	a.Expect(t, "pair")
}

func TestSettingsSwitchesShowOnlyWhatIsTrue(t *testing.T) {
	a := open(t, true, accessState)
	a.visit(a.tray.views.ShowSettings)
	a.expectVisible(settingsTitle, true)
	a.click(a.settings(), "switch Start with Windows on")
	a.Expect(t, "start at login false")
	expectContent(t, a.settings(), "switch Start with Windows on")
	changed := accessState
	changed.StartAtLogin = false
	a.tray.Update(changed)
	a.click(a.settings(), "switch Start with Windows off")
	a.click(a.settings(), "switch Match resolution off")
	a.click(a.settings(), "switch Share sound off")
	a.Expect(t, "start at login true", "virtual monitor true", "sound sharing true")
}

func TestClosingTheWindowLeavesTheAppRunning(t *testing.T) {
	a := open(t, false, readyState)
	for _, window := range []uintptr{a.home(), a.settings()} {
		a.visit(func() {
			a.tray.views.ShowSettings()
			a.tray.views.ShowHome(true)
		})
		call(sendMessage, window, wmClose, 0, 0)
		a.settle()
		if isVisible(window) {
			t.Errorf("%q stays open", textOf(window))
		}
	}
	a.Expect(t)
	a.visit(func() { a.tray.views.ShowHome(true) })
	a.expectVisible(mainTitle, true)
}

func TestRunRefusesToStartTwice(t *testing.T) {
	a := open(t, true, readyState)
	if err := a.tray.Run(t.Context(), tray.Actions{}); err == nil {
		t.Error("the tray runs twice")
	}
}

func TestTheTrayRunsAgainAfterItStopped(t *testing.T) {
	for range 3 {
		a := open(t, false, readyState)
		offline := readyState
		offline.Status = tray.StatusOffline
		a.tray.Update(offline)
		expectContent(t, a.home(), "label Offline, trying to reconnect")
		a.end()
		a.tray.Update(readyState)
		if windowTitled(mainTitle) != 0 {
			t.Fatal("the window outlives the tray")
		}
	}
}
