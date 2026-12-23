//go:build darwin

package darwin

import "github.com/lucideproxy/opendesk/host/internal/tray"

type icon struct {
	asset       string
	symbol      string
	title       string
	description string
	dimmed      bool
}

func iconFor(state tray.State, granted access) icon {
	image := statusIcon(state, granted)
	if printable(state.Notice) != "" {
		image.title = "New access"
		image.description += ", new access to review"
		image.dimmed = false
	}
	return image
}

func statusIcon(state tray.State, granted access) icon {
	switch {
	case state.Status == tray.StatusConnected:
		return icon{
			asset:       "trayConnectedTemplate",
			symbol:      "eye.circle.fill",
			description: "Dididesk, someone is connected",
		}
	case state.Problem != "" || !granted.screenRecording || !granted.accessibility:
		return icon{symbol: "exclamationmark.triangle", description: "Dididesk needs attention"}
	default:
		return icon{
			asset:       "trayTemplate",
			symbol:      "display",
			description: "Dididesk, " + statusText(state.Status),
			dimmed:      state.Status != tray.StatusReady,
		}
	}
}
