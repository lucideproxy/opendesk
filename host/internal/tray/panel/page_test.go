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
	server = "https://desk.example.com"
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
		{tray.State{NeedsServer: true}, permissions, "deskAsleep", "Not signed in", panel.ToneIdle},
		{tray.State{Server: server}, permissions, "deskAsleep", "Not signed in", panel.ToneIdle},
		{tray.State{Server: server, PairingWithApp: true}, nil, "deskAsleep", "Not paired", panel.ToneIdle},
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
		{"another build", tray.State{CanStartOver: true, Problem: "x"}, []string{"Sign in on this Mac again"}},
		{"no server", tray.State{NeedsServer: true, CanChangeServer: true}, []string{"Connect to your server"}},
		{"unpaired", tray.State{Server: server, SignInURL: "CODE"}, []string{"Sign in on this Mac", "Pair with another app"}},
		{"another app", tray.State{Server: server, PairingWithApp: true, PairingCode: "CODE"}, []string{"Pair with another app"}},
		{"just paired", tray.State{Status: tray.StatusReady, Server: server, Notice: "x"}, []string{"Someone new has access"}},
	} {
		if got := headings(home(test.state)); !slices.Equal(got, test.want) {
			t.Errorf("%s: %q", test.name, got)
		}
	}
}

func TestSignInOnlyOpensTheBrowser(t *testing.T) {
	for _, address := range []string{server + "/add#login=FIRST.secret", server + "/add#login=OTHER.secret"} {
		got := home(tray.State{Server: server, SignInURL: address})
		if strings.Contains(strings.Join(paneltest.Texts(got), " "), "secret") {
			t.Fatal("authorization was shown as text")
		}
		for _, button := range paneltest.Buttons(got) {
			if button.Command == panel.CommandCopy {
				t.Fatal("authorization can be copied")
			}
		}
		if press := buttonTitled(t, got, "Sign In"); press.Command != panel.CommandOpenPage || press.Payload != address {
			t.Fatal("sign-in does not open the current authorization")
		}
	}
}

func TestAnotherAppIsOfferedBesideSigningIn(t *testing.T) {
	got := home(tray.State{Server: server, SignInURL: server + "/add#login=FIRST.secret"})
	if press := buttonTitled(t, got, "Show Code…"); press.Command != panel.CommandPairWithApp || press.Style != panel.StylePlain || press.Payload != "" {
		t.Errorf("offer %+v", press)
	}
	if buttonTitled(t, got, "Sign In").Style != panel.StylePrimary {
		t.Error("signing in is no longer the main choice")
	}
}

func TestACodeForAnotherAppSaysWhereAndUntilWhenItWorks(t *testing.T) {
	const code = "ABCDE-FGHJK-MNPQR-STVWX"
	state := tray.State{
		Server: server, CanChangeServer: true, PairingWithApp: true, PairingCode: code,
		CodeExpiresAt: time.Date(2026, time.December, 31, 14, 5, 0, 0, time.Local),
	}
	got := home(state)
	for _, want := range []string{code, "Enter this code in the app you're signed in to. The app has to use desk.example.com, and the code works once, until 2:05 PM."} {
		if !slices.Contains(paneltest.Texts(got), want) {
			t.Errorf("page lacks %q: %q", want, paneltest.Texts(got))
		}
	}
	if press := buttonTitled(t, got, "Copy Code"); press.Command != panel.CommandCopy || press.Payload != code || press.Feedback == "" {
		t.Errorf("copy %+v", press)
	}
	if buttonTitled(t, got, "Sign In Instead").Command != panel.CommandPair {
		t.Error("there is no way back to signing in")
	}
	for _, press := range paneltest.Buttons(got) {
		if press.Command == panel.CommandOpenPage {
			t.Errorf("the code page opens %q", press.Payload)
		}
	}
}

