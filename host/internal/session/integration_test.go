package session

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/rtp"

	"github.com/lucideproxy/opendesk/host/internal/input"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

func TestConnectStreamsVideoAndDeliversInput(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.request()
	offer := v.offered()
	if h.captures() != 0 {
		t.Fatal("capture started before the viewer connected")
	}
	for _, line := range []string{"profile-level-id=64001f", "packetization-mode=1", "a=sendonly", "transport-cc", "ccm fir"} {
		if !strings.Contains(offer.SDP, line) {
			t.Errorf("the offer lacks %s", line)
		}
	}
	v.answer(offer)
	v.awaitOpen()
	control, pointer := v.channel("control"), v.channel("pointer")
	if !control.Ordered() || control.MaxRetransmits() != nil || control.MaxPacketLifeTime() != nil {
		t.Error("the control channel is not reliable")
	}
	if pointer.Ordered() || pointer.MaxRetransmits() == nil || *pointer.MaxRetransmits() != 0 {
		t.Error("the pointer channel is reliable")
	}

	packet := v.awaitVideo()
	if delay := packet.GetExtension(uint8(v.playout.Load())); !slices.Equal(delay, []byte{0, 0, 0}) {
		t.Errorf("playout delay is %v", delay)
	}
	if display := nextControl[protocol.Display](v); display != (protocol.Display{Width: 1280, Height: 720}) {
		t.Errorf("display is %+v", display)
	}
	config := h.source(t, 0).config
	if config.MaxSize != (media.Size{Width: 1920, Height: 1080}) || config.FPS != 60 || config.Profile != media.ProfileHigh {
		t.Errorf("captures with %+v", config)
	}

	v.sendControl(protocol.Ping{ID: 7, Time: 12.5})
	if pong := nextControl[protocol.Pong](v); pong != (protocol.Pong{ID: 7, Time: 12.5}) {
		t.Errorf("pong is %+v", pong)
	}
	injector := h.injector(t, 0)
	v.sendControl(protocol.Key{Code: "KeyA", Down: true})
	v.sendControl(protocol.Key{Code: "KeyA", Down: true})
	v.sendControl(protocol.Key{Code: "KeyA", Down: false})
	v.sendPointer(protocol.AbsolutePointer{Sequence: 1, Position: protocol.Position{X: 65535, Y: 0}}.Encode())
	eventually(t, "input", func() bool { return injector.saw("key KeyA false") && injector.saw("move to 1.000 0.000") })
	if stats := nextControl[protocol.Stats](v); stats.FPS <= 0 || stats.Kbps <= 0 || stats.EncodeMs != 2 {
		t.Errorf("stats are %+v", stats)
	}

	v.sendControl(protocol.Key{Code: "ShiftLeft", Down: true})
	eventually(t, "a held key", func() bool { return injector.saw("key ShiftLeft true") })
	v.leave()
	eventually(t, "input to close", injector.isClosed)
	eventually(t, "capture to close", h.source(t, 0).isClosed)
	if !injector.saw("key ShiftLeft false") {
		t.Error("a held key survived the session")
	}
	if names := h.viewerNames(); !slices.Equal(names, []string{"Paired device", ""}) {
		t.Errorf("viewers were %q", names)
	}
}

func TestVideoFrameSurvivesPacketization(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	var frame []*rtp.Packet
	for len(frame) == 0 || !frame[len(frame)-1].Marker {
		frame = append(frame, v.awaitVideo())
	}
	if frame[0].Payload[0]&0x1f != 24 {
		t.Fatalf("the first packet has type %d instead of parameter sets", frame[0].Payload[0]&0x1f)
	}
	for index, packet := range frame {
		if packet.Timestamp != frame[0].Timestamp || packet.SequenceNumber != frame[0].SequenceNumber+uint16(index) {
			t.Fatalf("packet %d does not belong to the frame", index)
		}
	}
	next := v.awaitVideo()
	if ticks := next.Timestamp - frame[0].Timestamp; ticks == 0 || ticks > videoClockRate {
		t.Fatalf("the next frame is %d ticks later", ticks)
	}
}

