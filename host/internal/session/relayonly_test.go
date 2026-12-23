package session

import (
	"net"
	"sync"
	"testing"

	"github.com/pion/logging"
	"github.com/pion/turn/v5"
	"github.com/pion/webrtc/v4"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

func startTurn(t *testing.T) (relay protocol.IceServer, stop func()) {
	t.Helper()
	const user, password, realm = "viewer", "test-password", "dididesk.test"
	listener, err := net.ListenPacket("udp4", "127.0.0.1:0")
	must(t, err)
	server, err := turn.NewServer(turn.ServerConfig{
		Realm: realm, LoggerFactory: logging.NewDefaultLoggerFactory(),
		AuthHandler: func(request *turn.RequestAttributes) (string, []byte, bool) {
			return user, turn.GenerateAuthKey(user, realm, password), request.Username == user
		},
		PacketConnConfigs: []turn.PacketConnConfig{{
			PacketConn: listener,
			RelayAddressGenerator: &turn.RelayAddressGeneratorStatic{
				RelayAddress: net.IPv4(127, 0, 0, 1), Address: "127.0.0.1",
			},
		}},
	})
	must(t, err)
	stop = sync.OnceFunc(func() { _ = server.Close() })
	t.Cleanup(stop)
	return protocol.IceServer{
		URLs: []string{"turn:" + listener.LocalAddr().String() + "?transport=udp"}, Username: user, Credential: password,
	}, stop
}

func (v *testViewer) useRelay() (stop func()) {
	v.t.Helper()
	server, stop := startTurn(v.t)
	v.route, v.policy, v.iceServers = protocol.RouteCoturn, webrtc.ICETransportPolicyRelay, []protocol.IceServer{server}
	return stop
}

func TestRelayOnlyViewerConnects(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.useRelay()
	v.connect()
	v.awaitVideo()
	pair, err := v.peer.SCTP().Transport().ICETransport().GetSelectedCandidatePair()
	must(t, err)
	if pair.Local.Typ != webrtc.ICECandidateTypeRelay {
		t.Fatalf("connected through a %s candidate", pair.Local.Typ)
	}
	v.sendControl(protocol.Key{Code: "KeyA", Down: true})
	injector := h.injector(t, 0)
	eventually(t, "input over the relay", func() bool { return injector.saw("key KeyA true") })
}
