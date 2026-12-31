package session

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

const maxUnfinishedSaves = 16

func (m *Manager) request(request protocol.SessionRequest) {
	existing := m.attemptsOf(request.SessionID)
	if m.waiting[request.SessionID] >= request.Attempt ||
		slices.ContainsFunc(existing, func(a *attempt) bool { return a.id.attempt >= request.Attempt }) {
		return
	}
	delete(m.waiting, request.SessionID)
	admitted, err := m.config.Authority.admit(request, time.Now())
	access := m.config.Authority.Access
	switch {
	case err != nil:
		m.refuse(request, err)
	case (admitted.newcomer != nil || admitted.label != "") && m.saves >= maxUnfinishedSaves:
		m.config.Log.Warn("too many changes are waiting to be saved", "session", request.SessionID)
		m.reject(sessionID{request.SessionID, request.Attempt}, protocol.RejectInternal)
	case admitted.newcomer != nil:
		add := access.QueueAdd(*admitted.newcomer)
		m.serveWhenSaved(request, func() error {
			if err := add(); err != nil {
				return fmt.Errorf("add the signed-in browser: %w", err)
			}
			return nil
		}, func(err error) {
			if err == nil {
				m.config.Log.Info("a signed-in browser got access", "label", admitted.viewer.name)
				m.config.OnAccess(nil)
			}
		})
	case admitted.label != "":
		m.serveWhenSaved(request, func() error {
			_, err := access.NameUnnamed(admitted.viewer.Issuer, admitted.label)
			return err
		}, m.config.OnAccess)
	default:
		m.serve(request, admitted.viewer)
	}
}

func (m *Manager) serveWhenSaved(request protocol.SessionRequest, save func() error, then func(error)) {
	m.waiting[request.SessionID] = request.Attempt
	m.save(save, func(err error) {
		then(err)
		if m.waiting[request.SessionID] != request.Attempt {
			return
		}
		delete(m.waiting, request.SessionID)
		admitted, refusal := m.config.Authority.admit(request, time.Now())
		if refusal == nil && admitted.newcomer != nil {
			refusal = cmp.Or(err, errUntrusted)
		}
		if refusal != nil {
			m.refuse(request, refusal)
			return
		}
		m.serve(request, admitted.viewer)
	})
}

func (m *Manager) refuse(request protocol.SessionRequest, reason error) {
	m.config.Log.Warn("refused a session", "session", request.SessionID, "error", reason)
	m.reject(sessionID{request.SessionID, request.Attempt}, protocol.RejectUnauthorized)
}

func (m *Manager) accessRevoked() {
	for _, a := range m.attempts() {
		if _, trusted := m.config.Authority.Access.Find(a.viewer.Issuer); !trusted {
			a.log.Info("access was removed")
			m.end(a, protocol.EndAccessRemoved)
		}
	}
	m.save(m.config.Authority.Access.SavePending, m.config.OnAccess)
}

func (m *Manager) save(save func() error, then func(error)) {
	previous, done := m.saved, make(chan struct{})
	m.saved = done
	m.saves++
	m.closing.Go(func() {
		defer close(done)
		<-previous
		err := save()
		m.post(func() {
			m.saves--
			then(err)
		})
	})
}

func (m *Manager) endWaiting(code protocol.EndCode) {
	for session, attempt := range m.waiting {
		m.sendEnd(sessionID{session, attempt}, code)
	}
	clear(m.waiting)
}
