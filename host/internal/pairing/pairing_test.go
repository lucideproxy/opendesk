package pairing

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

const (
	pairingID = "pairing_0123456789AB"
	testPoll  = 5 * time.Millisecond
	waitLimit = 10 * time.Second
)

var pollToken = strings.Repeat("p", 43)

type fakeServer struct {
	*httptest.Server
	lock      sync.Mutex
	created   []protocol.CreatePairingRequest
	conflicts int
	poll      http.HandlerFunc
	refuse    http.HandlerFunc
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	fake := &fakeServer{poll: respond(http.StatusOK, map[string]any{"status": "pending", "expiresAt": 0})}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/pairings", func(w http.ResponseWriter, r *http.Request) {
		fake.lock.Lock()
		defer fake.lock.Unlock()
		var request protocol.CreatePairingRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		_, token, _ := strings.Cut(r.Header.Get("Authorization"), "Bearer ")
		claim, err := trust.VerifyHostToken(token, request.HostKey, fake.URL, time.Now())
		if err != nil || claim.MachineID != request.MachineID {
			t.Errorf("the pairing came with a token for %q, %v", claim.MachineID, err)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content type is %q", r.Header.Get("Content-Type"))
		}
		fake.created = append(fake.created, request)
		if fake.refuse != nil {
			fake.refuse(w, r)
			return
		}
		if fake.conflicts > 0 {
			fake.conflicts--
			respond(http.StatusConflict, failure("conflict"))(w, r)
			return
		}
		respond(http.StatusCreated, map[string]any{
			"pairingId": pairingID, "pollToken": pollToken, "expiresAt": 1,
		})(w, r)
	})
	mux.HandleFunc("GET /api/pairings/"+pairingID, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+pollToken {
			t.Errorf("poll was not authorized")
		}
		fake.lock.Lock()
		poll := fake.poll
		fake.lock.Unlock()
		poll(w, r)
	})
	fake.Server = httptest.NewServer(mux)
	t.Cleanup(fake.Close)
	return fake
}

func (f *fakeServer) onPoll(handler http.HandlerFunc) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.poll = handler
}

func failure(code string) map[string]any {
	return map[string]any{"error": map[string]any{"code": code, "message": "x"}}
}

func respond(status int, body any) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
}

func claimed(machineID string, issuer trust.Issuer, proof string) http.HandlerFunc {
	return respond(http.StatusOK, map[string]any{
		"status": "claimed", "machineId": machineID,
		"issuerKey": issuer.Key, "issuerKind": issuer.Kind, "claimProof": proof,
	})
}

func testHost() Candidate {
	key := trust.NewSigningKey()
	return Candidate{Key: key, HostIdentity: trust.HostIdentity{
		MachineID: "machine_0123456789AB", HostKey: key.PublicKey(), Name: "Büro", Platform: protocol.PlatformLinux,
	}}
}

func begun(t *testing.T, server *fakeServer, host Candidate) *Pending {
	t.Helper()
	pending, err := Begin(t.Context(), server.URL, host)
	if err != nil {
		t.Fatal(err)
	}
	pending.interval, pending.grace = testPoll, 10*testPoll
	return pending
}

func newIssuer() trust.Issuer {
	return trust.Issuer{
		Key: trust.NewSigningKey().PublicKey(), Kind: protocol.IssuerDevice, SignedInAt: time.Now().UnixMilli(),
	}
}

func proverFor(t *testing.T, code protocol.PairingCode) trust.PairingProver {
	t.Helper()
	prover, err := trust.NewPairingProver(code)
	if err != nil {
		t.Fatal(err)
	}
	return prover
}

func TestPairingPinsTheProvenIssuer(t *testing.T) {
	server, host, issuer := newFakeServer(t), testHost(), newIssuer()
	server.conflicts = 2
	pending := begun(t, server, host)
	sent := server.created[len(server.created)-1]
	if sent.Lookup != pending.Code.Lookup || sent.Name != host.Name || len(server.created) != 3 {
		t.Fatalf("created %+v after %d tries", sent, len(server.created))
	}
	if server.created[0].Lookup == sent.Lookup {
		t.Fatal("a taken lookup was reused")
	}
	typed, err := protocol.ParsePairingCode(pending.Code.Printed())
	if err != nil || !proverFor(t, typed).VerifyHost(host.HostIdentity, sent.HostProof) {
		t.Fatalf("host proof does not match the printed code: %v", err)
	}
	encoded, err := json.Marshal(sent)
	if err != nil || strings.Contains(string(encoded), pending.Code.Secret) {
		t.Fatal("the secret half of the code reached the server")
	}
	var polls atomic.Int32
	claim := claimed(host.MachineID, issuer, proverFor(t, typed).ProveClaim(host.HostIdentity, issuer))
	server.onPoll(func(w http.ResponseWriter, r *http.Request) {
		switch polls.Add(1) {
		case 1:
			respond(http.StatusOK, map[string]any{"status": "pending", "expiresAt": 0})(w, r)
		case 2:
			w.WriteHeader(http.StatusBadGateway)
		case 3:
			respond(http.StatusTooManyRequests, failure("rate-limited"))(w, r)
		default:
			claim(w, r)
		}
	})
	accepted, err := pending.Wait(t.Context())
	if err != nil || accepted.Key != issuer.Key || accepted.Kind != issuer.Kind || accepted.AddedAt == 0 {
		t.Fatalf("accepted %+v, %v", accepted, err)
	}
}

