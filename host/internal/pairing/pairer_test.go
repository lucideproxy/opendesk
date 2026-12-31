package pairing

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/signaling"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

func testPairer(t *testing.T, server *fakeServer, codes chan<- string, problems chan<- error) *Pairer {
	t.Helper()
	vault, _ := newVault(t)
	return &Pairer{
		Vault: vault, Server: server.URL, Name: "Desk", Platform: protocol.PlatformLinux, Log: slog.New(slog.DiscardHandler),
		OnCode: func(code string, _ time.Time) { codes <- code }, OnProblem: func(err error) { problems <- err },
		restart: signaling.Backoff{Base: 40 * time.Millisecond, Limit: time.Second}, poll: testPoll,
	}
}

func (f *fakeServer) requests() []protocol.CreatePairingRequest {
	f.lock.Lock()
	defer f.lock.Unlock()
	return slices.Clone(f.created)
}

func identityOf(request protocol.CreatePairingRequest) trust.HostIdentity {
	return trust.HostIdentity{
		MachineID: request.MachineID, HostKey: request.HostKey, Name: request.Name, Platform: request.Platform,
	}
}

func TestBadProofStartsOverWithANewMachine(t *testing.T) {
	server, issuer := newFakeServer(t), newIssuer()
	codes, problems := make(chan string, 8), make(chan error, 8)
	pairer := testPairer(t, server, codes, problems)
	server.onPoll(func(w http.ResponseWriter, r *http.Request) {
		requests := server.requests()
		host := identityOf(requests[len(requests)-1])
		code := protocol.NewPairingCode()
		if len(requests) == 3 {
			printed := <-codes
			for len(codes) > 0 {
				printed = <-codes
			}
			parsed, err := protocol.ParsePairingCode(printed)
			if err != nil {
				t.Error(err)
			}
			code = parsed
		}
		prover, err := trust.NewPairingProver(code)
		if err != nil {
			t.Error(err)
		}
		claimed(host.MachineID, issuer, prover.ProveClaim(host, issuer))(w, r)
	})
	startedAt := time.Now()
	machine, err := pairer.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(startedAt); elapsed < 60*time.Millisecond {
		t.Fatalf("two forged claims only took %s", elapsed)
	}
	requests := server.requests()
	if len(requests) != 3 || requests[0].MachineID == requests[1].MachineID || requests[1].MachineID == requests[2].MachineID ||
		requests[0].HostKey == requests[1].HostKey {
		t.Fatalf("reused an identity across %d pairings", len(requests))
	}
	if machine.ID != requests[2].MachineID || len(machine.Access.Issuers()) != 1 {
		t.Fatalf("adopted %s", machine.ID)
	}
	for range 2 {
		if problem := <-problems; !errors.Is(problem, ErrBadProof) {
			t.Fatalf("reported %v", problem)
		}
	}
}

func TestVanishingPairingsDoNotLoop(t *testing.T) {
	server := newFakeServer(t)
	pairer := testPairer(t, server, make(chan string, 100), make(chan error, 100))
	pairer.restart = signaling.Backoff{Base: time.Second, Limit: time.Second}
	server.onPoll(respond(http.StatusNotFound, failure("not-found")))
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, err := pairer.Run(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stopped with %v", err)
	}
	if created := len(server.requests()); created != 1 {
		t.Fatalf("created %d pairings", created)
	}
}

func TestRetryAfterIsHonoured(t *testing.T) {
	server := newFakeServer(t)
	server.refuse = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "60")
		respond(http.StatusTooManyRequests, failure("rate-limited"))(w, r)
	}
	pairer := testPairer(t, server, make(chan string, 100), make(chan error, 100))
	pairer.restart = signaling.Backoff{Base: time.Millisecond, Limit: time.Millisecond}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if _, err := pairer.Run(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stopped with %v", err)
	}
	if created := len(server.requests()); created != 1 {
		t.Fatalf("asked %d times", created)
	}
}

func TestACodeForAnAppIsNotRenewed(t *testing.T) {
	server := newFakeServer(t)
	codes, problems := make(chan string, 8), make(chan error, 8)
	pairer := testPairer(t, server, codes, problems)
	pairer.ForApp = true
	server.onPoll(respond(http.StatusGone, failure("expired")))
	if _, err := pairer.Run(t.Context()); !errors.Is(err, ErrExpired) {
		t.Fatalf("stopped with %v", err)
	}
	if len(server.requests()) != 1 || len(codes) != 1 || len(problems) != 0 {
		t.Fatalf("made %d pairings, %d codes and %d problems", len(server.requests()), len(codes), len(problems))
	}
}

func TestOnlyTheExpectedKindOfKeyIsTrusted(t *testing.T) {
	for _, test := range []struct {
		name     string
		forApp   bool
		signIn   bool
		kind     protocol.IssuerKind
		accepted bool
	}{
		{"an app with a code", true, false, protocol.IssuerProject, true},
		{"an account with an app's code", true, false, protocol.IssuerDevice, false},
		{"an account with a sign-in link", false, true, protocol.IssuerDevice, true},
		{"an app with a sign-in link", false, true, protocol.IssuerProject, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, issuer := newFakeServer(t), newIssuer()
			issuer.Kind = test.kind
			codes, problems := make(chan string, 8), make(chan error, 8)
			pairer := testPairer(t, server, codes, problems)
			pairer.ForApp, pairer.restart = test.forApp, signaling.Backoff{Base: time.Minute, Limit: time.Minute}
			if test.signIn {
				pairer.OnSignIn = func(address string) { codes <- address }
			}
			server.onPoll(func(w http.ResponseWriter, r *http.Request) {
				requests := server.requests()
				host := identityOf(requests[len(requests)-1])
				offered := <-codes
				codes <- offered
				code, err := protocol.ParsePairingCode(offered)
				if test.signIn {
					_, login, _ := strings.Cut(offered, "#login=")
					code.Lookup, code.Secret, _ = strings.Cut(login, ".")
				} else if err != nil {
					t.Error(err)
				}
				claimed(host.MachineID, issuer, proverFor(t, code).ProveClaim(host, issuer))(w, r)
			})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			pairer.OnProblem = func(err error) {
				problems <- err
				cancel()
			}
			machine, err := pairer.Run(ctx)
			if test.accepted {
				if err != nil || machine.Access.BelongsToAccount() != (test.kind == protocol.IssuerDevice) {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if !errors.Is(err, context.Canceled) || !errors.Is(<-problems, ErrBadProof) {
				t.Fatalf("stopped with %v", err)
			}
			if _, err := pairer.Vault.Load(); !errors.Is(err, ErrUnpaired) {
				t.Fatalf("saved the pairing: %v", err)
			}
		})
	}
}
