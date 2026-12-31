package panel

import (
	"net/url"
	"strconv"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

type Tone string

const (
	ToneIdle Tone = "idle"
	ToneGood Tone = "good"
	ToneWarn Tone = "warn"
)

type Kind string

const (
	KindHeading Kind = "heading"
	KindText    Kind = "text"
	KindNote    Kind = "note"
	KindProblem Kind = "problem"
	KindCode    Kind = "code"
	KindField   Kind = "field"
	KindRow     Kind = "row"
	KindSwitch  Kind = "switch"
	KindButtons Kind = "buttons"
)

type Style string

const (
	StylePlain   Style = "plain"
	StylePrimary Style = "primary"
	StyleDanger  Style = "danger"
)

type Button struct {
	Title    string  `json:"title"`
	Command  Command `json:"command"`
	Payload  string  `json:"payload"`
	Style    Style   `json:"style"`
	Feedback string  `json:"feedback"`
	Submits  bool    `json:"submits"`
	Disabled bool    `json:"disabled"`
}

type Block struct {
	Kind    Kind     `json:"kind"`
	Text    string   `json:"text"`
	Detail  string   `json:"detail"`
	On      bool     `json:"on"`
	Buttons []Button `json:"buttons,omitempty"`
}

type Card []Block

type Page struct {
	Picture string   `json:"picture"`
	Title   string   `json:"title"`
	Status  string   `json:"status"`
	Tone    Tone     `json:"tone"`
	Actions []Button `json:"actions,omitempty"`
	Cards   []Card   `json:"cards,omitempty"`
}

type ServerForm struct {
	Editing  bool
	Checking bool
	Failure  string
}

func HomePage(words Words, state tray.State, missing Card, form ServerForm) Page {
	shown := Page{
		Picture: "deskAsleep", Title: DisplayName(state.MachineName), Tone: ToneIdle,
		Status: homeStatus(state, missing), Actions: homeActions(state),
	}
	if online(state.Status) {
		shown.Picture, shown.Tone = "desk", ToneGood
	}
	if state.Problem != "" || online(state.Status) && len(missing) > 0 {
		shown.Tone = ToneWarn
	}
	shown.add(problemCard(words, state))
	shown.add(setupCard(words, state, form))
	shown.add(noticeCard(state))
	shown.add(missing)
	return shown
}

func (p *Page) add(content Card) {
	if len(content) > 0 {
		p.Cards = append(p.Cards, content)
	}
}

func starting(state tray.State) bool {
	return state.Status == tray.StatusUnpaired && !state.NeedsServer && state.Server == ""
}

func online(status tray.Status) bool {
	return status == tray.StatusReady || status == tray.StatusConnected
}

func homeStatus(state tray.State, missing Card) string {
	switch state.Status {
	case tray.StatusConnected:
		return viewerName(state) + " is connected"
	case tray.StatusReady:
		if len(missing) > 0 {
			return "Needs your permission"
		}
		return "Ready to connect"
	case tray.StatusOffline:
		return "Offline, trying to reconnect"
	default:
		return setupStatus(state)
	}
}

func setupStatus(state tray.State) string {
	switch {
	case state.PairingWithApp:
		return "Not paired"
	case state.CanStartOver || !starting(state):
		return "Not signed in"
	case state.Problem != "":
		return "Couldn't start"
	default:
		return "Starting…"
	}
}

func homeActions(state tray.State) []Button {
	switch state.Status {
	case tray.StatusConnected:
		return []Button{{Title: "Disconnect", Command: CommandDisconnect, Style: StyleDanger}}
	case tray.StatusReady, tray.StatusOffline:
		if addedByService(state.Access) {
			return nil
		}
		return []Button{{Title: "Open Dashboard", Command: CommandOpenPage, Payload: dashboardPage(state.Server, "machines"), Style: StylePlain}}
	default:
		return nil
	}
}

func noticeCard(state tray.State) Card {
	text := Printable(state.Notice)
	if text == "" {
		return nil
	}
	buttons := []Button{{Title: "See Who Has Access", Command: CommandShowSettings, Style: StylePlain}}
	if state.Status != tray.StatusConnected {
		buttons = append(buttons, Button{Title: "It Was Me", Command: CommandDismissNotice, Payload: state.NoticeID, Style: StylePlain})
	}
	return Card{
		{Kind: KindHeading, Text: "Someone new has access"},
		{Kind: KindText, Text: text},
		{Kind: KindButtons, Buttons: buttons},
	}
}

func problemCard(words Words, state tray.State) Card {
	if state.CanStartOver {
		return Card{
			{Kind: KindHeading, Text: "Sign in on " + words.ThisMachine + " again"},
			{Kind: KindText, Text: words.LockedPairing + " Start over to sign in again, " +
				"then remove the old entry in your dashboard."},
			{Kind: KindButtons, Buttons: []Button{{Title: "Start Over…", Command: CommandStartOver, Style: StylePrimary}}},
		}
	}
	if text := Printable(state.Problem); text != "" {
		return Card{{Kind: KindProblem, Text: text}}
	}
	return nil
}

func setupCard(words Words, state tray.State, form ServerForm) Card {
	switch {
	case state.Status == tray.StatusConnected:
		if offerIn(state) != "" {
			return Card{{Kind: KindNote, Text: "Sign-in is unavailable while someone is connected."}}
		}
		return nil
	case starting(state):
		return nil
	case state.NeedsServer || form.Editing || form.Checking:
		return serverCard(state, form)
	case state.Status != tray.StatusUnpaired:
		return nil
	case state.PairingWithApp:
		return appCard(state)
	default:
		return pairingCard(words, state)
	}
}

func serverCard(state tray.State, form ServerForm) Card {
	content := Card{
		{Kind: KindHeading, Text: "Connect to your server"},
		{Kind: KindText, Text: "Enter the web address where you sign in to OpenDesk."},
		{Kind: KindField, Text: state.Server, Detail: "https://desk.example.com"},
	}
	switch {
	case form.Checking:
		content = append(content, Block{Kind: KindNote, Text: "Connecting…"})
	case form.Failure != "":
		content = append(content, Block{Kind: KindProblem, Text: form.Failure})
	}
	connect := Button{
		Title: "Connect", Command: CommandSubmitServer, Style: StylePrimary, Submits: true, Disabled: form.Checking,
	}
	if state.NeedsServer {
		return append(content, Block{Kind: KindButtons, Buttons: []Button{connect}})
	}
	cancel := Button{Title: "Cancel", Command: CommandCancelServer, Style: StylePlain, Disabled: form.Checking}
	return append(content, Block{Kind: KindButtons, Buttons: []Button{cancel, connect}})
}

func pairingCard(words Words, state tray.State) Card {
	heading := Block{Kind: KindHeading, Text: "Sign in on " + words.ThisMachine}
	if state.SignInURL == "" {
		waiting := Card{heading, {Kind: KindNote, Text: "Preparing sign-in…"}}
		if state.Problem == "" {
			return waiting
		}
		return Card{heading, {Kind: KindButtons, Buttons: []Button{
			{Title: "Change Server…", Command: CommandAskServer, Style: StylePlain, Disabled: !state.CanChangeServer},
			{Title: "Try Again", Command: CommandPair, Style: StylePrimary},
		}}}
	}
	return Card{
		heading,
		{Kind: KindText, Text: "Continue in your browser at " + withoutScheme(state.Server) + ". Use the same account on your other devices."},
		{Kind: KindButtons, Buttons: []Button{
			{Title: "Change Server…", Command: CommandAskServer, Style: StylePlain, Disabled: !state.CanChangeServer},
			{Title: "Sign In", Command: CommandOpenPage, Payload: state.SignInURL, Style: StylePrimary},
		}},
		{
			Kind: KindRow, Text: "Pair with another app", Detail: "For an app with its own login.",
			Buttons: []Button{{Title: "Show Code…", Command: CommandPairWithApp, Style: StylePlain}},
		},
	}
}

func appCard(state tray.State) Card {
	heading := Block{Kind: KindHeading, Text: "Pair with another app"}
	signIn := Button{Title: "Sign In Instead", Command: CommandPair, Style: StylePlain}
	if state.PairingCode == "" {
		if state.Problem == "" {
			return Card{heading, {Kind: KindNote, Text: "Getting a code…"}}
		}
		return Card{heading, {Kind: KindButtons, Buttons: []Button{
			signIn,
			{Title: "New Code", Command: CommandPairWithApp, Style: StylePrimary},
		}}}
	}
	return Card{
		heading,
		{Kind: KindText, Text: "Enter this code in the app you're signed in to. The app has to use " + withoutScheme(state.Server) +
			", and the code works once, until " + state.CodeExpiresAt.Local().Format(timeLayout) + "."},
		{Kind: KindCode, Text: state.PairingCode},
		{Kind: KindButtons, Buttons: []Button{
			signIn,
			{Title: "Copy Code", Command: CommandCopy, Payload: state.PairingCode, Style: StylePrimary, Feedback: "Copied"},
		}},
	}
}

func SettingsPage(words Words, state tray.State) Page {
	shown := Page{Tone: ToneIdle}
	shown.add(generalCard(words, state))
	shown.add(versionCard(state))
	shown.add(accessCard(words, state))
	if state.Status == tray.StatusReady || state.Status == tray.StatusOffline {
		shown.add(Card{{
			Kind: KindRow, Text: "Unpair " + words.ThisMachine, Detail: untilPairedAgain(state.Access),
			Buttons: []Button{{Title: "Unpair…", Command: CommandUnpair, Style: StyleDanger}},
		}})
	}
	return shown
}

func generalCard(words Words, state tray.State) Card {
	var content Card
	if state.CanStartAtLogin {
		content = append(content, Block{
			Kind: KindSwitch, Text: words.StartAtLogin, Detail: "Keeps " + words.ThisMachine + " reachable after a restart.",
			On:      state.StartAtLogin,
			Buttons: []Button{{Command: CommandSetStartAtLogin, Payload: strconv.FormatBool(!state.StartAtLogin)}},
		})
	}
	if state.CanUseVirtualMonitor {
		content = append(content, Block{
			Kind: KindSwitch, Text: words.FitScreen, Detail: words.HowItFits,
			On:      state.VirtualMonitor,
			Buttons: []Button{{Command: CommandSetVirtualMonitor, Payload: strconv.FormatBool(!state.VirtualMonitor)}},
		})
	}
	content = append(content, soundBlocks(words, state)...)
	server := Block{Kind: KindRow, Text: "Server", Detail: hostName(state.Server)}
	if state.Server == "" {
		server.Detail = "Not set"
	}
	if state.CanChangeServer || state.NeedsServer {
		server.Buttons = []Button{{Title: "Change…", Command: CommandAskServer, Style: StylePlain}}
	}
	return append(content, server)
}

func soundBlocks(words Words, state tray.State) Card {
	if !state.CanShareSound {
		return nil
	}
	setting := Block{
		Kind: KindSwitch, Text: "Share sound",
		Detail:  "Lets viewers hear what " + words.ThisMachine + " plays, never its microphone.",
		On:      state.SoundSharing,
		Buttons: []Button{{Command: CommandSetSoundSharing, Payload: strconv.FormatBool(!state.SoundSharing)}},
	}
	if state.Status == tray.StatusConnected && !state.SoundSharing {
		setting = Block{
			Kind: KindRow, Text: "Share sound is off",
			Detail: "You can't turn it on while someone is connected, because they may be the one using " + words.ThisMachine +
				". Disconnect them first.",
		}
	}
	content := Card{setting}
	if text := Printable(state.SoundUnsaved); text != "" {
		content = append(content,
			Block{Kind: KindProblem, Text: text},
			Block{Kind: KindButtons, Buttons: []Button{{Title: "Try Again", Command: CommandSaveSoundSharing, Style: StylePlain}}},
		)
	}
	return content
}

func accessCard(words Words, state tray.State) Card {
	content := Card{{Kind: KindHeading, Text: "Who has access"}}
	for _, entry := range state.Access {
		detail := Printable(entry.Fingerprint)
		if !entry.AddedAt.IsZero() {
			detail += "\nAdded " + entry.AddedAt.Local().Format(dateLayout)
		}
		content = append(content, Block{
			Kind: KindRow, Text: DisplayName(entry.Name), Detail: detail,
			Buttons: []Button{{Title: "Remove…", Command: CommandRemoveAccess, Payload: entry.ID, Style: StyleDanger}},
		})
	}
	if len(state.Access) == 0 {
		content = append(content, Block{Kind: KindNote, Text: "Nobody yet. " + howToGetAccess(words, state)})
	}
	return content
}

func howToGetAccess(words Words, state tray.State) string {
	if state.Status == tray.StatusUnpaired {
		return "Sign in on " + words.ThisMachine + " to add it to your account."
	}
	return "Sign in at " + withoutScheme(state.Server) + " to add a device."
}

func viewerName(state tray.State) string {
	if state.ViewerName == "" {
		return "Someone"
	}
	return DisplayName(state.ViewerName)
}

func dashboardPage(server, page string) string {
	address, err := url.JoinPath(server, url.PathEscape(page))
	if err != nil {
		return server
	}
	return address
}

func withoutScheme(address string) string {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" {
		return Printable(address)
	}
	return Printable(parsed.Host + parsed.Path)
}

func hostName(server string) string {
	address, err := url.Parse(server)
	if err != nil || address.Hostname() == "" {
		return Printable(server)
	}
	return Printable(address.Hostname())
}
