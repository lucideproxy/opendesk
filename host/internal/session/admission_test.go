package session

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

var errLocked = errors.New("the key store is locked")

type gatedStore struct {
	started chan struct{}
	answers chan error

	lock  sync.Mutex
	saved []trust.AccessRecord
}

func (h *testHost) blockStore(t *testing.T) *gatedStore {
	t.Helper()
	store := &gatedStore{started: make(chan struct{}, 64), answers: make(chan error, 64)}
	h.configure(func(h *testHost) { h.saveAccess = store.save })
	t.Cleanup(func() { close(store.answers) })
	return store
}

func (s *gatedStore) save(record trust.AccessRecord) error {
	s.started <- struct{}{}
	if err := <-s.answers; err != nil {
		return err
	}
	s.lock.Lock()
	defer s.lock.Unlock()
	s.saved = append(s.saved, record)
	return nil
}

func (s *gatedStore) expectSaved(t *testing.T, want ...[]string) {
	t.Helper()
	s.lock.Lock()
	defer s.lock.Unlock()
	var got [][]string
	for _, record := range s.saved {
		var keys []string
		for _, issuer := range record.Issuers {
			keys = append(keys, issuer.Key)
		}
		got = append(got, keys)
	}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("saved %q, want %q", got, want)
	}
}

func (h *testHost) expectNoAttempts(t *testing.T) {
	t.Helper()
	h.inspect(func(m *Manager) {
		if len(m.attempts()) != 0 || len(m.waiting) != 0 {
			t.Errorf("%d attempts run and %d wait", len(m.attempts()), len(m.waiting))
		}
	})
}

func TestRevocationDoesNotWaitForTheStore(t *testing.T) {
	for name, remove := range map[string]func(h *testHost, gone, kept string){
		"in the menu":   func(h *testHost, gone, _ string) { h.manager.RemoveAccess(gone) },
		"on the server": func(h *testHost, gone, _ string) { h.manager.Handle(protocol.ServerRevoked{Issuer: gone}) },
		"while offline": func(h *testHost, _, kept string) {
			h.manager.Handle(protocol.ServerReady{RouteTimeoutMs: 4000, Issuers: []string{kept}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := startHost(t)
			other := h.trust(t, protocol.IssuerDevice)
			v := h.newViewer(t, "user-1")
			v.connect()
			v.awaitVideo()
			injector := h.injector(t, 0)
			v.sendControl(protocol.Key{Code: "KeyA", Down: true})
			eventually(t, "a held key", func() bool { return injector.saw("key KeyA true") })
			store := h.blockStore(t)
			remove(h, h.issuer.PublicKey(), other.PublicKey())
			await(t, store.started, "the save to start")
			v.expectEnd(protocol.EndAccessRemoved)
			if !injector.isClosed() || !injector.saw("key KeyA false") {
				t.Fatal("input outlived the revocation")
			}
			v.request()
			v.expectReject(protocol.RejectUnauthorized)

			next := h.newViewer(t, "user-1")
			next.issuer = other
			next.connect()
			next.awaitVideo()
			h.manager.Disconnect()
			next.expectEnd(protocol.EndHostStopped)
			if len(h.changes) != 0 {
				t.Fatal("reported the removal before it was saved")
			}
			store.answers <- nil
			must(t, await(t, h.changes, "the removal to be reported"))
			store.expectSaved(t, []string{other.PublicKey()})
		})
	}
}

func TestRevocationDoesNotWaitForANewBrowserToBeSaved(t *testing.T) {
	h := startHost(t)
	v := h.newViewer(t, "user-1")
	v.connect()
	v.awaitVideo()
	store := h.blockStore(t)
	newcomer := h.newSignedInViewer(t, time.Now().Add(time.Minute))
	newcomer.request()
	await(t, store.started, "the new browser to be saved")
	h.manager.RemoveAccess(h.issuer.PublicKey())
	v.expectEnd(protocol.EndAccessRemoved)
	store.answers <- nil
	must(t, await(t, h.changes, "the new browser to be reported"))
	store.answers <- nil
	must(t, await(t, h.changes, "the removal to be reported"))
	newcomer.offered()
	added := newcomer.issuer.PublicKey()
	store.expectSaved(t, []string{h.issuer.PublicKey(), added}, []string{added})
}

func TestABrowserRevokedWhileItIsSavedGetsNoSession(t *testing.T) {
	h := startHost(t)
	store := h.blockStore(t)
	newcomer := h.newSignedInViewer(t, time.Now())
	newcomer.request()
	await(t, store.started, "the new browser to be saved")
	h.manager.Handle(protocol.ServerRevoked{Issuer: newcomer.issuer.PublicKey()})
	h.expectWaiting(t, 1)
	store.answers <- nil
	store.answers <- nil
	newcomer.expectReject(protocol.RejectUnauthorized)
	must(t, await(t, h.changes, "the new browser to be reported"))
	must(t, await(t, h.changes, "the removal to be reported"))
	h.expectNoAttempts(t)
	paired := h.issuer.PublicKey()
	store.expectSaved(t, []string{paired, newcomer.issuer.PublicKey()}, []string{paired})
}

func (h *testHost) expectWaiting(t *testing.T, want int) {
	t.Helper()
	h.inspect(func(m *Manager) {
		if len(m.waiting) != want {
			t.Errorf("%d sessions wait for the store, want %d", len(m.waiting), want)
		}
	})
}

func TestASessionThatEndsWhileItsBrowserIsSavedDoesNotStart(t *testing.T) {
	for name, end := range map[string]func(*testHost, *testViewer){
		"the viewer left": func(h *testHost, v *testViewer) {
			h.manager.Handle(protocol.SessionEnd{SessionID: v.session, Attempt: v.attempt, Code: protocol.EndViewerLeft})
		},
		"the server disconnected everyone": func(h *testHost, v *testViewer) {
			h.manager.Handle(protocol.ServerDisconnect{})
			v.expectEnd(protocol.EndAccessRemoved)
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := startHost(t)
			store := h.blockStore(t)
			newcomer := h.newSignedInViewer(t, time.Now())
			newcomer.request()
			await(t, store.started, "the new browser to be saved")
			end(h, newcomer)
			h.expectWaiting(t, 0)
			store.answers <- nil
			must(t, await(t, h.changes, "the new browser to be reported"))
			h.expectNoAttempts(t)
			newcomer.request()
			newcomer.offered()
		})
	}
}