func TestForgedClaimsCancelThePairing(t *testing.T) {
	server, host, issuer := newFakeServer(t), testHost(), newIssuer()
	pending := begun(t, server, host)
	prover := proverFor(t, pending.Code)
	project := trust.Issuer{Key: issuer.Key, Kind: protocol.IssuerProject}
	other := host
	other.MachineID = "machine_BA9876543210"
	for name, poll := range map[string]http.HandlerFunc{
		"another code":    claimed(host.MachineID, issuer, proverFor(t, protocol.NewPairingCode()).ProveClaim(host.HostIdentity, issuer)),
		"another key":     claimed(host.MachineID, newIssuer(), prover.ProveClaim(host.HostIdentity, issuer)),
		"another kind":    claimed(host.MachineID, project, prover.ProveClaim(host.HostIdentity, issuer)),
		"another machine": claimed(other.MachineID, issuer, prover.ProveClaim(other.HostIdentity, issuer)),
	} {
		server.onPoll(poll)
		if accepted, err := pending.Wait(t.Context()); !errors.Is(err, ErrBadProof) || accepted != (trust.Issuer{}) {
			t.Errorf("%s: %+v, %v", name, accepted, err)
		}
	}
}

func TestPairingExpires(t *testing.T) {
	server := newFakeServer(t)
	pending := begun(t, server, testHost())
	if left := time.Until(pending.ExpiresAt); left > Lifetime || left < Lifetime-time.Minute {
		t.Fatalf("expires in %s", left)
	}
	pending.ExpiresAt = time.Now().Add(4 * testPoll)
	if _, err := pending.Wait(t.Context()); !errors.Is(err, ErrExpired) {
		t.Fatalf("local expiry returned %v", err)
	}
	pending.ExpiresAt = time.Now().Add(time.Minute)
	for _, answer := range []http.HandlerFunc{
		respond(http.StatusNotFound, failure("not-found")), respond(http.StatusGone, failure("expired")),
	} {
		server.onPoll(answer)
		if _, err := pending.Wait(t.Context()); !errors.Is(err, ErrExpired) {
			t.Fatalf("server expiry returned %v", err)
		}
	}
}

func TestAClaimMadeJustBeforeExpiryIsAccepted(t *testing.T) {
	for name, early := range map[string]http.HandlerFunc{
		"still pending": respond(http.StatusOK, map[string]any{"status": "pending", "expiresAt": 0}),
		"told to wait": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "600")
			respond(http.StatusTooManyRequests, failure("rate-limited"))(w, r)
		},
	} {
		t.Run(name, func(t *testing.T) {
			server, host, issuer := newFakeServer(t), testHost(), newIssuer()
			pending := begun(t, server, host)
			pending.interval, pending.grace = 50*time.Millisecond, waitLimit
			pending.ExpiresAt = time.Now().Add(120 * time.Millisecond)
			expiresAt := pending.ExpiresAt
			claim := claimed(host.MachineID, issuer, proverFor(t, pending.Code).ProveClaim(host.HostIdentity, issuer))
			server.onPoll(func(w http.ResponseWriter, r *http.Request) {
				if time.Now().Before(expiresAt) {
					early(w, r)
					return
				}
				claim(w, r)
			})
			if accepted, err := pending.Wait(t.Context()); err != nil || accepted.Key != issuer.Key {
				t.Fatalf("accepted %+v, %v", accepted, err)
			}
		})
	}
}

func TestPairingStopsWhenCancelledOrRefused(t *testing.T) {
	server := newFakeServer(t)
	pending := begun(t, server, testHost())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := pending.Wait(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled wait returned %v", err)
	}
	server.onPoll(respond(http.StatusUnauthorized, failure("unauthorized")))
	if _, err := pending.Wait(t.Context()); err == nil || errors.Is(err, ErrExpired) {
		t.Fatalf("refused poll returned %v", err)
	}
	server.conflicts = 100
	if _, err := Begin(t.Context(), server.URL, testHost()); err == nil {
		t.Fatal("endless conflicts were accepted")
	}
}
