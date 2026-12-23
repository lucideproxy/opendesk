//go:build darwin

package darwin

import (
	"net/url"
	"strconv"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

type tone string

const (
	toneIdle tone = "idle"
	toneGood tone = "good"
	toneWarn tone = "warn"
)

type blockKind string

const (
	blockHeading blockKind = "heading"
	blockText    blockKind = "text"
	blockNote    blockKind = "note"
	blockProblem blockKind = "problem"
	blockCode    blockKind = "code"
	blockField   blockKind = "field"
	blockRow     blockKind = "row"
	blockSwitch  blockKind = "switch"
	blockButtons blockKind = "buttons"
)

type buttonStyle string

const (
	stylePlain   buttonStyle = "plain"
	stylePrimary buttonStyle = "primary"
	styleDanger  buttonStyle = "danger"
)

type button struct {
	Title    string      `json:"title"`
	Command  command     `json:"command"`
	Payload  string      `json:"payload"`
	Style    buttonStyle `json:"style"`
	Feedback string      `json:"feedback"`
	Submits  bool        `json:"submits"`
	Disabled bool        `json:"disabled"`
}

type block struct {
	Kind    blockKind `json:"kind"`
	Text    string    `json:"text"`
	Detail  string    `json:"detail"`
	On      bool      `json:"on"`
	Buttons []button  `json:"buttons,omitempty"`
}

type card []block

type page struct {
	Picture string   `json:"picture"`
	Title   string   `json:"title"`
	Status  string   `json:"status"`
	Tone    tone     `json:"tone"`
	Actions []button `json:"actions,omitempty"`
	Cards   []card   `json:"cards,omitempty"`
}

type serverForm struct {
	editing  bool
	checking bool
	failure  string
}

func homePage(state tray.State, granted access, form serverForm) page {
	shown := page{
		Picture: "deskAsleep", Title: displayName(state.MachineName), Tone: toneIdle,
		Status: homeStatus(state, granted), Actions: homeActions(state),
	}
	if online(state.Status) {
		shown.Picture, shown.Tone = "desk", toneGood
	}
	if state.Problem != "" || online(state.Status) && !granted.everything() {
		shown.Tone = toneWarn
	}
	shown.add(problemCard(state))
	shown.add(setupCard(state, form))
	shown.add(noticeCard(state))
	shown.add(permissionCard(granted))
	return shown
}

func (p *page) add(content card) {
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

func homeStatus(state tray.State, granted access) string {
	switch state.Status {
	case tray.StatusConnected:
		return viewerName(state) + " is connected"
	case tray.StatusReady:
		if !granted.everything() {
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
	case state.CanStartOver || !starting(state):
		return "Not paired yet"
	case state.Problem != "":
		return "Couldn't start"
	default:
		return "Starting…"
	}
}

func homeActions(state tray.State) []button {
	switch state.Status {
	case tray.StatusConnected:
		return []button{{Title: "Disconnect", Command: commandDisconnect, Style: styleDanger}}
	case tray.StatusReady, tray.StatusOffline:
		return []button{{Title: "Open Dashboard", Command: commandOpenPage, Payload: dashboardPage(state.Server, "machines"), Style: stylePlain}}
	default:
		return nil
	}
}

func noticeCard(state tray.State) card {
	text := printable(state.Notice)
	if text == "" {
		return nil
	}
	buttons := []button{{Title: "See Who Has Access", Command: commandShowSettings, Style: stylePlain}}
	if state.Status != tray.StatusConnected {
		buttons = append(buttons, button{Title: "It Was Me", Command: commandDismissNotice, Style: stylePlain})
	}
	return card{
		{Kind: blockHeading, Text: "Someone new has access"},
		{Kind: blockText, Text: text},
		{Kind: blockButtons, Buttons: buttons},
	}
}

func problemCard(state tray.State) card {
	if state.CanStartOver {
		return card{
			{Kind: blockHeading, Text: "Pair this Mac again"},
			{Kind: blockText, Text: "macOS locks the pairing saved by the previous version. Start over to get a new code, " +
				"then remove the old entry in your dashboard."},
			{Kind: blockButtons, Buttons: []button{{Title: "Start Over…", Command: commandStartOver, Style: stylePrimary}}},
		}
	}
	if text := printable(state.Problem); text != "" {
		return card{{Kind: blockProblem, Text: text}}
	}
	return nil
}

func setupCard(state tray.State, form serverForm) card {
	switch {
	case state.Status == tray.StatusConnected:
		if state.PairingCode != "" || state.RecoveryCode != "" {
			return card{{Kind: blockNote, Text: "Codes are hidden while someone is connected."}}
		}
		return nil
	case starting(state):
		return nil
	case state.NeedsServer || form.editing || form.checking:
		return serverCard(state, form)
	case state.RecoveryCode != "":
		return recoveryCard(state.RecoveryCode)
	case state.Status == tray.StatusUnpaired:
		return pairingCard(state)
	default:
		return nil
	}
}

func serverCard(state tray.State, form serverForm) card {
	content := card{
		{Kind: blockHeading, Text: "Connect to your server"},
		{Kind: blockText, Text: "Enter the web address where you sign in to Dididesk."},
		{Kind: blockField, Text: state.Server, Detail: "https://desk.example.com"},
	}
	switch {
	case form.checking:
		content = append(content, block{Kind: blockNote, Text: "Connecting…"})
	case form.failure != "":
		content = append(content, block{Kind: blockProblem, Text: form.failure})
	}
	connect := button{
		Title: "Connect", Command: commandSubmitServer, Style: stylePrimary, Submits: true, Disabled: form.checking,
	}
	if state.NeedsServer {
		return append(content, block{Kind: blockButtons, Buttons: []button{connect}})
	}
	cancel := button{Title: "Cancel", Command: commandCancelServer, Style: stylePlain, Disabled: form.checking}
	return append(content, block{Kind: blockButtons, Buttons: []button{cancel, connect}})
}

func pairingCard(state tray.State) card {
	heading := block{Kind: blockHeading, Text: "Pair this Mac"}
	if state.PairingCode == "" {
		waiting := card{heading, {Kind: blockNote, Text: "Getting a pairing code…"}}
		if state.Problem == "" {
			return waiting
		}
		return card{heading, {Kind: blockButtons, Buttons: []button{
			{Title: "Change Server…", Command: commandAskServer, Style: stylePlain, Disabled: !state.CanChangeServer},
			{Title: "Try Again", Command: commandPair, Style: stylePrimary},
		}}}
	}
	address := dashboardPage(state.Server, "pair")
	return card{
		heading,
		{Kind: blockText, Text: "Sign in at " + withoutScheme(address) + " and enter this code."},
		{Kind: blockCode, Text: state.PairingCode},
		{Kind: blockButtons, Buttons: []button{
			{Title: "Copy Code", Command: commandCopy, Payload: state.PairingCode, Style: stylePlain, Feedback: "Copied"},
			{Title: "Open Page", Command: commandOpenPage, Payload: address, Style: stylePrimary},
		}},
	}
}

func recoveryCard(code string) card {
	return card{
		{Kind: blockHeading, Text: "Save your recovery code"},
		{Kind: blockText, Text: "You need it to add another browser later. It's shown only once, so keep it somewhere private."},
		{Kind: blockCode, Text: code},
		{Kind: blockButtons, Buttons: []button{
			{Title: "I've Saved It", Command: commandDismissRecoveryCode, Style: stylePlain},
			{Title: "Copy Code", Command: commandCopy, Payload: code, Style: stylePrimary, Feedback: "Copied"},
		}},
	}
}

func permissionCard(granted access) card {
	var content card
	if !granted.screenRecording {
		content = append(content, block{
			Kind: blockRow, Text: "Screen Recording is off",
			Detail:  "Needed to show this screen. Reopen Dididesk after turning it on.",
			Buttons: []button{{Title: "Turn On…", Command: commandAllowScreenRecording, Style: stylePlain}},
		})
	}
	if !granted.accessibility {
		content = append(content, block{
			Kind: blockRow, Text: "Accessibility is off",
			Detail:  "Needed for the mouse and keyboard.",
			Buttons: []button{{Title: "Turn On…", Command: commandAllowAccessibility, Style: stylePlain}},
		})
	}
	return content
}

func settingsPage(state tray.State) page {
	shown := page{Tone: toneIdle}
	shown.add(generalCard(state))
	shown.add(accessCard(state))
	if state.CanRenewRecoveryCode && state.Status != tray.StatusConnected {
		shown.add(card{{
			Kind: blockRow, Text: "Recovery code", Detail: "Lets you add another browser.",
			Buttons: []button{{Title: "New Code…", Command: commandRenewRecoveryCode, Style: stylePlain}},
		}})
	}
	return shown
}

func generalCard(state tray.State) card {
	var content card
	if state.CanStartAtLogin {
		content = append(content, block{
			Kind: blockSwitch, Text: "Start at login", Detail: "Keeps this Mac reachable after a restart.", On: state.StartAtLogin,
			Buttons: []button{{Command: commandSetStartAtLogin, Payload: strconv.FormatBool(!state.StartAtLogin)}},
		})
	}
	if state.CanUseVirtualMonitor {
		content = append(content, block{
			Kind: blockSwitch, Text: "Virtual monitor", Detail: "Shares a separate screen that fits your device.",
			On:      state.VirtualMonitor,
			Buttons: []button{{Command: commandSetVirtualMonitor, Payload: strconv.FormatBool(!state.VirtualMonitor)}},
		})
	}
	server := block{Kind: blockRow, Text: "Server", Detail: hostName(state.Server)}
	if state.Server == "" {
		server.Detail = "Not set"
	}
	if state.CanChangeServer || state.NeedsServer {
		server.Buttons = []button{{Title: "Change…", Command: commandAskServer, Style: stylePlain}}
	}
	return append(content, server)
}

func accessCard(state tray.State) card {
	content := card{{Kind: blockHeading, Text: "Who has access"}}
	for _, entry := range state.Access {
		detail := printable(entry.Fingerprint)
		if !entry.AddedAt.IsZero() {
			detail += "\nAdded " + entry.AddedAt.Local().Format(dateLayout)
		}
		content = append(content, block{
			Kind: blockRow, Text: displayName(entry.Name), Detail: detail,
			Buttons: []button{{Title: "Remove…", Command: commandRemoveAccess, Payload: entry.ID, Style: styleDanger}},
		})
	}
	if len(state.Access) == 0 {
		content = append(content, block{Kind: blockNote, Text: "Nobody yet. Pair this Mac to add your browser."})
	}
	return content
}

func viewerName(state tray.State) string {
	if state.ViewerName == "" {
		return "Someone"
	}
	return displayName(state.ViewerName)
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
		return printable(address)
	}
	return printable(parsed.Host + parsed.Path)
}

func hostName(server string) string {
	address, err := url.Parse(server)
	if err != nil || address.Hostname() == "" {
		return printable(server)
	}
	return printable(address.Hostname())
}