func TestFeedbackAndSettingsReachTheSource(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	source := h.source(t, 0)
	eventually(t, "a track", func() bool {
		v.lock.Lock()
		defer v.lock.Unlock()
		return v.feedbackTo != 0
	})
	for want, packet := range []rtcp.Packet{
		&rtcp.PictureLossIndication{MediaSSRC: uint32(v.feedbackTo)},
		&rtcp.FullIntraRequest{MediaSSRC: uint32(v.feedbackTo), FIR: []rtcp.FIREntry{{SSRC: uint32(v.feedbackTo), SequenceNumber: 1}}},
	} {
		requested := source.inspect(func(s *fakeSource) bool { return s.keyframes > want })
		eventually(t, "a keyframe request", func() bool {
			must(t, v.peer.WriteRTCP([]rtcp.Packet{packet}))
			return requested()
		})
	}
	v.sendControl(protocol.Settings{MaxKbps: 2500, MaxFPS: 30})
	eventually(t, "new limits", source.inspect(func(s *fakeSource) bool {
		return slices.Contains(s.bitrates, 2500) && slices.Contains(s.rates, 30)
	}))
	if source.inspect(func(s *fakeSource) bool { return len(s.sizes) > 0 })() {
		t.Error("the size changed without being asked for")
	}
	chosen := media.Size{Width: 1280, Height: 720}
	v.sendControl(protocol.Settings{
		MaxKbps: 2500, MaxFPS: 120, Size: &protocol.SettingsSize{MaxWidth: 1280, MaxHeight: 720, Keep: true},
	})
	eventually(t, "a chosen size and a higher frame rate", source.inspect(func(s *fakeSource) bool {
		return slices.Contains(s.sizes, chosen) && s.keepsSize && slices.Contains(s.rates, 120)
	}))
}

func TestViewOnlyGrantCannotControl(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.grant.Permissions = []trust.Permission{trust.PermissionView}
	v.connect()
	v.awaitVideo()
	v.sendControl(protocol.Key{Code: "KeyA", Down: true})
	v.sendPointer(protocol.AbsolutePointer{Sequence: 1}.Encode())
	v.sendControl(protocol.Ping{ID: 1})
	nextControl[protocol.Pong](v)
	h.configure(func(h *testHost) {
		if len(h.injectors) != 0 {
			t.Error("a view only session opened an injector")
		}
	})
}

func TestUntrustedGrantsAreRejected(t *testing.T) {
	h := startHost(t)
	stranger := trust.NewSigningKey()
	cases := map[string]func(*testViewer){
		"expired": func(v *testViewer) {
			v.validity.IssuedAt = time.Now().Add(-10 * time.Minute)
			v.request()
		},
		"another machine": func(v *testViewer) {
			v.grant.MachineID = "machine_BA9876543210"
			v.request()
		},
		"a stranger": func(v *testViewer) {
			v.issuer = stranger
			v.request()
		},
		"tampered": func(v *testViewer) {
			token, err := v.grant.Sign(v.issuer, v.validity)
			must(t, err)
			other, err := trust.Grant{
				Subject: "admin", MachineID: testMachine, ViewerKey: v.key.PublicKey(), Permissions: v.grant.Permissions,
			}.Sign(v.issuer, v.validity)
			must(t, err)
			parts, forged := strings.Split(token, "."), strings.Split(other, ".")
			v.requestWith(parts[0] + "." + forged[1] + "." + parts[2])
		},
	}
	for name, ask := range cases {
		t.Run(name, func(t *testing.T) {
			v := h.newViewer(t, "user-1")
			ask(v)
			if reject := nextMessageAny(v).(protocol.SessionReject); reject.Code != protocol.RejectUnauthorized {
				t.Fatalf("rejected with %s", reject.Code)
			}
		})
	}
	if h.captures() != 0 {
		t.Fatal("capture started")
	}
}

func nextMessageAny(v *testViewer) protocol.Message {
	v.t.Helper()
	for {
		message := await(v.t, v.inbox, "a signaling message")
		if _, trickle := message.(protocol.SessionCandidate); !trickle {
			return message
		}
	}
}

