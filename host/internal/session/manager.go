package session

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

const (
	maxPendingAttempts  = 4
	defaultRouteTimeout = 4 * time.Second
	routeTimeoutSlack   = 5 * time.Second
	eventQueueSize      = 64
)

type Manager struct {
	config       Config
	events       chan func()
	stopped      chan struct{}
	closing      sync.WaitGroup
	routeTimeout time.Duration
	active       *attempt
	pending      []*attempt
	vacated      <-chan struct{}
	grants       grantLimiter
	served       viewer
	ended        endedViewers
}

func NewManager(config Config) *Manager {
	vacant := make(chan struct{})
	close(vacant)
	return &Manager{
		config: config, events: make(chan func(), eventQueueSize), stopped: make(chan struct{}),
		routeTimeout: defaultRouteTimeout, vacated: vacant, grants: grantLimiter{},
	}
}

func (m *Manager) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			m.endAll()
			close(m.stopped)
			m.closing.Wait()
			return
		case event := <-m.events:
			event()
		}
	}
}

func (m *Manager) Handle(message protocol.Message) { m.post(func() { m.receive(message) }) }

func (m *Manager) Disconnect() {
	m.post(func() {
		if m.active != nil {
			m.ended.add(m.active.viewer.ViewerKey, protocol.EndHostStopped)
			m.end(m.active, protocol.EndHostStopped)
		}
	})
}

func (m *Manager) RemoveAccess(issuer string) {
	m.post(func() { m.accessChanged(m.config.Authority.Access.Remove(issuer, time.Now())) })
}

func (m *Manager) post(event func()) {
	select {
	case m.events <- event:
	case <-m.stopped:
	}
}

func (m *Manager) receive(message protocol.Message) {
	switch message := message.(type) {
	case protocol.ServerReady:
		m.routeTimeout = time.Duration(message.RouteTimeoutMs) * time.Millisecond
		if message.Issuers != nil {
			m.accessChanged(m.config.Authority.Access.KeepOnly(message.Issuers))
		}
	case protocol.ServerRevoked:
		m.accessChanged(m.config.Authority.Access.Drop(message.Issuer))
	case protocol.ServerDisconnect:
		for _, a := range m.attempts() {
			a.log.Info("the server ended the session")
			m.end(a, protocol.EndAccessRemoved)
		}
	case protocol.SessionRequest:
		m.request(message)
	case protocol.SessionAnswer:
		m.answer(message)
	case protocol.SessionCandidate:
		if a := m.find(sessionID{message.SessionID, message.Attempt}); a != nil {
			a.addCandidate(message.Candidate)
		}
	case protocol.SessionEnd:
		m.viewerEnded(message)
	}
}

func (m *Manager) viewerEnded(message protocol.SessionEnd) {
	for _, a := range m.attemptsOf(message.SessionID) {
		if a.id.attempt <= message.Attempt || message.Code == protocol.EndAccessRemoved {
			a.log.Info("the viewer ended the session", "code", message.Code)
			m.drop(a)
		}
	}
}

func (m *Manager) accessChanged(err error) {
	for _, a := range m.attempts() {
		if _, trusted := m.config.Authority.Access.Find(a.viewer.Issuer); !trusted {
			a.log.Info("access was removed")
			m.end(a, protocol.EndAccessRemoved)
		}
	}
	m.config.OnAccess(err)
}

