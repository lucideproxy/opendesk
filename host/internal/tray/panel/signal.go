package panel

import "github.com/lucideproxy/opendesk/host/internal/tray"

type SignalKind int

const (
	SignalIdle SignalKind = iota
	SignalConnected
	SignalAttention
)

type Signal struct {
	Kind        SignalKind
	Description string
	NewAccess   bool
	Dimmed      bool
}

func SignalFor(state tray.State, missing Card) Signal {
	signal := statusSignal(state, missing)
	if Printable(state.Notice) != "" {
		signal.NewAccess, signal.Dimmed = true, false
		signal.Description += ", new access to review"
	}
	return signal
}

func statusSignal(state tray.State, missing Card) Signal {
	switch {
	case state.Status == tray.StatusConnected:
		return Signal{Kind: SignalConnected, Description: "OpenDesk, someone is connected"}
	case state.Problem != "" || len(missing) > 0:
		return Signal{Kind: SignalAttention, Description: "OpenDesk needs attention"}
	default:
		return Signal{Description: "OpenDesk, " + statusText(state.Status), Dimmed: state.Status != tray.StatusReady}
	}
}
