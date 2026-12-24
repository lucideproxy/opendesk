package trust

import (
	"errors"
	"testing"
	"time"
)

type tokenFixture struct {
	Now        int64 `json:"now"`
	Identities map[string]struct {
		Seed      string `json:"seed"`
		PublicKey string `json:"publicKey"`
	} `json:"identities"`
	Cases []struct {
		Name      string `json:"name"`
		Kind      string `json:"kind"`
		IssuerKey string `json:"issuerKey"`
		Audience  string `json:"audience"`
		Token     string `json:"token"`
		Valid     bool   `json:"valid"`
	} `json:"cases"`
}

func (f tokenFixture) key(t *testing.T, name string) SigningKey {
	t.Helper()
	key, err := SigningKeyFromSeed(decodeText(t, f.Identities[name].Seed))
	if err != nil {
		t.Fatal(err)
	}
	if key.PublicKey() != f.Identities[name].PublicKey {
		t.Fatalf("%s has public key %s", name, key.PublicKey())
	}
	return key
}

func verifiers(now time.Time) map[string]func(token, key, audience string) error {
	return map[string]func(token, key, audience string) error{
		"grant": func(token, key, audience string) error {
			_, err := VerifyGrant(token, key, audience, now)
			return err
		},
		"host": func(token, key, audience string) error {
			_, err := VerifyHostToken(token, key, audience, now)
			return err
		},
	}
}

func TestTokenFixtures(t *testing.T) {
	var fixture tokenFixture
	readFixture(t, "tokens.json", &fixture)
	now := time.Unix(fixture.Now, 0)
	for _, item := range fixture.Cases {
		for kind, verify := range verifiers(now) {
			err := verify(item.Token, item.IssuerKey, item.Audience)
			if want := item.Valid && kind == item.Kind; (err == nil) != want {
				t.Errorf("%s checked as %s: %v", item.Name, kind, err)
			}
		}
		if issuer, err := ReadIssuer(item.Token); item.Valid && (err != nil || issuer != item.IssuerKey) {
			t.Errorf("%s: read issuer %s, %v", item.Name, issuer, err)
		}
	}
}

func TestVerifiedClaimsAreRead(t *testing.T) {
	var fixture tokenFixture
	readFixture(t, "tokens.json", &fixture)
	now := time.Unix(fixture.Now, 0)
	for _, item := range fixture.Cases {
		switch item.Name {
		case "device grant":
			grant, err := VerifyGrant(item.Token, item.IssuerKey, item.Audience, now)
			if err != nil || grant.Subject != "user-1" || !grant.CanControl() ||
				grant.ViewerKey != fixture.Identities["viewer"].PublicKey {
				t.Errorf("read %+v, %v", grant, err)
			}
		case "view only grant":
			grant, err := VerifyGrant(item.Token, item.IssuerKey, item.Audience, now)
			if err != nil || grant.CanControl() {
				t.Errorf("view only grant allows control: %v", err)
			}
		}
	}
}

func TestHostTokenMatchesFixtureByteForByte(t *testing.T) {
	var fixture tokenFixture
	readFixture(t, "tokens.json", &fixture)
	claim := HostClaim{Origin: "https://desk.example.com", MachineID: "machine_0123456789AB"}
	validity := Validity{IssuedAt: time.Unix(fixture.Now, 0), Lifetime: 2 * time.Minute}
	token, err := claim.signWithID(fixture.key(t, "host"), validity, "token_0123456789ABCD")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range fixture.Cases {
		if item.Name == "host token" {
			if token != item.Token {
				t.Fatalf("signed %s", token)
			}
			return
		}
	}
	t.Fatal("fixture is missing")
}

func TestSignedTokensExpireAtTheToleranceEdge(t *testing.T) {
	issuer, issuedAt := NewSigningKey(), time.Unix(1_800_000_000, 0)
	grant := Grant{
		Subject: "user", MachineID: "machine_0123456789AB", ViewerKey: NewSigningKey().PublicKey(),
		Permissions: []Permission{PermissionView},
	}
	token, err := grant.Sign(issuer, Validity{IssuedAt: issuedAt, Lifetime: MaxTokenLifetime})
	if err != nil {
		t.Fatal(err)
	}
	for offset, want := range map[time.Duration]error{
		-61 * time.Second:  ErrTokenTime,
		-60 * time.Second:  nil,
		359 * time.Second:  nil,
		360 * time.Second:  ErrTokenTime,
		3600 * time.Second: ErrTokenTime,
	} {
		_, err := VerifyGrant(token, issuer.PublicKey(), grant.MachineID, issuedAt.Add(offset))
		if !errors.Is(err, want) {
			t.Errorf("after %s: %v", offset, err)
		}
	}
	if _, err := grant.Sign(issuer, Validity{IssuedAt: issuedAt, Lifetime: time.Hour}); !errors.Is(err, ErrTokenLifetime) {
		t.Fatalf("signed a long token: %v", err)
	}
}

func TestGarbageTokensAreRefused(t *testing.T) {
	key := NewSigningKey().PublicKey()
	for _, token := range []string{"", ".", "..", "a.b.c", "e30.e30.", "e30.e30.AA", "bnVsbA.bnVsbA.AA", "e30.e30.AA.AA"} {
		if _, err := VerifyGrant(token, key, "machine_0123456789AB", time.Now()); err == nil {
			t.Errorf("accepted %q", token)
		}
	}
}
