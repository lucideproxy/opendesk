//go:build darwin

package darwin

import "github.com/lucideproxy/opendesk/host/internal/tray"

type command int

const (
	commandNone command = iota
	commandPair
	commandStartOver
	commandDisconnect
	commandDismissRecoveryCode
	commandRenewRecoveryCode
	commandRemoveAccess
	commandDismissNotice
	commandAllowScreenRecording
	commandAllowAccessibility
	commandSetStartAtLogin
	commandSetVirtualMonitor
	commandCopy
	commandAskServer
	commandCancelServer
	commandSubmitServer
	commandOpenPage
	commandShowHome
	commandShowSettings
	commandQuit
)

type item struct {
	title     string
	command   command
	separator bool
}

func menu(state tray.State, granted access) []item {
	items := []item{{title: "Dididesk: " + statusText(state.Status)}}
	if state.Status == tray.StatusConnected {
		items = []item{
			{title: viewerName(state) + " is connected"},
			{title: "Disconnect", command: commandDisconnect},
		}
	}
	if title := attention(state, granted); title != "" {
		items = append(items, item{title: title, command: commandShowHome})
	}
	return append(items,
		item{separator: true},
		item{title: "Open Dididesk", command: commandShowHome},
		item{title: "Settings…", command: commandShowSettings},
		item{separator: true},
		item{title: "Quit Dididesk", command: commandQuit},
	)
}

func attention(state tray.State, granted access) string {
	switch {
	case printable(state.Notice) != "":
		return "Someone new has access…"
	case state.Problem != "":
		return "Something needs your attention…"
	case !granted.screenRecording:
		return "Screen Recording is off…"
	case !granted.accessibility:
		return "Accessibility is off…"
	default:
		return ""
	}
}

func statusText(status tray.Status) string {
	switch status {
	case tray.StatusUnpaired:
		return "Not paired"
	case tray.StatusOffline:
		return "Offline"
	case tray.StatusReady:
		return "Ready"
	case tray.StatusConnected:
		return "Connected"
	default:
		return "Unknown status"
	}
}