func TestAnExpiredCodeIsReplacedOnlyByChoice(t *testing.T) {
	waiting := home(tray.State{Server: server, PairingWithApp: true})
	if len(paneltest.Buttons(waiting)) != 0 || !slices.Contains(paneltest.Texts(waiting), "Getting a code…") {
		t.Errorf("waiting %+v", waiting)
	}
	expired := home(tray.State{Server: server, PairingWithApp: true, Problem: "Pairing code expired."})
	if buttonTitled(t, expired, "New Code").Command != panel.CommandPairWithApp ||
		buttonTitled(t, expired, "Sign In Instead").Command != panel.CommandPair {
		t.Errorf("expired %+v", expired)
	}
}

func TestAComputerAddedByAnAppMentionsNoAccount(t *testing.T) {
	state := tray.State{Status: tray.StatusReady, Server: server, Access: []tray.Access{{ID: "1", Name: "Paired service", IsService: true}}}
	if actions := home(state).Actions; len(actions) != 0 {
		t.Errorf("offers %+v", actions)
	}
	if texts := paneltest.Texts(panel.SettingsPage(words, state)); !slices.Contains(texts, "Nobody can connect until you pair it again.") {
		t.Errorf("settings %q", texts)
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
	for _, state := range []tray.State{
		{SignInURL: pairing}, {SignInURL: pairing, NeedsServer: true, Notice: "x"}, {PairingCode: pairing, PairingWithApp: true},
	} {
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
		if !slices.Contains(paneltest.Texts(home(state)), "Sign-in is unavailable while someone is connected.") {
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
		tray.StatusUnpaired: "Nobody yet. Sign in on this Mac to add it to your account.",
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

func TestSoundCanOnlyBeTurnedOffWhileSomeoneIsConnected(t *testing.T) {
	for _, state := range []tray.State{{SoundSharing: true}, {SoundUnsaved: "Disk full."}, {}} {
		state.Status, state.Server, state.CanShareSound = tray.StatusConnected, server, true
		got := panel.SettingsPage(words, state)
		var offered []string
		for _, press := range paneltest.Buttons(got) {
			if press.Command == panel.CommandSetSoundSharing {
				offered = append(offered, press.Payload)
			}
		}
		if state.SoundSharing && !slices.Equal(offered, []string{"false"}) || !state.SoundSharing && len(offered) != 0 {
			t.Errorf("%+v offers %q", state, offered)
		}
		explained := strings.Contains(strings.Join(paneltest.Texts(got), " "), "Disconnect them first.")
		if explained == state.SoundSharing {
			t.Errorf("%+v explains the restriction: %v", state, explained)
		}
		if retry := slices.Contains(paneltest.Texts(got), "Try Again"); retry != (state.SoundUnsaved != "") {
			t.Errorf("%+v offers another try: %v", state, retry)
		}
	}
}

func TestAnUnsavedSoundSettingIsShownBesideItsSwitch(t *testing.T) {
	const unsaved = "The sound setting isn't saved: disk full."
	state := tray.State{Status: tray.StatusReady, Server: server, CanShareSound: true, Problem: "Something else."}
	if saved := panel.SettingsPage(words, state); saved.Cards[0][1].Text != "Server" {
		t.Errorf("a saved setting shows %+v", saved.Cards[0])
	}
	state.SoundUnsaved = unsaved
	general := panel.SettingsPage(words, state).Cards[0]
	want := panel.Card{
		{Kind: panel.KindProblem, Text: unsaved},
		{Kind: panel.KindButtons, Buttons: []panel.Button{{Title: "Try Again", Command: panel.CommandSaveSoundSharing, Style: panel.StylePlain}}},
	}
	if general[0].Text != "Share sound" || !reflect.DeepEqual(general[1:3], want) {
		t.Errorf("shows %+v", general)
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
			"Share sound":     {tray.State{CanShareSound: true, SoundSharing: enabled}, panel.CommandSetSoundSharing},
		} {
			first := panel.SettingsPage(words, item.state).Cards[0][0]
			if first.Kind != panel.KindSwitch || first.Text != title || first.On != enabled ||
				first.Buttons[0].Command != item.command || first.Buttons[0].Payload != payload {
				t.Errorf("switch %+v", first)
			}
		}
	}
}
