package trust

import (
	"errors"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

var removedAt = time.Unix(1_800_000_000, 0)

type memory struct {
	record AccessRecord
	err    error
}

func (m *memory) save(record AccessRecord) error {
	if m.err == nil {
		m.record = record
	}
	return m.err
}

func browser(signedInAt time.Time) Issuer {
	return Issuer{Key: NewSigningKey().PublicKey(), Kind: protocol.IssuerDevice, SignedInAt: signedInAt.UnixMilli()}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestFingerprintFixtures(t *testing.T) {
	var cases []struct {
		PublicKey   string `json:"publicKey"`
		Fingerprint string `json:"fingerprint"`
	}
	readFixture(t, "fingerprints.json", &cases)
	if len(cases) == 0 {
		t.Fatal("no fixtures")
	}
	for _, item := range cases {
		if fingerprint, err := Fingerprint(item.PublicKey); err != nil || fingerprint != item.Fingerprint {
			t.Errorf("%s has fingerprint %s, %v", item.PublicKey, fingerprint, err)
		}
	}
	if _, err := Fingerprint("short"); err == nil {
		t.Error("a malformed key has a fingerprint")
	}
}

func TestRemovedBrowsersNeedALaterSignIn(t *testing.T) {
	store := &memory{}
	access := NewAccess(AccessRecord{Account: true}, store.save)
	issuer := browser(removedAt.Add(-time.Hour))
	must(t, access.Add(issuer))
	must(t, access.Remove(issuer.Key, removedAt))
	restarted := NewAccess(reload(t, store.record), store.save)
	for _, offset := range []time.Duration{-time.Hour, -time.Millisecond, 0} {
		issuer.SignedInAt = removedAt.Add(offset).UnixMilli()
		if err := restarted.Add(issuer); !errors.Is(err, ErrRemoved) {
			t.Fatalf("a sign-in from %s returned %v", offset, err)
		}
	}
	if len(restarted.Issuers()) != 0 {
		t.Fatal("a removed browser came back")
	}
	issuer.SignedInAt = removedAt.UnixMilli() + 1
	must(t, restarted.Add(issuer))
	if _, trusted := restarted.Find(issuer.Key); !trusted {
		t.Fatalf("a later sign-in left %+v", store.record)
	}
}

func TestASignInFromAFastClockStaysRemoved(t *testing.T) {
	access := NewAccess(AccessRecord{Account: true}, (&memory{}).save)
	issuer := browser(removedAt.Add(50 * time.Second))
	must(t, access.Add(issuer))
	must(t, access.Remove(issuer.Key, removedAt))
	if err := access.Add(issuer); !errors.Is(err, ErrRemoved) {
		t.Fatalf("the same sign-in returned %v", err)
	}
}

func TestARemovalRefusesEveryKeyOfAnOlderSignIn(t *testing.T) {
	access := NewAccess(AccessRecord{Account: true}, (&memory{}).save)
	removed, kept := browser(removedAt.Add(-time.Hour)), browser(removedAt.Add(-time.Hour))
	must(t, access.Add(removed))
	must(t, access.Add(kept))
	must(t, access.Remove(removed.Key, removedAt))
	if err := access.Add(browser(removedAt.Add(-time.Hour))); !errors.Is(err, ErrRemoved) {
		t.Fatalf("a fresh key from the same sign-in returned %v", err)
	}
	must(t, access.Add(kept))
	must(t, access.Remove(kept.Key, removedAt.Add(-time.Minute)))
	if err := access.Add(browser(removedAt)); !errors.Is(err, ErrRemoved) {
		t.Fatalf("an earlier removal replaced the later one: %v", err)
	}
	must(t, access.Add(browser(removedAt.Add(time.Millisecond))))
}

func TestWhatTheServerRemovesMayComeBack(t *testing.T) {
	for name, remove := range map[string]func(*Access, string) error{
		"revoked":    (*Access).Drop,
		"not listed": func(access *Access, _ string) error { return access.KeepOnly(nil) },
	} {
		store := &memory{}
		access := NewAccess(AccessRecord{Account: true}, store.save)
		issuer := browser(removedAt)
		must(t, access.Add(issuer))
		must(t, remove(access, issuer.Key))
		if len(store.record.Issuers) != 0 || store.record.RemovedAt != 0 {
			t.Fatalf("%s: saved %+v", name, store.record)
		}
		must(t, access.Add(issuer))
	}
}

func TestServerListOnlyRemoves(t *testing.T) {
	access := NewAccess(AccessRecord{}, (&memory{}).save)
	kept, gone, stranger := browser(removedAt), browser(removedAt), NewSigningKey().PublicKey()
	must(t, access.Add(kept))
	must(t, access.Add(gone))
	must(t, access.KeepOnly([]string{kept.Key, stranger}))
	if issuers := access.Issuers(); len(issuers) != 1 || issuers[0] != kept {
		t.Fatalf("trusts %+v", issuers)
	}
}

func TestFailedSavesNeverGrantAndAlwaysRevoke(t *testing.T) {
	store := &memory{}
	access := NewAccess(AccessRecord{}, store.save)
	trusted, late := browser(removedAt), browser(removedAt)
	must(t, access.Add(trusted))
	store.err = errors.New("keychain is locked")
	if err := access.Add(late); !errors.Is(err, store.err) {
		t.Fatalf("returned %v", err)
	}
	if _, found := access.Find(late.Key); found {
		t.Fatal("trusts a key that was not saved")
	}
	if err := access.Remove(trusted.Key, removedAt); !errors.Is(err, store.err) {
		t.Fatalf("returned %v", err)
	}
	if _, found := access.Find(trusted.Key); found {
		t.Fatal("a removed key still has access")
	}
	if err := access.Add(trusted); !errors.Is(err, ErrRemoved) {
		t.Fatalf("an unsaved removal is forgotten: %v", err)
	}
}

func TestOnlyAnUnnamedKeyTakesAName(t *testing.T) {
	store := &memory{}
	access := NewAccess(AccessRecord{}, store.save)
	unnamed, named := browser(removedAt), browser(removedAt)
	unnamed.Label, named.Label = "", "Laptop"
	must(t, access.Add(unnamed))
	must(t, access.Add(named))
	store.err = errors.New("keychain is locked")
	if learned, err := access.NameUnnamed(unnamed.Key, "iPhone"); learned || !errors.Is(err, store.err) {
		t.Fatalf("returned %v, %v", learned, err)
	}
	store.err = nil
	for _, item := range []struct {
		key, label string
		want       bool
	}{
		{unnamed.Key, "", false}, {named.Key, "Other", false}, {NewSigningKey().PublicKey(), "Stranger", false},
		{unnamed.Key, "iPhone", true}, {unnamed.Key, "Other", false},
	} {
		if learned, err := access.NameUnnamed(item.key, item.label); learned != item.want || err != nil {
			t.Errorf("%q: returned %v, %v", item.label, learned, err)
		}
	}
	if saved := store.record.Issuers; saved[0].Label != "iPhone" || saved[1].Label != "Laptop" {
		t.Errorf("saved %+v", saved)
	}
}

func TestAccessIsLimited(t *testing.T) {
	access := NewAccess(AccessRecord{}, (&memory{}).save)
	for range maxIssuers {
		must(t, access.Add(browser(removedAt)))
	}
	if err := access.Add(browser(removedAt)); !errors.Is(err, ErrTooManyIssuers) {
		t.Fatalf("returned %v", err)
	}
}

func TestAFailedRemovalIsSavedLater(t *testing.T) {
	store := &memory{}
	access := NewAccess(AccessRecord{}, store.save)
	gone, kept := browser(removedAt), browser(removedAt)
	must(t, access.Add(gone))
	must(t, access.Add(kept))
	must(t, access.SavePending())
	store.err = errors.New("keychain is locked")
	for _, item := range []struct {
		name string
		try  func() error
	}{
		{"removing", func() error { return access.Remove(gone.Key, removedAt) }},
		{"removing it again", func() error { return access.Remove(gone.Key, removedAt) }},
		{"hearing it from the server", func() error { return access.Drop(gone.Key) }},
		{"the next server list", func() error { return access.KeepOnly([]string{kept.Key}) }},
		{"trying again", access.SavePending},
	} {
		if err := item.try(); !errors.Is(err, store.err) {
			t.Fatalf("%s hides that the removal is not saved: %v", item.name, err)
		}
	}
	if len(store.record.Issuers) != 2 {
		t.Fatal("the store changed although it was locked")
	}
	store.err = nil
	must(t, access.SavePending())
	if saved := store.record; len(saved.Issuers) != 1 || saved.Issuers[0].Key != kept.Key ||
		saved.RemovedAt != removedAt.UnixMilli() {
		t.Fatalf("saved %+v", saved)
	}
}
