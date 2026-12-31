//go:build darwin

package darwin

import (
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

func iconOf(state tray.State, granted access) icon {
	return iconFor(panel.SignalFor(state, granted.missing(state)))
}

func TestNoticeMarksTheMenuBarInEveryStatus(t *testing.T) {
	for _, status := range []tray.Status{
		tray.StatusUnpaired, tray.StatusOffline, tray.StatusReady, tray.StatusConnected,
	} {
		quiet := iconOf(tray.State{Status: status}, allGranted)
		loud := iconOf(tray.State{Status: status, Notice: "New pairing"}, allGranted)
		if quiet.title != "" || loud.title != "New access" || loud.dimmed {
			t.Errorf("status %d: %+v then %+v", status, quiet, loud)
		}
		if loud.asset != quiet.asset {
			t.Errorf("status %d: the notice hides the connection state", status)
		}
	}
}

func TestIconChangesWhileSomeoneIsConnected(t *testing.T) {
	ready := iconOf(tray.State{Status: tray.StatusReady}, allGranted)
	connected := iconOf(tray.State{Status: tray.StatusConnected}, allGranted)
	if ready.symbol == connected.symbol || ready.asset == connected.asset {
		t.Error("connected uses the idle picture")
	}
	if iconOf(tray.State{Status: tray.StatusConnected, Problem: "x"}, access{}) != connected {
		t.Error("a problem hides that someone is connected")
	}
	if iconOf(tray.State{Status: tray.StatusReady}, access{accessibility: true}).symbol == ready.symbol {
		t.Error("a missing permission looks like all is well")
	}
	if ready.dimmed || !iconOf(tray.State{Status: tray.StatusOffline}, allGranted).dimmed {
		t.Error("only an idle host that cannot be reached is dimmed")
	}
}
