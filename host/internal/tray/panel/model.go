package panel

import "github.com/lucideproxy/opendesk/host/internal/tray"

type Command int

const (
	CommandNone Command = iota
	CommandPair
	CommandPairWithApp
	CommandStartOver
	CommandUnpair
	CommandDisconnect
	CommandRemoveAccess
	CommandDismissNotice
	CommandSetStartAtLogin
	CommandSetVirtualMonitor
	CommandSetSoundSharing
	CommandSaveSoundSharing
	CommandSetAutomaticUpdates
	CommandCheckForUpdates
	CommandInstallUpdate
	CommandCopy
	CommandAskServer
	CommandCancelServer
	CommandSubmitServer
	CommandOpenPage
	CommandShowHome
	CommandShowSettings
	CommandQuit
	FirstSystemCommand
)

type Item struct {
	Title     string
	Command   Command
	Separator bool
}

func Menu(state tray.State, missing Card) []Item {
	items := []Item{{Title: "OpenDesk: " + statusText(state.Status)}}
	if state.Status == tray.StatusConnected {
		items = []Item{
			{Title: viewerName(state) + " is connected"},
			{Title: "Disconnect", Command: CommandDisconnect},
		}
	}
	if title := attention(state, missing); title != "" {
		items = append(items, Item{Title: title, Command: CommandShowHome})
	}
	return append(items,
		Item{Separator: true},
		Item{Title: "Open OpenDesk", Command: CommandShowHome},
		Item{Title: "Settings…", Command: CommandShowSettings},
		Item{Separator: true},
		Item{Title: "Quit OpenDesk", Command: CommandQuit},
	)
}

func attention(state tray.State, missing Card) string {
	switch {
	case Printable(state.Notice) != "":
		return "Someone new has access…"
	case state.Problem != "":
		return "Something needs your attention…"
	case len(missing) > 0:
		return missing[0].Text + "…"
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
