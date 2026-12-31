package signaling

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/lucideproxy/opendesk/host/internal/formfactor"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

const machineID = "machine_0123456789AB"

var fastTiming = Timing{
	PingInterval: 20 * time.Millisecond,
	PongDeadline: 100 * time.Millisecond,
	FirstRetry:   5 * time.Millisecond,
	LongestRetry: 20 * time.Millisecond,

	StandbyRetry: 300 * time.Millisecond,
}

type harness struct {
	server  *httptest.Server
	client  *Client
	inbox   chan protocol.Message
	online  chan struct{}
	offline chan error
	stop    context.CancelFunc
	done    chan struct{}
	result  error
	lock    sync.Mutex
	tokens  []string
	key     trust.SigningKey
}

func (h *harness) seenTokens() []string {
	h.lock.Lock()
	defer h.lock.Unlock()
	return append([]string(nil), h.tokens...)
}

func start(t *testing.T, timing Timing, serve func(context.Context, *websocket.Conn)) *harness {
	t.Helper()
	h := &harness{
		inbox: make(chan protocol.Message, 64), online: make(chan struct{}, 64),
		offline: make(chan error, 64), done: make(chan struct{}), key: trust.NewSigningKey(),
	}
	h.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/signal/"+machineID || r.URL.RawQuery != "role=host" {
			t.Errorf("requested %s", r.URL)
		}
		_, token, found := strings.Cut(r.Header.Get("Sec-WebSocket-Protocol"), protocol.AuthPrefix)
		if !found {
			t.Error("no token offered")
		}
		if _, err := trust.VerifyHostToken(token, h.key.PublicKey(), h.server.URL, time.Now()); err != nil {
			t.Errorf("host token: %v", err)
		}
		h.lock.Lock()
		h.tokens = append(h.tokens, token)
		h.lock.Unlock()
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{protocol.SignalingVersion}})
		if err != nil {
			t.Errorf("accept: %v", err)
			return
		}
		defer func() { _ = conn.CloseNow() }()
		serve(r.Context(), conn)
	}))
	ctx, stop := context.WithCancel(context.Background())
	h.stop = stop
	h.client = New(Config{
		Server: h.server.URL, MachineID: machineID, Key: h.key, Timing: timing, Log: slog.New(slog.DiscardHandler),
		Handle:    func(message protocol.Message) { h.inbox <- message },
		OnOnline:  func() { h.online <- struct{}{} },
		OnOffline: func(err error) { h.offline <- err },
	})
	go func() {
		defer close(h.done)
		h.result = h.client.Run(ctx)
	}()
	t.Cleanup(func() {
		stop()
		<-h.done
		h.server.Close()
	})
	return h
}

func await[T any](t *testing.T, channel <-chan T, what string) T {
	t.Helper()
	select {
	case value := <-channel:
		return value
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}

func sendReady(ctx context.Context, t *testing.T, conn *websocket.Conn) {
	ready, err := protocol.Encode(protocol.ServerReady{
		Role: protocol.RoleHost, MachineID: machineID, Routes: []protocol.Route{protocol.RouteDirect}, RouteTimeoutMs: 4000,
	})
	if err != nil {
		t.Error(err)
	}
	if err := conn.Write(ctx, websocket.MessageText, ready); err != nil {
		t.Log(err)
	}
}

func answerPings(ctx context.Context, conn *websocket.Conn, received func(string)) {
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if string(data) == pingText {
			if conn.Write(ctx, websocket.MessageText, []byte(pongText)) != nil {
				return
			}
			continue
		}
		received(string(data))
	}
}

func TestMessagesFlowBothWays(t *testing.T) {
	received := make(chan string, 4)
	h := start(t, fastTiming, func(ctx context.Context, conn *websocket.Conn) {
		sendReady(ctx, t, conn)
		_ = conn.Write(ctx, websocket.MessageText, []byte(`{"type":"nonsense"}`))
		_ = conn.Write(ctx, websocket.MessageText,
			[]byte(`{"type":"session.end","attempt":1,"sessionId":"session_0123456789AB","code":"viewer-left"}`))
		answerPings(ctx, conn, func(text string) { received <- text })
	})
	await(t, h.online, "ready")
	if _, ok := await(t, h.inbox, "ready message").(protocol.ServerReady); !ok {
		t.Fatal("first message was not ready")
	}
	if _, ok := await(t, h.inbox, "end message").(protocol.SessionEnd); !ok {
		t.Fatal("second message was not end")
	}
	if err := h.client.Send(protocol.SessionReject{SessionID: "session_0123456789AB", Code: protocol.RejectBusy}); err != nil {
		t.Fatal(err)
	}
	if text := await(t, received, "reject"); !strings.Contains(text, `"busy"`) {
		t.Fatalf("server got %s", text)
	}
	time.Sleep(5 * fastTiming.PongDeadline / 2)
	if tokens := h.seenTokens(); len(tokens) != 1 {
		t.Fatalf("reconnected %d times although pings were answered", len(tokens)-1)
	}
}

