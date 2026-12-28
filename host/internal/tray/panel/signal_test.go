package panel_test

import (
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

func TestANoticeKeepsTheConnectionStateVisible(t *testing.T) {
	for _, status := range []tray.Status{
		tray.StatusUnpaired, tray.StatusOffline, tray.StatusReady, tray.StatusConnected,
	} {
		quiet := panel.SignalFor(tray.State{Status: status}, nil)
		loud := panel.SignalFor(tray.State{Status: status, Notice: "New pairing"}, nil)
		if quiet.NewAccess || !loud.NewAccess || loud.Dimmed {
			t.Errorf("status %d: %+v then %+v", status, quiet, loud)
		}
		if loud.Kind != quiet.Kind || loud.Description != quiet.Description+", new access to review" {
			t.Errorf("status %d: the notice hides the connection state", status)
		}
	}
}

func TestTheSignalFollowsTheMostImportantThing(t *testing.T) {
	for _, test := range []struct {
		state   tray.State
		missing panel.Card
		want    panel.Signal
	}{
		{tray.State{Status: tray.StatusReady}, nil, panel.Signal{Description: "OpenDesk, Ready"}},
		{tray.State{Status: tray.StatusOffline}, nil, panel.Signal{Description: "OpenDesk, Offline", Dimmed: true}},
		{tray.State{}, nil, panel.Signal{Description: "OpenDesk, Not paired", Dimmed: true}},
		{tray.State{Status: tray.StatusReady, Problem: "x"}, nil, panel.Signal{
			Kind: panel.SignalAttention, Description: "OpenDesk needs attention",
		}},
		{tray.State{Status: tray.StatusReady}, permissions, panel.Signal{
			Kind: panel.SignalAttention, Description: "OpenDesk needs attention",
		}},
		{tray.State{Status: tray.StatusConnected, Problem: "x"}, permissions, panel.Signal{
			Kind: panel.SignalConnected, Description: "OpenDesk, someone is connected",
		}},
	} {
		if got := panel.SignalFor(test.state, test.missing); got != test.want {
			t.Errorf("%+v: signal %+v", test.state, got)
		}
	}
}
