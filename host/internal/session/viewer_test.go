package session

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

var testValidity = trust.Validity{IssuedAt: time.Now(), Lifetime: 2 * time.Minute}

type testViewer struct {
	t         *testing.T
	host      *testHost
	session   string
	attempt   int
	key       trust.SigningKey
	issuer    trust.SigningKey
	grant     trust.Grant
	validity  trust.Validity
	challenge string
	codecs    []protocol.Codec
	cursor    protocol.CursorPlacement
	isDeaf    bool

	browser    *protocol.SignedInBrowser
	route      protocol.Route
	iceServers []protocol.IceServer
	policy     webrtc.ICETransportPolicy

	inbox      chan protocol.Message
	control    chan protocol.Message
	positions  chan protocol.AbsolutePointer
	packets    chan *rtp.Packet
	sound      chan *rtp.Packet
	playout    atomic.Int32
	peer       *webrtc.PeerConnection
	lock       sync.Mutex
	channels   map[string]*webrtc.DataChannel
	feedbackTo webrtc.SSRC
}

func (h *testHost) newViewer(t *testing.T, subject string) *testViewer {
	t.Helper()
	key := trust.NewSigningKey()
	viewer := &testViewer{
		t: t, host: h, session: trust.RandomID(), key: key, issuer: h.issuer, validity: testValidity,
		grant: trust.Grant{
			Subject: subject, MachineID: testMachine, ViewerKey: key.PublicKey(),
			Permissions: []trust.Permission{trust.PermissionView, trust.PermissionControl},
		},
		codecs: []protocol.Codec{protocol.CodecH264High, protocol.CodecH264Baseline}, route: protocol.RouteDirect,
		inbox: make(chan protocol.Message, 256),
	}
	h.relay.register(viewer)
	t.Cleanup(viewer.closePeer)
	return viewer
}

func (v *testViewer) request() {
	v.t.Helper()
	token, err := v.grant.Sign(v.issuer, v.validity)
	if err != nil {
		v.t.Fatal(err)
	}
	v.requestWith(token)
}

func (v *testViewer) requestWith(grant string) {
	v.t.Helper()
	v.closePeer()
	v.attempt++
	v.challenge = trust.RandomChallenge()
	v.lock.Lock()
	v.channels = map[string]*webrtc.DataChannel{}
	v.lock.Unlock()
	v.control, v.packets = make(chan protocol.Message, 1024), make(chan *rtp.Packet, 4096)
	v.positions, v.sound = make(chan protocol.AbsolutePointer, 1024), make(chan *rtp.Packet, 4096)
	v.host.relay.toHost(protocol.SessionRequest{
		SessionID: v.session, Attempt: v.attempt, Route: v.route, Grant: grant, Challenge: v.challenge,
		Video:   protocol.VideoRequest{Codecs: v.codecs, MaxWidth: 1920, MaxHeight: 1080, MaxFPS: 60, Cursor: v.cursor},
		Browser: v.browser, IceServers: v.iceServers,
	})
}

func nextMessage[T protocol.Message](v *testViewer) T {
	v.t.Helper()
	for {
		message := await(v.t, v.inbox, "a signaling message")
		if wanted, ok := message.(T); ok {
			return wanted
		}
		switch message.(type) {
		case protocol.SessionReject, protocol.SessionEnd:
			v.t.Fatalf("got %+v instead", message)
		}
	}
}

func (v *testViewer) describe(kind trust.DescriptionKind, challenge, sdp string) trust.Description {
	return trust.Description{
		Kind: kind, MachineID: testMachine, SessionID: v.session, Attempt: v.attempt, Challenge: challenge, SDP: sdp,
	}
}

func (v *testViewer) offered() protocol.SessionOffer {
	v.t.Helper()
	for {
		if offer := nextMessage[protocol.SessionOffer](v); offer.Attempt == v.attempt {
			return offer
		}
	}
}

func (v *testViewer) trusts(offer protocol.SessionOffer) bool {
	return v.describe(trust.Offer, v.challenge, offer.SDP).Verify(v.host.relay.hostKey, offer.Signature)
}

func (v *testViewer) answer(offer protocol.SessionOffer) {
	v.t.Helper()
	if !v.trusts(offer) {
		v.t.Fatal("the offer is not signed by the host")
	}
	v.openPeer()
	must(v.t, v.peer.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer.SDP}))
	answer, err := v.peer.CreateAnswer(nil)
	must(v.t, err)
	session, attempt := v.session, v.attempt
	v.peer.OnICECandidate(func(candidate *webrtc.ICECandidate) {
		message := protocol.SessionCandidate{SessionID: session, Attempt: attempt}
		if candidate != nil {
			message.Candidate = new(protocol.Candidate(candidate.ToJSON()))
		}
		v.host.relay.toHost(message)
	})
	must(v.t, v.peer.SetLocalDescription(answer))
	v.sendAnswer(offer, answer.SDP)
	go v.applyCandidates(v.peer, attempt)
}