func TestSilentServerIsAbandonedAndEveryConnectUsesAFreshToken(t *testing.T) {
	h := start(t, fastTiming, func(ctx context.Context, conn *websocket.Conn) {
		sendReady(ctx, t, conn)
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	})
	await(t, h.online, "first connection")
	if err := await(t, h.offline, "missed pong"); !errors.Is(err, errNoPong) {
		t.Fatalf("went offline because of %v", err)
	}
	await(t, h.online, "second connection")
	if tokens := h.seenTokens(); len(tokens) < 2 || tokens[0] == tokens[1] {
		t.Fatal("token was reused")
	}
}

func TestOversizedMessageDropsTheConnection(t *testing.T) {
	h := start(t, fastTiming, func(ctx context.Context, conn *websocket.Conn) {
		_ = conn.Write(ctx, websocket.MessageText, []byte(strings.Repeat("x", protocol.MaxMessageBytes+1)))
		answerPings(ctx, conn, func(string) {})
	})
	_ = await(t, h.offline, "disconnect")
	if len(h.inbox) != 0 {
		t.Fatal("oversized message was handled")
	}
}

func closeWith(code websocket.StatusCode) func(context.Context, *websocket.Conn) {
	return func(_ context.Context, conn *websocket.Conn) { _ = conn.Close(code, "") }
}

func TestRemovalStopsReconnecting(t *testing.T) {
	h := start(t, fastTiming, closeWith(closeRemoved))
	await(t, h.done, "the client to give up")
	if !errors.Is(h.result, ErrRemoved) || !errors.Is(await(t, h.offline, "a reason"), ErrRemoved) {
		t.Fatalf("gave up with %v", h.result)
	}
	if tokens := h.seenTokens(); len(tokens) != 1 {
		t.Fatalf("connected %d times", len(tokens))
	}
}

func TestReplacedHostWaitsBeforeReconnecting(t *testing.T) {
	h := start(t, fastTiming, closeWith(closeReplaced))
	if err := await(t, h.offline, "close"); !errors.Is(err, ErrReplaced) {
		t.Fatalf("went offline because of %v", err)
	}
	time.Sleep(fastTiming.StandbyRetry / 3)
	if tokens := h.seenTokens(); len(tokens) != 1 {
		t.Fatalf("fought the other copy with %d connections", len(tokens))
	}
	_ = await(t, h.offline, "a second try")
}

