package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/pairing"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/tray"
)

func showsCode(state tray.State) bool { return state.PairingCode != "" }

func (r *testRig) askForCode(t *testing.T) tray.State {
	t.Helper()
	menu := r.system.tray
	if state := menu.await(t, "a sign-in link", hasCode); state.PairingWithApp || showsCode(state) {
		t.Fatalf("offers a code before anyone asked: %+v", state)
	}
	menu.actions.PairWithApp()
	state := menu.await(t, "a pairing code", showsCode)
	if !state.PairingWithApp || hasCode(state) || state.Status != tray.StatusUnpaired {
		t.Fatalf("shows %+v", state)
	}
	if left := time.Until(state.CodeExpiresAt); left <= 0 || left > pairing.Lifetime {
		t.Fatalf("the code lasts %s", left)
	}
	return state
}

func TestAnotherAppPairsWithACode(t *testing.T) {
	rig := newRig(t)
	rig.start(t)
	menu := rig.system.tray
	code := rig.askForCode(t).PairingCode
	rig.server.claimWith(t, code, rig.trusted(protocol.IssuerProject))
	state := menu.await(t, "the host to be ready", isReady)
	if state.PairingWithApp || showsCode(state) || len(state.Access) != 1 || !state.Access[0].IsService || state.Notice == "" {
		t.Fatalf("shows %+v", state)
	}
	machine, err := rig.vault().Load()
	must(t, err)
	if machine.Access.BelongsToAccount() {
		t.Fatal("the app's computer belongs to an account")
	}
	if offer, ok := rig.server.request(t, machine.ID, rig.issuer).(protocol.SessionOffer); !ok {
		t.Fatalf("answered with %+v", offer)
	}
	if printed := rig.log.String() + rig.output.String(); strings.Contains(printed, code) {
		t.Fatal("the code was logged")
	}
	menu.actions.Unpair()
	if state = menu.await(t, "a sign-in link", hasCode); state.PairingWithApp || showsCode(state) {
		t.Fatalf("shows %+v", state)
	}
}

func TestACodeForAnotherAppCannotAddAnAccount(t *testing.T) {
	rig := newRig(t)
	rig.start(t)
	menu := rig.system.tray
	first := rig.askForCode(t)
	rig.server.claimWith(t, first.PairingCode, rig.trusted(protocol.IssuerDevice))
	state := menu.await(t, "the warning", func(state tray.State) bool { return state.Problem != "" })
	if state.Status != tray.StatusUnpaired || len(state.Access) != 0 || state.PairingCode == first.PairingCode {
		t.Fatalf("shows %+v", state)
	}
	if _, err := rig.vault().Load(); !errors.Is(err, pairing.ErrUnpaired) {
		t.Fatalf("saved the pairing: %v", err)
	}
}

func TestAnExpiredCodeWaitsForTheUser(t *testing.T) {
	rig := newRig(t)
	rig.start(t)
	menu := rig.system.tray
	first := rig.askForCode(t)
	rig.server.change(func(s *fakeServer) { s.expired = true })
	state := menu.await(t, "the code to go", func(state tray.State) bool { return !showsCode(state) && state.Problem != "" })
	if !state.PairingWithApp || hasCode(state) || !strings.Contains(state.Problem, "expired") {
		t.Fatalf("shows %+v", state)
	}
	created := len(rig.server.pairings())
	time.Sleep(50 * time.Millisecond)
	if again := len(rig.server.pairings()); again != created {
		t.Fatalf("asked for %d more codes by itself", again-created)
	}
	rig.server.change(func(s *fakeServer) { s.expired = false })
	menu.actions.PairWithApp()
	if state = menu.await(t, "another code", showsCode); state.PairingCode == first.PairingCode || state.Problem != "" {
		t.Fatalf("shows %+v", state)
	}
	menu.actions.Pair()
	if state = menu.await(t, "a sign-in link", hasCode); state.PairingWithApp || showsCode(state) {
		t.Fatalf("shows %+v", state)
	}
}

func TestSigningInIsTheDefaultOnANewServerAndAfterARestart(t *testing.T) {
	rig := newRig(t)
	next := newFakeServer(t)
	stop := rig.start(t)
	menu := rig.system.tray
	rig.askForCode(t)
	must(t, menu.actions.SetServer(next.URL))
	state := menu.await(t, "a sign-in link of the next server", hasCode)
	if state.PairingWithApp || showsCode(state) || state.Server != next.URL {
		t.Fatalf("shows %+v", state)
	}
	menu.actions.PairWithApp()
	menu.await(t, "a pairing code", showsCode)
	must(t, stop())
	rig.options.Server = ""
	rig.start(t)
	if state = rig.system.tray.await(t, "a sign-in link after the restart", hasCode); state.PairingWithApp || showsCode(state) {
		t.Fatalf("shows %+v", state)
	}
}

func TestACodeIsHiddenWhileSomeoneIsConnected(t *testing.T) {
	shown := view{started: true, connected: true, withApp: true, pairingCode: "SECRET", signInURL: "SECRET", codeExpiresAt: time.Now()}
	if state := shown.state(); showsCode(state) || hasCode(state) || !state.CodeExpiresAt.IsZero() {
		t.Fatalf("shows %+v", state)
	}
}