func (m *Manager) request(request protocol.SessionRequest) {
	requested := sessionID{request.SessionID, request.Attempt}
	existing := m.attemptsOf(request.SessionID)
	if slices.ContainsFunc(existing, func(a *attempt) bool { return a.id.attempt >= request.Attempt }) {
		return
	}
	admitted, added, err := m.config.Authority.admit(request, time.Now())
	if err != nil {
		m.config.Log.Warn("refused a session", "session", request.SessionID, "error", err)
		m.reject(requested, protocol.RejectUnauthorized)
		return
	}
	if added {
		m.config.Log.Info("a signed-in browser got access", "label", admitted.name)
		m.config.OnAccess(nil)
	} else if learned, err := m.config.Authority.learnName(&admitted, request.Browser); learned || err != nil {
		m.config.OnAccess(err)
	}
	if !m.grants.allow(request.Grant, time.Now()) {
		m.config.Log.Warn("one grant started too many sessions", "session", request.SessionID)
		m.reject(requested, protocol.RejectInternal)
		return
	}
	if code, ended := m.ended.find(admitted.ViewerKey); ended {
		m.config.Log.Info("told a returning viewer that its session is over", "session", request.SessionID, "code", code)
		m.sendEnd(requested, code)
		return
	}
	if m.busyFor(admitted) {
		m.reject(requested, protocol.RejectBusy)
		return
	}
	m.makeRoom(request.SessionID)
	if err := m.begin(request, admitted); err != nil {
		m.config.Log.Error("could not start a session", "session", request.SessionID, "error", err)
		m.reject(requested, protocol.RejectInternal)
	}
}

func (m *Manager) begin(request protocol.SessionRequest, admitted viewer) error {
	a, err := newAttempt(m.config, request, admitted)
	if err != nil {
		return err
	}
	a.deadline = time.AfterFunc(m.routeTimeout+routeTimeoutSlack, func() {
		m.post(func() { m.expire(a) })
	})
	m.pending = append(m.pending, a)
	a.peer.OnICECandidate(func(candidate *webrtc.ICECandidate) {
		m.post(func() { m.sendCandidate(a, candidate) })
	})
	a.peer.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		m.post(func() { m.connectionChanged(a, state) })
	})
	a.peer.OnDataChannel(func(*webrtc.DataChannel) {
		m.post(func() { m.refuseChannel(a) })
		<-a.finished
	})
	offer, err := a.offer()
	if err != nil {
		m.drop(a)
		return err
	}
	go a.readFeedback()
	if a.sound != nil {
		go a.sound.discardFeedback()
	}
	m.send(offer)
	return nil
}

func (m *Manager) answer(message protocol.SessionAnswer) {
	index := slices.IndexFunc(m.pending, func(a *attempt) bool {
		return a.id == sessionID{message.SessionID, message.Attempt}
	})
	if index < 0 {
		return
	}
	a := m.pending[index]
	if err := a.verify(message); err != nil {
		a.log.Warn("refused an answer", "error", err)
		m.end(a, protocol.EndTampered)
		return
	}
	if code, ended := m.ended.find(a.viewer.ViewerKey); ended {
		m.end(a, code)
		return
	}
	if m.busyFor(a.viewer) {
		m.drop(a)
		m.reject(a.id, protocol.RejectBusy)
		return
	}
	answer := webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: message.SDP}
	if !acceptsVideo(answer) {
		m.drop(a)
		m.reject(a.id, protocol.RejectUnsupportedCodec)
		return
	}
	if err := a.accept(answer); err != nil {
		a.log.Error("could not use the answer", "error", err)
		m.end(a, protocol.EndInternal)
		return
	}
	m.promote(a)
}

func (m *Manager) promote(a *attempt) {
	m.pending = slices.DeleteFunc(m.pending, func(other *attempt) bool { return other == a })
	if previous := m.active; previous != nil {
		if previous.id.session == a.id.session {
			m.drop(previous)
		} else {
			m.end(previous, protocol.EndReplaced)
		}
	}
	if m.served.ViewerKey != a.viewer.ViewerKey && m.served.isSameUserAs(a.viewer) {
		m.ended.add(m.served.ViewerKey, protocol.EndReplaced)
	}
	a.previous = m.vacated
	m.active, m.served = a, a.viewer
}

