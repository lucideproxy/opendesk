//go:build darwin

package darwin

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

const (
	server      = "https://desk.example.com"
	pairingLink = server + "/pair"
)

func blocksOf(content page) []block { return slices.Concat(blockLists(content)...) }

func blockLists(content page) [][]block {
	var lists [][]block
	for _, blocks := range content.Cards {
		lists = append(lists, blocks)
	}
	return lists
}

func buttonsOf(content page) []button {
	all := slices.Clone(content.Actions)
	for _, part := range blocksOf(content) {
		all = append(all, part.Buttons...)
	}
	return all
}

func textsOf(content page) []string {
	all := []string{content.Title, content.Status}
	for _, part := range blocksOf(content) {
		all = append(all, part.Text)
		all = append(all, strings.Split(part.Detail, "\n")...)
	}
	for _, press := range buttonsOf(content) {
		all = append(all, press.Title)
	}
	return all
}

func headings(content page) []string {
	var all []string
	for _, part := range blocksOf(content) {
		if part.Kind == blockHeading || part.Kind == blockRow {
			all = append(all, part.Text)
		}
	}
	return all
}

func buttonTitled(t *testing.T, content page, title string) button {
	t.Helper()
	all := buttonsOf(content)
	index := slices.IndexFunc(all, func(press button) bool { return press.Title == title })
	if index < 0 {
		t.Fatalf("no button %q in %+v", title, content)
	}
	return all[index]
}

func home(state tray.State) page { return homePage(state, allGranted, serverForm{}) }