func TestSilenceIsRetriedNormally(t *testing.T) {
	h := start(t, fastTiming, closeWith(4002))
	_ = await(t, h.offline, "close")
	eventually := time.Now().Add(fastTiming.StandbyRetry / 3)
	for len(h.seenTokens()) < 2 {
		if time.Now().After(eventually) {
			t.Fatal("did not reconnect quickly")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestStoppingFlushesQueuedMessages(t *testing.T) {
	received := make(chan string, 4)
	h := start(t, DefaultTiming, func(ctx context.Context, conn *websocket.Conn) {
		sendReady(ctx, t, conn)
		answerPings(ctx, conn, func(text string) { received <- text })
	})
	await(t, h.online, "ready")
	if err := h.client.Send(protocol.SessionEnd{SessionID: "session_0123456789AB", Attempt: 1, Code: protocol.EndHostStopped}); err != nil {
		t.Fatal(err)
	}
	h.stop()
	await(t, h.done, "client to stop")
	if text := await(t, received, "end"); !strings.Contains(text, "host-stopped") {
		t.Fatalf("server got %s", text)
	}
	if err := h.client.Send(protocol.SessionEnd{}); !errors.Is(err, ErrOffline) {
		t.Fatalf("sending after stop returned %v", err)
	}
}

func TestRefusalsAreExplained(t *testing.T) {
	unknown := `{"error":{"code":"not-found","message":"no such machine"}}`
	for _, item := range []struct {
		status int
		body   string
		want   error
	}{
		{http.StatusUnauthorized, "", ErrUnauthorized},
		{http.StatusForbidden, "", ErrUnauthorized},
		{http.StatusNotFound, unknown, ErrUnknownMachine},
	} {
		server := httptest.NewServer(refuse(item.status, item.body))
		client := New(Config{Server: server.URL, MachineID: machineID, Key: trust.NewSigningKey()})
		if _, err := client.dial(t.Context()); !errors.Is(err, item.want) {
			t.Errorf("status %d reported as %v", item.status, err)
		}
		server.Close()
	}
}

func TestOnlyAKnownFormFactorIsSent(t *testing.T) {
	for _, item := range []struct {
		formFactor formfactor.FormFactor
		want       []string
	}{
		{formfactor.Unknown, nil},
		{formfactor.FormFactor("MacBookPro18,1"), nil},
		{formfactor.Laptop, []string{"laptop"}},
		{formfactor.Desktop, []string{"desktop"}},
		{formfactor.AllInOne, []string{"all-in-one"}},
		{formfactor.Mini, []string{"mini"}},
		{formfactor.Studio, []string{"studio"}},
	} {
		requests := make(chan *http.Request, 1)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests <- r
			refuse(http.StatusUnauthorized, "")(w, r)
		}))
		client := New(Config{
			Server: server.URL, MachineID: machineID, Key: trust.NewSigningKey(), FormFactor: item.formFactor,
		})
		if _, err := client.dial(t.Context()); !errors.Is(err, ErrUnauthorized) {
			t.Errorf("%q: dial returned %v", item.formFactor, err)
		}
		request := await(t, requests, "the upgrade")
		if got := request.Header.Values("X-OpenDesk-Form-Factor"); !slices.Equal(got, item.want) {
			t.Errorf("%q was sent as %q", item.formFactor, got)
		}
		if request.URL.RawQuery != "role=host" {
			t.Errorf("%q changed the address to %s", item.formFactor, request.URL)
		}
		server.Close()
	}
}

func refuse(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

func TestUnknownMachineIsRetriedSlowly(t *testing.T) {
	for _, item := range []struct {
		body    string
		unknown bool
	}{
		{`{"error":{"code":"not-found","message":"no such machine"}}`, true},
		{"<h1>404 page not found</h1>", false},
	} {
		dials := make(chan time.Time, 1024)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			dials <- time.Now()
			refuse(http.StatusNotFound, item.body)(w, r)
		}))
		offline := make(chan error, 1024)
		client := New(Config{
			Server: server.URL, MachineID: machineID, Key: trust.NewSigningKey(), Timing: fastTiming,
			Log: slog.New(slog.DiscardHandler), OnOffline: func(err error) { offline <- err },
		})
		ctx, cancel := context.WithCancel(t.Context())
		stopped := make(chan error, 1)
		go func() { stopped <- client.Run(ctx) }()
		first, second := await(t, dials, "a connection"), await(t, dials, "another try")
		if waited := second.Sub(first) >= fastTiming.StandbyRetry/2; waited != item.unknown {
			t.Errorf("%s: tried again after %s", item.body, second.Sub(first))
		}
		if err := await(t, offline, "a reason"); errors.Is(err, ErrUnknownMachine) != item.unknown {
			t.Errorf("%s: explained as %v", item.body, err)
		}
		cancel()
		if err := await(t, stopped, "the client to stop"); err != nil {
			t.Errorf("%s: gave up with %v", item.body, err)
		}
		server.Close()
	}
}

func TestBackoffGrowsJittersAndResets(t *testing.T) {
	backoff := Backoff{Base: time.Second, Limit: 30 * time.Second}
	for attempt, ceiling := range []time.Duration{1, 2, 4, 8, 16, 30, 30} {
		if delay := backoff.Next(); delay < ceiling*time.Second/2 || delay > ceiling*time.Second {
			t.Fatalf("delay %d is %s", attempt, delay)
		}
	}
	for range 100 {
		if delay := backoff.Next(); delay < 15*time.Second || delay > 30*time.Second {
			t.Fatalf("late delay is %s", delay)
		}
	}
	backoff.Reset()
	if delay := backoff.Next(); delay > time.Second {
		t.Fatalf("delay after reset is %s", delay)
	}
}

func TestADeadPathIsNoticedWithinTwentySeconds(t *testing.T) {
	if longest := DefaultTiming.PingInterval + DefaultTiming.PongDeadline; longest > 20*time.Second {
		t.Fatalf("a computer that woke up can be unreachable for %s", longest)
	}
}
