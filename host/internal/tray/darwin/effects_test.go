//go:build darwin

package darwin

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

type recorder struct {
	events chan string
	asked  []confirmation
	answer bool
}

func newRecorder() *recorder { return &recorder{events: make(chan string, 32), answer: true} }

func (r *recorder) effects() effects {
	record := func(name string) func() { return func() { r.events <- name } }
	return effects{
		actions: tray.Actions{
			StartOver:         record("start over"),
			Pair:              record("pair"),
			Unpair:            record("unpair"),
			Disconnect:        record("disconnect"),
			RemoveAccess:      func(id string) { r.events <- "remove " + id },
			DismissNotice:     record("dismiss notice"),
			SetStartAtLogin:   func(on bool) { r.events <- "start at login " + strconv.FormatBool(on) },
			SetVirtualMonitor: func(on bool) { r.events <- "virtual monitor " + strconv.FormatBool(on) },
			Quit:              record("quit"),
		},
		copy:    func(text string) { r.events <- "copy " + text },
		openURL: func(url string) { r.events <- "open " + url },
		confirm: func(asked confirmation) bool {
			r.asked = append(r.asked, asked)
			return r.answer
		},
		requestScreenRecording: record("ask for screen recording"),
		requestAccessibility:   record("ask for accessibility"),
		editServer:             record("edit server"),
		keepServer:             record("keep server"),
		submitServer:           func(address string) { r.events <- "submit " + address },
		showHome:               record("show home"),
		showSettings:           record("show settings"),
	}
}

func (r *recorder) expect(t *testing.T, want ...string) {
	t.Helper()
	var got []string
	for range want {
		got = append(got, receive(t, r.events))
	}
	select {
	case extra := <-r.events:
		got = append(got, extra)
	case <-time.After(20 * time.Millisecond):
	}
	if !slices.Equal(got, want) {
		t.Errorf("effects %q, want %q", got, want)
	}
}

func (r *recorder) expectAnyOrder(t *testing.T, want ...string) {
	t.Helper()
	var got []string
	for range want {
		got = append(got, receive(t, r.events))
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("effects %q, want %q", got, want)
	}
}

func TestAClickAsksForThePermissionThenOpensItsPane(t *testing.T) {
	const base = "open x-apple.systempreferences:com.apple.settings.PrivacySecurity.extension?"
	r := newRecorder()
	r.effects().perform(commandAllowScreenRecording, "", tray.State{})
	r.expect(t, "ask for screen recording", base+"Privacy_ScreenCapture")
	r.effects().perform(commandAllowAccessibility, "", tray.State{})
	r.expect(t, "ask for accessibility", base+"Privacy_Accessibility")
}

func TestWindowButtonsReachTheirEffects(t *testing.T) {
	r := newRecorder()
	for _, press := range []struct {
		command command
		payload string
	}{
		{commandAskServer, ""}, {commandCancelServer, ""}, {commandSubmitServer, "desk.example.com"},
		{commandOpenPage, "https://desk.example.com/pair"}, {commandShowHome, ""}, {commandShowSettings, ""},
		{commandCopy, "CODE"},
	} {
		r.effects().perform(press.command, press.payload, tray.State{})
	}
	r.expect(t, "edit server", "keep server", "submit desk.example.com", "open https://desk.example.com/pair",
		"show home", "show settings", "copy CODE")
}

func TestRemovingAccessNeedsConfirmation(t *testing.T) {
	state := tray.State{Access: []tray.Access{
		{ID: "keep", Name: "Mine", Fingerprint: "1111"},
		{ID: "drop", Name: "Stranger", Fingerprint: "2222"},
		{ID: "service", Name: "Paired service", Fingerprint: "3333", IsService: true},
	}}
	r := newRecorder()
	r.answer = false
	r.effects().perform(commandRemoveAccess, "drop", state)
	r.expect(t)

	r.answer = true
	r.effects().perform(commandRemoveAccess, "drop", state)
	r.expect(t, "remove drop")

	asked := r.asked[len(r.asked)-1]
	if !strings.Contains(asked.question, "Stranger") ||
		asked.detail != "Fingerprint 2222. It can't connect until it signs in again." {
		t.Errorf("asked %+v", asked)
	}

	r.effects().perform(commandRemoveAccess, "service", state)
	r.expect(t, "remove service")
	if asked = r.asked[len(r.asked)-1]; !strings.Contains(asked.detail, "until you pair this Mac again") {
		t.Errorf("asked %+v", asked)
	}

	r.asked = nil
	r.effects().perform(commandRemoveAccess, "gone", state)
	r.expect(t)
	if len(r.asked) != 0 {
		t.Errorf("asked about an entry that no longer exists: %+v", r.asked)
	}
}

func TestStartingOverNeedsConfirmation(t *testing.T) {
	r := newRecorder()
	r.answer = false
	r.effects().perform(commandStartOver, "", tray.State{})
	r.expect(t)

	r.answer = true
	r.effects().perform(commandStartOver, "", tray.State{})
	r.expect(t, "start over")
}

func TestUnpairingNeedsConfirmation(t *testing.T) {
	r := newRecorder()
	r.answer = false
	r.effects().perform(commandUnpair, "", tray.State{})
	r.expect(t)

	r.answer = true
	r.effects().perform(commandUnpair, "", tray.State{})
	r.expect(t, "unpair")
	if asked := r.asked[len(r.asked)-1]; !strings.Contains(asked.detail, "until you pair it again") {
		t.Errorf("asked %+v", asked)
	}
}

func TestCommandsWithoutAnActionDoNothing(t *testing.T) {
	quiet := newRecorder().effects()
	quiet.actions = tray.Actions{}
	state := tray.State{Access: []tray.Access{{ID: "1"}}}
	for _, chosen := range []command{
		commandPair, commandStartOver, commandUnpair, commandDisconnect,
		commandRemoveAccess, commandDismissNotice, commandSetStartAtLogin, commandSetVirtualMonitor, commandQuit, commandNone,
	} {
		quiet.perform(chosen, "1", state)
	}
}