func TestAReadyMacShowsOnlyItsNameAndStatus(t *testing.T) {
	got := home(tray.State{Status: tray.StatusReady, MachineName: "Studio Mac", Server: server})
	want := page{
		Picture: "desk", Title: "Studio Mac", Status: "Ready to connect", Tone: toneGood,
		Actions: []button{{Title: "Open Dashboard", Command: commandOpenPage, Payload: server + "/machines", Style: stylePlain}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("page %+v", got)
	}
}

func TestThePictureAndStatusFollowTheConnection(t *testing.T) {
	for _, test := range []struct {
		state   tray.State
		granted access
		picture string
		status  string
		tone    tone
	}{
		{tray.State{}, access{}, "deskAsleep", "Starting…", toneIdle},
		{tray.State{Problem: "x"}, access{}, "deskAsleep", "Couldn't start", toneWarn},
		{tray.State{NeedsServer: true}, access{}, "deskAsleep", "Not paired yet", toneIdle},
		{tray.State{Server: server}, access{}, "deskAsleep", "Not paired yet", toneIdle},
		{tray.State{Status: tray.StatusOffline, Server: server}, allGranted, "deskAsleep", "Offline, trying to reconnect", toneIdle},
		{tray.State{Status: tray.StatusReady}, access{screenRecording: true}, "desk", "Needs your permission", toneWarn},
		{tray.State{Status: tray.StatusReady, Problem: "x"}, allGranted, "desk", "Ready to connect", toneWarn},
		{tray.State{Status: tray.StatusConnected, ViewerName: "Chrome"}, allGranted, "desk", "Chrome is connected", toneGood},
	} {
		got := homePage(test.state, test.granted, serverForm{})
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
	const code = "ABCDE-FGHJK-MNPQR-STVWX"
	got := home(tray.State{Server: server, PairingCode: code})
	if !slices.Contains(textsOf(got), "Sign in at desk.example.com/pair and enter this code.") ||
		!slices.Contains(textsOf(got), code) {
		t.Errorf("page %q", textsOf(got))
	}
	if press := buttonTitled(t, got, "Copy Code"); press.Command != commandCopy || press.Payload != code {
		t.Errorf("copy %+v", press)
	}
	if press := buttonTitled(t, got, "Open Page"); press.Command != commandOpenPage || press.Payload != pairingLink {
		t.Errorf("open %+v", press)
	}
}

func TestAFailedPairingCanBeRetriedOrMoved(t *testing.T) {
	waiting := home(tray.State{Server: server, CanChangeServer: true})
	if len(buttonsOf(waiting)) != 0 {
		t.Errorf("buttons %+v", buttonsOf(waiting))
	}
	failed := home(tray.State{Server: server, CanChangeServer: true, Problem: "The server didn't answer."})
	if !slices.Contains(textsOf(failed), "The server didn't answer.") {
		t.Errorf("page %q", textsOf(failed))
	}
	if buttonTitled(t, failed, "Try Again").Command != commandPair ||
		buttonTitled(t, failed, "Change Server…").Command != commandAskServer {
		t.Errorf("buttons %+v", buttonsOf(failed))
	}
}

func TestTheServerFormShowsItsProgress(t *testing.T) {
	first := tray.State{NeedsServer: true, CanChangeServer: true}
	connect := buttonTitled(t, home(first), "Connect")
	if !connect.Submits || connect.Disabled || connect.Command != commandSubmitServer {
		t.Errorf("connect %+v", connect)
	}
	if len(buttonsOf(home(first))) != 1 {
		t.Error("the first server can be cancelled")
	}

	checking := homePage(first, allGranted, serverForm{checking: true})
	if !buttonTitled(t, checking, "Connect").Disabled || !slices.Contains(textsOf(checking), "Connecting…") {
		t.Errorf("checking %+v", checking)
	}
	failed := homePage(first, allGranted, serverForm{failure: "No."})
	if buttonTitled(t, failed, "Connect").Disabled || !slices.Contains(textsOf(failed), "No.") {
		t.Errorf("failed %+v", failed)
	}
	changing := homePage(tray.State{Server: server, CanChangeServer: true}, allGranted, serverForm{editing: true})
	if buttonTitled(t, changing, "Cancel").Command != commandCancelServer || !slices.Contains(textsOf(changing), server) {
		t.Errorf("changing %+v", changing)
	}
}

func TestNoCodeAppearsWhileSomeoneIsConnected(t *testing.T) {
	const pairing = "PAIRING-CODE"
	for _, state := range []tray.State{{PairingCode: pairing}, {PairingCode: pairing, NeedsServer: true, Notice: "x"}} {
		state.Status = tray.StatusConnected
		for _, content := range []page{home(state), homePage(state, access{}, serverForm{editing: true}), settingsPage(state)} {
			for _, press := range buttonsOf(content) {
				if press.Payload == pairing ||
					slices.Contains([]command{commandCopy, commandUnpair, commandDismissNotice}, press.Command) {
					t.Errorf("a connected viewer is offered %+v", press)
				}
			}
			for _, text := range textsOf(content) {
				if strings.Contains(text, pairing) {
					t.Errorf("a connected viewer can read %q", text)
				}
			}
		}
		if !slices.Contains(textsOf(home(state)), "The code is hidden while someone is connected.") {
			t.Errorf("page %q", textsOf(home(state)))
		}
	}
	if blocks := blocksOf(home(tray.State{Status: tray.StatusConnected})); len(blocks) != 0 {
		t.Errorf("mentions %+v", blocks)
	}
}

func TestANoticeCanBeReviewedAndDismissed(t *testing.T) {
	const notice = "Chrome got access by pairing."
	quiet := home(tray.State{Status: tray.StatusReady, Notice: notice})
	if !slices.Contains(textsOf(quiet), notice) || buttonTitled(t, quiet, "It Was Me").Command != commandDismissNotice ||
		buttonTitled(t, quiet, "See Who Has Access").Command != commandShowSettings {
		t.Errorf("page %+v", quiet)
	}
}

func TestANoticeStaysWhileSomeoneIsConnected(t *testing.T) {
	const notice = "Chrome got access by pairing."
	content := home(tray.State{Status: tray.StatusConnected, Notice: notice})
	if !slices.Contains(textsOf(content), notice) || buttonTitled(t, content, "See Who Has Access").Command != commandShowSettings {
		t.Errorf("page %+v", content)
	}
}

func TestEachMissingPermissionCanBeTurnedOn(t *testing.T) {
	for granted, want := range map[access][]command{
		allGranted:              nil,
		{accessibility: true}:   {commandAllowScreenRecording},
		{screenRecording: true}: {commandAllowAccessibility},
		{}:                      {commandAllowScreenRecording, commandAllowAccessibility},
	} {
		var got []command
		for _, part := range blocksOf(homePage(tray.State{Status: tray.StatusReady}, granted, serverForm{})) {
			got = append(got, part.Buttons[0].Command)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%+v: %v", granted, got)
		}
	}
}

func TestSettingsListEveryoneWithAccess(t *testing.T) {
	added := time.Date(2026, time.December, 22, 12, 0, 0, 0, time.Local)
	got := settingsPage(tray.State{Status: tray.StatusReady, Server: server, Access: []tray.Access{
		{ID: "first", Name: "Sam’s Laptop", Fingerprint: "AB12 CD34", AddedAt: added},
		{ID: "second", Name: "lucide", Fingerprint: "EF56 7890"},
	}})
	remove := func(id string) []button {
		return []button{{Title: "Remove…", Command: commandRemoveAccess, Payload: id, Style: styleDanger}}
	}
	want := card{
		{Kind: blockHeading, Text: "Who has access"},
		{Kind: blockRow, Text: "Sam’s Laptop", Detail: "AB12 CD34\nAdded 22 December 2026", Buttons: remove("first")},
		{Kind: blockRow, Text: "lucide", Detail: "EF56 7890", Buttons: remove("second")},
	}
	if len(got.Cards) != 3 || !reflect.DeepEqual(got.Cards[1], want) {
		t.Errorf("cards %+v", got.Cards)
	}
}

func TestSettingsSayHowToGetAccess(t *testing.T) {
	for status, want := range map[tray.Status]string{
		tray.StatusUnpaired: "Nobody yet. Pair this Mac to add your browser.",
		tray.StatusOffline:  "Nobody yet. Sign in at desk.example.com to add your browser.",
		tray.StatusReady:    "Nobody yet. Sign in at desk.example.com to add your browser.",
	} {
		if empty := settingsPage(tray.State{Status: status, Server: server}); !slices.Contains(textsOf(empty), want) {
			t.Errorf("status %d: %q", status, textsOf(empty))
		}
	}
}

func TestOnlyAPairedMacNobodyUsesCanBeUnpaired(t *testing.T) {
	for status, want := range map[tray.Status]bool{
		tray.StatusUnpaired: false, tray.StatusOffline: true, tray.StatusReady: true, tray.StatusConnected: false,
	} {
		offered := slices.ContainsFunc(buttonsOf(settingsPage(tray.State{Status: status, Server: server})),
			func(press button) bool { return press.Command == commandUnpair })
		if offered != want {
			t.Errorf("status %d: offered %v", status, offered)
		}
	}
}

func TestSettingsOfferOnlyWhatIsPossible(t *testing.T) {
	fixed := settingsPage(tray.State{Status: tray.StatusReady, Server: "https://desk.example.com:8443"})
	if len(buttonsOf(fixed)) != 1 || buttonTitled(t, fixed, "Unpair…").Command != commandUnpair || !slices.Contains(textsOf(fixed), "desk.example.com") {
		t.Errorf("fixed %+v", fixed)
	}
	open := settingsPage(tray.State{Server: server, CanChangeServer: true})
	if buttonTitled(t, open, "Change…").Command != commandAskServer {
		t.Errorf("open %+v", open)
	}
	for enabled, payload := range map[bool]string{true: "false", false: "true"} {
		for title, item := range map[string]struct {
			state   tray.State
			command command
		}{
			"Start at login":  {tray.State{CanStartAtLogin: true, StartAtLogin: enabled}, commandSetStartAtLogin},
			"Virtual monitor": {tray.State{CanUseVirtualMonitor: true, VirtualMonitor: enabled}, commandSetVirtualMonitor},
		} {
			first := settingsPage(item.state).Cards[0][0]
			if first.Kind != blockSwitch || first.Text != title || first.On != enabled ||
				first.Buttons[0].Command != item.command || first.Buttons[0].Payload != payload {
				t.Errorf("switch %+v", first)
			}
		}
	}
}

func TestAddressesAreShortened(t *testing.T) {
	for address, want := range map[string]string{
		"https://desk.example.com":     "desk.example.com/pair",
		"https://desk.example.com/":    "desk.example.com/pair",
		"http://localhost:8787":        "localhost:8787/pair",
		"https://example.com/opendesk": "example.com/opendesk/pair",
	} {
		if got := withoutScheme(dashboardPage(address, "pair")); got != want {
			t.Errorf("%s: %s", address, got)
		}
	}
	if got := hostName("https://desk.example.com:8443/x"); got != "desk.example.com" {
		t.Errorf("host %q", got)
	}
}