func swapFingerprint(sdp string) string {
	before, after, _ := strings.Cut(sdp, "a=fingerprint:sha-256 ")
	flipped := "00"
	if strings.HasPrefix(after, flipped) {
		flipped = "FF"
	}
	return before + "a=fingerprint:sha-256 " + flipped + after[2:]
}

func TestSwappedOfferFingerprintIsVisibleToTheViewer(t *testing.T) {
	h := startHost(t)
	h.relay.tamperWith(func(message protocol.Message) protocol.Message {
		if offer, ok := message.(protocol.SessionOffer); ok {
			offer.SDP = swapFingerprint(offer.SDP)
			return offer
		}
		return message
	})
	v := h.newViewer(t, "user-1")
	v.request()
	if v.trusts(v.offered()) {
		t.Fatal("a changed offer still verifies")
	}
}

func TestSwappedAnswerFingerprintEndsTheSession(t *testing.T) {
	h := startHost(t)
	h.relay.tamperWith(func(message protocol.Message) protocol.Message {
		if answer, ok := message.(protocol.SessionAnswer); ok {
			answer.SDP = swapFingerprint(answer.SDP)
			return answer
		}
		return message
	})
	v := h.newViewer(t, "user-1")
	v.request()
	v.answer(v.offered())
	eventually(t, "the session to end", func() bool {
		end, ok := nextMessageAny(v).(protocol.SessionEnd)
		return ok && end.Code == protocol.EndTampered
	})
	if h.captures() != 0 {
		t.Fatal("capture started for a changed answer")
	}
}

func TestSameUserReplacesOnlyAfterVerification(t *testing.T) {
	h := startHost(t)
	first := h.newViewer(t, "user-1")
	first.connect()
	first.awaitVideo()
	injector := h.injector(t, 0)
	first.sendControl(protocol.Key{Code: "KeyA", Down: true})
	eventually(t, "a held key", func() bool { return injector.saw("key KeyA true") })

	impostor := h.newViewer(t, "user-1")
	impostor.key = trust.NewSigningKey()
	impostor.request()
	impostor.answer(impostor.offered())
	eventually(t, "the impostor to be refused", func() bool {
		end, ok := nextMessageAny(impostor).(protocol.SessionEnd)
		return ok && end.Code == protocol.EndTampered
	})
	first.sendControl(protocol.Ping{ID: 1})
	nextControl[protocol.Pong](first)
	if injector.isClosed() {
		t.Fatal("an unverified viewer ended the session")
	}

	second := h.newViewer(t, "user-1")
	second.connect()
	if end := nextMessageAny(first).(protocol.SessionEnd); end.Code != protocol.EndReplaced {
		t.Fatalf("the first session ended with %s", end.Code)
	}
	second.awaitVideo()
	if !injector.saw("key KeyA false") || !injector.isClosed() || !h.source(t, 0).isClosed() {
		t.Fatal("the first session was not cleaned up before the second one started")
	}
}

func (v *testViewer) leave() {
	v.host.relay.toHost(protocol.SessionEnd{SessionID: v.session, Attempt: v.attempt, Code: protocol.EndViewerLeft})
}

func (v *testViewer) comeBack() *testViewer {
	v.t.Helper()
	v.closePeer()
	again := v.host.newViewer(v.t, v.grant.Subject)
	again.key, again.grant = v.key, v.grant
	again.request()
	return again
}

func (h *testHost) hideEnds() {
	h.relay.tamperWith(func(message protocol.Message) protocol.Message {
		if _, ended := message.(protocol.SessionEnd); ended {
			return protocol.ServerPresence{}
		}
		return message
	})
}

func (v *testViewer) expectStillServed() {
	v.t.Helper()
	v.sendControl(protocol.Ping{ID: 1})
	nextControl[protocol.Pong](v)
}

func TestAReplacedViewerDoesNotTakeTheSessionBackByItself(t *testing.T) {
	h := startHost(t)
	first, second := h.newViewer(t, "user-1"), h.newViewer(t, "user-1")
	first.connect()
	first.awaitVideo()
	h.hideEnds()
	second.connect()
	second.awaitVideo()
	h.relay.tamperWith(nil)
	first = first.comeBack()
	first.expectEnd(protocol.EndReplaced)
	second.expectStillServed()

	first.key = trust.NewSigningKey()
	first.grant.ViewerKey = first.key.PublicKey()
	first = first.comeBack()
	first.answer(first.offered())
	first.awaitOpen()
	second.expectEnd(protocol.EndReplaced)
}