func (v *testViewer) answerSilently(offer protocol.SessionOffer) webrtc.SessionDescription {
	v.t.Helper()
	must(v.t, v.peer.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer.SDP}))
	answer, err := v.peer.CreateAnswer(nil)
	must(v.t, err)
	v.sendAnswer(offer, answer.SDP)
	return answer
}

func (v *testViewer) sendAnswer(offer protocol.SessionOffer, sdp string) {
	v.host.relay.toHost(protocol.SessionAnswer{
		SessionID: v.session, Attempt: v.attempt, SDP: sdp,
		Signature: v.describe(trust.Answer, offer.Challenge, sdp).Sign(v.key),
	})
}

func (v *testViewer) applyCandidates(peer *webrtc.PeerConnection, attempt int) {
	for message := range v.inbox {
		candidate, ok := message.(protocol.SessionCandidate)
		if !ok {
			v.inbox <- message
			return
		}
		if candidate.Attempt == attempt && candidate.Candidate != nil {
			_ = peer.AddICECandidate(webrtc.ICECandidateInit(*candidate.Candidate))
		}
		if candidate.Candidate == nil {
			return
		}
	}
}

func (v *testViewer) connect() {
	v.t.Helper()
	v.request()
	v.answer(v.offered())
	v.awaitOpen()
}

func (v *testViewer) awaitOpen() {
	v.t.Helper()
	eventually(v.t, "both data channels", func() bool { return v.channel("control") != nil && v.channel("pointer") != nil })
}

func (v *testViewer) channel(label string) *webrtc.DataChannel {
	v.lock.Lock()
	defer v.lock.Unlock()
	return v.channels[label]
}

func (v *testViewer) openPeer() {
	v.t.Helper()
	engine := &webrtc.MediaEngine{}
	if v.isDeaf {
		must(v.t, registerVideo(engine, protocol.CodecH264High))
	} else {
		must(v.t, engine.RegisterDefaultCodecs())
	}
	must(v.t, engine.RegisterHeaderExtension(
		webrtc.RTPHeaderExtensionCapability{URI: playoutDelayURI}, webrtc.RTPCodecTypeVideo))
	registry := &interceptor.Registry{}
	must(v.t, webrtc.RegisterDefaultInterceptors(engine, registry))
	settings := webrtc.SettingEngine{}
	loopbackOnly(&settings)
	api := webrtc.NewAPI(
		webrtc.WithMediaEngine(engine), webrtc.WithInterceptorRegistry(registry), webrtc.WithSettingEngine(settings))
	peer, err := api.NewPeerConnection(webrtc.Configuration{
		ICEServers: iceServers(v.iceServers), ICETransportPolicy: v.policy,
	})
	must(v.t, err)
	v.peer = peer
	control, packets, sound, positions := v.control, v.packets, v.sound, v.positions
	peer.OnDataChannel(func(channel *webrtc.DataChannel) {
		channel.OnOpen(func() {
			v.lock.Lock()
			defer v.lock.Unlock()
			v.channels[channel.Label()] = channel
		})
		channel.OnMessage(func(message webrtc.DataChannelMessage) {
			if channel.Label() == "pointer" {
				packet, err := protocol.DecodePointer(message.Data)
				position, absolute := packet.(protocol.AbsolutePointer)
				if err != nil || !absolute {
					v.t.Errorf("the host sent an invalid pointer packet: %v", message.Data)
					return
				}
				positions <- position
				return
			}
			parsed, err := protocol.ParseControlFromHost(message.Data)
			if err != nil {
				v.t.Errorf("the host sent an invalid control message: %v", err)
				return
			}
			control <- parsed
		})
	})
	peer.OnTrack(func(track *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
		if track.Kind() == webrtc.RTPCodecTypeAudio {
			forward(track, sound)
			return
		}
		v.lock.Lock()
		v.feedbackTo = track.SSRC()
		v.lock.Unlock()
		for _, extension := range receiver.GetParameters().HeaderExtensions {
			if extension.URI == playoutDelayURI {
				v.playout.Store(int32(extension.ID))
			}
		}
		forward(track, packets)
	})
}

func forward(track *webrtc.TrackRemote, packets chan<- *rtp.Packet) {
	for {
		packet, _, err := track.ReadRTP()
		if err != nil {
			return
		}
		select {
		case packets <- packet:
		default:
		}
	}
}

func (v *testViewer) closePeer() {
	if v.peer != nil {
		_ = v.peer.Close()
	}
}

func (v *testViewer) sendControl(message protocol.Message) {
	v.t.Helper()
	data, err := protocol.Encode(message)
	must(v.t, err)
	must(v.t, v.channel("control").SendText(string(data)))
}

func (v *testViewer) sendPointer(data []byte) {
	v.t.Helper()
	must(v.t, v.channel("pointer").Send(data))
}

func nextControl[T protocol.Message](v *testViewer) T {
	v.t.Helper()
	for {
		if message, ok := await(v.t, v.control, "a control message").(T); ok {
			return message
		}
	}
}

func (v *testViewer) awaitVideo() *rtp.Packet {
	v.t.Helper()
	return await(v.t, v.packets, "video")
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
