package app

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/pairing"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

func (r *testRig) awaitRetirement(t *testing.T) string {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for len(r.server.retirements()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the host never retired its old entry")
		}
		time.Sleep(2 * time.Millisecond)
	}
	return r.server.retirements()[0]
}

func (r *testRig) expectNoRetirement(t *testing.T) {
	t.Helper()
	if retired := r.server.retirements(); len(retired) != 0 {
		t.Fatalf("retired an entry %d times", len(retired))
	}
}

func TestUnpairingRetiresOnlyTheOldEntry(t *testing.T) {
	rig := newRig(t)
	release := make(chan struct{})
	rig.server.onRetire = func(w http.ResponseWriter, _ *http.Request) {
		<-release
		w.WriteHeader(http.StatusNoContent)
	}
	old := rig.pairBefore(t, protocol.IssuerDevice)
	stop := rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	menu.actions.Unpair()
	token := rig.awaitRetirement(t)
	claim, err := trust.VerifyHostToken(token, old.Key.PublicKey(), rig.server.URL+"/api/host/retire", time.Now())
	if err != nil || claim.MachineID != old.ID {
		t.Fatalf("retired %q, %v", claim.MachineID, err)
	}
	if _, err := trust.VerifyHostToken(token, old.Key.PublicKey(), rig.server.URL, time.Now()); !errors.Is(err, trust.ErrTokenAudience) {
		t.Fatalf("the token also works for signaling: %v", err)
	}

	state := menu.await(t, "a new code while the server is slow", hasCode)
	rig.server.claimWith(t, state.SignInURL, rig.trusted(protocol.IssuerDevice))
	menu.await(t, "the host to be ready again", isReady)
	close(release)
	must(t, stop())
	if again, err := rig.vault().Load(); err != nil || again.ID == old.ID || again.Key.PublicKey() == old.Key.PublicKey() {
		t.Fatalf("lost the new pairing: %v", err)
	}
	if retired := rig.server.retirements(); len(retired) != 1 {
		t.Fatalf("retired %d times", len(retired))
	}
	if log := rig.log.String(); strings.Contains(log, token) || !strings.Contains(log, "removed the old entry") {
		t.Fatalf("logged:\n%s", log)
	}
}

func TestUnpairingWorksWhenRetiringFails(t *testing.T) {
	for name, respond := range map[string]http.HandlerFunc{
		"a refusal": func(w http.ResponseWriter, _ *http.Request) {
			answer(w, http.StatusNotFound, map[string]any{"error": map[string]any{"code": "not-found", "message": "x"}})
		},
		"a lost connection":   func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
		"a server that hangs": func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() },
		"a redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/api/host/retire", http.StatusTemporaryRedirect)
		},
	} {
		t.Run(name, func(t *testing.T) {
			rig := newRig(t)
			rig.retireLimit = 200 * time.Millisecond
			rig.server.onRetire = respond
			rig.pairBefore(t, protocol.IssuerDevice)
			stop := rig.start(t)
			menu := rig.system.tray
			menu.await(t, "the host to be ready", isReady)
			menu.actions.Unpair()
			if state := menu.await(t, "a new code", hasCode); state.Status != tray.StatusUnpaired || state.Problem != "" {
				t.Fatalf("shows %+v", state)
			}
			if _, err := rig.vault().Load(); !errors.Is(err, pairing.ErrUnpaired) {
				t.Fatalf("the old pairing is still saved: %v", err)
			}
			rig.awaitRetirement(t)
			must(t, stop())
			if retired := rig.server.retirements(); len(retired) != 1 {
				t.Fatalf("asked %d times", len(retired))
			}
			if !strings.Contains(rig.log.String(), "the old entry may still be in the dashboard") {
				t.Fatalf("logged:\n%s", rig.log.String())
			}
		})
	}
}

func TestQuittingRightAfterUnpairingStillRetires(t *testing.T) {
	rig := newRig(t)
	rig.server.onRetire = func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}
	rig.pairBefore(t, protocol.IssuerDevice)
	stop := rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	menu.actions.Unpair()
	rig.awaitRetirement(t)
	must(t, stop())
	if !strings.Contains(rig.log.String(), "removed the old entry") {
		t.Fatalf("logged:\n%s", rig.log.String())
	}
}

func TestUnpairingRetiresEvenWhileTheKeychainIsLocked(t *testing.T) {
	rig := newRig(t)
	rig.pairBefore(t, protocol.IssuerDevice)
	rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	rig.system.secrets.lockUp(nil, errLocked)
	menu.actions.Unpair()
	rig.awaitRetirement(t)
	menu.await(t, "the warning", func(state tray.State) bool { return strings.Contains(state.Problem, "locked") })
	rig.system.secrets.lockUp(nil, nil)
	menu.await(t, "a new code", hasCode)
}

func TestOnlyUnpairingAnAccountMachineRetiresIt(t *testing.T) {
	for name, check := range map[string]struct {
		kind protocol.IssuerKind
		act  func(*testing.T, *testRig, tray.State)
		done func(tray.State) bool
	}{
		"quitting": {kind: protocol.IssuerDevice, done: isReady},
		"a removal by the server": {
			kind: protocol.IssuerDevice, done: hasCode,
			act: func(_ *testing.T, rig *testRig, _ tray.State) {
				rig.server.change(func(s *fakeServer) { _ = s.conn.Close(closeRemoved, "") })
			},
		},
		"a lost connection": {
			kind: protocol.IssuerDevice, done: func(state tray.State) bool { return state.Status == tray.StatusOffline },
			act: func(_ *testing.T, rig *testRig, _ tray.State) {
				rig.server.change(func(s *fakeServer) { _ = s.conn.CloseNow() })
			},
		},
		"removing every browser": {
			kind: protocol.IssuerDevice, done: func(state tray.State) bool { return len(state.Access) == 0 },
			act: func(_ *testing.T, rig *testRig, state tray.State) {
				rig.system.tray.actions.RemoveAccess(state.Access[0].ID)
			},
		},
		"a project losing access": {
			kind: protocol.IssuerProject, done: hasCode,
			act: func(_ *testing.T, rig *testRig, state tray.State) {
				rig.system.tray.actions.RemoveAccess(state.Access[0].ID)
			},
		},
		"unpairing from a project": {
			kind: protocol.IssuerProject, done: hasCode,
			act: func(_ *testing.T, rig *testRig, _ tray.State) { rig.system.tray.actions.Unpair() },
		},
	} {
		t.Run(name, func(t *testing.T) {
			rig := newRig(t)
			rig.pairBefore(t, check.kind)
			stop := rig.start(t)
			state := rig.system.tray.await(t, "the host to be ready", isReady)
			if check.act != nil {
				check.act(t, rig, state)
			}
			rig.system.tray.await(t, name, check.done)
			must(t, stop())
			rig.expectNoRetirement(t)
		})
	}
}

func TestResettingDoesNotRetire(t *testing.T) {
	rig := newRig(t)
	rig.pairBefore(t, protocol.IssuerDevice)
	must(t, Reset(rig.options, rig.system))
	rig.expectNoRetirement(t)
}