func TestAViewerLostBeforeItsReplacementStaysOut(t *testing.T) {
	h := startHost(t)
	first, second := h.newViewer(t, "user-1"), h.newViewer(t, "user-1")
	h.configure(func(h *testHost) { h.impatient = true })
	first.connect()
	first.awaitVideo()
	first.closePeer()
	eventually(t, "the first session to be dropped", h.source(t, 0).isClosed)
	first = first.comeBack()
	first.answer(first.offered())
	first.awaitOpen()
	first.closePeer()
	eventually(t, "the second session to be dropped", h.source(t, 1).isClosed)
	second.connect()
	first = first.comeBack()
	first.expectEnd(protocol.EndReplaced)
	second.expectStillServed()
}

func TestAViewerThatLeftMayComeBack(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.leave()
	v = v.comeBack()
	v.answer(v.offered())
	v.awaitOpen()
}

func TestAViewerThatLeftDoesNotTakeTheSessionFromTheNextOne(t *testing.T) {
	h := startHost(t)
	first, second := h.newViewer(t, "user-1"), h.newViewer(t, "user-1")
	first.connect()
	first.leave()
	second.connect()
	second.awaitVideo()
	first = first.comeBack()
	first.expectEnd(protocol.EndReplaced)
	second.expectStillServed()

	first.key = trust.NewSigningKey()
	first.grant.ViewerKey = first.key.PublicKey()
	first = first.comeBack()
	first.answer(first.offered())
	first.awaitOpen()
	second.expectEnd(protocol.EndReplaced)
}

func TestAViewerDisconnectedAtTheComputerStaysOut(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	h.hideEnds()
	h.manager.Disconnect()
	eventually(t, "the session to end", h.source(t, 0).isClosed)
	h.relay.tamperWith(nil)
	v = v.comeBack()
	v.expectEnd(protocol.EndHostStopped)
}

func TestStoppingScreenSharingPreventsAnAutomaticReconnect(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	h.source(t, 0).failed <- media.ErrStoppedByUser
	v.expectEnd(protocol.EndHostStopped)
	v.comeBack().expectEnd(protocol.EndHostStopped)
}

func stoppedWhenClosed() *fakeSource {
	source := newFakeSource()
	source.beforeClose = func() { source.failed <- fmt.Errorf("the capture ended: %w", media.ErrStoppedByUser) }
	return source
}

func TestStoppingScreenSharingOutranksLosingTheViewer(t *testing.T) {
	h := startHost(t)
	h.configure(func(h *testHost) { h.prepare = stoppedWhenClosed })
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	v.leave()
	v.comeBack().expectEnd(protocol.EndHostStopped)
}

func TestStoppingScreenSharingOutranksReturningTheCursorToTheVideo(t *testing.T) {
	h := startHost(t)
	h.configure(func(h *testHost) { h.prepare = stoppedWhenClosed })
	v := h.newViewer(t, "user-1")
	v.cursor = protocol.CursorLocal
	v.connect()
	v.awaitVideo()
	h.watcher(t, 0).fail <- errors.New("the cursor is gone")
	v.expectEnd(protocol.EndHostStopped)
	if h.captures() != 1 {
		t.Fatal("capture restarted against the user's wish")
	}
}

func TestAnAnswerAfterBeingReplacedIsRefused(t *testing.T) {
	h := startHost(t)
	first, second := h.newViewer(t, "user-1"), h.newViewer(t, "user-1")
	first.connect()
	first.awaitVideo()
	first = first.comeBack()
	offer := first.offered()
	second.connect()
	first.answer(offer)
	first.expectEnd(protocol.EndReplaced)
	second.expectStillServed()
}

