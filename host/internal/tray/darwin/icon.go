//go:build darwin

package darwin

import "github.com/lucideproxy/opendesk/host/internal/tray/panel"

type icon struct {
	asset       string
	symbol      string
	title       string
	description string
	dimmed      bool
}

func iconFor(signal panel.Signal) icon {
	image := icon{description: signal.Description, dimmed: signal.Dimmed}
	switch signal.Kind {
	case panel.SignalConnected:
		image.asset, image.symbol = "trayConnectedTemplate", "eye.circle.fill"
	case panel.SignalAttention:
		image.symbol = "exclamationmark.triangle"
	default:
		image.asset, image.symbol = "trayTemplate", "display"
	}
	if signal.NewAccess {
		image.title = "New access"
	}
	return image
}
