package platform

import (
	"github.com/lucideproxy/opendesk/host/internal/tray"
	traywindows "github.com/lucideproxy/opendesk/host/internal/tray/windows"
)

func (n native) Tray() (tray.Tray, error) { return traywindows.New(n.startedAtLogin), nil }