func TestOnlyTheLatestEndedViewersAreRemembered(t *testing.T) {
	var ended endedViewers
	ended.add("again", protocol.EndReplaced)
	ended.add("oldest", protocol.EndReplaced)
	ended.add("again", protocol.EndHostStopped)
	for index := range maxEndedViewers - 1 {
		ended.add(strconv.Itoa(index), protocol.EndReplaced)
	}
	if _, found := ended.find("oldest"); found || len(ended) != maxEndedViewers {
		t.Fatalf("remembers %d viewers", len(ended))
	}
	if code, found := ended.find("again"); !found || code != protocol.EndHostStopped {
		t.Fatalf("ended with %q", code)
	}
}

func TestACaptureWaitsForTheOneBeforeAnAbandonedAttempt(t *testing.T) {
	h := startHost(t)
	closing, closed := make(chan struct{}), make(chan struct{})
	h.configure(func(h *testHost) {
		h.prepare = func() *fakeSource {
			source := newFakeSource()
			if len(h.sources) == 0 {
				source.beforeClose = func() {
					close(closing)
					time.Sleep(time.Second)
					close(closed)
				}
			}
			return source
		}
	})
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	v = v.comeBack()
	abandoned := v.offered()
	v.openPeer()
	v.answerSilently(abandoned)
	await(t, closing, "the first capture to stop")
	h.relay.toHost(protocol.SessionEnd{SessionID: v.session, Attempt: v.attempt, Code: protocol.EndRouteFailed})
	v = v.comeBack()
	v.answer(v.offered())
	h.source(t, 1)
	select {
	case <-closed:
	default:
		t.Fatal("two captures ran at once")
	}
}

func TestNewAttemptReplacesAnUnansweredOne(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.request()
	stale := v.offered()
	v.request()
	fresh := v.offered()
	h.relay.toHost(protocol.SessionAnswer{
		SessionID: v.session, Attempt: stale.Attempt, SDP: stale.SDP, Signature: stale.Signature,
	})
	v.answer(fresh)
	v.awaitOpen()
	v.awaitVideo()
	if h.captures() != 1 {
		t.Fatalf("captured %d times", h.captures())
	}
}

func TestNewAttemptTakesOverAConnectedOne(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	old := v.peer
	t.Cleanup(func() { _ = old.Close() })
	v.peer = nil
	v.connect()
	v.awaitVideo()
	eventually(t, "the old capture to close", h.source(t, 0).isClosed)
	if h.source(t, 1).isClosed() {
		t.Fatal("the new capture closed too")
	}
	for len(v.inbox) > 0 {
		if end, ended := (<-v.inbox).(protocol.SessionEnd); ended {
			t.Fatalf("the session was ended with %s", end.Code)
		}
	}
}

func TestPendingAttemptsAreBounded(t *testing.T) {
	h := startHost(t)
	var viewers []*testViewer
	for range maxPendingAttempts + 2 {
		v := h.newViewer(t, "user-1")
		v.request()
		v.offered()
		viewers = append(viewers, v)
	}
	for _, evicted := range viewers[:2] {
		if end := nextMessageAny(evicted).(protocol.SessionEnd); end.Code != protocol.EndReplaced {
			t.Fatalf("evicted with %s", end.Code)
		}
	}
	count := make(chan int)
	h.manager.post(func() { count <- len(h.manager.pending) })
	if pending := await(t, count, "the pending count"); pending != maxPendingAttempts {
		t.Fatalf("%d attempts are pending", pending)
	}
}

func TestSignalingDropKeepsTheSession(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	h.relay.dropHost()
	await(t, h.online, "signaling to return")
	if h.relay.hostConnections() != 2 {
		t.Fatalf("connected %d times", h.relay.hostConnections())
	}
	v.sendControl(protocol.Ping{ID: 9})
	nextControl[protocol.Pong](v)
	if h.source(t, 0).isClosed() || h.captures() != 1 {
		t.Fatal("the video was interrupted")
	}
	h.manager.Disconnect()
	if end := nextMessageAny(v).(protocol.SessionEnd); end.Code != protocol.EndHostStopped {
		t.Fatalf("disconnected with %s", end.Code)
	}
}

