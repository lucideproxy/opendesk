package panel_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

const (
	server      = "https://desk.example.com"
	pairingLink = server + "/pair"
)

func headings(content panel.Page) []string {
	var all []string
	for _, part := range paneltest.Blocks(content) {
		if part.Kind == panel.KindHeading || part.Kind == panel.KindRow {
			all = append(all, part.Text)
		}
	}
	return all
}

func buttonTitled(t *testing.T, content panel.Page, title string) panel.Button {
	t.Helper()
	all := paneltest.Buttons(content)
	index := slices.IndexFunc(all, func(press panel.Button) bool { return press.Title == title })
	if index < 0 {
		t.Fatalf("no button %q in %+v", title, content)
	}
	return all[index]
}

func home(state tray.State) panel.Page {
	return panel.HomePage(words, state, nil, panel.ServerForm{})
}

func TestAReadyMachineShowsOnlyItsNameAndStatus(t *testing.T) {
	got := home(tray.State{Status: tray.StatusReady, MachineName: "Studio Mac", Server: server})
	want := panel.Page{
		Picture: "desk", Title: "Studio Mac", Status: "Ready to connect", Tone: panel.ToneGood,
		Actions: []panel.Button{{Title: "Open Dashboard", Command: panel.CommandOpenPage, Payload: server + "/machines", Style: panel.StylePlain}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("page %+v", got)
	}
}

func TestThePictureAndStatusFollowTheConnection(t *testing.T) {
	for _, test := range []struct {
		state   tray.State
		missing panel.Card
		picture string
		status  string
		tone    panel.Tone
	}{
		{tray.State{}, permissions, "deskAsleep", "Starting…", panel.ToneIdle},
		{tray.State{Problem: "x"}, permissions, "deskAsleep", "Couldn't start", panel.ToneWarn},
		{tray.State{NeedsServer: true}, permissions, "deskAsleep", "Not paired yet", panel.ToneIdle},
		{tray.State{Server: server}, permissions, "deskAsleep", "Not paired yet", panel.ToneIdle},
		{tray.State{Status: tray.StatusOffline, Server: server}, nil, "deskAsleep", "Offline, trying to reconnect", panel.ToneIdle},
		{tray.State{Status: tray.StatusReady}, permissions, "desk", "Needs your permission", panel.ToneWarn},
		{tray.State{Status: tray.StatusReady, Problem: "x"}, nil, "desk", "Ready to connect", panel.ToneWarn},
		{tray.State{Status: tray.StatusConnected, ViewerName: "Chrome"}, nil, "desk", "Chrome is connected", panel.ToneGood},
	} {
		got := panel.HomePage(words, test.state, test.missing, panel.ServerForm{})
		if got.Picture != test.picture || got.Status != test.status || got.Tone != test.tone {
			t.Errorf("%+v: %s %q %s", test.state, got.Picture, got.Status, got.Tone)
		}
	}
}

func TestSettingUpTakesOneStepAtATime(t *testing.T) {
	for _, test := range []struct {
		name  string
		state tray.State
		want  []string
	}{
		{"starting", tray.State{}, nil},
		{"another build", tray.State{CanStartOver: true, Problem: "x"}, []string{"Pair this Mac again"}},
		{"no server", tray.State{NeedsServer: true, CanChangeServer: true}, []string{"Connect to your server"}},
		{"unpaired", tray.State{Server: server, PairingCode: "CODE"}, []string{"Pair this Mac"}},
		{"just paired", tray.State{Status: tray.StatusReady, Server: server, Notice: "x"}, []string{"Someone new has access"}},
	} {
		if got := headings(home(test.state)); !slices.Equal(got, test.want) {
			t.Errorf("%s: %q", test.name, got)
		}
	}
}

func TestPairingShowsWhereToEnterTheCode(t *testing.T) {
	for _, code := range []string{"ABCDE-FGHJK-MNPQR-STVWX", "22222-22222-22222-22222"} {
		expectPairing(t, home(tray.State{Server: server, PairingCode: code}), code)
	}
}

func expectPairing(t *testing.T, got panel.Page, code string) {
	t.Helper()
	if !slices.Contains(paneltest.Texts(got), "Sign in here, or enter this code at desk.example.com/pair on another device.") ||
		!slices.Contains(paneltest.Texts(got), code) {
		t.Errorf("page %q", paneltest.Texts(got))
	}
	if press := buttonTitled(t, got, "Copy Code"); press.Command != panel.CommandCopy || press.Payload != code {
		t.Errorf("copy %+v", press)
	}
	if press := buttonTitled(t, got, "Sign In"); press.Command != panel.CommandOpenPage || press.Payload != pairingLink+"#"+code {
		t.Errorf("open %+v", press)
	}
}

func TestAFailedPairingCanBeRetriedOrMoved(t *testing.T) {
	waiting := home(tray.State{Server: server, CanChangeServer: true})
	if len(paneltest.Buttons(waiting)) != 0 {
		t.Errorf("buttons %+v", paneltest.Buttons(waiting))
	}
	failed := home(tray.State{Server: server, CanChangeServer: true, Problem: "The server didn't answer."})
	if !slices.Contains(paneltest.Texts(failed), "The server didn't answer.") {
		t.Errorf("page %q", paneltest.Texts(failed))
	}
	if buttonTitled(t, failed, "Try Again").Command != panel.CommandPair ||
		buttonTitled(t, failed, "Change Server…").Command != panel.CommandAskServer {
		t.Errorf("buttons %+v", paneltest.Buttons(failed))
	}
}

func TestTheServerFormShowsItsProgress(t *testing.T) {
	first := tray.State{NeedsServer: true, CanChangeServer: true}
	connect := buttonTitled(t, home(first), "Connect")
	if !connect.Submits || connect.Disabled || connect.Command != panel.CommandSubmitServer {
		t.Errorf("connect %+v", connect)
	}
	if len(paneltest.Buttons(home(first))) != 1 {
		t.Error("the first server can be cancelled")
	}

	checking := panel.HomePage(words, first, nil, panel.ServerForm{Checking: true})
	if !buttonTitled(t, checking, "Connect").Disabled || !slices.Contains(paneltest.Texts(checking), "Connecting…") {
		t.Errorf("checking %+v", checking)
	}
	failed := panel.HomePage(words, first, nil, panel.ServerForm{Failure: "No."})
	if buttonTitled(t, failed, "Connect").Disabled || !slices.Contains(paneltest.Texts(failed), "No.") {
		t.Errorf("failed %+v", failed)
	}
	changing := panel.HomePage(words, tray.State{Server: server, CanChangeServer: true}, nil, panel.ServerForm{Editing: true})
	if buttonTitled(t, changing, "Cancel").Command != panel.CommandCancelServer || !slices.Contains(paneltest.Texts(changing), server) {
		t.Errorf("changing %+v", changing)
	}
}

func TestNoCodeAppearsWhileSomeoneIsConnected(t *testing.T) {
	const pairing = "PAIRING-CODE"
	for _, state := range []tray.State{{PairingCode: pairing}, {PairingCode: pairing, NeedsServer: true, Notice: "x"}} {
		state.Status = tray.StatusConnected
		for _, content := range []panel.Page{home(state), panel.HomePage(words, state, permissions, panel.ServerForm{Editing: true}), panel.SettingsPage(words, state)} {
			for _, press := range paneltest.Buttons(content) {
				if strings.Contains(press.Payload, pairing) ||
					slices.Contains([]panel.Command{panel.CommandCopy, panel.CommandUnpair, panel.CommandDismissNotice}, press.Command) {
					t.Errorf("a connected viewer is offered %+v", press)
				}
			}
			for _, text := range paneltest.Texts(content) {
				if strings.Contains(text, pairing) {
					t.Errorf("a connected viewer can read %q", text)
				}
			}
		}
		if !slices.Contains(paneltest.Texts(home(state)), "The code is hidden while someone is connected.") {
			t.Errorf("page %q", paneltest.Texts(home(state)))
		}
	}
	if blocks := paneltest.Blocks(home(tray.State{Status: tray.StatusConnected})); len(blocks) != 0 {
		t.Errorf("mentions %+v", blocks)
	}
}

func TestANoticeCanBeReviewedAndDismissed(t *testing.T) {
	const notice = "Chrome got access by pairing."
	quiet := home(tray.State{Status: tray.StatusReady, Notice: notice})
	if !slices.Contains(paneltest.Texts(quiet), notice) || buttonTitled(t, quiet, "It Was Me").Command != panel.CommandDismissNotice ||
		buttonTitled(t, quiet, "See Who Has Access").Command != panel.CommandShowSettings {
		t.Errorf("page %+v", quiet)
	}
}

func TestANoticeStaysWhileSomeoneIsConnected(t *testing.T) {
	const notice = "Chrome got access by pairing."
	content := home(tray.State{Status: tray.StatusConnected, Notice: notice})
	if !slices.Contains(paneltest.Texts(content), notice) || buttonTitled(t, content, "See Who Has Access").Command != panel.CommandShowSettings {
		t.Errorf("page %+v", content)
	}
}

func TestWhatTheSystemHasNotAllowedComesLast(t *testing.T) {
	got := panel.HomePage(words, tray.State{Status: tray.StatusReady, Notice: "x"}, permissions, panel.ServerForm{})
	if len(got.Cards) != 2 || !reflect.DeepEqual(got.Cards[1], permissions) {
		t.Errorf("cards %+v", got.Cards)
	}
	if got.Status != "Needs your permission" || got.Tone != panel.ToneWarn {
		t.Errorf("status %q %s", got.Status, got.Tone)
	}
}

func TestSettingsListEveryoneWithAccess(t *testing.T) {
	added := time.Date(2026, time.December, 22, 12, 0, 0, 0, time.Local)
	got := panel.SettingsPage(words, tray.State{Status: tray.StatusReady, Server: server, Access: []tray.Access{
		{ID: "first", Name: "Sam’s Laptop", Fingerprint: "AB12 CD34", AddedAt: added},
		{ID: "second", Name: "lucide", Fingerprint: "EF56 7890"},
	}})
	remove := func(id string) []panel.Button {
		return []panel.Button{{Title: "Remove…", Command: panel.CommandRemoveAccess, Payload: id, Style: panel.StyleDanger}}
	}
	want := panel.Card{
		{Kind: panel.KindHeading, Text: "Who has access"},
		{Kind: panel.KindRow, Text: "Sam’s Laptop", Detail: "AB12 CD34\nAdded 22 December 2026", Buttons: remove("first")},
		{Kind: panel.KindRow, Text: "lucide", Detail: "EF56 7890", Buttons: remove("second")},
	}
	if len(got.Cards) != 3 || !reflect.DeepEqual(got.Cards[1], want) {
		t.Errorf("cards %+v", got.Cards)
	}
}

func TestSettingsSayHowToGetAccess(t *testing.T) {
	for status, want := range map[tray.Status]string{
		tray.StatusUnpaired: "Nobody yet. Pair this Mac to add a device.",
		tray.StatusOffline:  "Nobody yet. Sign in at desk.example.com to add a device.",
		tray.StatusReady:    "Nobody yet. Sign in at desk.example.com to add a device.",
	} {
		if empty := panel.SettingsPage(words, tray.State{Status: status, Server: server}); !slices.Contains(paneltest.Texts(empty), want) {
			t.Errorf("status %d: %q", status, paneltest.Texts(empty))
		}
	}
}

func TestOnlyAPairedMachineNobodyUsesCanBeUnpaired(t *testing.T) {
	for status, want := range map[tray.Status]bool{
		tray.StatusUnpaired: false, tray.StatusOffline: true, tray.StatusReady: true, tray.StatusConnected: false,
	} {
		offered := slices.ContainsFunc(paneltest.Buttons(panel.SettingsPage(words, tray.State{Status: status, Server: server})),
			func(press panel.Button) bool { return press.Command == panel.CommandUnpair })
		if offered != want {
			t.Errorf("status %d: offered %v", status, offered)
		}
	}
}

func TestSettingsOfferOnlyWhatIsPossible(t *testing.T) {
	fixed := panel.SettingsPage(words, tray.State{Status: tray.StatusReady, Server: "https://desk.example.com:8443"})
	if len(paneltest.Buttons(fixed)) != 1 || buttonTitled(t, fixed, "Unpair…").Command != panel.CommandUnpair || !slices.Contains(paneltest.Texts(fixed), "desk.example.com") {
		t.Errorf("fixed %+v", fixed)
	}
	open := panel.SettingsPage(words, tray.State{Server: server, CanChangeServer: true})
	if buttonTitled(t, open, "Change…").Command != panel.CommandAskServer {
		t.Errorf("open %+v", open)
	}
	for enabled, payload := range map[bool]string{true: "false", false: "true"} {
		for title, item := range map[string]struct {
			state   tray.State
			command panel.Command
		}{
			"Start at login":  {tray.State{CanStartAtLogin: true, StartAtLogin: enabled}, panel.CommandSetStartAtLogin},
			"Virtual monitor": {tray.State{CanUseVirtualMonitor: true, VirtualMonitor: enabled}, panel.CommandSetVirtualMonitor},
		} {
			first := panel.SettingsPage(words, item.state).Cards[0][0]
			if first.Kind != panel.KindSwitch || first.Text != title || first.On != enabled ||
				first.Buttons[0].Command != item.command || first.Buttons[0].Payload != payload {
				t.Errorf("switch %+v", first)
			}
		}
	}
}
