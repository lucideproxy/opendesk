//go:build darwin

package darwin

import "github.com/lucideproxy/opendesk/host/internal/tray/panel"

var words = panel.Words{
	ThisMachine:   "this Mac",
	LockedPairing: "macOS locks the pairing saved by the previous version.",
	StartAtLogin:  "Start at login",
	FitScreen:     "Virtual monitor",
	HowItFits:     "Shares a separate screen that fits your device.",
}