func TestASignedInBrowserGetsAccess(t *testing.T) {
	h := startHost(t)
	v := h.newSignedInViewer(t, time.Now())
	v.connect()
	eventually(t, "the viewer's name", func() bool { return slices.Contains(h.viewerNames(), "Laptop") })
	added, trusted := h.access.Find(v.issuer.PublicKey())
	if !trusted || added.Kind != protocol.IssuerDevice || added.Label != "Laptop" ||
		added.SignedInAt != v.browser.SignedInAt || time.Since(time.Unix(added.AddedAt, 0)) > time.Minute {
		t.Fatalf("added %+v", added)
	}
	v.browser = nil
	v.connect()
	if len(h.access.Issuers()) != 2 {
		t.Fatalf("trusts %+v", h.access.Issuers())
	}
}

func TestMissingPermissionsKeepTheSessionOpen(t *testing.T) {
	h := startHost(t)
	h.configure(func(h *testHost) { h.injectorErr, h.openErr = input.ErrPermission, media.ErrPermission })
	v := h.newViewer(t, "user-1")
	v.connect()
	notices := []protocol.NoticeCode{nextControl[protocol.Notice](v).Code, nextControl[protocol.Notice](v).Code}
	slices.Sort(notices)
	if !slices.Equal(notices, []protocol.NoticeCode{protocol.NoticeInputPermission, protocol.NoticeScreenPermission}) {
		t.Fatalf("noticed %v", notices)
	}
	eventually(t, "the screen problem", h.hasProblem(ProblemScreen, media.ErrPermission))
	eventually(t, "the input problem", h.hasProblem(ProblemInput, input.ErrPermission))
	v.sendControl(protocol.Ping{ID: 1})
	nextControl[protocol.Pong](v)

	h.configure(func(h *testHost) { h.injectorErr, h.openErr = nil, nil })
	v.connect()
	v.awaitVideo()
	eventually(t, "the problems to clear", func() bool {
		return h.hasProblem(ProblemScreen, nil)() && h.hasProblem(ProblemInput, nil)()
	})
}

func TestVideoContinuesWithoutInputPermission(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	injector := h.injector(t, 0)
	injector.failWith(input.ErrPermission)
	v.sendControl(protocol.Key{Code: "KeyA", Down: true})
	v.sendControl(protocol.Key{Code: "KeyB", Down: true})
	if notice := nextControl[protocol.Notice](v); notice.Code != protocol.NoticeInputPermission {
		t.Fatalf("noticed %s", notice.Code)
	}
	eventually(t, "the input problem", h.hasProblem(ProblemInput, input.ErrPermission))
	nextControl[protocol.Stats](v)
	if stats := nextControl[protocol.Stats](v); stats.FPS <= 0 {
		t.Fatal("video stopped")
	}
	injector.failWith(nil)
	v.sendControl(protocol.Key{Code: "KeyC", Down: true})
	eventually(t, "the problem to clear", h.hasProblem(ProblemInput, nil))
}

func TestFailedCaptureEndsTheSession(t *testing.T) {
	broken := errors.New("the display went away")
	for name, item := range map[string]struct {
		failure error
		prepare func() *fakeSource
	}{
		"at start": {broken, func() *fakeSource {
			source := newFakeSource()
			source.startErr = broken
			return source
		}},
		"while running": {media.ErrPermission, func() *fakeSource {
			source := newFakeSource()
			source.failed <- media.ErrPermission
			return source
		}},
	} {
		t.Run(name, func(t *testing.T) {
			h := startHost(t)
			h.configure(func(h *testHost) { h.prepare = item.prepare })
			v := h.newViewer(t, "user-1")
			v.request()
			v.answer(v.offered())
			eventually(t, "the session to end", func() bool {
				end, ok := nextMessageAny(v).(protocol.SessionEnd)
				return ok && end.Code == protocol.EndInternal
			})
			eventually(t, "the problem", h.hasProblem(ProblemScreen, item.failure))
			eventually(t, "input to close", h.injector(t, 0).isClosed)
			if errors.Is(item.failure, media.ErrPermission) {
				if notice := nextControl[protocol.Notice](v); notice.Code != protocol.NoticeScreenPermission {
					t.Fatalf("noticed %s", notice.Code)
				}
			}
		})
	}
}
