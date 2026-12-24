package session

import (
	"context"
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

type relay struct {
	*httptest.Server
	t       *testing.T
	hostKey string

	lock        sync.Mutex
	host        *websocket.Conn
	connections int
	admitted    []string
	viewers     map[string]*testViewer
	tamper      func(protocol.Message) protocol.Message
}

func newRelay(t *testing.T, hostKey string) *relay {
	t.Helper()
	r := &relay{t: t, hostKey: hostKey, viewers: map[string]*testViewer{}}
	r.Server = httptest.NewServer(http.HandlerFunc(r.serveHost))
	t.Cleanup(r.Close)
	return r
}

func (r *relay) serveHost(w http.ResponseWriter, request *http.Request) {
	_, token, _ := strings.Cut(request.Header.Get("Sec-WebSocket-Protocol"), protocol.AuthPrefix)
	if _, err := trust.VerifyHostToken(token, r.hostKey, r.URL, time.Now()); err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	conn, err := websocket.Accept(w, request, &websocket.AcceptOptions{Subprotocols: []string{protocol.SignalingVersion}})
	if err != nil {
		r.t.Errorf("accept host: %v", err)
		return
	}
	defer func() { _ = conn.CloseNow() }()
	r.lock.Lock()
	r.host = conn
	r.connections++
	admitted := r.admitted
	r.lock.Unlock()
	r.toHost(protocol.ServerReady{
		Role: protocol.RoleHost, MachineID: testMachine, HostOnline: true,
		Routes: []protocol.Route{protocol.RouteCoturn, protocol.RouteDirect}, RouteTimeoutMs: 4000, Issuers: admitted,
	})
	for {
		_, data, err := conn.Read(request.Context())
		if err != nil {
			return
		}
		if string(data) == "ping" {
			_ = conn.Write(request.Context(), websocket.MessageText, []byte("pong"))
			continue
		}
		message, err := protocol.ParseToViewer(data)
		if err != nil {
			r.t.Errorf("the host sent an invalid message: %v", err)
			continue
		}
		r.toViewer(message)
	}
}

func (r *relay) toViewer(message protocol.Message) {
	r.lock.Lock()
	tamper, viewer := r.tamper, r.viewers[sessionOf(message)]
	r.lock.Unlock()
	if tamper != nil {
		message = tamper(message)
	}
	if viewer != nil {
		viewer.inbox <- message
	}
}

func (r *relay) toHost(message protocol.Message) {
	r.lock.Lock()
	host, tamper := r.host, r.tamper
	r.lock.Unlock()
	if tamper != nil {
		message = tamper(message)
	}
	data, err := protocol.Encode(message)
	if err != nil {
		r.t.Error(err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	if err := host.Write(ctx, websocket.MessageText, data); err != nil {
		r.t.Logf("send to host: %v", err)
	}
}

func (r *relay) tamperWith(change func(protocol.Message) protocol.Message) {
	r.lock.Lock()
	defer r.lock.Unlock()
	r.tamper = change
}

func (r *relay) admit(issuers []string) {
	r.lock.Lock()
	defer r.lock.Unlock()
	r.admitted = issuers
}

func (r *relay) dropHost() {
	r.lock.Lock()
	host := r.host
	r.lock.Unlock()
	_ = host.CloseNow()
}

func (r *relay) hostConnections() int {
	r.lock.Lock()
	defer r.lock.Unlock()
	return r.connections
}

func (r *relay) register(viewer *testViewer) {
	r.lock.Lock()
	defer r.lock.Unlock()
	r.viewers[viewer.session] = viewer
}

func sessionOf(message protocol.Message) string {
	switch message := message.(type) {
	case protocol.SessionOffer:
		return message.SessionID
	case protocol.SessionCandidate:
		return message.SessionID
	case protocol.SessionReject:
		return message.SessionID
	case protocol.SessionEnd:
		return message.SessionID
	default:
		return ""
	}
}
