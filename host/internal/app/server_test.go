package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

type fakeServer struct {
	*httptest.Server
	t *testing.T

	lock     sync.Mutex
	created  []protocol.CreatePairingRequest
	claim    map[string]any
	expired  bool
	unknown  bool
	admitted []string
	retired  []string
	onRetire http.HandlerFunc
	conn     *websocket.Conn
	inbox    chan protocol.Message
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	server := &fakeServer{t: t, inbox: make(chan protocol.Message, 256)}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/pairings", server.create)
	mux.HandleFunc("GET /api/pairings/{id}", server.poll)
	mux.HandleFunc("GET /api/signal/{machine}", server.signal)
	mux.HandleFunc("POST /api/host/retire", server.retire)
	server.Server = httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (s *fakeServer) create(w http.ResponseWriter, r *http.Request) {
	var request protocol.CreatePairingRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		s.t.Error(err)
	}
	s.lock.Lock()
	defer s.lock.Unlock()
	s.created, s.claim = append(s.created, request), nil
	answer(w, http.StatusCreated, map[string]any{
		"pairingId": "pairing_0123456789AB", "pollToken": strings.Repeat("p", 43), "expiresAt": time.Now().UnixMilli(),
	})
}

func (s *fakeServer) poll(w http.ResponseWriter, _ *http.Request) {
	s.lock.Lock()
	defer s.lock.Unlock()
	if s.expired {
		answer(w, http.StatusGone, map[string]any{"error": map[string]any{"code": "expired", "message": "x"}})
		return
	}
	if s.claim == nil {
		answer(w, http.StatusOK, map[string]any{"status": "pending", "expiresAt": time.Now().UnixMilli()})
		return
	}
	answer(w, http.StatusOK, s.claim)
}

func (s *fakeServer) retire(w http.ResponseWriter, r *http.Request) {
	_, token, _ := strings.Cut(r.Header.Get("Authorization"), "Bearer ")
	s.lock.Lock()
	s.retired = append(s.retired, token)
	respond := s.onRetire
	s.lock.Unlock()
	if respond != nil {
		respond(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *fakeServer) signal(w http.ResponseWriter, r *http.Request) {
	s.lock.Lock()
	unknown, admitted := s.unknown, s.admitted
	s.lock.Unlock()
	if unknown {
		answer(w, http.StatusNotFound, map[string]any{"error": map[string]any{"code": "not-found", "message": "x"}})
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{protocol.SignalingVersion}})
	if err != nil {
		s.t.Error(err)
		return
	}
	defer func() { _ = conn.CloseNow() }()
	s.lock.Lock()
	s.conn = conn
	s.lock.Unlock()
	s.send(protocol.ServerReady{
		Role: protocol.RoleHost, MachineID: r.PathValue("machine"), HostOnline: true,
		Routes: []protocol.Route{protocol.RouteDirect}, RouteTimeoutMs: 4000, Issuers: admitted,
	})
	for {
		_, data, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		if message, err := protocol.ParseToViewer(data); err == nil {
			s.inbox <- message
		}
	}
}

func (s *fakeServer) send(message protocol.Message) {
	s.t.Helper()
	s.lock.Lock()
	conn := s.conn
	s.lock.Unlock()
	data, err := protocol.Encode(message)
	if err != nil {
		s.t.Error(err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
		s.t.Errorf("send to the host: %v", err)
	}
}

func (s *fakeServer) change(apply func(*fakeServer)) {
	s.lock.Lock()
	defer s.lock.Unlock()
	apply(s)
}

func (s *fakeServer) pairings() []protocol.CreatePairingRequest {
	s.lock.Lock()
	defer s.lock.Unlock()
	return append([]protocol.CreatePairingRequest(nil), s.created...)
}

func (s *fakeServer) retirements() []string {
	s.lock.Lock()
	defer s.lock.Unlock()
	return append([]string(nil), s.retired...)
}

func (s *fakeServer) claimWith(t *testing.T, printedCode string, issuer trust.Issuer) {
	t.Helper()
	var code protocol.PairingCode
	if login, ok := strings.CutPrefix(printedCode, s.URL+"/add#login="); ok {
		lookup, secret, valid := strings.Cut(login, ".")
		if !valid || len(lookup) != 5 || len(secret) != 43 {
			t.Fatal("invalid sign-in link")
		}
		code = protocol.PairingCode{Lookup: lookup, Secret: secret}
	} else {
		parsed, err := protocol.ParsePairingCode(printedCode)
		must(t, err)
		code = parsed
	}
	prover, err := trust.NewPairingProver(code)
	must(t, err)
	created := s.pairings()
	request := created[len(created)-1]
	host := trust.HostIdentity{
		MachineID: request.MachineID, HostKey: request.HostKey, Name: request.Name, Platform: request.Platform,
	}
	s.change(func(s *fakeServer) {
		s.claim = map[string]any{
			"status": "claimed", "machineId": request.MachineID, "issuerKey": issuer.Key,
			"issuerKind": issuer.Kind, "claimProof": prover.ProveClaim(host, issuer),
		}
	})
}

func (s *fakeServer) request(t *testing.T, machineID string, issuer trust.SigningKey) protocol.Message {
	t.Helper()
	return s.requestFrom(t, machineID, issuer, nil)
}

func (s *fakeServer) requestFrom(
	t *testing.T, machineID string, issuer trust.SigningKey, browser *protocol.SignedInBrowser,
) protocol.Message {
	t.Helper()
	viewer := trust.NewSigningKey()
	grant, err := trust.Grant{
		Subject: "user-1", MachineID: machineID, ViewerKey: viewer.PublicKey(),
		Permissions: []trust.Permission{trust.PermissionView},
	}.Sign(issuer, trust.Validity{IssuedAt: time.Now(), Lifetime: time.Minute})
	must(t, err)
	s.send(protocol.SessionRequest{
		SessionID: trust.RandomID(), Attempt: 1, Route: protocol.RouteDirect, Grant: grant, Challenge: trust.RandomChallenge(),
		Video: protocol.VideoRequest{
			Codecs: []protocol.Codec{protocol.CodecH264High}, MaxWidth: 1280, MaxHeight: 720, MaxFPS: 60,
		},
		Browser: browser,
	})
	return s.next(t)
}

func (s *fakeServer) next(t *testing.T) protocol.Message {
	t.Helper()
	for {
		select {
		case message := <-s.inbox:
			if _, trickle := message.(protocol.SessionCandidate); !trickle {
				return message
			}
		case <-time.After(waitLimit):
			t.Fatal("the host sent nothing")
		}
	}
}

func TestPackagedServerIsOnlyAFirstRunDefault(t *testing.T) {
	const packaged = "https://Desk.example.com/"
	for _, check := range []struct{ explicit, pending, packaged, expected string }{
		{"", "", "", ""},
		{"", "", packaged, "https://desk.example.com"},
		{"", "https://custom.example.com", packaged, "https://custom.example.com"},
		{"https://chosen.example.com", "https://custom.example.com", packaged, "https://chosen.example.com"},
	} {
		got, err := firstServer(check.explicit, check.pending, check.packaged)
		if err != nil || got != check.expected {
			t.Errorf("first server %+v: %q, %v", check, got, err)
		}
	}
	if _, err := firstServer("", "", "http://desk.example.com"); err == nil {
		t.Error("an insecure hosted server was accepted")
	}
}