func (m *Manager) connectionChanged(a *attempt, state webrtc.PeerConnectionState) {
	if m.active != a {
		return
	}
	switch state {
	case webrtc.PeerConnectionStateConnected:
		if a.connected {
			return
		}
		a.connected = true
		a.deadline.Stop()
		a.log.Info("viewer connected", "viewer", a.viewer.name)
		m.config.OnViewer(a.viewer.name)
		a.stream(func(err error) { m.post(func() { m.captureFailed(a, err) }) })
	case webrtc.PeerConnectionStateDisconnected:
		a.input.release()
		a.gamepad.release()
	case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed:
		a.log.Info("the connection was lost")
		m.drop(a)
	}
}

func (m *Manager) refuseChannel(a *attempt) {
	if m.find(a.id) != a {
		return
	}
	a.log.Warn("the viewer opened a data channel of its own")
	m.end(a, protocol.EndTampered)
}

func (m *Manager) captureFailed(a *attempt, err error) {
	if errors.Is(err, media.ErrStoppedByUser) || errors.Is(err, audio.ErrStopped) {
		m.ended.add(a.viewer.ViewerKey, protocol.EndHostStopped)
		for _, attempt := range m.attempts() {
			if attempt.viewer.ViewerKey == a.viewer.ViewerKey {
				m.end(attempt, protocol.EndHostStopped)
			}
		}
		return
	}
	if m.active != a {
		return
	}
	a.log.Error("screen capture stopped", "error", err)
	m.end(a, protocol.EndInternal)
}

func (m *Manager) expire(a *attempt) {
	if a.connected || m.find(a.id) != a {
		return
	}
	a.log.Info("the attempt did not connect in time")
	m.drop(a)
}

func (m *Manager) sendCandidate(a *attempt, candidate *webrtc.ICECandidate) {
	if m.find(a.id) != a {
		return
	}
	message := protocol.SessionCandidate{SessionID: a.id.session, Attempt: a.id.attempt}
	if candidate != nil {
		converted := protocol.Candidate(candidate.ToJSON())
		message.Candidate = &converted
	}
	m.send(message)
}

func (m *Manager) makeRoom(session string) {
	for _, a := range slices.Clone(m.pending) {
		if a.id.session == session {
			m.drop(a)
		}
	}
	for len(m.pending) >= maxPendingAttempts {
		m.end(m.pending[0], protocol.EndReplaced)
	}
}

func (m *Manager) busyFor(admitted viewer) bool {
	return m.active != nil && !m.active.viewer.isSameUserAs(admitted)
}

func (m *Manager) attempts() []*attempt {
	attempts := slices.Clone(m.pending)
	if m.active != nil {
		attempts = append(attempts, m.active)
	}
	return attempts
}

func (m *Manager) attemptsOf(session string) []*attempt {
	return slices.DeleteFunc(m.attempts(), func(a *attempt) bool { return a.id.session != session })
}

func (m *Manager) find(id sessionID) *attempt {
	for _, a := range m.attempts() {
		if a.id == id {
			return a
		}
	}
	return nil
}

func (m *Manager) end(a *attempt, code protocol.EndCode) {
	m.drop(a)
	m.sendEnd(a.id, code)
}

func (m *Manager) sendEnd(id sessionID, code protocol.EndCode) {
	m.send(protocol.SessionEnd{SessionID: id.session, Attempt: id.attempt, Code: code})
}

func (m *Manager) endAll() {
	for _, a := range m.attempts() {
		m.end(a, protocol.EndHostStopped)
	}
}

func (m *Manager) drop(a *attempt) {
	m.pending = slices.DeleteFunc(m.pending, func(other *attempt) bool { return other == a })
	if m.active == a {
		m.active = nil
		m.vacated = a.idle
		if a.connected {
			m.config.OnViewer("")
		}
	}
	a.close()
	m.closing.Go(func() { <-a.finished })
}

func (m *Manager) reject(id sessionID, code protocol.RejectCode) {
	m.send(protocol.SessionReject{SessionID: id.session, Attempt: id.attempt, Code: code})
}

func (m *Manager) send(message protocol.Message) {
	if err := m.config.Send(message); err != nil {
		m.config.Log.Warn("could not send a signaling message", "type", message.Type(), "error", err)
	}
}
