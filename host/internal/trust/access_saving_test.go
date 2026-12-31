package trust

import (
	"errors"
	"slices"
	"testing"
	"time"
)

var errLocked = errors.New("keychain is locked")

type gatedStore struct {
	saving  chan AccessRecord
	answers chan error
}

func newGatedStore() *gatedStore {
	return &gatedStore{saving: make(chan AccessRecord), answers: make(chan error)}
}

func (g *gatedStore) save(record AccessRecord) error {
	g.saving <- record
	return <-g.answers
}

func (g *gatedStore) next(t *testing.T, want ...Issuer) {
	t.Helper()
	select {
	case record := <-g.saving:
		if !slices.Equal(record.Issuers, want) {
			t.Fatalf("saves %+v, want %+v", record.Issuers, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("nothing is saved")
	}
}

func (g *gatedStore) expectIdle(t *testing.T) {
	t.Helper()
	select {
	case record := <-g.saving:
		t.Fatalf("saves %+v at the same time", record)
	case <-time.After(20 * time.Millisecond):
	}
}

func start(run func() error) <-chan error {
	done := make(chan error, 1)
	go func() { done <- run() }()
	return done
}

func expectTrust(t *testing.T, access *Access, issuer Issuer, want bool) {
	t.Helper()
	if _, trusted := access.Find(issuer.Key); trusted != want {
		t.Fatalf("trusted is %v, want %v", trusted, want)
	}
}

func TestARevocationCountsBeforeItIsSaved(t *testing.T) {
	for name, revoke := range map[string]func(*Access, Issuer, Issuer) error{
		"removed":    func(a *Access, gone, _ Issuer) error { return a.Remove(gone.Key, removedAt) },
		"dropped":    func(a *Access, gone, _ Issuer) error { return a.Drop(gone.Key) },
		"not listed": func(a *Access, _, kept Issuer) error { return a.KeepOnly([]string{kept.Key}) },
	} {
		t.Run(name, func(t *testing.T) {
			gone, kept, store := browser(removedAt), browser(removedAt), newGatedStore()
			access := NewAccess(AccessRecord{Issuers: []Issuer{gone, kept}}, store.save)
			done := start(func() error { return revoke(access, gone, kept) })
			store.next(t, kept)
			expectTrust(t, access, gone, false)
			expectTrust(t, access, kept, true)
			store.answers <- nil
			must(t, <-done)
			must(t, access.SavePending())
		})
	}
}

func TestANewBrowserCountsOnlyOnceItIsSaved(t *testing.T) {
	added, store := browser(removedAt), newGatedStore()
	access := NewAccess(AccessRecord{}, store.save)
	done := start(func() error { return access.Add(added) })
	store.next(t, added)
	expectTrust(t, access, added, false)
	store.answers <- nil
	must(t, <-done)
	expectTrust(t, access, added, true)
}

func TestARevocationDuringASaveIsKeptAndSavedNext(t *testing.T) {
	gone, kept, added := browser(removedAt), browser(removedAt), browser(removedAt.Add(time.Hour))
	for name, item := range map[string]struct {
		answer error
		revoke Issuer
		left   []Issuer
	}{
		"of another browser":                 {nil, gone, []Issuer{kept, added}},
		"of the browser being saved":         {nil, added, []Issuer{gone, kept}},
		"of another browser, failed save":    {errLocked, gone, []Issuer{kept}},
		"of the browser being saved, failed": {errLocked, added, []Issuer{gone, kept}},
	} {
		t.Run(name, func(t *testing.T) {
			store := newGatedStore()
			access := NewAccess(AccessRecord{Issuers: []Issuer{gone, kept}}, store.save)
			adding := start(func() error { return access.Add(added) })
			store.next(t, gone, kept, added)
			removing := start(func() error { return access.Remove(item.revoke.Key, removedAt) })
			store.expectIdle(t)
			expectTrust(t, access, item.revoke, false)
			store.answers <- item.answer
			if err := <-adding; !errors.Is(err, item.answer) {
				t.Fatalf("adding returned %v", err)
			}
			store.next(t, item.left...)
			store.answers <- nil
			must(t, <-removing)
			if !slices.Equal(access.Issuers(), item.left) {
				t.Fatalf("trusts %+v", access.Issuers())
			}
			must(t, access.SavePending())
		})
	}
}

func TestARevocationThatFailedToSaveIsTriedAgain(t *testing.T) {
	gone, later, store := browser(removedAt), browser(removedAt), newGatedStore()
	access := NewAccess(AccessRecord{Issuers: []Issuer{gone, later}}, store.save)
	first := start(func() error { return access.Drop(gone.Key) })
	store.next(t, later)
	access.MarkDropped(later.Key)
	store.answers <- errLocked
	if err := <-first; !errors.Is(err, errLocked) {
		t.Fatalf("returned %v", err)
	}
	again := start(access.SavePending)
	store.next(t)
	store.answers <- nil
	must(t, <-again)
}