func TestOnlyTheLatestAttemptStartsOnceItsBrowserIsSaved(t *testing.T) {
	h := startHost(t)
	store := h.blockStore(t)
	newcomer := h.newSignedInViewer(t, time.Now())
	newcomer.request()
	await(t, store.started, "the new browser to be saved")
	newcomer.request()
	eventually(t, "the second attempt to wait", func() (waits bool) {
		h.inspect(func(m *Manager) { waits = m.waiting[newcomer.session] == newcomer.attempt })
		return waits
	})
	store.answers <- nil
	if offer := nextMessage[protocol.SessionOffer](newcomer); offer.Attempt != newcomer.attempt {
		t.Fatalf("offered attempt %d", offer.Attempt)
	}
}

func TestABrowserThatCannotBeSavedIsRefused(t *testing.T) {
	h := startHost(t)
	store := h.blockStore(t)
	newcomer := h.newSignedInViewer(t, time.Now())
	store.answers <- errLocked
	newcomer.request()
	newcomer.expectReject(protocol.RejectUnauthorized)
	h.expectOnlyThePairedKey(t)
}

func TestAnUnsavedNameDoesNotRefuseTheSession(t *testing.T) {
	h := startHost(t)
	store := h.blockStore(t)
	v := h.newViewer(t, "user-1")
	v.browser = &protocol.SignedInBrowser{Key: h.issuer.PublicKey(), Label: "iPhone", SignedInAt: time.Now().UnixMilli()}
	store.answers <- errLocked
	v.request()
	v.offered()
	if err := await(t, h.changes, "the failure to be reported"); !errors.Is(err, errLocked) {
		t.Fatalf("reported %v", err)
	}
}

func TestAnUnsavedRevocationIsReportedAndSavedLater(t *testing.T) {
	h := startHost(t)
	store := h.blockStore(t)
	store.answers <- errLocked
	h.manager.RemoveAccess(h.issuer.PublicKey())
	if err := await(t, h.changes, "the failure to be reported"); !errors.Is(err, errLocked) {
		t.Fatalf("reported %v", err)
	}
	store.answers <- nil
	must(t, h.access.SavePending())
	store.expectSaved(t, nil)
}

func TestWaitingBrowsersAreBounded(t *testing.T) {
	h := startHost(t)
	store := h.blockStore(t)
	newcomer := h.newSignedInViewer(t, time.Now())
	for range maxUnfinishedSaves {
		newcomer.request()
	}
	await(t, store.started, "the new browser to be saved")
	newcomer.request()
	newcomer.expectReject(protocol.RejectInternal)
}

func TestQueuedBrowserApprovalCannotRestoreRevokedAccess(t *testing.T) {
	for _, source := range []string{"server", "reconnect", "local"} {
		t.Run(source, func(t *testing.T) {
			h := startHost(t)
			store := h.blockStore(t)
			v := h.newSignedInViewer(t, time.Now())
			v.request()
			await(t, store.started, "the first browser write")
			v.request()
			eventually(t, "a second queued approval", func() (ready bool) {
				h.inspect(func(m *Manager) { ready = m.waiting[v.session] == v.attempt })
				return ready
			})
			key := v.issuer.PublicKey()
			switch source {
			case "server":
				h.manager.Handle(protocol.ServerRevoked{Issuer: key})
			case "reconnect":
				h.manager.Handle(protocol.ServerReady{RouteTimeoutMs: 4000, Issuers: []string{h.issuer.PublicKey()}})
			case "local":
				h.manager.RemoveAccess(key)
			}
			h.expectWaiting(t, 1)
			store.answers <- nil
			store.answers <- nil
			v.expectReject(protocol.RejectUnauthorized)
			must(t, await(t, h.changes, "the first access change"))
			must(t, await(t, h.changes, "the revocation to persist"))
			h.expectNoAttempts(t)
			h.expectOnlyThePairedKey(t)
			paired := h.issuer.PublicKey()
			store.expectSaved(t, []string{paired, key}, []string{paired})
		})
	}
}
